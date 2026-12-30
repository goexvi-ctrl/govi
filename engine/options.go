package engine

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

// localeCodeset returns the character-set name from the locale environment
// (LC_ALL, then LC_CTYPE, then LANG), the way nvi seeds fileencoding and
// inputencoding from nl_langinfo(CODESET). It takes the part after '.' in a
// value like "en_US.UTF-8" (dropping any "@modifier"), and defaults to "utf-8"
// -- govi is UTF-8 internally, so these options are accepted and displayed but
// do not drive conversion.
func localeCodeset() string {
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		v := os.Getenv(k)
		i := strings.IndexByte(v, '.')
		if i < 0 {
			continue
		}
		cs := v[i+1:]
		if j := strings.IndexByte(cs, '@'); j >= 0 {
			cs = cs[:j]
		}
		if cs != "" {
			return cs
		}
	}
	return "utf-8"
}

// defaultRecdir is the default recovery directory (the recdir option). Normally
// /var/tmp/vi.recover, but conformance harnesses set GOTERM_ORACLE_PRESERVE to a
// throwaway directory they clean up, so test runs of govi (and the nvi oracle,
// which honors the same variable in common/options.c) don't scatter recover.*
// files into the shared system directory. An explicit `:set recdir=...` still
// overrides this default, matching nvi.
func defaultRecdir() string {
	if d := os.Getenv("GOTERM_ORACLE_PRESERVE"); d != "" {
		return d
	}
	return "/var/tmp/vi.recover"
}

// Options are stored generically by name so the full nvi option set is easy to
// carry. Only some options drive implemented behavior; the rest are recognized,
// settable (and listed by :set all), and inert until wired up. This mirrors
// nvi's O_* table (common/options.c, options_def.h).

type optType int

const (
	optBool optType = iota
	optNum
	optStr
)

type optDef struct {
	name   string
	typ    optType
	dB     bool
	dN     int
	dS     string
	noZero bool // numeric option may not be set to 0 (nvi OPT_NOZERO)
	// noUnset: boolean option that may not be turned off once it is on
	// (nvi OPT_NOUNSET).
	noUnset bool
	// noSet: boolean option that may not be turned on (nvi OPT_NOSET).
	noSet bool
	// noDisp: option that is never listed (nvi OPT_NDISP).
	noDisp bool
	// govi: an option nvi does not have. It is found by its full name or
	// abbreviation but never by a prefix, so that a prefix keeps the meaning
	// it has in nvi ("h" is hardtabs, "fo" is no option).
	govi bool
}

