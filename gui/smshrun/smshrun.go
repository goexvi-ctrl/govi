// Package smshrun adapts smsh, an in-process shell (github.com/goexvi-ctrl/smsh),
// to engine.CommandRunner, so GoVi can run its shell escapes -- the ! operator
// and :[range]!cmd filters, :!cmd, :r !cmd, :w !cmd, and shell filename
// expansion -- on hosts where fork/exec is forbidden. The iOS build installs
// a Runner (gui/bridge, ios build tag); macOS and the terminal keep spawning
// a real shell.
//
// smsh is a small ksh-like shell in which every command is a builtin (echo,
// cat, ls, grep, sed, sort, arithmetic, control flow) and no
// external program is ever executed. Its "sh" builtin makes the classic vi
// idiom work: write a shell script in the buffer, then filter it through the
// shell -- "!Gsh" runs the lines to end-of-file through sh, replacing them
// with the script's output.
package smshrun

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/goexvi-ctrl/smsh/shell"
)

// Runner runs shell command lines in-process with the smsh shell. It satisfies
// engine.CommandRunner. A Runner is stateless: each Run executes in a fresh
// smsh shell, matching the fresh-subprocess semantics of spawning /bin/sh for
// every :! (no variables or functions leak between commands).
type Runner struct {
	// NewShell, if not nil, makes that shell, for a host that has shells of
	// its own: with their environment, and in any directory. nil is for one
	// with the home directory of the process.
	NewShell func() *shell.Shell
}

// NoMore takes more from all shells of the program, for a host that shows the
// output of :! and of :shell in a view that scrolls, and that more could not
// stop after each screen. Call it before the first shell is started.
func NoMore() { shell.UnregisterBuiltin("more") }

// Home is the home directory of every shell, or $HOME if it is empty. Set it
// before the first one is started.
var Home string

// New returns a Runner.
func New() *Runner { return &Runner{} }

// How often Run asks for a ^C, and how long it gives the command to end after
// one before it leaves it behind.
var (
	pollEvery = 25 * time.Millisecond
	quitAfter = time.Second
)

// Run implements engine.CommandRunner: it runs cmd in a fresh smsh shell with
// stdin as standard input, in working directory cwd. The shell has a directory
// of its own, so the process stays where it is. err is always nil -- smsh
// reports command failures as a nonzero status, not a Go error.
//
// The shell runs in a goroutine, for the caller's has to look for the ^C. One
// that does not stop, because it is held up in opening a file that iCloud has
// yet to fetch, say, is left to end by itself.
func (r Runner) Run(cmd, stdin, cwd string, cols, rows int, interrupted func() bool) (string, string, int, error) {
	var out, errOut buffer
	var sh *shell.Shell
	if r.NewShell != nil {
		sh = r.NewShell()
		_ = sh.SetDir(cwd)
		setSize(sh, cols, rows)
	} else {
		sh = shell.New()
		enter(sh, cwd)
		seed(sh, cols, rows)
	}
	sh.SetArgs("sh")
	done := make(chan struct{})
	status := 0
	go func() {
		defer close(done)
		defer func() {
			// Nothing else would catch it here, and it would end GoVi.
			if r := recover(); r != nil {
				fmt.Fprintf(&errOut, "sh: panic: %v\n", r)
				status = 2
			}
		}()
		// What .smshrc prints must not get into the text being filtered, nor
		// may it read that. :shell shows its errors.
		if !sh.RunStartup(shell.NewIO(nil, nil, nil)) {
			status = sh.Status()
			return
		}
		sio := shell.NewIO(strings.NewReader(stdin), &out, &errOut)
		sh.Run(cmd, sio)
		sh.RunExitTrap(sio)
		status = sh.Status()
	}()

	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return out.String(), errOut.String(), status, nil
		case <-tick.C:
		}
		if !interrupted() {
			continue
		}
		go interruptUntil(sh, done)
		select {
		case <-done:
			return out.String(), errOut.String(), status, nil
		case <-time.After(quitAfter):
			sh.Interrupt() // the EXIT trap, if it is that
			return out.String(), errOut.String(), 130, nil
		}
	}
}

// buffer collects output. A background job, or a command left behind, may
// still be writing when it is read.
type buffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (b *buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// enter puts sh in the directory dir, or in the process's if there is no dir.
//
// It also sets HOME, PATH for scripts, and APP_HOME, which is the $HOME of the
// process: on the iPad the top of the app's container, with Documents in it.
// ICLOUD is a link to iCloud Drive there.
func enter(sh *shell.Shell, dir string) {
	home, appHome := Home, os.Getenv("HOME")
	if home == "" {
		home = appHome
	}
	if appHome != "" {
		sh.Export("APP_HOME", appHome)
	}
	if ICloud != "" {
		sh.Export("ICLOUD", ICloud)
	}
	if home != "" {
		sh.Export("HOME", home)
		sh.Export("PATH", home+"/bin:.")
	}
	if dir == "" || sh.SetDir(dir) != nil {
		_ = sh.SetDir(".")
	}
}

// seed gives a fresh shell the environment a spawned /bin/sh would inherit:
// the working directory, and the COLUMNS/LINES the engine derives from the pane
// so utilities format multi-column output.
func seed(sh *shell.Shell, cols, rows int) {
	sh.Export("PWD", sh.Dir())
	setSize(sh, cols, rows)
}

func setSize(sh *shell.Shell, cols, rows int) {
	if cols < 1 {
		cols = 80
	}
	if rows < 1 {
		rows = 24
	}
	sh.Export("COLUMNS", strconv.Itoa(cols))
	sh.Export("LINES", strconv.Itoa(rows))
}
