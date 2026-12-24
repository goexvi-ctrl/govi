//go:build unix

package tcell

import (
	"testing"
	"time"

	tc "github.com/gdamore/tcell/v2"
)

// stuckScreen is a screen whose Fini waits for ever, as tcell's does when one
// of its goroutines never ends.
type stuckScreen struct {
	tc.Screen
	never chan struct{}
}

func (s stuckScreen) Fini() { <-s.never }

// A fatal signal ends govi even when the screen cannot be shut down (S1 of
// the 2026-12-24 stress test: SIGHUP and SIGTERM left it running).
func TestShutdownWithStuckScreen(t *testing.T) {
	wait, exit := closeTimeout, closeExit
	defer func() { closeTimeout, closeExit = wait, exit }()
	exited := make(chan int, 1)
	closeTimeout = 20 * time.Millisecond
	closeExit = func(code int) { exited <- code }

	scr := stuckScreen{never: make(chan struct{})}
	f := &Frontend{scr: scr, inited: true}
	done := make(chan struct{})
	go func() { f.shutdown(""); close(done) }()
	select {
	case code := <-exited:
		if code == 0 {
			t.Error("exit status 0 for a shutdown that failed")
		}
	case <-time.After(5 * time.Second):
		t.Error("shutdown neither finished nor exited")
	}
	close(scr.never)
	<-done
}
