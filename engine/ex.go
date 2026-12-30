package engine

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ex command parsing and dispatch. This corresponds to nvi's ex parser and
// command table (ex/ex.c, ex/ex_cmd.c). Like the vi machine it lives in the
// engine package because it operates directly on the screen/buffer state; the
// Frontend/View embedding boundary is unaffected.

// exCmd is a parsed ex command ready to execute.
type exCmd struct {
	addr1, addr2 int64 // resolved 1-based line addresses
	addrCount    int   // number of addresses the user supplied (0, 1, 2)
	col2         int   // the column of addr2 (nvi MARK.cno): 0 for a number or $, the mark's for 'x, else the cursor's
	dollar       bool  // the only address is "$" itself
	absAddr      bool  // an address was "non-relative" (number, $, 'mark, /?): sets ''
	force        bool  // the ! flag
	buffer       rune  // register name, or 0
	arg          string
	argBlank     bool // a blank came before arg
	def          *exCmdDef
	newScreen    bool   // command was given capitalized: act in a new split screen
	pipeRest     string // text after an unescaped '|' separator, run as the next command
	autoprint    bool   // handler requests autoprint for this invocation (the
	// range form of :!, nvi ex_bang setting E_AUTOPRINT dynamically)
	noBang bool // run for vi's ZZ, which has no ! form (nvi v_zexit: no FS_POSSIBLE)
	// flags are the print flags and line offset given after the arguments
	// (nvi's "1" syntax: E_C_HASH, E_C_LIST, E_C_PRINT, flagoff).
	flags exFlags
	// plus is set when the command (edit, ex, next, vsplit, vi-mode visual)
	// was given a "+cmd" first argument, and plusCmd is that command, ""
	// for a bare "+" (see parseArgPipe and plusLine).
	plus    bool
	plusCmd string
	// leadFlags: the flags came right after the name (":dl", ":2dp#"):
	// nvi's delete then reads flags before the buffer ("1bca1", ex.c).
	leadFlags bool
}

// exFlags are the "+ - ^ # l p" flags of an ex command (nvi ex/ex.c ex_cmd,
// the "1" case). # l p print the new current line after the command in ex
// mode; + and - (or ^) move the current line by one each.
type exFlags struct {
	hash, list, print bool
	off               int64
}

func (f exFlags) printing() bool { return f.hash || f.list || f.print }

// takeFlags parses the flags argument s of c: blanks, a run of flag
// characters, and blanks. It reports false when anything else is left, which
// is nvi's usage error ("2p l #" stops at the blank after "l").
func (c *exCmd) takeFlags(s string) bool {
	s = strings.TrimLeft(s, " \t")
	i := 0
loop:
	for ; i < len(s); i++ {
		switch s[i] {
		case '+':
			c.flags.off++
		case '-', '^':
			c.flags.off--
		case '#':
			c.flags.hash = true
		case 'l':
			c.flags.list = true
		case 'p':
			c.flags.print = true
		default:
			break loop
		}
	}
	return strings.TrimLeft(s[i:], " \t") == ""
}

// overrideHint is the "; use ! to override" tail of nvi's write refusals,
// left off when the command has no ! form (ZZ; common/exf.c FS_POSSIBLE).
func (c *exCmd) overrideHint() string {
	if c.noBang {
		return ""
	}
	return overrideHintText
}

// overrideHintText ends a refusal that ! overrides (nvi FS_POSSIBLE).
const overrideHintText = "; use ! to override"

// exCmdDef describes one ex command: its full name, how it is looked up, and
// its handler.
type exCmdDef struct {
	full string
	// nvi is the command's name in nvi's table (ex/ex_cmd.c) when it is not
	// full: "s" for substitute, "v" for vglobal; "-" for a command nvi does
	// not have.
	nvi string
	// extMin: a name nvi's lookup does not find is also taken as this
	// command when it is a prefix of full at least extMin long (":sub",
	// ":vg", ":gui", ":vr"). 0: no such extension.
	extMin    int
	summary   string // short description for :exusage
	usage     string // usage template for :exusage cmd
	fn        func(*Engine, *exCmd) error
	newScreen bool // capable of acting in a new screen when capitalized (nvi E_NEWSCREEN)
	bang      bool // takes a '!' force flag: a '!' in nvi's syntax string (ex/ex_cmd.c)
	viOnly    bool // meaningful only in vi: an error on the ex screen (nvi E_VIONLY)
	autoprint bool // print the new current line afterward in ex mode (nvi E_AUTOPRINT)
	// wholeLine: '|' is not a command separator for this command -- it takes the
	// rest of the line (nvi: !, global and v; read/write are this way only for
	// their '!' filter form, handled in code). substArg: the argument begins
	// with a delimited RE (s), so '|' inside the RE is literal and only a '|'
	// after the flags splits. See parseArgPipe.
	wholeLine bool
	substArg  bool
	// mapArg: the argument keeps its trailing blanks and its ^V quotes (but
	// the one before a '|'); the command splits it into words itself (nvi
	// syntax "W", see splitMapWords).
	mapArg bool
	// gopls: the command is known only while the gopls option is on (govi's
	// :gr and its like; lookupName).
	gopls bool
	addr  exAddr // the address forms the command takes (nvi E_ADDR*)
}

// exAddr is the address form an ex command takes: nvi's E_ADDR* command flags
// (ex/ex.h, ex/ex_cmd.c). checkAddrs uses it to default and verify a
// command's addresses the way nvi does.
type exAddr uint8

const (
	addr1       exAddr = 1 << iota // E_ADDR1: one address, default the current line
	addr2                          // E_ADDR2: two addresses, default the current line
	addr2All                       // E_ADDR2_ALL: two addresses, default the whole file
	addr2None                      // E_ADDR2_NONE: two addresses, default no lines
	addrZero                       // E_ADDR_ZERO: 0 is a legal address
	addrZeroDef                    // E_ADDR_ZERODEF: an empty file's default address is 0
)

// exCmds is populated in init() rather than as a static initializer: some
// command handlers (global) call back into exExecute -> findCmd -> exCmds, and
// a static initializer would form an initialization cycle.
var exCmds []exCmdDef

