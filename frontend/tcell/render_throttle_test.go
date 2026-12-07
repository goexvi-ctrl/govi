package tcell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
)

func TestRenderUrgent(t *testing.T) {
	eng, _ := setup(t, "hi\n", 20, 4)
	var v engine.View
	eng.WithView(func(view engine.View) { v = view })

	if renderUrgent(v, engine.ChangeSet{CursorMoved: true}) {
		t.Fatal("cursor-only change should not be urgent")
	}
	if renderUrgent(v, engine.ChangeSet{Scrolled: true}) {
		t.Fatal("scroll should not bypass burst throttle")
	}
	if !renderUrgent(v, engine.ChangeSet{ModeChanged: true}) {
		t.Fatal("mode change should be urgent")
	}
	if !renderUrgent(v, engine.ChangeSet{Full: true}) {
		t.Fatal("full repaint should be urgent")
	}
}

func TestPaintDueRespectsRefresh(t *testing.T) {
	sim := tc.NewSimulationScreen("")
	fe, err := NewWithScreen(sim)
	if err != nil {
		t.Fatal(err)
	}
	fe.lastPaintAt = time.Now()

	if !fe.paintDue(0) {
		t.Fatal("zero period should always be due")
	}
	if fe.paintDue(1 * time.Second) {
		t.Fatal("expected paint not due immediately after last paint")
	}
	fe.lastPaintAt = time.Now().Add(-2 * time.Second)
	if !fe.paintDue(1 * time.Second) {
		t.Fatal("expected paint due after interval elapsed")
	}
}

func TestRefreshDisablesThrottle(t *testing.T) {
	eng, _ := setup(t, "x\n", 20, 4)
	eng.RunEx("set refresh=0")
	sim := tc.NewSimulationScreen("")
	fe, err := NewWithScreen(sim)
	if err != nil {
		t.Fatal(err)
	}
	fe.Attach(eng)
	if got := fe.minRenderPeriod(); got != 0 {
		t.Fatalf("minRenderPeriod = %v, want 0", got)
	}
	if !fe.paintDue(fe.minRenderPeriod()) {
		t.Fatal("refresh=0 should always paint when pending")
	}
}

func TestRefreshSetsInterval(t *testing.T) {
	eng, _ := setup(t, "x\n", 20, 4)
	eng.RunEx("set refresh=100ms")
	sim := tc.NewSimulationScreen("")
	fe, err := NewWithScreen(sim)
	if err != nil {
		t.Fatal(err)
	}
	fe.Attach(eng)
	if got := fe.minRenderPeriod(); got != 100*time.Millisecond {
		t.Fatalf("minRenderPeriod = %v, want 100ms", got)
	}
}

func TestRenderDefersDuringBurst(t *testing.T) {
	sim := tc.NewSimulationScreen("")
	fe, err := NewWithScreen(sim)
	if err != nil {
		t.Fatal(err)
	}
	eng, _ := setup(t, "hi\n", 20, 4)
	fe.Attach(eng)
	fe.inEventBurst = true

	var v engine.View
	eng.WithView(func(view engine.View) { v = view })
	fe.Render(v, engine.ChangeSet{Scrolled: true})
	if !fe.paintPending {
		t.Fatal("Render during burst should defer paint")
	}
	if fe.paintUrgent {
		t.Fatal("scroll should not be urgent during burst")
	}
}

func TestRenderUrgentDuringBurst(t *testing.T) {
	sim := tc.NewSimulationScreen("")
	fe, err := NewWithScreen(sim)
	if err != nil {
		t.Fatal(err)
	}
	eng, _ := setup(t, "hi\n", 20, 4)
	fe.Attach(eng)
	fe.inEventBurst = true

	var v engine.View
	eng.WithView(func(view engine.View) { v = view })
	fe.Render(v, engine.ChangeSet{ModeChanged: true})
	if !fe.paintPending || !fe.paintUrgent {
		t.Fatal("urgent change during burst should set paintUrgent")
	}
}

func TestFastInsertCompletesQuickly(t *testing.T) {
	eng, _ := setup(t, "hello\n", 80, 4)
	eng.Input(engine.KeyEvent{Rune: 'i'})
	start := time.Now()
	for i := 0; i < 200; i++ {
		eng.Input(engine.KeyEvent{Rune: 'x'})
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("200 fast inserts took %v; throttle may be ineffective", elapsed)
	}
	var n int
	eng.WithView(func(v engine.View) {
		n = len(v.Line(1).Text)
	})
	if n != len("hello")+200 {
		t.Fatalf("line len = %d, want %d", n, len("hello")+200)
	}
}