// optDefs is the option table. Defaults follow nvi's. A boolean shown without
// "no" in nvi's :set all is default-on (dB true).
var optDefs = []optDef{
	{name: "altwerase", typ: optBool},
	{name: "autoindent", typ: optBool},
	{name: "autoprint", typ: optBool, dB: true},
	{name: "autowrite", typ: optBool},
	{name: "backup", typ: optStr},
	// bangcapture (govi only, default off): :!cmd output is captured and
	// shown in the editor's own output area, as govi did before, instead of
	// the command being given the terminal as nvi does; and :r !cmd gets
	// an empty standard input instead of the terminal. Always on, and
	// refused off, in a host with no terminal to give (GoVi.app; see
	// TerminalRunner and bangCaptureForced).
	{name: "bangcapture", typ: optBool, govi: true},
	{name: "beautify", typ: optBool},
	{name: "cdpath", typ: optStr},
	{name: "cedit", typ: optStr},
	{name: "columns", typ: optNum, dN: 80},
	// combined, modeline and w300/w1200/w9600 do nothing. They are here so
	// that an old startup file, or one that nvi's :mkexrc wrote, is read to
	// its end: a :set that fails stops the file (D561). As in nvi, the first
	// two can only be off. The w options set the window size of a slow
	// line, and nvi does nothing with them either.
	{name: "combined", typ: optBool, noSet: true, noDisp: true},
	{name: "comment", typ: optBool},
	{name: "directory", typ: optStr, dS: "/tmp"},
	{name: "edcompatible", typ: optBool},
	{name: "errorbells", typ: optBool},
	{name: "escapetime", typ: optNum, dN: 1},
	{name: "exrc", typ: optBool},
	{name: "extended", typ: optBool},
	{name: "filec", typ: optStr, dS: "\t"},
	{name: "fileencoding", typ: optStr, dS: localeCodeset()},
	// fixeol (govi only, default on): a write ends the file with a newline,
	// as nvi's does. Off, a file that was read without one is written without
	// one (noEOLWrite, D599).
	{name: "fixeol", typ: optBool, dB: true, govi: true},
	{name: "flash", typ: optBool, dB: true},
	{name: "foreground", typ: optStr, govi: true},
	{name: "background", typ: optStr, govi: true},
	// gopls (govi only, default off): ^] in a Go file asks gopls, the Go
	// language server, for the definition of the name under the cursor
	// (engine/gopls.go). It is started by the first ^], and takes several
	// hundred megabytes of memory.
	{name: "gopls", typ: optBool, govi: true},
	{name: "hardtabs", typ: optNum},
	{name: "iclower", typ: optBool},
	{name: "ignorecase", typ: optBool},
	{name: "inputencoding", typ: optStr, dS: localeCodeset()},
	// inverseerrors (govi only, default on): error messages are shown in
	// inverse video, as nvi shows them (vi/vs_msg.c vs_output, SA_INVERSE),
	// on the status row, in the output area, in ex mode and on the terminal
	// after a :!. Off, they are shown like any other message.
	{name: "inverseerrors", typ: optBool, dB: true, govi: true},
	{name: "keytime", typ: optNum, dN: 6},
	{name: "leftright", typ: optBool},
	{name: "lines", typ: optNum, dN: 24},
	{name: "lisp", typ: optBool},
	{name: "list", typ: optBool},
	{name: "lock", typ: optBool, dB: true},
	{name: "magic", typ: optBool, dB: true},
	{name: "matchtime", typ: optNum, dN: 7},
	{name: "mesg", typ: optBool, dB: true},
	{name: "modeline", typ: optBool, noSet: true},
	{name: "msgcat", typ: optStr, dS: "./"},
	// noprint holds characters always displayed in \xNN form (nvi O_NOPRINT,
	// common/key.c v_key_name); print the reverse.
	{name: "noprint", typ: optStr},
	{name: "number", typ: optBool},
	{name: "octal", typ: optBool},
	{name: "open", typ: optBool, dB: true},
	{name: "optimize", typ: optBool, dB: true},
	{name: "paragraphs", typ: optStr, dS: "IPLPPPQPP LIpplpipbp"},
	{name: "path", typ: optStr},
	{name: "print", typ: optStr},
	{name: "prompt", typ: optBool, dB: true},
	{name: "readonly", typ: optBool},
	{name: "recdir", typ: optStr, dS: defaultRecdir()},
	{name: "refresh", typ: optStr, dS: "20ms", govi: true}, // govi/tcell: min interval between screen updates during fast input; 0 = no limit
	{name: "redraw", typ: optBool},
	{name: "remap", typ: optBool, dB: true},
	{name: "report", typ: optNum, dN: 5},
	{name: "ruler", typ: optBool},
	{name: "scroll", typ: optNum},
	{name: "searchincr", typ: optBool},
	{name: "secure", typ: optBool, noUnset: true},
	{name: "sections", typ: optStr, dS: "NHSHH HUnhsh"},
	// mode (GoVi GUI only) is the selection mode: whether a mouse selection
	// captures typed/pasted input — terminal (copy-only), gui (always replaces),
	// or contextual (replaces only while in insert mode). Inert in terminal govi.
	{name: "mode", typ: optStr, dS: "contextual", govi: true},
	{name: "shell", typ: optStr, dS: "/bin/sh"},
	{name: "shellmeta", typ: optStr, dS: "~{[*?$`'\"\\"},
	{name: "shiftwidth", typ: optNum, dN: 8, noZero: true},
	{name: "showmatch", typ: optBool},
	{name: "showmode", typ: optBool},
	{name: "sidescroll", typ: optNum, dN: 16, noZero: true},
	{name: "slowopen", typ: optBool},
	{name: "sourceany", typ: optBool},
	{name: "tabstop", typ: optNum, dN: 8, noZero: true},
	{name: "taglength", typ: optNum},
	{name: "tags", typ: optStr, dS: "tags"},
	{name: "term", typ: optStr},
	{name: "terse", typ: optBool},
	{name: "tildeop", typ: optBool},
	{name: "timeout", typ: optBool, dB: true},
	// tooltip* (GoVi GUI only) configure word tooltips in GoVi.app: tooltip is
	// the mode (off, hover, manual), tooltipdelay the hover delay in
	// milliseconds, and tooltipfile the definitions file (see gui/README.md).
	// Inert in terminal govi. Nothing shows until tooltipfile is set, so the
	// hover default is harmless out of the box.
	{name: "tooltip", typ: optStr, dS: "hover", govi: true},
	{name: "tooltipdelay", typ: optNum, dN: 500, govi: true},
	{name: "tooltipfile", typ: optStr, govi: true},
	{name: "ttywerase", typ: optBool},
	// unicode (govi only, default on): text input's ^X takes up to 6 hex
	// digits and enters that Unicode code point. Off, ^X works as nvi's: at
	// most 2 hex digits, entering a byte (0x80 or more as that raw byte).
	{name: "unicode", typ: optBool, dB: true, govi: true},
	{name: "verbose", typ: optBool},
	{name: "w1200", typ: optNum, noDisp: true},
	{name: "w300", typ: optNum, noDisp: true},
	{name: "w9600", typ: optNum, noDisp: true},
	{name: "warn", typ: optBool, dB: true},
	// Static default mirrors nvi (default lines - 1); Resize re-derives it
	// from the real geometry (applyWindowOption).
	{name: "window", typ: optNum, dN: 23},
	{name: "windowname", typ: optBool},
	{name: "wraplen", typ: optNum},
	{name: "wrapmargin", typ: optNum},
	{name: "wrapscan", typ: optBool, dB: true},
	{name: "writeany", typ: optBool},
	// writecopy (govi only, default 256): the largest text, in megabytes,
	// of which a write makes a safety copy in the recovery directory
	// before it truncates an existing file (D522, engine/writefile.go);
	// 0 makes none.
	{name: "writecopy", typ: optNum, dN: 256, govi: true},
}

