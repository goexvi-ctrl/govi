package engine

import "testing"

// TestSetExSize: a batch session's options follow nvi's opts_init for the
// size the host found (D305): window is lines - 1 and scroll (lines - 1) / 2,
// each at least 1, and ex output is formatted for the columns.
func TestSetExSize(t *testing.T) {
	cases := []struct{ lines, cols, scroll, window int }{
		{24, 80, 11, 23},
		{10, 40, 4, 9},
		{3, 9, 1, 2},
		{2, 80, 1, 1},
		{1, 20, 1, 1},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, "abc\n")
		e.SetExSize(c.lines, c.cols)
		o := e.scr.opts
		if o.Int("lines") != c.lines || o.Int("columns") != c.cols ||
			o.Int("scroll") != c.scroll || o.Int("window") != c.window {
			t.Errorf("SetExSize(%d, %d): lines=%d columns=%d scroll=%d window=%d, want scroll=%d window=%d",
				c.lines, c.cols, o.Int("lines"), o.Int("columns"), o.Int("scroll"), o.Int("window"),
				c.scroll, c.window)
		}
		if got := e.exCols(); got != c.cols {
			t.Errorf("SetExSize(%d, %d): exCols = %d", c.lines, c.cols, got)
		}
	}
}
