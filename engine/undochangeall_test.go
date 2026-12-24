package engine

import (
	"os"
	"testing"
)

// Undo of a change of all the file's lines gives the file back exactly, as in
// nvi. It used to leave an extra empty line, which :w wrote (S4 of the
// 2026-12-24 stress test).
func TestUndoChangeOfWholeFile(t *testing.T) {
	for _, c := range []struct {
		initial, keys string
		redone        string // after u again
	}{
		{"one\n", "ccx\x1b", "x"},
		{"one\n", "Sx\x1b", "x"},
		{"one\n", "cc\x1b", ""},
		{"  one\n", ":set ai\rccx\x1b", "  x"},
		{"one\n", "ccx\ry\x1b", "x\ny"},
		{"one\ntwo\n", "cGx\x1b", "x"},
		{"one\ntwo\n", "cjx\x1b", "x"},
		{"one\ntwo\n", "2Sx\x1b", "x"},
		{"one\ntwo\n", "Gckx\x1b", "x"},
		{"one\n", "ccx\x1b.", "x"},
	} {
		e, _, path := newTestEngine(t, c.initial)
		drive(e, c.keys)
		if c.keys[len(c.keys)-1] == '.' {
			drive(e, "u.") // both changes
		} else {
			drive(e, "u")
		}
		if got := bufText(e) + "\n"; got != c.initial {
			t.Errorf("%q u: buffer %q, want %q", c.keys, got, c.initial)
		}
		if err := e.exExecute("w!"); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(path); string(b) != c.initial {
			t.Errorf("%q u: :w wrote %q, want %q", c.keys, b, c.initial)
		}
		if c.keys[len(c.keys)-1] == '.' {
			continue
		}
		drive(e, "u")
		if got := bufText(e); got != c.redone {
			t.Errorf("%q uu: buffer %q, want %q", c.keys, got, c.redone)
		}
	}
}

// U after cc restores the line in a one-line file too, as it does in a longer
// one (D010, kept: nvi empties it).
func TestLineUndoChangeOfWholeFile(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	drive(e, "ccx\x1bU")
	if got := bufText(e); got != "one" {
		t.Errorf("ccx<Esc>U: buffer %q, want %q", got, "one")
	}
}
