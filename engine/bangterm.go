package engine

import (
	"errors"
	"strings"

	"govi/engine/buffer"
)

// The terminal path of :!cmd (nvi ex/ex_shell.c ex_exec_proc, called by
// ex_bang for a command with no address). nvi leaves the vi screen for the
// terminal's normal screen in cooked mode, writes a newline and the warn
// message, and runs the command with the terminal as its standard input,
// output and error, so interactive programs work. Back in vi, vs_ex_resolve
// shows the continue prompt on the normal screen; ':' there reads another ex
// command, whose output goes on below. Only then does nvi return to the
// alternate screen and repaint it.
//
// The filters (!!, :range!, :r !cmd) and :w !cmd read or show the command's
// output through pipes and never give it the terminal's output. Of them only
// the read filter, :r !cmd, gives the command the terminal as its input
// (nvi ex_filter.c FILTER_READ, D318): runReadTerminal. The others feed it
// the lines through a pipe.

// bangCaptureForced reports that the host has no terminal to give a :!
// command (GoVi.app): bangcapture is then always on and refused off. Ex
// batch mode's host runs the command itself with the editor's own streams
// (BangRunner), so it is not forced.
func (e *Engine) bangCaptureForced() bool {
	if _, ok := e.host.(TerminalRunner); ok {
		return false
	}
	if _, ok := e.host.(BangRunner); ok {
		return false
	}
	return true
}

// initBangCapture turns bangcapture on, as its default, in a host that
// cannot hand over a terminal, so :set and :mkexrc do not count it as
// changed there.
func (e *Engine) initBangCapture() {
	if !e.bangCaptureForced() {
		return
	}
	o := &e.scr.opts
	o.b["bangcapture"] = true
	o.db["bangcapture"] = true
}

// bangTerminal returns the host's TerminalRunner when this :! command is to
// be run on the terminal: the host has one, bangcapture is off, no in-process
// command runner replaces the shell, and the command was typed on the vi
// colon line (runColon resolves it) or in ex line mode. Startup and batch
// commands keep the capture path.
func (e *Engine) bangTerminal() (TerminalRunner, bool) {
	tr, ok := e.host.(TerminalRunner)
	if !ok || e.scr.opts.Bool("bangcapture") || e.cmdRunner != nil || e.exSilent {
		return nil, false
	}
	if e.startup {
		// A startup source runs before the screen exists: nvi's
		// ex_exec_proc gives the command the terminal (D389).
		return tr, true
	}
	if e.scr.mode == ModeExText {
		return tr, e.exLineMode
	}
	return tr, e.inColon
}

// runBangTerminal runs cmd on the terminal. warn is the "File modified since
// last write." line, or "". In vi mode the first :! of a colon command leaves
// the display and writes nvi's newline (need_newline); the continue prompt
// comes from termResolve when the whole command line is done. In ex line mode
// the terminal is already the editor's: the lines the command has queued so
// far are written first, so they come before the command's own output.
func (e *Engine) runBangTerminal(tr TerminalRunner, cmd, warn string) error {
	if e.startup {
		return e.runBangStartup(tr, cmd)
	}
	if e.inStartupCmd {
		e.flushStartupOut()
	}
	if e.scr.mode == ModeExText {
		for i, l := range e.exOut {
			e.termWriteMsg(tr, l, e.exOutKind(i))
		}
		e.exOut, e.exOutInv = nil, nil
	} else if !e.termOut {
		if err := tr.TermLeave(); err != nil {
			return err
		}
		e.termOut = true
		tr.TermWrite("\n")
	} else {
		e.termNewline(tr) // the command may write: below its ':' line
	}
	if e.scr.mode != ModeExText {
		// What the commands before this one on the line printed and said
		// comes above its output (D619).
		for _, l := range e.takeOutput() {
			tr.TermWrite(l + "\n")
		}
		for _, m := range e.takeBangMsgs(cmd) {
			e.termWriteMsg(tr, m.text, m.kind)
		}
	}
	if warn != "" {
		tr.TermWrite(warn + "\n")
	}
	c := ShellCommand(e.shellProg(), cmd)
	c.Dir = e.commandDir()
	interrupted, err := tr.TermRun(c)
	if interrupted {
		e.termIntr = e.termOut // vi: termResolve goes back without the wait
		if utilityFailed(err) {
			// nvi's proc_wait says how the utility ended (D458), from
			// vi on the normal screen (D307). exBang writes ex's
			// closing "!" before the "Interrupted".
			msg := e.placeMsg(bangErrorMsg(cmd, err))
			if e.scr.mode == ModeExText {
				e.exEchoMsg(msg, MsgError)
			} else {
				e.termWriteMsg(tr, msg, MsgError)
			}
		}
		return errInterrupted
	}
	if err != nil {
		// nvi proc_wait writes the failure on the terminal (it is in ex
		// mode), ahead of the continue prompt. govi's message (D302) goes
		// there too.
		for _, msg := range shellFailMsgs(e.shellProg(), cmd, err) {
			msg = e.placeMsg(msg)
			if e.scr.mode == ModeExText {
				e.exEchoMsg(msg, MsgError)
			} else {
				e.termWriteMsg(tr, msg, MsgError)
			}
		}
	}
	return nil
}

