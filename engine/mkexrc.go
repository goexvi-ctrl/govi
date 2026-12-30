package engine

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"sort"
)

// exMkexrc implements :mkexrc[!] file (nvi ex/ex_mkexrc.c; ex_cmd.c syntax
// "!f1r": no address, exactly one file name after expansion). It writes the
// abbreviations, the command-mode maps, the input-mode maps and the options
// to file, in that order, as commands an exrc file can run. An existing file
// is replaced only with !. The file name becomes the alternate file.
func (e *Engine) exMkexrc(c *exCmd) error {
	const usage = "Usage: mkexrc[!] file"
	if c.addrCount > 0 {
		return errors.New(usage)
	}
	arg := trimExBlanks(c.arg)
	if arg == "" {
		return errors.New(usage)
	}
	names, err := e.expandFileArgs(arg)
	if err != nil {
		return err
	}
	if len(names) != 1 {
		return errors.New(usage)
	}
	name := names[0]
	e.noteAltName(name)
	path := e.resolvePath(name)
	if _, err := os.Stat(path); err == nil && !c.force {
		return fmt.Errorf("%s exists, not written; use ! to override", name)
	}
	// Created with at most rw-r--r-- (less the umask), truncated if it exists.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return mkexrcErr(name, err)
	}
	w := bufio.NewWriter(f)
	e.saveSeqs(w, "abbreviate ", e.scr.maps.abbrev)
	e.saveSeqs(w, "map ", e.scr.maps.command)
	e.saveSeqs(w, "map! ", e.scr.maps.insert)
	e.saveOptions(w)
	if err := w.Flush(); err != nil {
		f.Close()
		return mkexrcErr(name, err)
	}
	if err := f.Close(); err != nil {
		return mkexrcErr(name, err)
	}
	e.scr.msg, e.scr.msgKind = "New exrc file: "+name, MsgInfo
	return nil
}

// mkexrcErr is nvi's M_SYSERR report for the file: "Error: name: reason".
func mkexrcErr(name string, err error) error {
	var pe *os.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return fmt.Errorf("Error: %s: %s", name, sysErrText(err))
}

// saveSeqs writes one line per map or abbreviation, as nvi's seq_save
// (common/seq.c) does: the prefix, the left-hand side, a blank and the
// right-hand side. In the left-hand side a ^V, '|', blank or newline is quoted
// with a ^V; in the right-hand side a ^V, '|' or newline is. nvi keeps the
// sequences sorted by their left-hand side, so they are written in that order.
func (e *Engine) saveSeqs(w *bufio.Writer, prefix string, table map[string]string) {
	keys := make([]string, 0, len(table))
	for k := range table {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		w.WriteString(prefix)
		for _, r := range k {
			if r == 0x16 || r == '|' || r == ' ' || r == '\t' || r == '\n' {
				w.WriteRune(0x16)
			}
			w.WriteRune(r)
		}
		w.WriteByte(' ')
		for _, r := range table[k] {
			if r == 0x16 || r == '|' || r == '\n' {
				w.WriteRune(0x16)
			}
			w.WriteRune(r)
		}
		w.WriteByte('\n')
	}
}

// mkexrcOrder is the order of nvi's option table (common/options.c optlist),
// which opts_save follows; it is alphabetical except that escapetime comes
// before errorbells. It leaves out nvi's OPT_NOSAVE options (columns, lines,
// lisp, term, w300, w1200, w9600). Options govi does not have are skipped when
// writing, and so are govi's own GUI options (foreground, background, mode,
// refresh, tooltip*), which nvi would reject, so the file stays usable by nvi.
// govi's unicode, which changes editing, fixeol and inverseerrors are written only
// when they are off, gopls only when it is on, and bangcapture only when it is
// on in a terminal, so a file written with the default setup still reads into
// nvi without errors.
var mkexrcOrder = []string{
	"altwerase", "autoindent", "autoprint", "autowrite", "backup",
	"bangcapture", "beautify",
	"cdpath", "cedit", "combined", "comment", "directory", "edcompatible",
	"escapetime", "errorbells", "exrc", "extended", "filec", "fileencoding",
	"fixeol", "flash", "gopls", "hardtabs", "iclower", "ignorecase", "inputencoding", "inverseerrors",
	"keytime", "leftright", "list", "lock", "magic", "matchtime", "mesg", "modeline",
	"msgcat", "noprint", "number", "octal", "open", "optimize", "paragraphs",
	"path", "print", "prompt", "readonly", "recdir", "redraw", "remap",
	"report", "ruler", "scroll", "searchincr", "sections", "secure", "shell",
	"shellmeta", "shiftwidth", "showmatch", "showmode", "sidescroll",
	"slowopen", "sourceany", "tabstop", "taglength", "tags", "terse",
	"tildeop", "timeout", "ttywerase", "unicode", "verbose", "warn", "window",
	"windowname", "wraplen", "wrapmargin", "wrapscan", "writeany",
}

// mkexrcNullStr lists the string options whose nvi default is no value at all
// (a NULL string, which opts_save skips). govi keeps "" for some of them and a
// fixed value for others; either way the default is not written, so a default
// setup writes the same lines as nvi.
var mkexrcNullStr = map[string]bool{
	"backup": true, "cedit": true, "filec": true, "noprint": true, "print": true,
	"fileencoding": true, "inputencoding": true,
}

// saveOptions writes a set command for every option, as nvi's opts_save does:
// "set name" or "set noname" for a boolean, "set name=N" with the number
// left-justified in three columns for a number, and "set name=value" with
// blanks and backslashes quoted by a backslash for a string.
func (e *Engine) saveOptions(w *bufio.Writer) {
	o := e.scr.opts
	for _, name := range mkexrcOrder {
		d, ok := optByName[name]
		if !ok || d.name != name {
			continue // an nvi option govi does not have
		}
		// nvi writes "set nosecure", which its own :set then refuses ("the
		// secure option may not be turned off"), so sourcing nvi's file
		// stops there. secure cannot be turned off, so "nosecure" says
		// nothing: leave it out and the file reads back whole.
		if d.name == "secure" && !o.Bool(d.name) {
			continue
		}
		// "set unicode" would be an error in nvi, and says only what
		// govi's default does anyway.
		if (d.name == "unicode" || d.name == "inverseerrors" || d.name == "fixeol") && o.Bool(d.name) {
			continue
		}
		// "set nobangcapture" would be an error in nvi, and says only
		// what the terminal's default does. In a host that cannot hand
		// over a terminal it is always on: that is no setting of the
		// user's, and written out it would turn capture on in the
		// terminal too.
		if d.name == "bangcapture" && e.isDefault(d) {
			continue
		}
		// "set nogopls" would be an error in nvi, and says only what the
		// default does.
		if d.name == "gopls" && !o.Bool(d.name) {
			continue
		}
		switch d.typ {
		case optBool:
			if o.Bool(d.name) {
				fmt.Fprintf(w, "set %s\n", d.name)
			} else {
				fmt.Fprintf(w, "set no%s\n", d.name)
			}
		case optNum:
			fmt.Fprintf(w, "set %s=%-3d\n", d.name, o.Int(d.name))
		case optStr:
			v := o.Str(d.name)
			if mkexrcNullStr[d.name] && v == d.dS {
				continue
			}
			w.WriteString("set " + d.name + "=")
			for _, r := range v {
				if r == ' ' || r == '\t' || r == '\\' {
					w.WriteByte('\\')
				}
				w.WriteRune(r)
			}
			w.WriteByte('\n')
		}
	}
}