// optAbbrevs is nvi's abbreviation list (common/options.c abbrev[]), plus
// govi's fg / bg. An abbreviation is looked up before the full names, so "to"
// is timeout although "to" is also a prefix of tildeop.
var optAbbrevs = map[string]string{
	"ai": "autoindent", "ap": "autoprint", "aw": "autowrite", "bf": "beautify",
	"co": "columns", "dir": "directory", "eb": "errorbells", "ed": "edcompatible",
	"ex": "exrc", "fe": "fileencoding", "ht": "hardtabs", "ic": "ignorecase",
	"ie": "inputencoding", "li": "lines", "modelines": "modeline", "nu": "number", "opt": "optimize",
	"para": "paragraphs", "re": "redraw", "ro": "readonly", "scr": "scroll",
	"sect": "sections", "sh": "shell", "slow": "slowopen", "sm": "showmatch",
	"smd": "showmode", "sw": "shiftwidth", "tag": "tags", "tl": "taglength",
	"to": "timeout", "ts": "tabstop", "tty": "term", "ttytype": "term",
	"w": "window", "wa": "writeany", "wi": "window", "wl": "wraplen",
	"wm": "wrapmargin", "ws": "wrapscan",
	"fg": "foreground", "bg": "background",
}

// optByName resolves a full option name to its definition.
var optByName = func() map[string]*optDef {
	m := make(map[string]*optDef, len(optDefs))
	for i := range optDefs {
		m[optDefs[i].name] = &optDefs[i]
	}
	return m
}()

// options holds the per-screen option values.
type options struct {
	b map[string]bool
	i map[string]int
	s map[string]string
	// di and ds are the defaults taken from the environment and the screen
	// size, in place of the table's (nvi opts_init stores them as the
	// defaults, so :set does not list them as changed).
	di map[string]int
	ds map[string]string
	// db holds the booleans whose default the host sets (bangcapture in a
	// host that cannot hand over a terminal).
	db map[string]bool
}

// setGeomDefault sets a numeric option derived from the screen size, and
// makes it the default too.
func (o options) setGeomDefault(name string, v int) {
	o.i[name] = v
	o.di[name] = v
}

func defaultOptions() options {
	o := options{b: map[string]bool{}, i: map[string]int{}, s: map[string]string{},
		di: map[string]int{}, ds: map[string]string{}, db: map[string]bool{}}
	for i := range optDefs {
		d := &optDefs[i]
		switch d.typ {
		case optBool:
			o.b[d.name] = d.dB
		case optNum:
			o.i[d.name] = d.dN
		case optStr:
			o.s[d.name] = d.dS
		}
	}
	// Environment-derived defaults, like nvi.
	// directory is $TMPDIR as it is, else /tmp (nvi opts_init).
	if dir := os.Getenv("TMPDIR"); dir != "" {
		o.s["directory"] = dir
	}
	if sh := os.Getenv("SHELL"); sh != "" {
		o.s["shell"] = sh
	}
	if term := os.Getenv("TERM"); term != "" {
		o.s["term"] = term
	}
	if cdpath := os.Getenv("CDPATH"); cdpath != "" {
		o.s["cdpath"] = cdpath
	} else {
		o.s["cdpath"] = ":"
	}
	// recdir follows GOTERM_ORACLE_PRESERVE as it is when the editor
	// starts, as nvi's opts_init reads it, not as it was when the program
	// was loaded: a test binary sets it in its TestMain, after the option
	// table was built.
	if d := os.Getenv("GOTERM_ORACLE_PRESERVE"); d != "" {
		o.s["recdir"] = d
	}
	for _, name := range []string{"directory", "shell", "term", "cdpath", "recdir"} {
		o.ds[name] = o.s[name]
	}
	return o
}

// clone returns a deep copy of o. A new split screen gets its own copy of the
// options so that per-screen settings (nvi keeps OPTION opts[] in each SCR) can
// diverge, while registers and maps stay shared.
func (o options) clone() options {
	n := options{
		b:  make(map[string]bool, len(o.b)),
		i:  make(map[string]int, len(o.i)),
		s:  make(map[string]string, len(o.s)),
		di: make(map[string]int, len(o.di)),
		ds: make(map[string]string, len(o.ds)),
		db: make(map[string]bool, len(o.db)),
	}
	for k, v := range o.db {
		n.db[k] = v
	}
	for k, v := range o.di {
		n.di[k] = v
	}
	for k, v := range o.ds {
		n.ds[k] = v
	}
	for k, v := range o.b {
		n.b[k] = v
	}
	for k, v := range o.i {
		n.i[k] = v
	}
	for k, v := range o.s {
		n.s[k] = v
	}
	return n
}

