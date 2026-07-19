// Package ishrun adapts the in-process ish shell (package govi/shell) to
// engine.CommandRunner, so GoVi can run its shell escapes -- the ! operator
// and :[range]!cmd filters, :!cmd, :r !cmd, :w !cmd, and shell filename
// expansion -- on hosts where fork/exec is forbidden. The iOS build installs
// a Runner (gui/bridge, ios build tag); macOS and the terminal keep spawning
// a real shell.
//
// ish is a small ksh-like shell in which every command is a builtin (echo,
// cat, ls, grep, sort, sed-less text tools, arithmetic, control flow) and no
// external program is ever executed. Registering an "sh"/"ish" builtin on top
// of it makes the classic vi idiom work: write a shell script in the buffer,
// then filter it through the shell -- "!Gsh" runs the lines to end-of-file
// through sh, replacing them with the script's output.
package ishrun

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"

	"govi/shell"
)

// Runner runs shell command lines in-process with the ish shell. It satisfies
// engine.CommandRunner. A Runner is stateless: each Run executes in a fresh
// ish shell, matching the fresh-subprocess semantics of spawning /bin/sh for
// every :! (no variables or functions leak between commands).
type Runner struct{}

// New returns a Runner, registering the "sh"/"ish" builtins on first use.
func New() *Runner {
	registerOnce()
	return &Runner{}
}

// Run implements engine.CommandRunner: it runs cmd in a fresh ish shell with
// stdin as standard input, in working directory cwd. ish resolves relative
// paths against the process working directory, so Run chdirs to cwd for the
// duration of the command and restores it afterward. err is always nil -- ish
// reports command failures as a nonzero status, not a Go error.
func (Runner) Run(cmd, stdin, cwd string, cols, rows int) (string, string, int, error) {
	if cwd != "" {
		if old, err := os.Getwd(); err == nil {
			if os.Chdir(cwd) == nil {
				defer os.Chdir(old)
			}
		}
	}
	var out, errOut strings.Builder
	sh := shell.New()
	seed(sh, cwd, cols, rows)
	sh.SetArgs("sh")
	status := sh.Run(cmd, shell.NewIO(strings.NewReader(stdin), &out, &errOut))
	return out.String(), errOut.String(), status, nil
}

// seed gives a fresh shell the environment a spawned /bin/sh would inherit:
// the working directory, HOME, and the COLUMNS/LINES the engine derives from
// the pane so utilities format multi-column output.
func seed(sh *shell.Shell, cwd string, cols, rows int) {
	if cwd != "" {
		sh.Export("PWD", cwd)
	}
	if home := os.Getenv("HOME"); home != "" {
		sh.Export("HOME", home)
	}
	if cols < 1 {
		cols = 80
	}
	if rows < 1 {
		rows = 24
	}
	sh.Export("COLUMNS", strconv.Itoa(cols))
	sh.Export("LINES", strconv.Itoa(rows))
}

var once sync.Once

func registerOnce() {
	once.Do(func() {
		shell.RegisterBuiltin("sh", "run a shell script from stdin, -c, or a file", biSh)
		shell.RegisterBuiltin("ish", "run a shell script from stdin, -c, or a file", biSh)
	})
}

// biSh is the "sh"/"ish" builtin. Like a real sh it runs a script: from the -c
// argument, from a named file, or -- with no arguments -- from its standard
// input. The no-argument, read-stdin form is what makes "!Gsh" work: the vi
// filter feeds the buffer lines to sh's stdin, sh runs them, and the output
// replaces the lines. The script runs in a nested shell so it cannot disturb
// the caller's state, with its own empty stdin (the script text was the
// stdin).
func biSh(_ *shell.Shell, sio *shell.IO, args []string) int {
	var script string
	switch {
	case len(args) >= 1 && args[0] == "-c":
		script = strings.Join(args[1:], " ")
	case len(args) >= 1:
		data, err := os.ReadFile(args[0])
		if err != nil {
			fmt.Fprintf(sio.Err(), "sh: %s: %v\n", args[0], err)
			return 127
		}
		script = string(data)
	default:
		data, err := io.ReadAll(sio.In())
		if err != nil {
			fmt.Fprintf(sio.Err(), "sh: %v\n", err)
			return 1
		}
		script = string(data)
	}
	sub := shell.New()
	return sub.Run(script, shell.NewIO(nil, sio.Out(), sio.Err()))
}
