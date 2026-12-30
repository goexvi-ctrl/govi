package tcell

import (
	"strings"
	"testing"

	"govi/engine"
)

// TestFrontendDrawsTopSub: j$ on a line taller than the screen shows the
// line's last rows, the screen starting inside the line (nvi HMAP->soff), and
// the cursor on a text row (catalog D216).
func TestFrontendDrawsTopSub(t *testing.T) {
	abc := strings.Repeat("abcdefghi ", 20)
	eng, sim := setup(t, "1\n"+abc+"\n3\n", 20, 5)
	eng.Input(engine.KeyEvent{Rune: 'j'})
	eng.Input(engine.KeyEvent{Rune: '$'})
	rows := rowsOf(t, sim)
	for y := 0; y < 4; y++ {
		if rows[y] != "abcdefghi abcdefghi" {
			t.Errorf("row %d = %q", y, rows[y])
		}
	}
	x, y, vis := sim.GetCursor()
	if !vis || x != 19 || y != 3 {
		t.Errorf("cursor (%d,%d) vis=%v, want (19,3)", x, y, vis)
	}
}

// TestFrontendInputRow: text typed up to the right margin has a blank row
// under it for the cursor, which goes at <Esc> (catalog D538).
func TestFrontendInputRow(t *testing.T) {
	a20 := strings.Repeat("a", 20)
	eng, sim := setup(t, "abc\nghi\n", 20, 6)
	check := func(when string, want []string, cx, cy int) {
		t.Helper()
		rows := rowsOf(t, sim)
		for y, w := range want {
			if rows[y] != w {
				t.Errorf("%s: row %d = %q, want %q", when, y, rows[y], w)
			}
		}
		if x, y, vis := sim.GetCursor(); !vis || x != cx || y != cy {
			t.Errorf("%s: cursor (%d,%d) vis=%v, want (%d,%d)", when, x, y, vis, cx, cy)
		}
	}
	for _, r := range "o" + a20 {
		eng.Input(engine.KeyEvent{Rune: r})
	}
	check("typed", []string{"abc", a20, "", "ghi", "~"}, 0, 2)
	eng.Input(engine.KeyEvent{Key: engine.KeyEscape})
	eng.Input(engine.TimeoutEvent{}) // it is not the start of an arrow key
	check("after <Esc>", []string{"abc", a20, "ghi", "~", "~"}, 19, 1)
}
