package engine

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// Ex (line-editor) mode, entered from vi with Q and left with :vi / :visual.
// Unlike the vi colon line, ex mode is a scrolling transcript: each command is
// echoed, its output appended, and a new ":" prompt shown. This corresponds to
// nvi's ex.c top-level loop.

// enterExMode switches from vi command mode into ex mode. Unlike Vim, the 4.4BSD
// ex prints no banner -- it simply drops to a ":" prompt.
func (e *Engine) enterExMode() {
	e.scr.mode = ModeExText
	e.scr.colon = nil
	e.scr.cmdPrefix = ':'
}

// ExActive reports whether the editor is in line-oriented ex mode (entered with
// Q). A terminal host renders this as a scrolling line transcript -- leaving the
// full-screen display -- rather than a cursor-addressed screen.
func (e *Engine) ExActive() bool { return e.scr.mode == ModeExText }

// EnterEx starts the session in ex mode. Hosts call it after opening the
// initial file when the editor was invoked as ex (nvi keys this off the
// program name -- ex/nex -- and the -e flag; see nvi common/main.c). :vi
// returns to the vi screen as usual.
//
// Ex starts on the last line of the file, at its first nonblank (nvi
// common/exf.c file_cinit), so an ex script with no address acts on the last
// line, not the first. A -c/+cmd command that already ran (RunStartupCmd)
// owns the cursor instead.
func (e *Engine) EnterEx() {
	if !e.startupCmdRan {
		if n := e.scr.store.Lines(); n > 0 {
			e.scr.cursor = Pos{Line: n, Col: e.scr.firstNonBlank(n)}
		}
	}
	e.enterExMode()
}

// RunStartupCmd runs the -c / +cmd command-line command the way nvi runs
// gp->c_option (common/exf.c file_cinit): with the current line set to the
// last line of the file, column 0 -- "all initial commands were ex commands
// and were always executed on the last line of the file" -- and as an ex
// command, so a changing command autoprints (nvi's screen is still the ex
// screen at that point; common/main.c) while a bare address does not print
// (ex_run_str's E_NOPRDEF). An error is reported as "-c option, 1: msg" (the
// if_name prefix of common/msg.c msgq). silent is ex batch mode, which drops
// the autoprint and informational messages as it does for script lines.
//
// The output is kept for the host (TakeStartupOutput), which shows it before
// the first screen and waits for Enter, as nvi main.c does. ok is false when
// the command failed.
func (e *Engine) RunStartupCmd(cmd string, silent bool) (ok bool) {
	// nvi file_cinit runs the c_option only for a file that existed when it
	// was loaded (!FR_NEWFILE). On a new file -- a name that does not exist,
	// or no file at all (the temporary) -- the command waits for the next
	// file that is loaded (:e, :n, ...); see runDeferredStartupCmd.
	if e.scr.tempFile || e.scr.name == "" || !e.fileExists(e.scr.name) {
		e.deferredCmd = cmd
		return true
	}
	return e.runStartupCmdNow(cmd, silent)
}

// fileExists reports whether name (resolved against the current directory)
// exists on disk.
func (e *Engine) fileExists(name string) bool {
	_, err := os.Stat(e.canonicalPath(name))
	return err == nil
}

// runDeferredStartupCmd runs a -c / +cmd command that was held back because
// the first file was new (RunStartupCmd), now that an existing file has been
// loaded (nvi common/exf.c file_cinit, gp->c_option). Like the +cmd of :edit
// it starts on the last line of the file, and it runs only once. Its failure
// is reported on the message line, after the file switch.
func (e *Engine) runDeferredStartupCmd() {
	cmd := e.deferredCmd
	if cmd == "" {
		return
	}
	e.deferredCmd = ""
	place := plusTop
	if e.scr.centerNext {
		place = plusCenter
	}
	if err := e.runPlusCmd(cmd, place); err != nil {
		e.scr.msg, e.scr.msgKind = err.Error(), MsgError
	}
}

