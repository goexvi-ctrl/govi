package engine

import (
	"testing"
	"time"
)

// termKeyEngine is a test engine whose host set the terminal key table, as
// the tcell frontend does.
func termKeyEngine(t *testing.T, content string) (*Engine, *captureFrontend) {
	t.Helper()
	e, fe, _ := newTestEngine(t, content)
	e.SetTermKeys(map[string]KeyEvent{
		"\x1b[A":  {Key: KeyUp},
		"\x1bOA":  {Key: KeyUp},
		"\x1b[3~": {Key: KeyDelete},
	})
	return e, fe
}

// TestTermKeysEscapeTime covers D373: nvi matches the terminal's key
// strings as maps (cl/cl_term.c), so an <escape> that may begin one waits
// escapetime for the rest (common/key.c v_event_get), for good with
// notimeout or escapetime=0. A sequence whose bytes come apart is still the
// key; a timeout or a key that does not continue a sequence lets the
// <escape> go.
func TestTermKeysEscapeTime(t *testing.T) {
	const text = "alpha beta gamma\nsecond line\nthird line\n"

	// <Esc> in insert mode waits; the timeout ends the insert.
	e, _ := termKeyEngine(t, text)
	drive(e, "jA\x1b")
	if !e.MapPending() || !e.MapPendingEscape() || e.scr.mode != ModeInsert {
		t.Fatalf("lone <Esc>: pending %v mode %v, want held in insert mode", e.MapPending(), e.scr.mode)
	}
	if got := e.MapTimeout(); got != 100*time.Millisecond {
		t.Errorf("escapetime=1: MapTimeout %v, want 100ms", got)
	}
	e.Input(TimeoutEvent{})
	if e.scr.mode != ModeCommand {
		t.Errorf("after the timeout: mode %v, want command", e.scr.mode)
	}
	curAt(t, e, 2, 10, "after the timeout")

	// <Esc> then "[A" arriving later is the up key, as when tcell decodes
	// the sequence itself.
	want, _ := termKeyEngine(t, text)
	drive(want, "jA")
	want.Input(KeyEvent{Key: KeyUp})
	for _, seq := range []string{"\x1b[A", "\x1bOA"} {
		e, _ := termKeyEngine(t, text)
		drive(e, "jA"+seq)
		if e.MapPending() || e.scr.mode != ModeInsert || e.scr.cursor != want.scr.cursor {
			t.Errorf("split %q: pending %v mode %v cursor %+v, want up key: cursor %+v", seq, e.MapPending(), e.scr.mode, e.scr.cursor, want.scr.cursor)
		}
	}
	e, _ = termKeyEngine(t, text)
	drive(e, "\x1b[3~")
	if got := bufText(e); got != "lpha beta gamma\nsecond line\nthird line" {
		t.Errorf("split Delete in command mode: %q", got)
	}

	// A key that continues no sequence lets the <Esc> go at once.
	e, _ = termKeyEngine(t, text)
	drive(e, "jA\x1bx")
	if e.MapPending() || bufText(e) != "alpha beta gamma\nsecond lin\nthird line" {
		t.Errorf("<Esc>x: pending %v text %q", e.MapPending(), bufText(e))
	}
	// So does a timeout in the middle of a sequence: <Esc>, then '[' as
	// a vi command ("[[" wants a second '[').
	e, _ = termKeyEngine(t, text)
	drive(e, "jA\x1b[")
	if !e.MapPending() || e.MapPendingEscape() {
		t.Errorf("<Esc>[: pending %v escape-only %v, want held, not a lone <Esc>", e.MapPending(), e.MapPendingEscape())
	}
	e.Input(TimeoutEvent{})
	if e.scr.mode != ModeCommand || e.MapPending() {
		t.Errorf("<Esc>[ timeout: mode %v pending %v", e.scr.mode, e.MapPending())
	}

	// escapetime sets the wait; 0 and notimeout wait for the next key.
	e, _ = termKeyEngine(t, text)
	e.exExecute("set escapetime=5")
	drive(e, "A\x1b")
	if got := e.MapTimeout(); got != 500*time.Millisecond {
		t.Errorf("escapetime=5: MapTimeout %v, want 500ms", got)
	}
	for _, set := range []string{"set escapetime=0", "set notimeout"} {
		e, _ := termKeyEngine(t, text)
		e.exExecute(set)
		drive(e, "A\x1b")
		if !e.MapPending() || e.MapTimeout() != 0 {
			t.Errorf("%s: pending %v timeout %v, want held with no timeout", set, e.MapPending(), e.MapTimeout())
		}
	}

	// In command mode the held <Esc> rings when it goes.
	e, fe := termKeyEngine(t, text)
	drive(e, "\x1b")
	if fe.bells != 0 || !e.MapPending() {
		t.Errorf("command-mode <Esc>: bells %d pending %v, want held", fe.bells, e.MapPending())
	}
	e.Input(TimeoutEvent{})
	if fe.bells != 1 {
		t.Errorf("command-mode <Esc> timeout: bells %d, want 1", fe.bells)
	}

	// A quoted <Esc>, and one read unmapped (r's character), do not wait.
	e, _ = termKeyEngine(t, text)
	drive(e, "A\x16\x1b")
	if e.MapPending() {
		t.Error("^V<Esc> held")
	}
	e, _ = termKeyEngine(t, text)
	drive(e, "r\x1b")
	if e.MapPending() {
		t.Error("r<Esc> held")
	}
}

// TestNoTermKeysEscapeAtOnce: a host that sets no terminal keys (the GUI
// hosts, whose keys come as events) has its <Esc> taken at once. D373.
func TestNoTermKeysEscapeAtOnce(t *testing.T) {
	e, _, _ := newTestEngine(t, "abc\n")
	drive(e, "A\x1b")
	if e.MapPending() || e.scr.mode != ModeCommand {
		t.Errorf("no term keys: pending %v mode %v, want <Esc> taken at once", e.MapPending(), e.scr.mode)
	}
}
