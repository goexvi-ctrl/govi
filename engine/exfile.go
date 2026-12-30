package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// fitStatus truncates an over-long status line from the front with a leading
// "..." so it fits cols columns. The file name leads these lines, so dropping
// leading characters drops leading path components, like nvi's msgq_status. It
// runs at render time (view.Message) with the live terminal width, so it honors
// window resizes.
func fitStatus(line string, cols int) string {
	r := []rune(line)
	col := msgColumns(r)
	if cols < 4 || col[len(r)] <= cols {
		return line
	}
	return "..." + string(r[msgTail(r, col, cols-3):])
}

// statusName is the name the status line gives a screen: its file name,
// "[No file]", or "[Command edit window]" or "[Search edit window]" for a cedit
// window. (nvi edits
// the history in a temporary file and shows that file's name, which tells
// the user nothing; govi names the window instead.)
func (s *screen) statusName() string {
	switch {
	case s.comedit && s.ccl.prompt != ':':
		return "[Search edit window]"
	case s.comedit:
		return "[Command edit window]"
	case s.name == "":
		return "[No file]"
	}
	return s.name
}

// noeolMark is what a status line says of a file whose last line has no newline
// (govi only, D599; the word is Vim's).
func (s *screen) noeolMark() string {
	if s.noFinalNewline() {
		return " [noeol]"
	}
	return ""
}

// noFinalNewline reports whether the buffer's text ends without a newline: its
// last line is the one that ended the file without one (undo.Log.NoEOL), and
// still has text. An empty line is a line only because of its newline.
func (s *screen) noFinalNewline() bool {
	n := s.store.Lines()
	return s.log.NoEOL && n > 0 && len(s.lineView(n)) > 0
}

// fileStatus builds the :f / ^G status line (nvi msgq_status).
func (e *Engine) fileStatus() string {
	s := e.scr
	name := s.statusName()
	var b strings.Builder
	b.WriteString(name)
	b.WriteString(": ")
	b.WriteString(e.takeFileCount(s))
	needSep := false
	// A file entered earlier on this '|' line whose status line is still to
	// come: nvi builds that line last, so this one says "new file".
	pending := (e.inColon || e.exLineMode) && s == e.scr && e.statusMsg != "" && e.statusMsg == e.statusNewFile
	if s.newFile || pending {
		s.newFile = false
		if pending {
			e.statusMsg = e.screenStatusMsg(s)
			e.statusNewFile = ""
		}
		b.WriteString("new file")
		needSep = true
	} else {
		if s.nameChanged {
			b.WriteString("name changed")
			needSep = true
		}
		if s.dirty() {
			if needSep {
				b.WriteString(", ")
			}
			b.WriteString("modified")
			needSep = true
		} else {
			if needSep {
				b.WriteString(", ")
			}
			b.WriteString("unmodified")
			needSep = true
		}
	}
	if _, changed := e.diskChange(s); changed {
		b.WriteString(", changed on disk") // govi only, D597
	}
	if s.opts.Bool("readonly") {
		if needSep {
			b.WriteString(", ")
		}
		b.WriteString("readonly")
		needSep = true
	}
	b.WriteString(s.noeolMark())
	if needSep {
		b.WriteString(": ")
	}
	// Only a file with no lines is empty (msgq_status db_last == 0); one
	// empty line is "line 1 of 1".
	n := s.lineCount()
	if s.store.Lines() == 0 {
		b.WriteString("empty file")
		return b.String()
	}
	pct := int64(0)
	if n > 0 {
		pct = (s.cursor.Line * 100) / n
	}
	fmt.Fprintf(&b, "line %d of %d [%d%%]", s.cursor.Line, n, pct)
	return b.String()
}

// noteAltName records name as the alternate file (# / ^^) when the buffer has a
// current file distinct from it -- nvi's set_alt_name rule 1 (common/exf.c): an
// ex command that takes a file-name argument (:w file, :r file) sets the
// alternate name to that argument. (:e file sets it whatever the current
// file is, see exEdit; a successful :e then sets it to the previous file,
// rule 2, in Open.)
func (e *Engine) noteAltName(name string) {
	if name != "" && e.scr.name != "" && !e.samePath(name, e.scr.name) {
		e.scr.altFile = name
	}
}

