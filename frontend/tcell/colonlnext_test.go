package tcell

import (
	"strings"
	"testing"

	"govi/engine"
	"govi/frontend/grid"
)

// TestFrontendColonLiteralNextCursor (D487): a pending ^V on the : / ? !
// prompts and on the ex input line of an a/i/c from vi shows a '^' with the
// cursor on it, as nvi's v_txt.c does, also when the '^' is in the last
// column, starts a new row, or is on a leftright line. The grid lays the
// same view out the same way. Checked against the nvi oracle in goterm.
func TestFrontendColonLiteralNextCursor(t *testing.T) {
	digits := "0123456789012345678901234567890123456789012345"
	cases := []struct {
		name, keys string
		rows       map[int]string // screen rows that must match
		x, y       int
	}{
		{"colon", ":ab\x16", map[int]string{9: ":ab^"}, 3, 9},
		{"search", "/ab\x16", map[int]string{9: "/ab^"}, 3, 9},
		{"backsearch", "?ab\x16", map[int]string{9: "?ab^"}, 3, 9},
		{"bang", "!!ab\x16", map[int]string{9: "!ab^"}, 3, 9},
		{"quoted", ":ab\x16x", map[int]string{9: ":abx"}, 4, 9},
		{"ctrl-v ctrl-v", ":ab\x16\x16", map[int]string{9: ":ab^V"}, 5, 9},
		{"last column", ":" + digits[:38] + "\x16", map[int]string{9: ":" + digits[:38] + "^"}, 39, 9},
		{"new row", ":" + digits[:39] + "\x16", map[int]string{8: ":" + digits[:39], 9: "^"}, 0, 9},
		{"ex input", ":a\rab\x16", map[int]string{9: "ab^"}, 2, 9},
	}
	for _, c := range cases {
		eng, sim := setup(t, "a\nb\nc\n", 40, 10)
		typeRunes(eng, c.keys)
		rows := rowsOf(t, sim)
		for r, want := range c.rows {
			if rows[r] != want {
				t.Errorf("%s: row %d = %q, want %q", c.name, r, rows[r], want)
			}
		}
		x, y, _ := sim.GetCursor()
		if x != c.x || y != c.y {
			t.Errorf("%s: cursor = (%d,%d), want (%d,%d)", c.name, x, y, c.x, c.y)
		}
		var g grid.Grid
		eng.WithView(func(v engine.View) {
			g = grid.Compose(v, 10, 40)
		})
		gRows := gridRowsOf(g)
		for r := range c.rows {
			if gRows[r] != rows[r] {
				t.Errorf("%s: grid row %d = %q, tcell %q", c.name, r, gRows[r], rows[r])
			}
		}
		if g.CursorX != x || g.CursorY != y {
			t.Errorf("%s: grid cursor = (%d,%d), tcell (%d,%d)", c.name, g.CursorX, g.CursorY, x, y)
		}
	}

	// A leftright colon line is shifted as before; the cursor is on the '^'.
	eng, sim := setup(t, "a\nb\nc\n", 40, 10)
	typeRunes(eng, ":set leftright\r:"+digits+"\x16")
	rows := rowsOf(t, sim)
	if want := digits[15:] + "^"; strings.TrimRight(rows[9], " ") != want {
		t.Errorf("leftright: row 9 = %q, want %q", rows[9], want)
	}
	if x, y, _ := sim.GetCursor(); x != 31 || y != 9 {
		t.Errorf("leftright: cursor = (%d,%d), want (31,9)", x, y)
	}
}
