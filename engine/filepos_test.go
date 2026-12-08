package engine

import (
	"os"
	"testing"
)

// TestAlternateFileCursor covers D041: a file edited again (^^, :e #, :prev,
// :e!) returns to the cursor position it was left at, as nvi's FREF
// lno/cno do (common/exf.c file_end saves them, file_cinit restores them).
// A line that is gone gives line 1, column 0; a column past the end of the
// line gives the first nonblank. Expected positions are nvi's.
func TestAlternateFileCursor(t *testing.T) {
	five := "alpha one\nbeta two\ngamma three\ndelta four\nepsilon five\n"
	setup := func() (*Engine, string, string) {
		e, _, a := newTestEngine(t, five)
		b := writeTemp(t, t.TempDir(), "b.txt", "bee one\nbee two\n")
		return e, a, b
	}
	ctrlCaret := KeyEvent{Rune: '^', Mods: ModCtrl}

	e, a, b := setup()
	_ = a
	drive(e, "jjl")
	typeColon(e, "e "+b)
	curAt(t, e, 1, 0, "fresh b")
	drive(e, "j") // the sticky column is the new file's (file_cinit rcm)
	curAt(t, e, 2, 0, "j in b")
	drive(e, "k")
	e.Input(ctrlCaret)
	curAt(t, e, 3, 1, "^^ back to a")

	e, _, b = setup()
	drive(e, "jjll")
	typeColon(e, "e "+b)
	drive(e, "j$")
	typeColon(e, "e #")
	curAt(t, e, 3, 2, ":e # back to a")
	e.Input(ctrlCaret)
	curAt(t, e, 2, 6, "^^ back to b")

	// :e! re-reads the file and keeps the position.
	e, _, _ = setup()
	drive(e, "jjllx")
	typeColon(e, "e!")
	curAt(t, e, 3, 2, ":e!")

	// The remembered line no longer exists: line 1, column 0.
	e, a, b = setup()
	drive(e, "4Gw")
	typeColon(e, "e "+b)
	if err := os.WriteFile(a, []byte("  x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.Input(ctrlCaret)
	curAt(t, e, 1, 0, "line gone")

	// The remembered column is past the end of the line: first nonblank.
	e, a, b = setup()
	drive(e, "jj$")
	typeColon(e, "e "+b)
	if err := os.WriteFile(a, []byte("a\n  b\n  c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.Input(ctrlCaret)
	curAt(t, e, 3, 2, "column gone")

	// The argument list: :n then :prev.
	e, a, b = setup()
	e.scr.argv = []string{a, b}
	drive(e, "jjl")
	typeColon(e, "n")
	drive(e, "j")
	typeColon(e, "prev")
	curAt(t, e, 3, 1, ":prev")
	typeColon(e, "n")
	curAt(t, e, 2, 0, ":n")
}