// SetBatchMode sets the options of ex batch mode (nvi -s, or ex with a
// script on standard input): as nvi's common/main.c does ("Ex batch mode
// option values"), autoprint, prompt, verbose and warn are turned off. Their
// defaults are not changed, so :set lists them as changed (D326). It also
// marks the session as a batch script, which shows no status line on
// entering a file, so the first :f still says "new file" (D335).
func (e *Engine) SetBatchMode() {
	e.batch = true
	e.SetExSilent()
}

// SetExSilent sets nvi's SC_EX_SILENT options (common/main.c, "Ex batch mode
// option values"): autoprint, prompt, verbose and warn go off. Their
// defaults are not changed, so :set lists them as changed (D326). Unlike
// SetBatchMode it does not mark a headless script: -s at a terminal is
// silent only (D485), so :vi enters vi and a/i/c still autoindent.
func (e *Engine) SetExSilent() {
	e.silent = true
	for _, name := range []string{"autoprint", "prompt", "verbose", "warn"} {
		e.scr.opts.b[name] = false
	}
}

// Accessors used by the rest of the engine.
func (o options) Bool(name string) bool  { return o.b[name] }
func (o options) Int(name string) int    { return o.i[name] }
func (o options) Str(name string) string { return o.s[name] }

// setUsage is nvi's usage line for :set (ex/ex_cmd.c C_SET).
const setUsage = "Usage: se[t] [option[=[value]]...] [nooption ...] [option? ...] [all]"

// setArgs splits a :set argument into words the way nvi does: ex/ex.c turns
// every backslash of a set command into the literal-next character, and
// ex/ex_argv.c argv_exp3 splits on blanks, an escape character quoting the
// character after it and itself being dropped. So "tags=a\ b" is one word,
// "a b", and "\\" is one backslash. An escape at the very end is dropped.
// The escape character here is ^V; setArgsEsc takes the editor's.
func setArgs(arg string) []string {
	return setArgsEsc(arg, func(r rune) bool { return r == 0x16 })
}

// setArgsEsc is setArgs with esc telling the escape characters: nvi's
// IS_ESCAPE, which is ^V or ^Q on the command line but only ^V in a startup
// file or :source (Engine.exEscape).
func setArgsEsc(arg string, esc func(rune) bool) []string {
	return splitExQuoted(arg, func(r rune) bool { return r == '\\' || esc(r) })
}

// setErrors is the list of messages one :set reports: nvi common/options.c
// opts_set reports an error for each bad argument and goes on with the rest.
// Error() joins them with newlines; runColon and the ex hosts show each as a
// message of its own.
type setErrors []string

func (s setErrors) Error() string { return strings.Join(s, "\n") }

// exSet implements :set (nvi ex/ex_set.c, common/options.c opts_set).
func (e *Engine) exSet(c *exCmd) error {
	// :set takes no address (nvi ex_cmd.c: C_SET has no E_ADDR flag).
	if c.addrCount > 0 {
		return fmt.Errorf("%s", setUsage)
	}
	args := setArgsEsc(c.arg, e.exEscape)
	if len(args) == 0 {
		e.showOptions(optsChanged, nil)
		return nil
	}
	return e.optsSet(args)
}

// optsSearch is nvi's opts_search: an abbreviation, then a full name, then a
// name that is the prefix of one and only one option. An ambiguous prefix
// finds nothing. govi's own options take no part in the prefix match.
func optsSearch(name string) *optDef {
	if full, ok := optAbbrevs[name]; ok {
		return optByName[full]
	}
	if d, ok := optByName[name]; ok {
		return d
	}
	if name == "" {
		return nil
	}
	var found *optDef
	for i := range optDefs {
		if !optDefs[i].govi && strings.HasPrefix(optDefs[i].name, name) {
			if found != nil {
				return nil
			}
			found = &optDefs[i]
		}
	}
	return found
}

// resolveOpt finds an option for the host-facing setters (SetStrOption).
func resolveOpt(name string) (*optDef, error) {
	if d := optsSearch(name); d != nil {
		return d, nil
	}
	return nil, fmt.Errorf("set: no %s option: 'set all' gives all option values", name)
}

