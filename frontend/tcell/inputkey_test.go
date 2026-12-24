package tcell

import (
	"strings"
	"testing"

	"govi/engine"
)

// TestInputKeySplitsMergedControl reproduces the scripted-input stream
// ":set cedit=<^V><esc><cr>" arriving in one read: tcell merges "<esc><cr>"
// into Alt+Ctrl+M (input.go inpStateEsc turns a control byte into letter+Ctrl),
// and inputKey must resolve it to a plain Escape followed by Enter -- the
// events the bytes would have produced alone. Before the fix the remainder
// arrived as Ctrl+M, which the colon editor appended as a literal ^M, leaving
// the command line open and swallowing the following command.
func TestInputKeySplitsMergedControl(t *testing.T) {
	eng, sim := setup(t, "one\ntwo\n", 80, 24)
	fe, err := NewWithScreen(sim)
	if err != nil {
		t.Fatal(err)
	}
	fe.Attach(eng)

	feed := func(evs ...engine.Event) {
		for _, ev := range evs {
			fe.inputKey(ev)
		}
	}
	// Type :set cedit= then ^V, then the merged Alt+Ctrl+M for "<esc><cr>".
	feed(engine.KeyEvent{Rune: ':'})
	for _, r := range "set cedit=" {
		feed(engine.KeyEvent{Rune: r})
	}
	feed(engine.KeyEvent{Rune: 'v', Mods: engine.ModCtrl})
	feed(engine.KeyEvent{Rune: 'm', Mods: engine.ModCtrl | engine.ModAlt})

	// The option took effect iff the cedit trigger now opens the history
	// window: a split appears, putting the parent's status line mid-screen.
	feed(engine.KeyEvent{Rune: ':'})
	feed(engine.KeyEvent{Key: engine.KeyEscape})
	// A lone <esc> may begin a terminal key sequence: it waits escapetime,
	// and the run loop's timer then sends the timeout (D373).
	if !eng.MapPending() {
		t.Fatal("a lone <esc> should wait for a possible key sequence")
	}
	eng.Input(engine.TimeoutEvent{})
	rows := rowsOf(t, sim)
	joined := strings.Join(rows[:len(rows)-1], "\n")
	if !strings.Contains(joined, "unmodified: line 1") {
		t.Fatalf("no comedit split after merged <esc><cr>; screen:\n%s", strings.Join(rows, "\n"))
	}
}

// An <Esc> merged with one of the control keys past ^Z is that key again:
// tcell's merge (r += 0x60) turns ^^ into '~' with Ctrl, which is no command.
func TestInputKeySplitsMergedControlPunct(t *testing.T) {
	for r, want := range map[rune]string{
		'~': "No previous file to edit", // ^^
		'}': "tag not found",            // ^]
	} {
		eng, sim := setup(t, "one\n", 80, 24)
		fe, err := NewWithScreen(sim)
		if err != nil {
			t.Fatal(err)
		}
		fe.Attach(eng)
		eng.Input(engine.KeyEvent{Rune: 'i'})
		fe.inputKey(engine.KeyEvent{Rune: r, Mods: engine.ModCtrl | engine.ModAlt})
		msg := ""
		eng.WithView(func(v engine.View) { msg, _ = v.Message() })
		if !strings.Contains(msg, want) {
			t.Errorf("i<Esc> with %q: message %q, want %q", r, msg, want)
		}
	}
}
