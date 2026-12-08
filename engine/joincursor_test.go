package engine

import "testing"

// TestJoinCursorColumn covers D025: J leaves the cursor where nvi's ex_join
// (ex/ex_join.c) does -- on the first blank of the separator it added (the
// first of the two after '.', '?' or '!'), or on the last character before
// the joined text when it added none. Expected columns are nvi's, except an
// empty first line: nvi puts the cursor on the last character there (a
// possible nvi bug); govi keeps column 0.
func TestJoinCursorColumn(t *testing.T) {
	for _, c := range []struct {
		initial, keys string
		col           int
	}{
		{"a\n\n", "J", 0},
		{"a.\nb\n", "J", 2},
		{"a?\nb\n", "J", 2},
		{"a!\n  b\n", "J", 2},
		{"a\n  \n", "J", 1},
		{"Hello \nWorld\n", "J", 5},
		{"Hello\n)World\n", "J", 4},
		{"a.\nb.\nc\n", "3J", 6},
		{"a.\nb\nc.\n", "J.", 5},
		{"a\nb.\nc\nd\n", "J.", 4},
		{"\ncd\nef\n", "3J", 2},
		{"x.\n\n\n", "3J", 1},
		{"a.  \nb\n", "J", 3},
		{"The quick brown fox.\njumps over\nthe lazy dog!\n  Indented here\n\n)paren\nlast one.\nx\ny?\nz\n", "5J", 46},
		// nvi: column 1 (possible nvi bug, kept as govi's column 0).
		{"\ncd\n", "J", 0},
		{"\n\ncd\n", "3J", 0},
	} {
		e, _, _ := newTestEngine(t, c.initial)
		drive(e, c.keys)
		curAt(t, e, 1, c.col, c.keys+" on "+c.initial)
	}
}