// exFile implements :f[ile] [name] -- show status and optionally rename the
// buffer (nvi ex/ex_file.c ex_file). Its syntax is "f1o" (ex/ex_cmd.c): no
// address and no !, and the argument is expanded like any file name (% and #,
// shell metacharacters) and must come to at most one name, or it is a usage
// error. A rename always marks the name changed and makes the old name the
// alternate file, unless the buffer was a temporary one, which the new name
// turns into an ordinary file.
func (e *Engine) exFile(c *exCmd) error {
	const usage = "Usage: f[ile] [name]"
	if c.addrCount > 0 || c.force {
		return fmt.Errorf(usage)
	}
	if arg := trimExBlanks(c.arg); arg != "" {
		names, err := e.expandFileArgs(arg)
		if err != nil {
			return err
		}
		if len(names) != 1 {
			return fmt.Errorf(usage)
		}
		name := names[0]
		if !e.scr.tempFile && e.scr.name != "" {
			e.scr.altFile = e.scr.name
		}
		e.scr.tempFile = false
		e.scr.nameChanged = true
		e.scr.name = name
		e.fe.SetTitle(filepath.Base(name))
	}
	e.exStatusLine(e.fileStatus())
	return nil
}

// exStatusLine shows :f's file status, which nvi prints even in a -s batch
// script, where ordinary informational messages are silenced: msgq_status
// calls the screen's message routine directly (common/msg.c). In vi it is a
// message of the colon command, so it ends with a period (D192).
func (e *Engine) exStatusLine(s string) {
	if e.scr.mode == ModeExText {
		e.printLine(MessageText(s))
		return
	}
	e.scr.msg, e.scr.msgKind = s, MsgInfo
}

// File-list ex commands: :edit, :next, :previous/:rewind, :args. These move
// among the files named on the command line (the argument list), mirroring
// nvi's behavior.

// exEdit implements :e[!] [file] -- edit a file, replacing the current buffer.
// With no name it re-edits the current file (discarding changes with !).
func (e *Engine) exEdit(c *exCmd) error {
	path := trimExBlanks(c.arg)
	if path != "" {
		// Expand %/# and shell metacharacters: ":e #" re-edits the alternate
		// file, ":e %" the current one, ":e f*" the unique match (nvi
		// argv_exp2). :edit takes exactly one file, so a glob matching several
		// is a usage error, like nvi.
		names, err := e.expandFileArgs(path)
		if err != nil {
			return err
		}
		if len(names) != 1 {
			return c.usageError()
		}
		path = names[0]
		// nvi set_alt_name rule 1: the target becomes the alternate name even if
		// the edit then fails the modification check; a successful edit overrides
		// this in Open (rule 2: alt = the file being left). :E file sets it in
		// the screen the command ran in, too (ex/ex_edit.c ex_edit), so ^^ there
		// edits the file the new screen was opened on. ex_edit sets it whatever
		// the current file is: the current file's own name, or a name while
		// a temporary file is edited.
		e.scr.altFile = path
	}
	// :E[dit] (capitalized) opens the file -- or the current file when no name is
	// given -- in a new split screen, leaving the current screen untouched.
	if c.newScreen {
		if err := e.editNewScreen(path); err != nil {
			return err
		}
		return e.afterFileScreen(e.plusLine(c), plusNewScreen)
	}
	if path == "" {
		path = e.scr.name
		if path == "" && e.noFileYet {
			return e.editStartupTemp()
		}
		if path == "" {
			return fmt.Errorf("No current filename")
		}
	}
	// nvi file_m2: no error while another screen shows the modified file.
	// A failed write refuses too (D523).
	if e.scr.mustWrite() && !c.force && !e.exfShared(e.scr) {
		return e.scr.leaveErr("No write since last change (use :e! to override)")
	}
	if err := e.tempExitWarning(c.force); err != nil {
		return err // file_m3 (D613)
	}
	// Open returns to the cursor position the file was last left at, as for
	// any file edited before (common/exf.c file_cinit FR_CURSORSET); that
	// includes re-editing the current file (":e!" to discard changes).
	sameFile := e.samePath(path, e.scr.name)
	// :e and :e! with no name set neither the current nor the alternate
	// name (nvi ex_edit: no FS_SETALT).
	alt := e.scr.altFile
	err := e.Open(path)
	if trimExBlanks(c.arg) == "" {
		e.scr.altFile = alt
	}
	if err != nil {
		return err
	}
	// A "+cmd" argument runs once the file is loaded (:e +N file, :e +/pat file).
	// Re-editing the current file centers the result, like any file nvi has
	// seen before (common/exf.c file_cinit FR_CURSORSET -> SC_SCR_CENTER).
	place := plusTop
	if sameFile || e.scr.centerNext {
		place = plusCenter
	}
	return e.afterFileScreen(e.plusLine(c), place)
}

