package engine

import "fmt"

// doSuspend job-control suspends the editor session (^Z, :suspend, :stop).
// When force is false and autowrite is set, a modified buffer is written first.
// name is the command, for the secure option's refusal (nvi EXM_SECURE: "The
// stop command ...", "The ^Z command ...").
func (e *Engine) doSuspend(force bool, name string) error {
	if e.scr.opts.Bool("secure") {
		return fmt.Errorf("The %s command is not supported when the secure edit option is set", name)
	}
	if !force && e.scr.opts.Bool("autowrite") && e.scr.dirty() {
		if err := e.Save(""); err != nil {
			return err
		}
	}
	sp, ok := e.host.(Suspender)
	if !ok {
		return fmt.Errorf("Suspend not supported")
	}
	return sp.Suspend()
}

// exStop implements :stop and :suspend (ex/ex_stop.c).
func (e *Engine) exStop(c *exCmd) error {
	return e.doSuspend(c.force, c.def.full)
}
