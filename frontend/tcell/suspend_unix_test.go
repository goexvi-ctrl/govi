//go:build unix

package tcell

import (
	"errors"
	"testing"

	tc "github.com/gdamore/tcell/v2"
)

// resumeErrScreen's Resume fails the way an uninitialized tcell screen does
// (engage returns ErrNoScreen, "no suitable screen available").
type resumeErrScreen struct{ tc.Screen }

func (resumeErrScreen) Suspend() error { return nil }
func (resumeErrScreen) Resume() error {
	return errors.New("no suitable screen available")
}

// TestSuspendBeforeScreenD428: stop before the tcell screen is initialized
// sends SIGTSTP and does not resume the screen. Resuming one that was never
// Init'd is the "no suitable screen available" EXINIT stop used to report.
func TestSuspendBeforeScreenD428(t *testing.T) {
	stops := 0
	old := termStop
	termStop = func() { stops++ }
	t.Cleanup(func() { termStop = old })

	f := &Frontend{scr: resumeErrScreen{Screen: tc.NewSimulationScreen("")}}
	if err := f.Suspend(); err != nil {
		t.Fatalf("Suspend before init: %v", err)
	}
	if stops != 1 {
		t.Fatalf("stops %d, want 1", stops)
	}
	if f.inited {
		t.Fatal("Suspend initialized the screen")
	}

	// Ex line mode with the screen up still only stops: it must not resume.
	stops = 0
	f.inited = true
	eng := newTestEngine(t, f)
	f.Attach(eng)
	eng.EnterEx()
	if err := f.Suspend(); err != nil {
		t.Fatalf("Suspend in ex: %v", err)
	}
	if stops != 1 {
		t.Fatalf("ex stops %d, want 1", stops)
	}
}