// optsSet sets, clears and queries options as nvi's opts_set does: each word
// is "name", "noname", "name=value", "name?" (or "name" followed by a word
// "?"), or "all". An error in one word does not stop the others, but the
// command fails. The queried options are shown together at the end, in
// option order.
func (e *Engine) optsSet(args []string) error {
	o := &e.scr.opts
	var errs setErrors
	// msgs is every message in the order given, errs only those that make
	// the command fail: lisp's message does not (nvi f_lisp returns 0).
	var msgs setErrors
	fail := func(format string, a ...any) {
		// A quoted <newline> in a word shows as ^J; a line of its own
		// would be another message.
		m := strings.ReplaceAll(fmt.Sprintf(format, a...), "\n", "^J")
		errs = append(errs, m)
		msgs = append(msgs, m)
	}
	disp := optsNone
	selected := map[string]bool{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		// The historic vi dumped the options for each "all" in the list.
		if arg == "all" {
			disp = optsAll
			continue
		}
		name, val := arg, ""
		equals, qmark := false, false
		if j := strings.IndexAny(arg, "=?"); j >= 0 {
			if j == 0 {
				return fmt.Errorf("%s", setUsage)
			}
			name, val = arg[:j], arg[j+1:]
			equals, qmark = arg[j] == '=', arg[j] == '?'
		}
		turnoff := false
		d := optsSearch(name)
		if d == nil && strings.HasPrefix(name, "no") {
			turnoff = true
			name = name[2:]
			d = optsSearch(name)
		}
		if d == nil {
			fail("set: no %s option: 'set all' gives all option values", name)
			continue
		}
		// Historically, the question mark could be a separate argument.
		if !equals && !qmark && i+1 < len(args) && args[i+1] == "?" {
			i++
			qmark = true
		}
		switch d.typ {
		case optBool:
			// nvi refuses "nosecure" with secure off as well, and so
			// stops in the middle of the file its own :mkexrc wrote.
			// With nothing to turn off govi takes it (D128).
			if (d.noUnset && o.b[d.name] || d.name == "bangcapture" && e.bangCaptureForced()) && turnoff {
				fail("set: the %s option may not be turned off", name)
				continue
			}
			if d.noSet && !turnoff {
				fail("set: the %s option may never be turned on", name)
				continue
			}
			if equals {
				fail("set: [no]%s option doesn't take a value", name)
				continue
			}
			if qmark {
				if disp == optsNone {
					disp = optsSelected
				}
				selected[d.name] = true
				continue
			}
			// Nothing happens if the value is unchanged.
			if o.b[d.name] == !turnoff {
				if d.name == "readonly" {
					e.afterOptSet(d) // on for the file only, until now
				}
				if d.name == "gopls" {
					e.goplsOptSet() // :gopls may have started one with the option off
				}
				continue
			}
			o.b[d.name] = !turnoff
			if d.name == "lisp" {
				// nvi f_lisp, on any change of the value (D398).
				msgs = append(msgs, lispMsg)
			}
		case optNum:
			if turnoff {
				fail("set: %s option isn't a boolean", name)
				continue
			}
			if qmark || !equals {
				if disp == optsNone {
					disp = optsSelected
				}
				selected[d.name] = true
				continue
			}
			n, msg := parseOptNum(name, val)
			if msg != "" {
				fail("%s", msg)
				continue
			}
			if d.noZero && n == 0 {
				fail("set: the %s option may never be set to 0", name)
				continue
			}
			if o.i[d.name] == n {
				continue
			}
			if msg := checkOptNum(d.name, n); msg != "" {
				fail("%s", msg)
				continue
			}
			o.i[d.name] = n
		case optStr:
			if turnoff {
				fail("set: %s option isn't a boolean", name)
				continue
			}
			if qmark || !equals {
				if disp == optsNone {
					disp = optsSelected
				}
				selected[d.name] = true
				continue
			}
			canon, err := canonOptStr(d.name, val)
			if err != nil {
				fail("%s", err.Error())
				continue
			}
			if o.s[d.name] == canon {
				continue
			}
			o.s[d.name] = canon
		}
		e.afterOptSet(d)
	}
	var out []string
	if disp != optsNone {
		out = e.optsDump(disp, selected)
		if len(out) == 0 && e.scr.mode == ModeExText {
			out = []string{""} // only options that are never listed
		}
	}
	if len(errs) == 0 {
		for _, m := range msgs {
			e.msgErr(m)
		}
		e.showLines(out)
		return nil
	}
	errs = msgs
	// nvi shows the list right after the error messages; on the screen the
	// list goes on from the end of the last message (vs_output lcontinue).
	if e.scr.mode != ModeExText && !e.startup {
		e.outAfterMsgs = append(e.outAfterMsgs, out...)
		return errs
	}
	if len(out) == 0 {
		return errs
	}
	// In ex the messages are written now, ahead of the list (D542); the
	// command still fails.
	for _, m := range msgs {
		e.msgErr(m)
	}
	e.showLines(out)
	return errQuiet
}

// lispMsg is nvi's f_lisp message (common/options_f.c), given whenever the
// lisp option changes: govi does not implement lisp either.
const lispMsg = "The lisp option is not implemented"

// SetLispArg applies the -l flag before the startup files, as nvi's
// opts_init does: lisp and showmatch are set. f_lisp's message is queued
// before any screen exists; nvi's ex prints it ahead of the file's status
// line and vi never shows it, so it is kept only when ex is true (D398).
func (e *Engine) SetLispArg(ex bool) {
	o := &e.scr.opts
	o.b["lisp"], o.b["showmatch"] = true, true
	if ex {
		e.exStartMsgs = append(e.exStartMsgs, lispMsg)
	}
}

// TakeExStartMessages returns and clears the messages queued before any
// screen existed (SetLispArg), which ex mode prints before the first prompt.
func (e *Engine) TakeExStartMessages() []string {
	m := e.exStartMsgs
	e.exStartMsgs = nil
	return m
}