func (e *Engine) runStartupCmdNow(cmd string, silent bool) (ok bool) {
	e.startupCmdRan = true
	s := e.scr
	if n := s.store.Lines(); n > 0 {
		s.cursor = Pos{Line: n, Col: 0}
	}
	wasEx := s.mode == ModeExText
	savedMsg, savedKind := s.msg, s.msgKind
	s.msg, s.msgKind = "", MsgNone
	s.mode = ModeExText

	e.exOut = nil
	e.exLineMode, e.exSilent, e.noPrintDefault = true, silent, true
	err := e.exExecute(cmd)
	out := e.exOut
	e.exOut = nil
	e.exLineMode, e.exSilent, e.noPrintDefault = false, false, false

	cur := e.scr // the command may have switched screens
	switch {
	case err != nil:
		out = append(out, "-c option, 1: "+err.Error())
	case cur.msg != "" && !silent:
		out = append(out, cur.msg)
	}
	if cur == s {
		// The vi status row keeps the file-load message, as nvi's does.
		s.msg, s.msgKind = savedMsg, savedKind
	}
	if !wasEx {
		for _, x := range e.screens {
			if x.mode == ModeExText {
				x.mode = ModeCommand
				x.exTranscript = nil
			}
		}
		if cur.mode == ModeExText {
			cur.mode = ModeCommand
		}
	}
	// nvi file_cinit sets the previous-context mark after the command, at
	// the cursor it left, unless the command set the mark itself.
	if err == nil {
		e.initPrevContext(s)
	}
	// Entering vi centers the cursor line (nvi vi.c v_init: SC_SCR_CENTER).
	cur.centerNext = true
	e.startupOut = append(e.startupOut, out...)
	return err == nil
}

// AddStartupMessage queues a startup error found by the host (a bad -w size)
// to be shown with the startup output (see TakeStartupOutput).
func (e *Engine) AddStartupMessage(msg string) {
	e.startupOut = append(e.startupOut, msg)
}

// TakeStartupOutput returns and clears what the -c/+cmd command printed (see
// RunStartupCmd). A terminal host prints it before starting the screen and,
// when there is any, waits for Enter ("Press Enter to continue: ", nvi
// common/main.c); the batch host copies it to standard output.
func (e *Engine) TakeStartupOutput() []string {
	out := e.startupOut
	e.startupOut = nil
	return out
}

// TakeMessage returns and clears the pending status message, if any. A
// line-oriented ex host prints it before the first prompt (e.g. the file-load
// line at an ex-mode startup), where a screen host shows it on the status row.
func (e *Engine) TakeMessage() (string, MessageKind) {
	m, k := e.scr.msg, e.scr.msgKind
	e.scr.msg, e.scr.msgKind = "", MsgNone
	return m, k
}

// ExPrompt returns the prompt a line host prints before reading the next line:
// ":" normally, or "" while an a/i/c command is collecting input text.
func (e *Engine) ExPrompt() string {
	if e.scr.exInput != nil {
		return ""
	}
	return ":"
}

// ExFeedLine processes one line entered at the ex prompt by a line-oriented host
// (which has already echoed it) and returns the output lines to print. Entering
// "visual"/"vi" leaves ex mode (ExActive then reports false).
func (e *Engine) ExFeedLine(line string) []string {
	out, _ := e.exFeed(line, false)
	return out
}

// ExBatchLine processes one line of an ex batch script (nvi -s): informative
// messages are suppressed (nvi SC_EX_SILENT) and a command failure is
// returned instead of printed, so the host can abort the script the way nvi
// does. Explicit output (:p, :l, :nu, :=) is still returned.
func (e *Engine) ExBatchLine(line string) ([]string, error) {
	return e.exFeed(line, true)
}

