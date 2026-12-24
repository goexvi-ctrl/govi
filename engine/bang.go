package engine

import (
	"errors"
	"fmt"
	"strings"
)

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
		e.scr.opts.Bool("warn") && !e.startup && !e.exSilent {
		warn = "File modified since last write."
	}
	if onTerm {
		if e.scr.mode != ModeExText && e.scr.msg == "!"+cmd {
			e.termEcho = e.scr.msg // the bang echo (D205) stays on the status row
		}
		return e.runBangTerminal(tr, cmd, warn)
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
	cols, rows := e.bangCols(), e.bangRows()
	if e.scr.mode != ModeExText {
		e.exWrote = true // nvi ex_exec_proc runs it on the ex screen
	}
	e.ensureCwd()
	var out string
	var err error
	if e.cmdRunner != nil {
		// In-process shell (no pty): runShellCmd returns combined output, which
		// presentBangOutput shows in the overlay just like the pty transcript.
		out, err = e.runShellCmd(cmd, "", cols, rows)
	} else if runner, ok := e.host.(BangRunner); ok {
		out, err = runner.RunBang(e.shellProg(), cmd, e.commandDir(), cols, rows)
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
