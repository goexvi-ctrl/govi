//go:build ios

package main

import "C"

import (
	"sync"
	"time"

	"govi/gui/smshrun"
)

// The iPad's :shell, an smshrun.Session behind a handle. The view feeds it
// lines, and collects the output on a timer.

// shellFeedWait is how long GoviShellFeed waits for a command to end, and
// GoviShellOpen for .smshrc, so that one that takes no time shows its output and the next prompt at once.
const shellFeedWait = 30 * time.Millisecond

var (
	shMu   sync.Mutex
	shSess = map[int64]*smshrun.Session{}
	shNext int64
)

func shGet(h C.longlong) *smshrun.Session {
	shMu.Lock()
	defer shMu.Unlock()
	return shSess[int64(h)]
}

// GoviShellOpen starts an interactive shell session in cwd with the given
// terminal size and returns its handle. The handle space is separate from the
// editor handles.
//
//export GoviShellOpen
func GoviShellOpen(cwd *C.char, cols, rows C.int) C.longlong {
	sess := smshrun.OpenSession(C.GoString(cwd), int(cols), int(rows), shellFeedWait)
	shMu.Lock()
	defer shMu.Unlock()
	shNext++
	shSess[shNext] = sess
	return C.longlong(shNext)
}

// GoviShellPrompt returns the prompt to show for the next input line (malloc'd;
// caller frees): PS2 while a command is being continued, PS1 otherwise, and
// nothing while a command is running.
//
//export GoviShellPrompt
func GoviShellPrompt(h C.longlong) *C.char {
	if sess := shGet(h); sess != nil {
		return C.CString(sess.Prompt())
	}
	return C.CString("")
}

// GoviShellFeed runs one input line. It returns when the command has ended, or
// else after a moment, with GoviShellRunning set. A line is ignored while a
// command is running.
//
//export GoviShellFeed
func GoviShellFeed(h C.longlong, line *C.char) {
	if sess := shGet(h); sess != nil {
		sess.Feed(C.GoString(line), shellFeedWait)
	}
}

// GoviShellRunning reports whether a command is running. Ask before
// GoviShellOutput: once it is 0, the output that follows is all there is.
//
//export GoviShellRunning
func GoviShellRunning(h C.longlong) C.int {
	sess := shGet(h)
	return boolToC(sess != nil && sess.Running())
}

// GoviShellOutput returns the text written since the last call (stdout and
// stderr combined, malloc'd; caller frees).
//
//export GoviShellOutput
func GoviShellOutput(h C.longlong) *C.char {
	if sess := shGet(h); sess != nil {
		return C.CString(sess.Output())
	}
	return C.CString("")
}

// GoviShellInterrupt is ^C: it stops the running command, or drops the lines of
// an unfinished one.
//
//export GoviShellInterrupt
func GoviShellInterrupt(h C.longlong) {
	if sess := shGet(h); sess != nil {
		sess.Interrupt()
	}
}

// GoviShellExited reports whether the session's shell has run an exit builtin,
// after which the host should close it.
//
//export GoviShellExited
func GoviShellExited(h C.longlong) C.int {
	sess := shGet(h)
	return boolToC(sess != nil && sess.Exited())
}

// GoviShellClose ends a session and what is running in it.
//
//export GoviShellClose
func GoviShellClose(h C.longlong) {
	shMu.Lock()
	sess := shSess[int64(h)]
	delete(shSess, int64(h))
	shMu.Unlock()
	if sess != nil {
		sess.Close()
	}
}
