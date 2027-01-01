package cli

import (
	"errors"
	"io"
	"os"

	"govi/engine"
	tcellfe "govi/frontend/tcell"
)

// A Host is a program that has the govi command inside it, for a shell of its
// own. Several editors may run at once. They leave the standard streams,
// signals, environment and working directory of the process alone, start no
// process, and do not end this one.
type Host struct {
	// Terminal is where the editor runs, and where its messages go. Its
	// LookupEnv is the editor's environment.
	Terminal *tcellfe.Terminal
	// Script, if not nil, is the standard input where that is not the
	// terminal. Ex takes its commands from there; vi reads the terminal all
	// the same.
	Script io.Reader
	// Out and Err are the standard output and standard error, if they are not
	// the terminal.
	Out, Err io.Writer

	// Dir is the working directory, an absolute path.
	Dir string
	// Recdir is the default of the recdir option, for a program that cannot
	// write in the usual one.
	Recdir string
	// Runner runs the shell commands of the editor. With nil they fail.
	Runner engine.CommandRunner
}

// Run runs the govi command under the name progname ("vi", or "ex", "view" and
// the others that choose a mode) and returns its exit code. To end it from
// outside, use Terminal.Signal.
func Run(h *Host, progname string, args []string) int {
	out, err := h.Out, h.Err
	if out == nil {
		out = h.Terminal.Out
	}
	if err == nil {
		err = h.Terminal.Out
	}
	return runOn(h, progname, args, h.Script != nil, h.Script, out, err)
}

// newFrontend is the editor's frontend: on the terminal of h, or that of the
// process if h is nil.
func (h *Host) newFrontend() (editorHost, error) {
	if h == nil {
		return newEditorFrontend()
	}
	return tcellfe.NewOn(h.Terminal)
}

// terminal is the terminal, nil for that of the process.
func (h *Host) terminal() *tcellfe.Terminal {
	if h == nil {
		return nil
	}
	return h.Terminal
}

func (h *Host) lookupEnv(name string) (string, bool) {
	if h == nil {
		return os.LookupEnv(name)
	}
	return h.Terminal.LookupEnv(name)
}

// size is the size of the terminal, for batchSize.
func (h *Host) size(stderr io.Writer) func() (rows, cols int, ok bool) {
	if h == nil {
		return stderrSize(stderr)
	}
	return func() (int, int, bool) {
		w, ht := h.Terminal.Size()
		return ht, w, true
	}
}

// setUp gives eng what h has for it, before the startup files are read.
func (h *Host) setUp(eng *engine.Engine) {
	if h == nil {
		return
	}
	eng.SetLaunchContext(engine.LaunchContext{Cwd: h.Dir})
	if h.Recdir != "" {
		_ = eng.SetStrOption("recdir", h.Recdir)
	}
	eng.SetCommandRunner(h.Runner)
	if h.Runner == nil {
		eng.SetCommandRunner(noRunner{})
	}
}

// catchInterrupts passes a ^C on to eng while the frontend does not run yet, and
// in a batch script, until stop is called.
func (h *Host) catchInterrupts(eng *engine.Engine) (stop func()) {
	if h == nil {
		return catchStartupInterrupts(eng)
	}
	return h.Terminal.Forward(eng)
}

var errNoCommands = errors.New("Shell commands are not available here")

type noRunner struct{}

func (noRunner) Run(_, _, _ string, _, _ int, _ func() bool) (string, string, int, error) {
	return "", "", 0, errNoCommands
}