func init() {
	exCmds = []exCmdDef{
		// nvi's command table order (ex/ex_cmd.c): findCmd takes the first
		// command whose name starts with what was typed, as nvi's
		// ex_comm_search does, so ":h" is help, ":b" bg and ":ch" change.
		// open, perl, perldo, script and tcl are not here (D135): their
		// names are unknown commands in govi.
		// ^D scrolls: it prints the scroll option's number of lines after
		// the current one (nvi C_SCROLL, ex_pr). Ex reads it as the command
		// when ^D is typed at the start of the ":" line.
		{full: "\x04", fn: (*Engine).exScroll, addr: addr2},
		{full: "!", fn: (*Engine).exBang, wholeLine: true, addr: addr2None},
		{full: "#", fn: (*Engine).exNumber, addr: addr2},
		{full: "&", fn: (*Engine).exAmp, addr: addr2 | addrZero},
		{full: "*", fn: (*Engine).exAt},
		{full: "<", fn: (*Engine).exShiftLeft, autoprint: true, addr: addr2},
		{full: "=", fn: (*Engine).exLineNumber, addr: addr1 | addrZero | addrZeroDef},
		{full: ">", fn: (*Engine).exShiftRight, autoprint: true, addr: addr2},
		{full: "@", fn: (*Engine).exAt, addr: addr2},
		{full: "append", bang: true, fn: (*Engine).exAppend, addr: addr1 | addrZero | addrZeroDef},
		{full: "abbreviate", fn: (*Engine).exAbbreviate, mapArg: true},
		{full: "args", fn: (*Engine).exArgs},
		{full: "bg", fn: (*Engine).exBg, viOnly: true},
		{full: "change", bang: true, fn: (*Engine).exChange, addr: addr2 | addrZeroDef},
		{full: "cd", bang: true, fn: (*Engine).exCd},
		{full: "chdir", bang: true, fn: (*Engine).exCd},
		{full: "copy", fn: (*Engine).exCopy, autoprint: true, addr: addr2},
		{full: "cscope", bang: true, fn: (*Engine).exCscope},
		{full: "delete", fn: (*Engine).exDelete, autoprint: true, addr: addr2},
		{full: "display", fn: (*Engine).exDisplay},
		{full: "edit", fn: (*Engine).exEdit, newScreen: true},
		{full: "ex", fn: (*Engine).exEdit, newScreen: true}, // nvi: :ex is an alias of :edit (both are ex_edit)
		{full: "exusage", fn: (*Engine).exExusage},
		{full: "file", fn: (*Engine).exFile},
		{full: "fg", fn: (*Engine).exFg, newScreen: true, viOnly: true},
		{full: "global", bang: true, fn: (*Engine).exGlobal, wholeLine: true, addr: addr2All},
		{full: "gc", nvi: "-", extMin: 2, bang: true, fn: goplsCmd("callers"), newScreen: true, gopls: true},
		{full: "gd", nvi: "-", extMin: 2, bang: true, fn: goplsCmd("definition"), newScreen: true, gopls: true},
		{full: "gi", nvi: "-", extMin: 2, bang: true, fn: goplsCmd("implementations"), newScreen: true, gopls: true},
		{full: "gopls", nvi: "-", extMin: 3, bang: true, fn: (*Engine).exGopls, newScreen: true},
		{full: "gr", nvi: "-", extMin: 2, bang: true, fn: goplsCmd("references"), newScreen: true, gopls: true},
		{full: "gui", nvi: "-", extMin: 3, fn: (*Engine).exGui},
		{full: "help", fn: (*Engine).exHelp},
		{full: "insert", bang: true, fn: (*Engine).exInsert, addr: addr1 | addrZero | addrZeroDef},
		{full: "join", bang: true, fn: (*Engine).exJoin, autoprint: true, addr: addr2},
		{full: "k", fn: (*Engine).exMark, addr: addr1},
		{full: "list", fn: (*Engine).exList, addr: addr2},
		{full: "move", fn: (*Engine).exMove, autoprint: true, addr: addr2},
		{full: "mark", fn: (*Engine).exMark, addr: addr1},
		{full: "map", bang: true, fn: (*Engine).exMap, mapArg: true},
		{full: "mkexrc", bang: true, fn: (*Engine).exMkexrc},
		{full: "next", bang: true, fn: (*Engine).exNext, newScreen: true},
		{full: "number", fn: (*Engine).exNumber, addr: addr2},
		{full: "print", fn: (*Engine).exPrint, addr: addr2},
		{full: "preserve", fn: (*Engine).exPreserve},
		{full: "previous", bang: true, fn: (*Engine).exPrev, newScreen: true},
		{full: "put", fn: (*Engine).exPut, autoprint: true, addr: addr1 | addrZero | addrZeroDef},
		{full: "quit", bang: true, fn: (*Engine).exQuit},
		{full: "read", fn: (*Engine).exRead, addr: addr1 | addrZero | addrZeroDef},
		{full: "recover", bang: true, fn: (*Engine).exRecover},
		{full: "resize", fn: (*Engine).exResize, viOnly: true},
		{full: "rewind", bang: true, fn: (*Engine).exRewind},
		{full: "substitute", nvi: "s", extMin: 3, fn: (*Engine).exSubstitute, substArg: true, addr: addr2 | addrZero},
		{full: "set", fn: (*Engine).exSet},
		{full: "shell", fn: (*Engine).exShell},
		{full: "source", fn: (*Engine).exSource},
		{full: "stop", bang: true, fn: (*Engine).exStop},
		{full: "suspend", bang: true, fn: (*Engine).exStop},
		{full: "t", fn: (*Engine).exCopy, autoprint: true, addr: addr2},
		{full: "tag", bang: true, fn: (*Engine).exTag, newScreen: true},
		{full: "tagnext", bang: true, fn: (*Engine).exTagNext},
		{full: "tagpop", bang: true, fn: (*Engine).exTagPop},
		{full: "tagprev", bang: true, fn: (*Engine).exTagPrev},
		{full: "tagtop", bang: true, fn: (*Engine).exTagTop},
		{full: "tn", nvi: "-", extMin: 2, bang: true, fn: (*Engine).exTagNext},
		{full: "tp", nvi: "-", extMin: 2, bang: true, fn: (*Engine).exTagPrev},
		{full: "undo", fn: (*Engine).exUndo, autoprint: true},
		{full: "unabbreviate", fn: (*Engine).exUnabbreviate},
		{full: "unmap", bang: true, fn: (*Engine).exUnmap, mapArg: true},
		{full: "vglobal", nvi: "v", extMin: 2, fn: (*Engine).exVglobal, wholeLine: true, addr: addr2All},
		{full: "version", fn: (*Engine).exVersion},
		{full: "visual", fn: (*Engine).exVisual, newScreen: true, addr: addr1 | addrZeroDef},
		{full: "viusage", fn: (*Engine).exViusage},
		{full: "vresize", nvi: "-", extMin: 2, fn: (*Engine).exVresize, viOnly: true},
		{full: "vsplit", fn: (*Engine).exVsplit, viOnly: true},
		{full: "write", bang: true, fn: (*Engine).exWrite, addr: addr2All | addrZeroDef},
		{full: "wn", bang: true, fn: (*Engine).exWriteNext, addr: addr2All | addrZeroDef},
		{full: "wq", bang: true, fn: (*Engine).exWriteQuit, addr: addr2All | addrZeroDef},
		{full: "xit", bang: true, fn: (*Engine).exXit, addr: addr2All | addrZeroDef},
		{full: "yank", fn: (*Engine).exYank, addr: addr2},
		{full: "z", fn: (*Engine).exZ, addr: addr1},
		{full: "~", fn: (*Engine).exTilde, addr: addr2 | addrZero},
	}
}

// errSilent fails an ex command without a message: the command already rang
// the bell (an nvi M_BERR message in vi mode without verbose).
var errSilent = errors.New("")

// berr fails an ex command with an nvi M_BERR message (common/msg.c msgq):
// in vi mode it only rings the bell, unless the verbose option is set.
func (e *Engine) berr(msg string) error {
	if e.scr.mode != ModeExText && !e.scr.opts.Bool("verbose") {
		e.berrBell()
		return errSilent
	}
	return errors.New(msg)
}

// errQuiet fails an ex command with no message of its own: an M_INFO message
// nvi drops in a script (SC_EX_SILENT, common/msg.c msgq), or a vi read
// filter whose utility exited nonzero (ex_filter.c, D329). The command still
// fails: a script stops, the commands it discards are still reported, and
// in vi the rest of a map is thrown away.
var errQuiet = errors.New("")

// errVisualNoTerm fails :visual in a :global of a batch script: nvi runs vi
// there and then, which fails with no terminal, and neither its message nor
// a "pending commands discarded" is shown (D337).
var errVisualNoTerm = errors.New("")

// infoFail fails an ex command with an nvi M_INFO message, which a script's
// silent mode (nvi SC_EX_SILENT, set by -s or a script on standard input)
// does not show; the command fails all the same (D321).
func (e *Engine) infoFail(msg string) error {
	if e.silentNow() {
		return errQuiet
	}
	return &infoErr{msg}
}

// infoErr is a failure reported with an nvi M_INFO message: shown like an
// informational message (not in inverse video, D304), but the command fails.
type infoErr struct{ msg string }

func (e *infoErr) Error() string { return e.msg }

// msgKindOf is the kind of the first message of an ex command's error:
// MsgInfo for an infoFail, in a :source'd file too, else MsgError. Any further
// messages (the pending-commands report) are errors.
func msgKindOf(err error) MessageKind {
	if s, ok := err.(*SourceError); ok {
		err = s.Err
	}
	if d, ok := err.(*discardErr); ok {
		err = d.err
	}
	if _, ok := err.(*infoErr); ok {
		return MsgInfo
	}
	return MsgError
}

// pendingDiscardedMsg is nvi's report that a failed ex command discarded the
// commands still queued after it (ex/ex.c ex_cmd, "092|Ex command failed:
// pending commands discarded"). It is an M_BERR message: in vi it only rings
// the bell, unless the verbose option is set.
const pendingDiscardedMsg = "Ex command failed: pending commands discarded"

// discardErr is the error of an ex command that failed with more commands
// pending: the rest of a '|' line, a :global body still to run on other
// lines, the rest of a :source'd file, or an ex @ buffer (nvi ex_cmd's err:
// label tests save_cmdlen and the command queue). Its text is the command's
// error, then pendingDiscardedMsg on a line of its own.
type discardErr struct{ err error }

func (d *discardErr) Error() string {
	if d.err == errQuiet {
		return pendingDiscardedMsg
	}
	return d.err.Error() + "\n" + pendingDiscardedMsg
}
func (d *discardErr) Unwrap() error { return d.err }

// withDiscard marks err as having discarded pending commands, once. An
// interrupt or a silent failure is left as it is.
func withDiscard(err error) error {
	var d *discardErr
	if err == nil || err == errSilent || err == errVisualNoTerm || errors.Is(err, errInterrupted) || errors.As(err, &d) {
		return err
	}
	return &discardErr{err}
}

// withDiscard is the function withDiscard, but at startup, on the colon line
// and at ex's prompt an interrupt is marked too. Ex reports the discarded
// commands (intrDiscardMsg, D631); vi only rings the bell for them (runColon).
func (e *Engine) withDiscard(err error) error {
	var d *discardErr
	if (e.startup || e.inStartupCmd || e.inColon || e.exPrompting()) && errors.Is(err, errInterrupted) && !errors.As(err, &d) {
		return &discardErr{err}
	}
	return withDiscard(err)
}

// exPrompting reports whether a command line typed at ex's prompt runs, not a
// line of a script.
func (e *Engine) exPrompting() bool { return e.exLineMode && !e.exSilent && !e.scripted }

// intrDiscardMsg is what an interrupt that ended an ex command (err) has ex
// report before "Interrupted": that pending commands were discarded, with the
// place (name and line unless a :source'd file gave it), or "". At startup
// nvi says no "Interrupted": the interrupt stays set, and vi reports it after
// its first command, as for a ^C at the startup prompt (D342, D458).
func intrDiscardMsg(err error, name string, line int) string {
	var d *discardErr
	if !errors.As(err, &d) {
		return ""
	}
	var se *SourceError
	if errors.As(err, &se) {
		name, line = se.File, se.Line
	}
	if name == "" {
		return pendingDiscardedMsg
	}
	return msgAt(name, line, pendingDiscardedMsg)
}

// exMoreCommands reports whether line has commands after the one that failed
// (c, nil when the line did not parse): c's text after a '|'. For a line that
// did not parse, nvi guesses (ex_cmd err:) by looking for a '|' or <newline>
// with more text after it, a quoted one (see exEscape) not counting.
func (e *Engine) exMoreCommands(c *exCmd, line string) bool {
	if c != nil {
		return c.pipeRest != ""
	}
	rs := []rune(line)
	for i := 0; i < len(rs); i++ {
		switch r := rs[i]; {
		case e.exEscape(r):
			if i+1 < len(rs) {
				i++
			}
		case r == '|' || r == '\n':
			return i+1 < len(rs)
		}
	}
	return false
}

