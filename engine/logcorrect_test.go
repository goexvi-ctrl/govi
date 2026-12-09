package engine

import "testing"

// TestUndoCursorLogCorrect covers D292: u of an insert command puts the
// cursor where nvi's LOG_CORRECT logged it (vi/v_itxt.c), not where the
// command was typed: o and O at column 0 of the line they were typed on,
// c at the start of its range, I at nonblank() (the last blank of an
// all-blank line, where I also inserts). Expected results are nvi's.
func TestUndoCursorLogCorrect(t *testing.T) {
	const fx = "alpha beta gamma\none two three\n"
	for _, c := range []struct {
		file, keys string
		line       int64
		col        int
	}{
		{fx, "wox\x1bu", 1, 0},
		{fx, "w3ox\x1bu", 1, 0},
		{fx, "jwOx\x1bu", 2, 0},
		{fx, "wwcbX\x1bu", 1, 6},
		{fx, "wwc0X\x1bu", 1, 0},
		{fx, "wwcwX\x1bu", 1, 11},
		{fx, "wwccX\x1bu", 1, 0},
		{fx, "wwAX\x1bu", 1, 15},
		{fx, "wwiX\x1bu", 1, 11},
		{fx, "wox\x1bu.u", 2, 0},
		{"   \nx y\n", "IX\x1bu", 1, 2},
		{"   \nx y\n", "lIX\x1bu", 1, 2},
		{"\t\t\nx y\n", "IX\x1bu", 1, 1},
		{"  alpha beta\nx y\n", "wIX\x1bu", 1, 2},
	} {
		e, _, _ := newTestEngine(t, c.file)
		drive(e, c.keys)
		curAt(t, e, c.line, c.col, c.keys)
	}
	// I on an all-blank line inserts before its last blank.
	e, _, _ := newTestEngine(t, "   \nx y\n")
	drive(e, "IX\x1b")
	if got := bufText(e); got != "  X \nx y" {
		t.Errorf("IX on an all-blank line: %q", got)
	}
}
