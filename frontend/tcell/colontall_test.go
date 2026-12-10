package tcell

import (
	"strings"
	"testing"

	"govi/engine"
)

// D467: a colon line taller than the screen keeps scrolling, as nvi's does:
// the cursor stays on the bottom row just past the text and the start of the
// line goes off the top. The rows stay when the line gets shorter, until the
// cursor's row would be above the top; it is then the top row. Checked
// against the nvi oracle on a 6x20 screen (nvi also leaves the erased text
// drawn, D105, which govi does not).
func TestFrontendColonTallerThanScreen(t *testing.T) {
	eng, sim := setup(t, "l1\nl2\nl3\n", 20, 6)
	b20 := strings.Repeat("b", 20)
	check := func(step string, want []string, cx, cy int) {
		t.Helper()
		rows := rowsOf(t, sim)
		for y := range want {
			if rows[y] != want[y] {
				t.Errorf("%s: row %d = %q, want %q", step, y, rows[y], want[y])
			}
		}
		if x, y, _ := sim.GetCursor(); x != cx || y != cy {
			t.Errorf("%s: cursor (%d,%d), want (%d,%d)", step, x, y, cx, cy)
		}
	}
	bs := func(n int) {
		for i := 0; i < n; i++ {
			eng.Input(engine.KeyEvent{Key: engine.KeyBackspace})
		}
	}

	typeRunes(eng, ":"+strings.Repeat("b", 130))
	check("130 b", []string{b20, b20, b20, b20, b20, strings.Repeat("b", 11)}, 11, 5)
	bs(12)
	check("12 erased", []string{b20, b20, b20, b20, strings.Repeat("b", 19), ""}, 19, 4)
	bs(90)
	check("102 erased", []string{strings.Repeat("b", 9), "", "", "", "", ""}, 9, 0)
	eng.Input(engine.KeyEvent{Rune: 'u', Mods: engine.ModCtrl})
	check("^U", []string{":", "", "", "", "", ""}, 1, 0)
	typeRunes(eng, "xy")
	check("xy", []string{":xy"}, 3, 0)

	// A line that fills its last row exactly: the cursor is at the start
	// of the next row, the bottom one.
	eng, sim = setup(t, "l1\n", 20, 6)
	typeRunes(eng, ":"+strings.Repeat("a", 19)+strings.Repeat("b", 20)+strings.Repeat("c", 20)+
		strings.Repeat("d", 20)+strings.Repeat("e", 20)+strings.Repeat("f", 20))
	check("exact", []string{b20, strings.Repeat("c", 20), strings.Repeat("d", 20),
		strings.Repeat("e", 20), strings.Repeat("f", 20), ""}, 0, 5)
}

// D467: the grid draws the tail of a colon line taller than the window as
// the terminal does.
func TestGridColonTallerMatchesTcell(t *testing.T) {
	eng, fe, sim := setupMatch(t, "x\n", 20, 6)
	typeRunes(eng, ":"+strings.Repeat("b", 130))
	g := matchGrid(t, eng, fe, sim, 20, 6)
	if g.CursorX != 11 || g.CursorY != 5 {
		t.Fatalf("cursor (%d,%d), want (11,5)", g.CursorX, g.CursorY)
	}
	eng, fe, sim = setupMatch(t, "x\n", 20, 6)
	typeRunes(eng, ":s/"+strings.Repeat("\u65e5", 70))
	matchGrid(t, eng, fe, sim, 20, 6)
}