// runColon executes the ex command typed on the vi colon line.
func (e *Engine) runColon(line string) {
	e.colonLine = line
	start := e.scr
	startFile := start.exf
	startSwitch := e.startSwitch
	start.pendingOutput = nil
	e.msgQueue, e.statusMsg, e.exWaitYes, e.outAfterMsgs, e.exWrote = nil, "", false, nil, false
	// A recovery file that could not be written is reported with the
	// command's messages (recoveryFailed).
	e.msgQueue, e.recoverMsgs = e.recoverMsgs, nil
	e.statusNewFile = ""
	if !e.inColon {
		e.settleFileCount()
	}
	start.stale = nil
	// With output still on the screen (after ':' at the continue prompt, or
	// a filec listing) the command line stays on the bottom row and scrolls
	// up with the new output (nvi v_ex).
	if a := start.marea; a != nil && !a.waiting() {
		a.setColonRow(line)
	}
	// A :! run on the terminal is resolved there, by the runColon that
	// left the display (termResolve).
	wasOut, wasIn := e.termOut, e.inColon
	e.inColon = true
	defer func() {
		e.inColon = wasIn
		if !wasIn {
			e.startSwitch = false // the command is done (vi/vi.c)
		}
	}()
	interrupted, shown := false, false
	defer e.startPages(start)()
	if err := e.exExecute(line); errors.Is(err, errInterrupted) {
		// nvi's vi loop reports it after the command is resolved (vi.c
		// gc_err_noflush), so it gets no period.
		interrupted = true
		// ex_cmd took it for a failure: it throws away the commands and
		// the mapped keys that wait, which only rings the bell. With
		// verbose nvi writes messages for that, but its redraw takes
		// them off the screen at once.
		var d *discardErr
		if (e.mappedNext || errors.As(err, &d) || e.pageQuit() && e.pages.discarded) && !e.scr.opts.Bool("verbose") {
			e.berrBell()
		}
		e.flushMapped = e.flushMapped || e.mappedNext
		if e.pageQuit() {
			// Nothing waits after an interrupt (vs_ex_resolve).
			start.pendingOutput, e.scr.pendingOutput = nil, nil
			e.clearInterrupt()
		}
	} else if err != nil && err != errSilent {
		msgs := strings.Split(err.Error(), "\n")
		// "pending commands discarded" is an M_BERR message: in vi only
		// the bell, unless verbose is set (nvi common/msg.c msgq).
		if !e.scr.opts.Bool("verbose") {
			kept := msgs[:0]
			for _, m := range msgs {
				if !strings.HasSuffix(m, pendingDiscardedMsg) {
					kept = append(kept, m)
				}
			}
			if len(kept) < len(msgs) {
				e.berrBell()
			}
			msgs = kept
		}
		if len(msgs) == 0 || len(msgs) == 1 && msgs[0] == "" {
			// errQuiet, or only a dropped M_BERR report: no message,
			// but the command failed, so the rest of a map is thrown
			// away (nvi ex_cmd err:).
			msgs = nil
			e.flushMappedKeys("Ex command failed: mapped keys discarded")
		}
		first := msgKindOf(err)
		var se *SourceError
		if e.colonPlace && !errors.As(err, &se) {
			// msgq's place, on the M_ERR messages only.
			for i, m := range msgs {
				if m != "" && (i > 0 || first == MsgError) {
					msgs[i] = msgAt(e.ifName, e.ifLine, m)
				}
			}
		}
		// Several messages (a :set with more than one bad argument) are
		// shown together, as nvi's message queue does.
		if len(msgs) > 1 {
			e.queueMsg()
			for i, m := range msgs[:len(msgs)-1] {
				k := MsgError
				if i == 0 {
					k = first
				}
				e.msgQueue = append(e.msgQueue, queuedMsg{text: m, kind: k})
			}
			e.scr.msg, e.scr.msgKind = msgs[len(msgs)-1], MsgError
		} else if len(msgs) == 1 {
			e.scr.msg, e.scr.msgKind = msgs[0], first
			e.flushMappedKeys("Ex command failed: mapped keys discarded")
		}
		shown = len(msgs) > 0 || e.flushMapped && e.scr.opts.Bool("verbose")
	}
	if e.readHeld {
		// A vi read filter set the display aside. nvi's vs_msg writes a
		// message on the terminal while SC_SCR_EXWROTE is set, and
		// vs_ex_resolve then waits at the continue prompt; with nothing
		// written, SC_EX_WAIT_NO goes back at once (ex_read.c, D329).
		e.readHeld = false
		if shown && !e.termOut && e.scr.mode != ModeExText && !e.ShouldQuit() {
			e.termOut = true // termResolve writes the messages and waits
		} else {
			e.host.(TerminalRunner).TermReturn()
		}
	}
	if e.scr.mode == ModeExText || e.ShouldQuit() {
		// The editor is leaving. A single message is still shown, with its
		// period, before the screen goes (nvi vs_msg / vs_ex_resolve on the
		// way out); more than one line waits for a key first.
		if e.ShouldQuit() && e.scr.mode != ModeExText {
			if e.run != nil && !e.termOut {
				e.exResolve(start, swPlain)
				e.waitQuit()
			} else {
				e.finishQuitColonMsg()
			}
			// Quitting skips exResolve, which is what remembers that this
			// message already has its period (viResolve would drop it).
			e.colonMsg = e.scr.msg
		}
		if e.termOut && !wasOut {
			e.termOut, e.termEcho, e.termIntr = false, "", false
			if !e.ShouldQuit() {
				e.host.(TerminalRunner).TermReturn()
			}
		}
		start.pendingOutput, start.marea = nil, nil
		e.msgQueue, e.statusMsg, e.exWaitYes, e.outAfterMsgs, e.exWrote = nil, "", false, nil, false
		return
	}
	// After a file or screen switch the user cannot go on with more ex
	// commands: the last prompt is a plain one (vs_ex_resolve SC_FSWITCH,
	// SC_SSWITCH).
	wtype := swEx
	if e.scr != start || e.scr.exf != startFile || startSwitch {
		wtype = swPlain
		if start.marea != nil && e.scr != start {
			e.scr.marea, start.marea = start.marea, nil
		}
	} else if e.cscopeCont != nil {
		// More preamble is still unread: the prompt offers q, as nvi's
		// vs_scroll does while parse is still in its fgets loop (D469).
		wtype = swQuit
	}
	if !e.termOut || wasOut {
		e.exResolve(start, wtype)
	} else if !e.termResolve(start, wtype) {
		interrupted = true // a command typed at its prompt, too
		e.exResolve(start, wtype)
	}
	e.answerQueued()
	// The old file's text stays only under a message area (D332).
	if start.marea == nil {
		start.stale = nil
	}
	if e.scr.marea == nil {
		e.scr.stale = nil
	}
	// The report option: once for the whole command line, a :g included
	// (nvi reports from vs_resolve, after the command is done), but not
	// between the commands of a map.
	if interrupted {
		s := e.scr
		alone := s.marea == nil && s.msg == ""
		e.afterColonMsg(MsgError, "Interrupted")
		if alone && s.exInput == nil {
			// The report joins it: nothing finished that line (vs_msg).
			if rpt := e.modRpt(s); rpt != "" {
				e.joinReport(rpt)
			}
		}
	}
	// A command line that went on into ex text input (:c, :2,4d|a)
	// reports when the input ends (exInputFinish).
	if (interrupted || e.mapOver()) && e.scr.exInput == nil && e.scr.mode != ModeExColon {
		e.colonReport()
	}
	e.colonMsg = e.scr.msg
}

// exExecute runs an ex command line: the command, then each command after a
// '|' separator (nvi ex.c command loop). A command that fails with more
// commands after it on the line also reports "Ex command failed: pending
// commands discarded" (see discardErr).
func (e *Engine) exExecute(line string) error {
	// Text that comes from a file counts its lines, for the place in a
	// message (countLines). Commands run by a command are not counted.
	place := e.countLines
	e.countLines = false
	// went notes that the lines of was before rest, its end, are done.
	went := func(was, rest string) {
		if place {
			e.ifLine += strings.Count(was, "\n") - strings.Count(rest, "\n")
		}
	}
	for {
		text := line
		line = skipExLines(line)
		went(text, line)
		c, err := e.exExecuteOne(line)
		err = e.pageQuitErr(err)
		if err != nil {
			if e.exMoreCommands(c, line) {
				if e.pageQuit() {
					e.pages.discarded = true
				}
				err = e.withDiscard(err)
			}
			return err
		}
		// nvi ex/ex.c: SC_EXIT or SC_EXIT_FORCE drops the rest of the line
		// (rsuccess). A :g/:v or an addressed @ still queued already
		// failed in fileScreenBusy. A file switch does not set exitSet,
		// so :w and :e still run the rest of the line.
		if e.exitSet && !e.fileScreenPending() {
			return nil
		}
		if e.cscopeCont != nil {
			// The find paused at a full screen of preamble lines. The
			// rest of this line runs when that read finishes (D469).
			if c != nil && c.pipeRest != "" {
				e.cscopeCont.after = c.pipeRest
			}
			return nil
		}
		if c == nil || c.pipeRest == "" {
			return nil
		}
		if sc := e.scr.subConfirm; sc != nil {
			// The command waits for :s///c answers: the rest of the
			// line runs when they are in (nvi reads them inside the
			// command).
			rest := c.pipeRest
			sc.then = append(sc.then, func(err error) error {
				if err != nil {
					return e.withDiscard(err)
				}
				if err := e.keepBarMsg(); err != nil {
					return err
				}
				return e.exExecute(rest)
			})
			went(line, rest)
			return nil
		}
		if err := e.keepBarMsg(); err != nil {
			return err
		}
		went(line, c.pipeRest)
		line = c.pipeRest
	}
}