// exFeed is the shared line-host feed behind ExFeedLine and ExBatchLine.
func (e *Engine) exFeed(line string, silent bool) ([]string, error) {
	e.exOut = nil
	e.exLineMode = true
	e.exSilent = silent
	defer func() { e.exLineMode, e.exSilent = false, false }()

	if e.scr.exInput != nil {
		if line == "." {
			e.exInputFinish()
		} else {
			e.scr.exInput.lines = append(e.scr.exInput.lines, []rune(line))
		}
		return e.exOut, nil
	}

	if IsBackslashLine(line) {
		e.quitFromBackslash()
		return []string{QuitCommandDisplay}, nil
	}

	trimmed := strings.TrimSpace(line)
	switch trimmed {
	case "vi", "visual", "vis":
		e.exitExMode()
		return nil, nil
	}
	if trimmed == "" {
		text, ok := e.ExStep()
		if !ok && silent {
			return e.exOut, errors.New(text) // a batch script stops here, like nvi's
		}
		e.exOut = append(e.exOut, text)
		return e.exOut, nil
	}
	if err := e.exExecute(line); err != nil {
		if silent {
			return e.exOut, err
		}
		e.exOut = append(e.exOut, strings.Split(err.Error(), "\n")...)
	} else if e.scr.msg != "" {
		if !silent {
			e.exOut = append(e.exOut, e.scr.msg)
		}
		e.scr.msg = ""
	}
	return e.exOut, nil
}

// ExStep advances to the next line for a bare <enter> at the ex prompt, the way
// ex steps through a file. It returns the next line's text and ok=true, or the
// end-of-file message with ok=false. On a successful step the line replaces the
// ":" prompt the host already drew (the host should overwrite the prompt line);
// on failure the prompt stays and the message is shown below it.
func (e *Engine) ExStep() (text string, ok bool) {
	next := e.scr.cursor.Line + 1
	// Past the end, the implied +1 address is out of range (nvi ex.c
	// ex_badaddr A_EOF / A_EMPTY).
	if n := e.scr.store.Lines(); n == 0 {
		return "Illegal address: the file is empty", false
	} else if next > n {
		return fmt.Sprintf("Illegal address: only %d lines in the file", n), false
	}
	e.scr.cursor = Pos{Line: next, Col: 0}
	return FormatRawBytes(e.scr.lineRunes(next)), true
}

// exPrintLines prints lines [l1, l2] to the ex output and sets the current line
// to the last one printed -- the ex behavior for a bare line address.
func (e *Engine) exPrintLines(l1, l2 int64) error {
	for ln := l1; ln <= l2; ln++ {
		e.printLine(FormatRawBytes(e.scr.lineRunes(ln)))
	}
	e.scr.cursor = Pos{Line: clampLine(e.scr, l2), Col: 0}
	return nil
}

// exitExMode returns to vi command mode. Entering vi centers the cursor line
// in the new screen (nvi vi.c v_init sets SC_SCR_CENTER).
func (e *Engine) exitExMode() {
	e.scr.mode = ModeCommand
	e.scr.colon = nil
	e.scr.exTranscript = nil
	e.scr.centerNext = true
	e.scr.scrollToCursor()
}

// exVisual implements :visual / :vi. A bare :vi returns to vi mode from ex
// mode, and :Vi (capitalized) opens the current file in a new split screen.
// nvi's vi-mode form is a separate command-table entry (C_VISUAL_VI) that is
// ex_edit itself -- ":vi[sual][!] [+cmd] [file]" edits another file -- so with
// an argument this delegates to exEdit (which also handles the capital form).
func (e *Engine) exVisual(c *exCmd) error {
	if strings.TrimSpace(c.arg) != "" {
		// From ex mode, :vi file edits the file and enters vi, as it did
		// before Open kept ex mode across a file switch. (nvi's ex-mode
		// :visual takes no file name: "Usage: [line] vi[sual] ...".)
		if err := e.exEdit(c); err != nil {
			return err
		}
		if e.scr.mode == ModeExText {
			e.exitExMode()
		}
		return nil
	}
	if c.newScreen {
		return e.editNewScreen("")
	}
	if e.scr.mode == ModeExText {
		e.exitExMode()
	}
	return nil
}