// setupCounting is setup over a countingScreen, so a test can count paints
// (each paint ends in exactly one Show or Sync).
func setupCounting(t *testing.T, content string, w, h int) (*Frontend, *engine.Engine, *countingScreen, tc.SimulationScreen) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	sim := tc.NewSimulationScreen("")
	cs := &countingScreen{Screen: sim}
	fe, err := NewWithScreen(cs)
	if err != nil {
		t.Fatal(err)
	}
	sim.SetSize(w, h)
	eng := newTestEngine(t, fe)
	fe.Attach(eng)
	if err := eng.Open(path); err != nil {
		t.Fatal(err)
	}
	eng.Resize(textRows(h), w)
	return fe, eng, cs, sim
}

func (c *countingScreen) paints() int { return c.shows + c.syncs }

func keyEv(r rune) tc.Event { return tc.NewEventKey(tc.KeyRune, r, 0) }

// runBurst plays the main loop's part: it hands every batch arriving on events
// to processEvents until done is closed (the sender has finished; with an
// unbuffered channel every batch has then been received and handled).
func runBurst(fe *Frontend, events chan []tc.Event, done <-chan struct{}) {
	for {
		select {
		case b := <-events:
			fe.processEvents(events, b)
		case <-done:
			return
		}
	}
}

// assertScreenCurrent checks nothing was left unpainted: a forced full repaint
// of the current engine state does not change the simulated screen.
func assertScreenCurrent(t *testing.T, fe *Frontend, sim tc.SimulationScreen) {
	t.Helper()
	before := rowsOf(t, sim)
	bx, by, bvis := sim.GetCursor()
	fe.ensurePainted()
	after := rowsOf(t, sim)
	ax, ay, avis := sim.GetCursor()
	for y := range before {
		if before[y] != after[y] {
			t.Errorf("row %d was stale after the burst:\n got  %q\n want %q", y, before[y], after[y])
		}
	}
	if bx != ax || by != ay || bvis != avis {
		t.Errorf("cursor was stale after the burst: (%d,%d,%v), want (%d,%d,%v)", bx, by, bvis, ax, ay, avis)
	}
}

// TestBurstPaintsThrottled is the regression test for the repaint throttle: a
// burst of keys arriving one per batch, faster than the refresh interval, must
// produce about one paint per interval, not one per key, and the final state
// must be on screen when the burst ends.
func TestBurstPaintsThrottled(t *testing.T) {
	fe, eng, cs, sim := setupCounting(t, "\n", 80, 24)
	eng.Input(engine.KeyEvent{Rune: 'i'})
	period := fe.minRenderPeriod()
	if period <= 0 {
		t.Fatalf("default refresh = %v, want > 0", period)
	}

	const n = 400
	events := make(chan []tc.Event)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < n; i++ {
			r := 'a' + rune(i%26)
			if i%50 == 49 {
				events <- []tc.Event{tc.NewEventKey(tc.KeyEnter, 0, 0)}
			} else {
				events <- []tc.Event{keyEv(r)}
			}
			time.Sleep(100 * time.Microsecond)
		}
	}()

	paints0 := cs.paints()
	start := time.Now()
	runBurst(fe, events, done)
	elapsed := time.Since(start)
	paints := cs.paints() - paints0

	limit := int(elapsed/period) + 3
	t.Logf("%d keys in %v: %d paints (limit %d, refresh %v)", n, elapsed, paints, limit, period)
	if paints > limit {
		t.Fatalf("%d keys in %v produced %d paints; want at most %d (one per %v refresh interval plus slack)",
			n, elapsed, paints, limit, period)
	}
	if paints < 1 {
		t.Fatal("burst produced no paint")
	}
	var lines int64
	eng.WithView(func(v engine.View) { lines = v.LineCount() })
	if lines != 1+n/50 {
		t.Fatalf("line count = %d, want %d (keys lost?)", lines, 1+n/50)
	}
	assertScreenCurrent(t, fe, sim)
}

