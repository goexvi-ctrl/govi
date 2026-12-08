package tcell

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"govi/engine"
)

// RunShell suspends the full-screen display and runs an interactive shell, then
// resumes editing when it exits (nvi :shell / ex_shell.c). Typed at the
// continue prompt of a :! run on the terminal, it runs on the terminal
// already left.
func (f *Frontend) RunShell(shell string, inExMode bool) error {
	if !inExMode && !f.suspended {
		if err := f.scr.Suspend(); err != nil {
			return err
		}
		defer f.scr.Resume()
		fmt.Fprintln(os.Stdout)
	}

	// nvi runs $shell -c "$shell -i".
	cmd := engine.ShellCommand(shell, shell+" -i")
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return fmt.Errorf("%s: exited with status %d", shell, exitErr.ExitCode())
		}
		return err
	}
	return nil
}
