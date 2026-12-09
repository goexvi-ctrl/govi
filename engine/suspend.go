package engine

import "fmt"

// doSuspend job-control suspends the editor session (^Z, :suspend, :stop).
// When force is false and autowrite is set, a modified buffer is written first
// (nvi ex_stop.c: "For some strange reason, the force flag turns off
// autowrite"); a readonly file is not written, and then nothing is suspended
// (autoWrite). name is the command, for the secure option's refusal (nvi
// EXM_SECURE: "The stop command ...", "The ^Z command ...").
func (e *Engine) doSuspend(force bool, name string) error {
	if e.scr.opts.Bool("secure") {
		return fmt.Errorf("The %s command is not supported when the secure edit option is set", name)
	}
	if !force {
		if err := e.autoWrite(""); err != nil {
			return err
		}
	}
	sp, ok := e.host.(Suspender)
	if !ok {
		return fmt.Errorf("Suspend not supported")
	}
	e.flushBeforeSuspend()
	return sp.Suspend()
}

// flushBeforeSuspend writes on the terminal, in ex line mode, what the command
// line has printed so far -- the autowrite's "file: N lines, M characters" --
// so it comes before the job stops, as nvi's ex flushes its output before
// cl_suspend sends the SIGTSTP (D368). In vi mode the message waits for the
// return to the screen, as in nvi.
func (e *Engine) flushBeforeSuspend() {
	tr, ok := e.host.(TerminalRunner)
	if !ok || e.scr.mode != ModeExText || !e.exLineMode || e.exSilent {
		return
	}
	for i, l := range e.exOut {
		e.termWriteMsg(tr, l, i < len(e.exOutInv) && e.exOutInv[i])
	}
	e.exOut, e.exOutInv = nil, nil
	if s := e.scr; s.msg != "" {
		e.termWriteMsg(tr, s.msg, s.msgKind == MsgError)
		s.msg, s.msgKind = "", MsgNone
	}
}

// exStop implements :stop and :suspend (ex/ex_stop.c).
func (e *Engine) exStop(c *exCmd) error {
	return e.doSuspend(c.force, c.def.full)
}