// flushStartupOut writes what the startup commands have given so far on the
// terminal, before a command that may write there runs, as nvi, which writes
// everything at once, has it (D631). Nothing is written, and the terminal's
// cursor stays where it is, when there is no output yet: a lone :!cmd writes
// where the editor was started. It does nothing once the editor has started,
// and for a host with no terminal, which shows the output when it starts.
func (e *Engine) flushStartupOut() {
	tr, ok := e.host.(TerminalRunner)
	if !ok || !e.startup && !e.inStartupCmd {
		return
	}
	lines := e.TakeStartupLines()
	if e.inStartupCmd {
		lines = append(lines, e.exLines(e.exOut, e.exOutInv)...)
		e.exOut, e.exOutInv = nil, nil
	}
	if len(lines) > 0 {
		tr.StartupWrite(lines)
	}
}

// runBangStartup runs a :! of a startup source (EXINIT, an exrc file) on the
// terminal, which is still the one the editor was started on: what the
// command writes goes there, after what the startup has written, as in nvi. A
// utility that fails is reported with the startup messages (nvi proc_wait's
// msgq, with the source's place), ahead of ex's closing "!" (D389).
func (e *Engine) runBangStartup(tr TerminalRunner, cmd string) error {
	e.flushStartupOut()
	c := ShellCommand(e.shellProg(), cmd)
	c.Dir = e.commandDir()
	interrupted, err := tr.TermRun(c)
	if err != nil && (!interrupted || utilityFailed(err)) {
		e.startupError(e.msgWhere() + bangErrorMsg(cmd, err))
	}
	if interrupted {
		return errInterrupted
	}
	return nil
}

// readTerminal returns the host's TermReader when this :r !cmd is to read
// the terminal: in the same cases as a :! is run on it (bangTerminal), so
// bangcapture, startup and batch commands, and a host with no terminal to
// give (GoVi.app) keep the empty standard input.
func (e *Engine) readTerminal() (TerminalRunner, TermReader, bool) {
	tr, ok := e.bangTerminal()
	if !ok {
		return nil, nil, false
	}
	rd, ok := tr.(TermReader)
	return tr, rd, ok
}

// runReadTerminal runs the read filter cmd with the terminal as its standard
// input and returns its standard output and error, as nvi's ex_filter does
// for FILTER_READ. nvi does not write a newline first, "so that we don't touch
// the screen on a normal read" (ex_read.c). In ex line mode the lines the
// command has queued so far (its "!") are written first, as nvi flushes them
// before the utility runs. On a ^C the output read so far is returned with
// errInterrupted: nvi reads in what the utility wrote before it was killed,
// and the command then fails.
func (e *Engine) runReadTerminal(tr TerminalRunner, rd TermReader, cmd string) ([]buffer.Image, error) {
	e.flushStartupOut()
	if e.scr.mode == ModeExText {
		for i, l := range e.exOut {
			e.termWriteMsg(tr, l, e.exOutKind(i))
		}
		e.exOut, e.exOutInv = nil, nil
	} else if e.termOut && e.termNL {
		// Typed at the terminal prompt: nvi writes no newline after the
		// ':' line, and what is typed goes over it. The line still counts
		// as not ended (termNL): what follows goes as after a command
		// that wrote nothing.
		tr.TermWrite("\r")
	}
	c := ShellCommand(e.shellProg(), cmd)
	c.Dir = e.commandDir()
	c.Env = shellEnv(e.bangCols(), e.bangRows())
	var w buffer.LineWriter
	c.Stdout, c.Stderr = &w, &w
	if e.scr.mode != ModeExText && !e.termOut {
		e.readHeld = true // runColon gives the display back
	}
	interrupted, err := rd.TermRead(c)
	lines, _ := w.Lines()
	if interrupted {
		return lines, interruptedWith("", err)
	}
	return lines, err
}

