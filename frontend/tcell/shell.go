package tcell

import (
	"fmt"
	"os"

	"govi/engine"
)

// RunShell suspends the full-screen display and runs an interactive shell, then
// resumes editing when it exits (nvi :shell / ex_shell.c). The engine runs
// :sh through TerminalRunner where the frontend has one (unix); this is the
// path for startup commands and the other platforms.
func (f *Frontend) RunShell(shell, cwd string, inExMode bool) error {
	if f.term != nil {
		return f.runHostShell(cwd, inExMode)
	}
	// A startup file's :sh runs before the screen has started: there is
	// nothing to suspend, and resuming it would crash (D447).
	if !inExMode && f.inited && !f.closed && !f.suspended {
		f.termOpen = false // the newline below ends the line
		f.flashing().end()
		if err := f.scr.Suspend(); err != nil {
			return err
		}
		defer f.scr.Resume()
		fmt.Fprintln(os.Stdout)
	}

	// nvi runs $shell -c "$shell -i" in the process directory. That directory
	// is the editor's, not the process's, once :cd has run (D447).
	cmd := engine.ShellCommand(shell, shell+" -i")
	if cwd != "" {
		cmd.Dir = cwd
	}
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	// A failure is returned as it is: the engine reports it in nvi's words
	// ("/bin/sh -i: exited with status N").
	defer keepForeground(os.Stdin)()
	return cmd.Run()
}