// TestLongBatchRepaints: a paste delivered as one large batch must still repaint
// at the refresh rate while it is being handled, not only when it ends.
func TestLongBatchRepaints(t *testing.T) {
	fe, eng, cs, sim := setupCounting(t, "\n", 80, 24)
	eng.RunEx("set refresh=1ms")
	eng.Input(engine.KeyEvent{Rune: 'i'})

	const n = 6000
	batch := make([]tc.Event, 0, n)
	for i := 0; i < n; i++ {
		if i%60 == 59 {
			batch = append(batch, tc.NewEventKey(tc.KeyEnter, 0, 0))
		} else {
			batch = append(batch, keyEv('a'+rune(i%26)))
		}
	}
	events := make(chan []tc.Event)
	paints0 := cs.paints()
	start := time.Now()
	if fe.processEvents(events, batch) {
		t.Fatal("processEvents reported a closed channel")
	}
	elapsed := time.Since(start)
	paints := cs.paints() - paints0
	t.Logf("batch of %d keys took %v: %d paints", n, elapsed, paints)
	if elapsed < 20*time.Millisecond {
		t.Skipf("batch handled in %v, too fast to observe intermediate paints", elapsed)
	}
	// First key paints at once, the end of the burst paints once; anything
	// beyond that was painted while the batch was still being handled.
	if paints < 4 {
		t.Fatalf("batch of %d keys over %v painted %d times; want repaints during the batch", n, elapsed, paints)
	}
	assertScreenCurrent(t, fe, sim)
}

// TestFirstEventPaintsImmediately: a key after a pause paints at once, without
// waiting for the refresh interval.
func TestFirstEventPaintsImmediately(t *testing.T) {
	fe, eng, cs, sim := setupCounting(t, "one\ntwo\n", 20, 5)
	eng.RunEx("set refresh=5s")
	fe.lastPaintAt = time.Now().Add(-time.Minute)

	events := make(chan []tc.Event)
	paints0 := cs.paints()
	start := time.Now()
	fe.processEvents(events, []tc.Event{keyEv('j')})
	if d := time.Since(start); d > time.Second {
		t.Fatalf("single key took %v to process; it should not wait for the refresh interval", d)
	}
	if got := cs.paints() - paints0; got != 1 {
		t.Fatalf("single key painted %d times, want 1", got)
	}
	if _, y, _ := sim.GetCursor(); y != 1 {
		t.Fatalf("cursor row = %d, want 1", y)
	}
}

// TestUrgentPaintsDuringThrottle: a mode change paints at once even right after
// a paint, while ordinary changes would wait for the interval.
func TestUrgentPaintsDuringThrottle(t *testing.T) {
	fe, eng, cs, sim := setupCounting(t, "one\n", 20, 5)
	eng.RunEx("set refresh=5s")
	fe.lastPaintAt = time.Now()

	events := make(chan []tc.Event)
	paints0 := cs.paints()
	start := time.Now()
	fe.processEvents(events, []tc.Event{keyEv(':')})
	if d := time.Since(start); d > time.Second {
		t.Fatalf("urgent change took %v; it should paint at once", d)
	}
	if got := cs.paints() - paints0; got != 1 {
		t.Fatalf("urgent change painted %d times, want 1", got)
	}
	rows := rowsOf(t, sim)
	if rows[4] != ":" {
		t.Fatalf("status row = %q, want \":\"", rows[4])
	}
}

// TestRefreshZeroPaintsEveryEvent: refresh=0 disables the throttle, inside a
// batch too.
func TestRefreshZeroPaintsEveryEvent(t *testing.T) {
	fe, eng, cs, sim := setupCounting(t, "\n", 40, 5)
	eng.RunEx("set refresh=0")
	eng.Input(engine.KeyEvent{Rune: 'i'})

	const n = 50
	batch := make([]tc.Event, n)
	for i := range batch {
		batch[i] = keyEv('x')
	}
	events := make(chan []tc.Event)
	paints0 := cs.paints()
	fe.processEvents(events, batch)
	if got := cs.paints() - paints0; got != n {
		t.Fatalf("refresh=0: %d events painted %d times, want %d", n, got, n)
	}
	if rows := rowsOf(t, sim); rows[0] != strings.Repeat("x", 40) || rows[1] != strings.Repeat("x", n-40) {
		t.Fatalf("rows = %q, %q; want %d x's wrapped at 40", rows[0], rows[1], n)
	}
	assertScreenCurrent(t, fe, sim)
}

// TestProcessEventsClosed: a closed events channel ends the burst and is
// reported, after painting what was handled.
func TestProcessEventsClosed(t *testing.T) {
	fe, eng, cs, _ := setupCounting(t, "\n", 40, 5)
	eng.RunEx("set refresh=5s")
	eng.Input(engine.KeyEvent{Rune: 'i'})
	fe.lastPaintAt = time.Now()

	events := make(chan []tc.Event)
	close(events)
	paints0 := cs.paints()
	if !fe.processEvents(events, []tc.Event{keyEv('x')}) {
		t.Fatal("processEvents did not report the closed channel")
	}
	if got := cs.paints() - paints0; got != 1 {
		t.Fatalf("painted %d times, want 1 (the pending paint on exit)", got)
	}
	if fe.paintPending {
		t.Fatal("paint still pending after the burst")
	}
}
