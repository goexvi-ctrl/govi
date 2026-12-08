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
