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
	e.mapMsgs = nil // the screen goes
	e.backgroundOtherScreens()
	e.scr.mode = ModeExText
	e.scr.colon = nil
	e.scr.cmdPrefix = ':'
}

// backgroundOtherScreens moves every displayed screen but the current one to
// the background queue and gives the current screen the whole terminal, as
// nvi v_dtoh (vi/vi.c) does when vi is left for ex: ex mode has one screen,
// and :vi comes back to that screen alone (v_init resets the geometry). The
// others stay reachable with :fg/:bg/:display. nvi reports them with
// "%d screens backgrounded; use :display to list them".
func (e *Engine) backgroundOtherScreens() {
	if len(e.screens) <= 1 {
		return
	}
	s := e.scr
	n := 0
	for _, sc := range e.screens {
		if sc != s {
			e.bg = append(e.bg, sc)
			n++
		}
	}
	e.screens = []*screen{s}
	e.setCur(0)
	s.roff, s.coff = 0, 0
	s.rows, s.cols = e.termH-1, e.termCols
	e.finishRelayout(s)
	s.msg = fmt.Sprintf("%d screens backgrounded; use :display to list them", n)
	s.msgKind = MsgInfo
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
// line, not the first. A -c/+cmd command that already ran (RunStartupCmd),
// or a -t tag that was found (its search follows file_cinit), owns the cursor
// instead.
func (e *Engine) EnterEx() {
	e.endPaused()
	if !e.startupCmdRan && !e.startupTagSet {
		if n := e.scr.store.Lines(); n > 0 {
			e.scr.cursor = Pos{Line: n, Col: e.scr.nviNonblank(n)}
			e.initPrevContext(e.scr) // file_cinit sets it here too (D544)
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
	// After a -t tag was found the command starts on the tag line: nvi's
	// file_cinit only queues it there, and it runs once the tag search
	// has moved the cursor (D393).
	if n := s.store.Lines(); n > 0 && !e.startupTagSet {
		s.cursor = Pos{Line: n, Col: 0}
		e.initPrevContext(s) // before the command runs (D544)
	}
	wasEx := s.mode == ModeExText
	savedMsg, savedKind := s.msg, s.msgKind
	s.msg, s.msgKind = "", MsgNone
	s.mode = ModeExText
	// A file the command enters sets statusMsg again: its status line is
	// not output (D357).
	savedStatus := e.statusMsg
	e.statusMsg = ""
	e.inStartupCmd = true

	e.exOut, e.exOutInv = nil, nil
	e.exLineMode, e.exSilent, e.noPrintDefault = true, silent, true
	e.exFnFailed, e.batchStartup = false, silent
	// A message the command gives without failing (lisp's, D398) has the
	// place msgq gives the -c command (ex_run_str's "-c option" name).
	oldName, oldLine := e.ifName, e.ifLine
	e.ifName, e.ifLine = "-c option", 1
	e.intrUnseen = false
	e.countLines = true
	err := e.exExecute(cmd)
	e.inStartupCmd = false
	errLine := e.ifLine
	e.ifName, e.ifLine = oldName, oldLine
	e.batchStartup = false
	out, inv := e.exOut, e.exOutInv
	e.exOut, e.exOutInv = nil, nil
	// nvi does not report what the -c command changed.
	s.modRpt()
	e.scr.modRpt()
	e.exLineMode, e.exSilent, e.noPrintDefault = false, false, false

	cur := e.scr // the command may have switched screens
	// The status line of a file the command entered is not written on
	// the ex screen: nvi's file_init only sets SC_STATUS, and the first
	// vi screen shows it, cut to fit (vs_resolve, MSTAT_TRUNCATE); ex
	// shows it before its first prompt (D357).
	status := e.statusMsg
	if status == "" {
		e.statusMsg = savedStatus
	}
	switch {
	case errors.Is(err, errInterrupted) && !silent:
		// What the command said before goes with the startup output
		// (D458).
		if m := intrDiscardMsg(err, "-c option", errLine); m != "" {
			out, inv = appendMsg(out, inv, m, MsgError)
		}
		e.startupCmdIntr = startupIntrSeen
		if e.intrUnseen {
			e.startupCmdIntr = startupIntrUnseen
		}
	case err != nil:
		var se *SourceError
		sourced := errors.As(err, &se) // has the file's place already
		for i, m := range strings.Split(err.Error(), "\n") {
			if m == "" { // errQuiet: an M_INFO message the batch drops
				continue
			}
			if i == 0 && msgKindOf(err) == MsgInfo {
				// nvi msgq puts the "-c option, 1: " prefix and the inverse
				// video only on M_ERR messages.
				out, inv = appendMsg(out, inv, m, MsgInfo)
				continue
			}
			if !sourced {
				m = msgAt("-c option", errLine, m)
			}
			out, inv = appendMsg(out, inv, m, MsgError)
		}
	case cur.msg != "" && cur.msg != status && !silent:
		out, inv = appendMsg(out, inv, cur.msg, cur.msgKind)
	}
	switch {
	case status != "":
		cur.msg, cur.msgKind = status, MsgInfo
		if cur == s {
			// nvi's SC_FSWITCH, still set when vi starts: the first
			// command's prompt is the short one (D357, D519).
			e.startSwitch = true
		}
	case cur == s:
		// The vi status row keeps the file-load message, as nvi's does.
		s.msg, s.msgKind = savedMsg, savedKind
	}
	if !wasEx {
		for _, x := range e.screens {
			if x.mode == ModeExText {
				x.mode = ModeCommand
				x.exTranscript, x.exTranscriptInv = nil, nil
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
	for i, l := range out {
		e.startupOut, e.startupInv = appendMarked(e.startupOut, e.startupInv, l, i < len(inv) && inv[i])
	}
	return err == nil
}

// Interrupt states of the startup command (startupCmdIntr).
const (
	startupIntrNone = iota
	startupIntrSeen
	startupIntrUnseen
)

// TakeStartupInterrupt reports, once, whether a ^C stopped the -c command
// (RunStartupCmd) (D458). The host then has vi report "Interrupted" after its
// first command (StartupInterrupted), as nvi does. noWait is set when the
// command failed without looking at the interrupt (a :r !cmd, :w !cmd or a
// shell expansion): nvi's wait for Enter after the startup output, which
// takes an interrupt not yet seen as its answer, then ends as soon as its
// prompt is written.
func (e *Engine) TakeStartupInterrupt() (intr, noWait bool) {
	st := e.startupCmdIntr
	e.startupCmdIntr = startupIntrNone
	return st != startupIntrNone, st == startupIntrUnseen
}

// StartupCmdEndsBatch reports whether the -c command that just failed ends
// a batch session before its script is read. nvi's ex_cmd sets
// SC_EXIT_FORCE in a script when a command's own function fails (no match,
// a bad :set, an empty tag stack), and common/main.c then ends the session
// (nvi with status 0; govi's host exits 1, user 2026-12-07). A command that fails in its parsing (unknown command, bad
// address, usage) does not, and the script runs (D320).
func (e *Engine) StartupCmdEndsBatch() bool { return e.exFnFailed }

// AddStartupMessage queues a startup error found by the host (a bad -w size)
// to be shown with the startup output (see TakeStartupOutput).
func (e *Engine) AddStartupMessage(msg string) {
	e.startupError(msg)
}

// startupError adds an error message to the startup output.
func (e *Engine) startupError(msg string) {
	e.startupLine(msg, MsgError)
}

// startupLine adds a line to the startup output: a message of the kind, or
// a line of output (MsgNone).
// What a startup source (EXINIT, an exrc file) writes goes there: nvi runs
// the sources on the ex screen, so their output and their messages are
// written on the terminal, and main then waits for Enter before vi starts
// (common/main.c SC_SCR_EX, vi/vs_msg.c vs_msg; D427).
func (e *Engine) startupLine(s string, kind MessageKind) {
	e.startupOut, e.startupInv = appendMsg(e.startupOut, e.startupInv, s, kind)
}

// ShowStartupOnScreen asks that the first screen show what the startup files
// printed and their errors, and wait for a key. A window has no terminal to
// write them on before the screen starts, as nvi does (D183).
func (e *Engine) ShowStartupOnScreen() { e.startupInWindow = true }

// showStartupOnScreen shows the startup output as the output of a command is
// shown: line by line, whatever opening the file reported below it, and the
// file's status line once a key has ended the wait. Even one line waits, as
// nvi's "Press Enter to continue" at the start does.
func (e *Engine) showStartupOnScreen() {
	s := e.scr
	if !e.startupInWindow || len(e.startupOut) == 0 || s.mode != ModeCommand || s.marea != nil {
		return
	}
	lines := e.TakeStartupLines()
	e.showRecoveryMsgs()
	msgs, status := e.msgQueue, ""
	e.msgQueue = nil
	switch {
	case s.msg != "" && s.msg == e.statusMsg:
		status = s.msg
	case s.msg != "":
		msgs = append(msgs, queuedMsg{text: s.msg, kind: s.msgKind})
	}
	e.statusMsg = ""
	a := e.msgAreaFor(s)
	for _, l := range lines {
		kind := MsgNone
		if l.Inverse {
			kind = MsgError
		}
		a.output(kind, l.Text+"\n")
	}
	for _, m := range msgs {
		a.show(m)
	}
	a.finish()
	a.scroll(swPlain)
	a.afterMsg = status
	e.showArea(s, 0)
}

// ShowOpenMessages moves what opening the first file queued ahead of its
// status line (the warning for a directory) to the startup output. The host
// calls it when nvi's screen is still ex's as the file is opened, in ex mode
// and with -c: the message is written on the terminal at once there, and vi
// has none of it (D554).
func (e *Engine) ShowOpenMessages() {
	for _, m := range e.msgQueue {
		e.startupLine(m.text, m.kind)
	}
	e.msgQueue = nil
}

// flushStartupMsg moves the message a startup source's command left on the
// message line to the startup output, as nvi's msgq writes it on the ex
// screen at once (D427). An error message gets the source's place in front
// when it does not have it (msgq's if_name prefix, M_ERR only). The status
// line of a file a command entered is not a message there: nvi shows it
// when vi starts (vs_resolve, SC_STATUS), so it stays.
func (e *Engine) flushStartupMsg() {
	s := e.scr
	if s.msg == "" || s.msg == e.statusMsg {
		return
	}
	m, kind := s.msg, s.msgKind
	if w := e.msgWhere(); kind == MsgError && w != "" && !strings.HasPrefix(m, w) && !strings.HasPrefix(m, "Error: "+w) {
		m = e.placeMsg(m)
	}
	e.startupLine(m, kind)
	s.msg, s.msgKind = e.statusMsg, MsgNone
	if s.msg != "" {
		s.msgKind = MsgInfo
	}
}

// TakeStartupOutput returns and clears what the -c/+cmd command printed (see
// RunStartupCmd). A terminal host prints it before starting the screen and,
// when there is any, waits for Enter ("Press Enter to continue: ", nvi
// common/main.c); the batch host copies it to standard output.
func (e *Engine) TakeStartupOutput() []string {
	return exLineTexts(e.TakeStartupLines())
}

// TakeStartupLines is TakeStartupOutput with the error messages marked, which
// nvi writes in inverse video (vi/vs_msg.c vs_msg in ex mode).
func (e *Engine) TakeStartupLines() []ExLine {
	out := e.exLines(e.startupOut, e.startupInv)
	e.startupOut, e.startupInv = nil, nil
	return out
}

// ExLine is a line a line-oriented ex host prints. Inverse marks an error
// message, which nvi writes in inverse video (vi/vs_msg.c vs_msg: M_ERR with
// SA_INVERSE, also in ex mode, where the terminal has standout); it is never
// set with the noinverseerrors option.
type ExLine struct {
	Text    string
	Inverse bool
}

// InverseErrors reports whether error messages are shown in inverse video
// (the inverseerrors option).
func (e *Engine) InverseErrors() bool { return e.scr.opts.Bool("inverseerrors") }

// exLines pairs lines with their error marks (appendMarked) as ExLines.
func (e *Engine) exLines(lines []string, marks []bool) []ExLine {
	if lines == nil {
		return nil
	}
	inv := e.InverseErrors()
	out := make([]ExLine, len(lines))
	for i, l := range lines {
		out[i] = ExLine{Text: l, Inverse: inv && i < len(marks) && marks[i]}
	}
	return out
}

// exLineTexts is the text of lines.
func exLineTexts(lines []ExLine) []string {
	if lines == nil {
		return nil
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.Text
	}
	return out
}

// appendMarked appends s to lines and, when mark is set, marks it in marks,
// which runs parallel to lines but may be shorter: a line past its end is
// not marked.
func appendMarked(lines []string, marks []bool, s string, mark bool) ([]string, []bool) {
	if mark {
		for len(marks) < len(lines) {
			marks = append(marks, false)
		}
		marks = append(marks, true)
	}
	return append(lines, s), marks
}

// appendMsg appends s, a message of the given kind, to lines as it is shown
// (MessageText), and marks it when it is an error message. A line of output
// (MsgNone) is appended as it is.
func appendMsg(lines []string, marks []bool, s string, kind MessageKind) ([]string, []bool) {
	if kind != MsgNone {
		s = MessageText(s)
	}
	return appendMarked(lines, marks, s, kind == MsgError)
}

// exOutKind is the kind to write line i of exOut with: an error message, or a
// line as it is (an informative message in it is MessageText already).
func (e *Engine) exOutKind(i int) MessageKind {
	if i < len(e.exOutInv) && e.exOutInv[i] {
		return MsgError
	}
	return MsgNone
}

// TakeMessage returns and clears the pending status message, if any. A
// line-oriented ex host prints it before the first prompt (e.g. the file-load
// line at an ex-mode startup), where a screen host shows it on the status row.
func (e *Engine) TakeMessage() (string, MessageKind) {
	m, k := e.scr.msg, e.scr.msgKind
	e.scr.msg, e.scr.msgKind = "", MsgNone
	if k != MsgNone {
		m = MessageText(m)
	}
	return m, k
}

// ExPrompt returns the prompt a line host prints before reading the next line:
// ":" normally, or while an a/i/c command is collecting input text the
// autoindent of the next line ("" without autoindent).
func (e *Engine) ExPrompt() string {
	if sc := e.scr.subConfirm; sc != nil && sc.line {
		// A :s///c question: the ^ line under the match, ending in
		// "[ynq]", with no newline (nvi ex_scprint).
		return sc.prompt
	}
	if e.scr.exInput != nil {
		// The autoindent the next line starts with (nvi txt_prompt prints
		// it); the host prints it and the engine puts it back in front of
		// the line read.
		return string(e.scr.colon)
	}
	if !e.scr.opts.Bool("prompt") {
		return ""
	}
	return ":"
}

// ExInputCtrlD handles a ^D typed on a terminal while a line host collects
// a/i/c text: typed is what the line holds after the autoindent. nvi reads it
// as ^D (ex/ex_txt.c): after the indent alone it moves the indent back a
// shiftwidth, and 0^D and ^^D take the indent away, the 0 or ^ included, the
// latter for this line only. Anywhere else it is discarded. It returns what
// the line holds now, and whether the host has to show the line again, from
// ExPrompt on.
func (e *Engine) ExInputCtrlD(typed string) (rest string, redraw bool) {
	s := e.scr
	st := s.exInput
	if st == nil || !st.ai || len(s.colon)+len(typed) == 0 {
		return typed, false
	}
	switch typed {
	case "":
		e.exInputCtrlD(st)
	case "^":
		st.nextIndent, st.keepIndent = s.colon, true
		s.colon, st.aiLen = nil, 0
	case "0":
		s.colon, st.aiLen = nil, 0
	default:
		return typed, false
	}
	return "", true
}

// ExCollecting reports whether an a/i/c command is collecting input text,
// so that the next line read is text, not a command.
func (e *Engine) ExCollecting() bool { return e.scr.exInput != nil }

// ExConfirming reports whether a :s///c command waits for an answer, so
// that the next line read is the answer (its first character: y, n or q),
// not a command. The host prints ExPrompt, with no newline, before reading
// it (D383).
func (e *Engine) ExConfirming() bool {
	sc := e.scr.subConfirm
	return sc != nil && sc.line
}

// ExConfirmEOF ends a :s///c session whose answers ran out, at the end of a
// script or a closed input: nvi's ex_txt fails, so the :s fails, with no
// message of its own (D383). The commands it held up are discarded. It
// returns what the host prints and the error the command line ended with.
func (e *Engine) ExConfirmEOF() ([]string, error) {
	if !e.ExConfirming() {
		return nil, nil
	}
	e.exOut, e.exOutInv = nil, nil
	e.exLineMode = true
	defer func() { e.exLineMode = false }()
	err := e.endSubstConfirm(errQuiet)
	return e.exOut, err
}

// ExFeedLine processes one line entered at the ex prompt by a line-oriented host
// (which has already echoed it) and returns the output lines to print. Entering
// "visual"/"vi" leaves ex mode (ExActive then reports false).
func (e *Engine) ExFeedLine(line string) []string {
	return exLineTexts(e.ExFeed(line))
}

// ExFeed is ExFeedLine with the error messages marked, for the host to show
// in inverse video.
func (e *Engine) ExFeed(line string) []ExLine {
	lines, _ := e.ExFeedResult(line)
	return lines
}

// ExFeedResult is ExFeed plus the error the command line ended with. A
// scripted session (G_SCRIPTED) uses it to stop after a failure.
func (e *Engine) ExFeedResult(line string) ([]ExLine, error) {
	out, err := e.exFeed(line, false)
	lines := e.exLines(out, e.exOutInv)
	e.exOut, e.exOutInv = nil, nil
	return lines, err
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
	e.exOut, e.exOutInv = nil, nil
	e.batchVisual, e.batchVisualAt = false, 0
	e.statusNewFile = ""
	e.settleFileCount()
	e.exLineMode = true
	e.exSilent = silent
	defer func() { e.exLineMode, e.exSilent = false, false }()

	if st := e.scr.exInput; st != nil {
		// The host printed the autoindent (ExPrompt) and read the rest.
		e.exInputLine(st, string(e.scr.colon)+line)
		return e.exOut, nil
	}
	if e.ExConfirming() {
		// The answer to a :s///c question (ExPrompt). The command line it
		// held up may go on, and end with an error, here.
		return e.exFeedDone(e.substConfirmLine(line), silent)
	}

	if IsBackslashLine(line) {
		e.quitFromBackslash()
		e.exOutInv = nil
		return []string{QuitCommandDisplay}, nil
	}

	line = e.exBeautify(line)
	trimmed := trimExBlanks(line)
	switch trimmed {
	case "vi", "visual", "vis":
		// A batch script has no terminal for vi, and with noopen ex
		// may not enter it: exVisual gives the error.
		if !silent && e.scr.opts.Bool("open") {
			e.exitExMode()
			return nil, nil
		}
	}
	if trimmed == "" {
		text, ok := e.ExStep()
		if !ok && silent {
			return e.exOut, errors.New(text) // a batch script stops here, like nvi's
		}
		// A script on a terminal (vi, stdin redirected, then Q) stops
		// too, and the message names the script line (D485).
		if !ok && e.scripted {
			if e.ifName != "" {
				text = msgAt(e.ifName, e.ifLine, text)
			}
			e.exOut, e.exOutInv = appendMarked(e.exOut, e.exOutInv, text, true)
			return e.exOut, errors.New(text)
		}
		e.exOut, e.exOutInv = appendMarked(e.exOut, e.exOutInv, text, !ok)
		return e.exOut, nil
	}
	e.countLines = e.ifName != "" // a script
	return e.exFeedDone(e.exExecute(line), silent)
}

// exFeedDone ends exFeed's run of a command line that ended with err: a
// script gets the error back, a terminal its messages printed.
func (e *Engine) exFeedDone(err error, silent bool) ([]string, error) {
	if err != nil {
		if silent {
			e.statusPending = false
			return e.exOut, err
		}
		if errors.Is(err, errInterrupted) && e.exPrompting() {
			// ex_cmd's message, then the ex loop's.
			if m := intrDiscardMsg(err, "", 0); m != "" {
				e.exOut, e.exOutInv = appendMsg(e.exOut, e.exOutInv, m, MsgError)
			}
			err = errInterrupted
		}
		var se *SourceError
		sourced := errors.As(err, &se)
		for i, m := range strings.Split(err.Error(), "\n") {
			if m == "" {
				continue
			}
			// A script names its line (nvi msgq if_name "script"). A
			// :source'd file already carries its own place.
			if e.scripted && e.ifName != "" && !sourced {
				m = msgAt(e.ifName, e.ifLine, m)
			}
			kind := MsgError
			if i == 0 {
				kind = msgKindOf(err)
			}
			e.exOut, e.exOutInv = appendMsg(e.exOut, e.exOutInv, m, kind)
		}
	} else if e.scr.msg != "" && e.ExActive() {
		// A command that put a vi screen in front (:q bringing back a
		// background screen) leaves its message for that screen's status
		// line. The queued file status is printed after everything else.
		show := !silent
		m := e.scr.msg
		if silent && e.scr.msgKind == MsgError {
			// An error message from a command that still succeeds
			// (":display t" with too few columns): nvi's msgq drops
			// only M_INFO in silent mode (common/msg.c), and a script
			// names its line.
			show = true
			if w := e.msgWhere(); w != "" && !strings.HasPrefix(m, w) && !strings.HasPrefix(m, "Error: "+w) {
				m = e.placeMsg(m)
			}
		}
		if e.scr.msg == e.statusMsg && (e.statusPending || e.silent || e.batch) {
			show = false
		}
		if show {
			e.exOut, e.exOutInv = appendMsg(e.exOut, e.exOutInv, m, e.scr.msgKind)
		}
		e.scr.msg = ""
	}
	if silent {
		e.statusPending = false
		return e.exOut, nil
	}
	e.flushExStatus()
	// The lines above are what a terminal prints, including the
	// "script, N:" prefix. The error is returned as well so a scripted
	// session can stop (nvi ex.c returns 1 when G_SCRIPTED). A silent
	// line already returned it, unprinted, for the batch host.
	return e.exOut, err
}

// holdsFileStatus reports whether msg is the file-entry line that ex has
// not printed yet, or that a silent session drops.
func (e *Engine) holdsFileStatus(msg string) bool {
	if msg == "" || msg != e.statusMsg {
		return false
	}
	return e.statusPending || e.silent || e.batch
}

// flushExStatus prints the file-entry line file_init queued (nvi SC_STATUS),
// after the command line's other output and before the next prompt (D480).
// The text stays govi's file-entry line (D193). A silent session shows none.
func (e *Engine) flushExStatus() {
	if !e.statusPending || e.exSilent || e.silent || e.batch || e.inStartupCmd {
		return
	}
	e.statusPending = false
	if e.statusMsg == "" || !e.ExActive() {
		return
	}
	e.exEchoMsg(e.statusMsg, MsgInfo)
}

// BatchVisual reports whether the batch script line just run (ExBatchLine)
// ran :visual, and how many of its output lines came before it. nvi
// switches to vi at the end of such a line and fails, as it has no
// terminal: "Vi's standard input and output must be a terminal", exit 1.
// What the rest of the line printed, and its errors, go to nvi's message
// queue, which is written to standard error at the exit (common/gs.c
// gs_end, "ex/vi: " in front of an error) (D337).
func (e *Engine) BatchVisual() (before int, ok bool) {
	return e.batchVisualAt, e.batchVisual
}

// ExInterrupt handles an interrupt that a line host took while it waited for
// a line in ex mode. An a/i/c command collecting text ends, keeping the
// lines entered, and "Interrupted" is returned to be printed; at the ":"
// prompt nothing is done (nvi ex.c starts a new line and prompts again).
// No bell is rung, as in nvi's ex.
func (e *Engine) ExInterrupt() string {
	if e.ExConfirming() {
		// At a :s///c question an interrupt is q (nvi ex_subst.c): the
		// command line stops, "Interrupted".
		e.exOut, e.exOutInv = nil, nil
		e.exLineMode = true
		err := e.endSubstConfirm(confirmQuitErr{})
		e.exLineMode = false
		lines := e.exOut
		e.exOut, e.exOutInv = nil, nil
		if err != nil {
			lines = append(lines, strings.Split(MessageText(err.Error()), "\n")...)
		}
		return strings.Join(lines, "\n")
	}
	if e.scr.exInput == nil {
		return ""
	}
	e.exInputInterrupt()
	return "Interrupted"
}

// ExScroll runs the ex ^D command, which a line host reads when ^D is typed
// at the start of the ":" line (nvi C_SCROLL): the lines after the current
// one, as many as the scroll option says, are printed. It returns the
// output, or the error when the current line is the last.
func (e *Engine) ExScroll() ([]string, error) {
	e.exOut, e.exOutInv = nil, nil
	e.exLineMode = true
	defer func() { e.exLineMode = false }()
	err := e.exExecute("\x04")
	return e.exOut, err
}

// ScriptLine is the line of the script the last command run stood on: the one
// SetScriptLine gave, or one after it when the text it ran holds several
// commands.
func (e *Engine) ScriptLine() int { return e.ifLine }

// SetScriptLine records that the next batch command is line n of the script
// on standard input, so an error message it shows without failing (a :!
// utility's exit status) starts with "script, n: " as in nvi (ex/ex.c sets
// if_name to "script" when G_SCRIPTED, which is !isatty(stdin), not -s;
// common/msg.c msgq adds the prefix). The host calls it only then. The
// commands that fail are prefixed by the batch runner itself.
func (e *Engine) SetScriptLine(n int) {
	e.ifName, e.ifLine = "script", n
}

// msgWhere is the "name, line: " prefix nvi's msgq puts on an error message
// from a command the user did not type, or "" for a typed command.
func (e *Engine) msgWhere() string {
	if e.ifName == "" {
		return ""
	}
	return fmt.Sprintf("%s, %d: ", e.ifName, e.ifLine)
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
	e.scr.setExCursor(next, e.scr.cursor.Col)
	return e.exLineText(next, e.scr.opts.Bool("number"), false), true
}

// exPrintLines prints lines [l1, l2] to the ex output and sets the current line
// to the last one printed -- the ex behavior for a bare line address. col is
// the address's column (setExCursor).
func (e *Engine) exPrintLines(l1, l2 int64, col int) error {
	// This is nvi's default print command, which the number option
	// numbers like any print (ex.c E_C_HASH).
	var out []string
	for ln := l1; ln <= l2; ln++ {
		out = append(out, e.exLineText(ln, e.scr.opts.Bool("number"), false))
	}
	e.presentExLines(out)
	e.scr.setExCursor(l2, col)
	return nil
}

// setExCursor makes ln the current line after a print command, a bare address
// included. The cursor keeps the last address's column, which shows when vi is
// entered: the match's for a search, the cursor's for ".", "+", "-" or no
// address, 0 for a number (nvi ex_pr; D583, D532). In a line that does not
// reach the column vi stays on the last character; in ex it is 0, which is
// where nvi's nonblank() puts it when vi is entered.
func (s *screen) setExCursor(ln int64, col int) {
	ln = clampLine(s, ln)
	if s.mode == ModeExText && col >= s.lineLen(ln) {
		col = 0
	}
	s.cursor = Pos{Line: ln, Col: col}
	s.clampCursor()
}

// exitExMode returns to vi command mode. Entering vi centers the cursor line
// in the new screen (nvi vi.c v_init sets SC_SCR_CENTER). The cursor goes on to
// the next nonblank from the column it has (ex_visual.c), and a smaller window
// from an earlier z is back at the window option's size (v_init).
func (e *Engine) exitExMode() {
	e.scr.mode = ModeCommand
	e.scr.colon = nil
	e.scr.exTranscript, e.scr.exTranscriptInv = nil, nil
	e.scr.mapRows = e.scr.windowVal()
	e.scr.minMapRows = e.scr.mapRows
	e.scr.centerNext = true
	e.scr.cursor.Col = e.scr.nnbFrom(e.scr.cursor.Line, e.scr.cursor.Col)
	e.scr.scrollToCursor()
}

// exVisual implements :visual / :vi. A bare :vi returns to vi mode from ex
// mode, and :Vi (capitalized) opens the current file in a new split screen.
// nvi's vi-mode form is a separate command-table entry (C_VISUAL_VI) that is
// ex_edit itself -- ":vi[sual][!] [+cmd] [file]" edits another file -- so with
// an argument this delegates to exEdit (which also handles the capital form).
func (e *Engine) exVisual(c *exCmd) error {
	if e.onExScreen() && !c.newScreen {
		// In ex mode, and in a startup file, :visual is nvi's
		// C_VISUAL_EX entry: "[line] vi[sual] [-|.|+|^] [window_size]
		// [flags]", which takes no file name and enters vi on the line
		// (ex/ex_visual.c).
		// The entry's syntax has no "!" (nvi ex_cmd.c C_VISUAL_EX): in
		// ":vi!" it is left over in the argument (D486).
		pos, err := parseVisualArgs(c)
		if err != nil {
			return err
		}
		// With the open option off ex may not enter vi (ex_visual.c;
		// D348). nvi's vi-mode :visual is ex_edit, which does not look.
		if !e.scr.opts.Bool("open") {
			return fmt.Errorf("The visual command requires that the open option be set")
		}
		if e.exSilent && e.inGlobal {
			// In a :global nvi runs vi at once (ex_visual), which fails
			// with no terminal; its message is lost and the script stops.
			return errVisualNoTerm
		}
		if c.addrCount > 0 {
			lno := c.addr1
			if lno < 1 {
				lno = 1
			}
			lno = clampLine(e.scr, lno)
			e.scr.cursor = Pos{Line: lno, Col: e.scr.nnbFrom(lno, e.scr.cursor.Col)}
		}
		switch {
		case e.startup:
			// A startup file: vi is where the editor goes next anyway.
		case e.batchStartup:
			// A batch -c command: nvi's main.c switches back to ex
			// mode after it, so this changes nothing.
		case e.exSilent:
			// A batch script line: the switch to vi happens, and
			// fails, at the end of the line (BatchVisual).
			if !e.batchVisual {
				e.batchVisual, e.batchVisualAt = true, len(e.exOut)
			}
		default:
			e.exitExMode()
			e.visualPosition(pos, c.flags)
		}
		c.flags = exFlags{}
		return nil
	}
	if trimExBlanks(c.arg) != "" || c.plus {
		if err := e.exEdit(c); err != nil {
			return err
		}
		if e.scr.mode == ModeExText {
			e.exitExMode()
		}
		return nil
	}
	if c.newScreen {
		if err := e.editNewScreen(""); err != nil {
			return err
		}
		e.noteFileScreen() // :Vi is a new screen (SC_SSWITCH)
		return nil
	}
	if e.scr.mode == ModeExText {
		e.exitExMode()
		return nil
	}
	// In vi mode :visual is nvi's C_VISUAL_VI, ex_edit: with no file it
	// edits the current file again, as :edit does.
	return e.exEdit(c)
}

// parseVisualArgs parses the argument of ex mode's :visual, nvi's syntax "2c11":
// what :z takes, but for the "=" and a count of zero.
func parseVisualArgs(c *exCmd) (zArgs, error) {
	z, err := parseZArgs(c)
	switch {
	case err == errAddrOverflow:
		return z, err
	case err != nil || z.types&zEqual != 0:
		return z, fmt.Errorf("Usage: [line] vi[sual] [-|.|+|^] [window_size] [flags]")
	case z.hasCount && z.count == 0:
		return z, fmt.Errorf("Count may not be zero")
	}
	return z, nil
}

// visualPosition places the cursor line where the argument of ex's :visual
// asks, now that vi has the screen. nvi types vi's z command, as "50z-10"
// (ex/ex_visual.c), and sets the option a # or l flag names. Without a position
// character, or with several, it does neither, whatever the count and flags
// say (D611). Not copied: z takes the window size before its type, "50z10-", so
// nvi's keys do not set it, and leave the 10 as the count of the next command
// typed. Here the size is the window's, as the manual has it.
func (e *Engine) visualPosition(z zArgs, flags exFlags) {
	typ, ok := map[int]rune{zDash: '-', zDot: '.', zPlus: '+', zCarat: '^'}[z.types]
	if !ok {
		return
	}
	s := e.scr
	switch {
	case flags.hash && !flags.list && !flags.print:
		s.opts.b["number"] = true
	case flags.list && !flags.hash && !flags.print:
		s.opts.b["list"] = true
	}
	prev := s.cursor
	win := int(min(z.count, int64(s.rows)))
	if e.screenPosition(e.vi, typ, prev.Line, true, win, z.hasCount) {
		s.cursor.Col = s.nviNonblank(s.cursor.Line)
	}
	e.setPrevContext(prev, s.cursor, absLine)
}

// exVsplit implements :vsplit [file] -- split the screen vertically and edit the
// file (or the current file) in the new screen to the right (nvi vs_vsplit).
func (e *Engine) exVsplit(c *exCmd) error {
	// :vs takes the +cmd argument too (nvi's C_VSPLIT entry is ex_edit).
	path := trimExBlanks(c.arg)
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
		e.scr.altFile = path
	}
	if err := e.vsplitNewScreen(path); err != nil {
		return err
	}
	return e.afterFileScreen(e.plusLine(c), plusNewScreen)
}

// exEcho emits a line of ex output: to the line-host buffer when one is driving
// (Q line mode), otherwise appended to the in-screen transcript.
func (e *Engine) exEcho(s string) {
	if e.startup {
		e.startupLine(s, MsgNone)
		return
	}
	if e.exLineMode {
		e.exOut = append(e.exOut, s)
		return
	}
	e.scr.exTranscript = append(e.scr.exTranscript, s)
}

// exEchoMsg emits a message as a line of ex output, as exEcho does, marking
// an error message (kind MsgError), which nvi's ex writes in inverse video
// (vi/vs_msg.c vs_msg, SA_INVERSE).
func (e *Engine) exEchoMsg(s string, kind MessageKind) {
	if e.startup {
		e.startupLine(s, kind)
		return
	}
	if e.exLineMode {
		e.exOut, e.exOutInv = appendMsg(e.exOut, e.exOutInv, s, kind)
		return
	}
	e.scr.exTranscript, e.scr.exTranscriptInv = appendMsg(e.scr.exTranscript, e.scr.exTranscriptInv, s, kind)
}

// showOutput presents multi-line command output: appended to the transcript in
// ex mode, or shown as an overlay (dismissed by the next key) in vi mode.
func (e *Engine) showOutput(lines []string) {
	// A line wider than the screen comes broken into several (exLineText).
	var split []string
	for _, l := range lines {
		split = append(split, strings.Split(l, "\n")...)
	}
	if e.scr.mode == ModeExText || e.startup {
		for _, l := range split {
			e.exEcho(l)
		}
		return
	}
	e.scr.pendingOutput = append(e.scr.pendingOutput, split...)
	e.pageOutput()
}

// printLine emits a line of command output: to the transcript in ex mode, or to
// the message line in vi mode.
func (e *Engine) printLine(s string) {
	if e.scr.mode == ModeExText || e.startup {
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
			e.pageOutput()
			return
		}
		e.gMsg, e.gMsgSet = s, true
	}
	// MsgNone: a line of output, which gets no period (nvi M_NONE).
	e.scr.msg, e.scr.msgKind = s, MsgNone
}

// exInputState collects the text typed after an ex a/i/c command until a line
// containing only "." terminates it; the collected lines are then inserted.
type exInputState struct {
	kind         rune  // 'a' append, 'i' insert, 'c' change
	at           int64 // insert collected lines after this line (a/i)
	delL1, delL2 int64 // lines to delete first (c)
	lines        [][]rune

	// Autoindent (nvi ex/ex_txt.c with TXT_AUTOINDENT): each line starts
	// with the previous line's indent, which is in s.colon before anything
	// is typed. aiLen counts those characters (TEXT.ai).
	ai    bool
	aiLen int
	// ^^D takes the indent from this line only: with keepIndent the next
	// line gets nextIndent, the indent this one had.
	keepIndent bool
	nextIndent []rune

	// screen is the ex input screen of an a/i/c typed from vi (nvi switches
	// to its ex screen, ex/ex_append.c): the command line, "Entering ex
	// input mode." and the lines entered. nil otherwise.
	screen []string
}

// exInputActive reports whether ex input (a/i/c) is collecting lines.
func (e *Engine) exInputActive() bool { return e.scr.exInput != nil }

// exStartInput begins collecting input for an a/i/c command.
func (e *Engine) exStartInput(c *exCmd, kind rune) error {
	s := e.scr
	// a and i take nothing but "!" (nvi syntax "!"), c a count ("!ca"; the
	// count is taken by rangeOf below).
	if kind != 'c' && trimExBlanks(c.arg) != "" {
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
		if trimExBlanks(c.arg) != "" {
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
		return nil
	}
	s.colon = nil
	s.resetColonEdit()
	// Text after a '|' is the first line(s) of input, not a command, and
	// more is then read (nvi ex_aci save_cmd: ":a|foo" appends foo; ":2a|x"
	// must not run :x). Inside a :g the body's own rules apply.
	if rest := c.pipeRest; rest != "" && !e.inGlobal {
		c.pipeRest = ""
		for rest != "" {
			i := strings.IndexByte(rest, '\n')
			if i < 0 {
				st.lines = append(st.lines, []rune(rest))
				break
			}
			if i > 0 {
				st.lines = append(st.lines, []rune(rest[:i]))
			}
			rest = rest[i+1:]
			if rest == "" { // a trailing newline is an empty line
				st.lines = append(st.lines, nil)
			}
		}
	}
	// The ! flag turns autoindent off, and a script (nvi G_SCRIPTED) never
	// has it (ex/ex_append.c, ex/ex_txt.c). -s at a terminal is silent
	// only, so autoindent stays (D485).
	if s.opts.Bool("autoindent") && !c.force && !e.exSilent && !e.scripted && !e.inGlobal {
		st.ai = true
		// The first line takes its indent from the addressed line (nvi sets
		// sp->lno to addr1): the line appended after, the line inserted
		// before, or for :c the line that follows the changed ones. nvi
		// reads that line even when :c changed the last line and fails
		// with "unable to retrieve line"; govi uses no indent then.
		var src int64
		switch kind {
		case 'a':
			src = st.at
		case 'i':
			if c.addrCount > 0 {
				src = c.addr2
			} else {
				src = s.cursor.Line
			}
		case 'c':
			src = st.delL2 + 1
		}
		if src >= 1 && src <= s.store.Lines() {
			s.colon = leadingWhitespace(s.lineView(src))
			st.aiLen = len(s.colon)
		}
	}
	if s.mode != ModeExText && !e.exLineMode && !e.startup && !e.inGlobal {
		st.screen = []string{e.colonLine, "Entering ex input mode."}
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

// exInputLine takes one line of a/i/c text (the autoindent included): a line
// that is only "." after the autoindent ends the input (nvi TXT_DOTTERM),
// any other is collected, and the next line gets its indent.
func (e *Engine) exInputLine(st *exInputState, line string) {
	s := e.scr
	line = e.exBeautify(line)
	r := []rune(line)
	if st.screen != nil {
		st.screen = append(st.screen, FormatColonLine(r, s.opts.Int("tabstop"), false, s.statusCols()))
	} else if s.mode == ModeExText && !e.exLineMode {
		e.exEcho(line)
	}
	if len(r) == st.aiLen+1 && r[st.aiLen] == '.' {
		s.colon = nil
		e.exInputFinish()
		return
	}
	st.lines = append(st.lines, r)
	s.colon = nil
	st.aiLen = 0
	if st.ai {
		// v_txt_auto: the indent of the line just entered.
		s.colon = leadingWhitespace(r)
		if st.keepIndent {
			s.colon = st.nextIndent // ^^D: the indent from before it
		}
		st.aiLen = len(s.colon)
	}
	st.nextIndent, st.keepIndent = nil, false
}

// exInputInterrupt ends a/i/c input on an interrupt: the line being typed
// is discarded and the others are kept (nvi ex_txt E_INTERRUPT), and vi
// comes back with no continue prompt.
func (e *Engine) exInputInterrupt() {
	s := e.scr
	if st := s.exInput; st != nil {
		st.screen = nil
		s.colon = nil
		e.exInputFinish()
		if s.mode != ModeExText {
			// The report exInputFinish left follows it: "Interrupted;
			// 3 lines deleted" (D500).
			rpt := s.msg
			s.msg, s.msgKind = "Interrupted", MsgError
			if rpt != "" {
				e.joinReport(rpt)
			}
		}
	}
}

// exInputCtrlD is ^D on an a/i/c text line (nvi ex/ex_txt.c K_CNTRLD): with
// autoindent and nothing typed after the indent it moves the indent back a
// shiftwidth (txt_dent); anything else discards it. nvi reads the line
// through the tty in canonical mode, where from vi (:a) a ^D reaches it only
// at the start of the typed text, so its 0^D and ^^D forms do not fire and
// the 0 or ^ stays in the line; govi does the same. In ex mode they work: see
// ExInputCtrlD.
func (e *Engine) exInputCtrlD(st *exInputState) {
	s := e.scr
	n := len(s.colon)
	if !st.ai || n == 0 || n > st.aiLen {
		return
	}
	// Back to the previous shiftwidth column, in tabs and spaces.
	ts, sw := s.opts.Int("tabstop"), s.opts.Int("shiftwidth")
	scno := 0
	for _, r := range s.colon {
		if r == '\t' {
			scno += ts - scno%ts
		} else {
			scno++
		}
	}
	scno--
	if sw > 0 {
		scno -= scno % sw
	}
	s.colon = makeIndent(max(scno, 0), ts)
	st.aiLen = len(s.colon)
}

// exInputKey handles a keypress while collecting a/i/c input. Lines accumulate
// until one consisting solely of "." ends the command.
func (e *Engine) exInputKey(ev KeyEvent) {
	s := e.scr
	st := s.exInput
	if !s.cmdLiteralNext && !s.cmdHexMode {
		// ex_txt reads the line from the terminal: <Esc>, ^X and ^Q are
		// ordinary characters there (the tty's literal-next is ^V alone,
		// D366), and ^D is the autoindent key.
		r, ok := ctrlRune(ev)
		if !ok {
			r = ev.Rune
			if ev.Key == KeyEscape {
				r = 0x1b
			}
		}
		switch r {
		case 0x1b, 0x18, 0x11:
			s.colon = append(s.colon, r)
			return
		case 0x04:
			e.exInputCtrlD(st)
			return
		}
	}
	e.colonEditKey(ev, colonEditOpts{
		onEnter: func(line string) {
			e.exInputLine(st, line)
		},
		onEscape: func() { e.exInputInterrupt() },
	})
	st.aiLen = min(st.aiLen, len(s.colon)) // an erase may take the indent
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
		// The replaced lines are cut into the default buffer (ex/ex_append.c
		// ex_aci: cut(sp, NULL, ..., CUT_LINEMODE) before del).
		if st.delL2 >= st.delL1 {
			s.regs.StoreYank(0, e.collectLines(st.delL1, st.delL2))
		}
		for ln := st.delL2; ln >= st.delL1; ln-- {
			s.deleteLine(ln)
		}
		s.rptCount(rptDeleted, st.delL2-st.delL1+1) // nvi common/delete.c del
		st.at = st.delL1 - 1
	}
	last := e.insertLinesAfter(st.at, st.lines)
	// No text after :c of every line leaves the file empty (0 lines), as in
	// nvi, so a later :w writes 0 bytes.
	e.endChange()
	if last < 1 {
		last = 1
	}
	// Only the line moves: ex_aci sets sp->lno and leaves the column, which
	// vi then pulls back onto the line (nvi ex/ex_append.c, vi/v_ex.c
	// v_ex_done; D289).
	s.cursor = Pos{Line: clampLine(s, last), Col: s.cursor.Col}
	s.clampCursor()
	if st.screen != nil {
		// Back to vi through nvi's "Press any key to continue" prompt,
		// with the ex input screen still showing.
		lines := st.screen
		if n := s.exInputRows(); len(lines) > n {
			lines = lines[len(lines)-n:]
		}
		// The input screen stays above the prompt, with no divider (nvi
		// wrote it on the bottom rows as ex text), and the wait is the one
		// that ends an ex command (vs_ex_resolve SCROLL_W_EX).
		s.pendingOutput = nil
		s.marea = nil
		a := e.msgAreaFor(s)
		if n := a.lastLine(); len(lines) > n {
			lines = lines[len(lines)-n:]
		}
		for i, l := range lines {
			a.scr[a.lastLine()-len(lines)+i] = msgRow{text: l, kind: mrText}
		}
		a.totalcount = len(lines)
		a.wait(swEx)
	}
	// The command line ends with the input, so its report comes now: the
	// lines :c deleted and any an earlier command of the line counted
	// (":2,4d|a"). nvi reports them as any other command's (ex/ex.c
	// mod_rpt in ex, vs_resolve in vi, after the continue prompt; D500).
	// A :g body's input ends inside the :g, which reports for itself.
	if !e.inGlobal {
		if e.onExScreen() {
			if !e.noPrintDefault {
				e.exReport()
			}
		} else if !e.mappedKeysWaiting() {
			e.colonReport()
		}
	}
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
			echo := ":" + cmd
			if s.exCont != "" {
				echo = cmd
			}
			if e.ExLineContinues(cmd) {
				e.exEcho(echo)
				s.exCont += cmd + "\n"
				return
			}
			cmd, s.exCont = e.exBeautify(s.exCont+cmd), ""
			trimmed := trimExBlanks(cmd)
			switch trimmed {
			case "vi", "visual", "vis":
				if e.scr.opts.Bool("open") { // else exVisual's error
					e.exEcho(echo)
					e.exitExMode()
					return
				}
			}
			if trimmed == "" {
				if text, ok := e.ExStep(); ok {
					e.exEcho(text)
				} else {
					e.exEcho(":")
					e.exEchoMsg(text, MsgError)
				}
				return
			}
			e.exEcho(echo)
			if err := e.exExecute(cmd); err != nil {
				for _, m := range strings.Split(err.Error(), "\n") {
					if m == "" {
						continue
					}
					e.exEchoMsg(m, MsgError)
				}
			} else if s.msg != "" && !e.holdsFileStatus(s.msg) {
				e.exEchoMsg(s.msg, s.msgKind)
				s.msg = ""
			} else {
				s.msg = ""
			}
			e.flushExStatus()
		},
		filec: true,
	})
}

// --- print commands (also usable from the vi colon line) ---

// exScroll is the ^D command: a print of the lines scrollAddrs chose, which
// are none when the scroll option is 0.
func (e *Engine) exScroll(c *exCmd) error {
	if c.addr1 > c.addr2 {
		return nil
	}
	return e.exPrint(c)
}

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
	// The number option numbers the lines of every print command (nvi ex.c
	// sets E_C_HASH in the command's flags when O_NUMBER is set).
	col := c.col2
	if c.addrCount == 0 {
		col = e.scr.cursor.Col
	}
	number = number || c.flags.hash || e.scr.opts.Bool("number")
	list = list || c.flags.list
	c.flags.hash, c.flags.list, c.flags.print = false, false, false
	var out []string
	for ln := l1; ln <= l2; ln++ {
		out = append(out, e.exLineText(ln, number, list))
	}
	e.scr.setExCursor(l2, col)
	e.presentExLines(out)
	return nil
}

// exLineText is line ln as ex prints it (nvi ex_print): numbered with "#"
// or the number option (the caller decides), in list form with "l" or the
// list option. Tabs are expanded and control characters named as nvi's
// ex_prchars does, and a line wider than the screen is broken with
// <newline>s at the screen width; presentExLines splits it into lines.
//
// With the list option nvi's ex_ldisplay leaves off the "$" (it tests the
// command's flags only); govi prints it, as the documentation says (D072).
func (e *Engine) exLineText(ln int64, number, list bool) string {
	s := e.scr
	list = list || s.opts.Bool("list")
	p := exPrinter{cols: e.exCols(), ts: s.opts.Int("tabstop"), list: list}
	if p.ts < 1 {
		p.ts = 8
	}
	if number {
		if ln <= 999999 {
			p.chars([]rune(fmt.Sprintf("%6d  ", ln)), false)
		} else {
			p.chars([]rune("TOOBIG  "), false)
		}
	}
	runes := s.printSet().expand(s.lineRunes(ln))
	p.chars(runes, list)
	if list {
		p.chars([]rune{'$'}, list)
	}
	return p.b.String()
}

// exPrintable is text as ex prints a line of a command's output (nvi
// ex_ldisplay with no flags): as exLineText, without a number and, as nvi has
// it, without the "$" of the list option.
func (e *Engine) exPrintable(text []rune) string {
	s := e.scr
	p := exPrinter{cols: e.exCols(), ts: s.opts.Int("tabstop"), list: s.opts.Bool("list")}
	if p.ts < 1 {
		p.ts = 8
	}
	p.chars(s.printSet().expand(text), p.list)
	return p.b.String()
}

// SetExSize sizes a session that has no terminal (ex batch mode) at lines by
// cols, the size nvi's cl_ssize finds there (the host works it out). The
// options follow nvi's opts_init: lines and columns are the size, window is
// lines - 1 and scroll (lines - 1) / 2, each at least 1 (common/options.c).
func (e *Engine) SetExSize(lines, cols int) {
	lines, cols = max(lines, 1), max(cols, 1)
	e.Resize(max(lines-1, 1), cols)
	s := e.scr
	s.opts.setGeomDefault("lines", lines)
	s.opts.setGeomDefault("columns", cols)
	s.opts.setGeomDefault("scroll", max((lines-1)/2, 1))
	s.defScroll = max((lines-1)/2, 1) // nvi f_lines
}

// SetStartupSize records the terminal size for EXINIT, .exrc and -c, before
// the screen exists. nvi's opts_init copies cl_ssize into the lines and
// columns options (the value and the default) and derives scroll and window
// from lines, and main then copies those into sp->rows and sp->cols, all
// before the startup files (common/options.c, common/main.c) (D356). It does
// not start the screen: the first Resize still shows a recovery report and
// runs a colon command queued for vi. A -w size already stored is kept; its
// default becomes lines-1, as opts_init's window default does.
func (e *Engine) SetStartupSize(lines, cols int) {
	lines, cols = max(lines, 1), max(cols, 1)
	e.startSized = true
	s := e.scr
	s.opts.setGeomDefault("lines", lines)
	s.opts.setGeomDefault("columns", cols)
	s.opts.setGeomDefault("scroll", max((lines-1)/2, 1))
	win := max(lines-1, 1)
	if s.winUserSet {
		s.opts.di["window"] = win
	} else {
		s.opts.setGeomDefault("window", win)
	}
}

// SetStartupCols records the terminal's width at startup, for messages made
// before the screen exists: nvi sets sp->cols from the columns option right
// after opts_init has read the terminal size, before the startup files
// (common/main.c), and file_write shortens a long "file: N lines, M
// characters" to fit it (common/exf.c). A later :set columns does not
// change it.
func (e *Engine) SetStartupCols(cols int) { e.startCols = cols }

// exCols is the width ex output is formatted for (nvi sp->cols): the
// screen's; before there is one (a startup file, -c), the terminal's width at
// startup (D356); else the columns option.
func (e *Engine) exCols() int {
	if c := e.scr.cols; c > 0 {
		return c
	}
	if e.startCols > 0 {
		return e.startCols
	}
	if c := e.scr.opts.Int("columns"); c > 0 {
		return c
	}
	return 80
}

// exPrinter is nvi's ex_prchars: it writes characters for ex output,
// keeping the output column.
type exPrinter struct {
	b        strings.Builder
	col      int
	cols, ts int
	list     bool
}

// chars writes runes. A <tab> (unless list) becomes spaces to the next tab
// stop, but never past the last column. Any other character is written by
// its name (^X, \xNN); when the name does not fit before the last column,
// it is written a character at a time, going to a new line at the screen
// width. nvi counts a multibyte character by its bytes; govi counts its
// screen columns.
func (p *exPrinter) chars(runes []rune, list bool) {
	for _, r := range runes {
		if r == '\t' && !list {
			for n := p.ts - p.col%p.ts; p.col < p.cols && n > 0; n-- {
				p.b.WriteByte(' ')
				p.col++
			}
			continue
		}
		name := exCharName(r)
		w := 0
		for _, c := range name {
			w += runeWidth(c, 0, 8, false)
		}
		if p.col+w < p.cols {
			p.b.WriteString(name)
			p.col += w
			continue
		}
		for _, c := range name {
			cw := runeWidth(c, 0, 8, false)
			if p.col > 0 && p.col+cw > p.cols {
				p.b.WriteByte('\n')
				p.col = 0
			}
			p.b.WriteRune(c)
			p.col += cw
		}
	}
}

// repeat is nvi's ex_prchars with a repeat character (ex_scprint's marker
// line): each character takes the columns its name would, all written as
// rc, a <tab> (unless list) as far as the next tab stop; the text goes to a
// new line at the screen width. rc 0 writes the characters (chars).
func (p *exPrinter) repeat(runes []rune, rc rune) {
	if rc == 0 {
		p.chars(runes, p.list)
		return
	}
	for _, r := range runes {
		if r == '\t' && !p.list {
			for n := p.ts - p.col%p.ts; p.col < p.cols && n > 0; n-- {
				p.b.WriteRune(rc)
				p.col++
			}
			continue
		}
		for _, c := range exCharName(r) {
			cw := runeWidth(c, 0, 8, false)
			if p.col > 0 && p.col+cw > p.cols {
				p.b.WriteByte('\n')
				p.col = 0
			}
			for range cw {
				p.b.WriteRune(rc)
			}
			p.col += cw
		}
	}
}

// exCharName is how ex output shows r (nvi KEY_NAME): ^X for a control
// character, ^? for <del>, \xNN for a raw file byte, else the character.
func exCharName(r rune) string {
	switch {
	case r < 0x20:
		return string([]rune{'^', r + '@'})
	case r == 0x7f:
		return "^?"
	}
	if nm, ok := hexName(r); ok {
		return string(nm[:])
	}
	return string(r)
}

// presentExLines shows ex command output: echoed to the transcript in ex (Q)
// mode, otherwise accumulated into the paged overlay (nvi vs_msg) so :p/:l/:#
// (and a :g whose body prints) appear in the screen body, not just the status
// line. Accumulating lets a :g/re/p collect every matched line into one overlay.
func (e *Engine) presentExLines(lines []string) {
	if len(lines) == 0 {
		return
	}
	// A line wider than the screen comes broken into several (exLineText).
	var split []string
	for _, l := range lines {
		split = append(split, strings.Split(l, "\n")...)
	}
	if e.scr.mode == ModeExText || e.startup {
		for _, l := range split {
			e.exEcho(l)
		}
		return
	}
	e.scr.pendingOutput = append(e.scr.pendingOutput, split...)
	e.pageOutput()
}