// keepBarMsg keeps the message a command left before the next command on
// the line runs, so that both are shown: nvi shows each message as it is
// made (common/msg.c msgq), ":w|w" giving "f: 3 lines, 9 characters; f: 3
// lines, 9 characters." in vi. In ex mode it is printed now; in vi it joins
// the message queue. The status line of a file just entered stays where it
// is (it is shown after the messages, exResolve). The error is an interrupt:
// the message filled the screen, and q at the prompt ended the command line.
func (e *Engine) keepBarMsg() error {
	e.keepMsg()
	if !e.pageQuit() {
		return nil
	}
	e.pages.discarded = true
	return e.pageQuitErr(nil)
}

func (e *Engine) keepMsg() {
	s := e.scr
	if e.startup && !e.inGlobal {
		e.flushStartupMsg() // written on nvi's ex screen (D427)
		return
	}
	if s.msg == "" || e.inGlobal || e.startup {
		return
	}
	if s.mode == ModeExText {
		if s.msg == e.statusMsg && (e.inStartupCmd || e.statusPending || e.silent || e.batch) {
			// file_init only queues SC_STATUS. The -c command's file
			// stays on the message line for vi (D357). In ex the line
			// is printed after this command line's other output (D480).
			// A silent session drops it (SC_EX_SILENT) and keeps the
			// "new file" bit for the next :f.
			if e.statusPending || e.silent || e.batch {
				s.msg, s.msgKind = "", MsgNone
			}
			return
		}
		if !e.exSilent {
			e.exEchoMsg(s.msg, s.msgKind)
		}
		s.msg, s.msgKind = "", MsgNone
		return
	}
	if s.msgKind == MsgNone && s.msg != e.statusMsg {
		// A line of output (printLine): what follows goes below it, and
		// it counts toward a full screen.
		s.pendingOutput = append(s.pendingOutput, s.msg)
		s.msg = ""
		e.pageOutput()
		return
	}
	if s.msg != e.statusMsg {
		e.queueMsg()
		m := &e.msgQueue[len(e.msgQueue)-1]
		m.at, m.after = s, len(s.pendingOutput)
	}
}

// exExecuteOne runs the first command of line and returns it parsed (nil
// when the line is empty or does not parse); the caller runs c.pipeRest.
func (e *Engine) exExecuteOne(line string) (*exCmd, error) {
	// nvi clears SC_FSWITCH before the next command. A "+cmd" is that
	// next command, so a switch notes the flag after the +cmd returns
	// (afterFileScreen), not before it.
	e.fileScreenChanged = false
	e.exitSet = false
	// In ex mode every ex command counts as a command (nvi ex/ex.c:1345-1346;
	// see moreFilesCheck). From vi the ':' key was already counted.
	if e.scr.mode == ModeExText {
		e.scr.ccnt++
		// nvi's ex loop clears SC_FSWITCH after each command line, but
		// not after one that switches to vi (ex/ex.c): the flag a -t
		// start left goes with the second command (see startSwitch).
		if e.startSwitchEx {
			e.startSwitch = false
		}
		e.startSwitchEx = e.startSwitch
	}
	// nvi logs the cursor before each ex command outside a :global (ex/ex.c
	// log_cursor): the redo cursor of the change the last command made.
	if e.scr.gMarks == nil {
		e.settleUndo()
	}
	if e.vi != nil {
		e.vi.cmdMapped = false // an ex command starts its own undo event
	}
	c, err := e.parseEx(line)
	if err != nil {
		return c, err
	}
	if c == nil {
		return c, nil
	}
	if err := e.checkSyntax(c); err != nil {
		return c, err
	}
	if err := e.needFileYet(c); err != nil {
		return c, err
	}
	if c.def != nil && c.def.full == "\x04" {
		e.scrollAddrs(c)
	}
	// nvi parses the arguments before it verifies the addresses (ex/ex.c
	// ex_cmd), so an argument error comes first (D381). govi's handlers
	// parse their own arguments after the addresses are checked; exArgErr
	// repeats nvi's parse where the order shows: when the addresses fail,
	// and in an empty file, where some handlers take a short way.
	aerr := e.checkAddrs(c)
	if aerr != nil || e.scr.store.Lines() == 0 {
		if err := e.exArgErr(c); err != nil {
			return c, err
		}
	}
	if aerr != nil {
		return c, aerr
	}
	// A non-relative address (number, $, 'mark, /?) records the previous context
	// at the pre-command position, whether the command is a bare goto (:15) or an
	// addressed command (:15d). nvi does this in the ex loop before execution
	// (ex/ex.c E_ABSMARK), but not for a bare goto (D626, kept as it is here);
	// it deliberately does not fire for . + - or %.
	if c.absAddr {
		e.setPrevContext(e.scr.cursor, Pos{}, absAlways)
	}
	if c.def == nil {
		if c.addrCount > 0 {
			// In ex (line) mode a bare address prints the line(s) and makes the
			// last one current; in vi it just moves the cursor (the line is
			// already visible on screen). A line of a :source'd file, or the
			// -c/+cmd command, never prints by default (nvi ex_init.c:284
			// E_NOPRDEF, ex.c:1301).
			if e.scr.mode == ModeExText && e.sourcing == 0 && !e.noPrintDefault {
				return c, e.exPrintLines(c.addr1, c.addr2, c.col2)
			}
			// The cursor moves only when the line changes, then to the
			// first nonblank (nvi ex/ex.c "IF THE LINE CHANGES"); :. and
			// :N to the current line keep the column.
			if lno := clampLine(e.scr, c.addr2); lno != e.scr.cursor.Line {
				e.scr.cursor = Pos{Line: lno, Col: e.scr.nviNonblank(lno)}
			}
			return c, nil
		}
		return c, nil
	}
	e.gBodyFailed = false
	if err := c.def.fn(e, c); err != nil {
		// A :global whose body failed is not itself a failing function:
		// nvi runs the body from ex_cmd, which judges each command.
		if !e.gBodyFailed {
			e.exFnFailed = true
		}
		return c, err
	}
	if sc := e.scr.subConfirm; sc != nil {
		// The command (a :s///c, or a :g running one) waits for answers;
		// it is done, and reports and prints, once they are in.
		sc.then = append(sc.then, func(err error) error {
			if err != nil {
				return err
			}
			if err := e.exCmdDone(c); err != nil {
				return err
			}
			return e.fileScreenBusy()
		})
		return c, nil
	}
	if err := e.exCmdDone(c); err != nil {
		return c, err
	}
	return c, e.fileScreenBusy()
}

// fileScreenPending reports a :g/:v body or an addressed :@ still queued.
// nvi then refuses a command that changed the file or the screen, after
// the command has run (ex/ex.c, SC_EXIT | SC_EXIT_FORCE | SC_FSWITCH |
// SC_SSWITCH).
func (e *Engine) fileScreenPending() bool {
	return e.inGlobal || e.atRangeDepth > 0
}

// noteFileScreen records that the command which is running switched files,
// opened or closed a screen, or is exiting.
func (e *Engine) noteFileScreen() {
	e.fileScreenChanged = true
}

// noteExit records nvi's SC_EXIT or SC_EXIT_FORCE. The command has quit
// (the whole editor, or just this screen when another remains). The rest
// of a '|' line does not run.
func (e *Engine) noteExit() {
	e.exitSet = true
	e.noteFileScreen()
}

// globalScreenMsg and atScreenMsg are nvi's M_ERR texts when a :g/:v or an
// addressed :@ is still queued and the command changed the file or screen.
const (
	globalScreenMsg = "Global/v command running when the file/screen changed"
	atScreenMsg     = "@ with range running when the file/screen changed"
)

// fileScreenBusy is the check nvi makes after a successful ex command.
// The command's effect stands; the error stops the rest of the :g/:v or :@.
func (e *Engine) fileScreenBusy() error {
	if !e.fileScreenChanged || !e.fileScreenPending() {
		return nil
	}
	var parts []string
	if e.atRangeDepth > 0 {
		parts = append(parts, atScreenMsg)
	}
	if e.inGlobal {
		parts = append(parts, globalScreenMsg)
	}
	return errors.New(strings.Join(parts, "\n"))
}

// finishQuitColonMsg is the message line a colon command leaves when the
// editor is already exiting, so exResolve will not run. Several messages
// join with "; " and the last one gets the period (nvi vs_ex_resolve).
func (e *Engine) finishQuitColonMsg() {
	s := e.scr
	var msgs []queuedMsg
	msgs = append(msgs, e.msgQueue...)
	if s.msg != "" && s.msg != e.statusMsg && s.msgKind != MsgNone {
		msgs = append(msgs, queuedMsg{text: s.msg, kind: s.msgKind})
	}
	if len(msgs) == 0 {
		return
	}
	if len(msgs) == 1 {
		s.msg, s.msgKind = colonMsgText(msgs[0].text), msgs[0].kind
		return
	}
	var b strings.Builder
	for i, m := range msgs {
		if i > 0 {
			b.WriteString("; ")
		}
		b.WriteString(msgDropPeriod(m.text))
	}
	s.msg, s.msgKind = b.String()+".", MsgError
}

// afterFileScreen notes a file or screen change and runs plus, the "+cmd"
// of an :edit/:next/:vsplit. Inside a :g/:v or an addressed :@ the +cmd is
// discarded with the rest of the queue (nvi prepends it, then ex_discard).
func (e *Engine) afterFileScreen(plus string, place plusPlace) error {
	e.noteFileScreen()
	if e.fileScreenPending() {
		return nil
	}
	return e.runPlusCmd(plus, place)
}