// takeOutput takes the output the colon command has collected so far, what it
// printed before it switched screens first.
func (e *Engine) takeOutput() []string {
	var out []string
	if p := e.pages; p != nil && p.start != nil && p.start != e.scr {
		out, p.start.pendingOutput = p.start.pendingOutput, nil
	}
	out = append(out, e.scr.pendingOutput...)
	e.scr.pendingOutput = nil
	return out
}

// termWriteMsg writes a message line on the terminal: an error message in
// standout, as nvi does (vi/vs_msg.c vs_msg in ex mode: the line, with its
// newline, between the standout codes), unless noinverseerrors is set or the
// host cannot. A line of output (MsgNone) is written as it is.
func (e *Engine) termWriteMsg(tr TerminalRunner, msg string, kind MessageKind) {
	if kind != MsgNone {
		msg = MessageText(msg)
	}
	if so, ok := tr.(TermStandout); ok && kind == MsgError && e.InverseErrors() {
		so.TermWriteStandout(msg + "\n")
		return
	}
	tr.TermWrite(msg + "\n")
}

// termResolve is vs_ex_resolve for a colon command that ran a :! on the
// terminal: what the command line left to show is written on the terminal,
// then the continue prompt waits there for a key, and ':' reads and runs
// another ex command, until another key returns to the full-screen display.
// It reports false when it went back without waiting -- the command was
// interrupted -- so the caller resolves the messages on the vi screen.
func (e *Engine) termResolve(start *screen, wtype swType) bool {
	tr := e.host.(TerminalRunner)
	defer func() {
		e.termOut, e.termIntr, e.termNL, e.termGap = false, false, false, false
		if e.ShouldQuit() {
			// Leaving the editor from the terminal: off the prompt's
			// line, as nvi leaves it.
			tr.TermWrite("\n")
		} else {
			tr.TermReturn()
		}
	}()
	startFile := start.exf
	interrupted := false
	for {
		// An interrupted command goes back without the wait (nvi
		// vs_ex_resolve: INTERRUPTED).
		if e.termIntr {
			interrupted = true
			break
		}
		e.termFlush(tr, start)
		if e.termNL {
			// Nothing came after the ':' line: the prompt goes over it.
			tr.TermWrite("\r")
			e.termNL, e.termGap = false, true
		}
		k, err := tr.TermKey(e.termPrompt(wtype), e.takeQueuedKey)
		if err != nil {
			break
		}
		if k == 0x03 {
			// ^C at the prompt: back to vi, "Interrupted" (nvi vs_wait
			// E_INTERRUPT).
			e.scr.msg, e.scr.msgKind = errInterrupted.Error(), MsgError
			break
		}
		if k != ':' || wtype != swEx {
			break
		}
		line, end, err := tr.TermLine(e.takeQueuedKey)
		if err != nil || end == TermLineCancel {
			break
		}
		if end == TermLineInterrupt {
			e.scr.msg, e.scr.msgKind = errInterrupted.Error(), MsgError
			break
		}
		if end == TermLineEmpty {
			e.termGap = true // the prompt goes over the ':' line
			continue
		}
		e.exWaitNo, e.termNL = false, true
		e.termColon(line)
		if e.exWaitNo {
			break // :shell: back without a prompt (nvi SC_EX_WAIT_NO)
		}
		// After a quit, or a file or screen switch, the last prompt is a
		// plain one (vs_ex_resolve SC_EXIT, SC_FSWITCH, SC_SSWITCH).
		if e.ShouldQuit() || e.scr != start || e.scr.exf != startFile {
			wtype = swPlain
		}
	}
	if interrupted {
		return false
	}
	// Nothing written on the terminal comes back to the status row, but the
	// bang echo stays there (D205).
	start.pendingOutput, e.scr.pendingOutput = nil, nil
	e.msgQueue, e.outAfterMsgs, e.exWaitYes = nil, nil, false
	if e.scr.msgKind != MsgError || e.scr.msg != errInterrupted.Error() {
		if e.termEcho != "" && e.scr.msg == e.termEcho {
			e.scr.msgKind = MsgInfo
		} else if e.scr.msg != e.statusMsg {
			e.scr.msg = ""
		}
	}
	e.termEcho = ""
	if s := e.scr; s.msg != "" && s.msg == e.statusMsg {
		s.msg = e.truncStatus(s.msg) // a file entered: its status line
	}
	e.statusMsg = ""
	return true
}

