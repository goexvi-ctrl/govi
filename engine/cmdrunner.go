package engine

import (
	"errors"
	"syscall"
)

// CommandRunner executes shell command lines in-process instead of spawning an
// external shell. Hosts where fork/exec is forbidden (iOS) install one with
// SetCommandRunner; when set, the engine routes the shell escapes that would
// otherwise exec /bin/sh through it: the ! operator and :[range]!cmd filters,
// :!cmd, :r !cmd, :w !cmd, and the shell filename expansion of :e */:r etc.
//
// The runner is called synchronously on the engine's input goroutine. There is
// no process to send a ^C to, so the runner asks for it (interrupted).
// Interactive :shell is unaffected -- it still goes to the frontend's
// ShellRunner.
type CommandRunner interface {
	// Run executes cmd (a shell command line) with stdin as its standard
	// input, in working directory cwd and with the given terminal size
	// (COLUMNS/LINES). It returns the command's standard output and standard
	// error separately and its exit status. A non-nil error means the command
	// could not be run at all; a command that ran but failed reports status
	// != 0 with a nil error.
	//
	// While the command runs, Run calls interrupted every 50 ms or so, on the
	// goroutine Run was called on: it may run the host's event loop
	// (InterruptPoller). Once it reports true the user has typed ^C, and Run
	// ends the command and returns what there is of its output.
	Run(cmd, stdin, cwd string, cols, rows int, interrupted func() bool) (stdout, stderr string, status int, err error)
}

// SetCommandRunner installs an in-process command runner (see CommandRunner).
// Passing nil restores the default behavior of spawning the shell option.
func (e *Engine) SetCommandRunner(r CommandRunner) { e.cmdRunner = r }

// runViaRunner runs cmd through an installed CommandRunner, mapping its result
// onto the (combined output, error) shape the exec-based path returns: stdout
// then stderr concatenated, and a nonzero exit reported as an *exitStatusError
// so the bang callers treat it like nvi treats a nonzero utility exit. A ^C
// gives a *cmdInterrupted, as awaitCmd does.
func (e *Engine) runViaRunner(cmd, input string, cols, rows int) (string, error) {
	stdout, stderr, err := e.runInProcess(cmd, input, cols, rows)
	out := stdout + stderr
	if errors.Is(err, errInterrupted) {
		return "", interruptedWith(out, &exitStatusError{128 + int(syscall.SIGINT)})
	}
	return out, err
}

// runInProcess has the CommandRunner run cmd. The error is errInterrupted
// after a ^C, and an *exitStatusError after a nonzero exit.
func (e *Engine) runInProcess(cmd, input string, cols, rows int) (stdout, stderr string, err error) {
	e.ensureCwd()
	stopped := false
	stdout, stderr, status, err := e.cmdRunner.Run(cmd, input, e.cwd, cols, rows, func() bool {
		stopped = stopped || e.stopWaiting()
		return stopped
	})
	switch {
	case stopped:
		return stdout, stderr, errInterrupted
	case err != nil:
		return "", "", err
	case status != 0:
		return stdout, stderr, &exitStatusError{status}
	}
	return stdout, stderr, nil
}