// onExScreen reports whether ex commands run as on nvi's ex screen (SC_EX
// set, SC_VI not): in ex mode (Q, -e, a batch script), in a -c command, which
// runs in ex mode here, and in the startup files (EXINIT, .exrc, .nexrc),
// which nvi reads before it picks the editor (common/main.c).
func (e *Engine) onExScreen() bool {
	return e.scr.mode == ModeExText || e.startup
}

// exCmdDone is the end of a command that succeeded: its report, flag offset
// and print flags or autoprint (nvi ex/ex.c ex_cmd after the function).
func (e *Engine) exCmdDone(c *exCmd) error {
	// ex reports the lines a command changed as soon as it is done, before
	// its autoprint (nvi ex/ex.c ex_cmd: mod_rpt when SC_EX).
	// The startup sources run on nvi's ex screen too, once a file has
	// been read in (sp->ep != NULL; D427).
	exScreen := e.scr.mode == ModeExText || e.startup && !e.noFileYet
	if exScreen && !e.noPrintDefault {
		e.exReport()
	}
	// A flag offset moves the new current line (nvi ex.c, "Integrate any
	// offset parsed by the underlying command").
	if off := c.flags.off; off != 0 && e.scr.store.Lines() > 0 {
		lno := e.scr.cursor.Line
		switch {
		case off < 0 && lno <= -off:
			return fmt.Errorf("Flag offset to before line 1")
		case off > 0 && lno+off > e.scr.store.Lines():
			return fmt.Errorf("Flag offset past end-of-file")
		}
		e.scr.cursor.Line = lno + off
		e.scr.clampCursor()
	}
	// In ex (line) mode a # l or p flag prints the new current line with
	// those flags. Without one, commands flagged E_AUTOPRINT echo the line
	// when the autoprint option is set (nvi ex.c). Autoprint is suppressed
	// inside a :global (gMarks non-nil); neither applies to vi colon
	// commands. The print commands print with their flags themselves: nvi
	// means to clear the flags for them (E_CLRFLAG) but tests the wrong
	// field, so "2p #" prints the line twice there (catalog D088, an nvi bug).
	// Batch mode turns the option off (SetBatchMode) instead of ignoring it,
	// so a script that sets it gets the autoprint, as in nvi (D326).
	if exScreen && e.scr.store.Lines() > 0 && c.flags.printing() {
		ln := e.scr.cursor.Line
		e.presentExLines([]string{e.exLineText(ln, c.flags.hash, c.flags.list)})
	} else if (c.def.autoprint || c.autoprint) && exScreen && e.scr.gMarks == nil &&
		e.scr.opts.Bool("autoprint") && e.scr.store.Lines() > 0 {
		e.presentExLines([]string{e.exLineText(e.scr.cursor.Line, false, false)})
	}
	return nil
}

// scrollAddrs sets the addresses of the ^D command: "The ^D scroll command
// historically scrolled the value of the scroll option or to EOF. It was an
// error if the cursor was already at EOF. (Leading addresses were permitted,
// but were then ignored.)" (nvi ex.c). With the option 0 the range is empty:
// nothing is printed and the current line stays (D564).
func (e *Engine) scrollAddrs(c *exCmd) {
	s := e.scr
	lno := s.cursor.Line
	n := int64(s.opts.Int("scroll"))
	c.addrCount = 2
	c.addr1, c.addr2 = lno+1, lno+n
	if last := s.store.Lines(); last != 0 && last > lno && c.addr2 > last {
		c.addr2 = last
	}
}

// nviUsage is nvi's usage text for the commands whose table entry takes no
// address (ex/ex_cmd.c, no E_ADDR* flag): giving one an address is a usage
// error (ex/ex.c ex_cmd: "It's an error to specify an address for a command
// that doesn't take them"). :* is left out: govi keeps its own :* addressing
// (catalog D084). :gc, :gd, :gi, :gopls, :gr, :gui (left out), :tn, :tp and
// :vresize are govi's own.
var nviUsage = map[string]string{
	"abbreviate": "ab[brev] [word replace]", "args": "ar[gs]", "bg": "bg",
	"cd": "cd[!] [directory]", "chdir": "chd[ir][!] [directory]",
	"cscope":  "cs[cope] command [args]",
	"display": "display b[uffers] | c[onnections] | s[creens] | t[ags]",
	"edit":    "[Ee][dit][!] [+cmd] [file]", "ex": "[Ee]x[!] [+cmd] [file]",
	"exusage": "[exu]sage [command]", "file": "f[ile] [name]", "fg": "[Ff]g [file]",
	"gc": "[Gg]c[!]", "gd": "[Gg]d[!]", "gi": "[Gg]i[!]", "gopls": goplsUsage, "gr": "[Gg]r[!]",
	"help": "he[lp]", "map": "map[!] [keys replace]", "mkexrc": "mkexrc[!] file",
	"next": "[Nn][ext][!] [+cmd] [file ...]", "preserve": "pre[serve]",
	"previous": "[Pp]rev[ious][!]", "quit": "q[uit][!]", "recover": "recover[!] file",
	"resize": "resize [+-]rows", "rewind": "rew[ind][!]",
	"set":   "se[t] [option[=[value]]...] [nooption ...] [option? ...] [all]",
	"shell": "sh[ell]", "source": "so[urce] file", "stop": "st[op][!]",
	"suspend": "su[spend][!]", "tag": "[Tt]a[g][!] [string]", "tagnext": "tagn[ext][!]",
	"tagpop": "tagp[op][!] [number | file]", "tagprev": "tagpr[ev][!]",
	"tagtop": "tagt[op][!]", "tn": "tn[!]", "tp": "tp[!]", "unabbreviate": "una[bbrev] word", "undo": "u[ndo]",
	"unmap": "unm[ap][!] word", "version": "version", "viusage": "[viu]sage [key]",
	"vresize": "vr[esize] [+-]columns", "vsplit": "vs[plit] [+cmd] [file]",
}

// noArgCmds are the commands whose nvi syntax is "" or "!": anything after
// the name (and the !) is a usage error (ex/ex.c: "There shouldn't be anything
// left").
var noArgCmds = map[string]bool{
	"args": true, "bg": true, "gc": true, "gd": true, "gi": true, "gr": true,
	"help": true, "preserve": true, "previous": true,
	"quit": true, "rewind": true, "shell": true, "stop": true, "suspend": true,
	"tagnext": true, "tagprev": true, "tagtop": true, "tn": true, "tp": true, "undo": true, "version": true,
}

// viOnlyCmds are nvi's E_VIONLY commands, and :vresize. In ex mode nvi
// refuses them before it looks at the addresses (ex/ex.c), so checkSyntax
// leaves them to their handlers there.
var viOnlyCmds = map[string]bool{"bg": true, "fg": true, "resize": true, "vresize": true, "vsplit": true}

// checkSyntax is the part of nvi's argument parse (ex/ex.c ex_cmd) that
// govi's handlers do not do themselves: an address given to a command that
// takes none, and an argument given to a command that takes none, are usage
// errors.
func (e *Engine) checkSyntax(c *exCmd) error {
	if c.def == nil {
		return nil
	}
	name := c.def.full
	usage, ok := nviUsage[name]
	if !ok || (viOnlyCmds[name] && e.scr.mode == ModeExText) {
		return nil
	}
	if c.addrCount > 0 || (noArgCmds[name] && trimExBlanks(c.arg) != "") {
		return fmt.Errorf("Usage: %s", usage)
	}
	return nil
}

// checkAddrs is nvi's address defaulting and verification (ex/ex.c ex_cmd:
// "Set the default addresses", then addr_verify), run before any command.
// The address 0 passes only for a command that permits it (E_ADDR_ZERO) or,
// in an empty file, takes it as its default (E_ADDR_ZERODEF); vi's bare
// address (":0", E_USELASTCMD) also may be 0. An address past the end is
// "Illegal address: only N lines in the file", or "the file is empty". A
// count past the end is clamped later, by the commands (rangeOf).
func (e *Engine) checkAddrs(c *exCmd) error {
	s := e.scr
	lines := s.store.Lines()
	empty := lines == 0
	flags, name, useLast := addr2, "print", false // a bare address is print
	if c.def != nil {
		flags, name = c.def.addr, c.def.full
		if name == "vglobal" {
			name = "v"
		}
	} else {
		useLast = true
	}
	zero := flags&addrZero != 0
	zeroDef := flags&addrZeroDef != 0 && empty
	a1, a2, n := c.addr1, c.addr2, c.addrCount
	switch {
	case flags&addr1 != 0:
		switch n {
		case 0:
			n, a1 = 1, s.cursor.Line
			if zeroDef {
				a1, zero = 0, true
			}
		case 2:
			n, a1 = 1, a2 // lose the first address
		}
	case flags&addr2None != 0:
		if n == 0 {
			return nil // default to no lines
		}
	case flags&addr2All != 0:
		if n == 0 {
			n, a1, a2 = 2, 1, lines // the entire file
			if zeroDef {
				a1, zero = 0, true
			}
		}
	case flags&addr2 != 0:
		if n == 0 {
			n, a1 = 2, s.cursor.Line
			if zeroDef && a1 == 1 {
				a1, zero = 0, true
			}
			a2 = a1
		}
	default:
		return nil // takes no address; the command reports a misuse itself
	}
	if n == 2 && a1 == 0 && a2 != 0 && e.countReplacesAddr(c) {
		a1 = a2 // ":0,1d2": the count starts at the second address
	}
	check := func(a int64) error {
		switch {
		case a == 0:
			if !zero && (s.mode == ModeExText || !useLast) {
				return fmt.Errorf("The %s command doesn't permit an address of 0", name)
			}
		case a > lines && empty:
			return fmt.Errorf("Illegal address: the file is empty")
		case a > lines:
			return fmt.Errorf("Illegal address: only %d lines in the file", lines)
		}
		return nil
	}
	if n == 2 {
		if err := check(a2); err != nil {
			return err
		}
	}
	return check(a1)
}

