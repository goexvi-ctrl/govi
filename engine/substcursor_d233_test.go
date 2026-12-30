package engine

import "testing"

// TestSubstCursorD233: after a :s the cursor stays when the last change is at
// its column, else it goes to the first nonblank. The column is the real one;
// nvi's leaves out the part of the line before the last search.
func TestSubstCursorD233(t *testing.T) {
	for _, c := range []struct {
		text, keys, line string
		col              int
	}{
		{"a.a..\n", "0l:s/a/b/g\r", "b.b..", 0},    // nvi: 1
		{" abc\n", "0l:s/[ a]/#/g\r", "##bc", 1},   // nvi: 0
		{"  a a\n", "$:s/a/b/g\r", "  b b", 4},     // the last change
		{"  a a x\n", "$:s/a/b/g\r", "  b b x", 2}, // not there: the nonblank
		{"one two one\n", "w:s/one/X/g\r", "X two X", 0},
	} {
		e, _, _ := newTestEngine(t, c.text)
		drive(e, c.keys)
		if got := bufLine(e, 1); got != c.line || e.scr.cursor.Col != c.col {
			t.Errorf("%q %q: %q column %d, want %q column %d", c.text, c.keys, got, e.scr.cursor.Col, c.line, c.col)
		}
	}
}
