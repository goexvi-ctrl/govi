package engine

import (
	"errors"
	"fmt"
	"strings"

	"govi/engine/buffer"
)

// flushExOut hands the ex output given so far to a host that writes it where
// the command about to run writes (ExWriter). What came after a :visual in a
// batch script stays: it goes elsewhere (BatchVisual).
func (e *Engine) flushExOut() {
	w, ok := e.host.(ExWriter)
	if !ok {
		return
	}
	lines := e.startupOut
	e.startupOut, e.startupInv = nil, nil
	if e.exLineMode {
		n := len(e.exOut)
		if e.batchVisual {
			n = e.batchVisualAt
			e.batchVisualAt = 0
		}
		lines = append(lines, e.exOut[:n]...)
		e.exOut = e.exOut[n:]
		e.exOutInv = e.exOutInv[min(n, len(e.exOutInv)):]
	}
	if len(lines) > 0 {
		w.ExWrite(lines)
	}
}

func (e *Engine) bangCols() int {
	if e.scr.cols > 0 {
		return e.scr.cols
	}
	if c := e.scr.opts.Int("columns"); c > 0 {
		return c
	}
	return 80
}

func (e *Engine) bangRows() int {
	if e.scr.rows > 0 {
		return e.scr.rows
	}
	if r := e.scr.opts.Int("lines"); r > 0 {
		return r
	}
	return 24
}

// presentBangOutput shows utility output from a :! command with no line range
// in the paged overlay (same mechanism as :viusage): the bangcapture path.
func (e *Engine) presentBangOutput(out string) {
	out = strings.ReplaceAll(out, "\r\n", "\n")
	out = strings.ReplaceAll(out, "\r", "\n")
	out = strings.TrimRight(out, "\n")
	if out != "" {
		e.showOutput(strings.Split(out, "\n"))
	}
	e.presentedOutput()
}

// presentFilterOutput shows the output of a write filter (:w !cmd). nvi reads
// it from a pipe and writes each line, an empty one too, as :print writes a
// line of the file: tabs expanded, control characters by name (ex_filter.c
// filter_ldisplay, D526).
func (e *Engine) presentFilterOutput(out string) {
	if out != "" {
		var lines []string
		for _, l := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
			lines = append(lines, e.exPrintable(buffer.DecodeString(l)))
		}
		e.showOutput(lines)
	}
	e.presentedOutput()
}

// presentedOutput ends the display of a command's output.
func (e *Engine) presentedOutput() {
	// nvi runs the command on the terminal and always waits for a key after
	// it (SC_SCR_EXWROTE), even for one line of output or none (:!true).
	// Ex mode signals completion with its closing "!" instead.
	e.exWaitYes = true
	if e.scr.mode == ModeExText {
		// Ex line mode: showOutput queued the lines for the line host to print;
		// the full-screen display is suspended (or never started) and must not
		// be painted.
		return
	}
	e.fe.Render(e.curView(), ChangeSet{Full: true})
}

// takeBangMsgs takes the messages the commands before a :!cmd on its vi colon
// line left (":w|!make"), to be shown above the command's output. nvi loses
// them when it leaves the screen for the command (D619). The echo of the
// command (D205) stays on the status row, and the status line of a file
// entered is shown last, as after any command. In ex mode the messages have
// been written already.
func (e *Engine) takeBangMsgs(cmd string) []queuedMsg {
	s := e.scr
	if s.mode == ModeExText || e.startup {
		return nil
	}
	if s.msg != e.statusMsg && s.msg != e.termEcho && s.msg != "!"+cmd {
		e.queueMsg()
	}
	msgs := e.msgQueue
	e.msgQueue = nil
	return msgs
}

// runBangNoRange executes :!cmd without a line range. In the terminal the
// command is given the terminal, as nvi does (runBangTerminal); with
// bangcapture set, or in a host with no terminal to give (GoVi.app), its
// output is captured in a pty and shown in the editor's output area. The
// command must already be bang-expanded (prepBang, done by exBang).
func (e *Engine) runBangNoRange(cmd string) error {
	if e.scr.opts.Bool("secure") {
		return fmt.Errorf("The ! command is not supported when the secure edit option is set")
	}
	if e.noShell() {
		// nvi ex_exec_proc refuses before it leaves the vi screen or
		// writes anything; ex_bang ignores the failure (D365).
		e.bangReport(errors.New(noShellMsg))
		return nil
	}
	tr, onTerm := e.bangTerminal()
	// The autowrite has been done (exBang); without autowrite the warn
	// option announces a modified file before the command runs (nvi
	// ex_bang).
	warn := ""
	if e.scr.dirty() && !e.scr.opts.Bool("autowrite") &&
		e.scr.opts.Bool("warn") && !e.startup && !e.silentNow() {
		warn = "File modified since last write."
	}
	if onTerm {
		if e.scr.mode != ModeExText && e.scr.msg == "!"+cmd {
			e.termEcho = e.scr.msg // the bang echo (D205) stays on the status row
		}
		return e.runBangTerminal(tr, cmd, warn)
	}
	for _, m := range e.takeBangMsgs(cmd) {
		text := m.text
		if m.kind != MsgNone {
			text = colonMsgText(text)
		}
		e.showOutput([]string{text})
	}
	if warn != "" {
		// nvi ex_exec_proc writes it on the terminal before running the
		// utility, so it heads the output.
		if e.scr.mode == ModeExText {
			e.bangEcho(warn)
		} else {
			e.showOutput([]string{warn})
		}
	}
	if e.scr.mode != ModeExText {
		e.exWrote = true // nvi ex_exec_proc runs it on the ex screen
	}
	e.ensureCwd()
	if runner, ok := e.host.(BangRunner); ok && e.cmdRunner == nil {
		e.flushExOut()
		err := runner.RunBang(e.shellProg(), cmd, e.commandDir())
		e.exWaitYes = true
		if err != nil {
			e.bangError(cmd, err)
		}
		return nil
	}
	cols, rows := e.bangCols(), e.bangRows()
	var out string
	var err error
	if e.cmdRunner != nil {
		// In-process shell (no pty): runShellCmd returns combined output, which
		// presentBangOutput shows in the overlay just like the pty transcript.
		out, err = e.runShellCmd(cmd, "", cols, rows)
	} else {
		out, err = e.runBangPTY(e.shellProg(), cmd, e.commandDir(), cols, rows)
	}
	if errors.Is(err, errInterrupted) {
		// ^C: no partial transcript, report "Interrupted"; ex says first
		// how the utility ended (D458).
		e.reportIntr(cmd, err)
		return err
	}
	e.presentBangOutput(out)
	if err != nil {
		e.bangError(cmd, err) // a message, not a command error (nvi ex_bang)
	}
	return nil
}
