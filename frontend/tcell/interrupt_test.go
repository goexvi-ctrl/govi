package tcell

import (
	"testing"
	"time"

	tc "github.com/gdamore/tcell/v2"
)

func TestIsInterruptEvent(t *testing.T) {
	if !isInterruptEvent(tc.NewEventKey(tc.KeyCtrlC, 0, tc.ModCtrl)) {
		t.Error("KeyCtrlC not recognized as interrupt")
	}
	if !isInterruptEvent(tc.NewEventInterrupt(nil)) {
		t.Error("EventInterrupt not recognized as interrupt")
	}
	if isInterruptEvent(tc.NewEventKey(tc.KeyRune, 'a', 0)) {
		t.Error("plain 'a' misreported as interrupt")
	}
}

// TestForwardInterruptsOutOfBand proves the forwarder sets the interrupt flag as
// soon as it polls a ^C, even when the main loop is NOT reading the outgoing
// channel (simulating a busy Engine.Input) and a plain key is queued ahead of
// the ^C.
func TestForwardInterruptsOutOfBand(t *testing.T) {
	sim := tc.NewSimulationScreen("")
	fe, err := NewWithScreen(sim)
	if err != nil {
		t.Fatal(err)
	}
	sim.SetSize(40, 10)
	eng := newTestEngine(t, fe)
	fe.Attach(eng)

	raw := make(chan tc.Event)
	out := make(chan []tc.Event) // deliberately never read: main loop is "busy"
	go fe.forwardInterrupts(raw, out)

	// A normal key first (it will queue, since out is not drained), then ^C.
	raw <- tc.NewEventKey(tc.KeyRune, 'a', 0)
	raw <- tc.NewEventKey(tc.KeyCtrlC, 0, tc.ModCtrl)

	deadline := time.After(2 * time.Second)
	for !eng.Interrupted() {
		select {
		case <-deadline:
			t.Fatal("interrupt flag not set while out channel was blocked")
		default:
			time.Sleep(time.Millisecond)
		}
	}

	close(raw) // let the goroutine exit; it will close(out)
	select {
	case _, ok := <-out:
		_ = ok // out has a queued event and/or is closed; either is fine
	case <-time.After(time.Second):
	}
}

func TestForwardInterruptsClosesOut(t *testing.T) {
	sim := tc.NewSimulationScreen("")
	fe, err := NewWithScreen(sim)
	if err != nil {
		t.Fatal(err)
	}
	fe.Attach(newTestEngine(t, fe))

	raw := make(chan tc.Event)
	out := make(chan []tc.Event, 4)
	done := make(chan struct{})
	go func() { fe.forwardInterrupts(raw, out); close(done) }()
	close(raw)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("forwardInterrupts did not return after raw closed")
	}
	if _, ok := <-out; ok {
		t.Fatal("out not closed after raw closed")
	}
}

// TestForwardInterruptsBatches: events that queue while the main loop is busy
// are handed over together, in order, in one send.
func TestForwardInterruptsBatches(t *testing.T) {
	sim := tc.NewSimulationScreen("")
	fe, err := NewWithScreen(sim)
	if err != nil {
		t.Fatal(err)
	}
	eng := newTestEngine(t, fe)
	fe.Attach(eng)

	raw := make(chan tc.Event) // unbuffered: each send returns once the forwarder has the event
	out := make(chan []tc.Event)
	go fe.forwardInterrupts(raw, out)

	// A ^C first: the forwarder records it at once, even with the main loop
	// busy; the keys typed after it are kept.
	raw <- tc.NewEventKey(tc.KeyCtrlC, 0, tc.ModCtrl)
	deadline := time.Now().Add(2 * time.Second)
	for !eng.Interrupted() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !eng.Interrupted() {
		t.Fatal("^C did not set the interrupt flag")
	}
	const n = 100
	for i := 0; i < n; i++ {
		raw <- tc.NewEventKey(tc.KeyRune, rune('a'+i%26), 0)
	}

	var got []tc.Event
	select {
	case b := <-out:
		got = b
	case <-time.After(2 * time.Second):
		t.Fatal("no batch delivered")
	}
	if len(got) != n+1 {
		t.Fatalf("first batch has %d events, want all %d queued while the main loop was busy", len(got), n+1)
	}
	if !isInterruptEvent(got[0]) {
		t.Fatalf("first event = %v, want the ^C", got[0])
	}
	for i := 0; i < n; i++ {
		k, ok := got[i+1].(*tc.EventKey)
		if !ok || k.Rune() != rune('a'+i%26) {
			t.Fatalf("event %d = %v, want %q (order lost)", i+1, got[i+1], rune('a'+i%26))
		}
	}

	// A later key arrives in a fresh batch; the delivered one is not reused.
	raw <- tc.NewEventKey(tc.KeyRune, 'z', 0)
	b := <-out
	if len(b) != 1 || b[0].(*tc.EventKey).Rune() != 'z' {
		t.Fatalf("second batch = %v, want just 'z'", b)
	}
	if k := got[1].(*tc.EventKey); k.Rune() != 'a' {
		t.Fatalf("first batch was overwritten: got[1] = %q", k.Rune())
	}
	close(raw)
	if _, ok := <-out; ok {
		t.Fatal("out not closed after raw closed")
	}
}