// msgErr shows an error message from a command that does not fail (nvi
// msgq M_ERR from a function that returns 0): with the startup messages
// during the startup sources, on the ex output in ex, otherwise on the
// message line. It carries the place of a command run from a source.
func (e *Engine) msgErr(m string) {
	m = e.msgWhere() + m
	switch {
	case e.startup:
		e.startupError(m)
	case e.scr.mode == ModeExText:
		e.exEchoMsg(m, MsgError)
	default:
		e.scr.msg, e.scr.msgKind = m, MsgError
	}
}

// msgErrQueued is msgErr for a command that goes on to set a message of its
// own: in vi the error is queued ahead of it, so both are shown, in order,
// as nvi shows every message it queued.
func (e *Engine) msgErrQueued(m string) {
	if e.startup || e.scr.mode == ModeExText {
		e.msgErr(m)
		return
	}
	e.queueMsg()
	e.msgErr(m)
	e.queueMsg()
}

// msgInfoQueued is msgErrQueued for an informative message (nvi M_INFO): it
// carries no place, and a silent session drops it.
func (e *Engine) msgInfoQueued(m string) {
	switch {
	case e.batch || e.exSilent || e.silent:
	case e.startup:
		e.startupLine(m, false)
	case e.scr.mode == ModeExText:
		e.exEchoMsg(m, MsgInfo)
	default:
		if e.scr.msg != e.statusMsg {
			e.queueMsg()
		}
		e.msgQueue = append(e.msgQueue, queuedMsg{m, MsgInfo})
	}
}

// parseOptNum parses a numeric option value as nvi's opts_set does: it must
// start with a digit, is read in base 10 as an unsigned number, and may not
// have trailing garbage. The second result is the error message, if any.
func parseOptNum(name, val string) (int, string) {
	illegal := fmt.Sprintf("set: %s option: %s is an illegal number", name, val)
	if val == "" || val[0] < '0' || val[0] > '9' {
		return 0, illegal
	}
	end := 0
	for end < len(val) && val[end] >= '0' && val[end] <= '9' {
		end++
	}
	if rest := val[end:]; strings.TrimLeft(rest, " \t") != "" {
		return 0, illegal
	}
	n, err := strconv.ParseUint(val[:end], 10, 64)
	if err != nil || n > math.MaxInt {
		return 0, fmt.Sprintf("set: %s option: %s: value overflow", name, val)
	}
	return int(n), ""
}

// checkOptNum is the value check nvi's option functions make before a
// numeric option changes (common/options_f.c f_columns, f_lines).
func checkOptNum(name string, n int) string {
	switch name {
	case "columns":
		if n < 20 {
			return "Screen columns too small, less than 20"
		}
		if n > 500 {
			return "Screen columns too large, greater than 500"
		}
	case "lines":
		if n < 1 {
			return "Screen lines too small, less than 1"
		}
		if n > 500 {
			return "Screen lines too large, greater than 500"
		}
	}
	return ""
}

// canonOptStr checks a new string option value and returns the value to
// store: nvi's f_paragraph / f_section, and govi's own refresh, mode and
// tooltip values.
func canonOptStr(name, val string) (string, error) {
	switch name {
	case "refresh":
		return canonRefresh(val)
	case "mode":
		return canonSelectionMode(val)
	case "tooltip":
		return canonTooltipMode(val)
	case "paragraphs":
		if len(val)%2 != 0 {
			return "", fmt.Errorf("The paragraph option must be in two character groups")
		}
	case "sections":
		if len(val)%2 != 0 {
			return "", fmt.Errorf("The section option must be in two character groups")
		}
	}
	return val, nil
}

// afterOptSet repaints when an option change affects display layout (nvi
// f_reformat for tabstop).
func (e *Engine) afterOptSet(d *optDef) {
	switch d.name {
	case "altwerase", "ttywerase":
		// The two are exclusive: turning one on turns the other off (nvi
		// common/options_f.c f_altwerase, f_ttywerase).
		other := "ttywerase"
		if d.name == "ttywerase" {
			other = "altwerase"
		}
		if e.scr.opts.b[d.name] {
			e.scr.opts.b[other] = false
		}
	case "readonly":
		// It stays for the files this screen opens next (nvi f_readonly).
		e.scr.readonlySet = e.scr.opts.b["readonly"]
	case "secure":
		// secure is global in nvi (OPT_GLOBAL, common/options.c opts_init):
		// setting it in one screen sets it in every screen, displayed or
		// in the background.
		v := e.scr.opts.b["secure"]
		for _, s := range e.screens {
			s.opts.b["secure"] = v
		}
		for _, s := range e.bg {
			s.opts.b["secure"] = v
		}
	case "windowname":
		// The terminal has one title: nvi keeps a single CL_RENAME_OK flag
		// for all its screens (cl/cl_term.c cl_optchange), so setting the
		// option in one screen sets it in every screen.
		v := e.scr.opts.b["windowname"]
		for _, s := range e.screens {
			s.opts.b["windowname"] = v
		}
		for _, s := range e.bg {
			s.opts.b["windowname"] = v
		}
		e.fe.Render(e.curView(), ChangeSet{Full: true})
	case "gopls":
		e.goplsOptSet()
	case "noprint", "print", "octal":
		// The memoized display lines were built with the old names (nvi
		// f_print: v_key_ilookup, then reformat the screen).
		clear(e.scr.dlCache)
		e.fe.Render(e.curView(), ChangeSet{Full: true})
	case "tabstop", "list", "number", "shiftwidth", "foreground", "background", "ruler", "showmode":
		e.fe.Render(e.curView(), ChangeSet{Full: true})
	case "lines", "columns":
		// nvi cl_optchange: a new lines or columns value restarts the
		// screen at that size (vi/vi.c v_init sizes it from O_LINES and
		// O_COLUMNS). Before the first Resize there is no screen yet.
		if e.termH > 0 {
			e.resizeToOptions()
		}
	case "window":
		// nvi f_window clamps to O_LINES-1 (at least 1). Before the first
		// Resize the screen's row count is still 0; the lines option is
		// the size opts_init read (SetStartupSize).
		s := e.scr
		limit := s.rows
		if limit < 1 {
			limit = s.opts.Int("lines") - 1
			if limit < 1 {
				limit = 1
			}
		}
		if w := s.opts.i["window"]; w > limit {
			s.opts.i["window"] = limit
		} else if w < 1 {
			s.opts.i["window"] = 1
		}
		// The vi map (and hence ^F/^B) uses the new size immediately.
		s.winUserSet = true
		s.mapRows = s.windowVal()
		s.minMapRows = s.mapRows
		s.scrollToCursor()
		e.fe.Render(e.curView(), ChangeSet{Full: true})
	}
}

