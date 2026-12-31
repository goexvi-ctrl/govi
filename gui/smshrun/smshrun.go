// Package smshrun adapts smsh, an in-process shell (github.com/goexvi-ctrl/smsh),
// to engine.CommandRunner, so GoVi can run its shell escapes -- the ! operator
// and :[range]!cmd filters, :!cmd, :r !cmd, :w !cmd, and shell filename
// expansion -- on hosts where fork/exec is forbidden. The iOS build installs
// a Runner (gui/bridge, ios build tag); macOS and the terminal keep spawning
// a real shell.
//
// smsh is a small ksh-like shell in which every command is a builtin (echo,
// cat, ls, grep, sort, sed-less text tools, arithmetic, control flow) and no
// external program is ever executed. Its "sh" builtin makes the classic vi
// idiom work: write a shell script in the buffer, then filter it through the
// shell -- "!Gsh" runs the lines to end-of-file through sh, replacing them
// with the script's output.
package smshrun

import (
	"os"
	"strconv"
	"strings"

	"github.com/goexvi-ctrl/smsh/shell"
)

// Runner runs shell command lines in-process with the smsh shell. It satisfies
// engine.CommandRunner. A Runner is stateless: each Run executes in a fresh
// smsh shell, matching the fresh-subprocess semantics of spawning /bin/sh for
// every :! (no variables or functions leak between commands).
type Runner struct{}

// New returns a Runner.
func New() *Runner { return &Runner{} }

// Run implements engine.CommandRunner: it runs cmd in a fresh smsh shell with
// stdin as standard input, in working directory cwd. smsh resolves relative
// paths against the process working directory, so Run chdirs to cwd for the
// duration of the command and restores it afterward. err is always nil -- smsh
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
	sio := shell.NewIO(strings.NewReader(stdin), &out, &errOut)
	sh.Run(cmd, sio)
	sh.RunExitTrap(sio)
	return out.String(), errOut.String(), sh.Status(), nil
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