// exVsplit implements :vsplit [file] -- split the screen vertically and edit the
// file (or the current file) in the new screen to the right (nvi vs_vsplit).
func (e *Engine) exVsplit(c *exCmd) error {
	// :vs takes the +cmd argument too (nvi's C_VSPLIT entry is ex_edit).
	plusCmd, arg := splitPlusCmd(strings.TrimSpace(c.arg))
	path := strings.TrimSpace(arg)
	if path != "" {
		names, err := e.expandFileArgs(path)
		if err != nil {
			return err
		}
		if len(names) != 1 {
			return c.usageError()
		}
		path = names[0]
		// The file name becomes this screen's alternate name, as for :E file
		// (nvi :vsplit is ex_edit, ex/ex_edit.c).
		e.noteAltName(path)
	}
	if err := e.vsplitNewScreen(path); err != nil {
		return err
	}
	return e.runPlusCmd(plusCmd, plusNewScreen)
}

// exEcho emits a line of ex output: to the line-host buffer when one is driving
// (Q line mode), otherwise appended to the in-screen transcript.
func (e *Engine) exEcho(s string) {
	if e.startup {
		return
	}
	if e.exLineMode {
		e.exOut = append(e.exOut, s)
		return
	}
	e.scr.exTranscript = append(e.scr.exTranscript, s)
}

// showOutput presents multi-line command output: appended to the transcript in
// ex mode, or shown as an overlay (dismissed by the next key) in vi mode.
func (e *Engine) showOutput(lines []string) {
	if e.startup {
		return
	}
	if e.scr.mode == ModeExText {
		for _, l := range lines {
			e.exEcho(l)
		}
		return
	}
	e.scr.pendingOutput = lines
	e.scr.pendingPage = 0
}

// printLine emits a line of command output: to the transcript in ex mode, or to
// the message line in vi mode.
func (e *Engine) printLine(s string) {
	if e.startup {
		return
	}
	if e.scr.mode == ModeExText {
		e.exEcho(s)
		return
	}
	// In vi mode one line of output goes to the message line, but the lines a
	// :g body prints one per match (":g/x/.=") are collected into the paged
	// overlay once there is more than one, as nvi's vs_msg does.
	if e.inGlobal {
		if e.gMsgSet && e.scr.msg == e.gMsg {
			e.scr.pendingOutput = append(e.scr.pendingOutput, e.gMsg)
			e.scr.msg = ""
		}
		e.gMsgSet = false
		if len(e.scr.pendingOutput) > 0 {
			e.scr.pendingOutput = append(e.scr.pendingOutput, s)
			return
		}
		e.gMsg, e.gMsgSet = s, true
	}
	e.scr.msg, e.scr.msgKind = s, MsgInfo
}

// exInputState collects the text typed after an ex a/i/c command until a line
// containing only "." terminates it; the collected lines are then inserted.
type exInputState struct {
	kind         rune  // 'a' append, 'i' insert, 'c' change
	at           int64 // insert collected lines after this line (a/i)
	delL1, delL2 int64 // lines to delete first (c)
	lines        [][]rune
}

// exInputActive reports whether ex input (a/i/c) is collecting lines.
func (e *Engine) exInputActive() bool { return e.scr.exInput != nil }

