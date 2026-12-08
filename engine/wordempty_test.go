package engine

import "testing"

// TestWordSkipsEmptyLines covers D261: the w and W commands never stop on an
// empty line (nvi vi/v_word.c fword eats empty lines with cs_fblank), except
// that an empty last line is where the motion ends. Operator targets from an
// empty line (D003) are unchanged. Expected positions are nvi's.
func TestWordSkipsEmptyLines(t *testing.T) {
	const f1 = "alpha beta, gamma.delta\n\tTabbed (paren [br] {cb}) x\n\n  indented  word   \nfoo.  Bar baz?  Quux! end\n\n   \nlast)  line  ((unm\nx\n"
	for _, c := range []struct {
		initial, keys string
		line          int64
		col           int
	}{
		{"abc\n\nx\n", "w", 3, 0},
		{"abc\n\nx\n", "W", 3, 0},
		{"abc\n\n\nx\n", "w", 4, 0},
		{"abc\n   \nx\n", "w", 3, 0},
		{"abc\n\n", "w", 2, 0},
		{"abc\n\n\n", "w", 3, 0},
		{"a b\n\nx y\n", "3w", 3, 2},
		{"\n\nx\n", "w", 3, 0},
		{"abc\n\nx\n", "jw", 3, 0},
		{"abc.\n\n ,x\n", "ww", 3, 1},
		{f1, "20w", 5, 6},
		{f1, "10W", 5, 0},
		{f1, "6Gw", 8, 0},
	} {
		e, _, _ := newTestEngine(t, c.initial)
		drive(e, c.keys)
		curAt(t, e, c.line, c.col, c.keys+" on "+c.initial)
	}
	// dw from an empty line still removes just the line break (D003).
	viCase(t, "dw from empty", "abc\n\nx\ny\n", "jdw", "abc\nx\ny")
}