type exParser struct {
	e       *Engine
	s       []rune
	pos     int
	err     error // set by address parsing (e.g. a search address that fails)
	absAddr bool  // a non-relative address base was seen (nvi E_ABSMARK)
	col     int   // the column of the last address parsed (nvi MARK.cno)
	curCol  int   // the column of the current line's position ('.')
}

func (e *Engine) parseEx(line string) (*exCmd, error) {
	p := &exParser{e: e, s: []rune(line)}
	p.skipBlanks()
	// Permit (and ignore) leading colons, e.g. ":g/re/:p" or a sourced script
	// line written as ":2d". nvi strips any run of leading colons (ex.c: "any
	// command could have preceding colons"), then takes a '"' right after
	// them as a comment, then skips blanks. A second run of colons is only
	// skipped after the addresses, so ": :2d" is an unknown command.
	for p.peek() == ':' {
		p.next()
	}
	if p.peek() == '"' {
		return nil, nil
	}
	p.skipBlanks()
	if p.eof() {
		return nil, nil
	}

	c := &exCmd{}
	p.parseRange(c)
	if e.noFileYet && (p.err != nil || c.addrCount > 0) {
		// No file read in yet (a startup source): nvi's ex_badaddr and
		// its db layer give this for any address, a mark or a search
		// (D390).
		return nil, errNoFileYet
	}
	if p.err != nil {
		return nil, p.err
	}
	// A reversed two-address range is a specific error (nvi ex.c: this is checked
	// in the address parser, before the command runs, for any 2-address command).
	if c.addrCount == 2 && c.addr2 < c.addr1 {
		return nil, fmt.Errorf("The second address is smaller than the first")
	}
	c.absAddr = p.absAddr

	// Blanks and more colons may come between the addresses and the command
	// name (nvi ex.c: ":3,5:print" worked historically).
	for !p.eof() && (p.peek() == ' ' || p.peek() == '\t' || p.peek() == ':') {
		p.next()
	}
	name := p.parseName()
	if name == "" {
		switch {
		case p.eof(), p.peek() == '\x04': // ^D is D081, not implemented
			if c.addrCount == 0 {
				return nil, nil
			}
			return c, nil // address-only: goto
		case p.peek() == '\n' && c.addrCount > 0:
			p.next()
			c.pipeRest = string(p.s[p.pos:])
			return c, nil
		case p.peek() != '|':
			// nvi ex.c: a command name starts with a letter or is one
			// of the single-character commands.
			return nil, fmt.Errorf("Unknown command name")
		}
		// An address (or nothing) followed by '|' is the default print
		// command, and the rest runs after it (nvi ex.c: vi moves to
		// the line only when nothing follows the address). With no
		// address it prints the next line, except in a :global.
		p.next()
		c.def, _ = findCmd("print")
		c.pipeRest = string(p.s[p.pos:])
		if c.addrCount == 0 && p.e.scr.gMarks == nil {
			c.addr1, c.addr2, c.addrCount = p.e.scr.cursor.Line+1, p.e.scr.cursor.Line+1, 1
		}
		return c, nil
	}

	def, newScreen, err := p.lookupName(name, c)
	if err != nil {
		return nil, err
	}
	// On nvi's ex screen a vi-only command, and any command asked for in a
	// new screen, fails before its arguments are read (ex/ex.c ex_cmd,
	// "Check for ex mode legality"; D349, D426).
	if p.e.onExScreen() && (def.viOnly || newScreen) {
		return nil, fmt.Errorf("%s: command not available in ex mode", def.full)
	}
	c.def = def
	c.newScreen = newScreen

	// A '!' right after the name is the force flag only for a command whose
	// nvi syntax string has one (ex/ex_cmd.c), and for edit, ex, next,
	// vi-mode visual and vsplit, which nvi's ex_cmd eats it for (ex/ex.c,
	// special case 2). For any other command it is left as the start of
	// the argument: ":r!cmd" is the filter, in ":s!a!b!" and ":v!x!d" it
	// is the delimiter, ":set! ai" sets "!", ":d!", ":ya!", ":pu!", ":@!"
	// and ":*!" name buffer ! (D286), ":2co! 0" is a bad line and ":2p!"
	// a usage error (D486).
	if p.peek() == '!' && (def.bang || p.plusCmdCommand(c)) {
		p.next()
		c.force = true
	}
	start := p.pos
	p.skipBlanks()
	c.argBlank = p.pos > start
	c.arg, c.pipeRest = p.parseArgPipe(c)
	return c, nil
}

// parseRange parses the addresses before the command name: nvi's ex_range
// (ex/ex.c). A '%', an address, or a ',' or ';' separator may come in any
// order, separated by blanks. An address missing before or after a separator
// is the current line (",$" is ".,$"; "2," is "2,."), and extra addresses are
// discarded from the front. A ';' makes the address before it the current line,
// both for the addresses after it and for the editor: the cursor moves there
// even when the command then fails, as in nvi (sp->lno and sp->cno are set).
func (p *exParser) parseRange(c *exCmd) {
	s := p.e.scr
	const (
		addrNone  = iota // nothing yet
		addrNeed         // a separator was seen; an address may follow
		addrFound        // an address (or %) was seen
	)
	state := addrNone
	cur := s.cursor.Line
	p.curCol = s.cursor.Col
	var col1, col2 int // the columns of addr1 and addr2 (nvi MARK.cno)
	// setDefault supplies the current line for a missing address.
	setDefault := func() {
		switch c.addrCount {
		case 0:
			c.addr1, col1, c.addrCount = cur, p.curCol, 1
		case 2:
			c.addr1, col1 = c.addr2, col2
			fallthrough
		case 1:
			c.addr2, col2, c.addrCount = cur, p.curCol, 2
		}
	}
loop:
	for !p.eof() {
		switch p.peek() {
		case ' ', '\t':
			p.next()
		case '%':
			if state == addrFound {
				p.err = errAddrCombo
				return
			}
			p.next()
			// The whole file; in an empty file it is 0,0 (nvi: "If it's
			// an empty file, the first line is 0, not 1").
			c.addr1, c.addr2, c.addrCount = 1, s.store.Lines(), 2
			if c.addr2 == 0 {
				c.addr1 = 0
			}
			col1, col2 = 0, 0
			state = addrFound
		case ',', ';':
			sep := p.next()
			if state != addrFound {
				setDefault()
			}
			if sep == ';' {
				if c.addrCount == 1 {
					cur, p.curCol = c.addr1, col1
				} else {
					cur, p.curCol = c.addr2, col2
				}
				s.cursor = Pos{Line: clampLine(s, cur), Col: p.curCol}
				s.clampCursor()
			}
			state = addrNeed
		default:
			start := p.pos
			a, ok := p.parseAddr(cur)
			if !ok {
				break loop // not an address: the command name, or an error
			}
			if state == addrFound {
				// Two addresses with no separator: "$$", "1/re/",
				// "%1" (nvi ex_range, A_COMBO).
				p.err = errAddrCombo
				return
			}
			switch c.addrCount {
			case 0:
				c.addr1, col1, c.addrCount = a, p.col, 1
				c.dollar = strings.TrimSpace(string(p.s[start:p.pos])) == "$"
			case 1:
				c.addr2, col2, c.addrCount = a, p.col, 2
			case 2:
				c.addr1, col1 = c.addr2, col2
				c.addr2, col2 = a, p.col
			}
			state = addrFound
		}
	}
	if p.err != nil {
		return
	}
	if state == addrNeed {
		setDefault()
	}
	if c.addrCount == 1 {
		c.addr2, col2 = c.addr1, col1
	}
	c.dollar = c.dollar && c.addrCount == 1
	c.col2 = col2
}

// bufferArgCmds are the commands whose argument starts with a buffer name.
var bufferArgCmds = map[string]bool{"delete": true, "yank": true, "put": true, "@": true, "*": true}

// exEscape reports whether r is nvi's IS_ESCAPE character (ex/ex.h): one that
// quotes a following '|' or <newline> in an ex command line. It is the
// literal-next character, ^V or ^Q, but only ^V in a command run from a
// startup file, EXINIT, -c or a :source'd file (nvi ex_run_str's E_VLITONLY).
func (e *Engine) exEscape(r rune) bool {
	if r == 0x16 {
		return true
	}
	return r == 0x11 && !(e.startup || e.sourcing > 0 || e.noPrintDefault)
}

// plusCmdCommand reports whether c takes a "+cmd" first argument: nvi's
// edit, ex, next, vi-mode visual and vsplit (ex/ex.c ex_cmd, special case 2).
// In ex mode :visual is nvi's C_VISUAL_EX, which takes no file and no +cmd.
func (p *exParser) plusCmdCommand(c *exCmd) bool {
	switch c.def.full {
	case "edit", "ex", "next", "vsplit":
		return true
	case "visual":
		return !(p.e.onExScreen() && !c.newScreen)
	}
	return false
}

