//go:build ios

package main

import "C"

import (
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/goexvi-ctrl/smsh/shell"
)

// shellSession is one interactive in-app shell (the iPad's :shell), a
// smsh shell driven a line at a time by its LineREPL. State -- variables,
// functions, and the working directory -- persists for the life of the
// session, as an interactive shell should. The session chdirs the process to
// the editor's directory on open and restores it on close, so the shell's cd
// takes effect (and pwd is right) without leaking into the editor afterward.
type shellSession struct {
	sh     *shell.Shell
	repl   *shell.LineREPL
	oldwd  string // process cwd to restore on close ("" if not changed)
	exited bool
}

var (
	shMu   sync.Mutex
	shSess = map[int64]*shellSession{}
	shNext int64
)

func shGet(h C.longlong) *shellSession {
	shMu.Lock()
	defer shMu.Unlock()
	return shSess[int64(h)]
}

// GoviShellOpen starts an interactive shell session in cwd with the given
// terminal size and returns its handle (0 on failure). The handle space is
// separate from the editor handles.
//
//export GoviShellOpen
func GoviShellOpen(cwd *C.char, cols, rows C.int) C.longlong {
	sh := shell.New()
	// New() seeds vars from the environment; an inherited PS1/PS2 may carry
	// terminal escape sequences meant for a real tty, so use the plain
	// built-in defaults ("smsh$ " / "> ") for the in-app prompt.
	sh.Unset("PS1")
	sh.Unset("PS2")
	if cols < 1 {
		cols = 80
	}
	if rows < 1 {
		rows = 24
	}
	sh.Export("COLUMNS", strconv.Itoa(int(cols)))
	sh.Export("LINES", strconv.Itoa(int(rows)))

	sess := &shellSession{sh: sh, repl: sh.LineREPL()}
	if dir := C.GoString(cwd); dir != "" {
		if old, err := os.Getwd(); err == nil {
			if os.Chdir(dir) == nil {
				sess.oldwd = old
				sh.SetVar("PWD", dir)
			}
		}
	}

	shMu.Lock()
	shNext++
	h := shNext
	shSess[h] = sess
	shMu.Unlock()
	return C.longlong(h)
}

// GoviShellPrompt returns the prompt to show for the next input line (malloc'd;
// caller frees): PS2 while a command is being continued, PS1 otherwise.
//
//export GoviShellPrompt
func GoviShellPrompt(h C.longlong) *C.char {
	sess := shGet(h)
	if sess == nil {
		return C.CString("")
	}
	return C.CString(sess.repl.Prompt())
}

// GoviShellFeed runs one input line and returns the text it produced (stdout
// and stderr combined, malloc'd; caller frees). A line that only continues an
// unfinished command produces no output and leaves GoviShellPrompt showing PS2.
//
//export GoviShellFeed
func GoviShellFeed(h C.longlong, line *C.char) *C.char {
	sess := shGet(h)
	if sess == nil {
		return C.CString("")
	}
	var buf strings.Builder
	_, exited := sess.repl.Feed(C.GoString(line), shell.NewIO(nil, &buf, &buf))
	if exited {
		sess.exited = true
	}
	return C.CString(buf.String())
}

// GoviShellExited reports whether the session's shell has run an exit builtin,
// after which the host should close it.
//
//export GoviShellExited
func GoviShellExited(h C.longlong) C.int {
	sess := shGet(h)
	return boolToC(sess != nil && sess.exited)
}

// GoviShellClose ends a session, restoring the process working directory the
// shell may have changed with cd.
//
//export GoviShellClose
func GoviShellClose(h C.longlong) {
	shMu.Lock()
	sess := shSess[int64(h)]
	delete(shSess, int64(h))
	shMu.Unlock()
	if sess != nil && sess.oldwd != "" {
		_ = os.Chdir(sess.oldwd)
	}
}
