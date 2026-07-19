package engine

// CommandRunner executes shell command lines in-process instead of spawning an
// external shell. Hosts where fork/exec is forbidden (iOS) install one with
// SetCommandRunner; when set, the engine routes the shell escapes that would
// otherwise exec /bin/sh through it: the ! operator and :[range]!cmd filters,
// :!cmd, :r !cmd, :w !cmd, and the shell filename expansion of :e */:r etc.
//
// The runner is called synchronously on the engine's input goroutine, so a
// long in-process command cannot be interrupted with ^C the way a spawned
// child can (there is no process to signal); commands are expected to finish
// on their own. Interactive :shell is unaffected -- it still goes to the
// frontend's ShellRunner.
type CommandRunner interface {
	// Run executes cmd (a shell command line) with stdin as its standard
	// input, in working directory cwd and with the given terminal size
	// (COLUMNS/LINES). It returns the command's standard output and standard
	// error separately and its exit status. A non-nil error means the command
	// could not be run at all; a command that ran but failed reports status
	// != 0 with a nil error.
	Run(cmd, stdin, cwd string, cols, rows int) (stdout, stderr string, status int, err error)
}

// SetCommandRunner installs an in-process command runner (see CommandRunner).
// Passing nil restores the default behavior of spawning the shell option.
func (e *Engine) SetCommandRunner(r CommandRunner) { e.cmdRunner = r }

// runViaRunner runs cmd through an installed CommandRunner, mapping its result
// onto the (combined output, error) shape the exec-based path returns: stdout
// then stderr concatenated, and a nonzero exit reported as an *exitStatusError
// so the bang callers treat it like nvi treats a nonzero utility exit.
func (e *Engine) runViaRunner(cmd, input string, cols, rows int) (string, error) {
	e.ensureCwd()
	stdout, stderr, status, err := e.cmdRunner.Run(cmd, input, e.cwd, cols, rows)
	if err != nil {
		return "", err
	}
	out := stdout + stderr
	if status != 0 {
		return out, &exitStatusError{status}
	}
	return out, nil
}