// parseArgPipe reads a command's argument and finds where the command ends,
// the way nvi's ex_cmd does (ex/ex.c, "There are three normal termination
// cases"). A command ends at the end of the line or at an unquoted '|' or
// <newline>; the text after it is returned as the next command. A ^V (or ^Q,
// see exEscape) quotes a following '|' or <newline> and is dropped; before
// any other character it stays, for the command's own word split. A
// backslash quotes nothing here. The special cases, as in nvi:
//
//   - :!, :global and :v take the rest of the line: '|' is a shell pipe or
//     part of the global's command list.
//   - :read whose first non-blank is '!', and :write with a blank and then a
//     '!' (the filter forms), take the rest of the line too.
//   - :edit, :ex, :next, :vsplit and vi-mode :visual first take a "+cmd"
//     argument: up to the first unquoted blank, where ^V quotes a blank or a
//     '|' and is dropped. It goes in c.plusCmd; the rest of the argument
//     splits as usual (see plusLine for how the +cmd then runs).
//   - :s skips its delimited RE and replacement first (a backslash quotes a
//     delimiter there), so a '|' inside them does not end it. With an
//     alphanumeric or '|' after the blanks it is the flags-only form, with
//     no RE to skip.
func (p *exParser) parseArgPipe(c *exCmd) (arg, rest string) {
	s := p.s
	i := p.pos
	// whole is the text up to the end of the line. In a :g, a :v and a :! a
	// backslash quotes a <newline>, and is taken off (ex/ex.c).
	whole := func() (string, string) {
		s, rest := s[i:], ""
		if slices.Contains(s, '\n') {
			var b []rune
			for j := 0; j < len(s); j++ {
				if s[j] == '\n' {
					rest = string(s[j+1:])
					break
				}
				if c.def.wholeLine && s[j] == '\\' && j+1 < len(s) && s[j+1] == '\n' {
					j++
				}
				b = append(b, s[j])
			}
			s = b
		}
		// A :g / :v argument keeps its trailing blanks and CRs: they may be
		// the replacement of an unclosed :s in the body (nvi ex_g_setup).
		if c.def.full == "global" || c.def.full == "vglobal" {
			return strings.TrimLeft(string(s), " \t"), rest
		}
		// A :! argument keeps a trailing Unicode space, form feed or
		// vertical tab. nvi's "S" syntax skips leading blanks only
		// (ex/ex.c); space and tab still drop at both ends here.
		return trimExBlanks(string(s)), rest
	}
	// A substitute keeps trailing blanks: when the replacement has no closing
	// delimiter (":s/b/<tab>"), those blanks ARE the replacement text, and nvi
	// preserves them. The flag/count parser skips its own whitespace, so leaving
	// the blanks on does not disturb a normal ":s/b/x/ g" form.
	fin := func(v string) string {
		if c.def.substArg {
			return v
		}
		// The map commands keep trailing blanks: they are part of the
		// right-hand side (nvi syntax "W", see splitMapWords).
		if c.def.mapArg {
			return strings.TrimLeft(v, " \t")
		}
		// :set splits its words on blanks only (nvi argv_exp3 isblank), so
		// a <carriage-return> (a CRLF .exrc line) is part of the last word.
		// Trailing blanks stay for setArgs, which drops them, so that an
		// escaped one is kept: ":set filec=\<Tab>" sets a tab (nvi splits
		// the words before ex_cmd skips trailing blanks; D425).
		if c.def.full == "set" {
			return strings.TrimLeft(v, " \t")
		}
		// A buffer name may be any character but a blank (nvi "b"
		// syntax), ^K and ^L too.
		if bufferArgCmds[c.def.full] {
			return strings.Trim(v, " \t")
		}
		// Every other command trims blanks only (nvi ISBLANK: space
		// and tab). A Unicode space, form feed, vertical tab or
		// carriage return is part of the argument.
		return trimExBlanks(v)
	}

	if c.def.wholeLine {
		return whole()
	}
	// :read !cmd and :write !cmd are filters: the rest of the line is the
	// shell command and '|' is a shell pipe. nvi tests this before it reads
	// the force flag, so for :write the '!' must follow a blank (":w!cmd"
	// and ":w! !cmd" write a file and do split); :read has no force flag.
	if c.def.full == "read" || c.def.full == "write" {
		j := i
		for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
			j++
		}
		if j < len(s) && s[j] == '!' && (c.def.full == "read" || !c.force) {
			return whole()
		}
	}

	var b strings.Builder
	switch {
	case c.def.substArg:
		// The RE and replacement are copied verbatim first, so a '|' used
		// as the delimiter or appearing inside them does not split.
		i = copySubstRE(s, i, &b)
	case p.plusCmdCommand(c) && i < len(s) && s[i] == '+':
		var pb strings.Builder
		for i++; i < len(s); i++ {
			r := s[i]
			if p.e.exEscape(r) && i+1 < len(s) {
				i++
				r = s[i]
			} else if r == ' ' || r == '\t' {
				break
			}
			pb.WriteRune(r)
		}
		c.plus, c.plusCmd = true, pb.String()
	}
	for ; i < len(s); i++ {
		r := s[i]
		if p.e.exEscape(r) && i+1 < len(s) {
			if n := s[i+1]; n == '|' || n == '\n' {
				b.WriteRune(n)
				i++
				continue
			}
		} else if r == '|' || r == '\n' {
			if c.def.full == "set" && endsInSetQuote(b.String(), p.e.exEscape) {
				b.WriteRune(r)
			}
			return fin(b.String()), string(s[i+1:])
		}
		b.WriteRune(r)
	}
	return fin(b.String()), ""
}

// plusLine returns the ex command line a "+cmd" argument runs after its
// command has switched files, and takes the rest of c's line: nvi prepends
// the +cmd to the commands after the '|' (ex/ex.c, "Prepend the + command
// back into the current command"), with nothing between them, so
// ":e +25 file|s/a/b/" runs "25s/a/b/". A +cmd ending in a ^V gets another,
// so the ^V does not quote the first character of the rest. With no +cmd
// (none given, or a bare "+") the rest runs as usual.
func (e *Engine) plusLine(c *exCmd) string {
	if c.plusCmd == "" {
		return ""
	}
	cmd := c.plusCmd
	if rest := c.pipeRest; rest != "" {
		if rs := []rune(cmd); e.exEscape(rs[len(rs)-1]) {
			cmd += "\x16"
		}
		cmd += rest
		c.pipeRest = ""
	}
	return cmd
}

// copySubstRE copies a substitute's leading delimited RE (the /pattern/replace
// portion) from s[i:] into b verbatim and returns the index just past it, so the
// caller can scan the trailing flags for a '|' separator. If the first non-blank
// is not a delimiter (a bare :s, or ":s g" flag form) nothing is copied.
func copySubstRE(s []rune, i int, b *strings.Builder) int {
	j := i
	for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
		j++
	}
	if j >= len(s) {
		return i
	}
	delim := s[j]
	// A bare repeat or a flags-only form (alnum or '|' next) has no RE to skip.
	// A backslash is a delimiter here, as in nvi, though :s then rejects it.
	if delim == '|' || (delim >= 'a' && delim <= 'z') ||
		(delim >= 'A' && delim <= 'Z') || (delim >= '0' && delim <= '9') {
		return i
	}
	// Copy the blanks and opening delimiter, then up to two more unescaped
	// delimiters (end of pattern, end of replacement).
	for ; i <= j; i++ {
		b.WriteRune(s[i])
	}
	for cnt := 2; i < len(s) && cnt > 0; i++ {
		if s[i] == '\\' && i+1 < len(s) {
			b.WriteRune(s[i])
			b.WriteRune(s[i+1])
			i++
			continue
		}
		if s[i] == delim {
			cnt--
		}
		b.WriteRune(s[i])
	}
	return i
}

// lookupName finds the command a parsed name stands for, as nvi's ex_cmd
// does, giving back to p any letters that are not part of the name.
// newScreen is set for a capitalized screen command.
func (p *exParser) lookupName(name string, c *exCmd) (def *exCmdDef, newScreen bool, err error) {
	// Historic vi let flags follow any prefix of "delete" at once: ":dl",
	// ":2dp", ":del#" (nvi ex.c ex_cmd, the 'd' case). Delete then reads
	// its flags before the buffer; the letters after the prefix are given
	// back as the argument.
	if name[0] == 'd' {
		n := 0
		for n < len(name) && n < len("delete") && name[n] == "delete"[n] {
			n++
		}
		var next rune
		if n < len(name) {
			next = rune(name[n])
		} else if !p.eof() {
			next = p.peek()
		}
		if next != 0 && strings.ContainsRune("lp+-^#", next) {
			p.pos -= len(name) - n
			c.leadFlags = true
			def, _ = findCmd("delete")
			return def, false, nil
		}
	}

	// A capital first letter on one of the screen commands requests that the
	// command act in a new split screen (nvi ex.c: "Capital letters beginning the
	// command names ex, edit, next, previous, tag and visual indicate the command
	// should happen in a new screen."). Lower-case it, then look it up.
	typed := name
	switch name[0] {
	case 'E', 'F', 'G', 'N', 'P', 'T', 'V': // G: govi's :Gopls and :Gr
		newScreen = true
		name = strings.ToLower(name[:1]) + name[1:]
	}
	// nvi gives back the capital in its unknown-command message.
	unknown := fmt.Errorf("The %s command is unknown", typed)

	def, err = findCmd(name)
	if err == nil && def.gopls && !p.e.scr.opts.Bool("gopls") {
		err = unknown
	}
	if err != nil {
		switch {
		case p.e.onExScreen() && len(name) >= 2 && strings.HasPrefix("script", name):
			// govi has no :script (D135), but on the ex screen nvi's
			// fails before it would start, so its message is given
			// (ex/ex.c the secure check and the syntax "!f1o", then
			// ex/ex_script.c; D426).
			switch {
			case p.e.scr.opts.Bool("secure"):
				return nil, false, fmt.Errorf("The script command is not supported when the secure edit option is set")
			case c.addrCount > 0:
				return nil, false, fmt.Errorf("Usage: sc[ript][!] [file]")
			}
			return nil, false, fmt.Errorf("The script command is only available in vi mode")
		case len(name) == 2 && name[0] == 'k':
			// Historic vi let the mark name follow the k directly:
			// ":ka" is ":k a" (nvi ex.c, ex_cmd).
			p.pos--
			def, _ = findCmd("k")
		case substFlagName(name):
			// Historic vi let any of the c, g and r flags follow the s
			// command directly: ":sgc3p" is ":s" with flags (nvi ex.c,
			// ex_cmd). nvi looks the name up first, so "sc" and "scr"
			// are its :script.
			p.pos -= len(name) - 1
			def, _ = findCmd("s")
		case newScreen:
			return nil, false, unknown
		default:
			return nil, false, err
		}
	}
	// A capital asks for a new screen. A command with no new-screen form is
	// unknown then (ex/ex.c ex_cmd, "Test for a newscreen associated with
	// this command"), but for print and preserve, which historic vi let a
	// capital P start: they run as usual. On the ex screen :visual is nvi's
	// C_VISUAL_EX, which has no new-screen form either (D349, D483).
	if newScreen && (!def.newScreen || def.full == "visual" && p.e.onExScreen()) {
		if def.full != "print" && def.full != "preserve" {
			return nil, false, unknown
		}
		newScreen = false
	}
	return def, newScreen, nil
}