// TestForwardInterruptsFlushesTypeahead covers D038: a typed ^C drops the
// keys queued ahead of it that the main loop has not taken yet, as the tty
// flushes its input queue on SIGINT for nvi ("jl^Cx" in one burst runs only
// the x). The ^C itself and the keys after it are delivered.
func TestForwardInterruptsFlushesTypeahead(t *testing.T) {
	sim := tc.NewSimulationScreen("")
	fe, err := NewWithScreen(sim)
	if err != nil {
		t.Fatal(err)
	}
	eng := newTestEngine(t, fe)
	fe.Attach(eng)

	raw := make(chan tc.Event)
	out := make(chan []tc.Event)
	go fe.forwardInterrupts(raw, out)
	raw <- tc.NewEventKey(tc.KeyRune, 'j', 0)
	raw <- tc.NewEventKey(tc.KeyRune, 'l', 0)
	raw <- tc.NewEventKey(tc.KeyCtrlC, 0, tc.ModCtrl)
	raw <- tc.NewEventKey(tc.KeyRune, 'x', 0)

	var got []tc.Event
	for len(got) < 2 {
		select {
		case b := <-out:
			got = append(got, b...)
		case <-time.After(2 * time.Second):
			t.Fatalf("batches so far %v, want the ^C and x", got)
		}
	}
	if len(got) != 2 || !isInterruptEvent(got[0]) {
		t.Fatalf("delivered %v, want the ^C then x", got)
	}
	if k, ok := got[1].(*tc.EventKey); !ok || k.Rune() != 'x' {
		t.Fatalf("delivered %v, want the ^C then x", got)
	}
	close(raw)
}

// beepScreen counts the bells rung on a screen.
type beepScreen struct {
	tc.Screen
	beeps int
}

func (b *beepScreen) Beep() error { b.beeps++; return nil }

// D306: the interrupt event runVisual posts to wake its event goroutine is
// not the user's interrupt. Left in tcell's queue when Q leaves the screen
// loop, it is read when vi comes back, and must ring no bell there; a typed
// ^C and tcell's own interrupt event still do.
func TestWakeUpIsNotInterrupt(t *testing.T) {
	wake := tc.NewEventInterrupt(wakeUp{})
	if isInterruptEvent(wake) || !isWakeUp(wake) {
		t.Fatal("the wake-up event is taken for an interrupt")
	}
	if isWakeUp(tc.NewEventInterrupt(nil)) || isWakeUp(tc.NewEventKey(tc.KeyCtrlC, 0, tc.ModCtrl)) {
		t.Fatal("an interrupt taken for the wake-up")
	}

	scr := &beepScreen{Screen: tc.NewSimulationScreen("")}
	fe, err := NewWithScreen(scr)
	if err != nil {
		t.Fatal(err)
	}
	scr.SetSize(40, 10)
	eng := newTestEngine(t, fe)
	fe.Attach(eng)
	fe.handleEvent(wake)
	if scr.beeps != 0 {
		t.Fatalf("the wake-up rang %d bells", scr.beeps)
	}
	fe.handleEvent(tc.NewEventInterrupt(nil))
	if scr.beeps != 1 {
		t.Fatalf("an interrupt rang %d bells, want 1", scr.beeps)
	}
	fe.handleEvent(tc.NewEventKey(tc.KeyCtrlC, 0, tc.ModCtrl))
	if scr.beeps != 2 {
		t.Fatalf("a typed ^C rang %d bells in all, want 2", scr.beeps)
	}
}

// A wake-up on its own sends no batch. An empty one looks like the channel's
// close, so after Q and vi the screen loop ended and began again without
// pause, using all of a CPU and now and then losing a key.
func TestForwardInterruptsWakeUpAlone(t *testing.T) {
	fe, err := NewWithScreen(tc.NewSimulationScreen(""))
	if err != nil {
		t.Fatal(err)
	}
	fe.Attach(newTestEngine(t, fe))

	raw := make(chan tc.Event) // unbuffered: the wake-up is read on its own
	out := make(chan []tc.Event)
	go fe.forwardInterrupts(raw, out)
	defer close(raw)
	raw <- tc.NewEventInterrupt(wakeUp{})
	select {
	case batch := <-out:
		t.Fatalf("a wake-up alone sent the batch %v", batch)
	case <-time.After(100 * time.Millisecond):
	}
	raw <- tc.NewEventKey(tc.KeyRune, 'a', 0)
	select {
	case batch := <-out:
		if len(batch) != 1 {
			t.Fatalf("passed on %v, want the key", batch)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the key after the wake-up was not passed on")
	}
}

// The event forwarder drops the wake-up: it neither sets the interrupt flag
// nor flushes the keys typed ahead of it, and is not passed on.
func TestForwardInterruptsDropsWakeUp(t *testing.T) {
	sim := tc.NewSimulationScreen("")
	fe, err := NewWithScreen(sim)
	if err != nil {
		t.Fatal(err)
	}
	eng := newTestEngine(t, fe)
	fe.Attach(eng)

	raw := make(chan tc.Event, 4)
	out := make(chan []tc.Event)
	raw <- tc.NewEventKey(tc.KeyRune, 'a', 0)
	raw <- tc.NewEventInterrupt(wakeUp{})
	raw <- tc.NewEventKey(tc.KeyRune, 'b', 0)
	go fe.forwardInterrupts(raw, out)
	defer close(raw)
	var got []rune
	deadline := time.After(2 * time.Second)
	for len(got) < 2 {
		select {
		case batch := <-out:
			for _, ev := range batch {
				k, ok := ev.(*tc.EventKey)
				if !ok {
					t.Fatalf("passed on %T", ev)
				}
				got = append(got, k.Rune())
			}
		case <-deadline:
			t.Fatalf("passed on only %q", string(got))
		}
	}
	if string(got) != "ab" {
		t.Fatalf("passed on %q, want \"ab\"", string(got))
	}
	if eng.Interrupted() {
		t.Fatal("the wake-up set the interrupt flag")
	}
}
