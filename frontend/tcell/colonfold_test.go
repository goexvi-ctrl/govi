package tcell

import (
	"strings"
	"testing"

	"govi/engine"
	"govi/frontend/grid"
)

// TestFrontendColonTabSecondRow: the terminal colon line matches nvi on a
// tab typed on the second row (D463), and the grid lays that same view out
// the same way.
func TestFrontendColonTabSecondRow(t *testing.T) {
	eng, sim := setup(t, "hello\n", 60, 8)
	typeRunes(eng, ":"+strings.Repeat("a", 81)+"\x16\t")
	rows := rowsOf(t, sim)
	if rows[6] != ":"+strings.Repeat("a", 59) {
		t.Errorf("row 6 = %q", rows[6])
	}
	if rows[7] != strings.Repeat("a", 22) {
		t.Errorf("row 7 = %q", rows[7])
	}
	x, y, _ := sim.GetCursor()
	if x != 24 || y != 7 {
		t.Errorf("cursor = (%d,%d), want (24,7)", x, y)
	}

	var g grid.Grid
	eng.WithView(func(v engine.View) {
		g = grid.Compose(v, 8, 60)
	})
	gRows := gridRowsOf(g)
	for row := 0; row < 8; row++ {
		if gRows[row] != rows[row] {
			t.Errorf("grid row %d = %q, tcell %q", row, gRows[row], rows[row])
		}
	}
	if g.CursorX != x || g.CursorY != y {
		t.Errorf("grid cursor = (%d,%d), tcell (%d,%d)", g.CursorX, g.CursorY, x, y)
	}
}

// TestFrontendColonTabCutAtMargin: :set ts=50, two tabs, then ab. ab is at
// column 0 of the next row (D424). A tabstop wider than the screen is cut
// the same way, and a billion-column tabstop returns at once.
func TestFrontendColonTabCutAtMargin(t *testing.T) {
	eng, sim := setup(t, "hello\n", 80, 8)
	typeRunes(eng, ":set ts=50\r:\t\tab")
	rows := rowsOf(t, sim)
	if rows[6] != ":" || rows[7] != "ab" {
		t.Fatalf("rows = %q / %q", rows[6], rows[7])
	}
	x, y, _ := sim.GetCursor()
	if x != 2 || y != 7 {
		t.Fatalf("cursor = (%d,%d), want (2,7)", x, y)
	}

	eng, sim = setup(t, "hello\n", 80, 8)
	typeRunes(eng, ":set ts=100\r:\tab")
	rows = rowsOf(t, sim)
	x, y, _ = sim.GetCursor()
	if rows[7] != "ab" || x != 2 || y != 7 {
		t.Fatalf("ts=100 row %q cursor (%d,%d)", rows[7], x, y)
	}

	eng, sim = setup(t, "hello\n", 220, 6)
	typeRunes(eng, ":set ts=100\r:\t\t\tab")
	rows = rowsOf(t, sim)
	x, y, _ = sim.GetCursor()
	if rows[4] != ":" || rows[5] != "ab" || x != 2 || y != 5 {
		t.Fatalf("220 rows %q / %q cursor (%d,%d)", rows[4], rows[5], x, y)
	}

	eng, sim = setup(t, "hello\n", 40, 8)
	typeRunes(eng, ":set ts=1000000000\r:\tX")
	rows = rowsOf(t, sim)
	x, y, _ = sim.GetCursor()
	if rows[6] != ":" || rows[7] != "X" || x != 1 || y != 7 {
		t.Fatalf("huge rows %q / %q cursor (%d,%d)", rows[6], rows[7], x, y)
	}
}

// TestFrontendExPromptTabSecondRow: the painted ex prompt wraps a second-row
// tab onto the bottom rows. The on-terminal Q REPL is the tty, not this path.
func TestFrontendExPromptTabSecondRow(t *testing.T) {
	eng, sim := setup(t, "hello\n", 60, 10)
	typeRunes(eng, "Q"+strings.Repeat("a", 81)+"\x16\t")
	rows := rowsOf(t, sim)
	if rows[8] != ":"+strings.Repeat("a", 59) {
		t.Errorf("row 8 = %q", rows[8])
	}
	if rows[9] != strings.Repeat("a", 22) {
		t.Errorf("row 9 = %q", rows[9])
	}
	x, y, _ := sim.GetCursor()
	if x != 24 || y != 9 {
		t.Errorf("cursor = (%d,%d), want (24,9)", x, y)
	}
}