// parseName reads the command name: a run of letters, or a single special-char
// command (< > = & ~ # * ! @).
func (p *exParser) parseName() string {
	if p.eof() {
		return ""
	}
	switch p.peek() {
	case '<', '>', '=', '&', '~', '#', '*', '!', '@', '\x04':
		return string(p.next())
	}
	var b strings.Builder
	for !p.eof() {
		r := p.peek()
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			b.WriteRune(r)
			p.next()
			continue
		}
		break
	}
	return b.String()
}

// substFlagName reports whether an unknown command name is "s" followed by
// c, g and r flags (nvi ex.c, ex_cmd). "sc" and "scr" are prefixes of nvi's
// :script, which govi does not have.
func substFlagName(name string) bool {
	if len(name) < 2 || name[0] != 's' || strings.HasPrefix("script", name) {
		return false
	}
	return strings.Trim(name[1:], "cgr") == ""
}

// findCmd looks up a command name as nvi's ex_comm_search does: the first
// command in the table whose name starts with name. A name nvi does not know
// may still be one of govi's longer spellings (see exCmdDef.extMin).
func findCmd(name string) (*exCmdDef, error) {
	if name == "" {
		return nil, fmt.Errorf("The %s command is unknown", name)
	}
	for i := range exCmds {
		d := &exCmds[i]
		key := d.full
		if d.nvi != "" {
			key = d.nvi
		}
		if key != "-" && strings.HasPrefix(key, name) {
			return d, nil
		}
	}
	for i := range exCmds {
		d := &exCmds[i]
		if d.extMin > 0 && len(name) >= d.extMin && strings.HasPrefix(d.full, name) {
			return d, nil
		}
	}
	return nil, fmt.Errorf("The %s command is unknown", name)
}

// --- address parsing ---

// errAddrCombo is nvi's A_COMBO error (ex/ex.c ex_badaddr).
var errAddrCombo = fmt.Errorf("Illegal address combination")

// parseAddr parses one line address and its offsets: nvi's ex_line (ex/ex.c).
// ok is false when the text does not start an address, or on an error (then
// p.err is set). After the base address, blank-separated numbers and signs
// are all offsets: "2 2 3" is 7, "3 + 1" is 5 (a sign with no number counts
// 1), "^" is "-", and ".1" is ".+1". A bare offset is relative to the current
// line. An offset that would go below line 0 is an error.
func (p *exParser) parseAddr(cur int64) (int64, bool) {
	p.skipBlanks()
	p.col = 0
	base, ok := p.parseAddrBase(cur)
	if p.err != nil {
		return 0, false
	}
	p.skipBlanks()
	isOff := func(r rune) bool { return r >= '0' && r <= '9' || r == '+' || r == '-' || r == '^' }
	if p.eof() || !isOff(p.peek()) {
		return base, ok
	}
	if !ok {
		base, ok, p.col = cur, true, p.curCol
	}
	var total int64
	for {
		p.skipBlanks()
		if p.eof() || !isOff(p.peek()) {
			break
		}
		r := p.next()
		if r >= '0' && r <= '9' {
			p.pos--
		} else if p.eof() || p.peek() < '0' || p.peek() > '9' {
			if r == '+' {
				total++
			} else {
				total--
			}
			continue
		}
		n, _ := p.parseNumber()
		if p.err != nil {
			return 0, false
		}
		if r == '-' || r == '^' {
			n = -n
		}
		// The offsets' sum, and the address with it, must fit too (nvi
		// NADD_SLONG and NPFITS, "Address value overflow").
		var ok bool
		if total, ok = addInt64(total, n); !ok {
			p.err = errAddrOverflow
			return 0, false
		}
	}
	if total < 0 && -total > base {
		p.err = fmt.Errorf("Reference to a line number less than 0")
		return 0, false
	}
	if _, ok := addInt64(base, total); !ok {
		p.err = errAddrOverflow
		return 0, false
	}
	return base + total, true
}

// parseAddrBase parses the base of an address, without offsets. ok is false
// (and nothing is consumed) when the text does not start one, or on an error
// (p.err is set).
func (p *exParser) parseAddrBase(cur int64) (int64, bool) {
	if p.eof() {
		return 0, false
	}
	switch r := p.peek(); {
	case r >= '0' && r <= '9':
		n, _ := p.parseNumber()
		if p.err != nil {
			return 0, false
		}
		p.absAddr = true
		return n, true
	case r == '.':
		p.next()
		p.col = p.curCol
		// In an empty file '.' is 0, not 1 (nvi ex.c ex_line).
		if cur == 1 && p.e.scr.store.Lines() == 0 {
			return 0, true
		}
		return cur, true
	case r == '$':
		p.next()
		p.absAddr = true
		// The last line: 0 in an empty file (nvi ex_line, db_last).
		return p.e.scr.store.Lines(), true
	case r == '\'':
		p.next()
		if p.eof() {
			p.err = fmt.Errorf("No mark name supplied") // nvi ex_line
			return 0, false
		}
		name := p.next()
		if mk, ok := p.e.scr.marks.Get(name); ok {
			p.absAddr = true
			p.col = mk.Col
			return mk.Line, true
		}
		if (name == '\'' || name == '`') && !p.e.scr.marks.Deleted(name) {
			// nvi sets the context mark when a file is loaded (exf.c:621), so
			// it is never "not set" there; an unset one here resolves to the
			// current line.
			p.col = p.curCol
			return cur, true
		}
		// An unset or deleted mark is an error, and the command does not run
		// (nvi ex.c:1886 ex_line -> mark_get, mark.c:117-124).
		p.err = errors.New(p.e.scr.noMarkMsg(name))
		return 0, false
	case r == '/' || r == '?' || r == '\\':
		if r == '\\' {
			// \/ and \? are accepted for historic reasons, and are the
			// same as / and ? (nvi ex_line, D528).
			if p.pos+1 >= len(p.s) || p.s[p.pos+1] != '/' && p.s[p.pos+1] != '?' {
				p.err = errors.New(`\ not followed by / or ?`)
				return 0, false
			}
			p.next()
		}
		// Search address: /pat/ scans forward from the line after the current
		// line, ?pat? backward from the line before; both wrap (wrapscan). The
		// closing delimiter is optional. An empty pattern reuses the last one.
		delim := p.next()
		dir := searchFwd
		if delim == '?' {
			dir = searchBack
		}
		pat := p.readDelimited(delim)
		pos, err := p.e.searchAddr(pat, cur, dir)
		if err != nil {
			p.err = err
			return 0, false
		}
		p.absAddr = true
		p.col = pos.Col
		return pos.Line, true
	}
	return 0, false
}

// readDelimited reads up to the next unescaped delim (which it consumes if
// present) and returns the text between. A backslash-escaped delimiter becomes a
// literal delimiter; other backslash escapes are preserved for the regex.
func (p *exParser) readDelimited(delim rune) string {
	var b strings.Builder
	for !p.eof() {
		r := p.next()
		if r == delim {
			return b.String()
		}
		if r == '\\' && !p.eof() {
			if p.peek() == delim {
				b.WriteRune(delim)
				p.next()
				continue
			}
			b.WriteRune('\\')
			b.WriteRune(p.next())
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// parseNumber reads a decimal number. One too large for an int64 sets p.err
// to nvi's "Address value overflow" (ex/ex.c ex_line, nget_slong; D030).
func (p *exParser) parseNumber() (int64, bool) {
	start := p.pos
	var n int64
	over := false
	for !p.eof() && p.peek() >= '0' && p.peek() <= '9' {
		v, ok := appendDigit(n, int64(p.next()-'0'))
		n, over = v, over || !ok
	}
	if over && p.err == nil {
		p.err = errAddrOverflow
	}
	return n, p.pos > start
}

func (p *exParser) eof() bool { return p.pos >= len(p.s) }
func (p *exParser) peek() rune {
	if p.eof() {
		return 0
	}
	return p.s[p.pos]
}
func (p *exParser) next() rune { r := p.s[p.pos]; p.pos++; return r }
func (p *exParser) skipBlanks() {
	for !p.eof() && (p.peek() == ' ' || p.peek() == '\t') {
		p.pos++
	}
}

// gotoLine moves the cursor to the first non-blank of line lno.
func (e *Engine) gotoLine(lno int64) {
	lno = clampLine(e.scr, lno)
	e.scr.cursor = Pos{Line: lno, Col: e.scr.nviNonblank(lno)}
	e.scr.clampCursor()
}