// plusPlace says where runPlusCmd puts the +cmd's landing line on the screen.
type plusPlace int

const (
	plusTop       plusPlace = iota // a file not edited before: at the top (SC_SCR_TOP)
	plusCenter                     // a file edited before: centered (SC_SCR_CENTER)
	plusNewScreen                  // a new split screen: the normal scroll (vs_split)
)

// runPlusCmd runs the ex command peeled off an :edit/:vsplit "+cmd" argument,
// on the freshly loaded file. Empty cmd is a no-op. Like nvi, the command
// starts on the last line of the file, column 0 (ex/ex.c E_MOVETOEND: "Any
// commands executed from a +cmd are executed starting at the first column of
// the last line of the file"), so :e +s/x/y/ file changes the last line. Its
// failure is the command's failure (nvi runs it as part of the :edit command
// line), reported after the (already successful) file switch.
func (e *Engine) runPlusCmd(cmd string, place plusPlace) error {
	if cmd == "" {
		return nil
	}
	s := e.scr
	if n := s.store.Lines(); n > 0 {
		s.cursor = Pos{Line: n, Col: 0}
	}
	if place == plusNewScreen && s.msg != "" && s.msg == e.statusMsg {
		// nvi runs the +cmd of :E in the new screen after its vi loop
		// has switched to it and shown the status line; the +cmd is an
		// ex command whose end repaints the mode line over it, so the
		// file name is left, or the +cmd's own message (D512).
		s.msg, s.msgKind, s.statusText = "", MsgNone, ""
		e.statusMsg = ""
		e.settleFileCount()
	}
	err := e.exExecute(cmd)
	s = e.scr
	switch place {
	case plusTop:
		// The refresh after the whole command line puts the cursor line
		// at the top (SC_SCR_TOP, see screen.topNext).
		s.topNext = true
	case plusCenter:
		s.centerNext = true
		s.scrollToCursor()
	}
	return err
}

// exNext implements :n[!] -- edit the next file in the argument list. :N
// (capitalized) edits the next file in a new split screen.
// checkModified is nvi's file_m1 guard (common/exf.c), used by the
// file-switching commands (:next/:prev/:rewind, the tag jumps, ^^): when
// autowrite is set, an unforced switch away from a modified buffer writes it
// instead of failing. A readonly session is not written (System V behavior,
// which nvi follows): the switch fails with nvi's "File readonly,
// modifications not auto-written" (autoWrite, D362). A buffer whose last
// write failed is refused as a modified one is, with a message that says
// so (mustWrite, D523). A temporary buffer is refused after a write too: its
// text is only in the throwaway file (file_m3, D613).
func (e *Engine) checkModified(force bool, msg string) error {
	if force {
		return nil
	}
	if e.scr.mustWrite() {
		if e.scr.opts.Bool("autowrite") {
			if err := e.autoWrite(overrideHintText); err != nil {
				return err
			}
			e.keepWriteMsg() // shown with the next file's status line (D554)
		} else if !e.exfShared(e.scr) { // nvi file_m1: ep->refcnt > 1, the changes stay reachable
			return e.scr.leaveErr(msg)
		}
	}
	return e.tempExitWarning(force)
}

// exNext is nvi's ex_next (ex/ex_args.c): ":n[!] [+cmd] [file ...]". File
// arguments (expanded like any file name: %, #, globs) replace the argument
// list, and the first of them is edited; with none, the next file in the list
// is. A "+cmd" runs once the file is loaded, as for :edit.
func (e *Engine) exNext(c *exCmd) error {
	var names []string
	if arg := trimExBlanks(c.arg); arg != "" {
		var err error
		if names, err = e.expandFileArgs(arg); err != nil {
			return err
		}
	}
	if len(names) == 0 && e.scr.argIdx+1 >= len(e.scr.argv) {
		return fmt.Errorf("No more files to edit")
	}
	if c.newScreen {
		// :N edits the parent's next file in a new screen; the parent screen
		// is left untouched. With file arguments the new screen edits the
		// first and gets them as its argument list (ex_N_next).
		var err error
		if len(names) == 0 {
			err = e.editArgNewScreen(e.scr.argIdx + 1)
		} else {
			err = e.newScreenEditArgs(names[0], names, (*Engine).splitHoriz)
		}
		if err != nil {
			return err
		}
		return e.afterFileScreen(e.plusLine(c), plusNewScreen)
	}
	if err := e.checkModified(c.force, "No write since last change (use :n! to override)"); err != nil {
		return err
	}
	if len(names) > 0 {
		e.scr.argv = names
		e.scr.argIdx = 0
		e.scr.showFileCount, e.scr.fileCountShown = true, false
	} else {
		e.scr.argIdx++
	}
	if err := e.Open(e.scr.argv[e.scr.argIdx]); err != nil {
		return err
	}
	place := plusTop
	if e.scr.centerNext {
		place = plusCenter
	}
	return e.afterFileScreen(e.plusLine(c), place)
}

