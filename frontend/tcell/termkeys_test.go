package tcell

import (
	"testing"
	"time"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
)

// TestTermKeysWaits covers D373 and D370 in the run loop's timers. A lone
// <Esc> waits escapetime less the time tcell's decoder already held it; an
// <Esc> with more keys after it, and other map prefixes, wait the full
// option value; escapetime=0 and notimeout wait for the next key. A
// showmatch flash lasts matchtime, and matchtime=0 until the next key.
func TestTermKeysWaits(t *testing.T) {
	eng, _ := setup(t, "alpha\nbeta\n", 80, 24)

	eng.Input(engine.KeyEvent{Key: engine.KeyEscape})
	if !eng.MapPending() {
		t.Fatal("the tcell frontend installs no terminal keys: a lone <Esc> is not held")
	}
	if got, want := mapWait(eng), 100*time.Millisecond-escDecodeDelay; got != want {
		t.Errorf("escapetime=1 lone <Esc>: wait %v, want %v", got, want)
	}
	eng.Input(engine.KeyEvent{Rune: '['})
	if got := mapWait(eng); got != 100*time.Millisecond {
		t.Errorf("escapetime=1 <Esc>[: wait %v, want 100ms", got)
	}
	eng.Input(engine.KeyEvent{Rune: 'A'}) // the up key
	if eng.MapPending() {
		t.Fatal("<Esc>[A still held")
	}

	for _, set := range []string{"set escapetime=0", "set notimeout"} {
		if err := eng.RunEx(set); err != nil {
			t.Fatal(err)
		}
		eng.Input(engine.KeyEvent{Key: engine.KeyEscape})
		if got := mapWait(eng); got != 0 {
			t.Errorf("%s: wait %v, want 0 (none)", set, got)
		}
		eng.Input(engine.TimeoutEvent{})
	}

	if err := eng.RunEx("set matchtime=7"); err != nil {
		t.Fatal(err)
	}
	if got := matchWait(eng); got != 700*time.Millisecond {
		t.Errorf("matchtime=7: wait %v, want 700ms", got)
	}
	if err := eng.RunEx("set matchtime=0"); err != nil {
		t.Fatal(err)
	}
	if got := matchWait(eng); got != 0 {
		t.Errorf("matchtime=0: wait %v, want 0 (until the next key)", got)
	}
}

// TestTermKeySeqsDecode checks that every terminal key sequence given to
// the engine is a key tcell itself decodes, to the same engine key.
func TestTermKeySeqsDecode(t *testing.T) {
	keys := termKeys()
	if len(keys) != len(termKeySeqs) {
		t.Fatalf("termKeys has %d entries, want %d", len(keys), len(termKeySeqs))
	}
	for seq, ev := range keys {
		if seq[0] != 0x1b {
			t.Errorf("%q does not begin with <Esc>", seq)
		}
		if ev.Key == engine.KeyNone {
			t.Errorf("%q is no special key: %+v", seq, ev)
		}
	}
}

// TestKeysTypedAhead: the frontend reports a key event still to be handled
// in the current batch, or a batch already queued (nvi KEYS_WAITING, D371).
func TestKeysTypedAhead(t *testing.T) {
	f := &Frontend{}
	if f.KeysTypedAhead() {
		t.Error("nothing read: keys typed ahead")
	}
	key := tc.NewEventKey(tc.KeyRune, 'x', tc.ModNone)
	f.batch, f.batchPos = []tc.Event{key, key}, 1
	if !f.KeysTypedAhead() {
		t.Error("a key left in the batch: not reported")
	}
	f.batchPos = 2
	if f.KeysTypedAhead() {
		t.Error("batch done: keys typed ahead")
	}
	f.batch, f.batchPos = []tc.Event{key, tc.NewEventResize(80, 24)}, 1
	if f.KeysTypedAhead() {
		t.Error("only a resize left: keys typed ahead")
	}
	ch := make(chan []tc.Event, 1)
	ch <- []tc.Event{key}
	f.events = ch
	if !f.KeysTypedAhead() {
		t.Error("a batch queued: not reported")
	}
}