// exStartInput begins collecting input for an a/i/c command.
func (e *Engine) exStartInput(c *exCmd, kind rune) error {
	s := e.scr
	// a and i take nothing but "!" (nvi syntax "!"), c a count ("!ca"; the
	// count is taken by rangeOf below).
	if kind != 'c' && strings.TrimSpace(c.arg) != "" {
		if kind == 'a' {
			return fmt.Errorf("Usage: [line] a[ppend][!]")
		}
		return fmt.Errorf("Usage: [line] i[nsert][!]")
	}
	st := &exInputState{kind: kind}
	switch kind {
	case 'a':
		at := s.cursor.Line
		if c.addrCount > 0 {
			at = c.addr2
		} else if s.store.Lines() == 0 {
			at = 0 // an empty file's default address is 0 (E_ADDR_ZERODEF)
		}
		st.at = at
	case 'i':
		at := s.cursor.Line
		if c.addrCount > 0 {
			at = c.addr2
		}
		if at > 0 {
			at-- // insert before the line = append after the previous one
		}
		st.at = at
	case 'c':
		if s.store.Lines() == 0 {
			// :c on an empty file changes the 0,0 default range: nothing is
			// deleted and the text is appended (nvi E_ADDR_ZERODEF).
			st.delL1, st.delL2 = 1, 0
			break
		}
		l1, l2, err := e.rangeOf(c)
		if err != nil {
			return err
		}
		if strings.TrimSpace(c.arg) != "" {
			return fmt.Errorf("Usage: [line [,line]] c[hange][!] [count]")
		}
		st.delL1, st.delL2 = l1, l2
	}
	s.exInput = st
	if e.inGlobal {
		// In a :g body the command reads no input: its text is what
		// follows the '|' (nvi ex_append.c ex_aci).
		st.lines, c.pipeRest = globalInputText(c.pipeRest)
		e.exInputFinish()
	}
	return nil
}

// globalInputText splits the text after "a|", "i|" or "c|" in a :g body into
// the lines to insert (nvi ex_aci): the lines are separated by newlines, an
// empty line is kept only at the end, and a line holding just "." ends the
// text, the rest being more commands for the body, which it returns.
func globalInputText(text string) (lines [][]rune, rest string) {
	for text != "" {
		line, after, nl := strings.Cut(text, "\n")
		if line != "" || !nl {
			if line == "." {
				return lines, after
			}
			lines = append(lines, []rune(line))
		}
		if nl && after == "" {
			lines = append(lines, nil) // a trailing newline: an empty line
		}
		text = after
	}
	return lines, ""
}

// exInputKey handles a keypress while collecting a/i/c input. Lines accumulate
// until one consisting solely of "." ends the command.
func (e *Engine) exInputKey(ev KeyEvent) {
	s := e.scr
	e.colonEditKey(ev, colonEditOpts{
		onEnter: func(line string) {
			s.colon = nil
			if line == "." {
				if s.mode == ModeExText {
					e.exEcho(".")
				}
				e.exInputFinish()
				return
			}
			if s.mode == ModeExText {
				e.exEcho(line)
			}
			s.exInput.lines = append(s.exInput.lines, []rune(line))
		},
		onEscape: func() {
			e.exInputFinish()
		},
	})
}

// exInputFinish inserts the collected lines into the buffer as one undo unit.
func (e *Engine) exInputFinish() {
	s := e.scr
	st := s.exInput
	s.exInput = nil
	if st == nil {
		return
	}
	e.beginChange()
	if st.kind == 'c' {
		for ln := st.delL2; ln >= st.delL1; ln-- {
			s.deleteLine(ln)
		}
		st.at = st.delL1 - 1
	}
	last := e.insertLinesAfter(st.at, st.lines)
	// No text after :c of every line leaves the file empty (0 lines), as in
	// nvi, so a later :w writes 0 bytes.
	e.endChange()
	if last < 1 {
		last = 1
	}
	s.cursor = Pos{Line: clampLine(s, last), Col: 0}
	s.clampCursor()
}

// insertLinesAfter inserts lines into the buffer after line `at` (at == 0 means
// before the first line), returning the last inserted line number.
func (e *Engine) insertLinesAfter(at int64, lines [][]rune) int64 {
	s := e.scr
	last := at
	for i, ln := range lines {
		if at == 0 && i == 0 {
			s.insertLine(1, cloneR(ln))
			last = 1
		} else {
			s.appendLine(last, cloneR(ln))
			last++
		}
	}
	return last
}

