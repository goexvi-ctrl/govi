package engine

import "testing"

// TestExNonblankAllBlankLineD066: an ex command that moves to the first
// nonblank of its line goes to the last blank when the line holds only blanks
// (nvi's nonblank(), common/util.c). Columns checked against nvi.
func TestExNonblankAllBlankLineD066(t *testing.T) {
	const text = "  one\n     \n  two\nsix\nabcdefghi\n"
	for _, c := range []struct {
		cmd  string
		line int64
		col  int
	}{
		{"3r !printf '   \\n'", 4, 2},
		{"2!cat", 2, 4},
		{"2s/$/ /", 2, 5},
		{"g/^ *$/s/$/ /", 2, 5},
		{"2", 2, 4},
		{"2ya|3pu", 4, 4},
		{"1ya|3pu", 4, 2},
		{"1ya|g/six/pu", 5, 2},
	} {
		e, _, _ := newTestEngine(t, text)
		mustEx(t, e, c.cmd)
		curAt(t, e, c.line, c.col, ":"+c.cmd)
	}
}