// resizeToOptions lays the screen out at the size the lines and columns
// options give, as if the terminal had that size; rows past it stay blank.
// The options keep the values set (lines=1 still shows one text row and the
// status line), and their defaults stay the terminal's, so :set lists them as
// changed. The next real terminal resize sets them back.
func (e *Engine) resizeToOptions() {
	o := e.scr.opts
	lines, cols := o.i["lines"], o.i["columns"]
	dl, dc := o.di["lines"], o.di["columns"]
	e.Resize(max(lines-1, 1), cols)
	e.scr.applyWindowOption() // also when the size is the one there was
	// nvi f_lines: the ^D / ^U size becomes (lines - 1) / 2.
	e.scr.defScroll = max((lines-1)/2, 1)
	for _, s := range e.screens {
		s.opts.i["lines"], s.opts.i["columns"] = lines, cols
		s.opts.di["lines"], s.opts.di["columns"] = dl, dc
	}
}

// SetStrOption sets a string option (host defaults before LoadStartup).
func (e *Engine) SetStrOption(name, value string) error {
	e.endPaused()
	d, err := resolveOpt(name)
	if err != nil {
		return err
	}
	if d.typ != optStr {
		return fmt.Errorf("set: %s is not a string option", d.name)
	}
	if d.name == "refresh" {
		canon, err := canonRefresh(value)
		if err != nil {
			return err
		}
		value = canon
	} else if d.name == "mode" {
		canon, err := canonSelectionMode(value)
		if err != nil {
			return err
		}
		value = canon
	} else if d.name == "tooltip" {
		canon, err := canonTooltipMode(value)
		if err != nil {
			return err
		}
		value = canon
	}
	e.scr.opts.s[d.name] = value
	return nil
}

// StrOption returns a string option's current value.
func (e *Engine) StrOption(name string) string { return e.scr.opts.Str(name) }

// IntOption returns a numeric option's current value (GUI hosts read
// tooltipdelay this way).
func (e *Engine) IntOption(name string) int { return e.scr.opts.Int(name) }

// SetStartupWindow records the -w command-line size for the window option
// before the host has reported the terminal geometry (when the :set clamp
// against the still-default rows would corrupt it). The first Resize clamps
// and applies it via applyWindowOption, like nvi parsing "window=size" from
// the command line before screen init.
func (e *Engine) SetStartupWindow(n int) {
	if n < 1 {
		n = 1
	}
	e.scr.opts.i["window"] = n
	e.scr.winUserSet = true
}

// optDisplay formats one option as nvi's opts_print does: "name"/"noname"
// for booleans, name=value for numbers, name="value" for strings (the value
// as it is, unquoted).
func (e *Engine) optDisplay(d *optDef) string {
	o := &e.scr.opts
	switch d.typ {
	case optBool:
		if o.b[d.name] {
			return d.name
		}
		return "no" + d.name
	case optNum:
		return fmt.Sprintf("%s=%d", d.name, o.i[d.name])
	default:
		val := o.s[d.name]
		if d.name == "refresh" {
			val = formatRefresh(val)
		} else if d.name == "mode" {
			val = formatSelectionMode(val)
		} else if d.name == "tooltip" {
			val = formatTooltipMode(val)
		}
		return fmt.Sprintf("%s=\"%s\"", d.name, val)
	}
}

// isDefault reports whether option d currently holds its default value.
func (e *Engine) isDefault(d *optDef) bool { return e.scr.opts.isDefault(d) }