// ex a/i/c command entry points.
func (e *Engine) exAppend(c *exCmd) error { return e.exStartInput(c, 'a') }
func (e *Engine) exInsert(c *exCmd) error { return e.exStartInput(c, 'i') }
func (e *Engine) exChange(c *exCmd) error { return e.exStartInput(c, 'c') }

// exModeKey handles a keypress while in ex mode.
func (e *Engine) exModeKey(ev KeyEvent) {
	s := e.scr
	if ev.Rune == '\x1c' || (ev.Mods&ModCtrl != 0 && ev.Rune == '\\') {
		e.quitFromBackslash()
		return
	}
	e.colonEditKey(ev, colonEditOpts{
		onEnter: func(cmd string) {
			s.colon = nil
			trimmed := strings.TrimSpace(cmd)
			switch trimmed {
			case "vi", "visual", "vis":
				e.exEcho(":" + cmd)
				e.exitExMode()
				return
			}
			if trimmed == "" {
				if text, ok := e.ExStep(); ok {
					e.exEcho(text)
				} else {
					e.exEcho(":")
					e.exEcho(text)
				}
				return
			}
			e.exEcho(":" + cmd)
			if err := e.exExecute(cmd); err != nil {
				e.exEcho(err.Error())
			} else if s.msg != "" {
				e.exEcho(s.msg)
				s.msg = ""
			}
		},
	})
}

// --- print commands (also usable from the vi colon line) ---

func (e *Engine) exPrint(c *exCmd) error  { return e.printRange(c, false, false) }
func (e *Engine) exNumber(c *exCmd) error { return e.printRange(c, true, false) }
func (e *Engine) exList(c *exCmd) error   { return e.printRange(c, false, true) }

// printUsage is nvi's usage text for the print commands.
var printUsage = map[string]string{
	"print":  "[line [,line]] p[rint] [count] [#l]",
	"number": "[line [,line]] nu[mber] [count] [l]",
	"#":      "[line [,line]] # [count] [l]",
	"list":   "[line [,line]] l[ist] [count] [#]",
}

func (e *Engine) printRange(c *exCmd, number, list bool) error {
	l1, l2, err := e.rangeOf(c)
	if err != nil {
		return err
	}
	// The flags after the count add to the command's own: "2p #l" prints
	// the line numbered and listed (nvi ex_pr passes cmdp->iflags).
	if !c.takeFlags(c.arg) {
		return fmt.Errorf("Usage: %s", printUsage[c.def.full])
	}
	number = number || c.flags.hash
	list = list || c.flags.list
	c.flags.hash, c.flags.list, c.flags.print = false, false, false
	var out []string
	for ln := l1; ln <= l2; ln++ {
		out = append(out, e.exLineText(ln, number, list))
	}
	e.scr.cursor = Pos{Line: clampLine(e.scr, l2), Col: 0}
	e.presentExLines(out)
	return nil
}

// exLineText is line ln as ex prints it (nvi ex_print): numbered with "#",
// in list form with "l" or the list option.
func (e *Engine) exLineText(ln int64, number, list bool) string {
	runes := e.scr.printSet().expand(e.scr.lineRunes(ln))
	var text string
	if list || e.scr.opts.Bool("list") {
		text = FormatListLine(runes)
	} else {
		text = FormatRawBytes(runes) // raw file bytes as \xNN (nvi ex_prchars)
	}
	if number {
		text = fmt.Sprintf("%6d  %s", ln, text)
	}
	return text
}

// presentExLines shows ex command output: echoed to the transcript in ex (Q)
// mode, otherwise accumulated into the paged overlay (nvi vs_msg) so :p/:l/:#
// (and a :g whose body prints) appear in the screen body, not just the status
// line. Accumulating lets a :g/re/p collect every matched line into one overlay.
func (e *Engine) presentExLines(lines []string) {
	if e.startup || len(lines) == 0 {
		return
	}
	if e.scr.mode == ModeExText {
		for _, l := range lines {
			e.exEcho(l)
		}
		return
	}
	e.scr.pendingOutput = append(e.scr.pendingOutput, lines...)
}