// termNewline ends the ':' line read at the terminal prompt, when it has
// not been ended yet, so what follows goes below it. After a prompt that went
// over its ':' line, nvi leaves a blank line there once (its curses has the
// cursor a line lower than the terminal does).
func (e *Engine) termNewline(tr TerminalRunner) {
	if e.termNL {
		if e.termGap {
			tr.TermWrite("\n")
			e.termGap = false
		}
		tr.TermWrite("\n")
		e.termNL = false
	}
}

// termPrompt is the continue prompt for wtype (nvi msg_cmsg CMSG_CONT_EX or
// CMSG_CONT), cut to the screen's width (vs_wait).
func (e *Engine) termPrompt(wtype swType) string {
	p := promptContinue
	if wtype == swEx {
		p = promptLastPage
	}
	if c := e.scr.cols; c > 0 && len(p) > c {
		p = p[:c]
	}
	return p
}

// termColon runs an ex command typed after ':' at the terminal continue
// prompt, as runColon does one typed on the colon line; its output and
// messages are written on the terminal by the next termFlush.
func (e *Engine) termColon(line string) {
	if e.scr.opts.Str("cedit") != "" {
		e.ceditLog(line)
	}
	e.colonLine = ":" + line
	err := e.exExecute(":" + line)
	if err == nil || err == errSilent || err == errQuiet {
		return
	}
	if errors.Is(err, errInterrupted) {
		e.scr.msg, e.scr.msgKind = "", MsgNone // runColon reports it
		e.termIntr = true
		return
	}
	if e.scr.msg != e.termEcho {
		e.queueMsg()
	}
	for _, m := range strings.Split(err.Error(), "\n") {
		e.msgQueue = append(e.msgQueue, queuedMsg{text: m, kind: MsgError})
	}
}

// termFlush writes on the terminal the output and messages the commands left
// since the last flush: the output and the messages in their order
// (placeMsgs), then the output that follows them (nvi vs_msg, writing at the bottom of the normal screen). The
// bang echo is kept for the status row (D205) and the status line of a file
// entered is kept for after the return.
func (e *Engine) termFlush(tr TerminalRunner, start *screen) {
	out := start.pendingOutput
	if e.scr != start {
		out = append(append([]string(nil), out...), e.scr.pendingOutput...)
	}
	items := placeMsgs(start, out, e.msgQueue)
	start.pendingOutput, e.scr.pendingOutput = nil, nil
	e.msgQueue = nil
	write := func(l string) {
		e.termNewline(tr)
		tr.TermWrite(l + "\n")
	}
	for _, m := range items {
		e.termNewline(tr)
		e.termWriteMsg(tr, m.text, m.kind)
	}
	if s := e.scr; s.msg != "" && s.msg != e.termEcho && s.msg != e.statusMsg {
		e.termNewline(tr)
		e.termWriteMsg(tr, s.msg, s.msgKind)
		s.msg = ""
	}
	for _, l := range e.outAfterMsgs {
		write(l)
	}
	e.outAfterMsgs = nil
	e.exWaitYes = false
}