func (o options) isDefault(d *optDef) bool {
	switch d.typ {
	case optBool:
		if v, ok := o.db[d.name]; ok {
			return o.b[d.name] == v
		}
		return o.b[d.name] == d.dB
	case optNum:
		if v, ok := o.di[d.name]; ok {
			return o.i[d.name] == v
		}
		return o.i[d.name] == d.dN
	default:
		if v, ok := o.ds[d.name]; ok {
			return o.s[d.name] == v
		}
		return o.s[d.name] == d.dS
	}
}

// optsDisp selects the options showOptions lists (nvi enum optdisp).
type optsDisp int

const (
	optsNone     optsDisp = iota
	optsChanged           // :set -- the options changed from their defaults
	optsAll               // :set all
	optsSelected          // :set name? ... -- the options queried
)

// showOptions shows the options optsDump lists.
func (e *Engine) showOptions(which optsDisp, selected map[string]bool) {
	e.showLines(e.optsDump(which, selected))
}

// showLines shows command output: a single line goes to the message line
// (nvi vs_msg), more open the output overlay.
func (e *Engine) showLines(out []string) {
	switch {
	case len(out) == 0:
	case len(out) == 1:
		e.printLine(out[0])
	default:
		e.showOutput(out)
	}
}

// optsDump lists options as nvi's opts_dump does (common/options.c): the
// options that fit in a column are listed column by column, in option order,
// on STANDARD_TAB (6) boundaries; the rest follow one per line.
func (e *Engine) optsDump(which optsDisp, selected map[string]bool) []string {
	cols := e.scr.cols
	if cols < 1 {
		cols = 80
	}
	// Find a column width, testing from 10 columns down to 1 (the & ^5 is
	// nvi's "& ~(STANDARD_TAB - 1)" with STANDARD_TAB 6).
	const stdTab = 6
	colwidth, numcols := 0, 0
	for numcols = 10; numcols > 1; numcols-- {
		colwidth = cols / numcols &^ (stdTab - 1)
		if colwidth >= 10 {
			colwidth = (colwidth + stdTab) &^ (stdTab - 1)
			numcols = cols / colwidth
			break
		}
		colwidth = 0
	}

	type shown = optShown
	var opts []shown
	for i := range optDefs {
		d := &optDefs[i]
		if d.noDisp {
			continue
		}
		switch which {
		case optsChanged:
			// term is always shown (nvi OPT_ADISP).
			if d.name != "term" && e.isDefault(d) {
				continue
			}
		case optsSelected:
			if !selected[d.name] {
				continue
			}
		}
		disp := e.optDisplay(d)
		// nvi's length leaves out the '=' of a number.
		curlen := len(disp)
		if d.typ == optNum {
			curlen--
		}
		opts = append(opts, shown{name: d.name, disp: disp, fits: curlen <= colwidth-2})
	}
	// The "no" of a boolean that is off does not count: options sort on
	// their names. nvi's table has escapetime ahead of errorbells.
	key := func(o shown) string {
		if o.name == "escapetime" {
			return "errorb"
		}
		return o.name
	}
	sort.Slice(opts, func(i, j int) bool { return key(opts[i]) < key(opts[j]) })

	// The options nvi lists come first, laid out as nvi lays them out; the
	// options it does not show follow as a listing of their own, so that
	// the nvi part reads (and pages) as nvi's does.
	var nviOpts, extra []shown
	for _, o := range opts {
		if optNotInNvi(o.name) {
			extra = append(extra, o)
		} else {
			nviOpts = append(nviOpts, o)
		}
	}
	out := optsColumns(nviOpts, colwidth, numcols)
	out = append(out, optsColumns(extra, colwidth, numcols)...)
	// On the screen a control character in a value shows as ^X (nvi names
	// each character of a message) and a <tab> as one space (vi/vs_msg.c
	// vs_output; D425); the padding above counted each as one, as nvi does.
	if e.scr.mode != ModeExText {
		for i, l := range out {
			out[i] = FormatVisibleControls([]rune(strings.ReplaceAll(l, "\t", " ")))
		}
	}
	return out
}

// optNotInNvi reports an option nvi's :set does not list: govi's own
// options (the govi field), and the encodings (nvi lists them only when built with wide
// character support).
func optNotInNvi(name string) bool {
	switch name {
	case "fileencoding", "inputencoding":
		return true
	}
	d := optByName[name]
	return d != nil && d.govi
}

// optShown is an option as optsDump lists it.
type optShown = struct {
	name string
	disp string
	fits bool
}

// optsColumns lays options out as nvi's opts_dump does: those that fit in a
// column column by column, then the others one per line.
func optsColumns(opts []optShown, colwidth, numcols int) []string {
	var short, long []string
	for _, o := range opts {
		if o.fits {
			short = append(short, o.disp)
		} else {
			long = append(long, o.disp)
		}
	}
	var out []string
	if n := len(short); n > 0 {
		numrows := 1
		if n > numcols {
			numrows = (n + numcols - 1) / numcols
		}
		for row := 0; row < numrows; row++ {
			var b strings.Builder
			for base := row; ; {
				s := short[base]
				b.WriteString(s)
				if base += numrows; base >= n {
					break
				}
				b.WriteString(strings.Repeat(" ", colwidth-len(s)))
			}
			out = append(out, b.String())
		}
	}
	return append(out, long...)
}