// exPrev implements :prev[!] -- edit the previous file in the list. :Prev
// (capitalized) edits it in a new split screen.
func (e *Engine) exPrev(c *exCmd) error {
	if e.scr.argIdx <= 0 {
		return fmt.Errorf("No previous files to edit")
	}
	if c.newScreen {
		if err := e.editArgNewScreen(e.scr.argIdx - 1); err != nil {
			return err
		}
		e.noteFileScreen()
		return nil
	}
	if err := e.checkModified(c.force, "No write since last change (use :prev! to override)"); err != nil {
		return err
	}
	e.scr.argIdx--
	if err := e.Open(e.scr.argv[e.scr.argIdx]); err != nil {
		return err
	}
	e.noteFileScreen()
	return nil
}

// editArgNewScreen opens the parent's argv[idx] file in a new horizontal split
// (nvi :N/:P in a new screen, which run ex_edit). Like :E, the new screen's
// argument list holds just that file; the parent screen keeps its own arglist
// position untouched.
func (e *Engine) editArgNewScreen(idx int) error {
	parentArgv := e.scr.argv
	if idx < 0 || idx >= len(parentArgv) {
		return fmt.Errorf("No more files to edit")
	}
	// nvi :N and :Prev with no file arguments call ex_edit, which
	// set_alt_name's the target on this screen before screen_init copies
	// it (ex/ex_args.c, ex/ex_edit.c). :N with file names is ex_N_next
	// and does not set the alternate name first.
	e.scr.altFile = parentArgv[idx]
	return e.editNewScreen(parentArgv[idx])
}

// exRewind implements :rewind[!] -- edit the first file in the list.
func (e *Engine) exRewind(c *exCmd) error {
	// nvi ex_rew: the missing list is reported before the modified check.
	if len(e.scr.argv) == 0 {
		return fmt.Errorf("No previous files to rewind")
	}
	if err := e.checkModified(c.force, "No write since last change (use :rewind! to override)"); err != nil {
		return err
	}
	e.scr.argIdx = 0
	e.scr.showFileCount, e.scr.fileCountShown = true, false
	if err := e.Open(e.scr.argv[0]); err != nil {
		return err
	}
	e.noteFileScreen()
	return nil
}

// exArgs implements :args -- show the argument list with the current file in
// brackets.
func (e *Engine) exArgs(c *exCmd) error {
	if len(e.scr.argv) == 0 {
		// nvi ex_args: an error message, though the command succeeds.
		e.scr.msg, e.scr.msgKind = "No file list to display", MsgError
		return nil
	}
	// nvi ex_args writes the names with ex_printf, starting a new line by
	// its own count of the columns (ported as it is, including how the
	// separator is counted). It is output, not a message: no period in vi
	// (D192).
	cols := e.exCols()
	var lines []string
	var b strings.Builder
	col, sep := 0, 0
	for i, a := range e.scr.argv {
		cur := i == e.scr.argIdx
		n := len(a) + sep
		if cur {
			n += 2
		}
		col += n
		if col >= cols-1 {
			col, sep = n, 0
			lines = append(lines, b.String())
			b.Reset()
		} else if i != 0 {
			sep = 1
			b.WriteByte(' ')
		}
		if cur {
			b.WriteString("[" + a + "]") // as given, directories and all
		} else {
			b.WriteString(a)
		}
	}
	lines = append(lines, b.String())
	if len(lines) == 1 {
		e.printLine(lines[0])
	} else {
		e.showOutput(lines)
	}
	return nil
}

// editStartupTemp is :edit with no file name in a startup source, before any
// file is read in: nvi's ex_edit then edits a file with no name, which
// file_init backs with a new temporary file, as for vi started with no file
// (D388). Close removes it.
func (e *Engine) editStartupTemp() error {
	tmp, err := e.MakeTempFile()
	if err != nil {
		return err
	}
	if err := e.Open(tmp); err != nil {
		os.Remove(tmp)
		return err
	}
	e.SetTemporary()
	e.scr.exf.tmpPath = tmp
	return nil
}
