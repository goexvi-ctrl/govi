//go:build unix

package tcell

import (
	"errors"
	"syscall"
)

// termStop stops the process group, as nvi's cl_suspend does when there is
// no curses screen to put away (the SC_EX branch, and a stop during startup
// before the screen exists). A variable, so a test can see the stop without
// stopping the test binary's process group.
var termStop = func() { _ = syscall.Kill(0, syscall.SIGTSTP) }

// Suspend restores the terminal and stops the process (^Z / :suspend).
func (f *Frontend) Suspend() error {
	if f.term != nil {
		return errors.New("Suspend not supported")
	}
	// Ex line mode, a display already put away, or a screen that was never
	// initialized (EXINIT's stop, before Run): nvi just sends SIGTSTP.
	// Resuming a tcell screen that was never Init'd fails with "no suitable
	// screen available" (D428).
	if !f.inited || f.suspended || (f.eng != nil && f.eng.ExActive()) {
		termStop()
		return nil
	}
	f.flashing().end()
	if err := f.scr.Suspend(); err != nil {
		return err
	}
	termStop()
	if err := f.scr.Resume(); err != nil {
		return err
	}
	f.scr.Sync()
	w, h := f.scr.Size()
	f.eng.Continued(textRows(h), w)
	return nil
}
