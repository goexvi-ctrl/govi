package tcell

import (
	"bytes"
	"os"
	"syscall"
	"testing"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
)

// With the screen up, the busy message goes on the bottom row at once, with
// the cursor after it, and the next paint puts the row back.
func TestShowBusyOnScreen(t *testing.T) {
	sim := tc.NewSimulationScreen("")
	f, err := NewWithScreen(sim)
	if err != nil {
		t.Fatal(err)
	}
	sim.SetSize(50, 6)
	eng := newTestEngine(t, f)
	f.Attach(eng)
	eng.Resize(textRows(6), 50)
	eng.Input(engine.KeyEvent{Rune: 'i'})
	eng.Input(engine.StringEvent{Text: "one"})
	eng.Input(engine.KeyEvent{Key: engine.KeyEscape})
	var fe engine.BusyIndicator = f
	msg := "Looking for recovery files; ^C to stop"
	fe.ShowBusy(msg)
	if got := rowsOf(t, sim)[5]; got != msg {
		t.Fatalf("bottom row = %q, want %q", got, msg)
	}
	if x, y, _ := sim.GetCursor(); x != len(msg) || y != 5 {
		t.Fatalf("cursor at %d,%d, want after the message", x, y)
	}
	if got := rowsOf(t, sim)[0]; got != "one" {
		t.Fatalf("text row = %q: the busy message touched more than its row", got)
	}
	fe.ShowBusy("")
	eng.Input(engine.KeyEvent{Rune: 'h'}) // the next command repaints
	if got := rowsOf(t, sim)[5]; got == msg {
		t.Fatalf("bottom row still %q after the paint", got)
	}
}

// With no screen (startup, ex mode) the message is written on the
// terminal's line and erased; when the output is not a terminal, nothing.
func TestShowBusyOnLine(t *testing.T) {
	var buf bytes.Buffer
	oldOut, oldTTY := busyOut, busyTTY
	defer func() { busyOut, busyTTY = oldOut, oldTTY }()
	busyOut = &buf
	tty := true
	busyTTY = func() bool { return tty }

	f := &Frontend{} // the screen is not started
	f.ShowBusy("Looking")
	f.ShowBusy("")
	if got, want := buf.String(), "\rLooking\x1b[K\r\x1b[K"; got != want {
		t.Fatalf("wrote %q, want %q", got, want)
	}
	buf.Reset()
	tty = false
	f.ShowBusy("Looking")
	f.ShowBusy("")
	if buf.Len() != 0 {
		t.Fatalf("wrote %q to a non-terminal", buf.String())
	}
}

// An ex command line runs with the interrupt passed to the engine; other
// signals that came meanwhile are returned for the REPL to handle, and an
// interrupt the command did not use is dropped.
func TestExFeedInterruptible(t *testing.T) {
	sim := tc.NewSimulationScreen("")
	fe, err := NewWithScreen(sim)
	if err != nil {
		t.Fatal(err)
	}
	eng := newTestEngine(t, fe)
	fe.Attach(eng)
	eng.EnterEx()
	sigCh := make(chan os.Signal, 4)
	sigCh <- syscall.SIGWINCH
	sigCh <- syscall.SIGINT
	_, held := fe.exFeedInterruptible(sigCh, "set ts=4")
	if len(held) != 1 || held[0] != syscall.SIGWINCH {
		t.Fatalf("held = %v, want [SIGWINCH]", held)
	}
	if len(sigCh) != 0 {
		t.Fatalf("%d signals left unread", len(sigCh))
	}
	if eng.Interrupted() {
		t.Fatal("an interrupt was left for the next command")
	}
}
