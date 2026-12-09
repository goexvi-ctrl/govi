package grid_test

import (
	"strings"
	"testing"

	"govi/frontend/grid"
)

// spacesAt reports the runes of row y, keeping trailing spaces so a cut tab
// is visible. A blank cell is a space.
func spacesAt(g *grid.Grid, y int) string {
	out := make([]rune, g.Cols)
	for x := 0; x < g.Cols; x++ {
		r := g.At(x, y).Rune
		if r == 0 {
			r = ' '
		}
		out[x] = r
	}
	return string(out)
}

// TestColonTabSecondRow: a tab on the second row of a 60-column colon line
// stops from that row. ':' + 81 a's, then ^V Tab, lands the cursor at
// column 24. D463.
func TestColonTabSecondRow(t *testing.T) {
	keys := ":" + strings.Repeat("a", 81) + "\x16\t"
	g := openFold(t, "hello\n", 8, 60, keys)
	if got := spacesAt(&g, 6); got != ":"+strings.Repeat("a", 59) {
		t.Errorf("row 6 = %q", got)
	}
	want7 := strings.Repeat("a", 22) + "  "
	if got := spacesAt(&g, 7); !strings.HasPrefix(got, want7) {
		t.Errorf("row 7 = %q, want prefix %q", got, want7)
	}
	if g.CursorY != 7 || g.CursorX != 24 {
		t.Errorf("cursor = (%d,%d), want (24,7)", g.CursorX, g.CursorY)
	}
}

// TestColonTabCutAtMargin: a tab that reaches the right margin is cut, and
// the next character starts at column 0 of the next row. D424.
func TestColonTabCutAtMargin(t *testing.T) {
	g := openFold(t, "hello\n", 8, 80, ":set ts=50\r:\t\tab")
	if got := row(&g, 6); got != ":" {
		t.Errorf("row 6 = %q, want :", got)
	}
	if got := row(&g, 7); got != "ab" {
		t.Errorf("row 7 = %q, want ab", got)
	}
	if g.CursorY != 7 || g.CursorX != 2 {
		t.Errorf("cursor = (%d,%d), want (2,7)", g.CursorX, g.CursorY)
	}

	// ts=100 is wider than 80 columns: one tab, then ab, still at column 0.
	g = openFold(t, "hello\n", 8, 80, ":set ts=100\r:\tab")
	if got := row(&g, 7); got != "ab" || g.CursorX != 2 || g.CursorY != 7 {
		t.Errorf("ts=100 row 7 = %q cursor (%d,%d)", got, g.CursorX, g.CursorY)
	}

	// Three tabs at ts=100 on 220 columns. The third is cut.
	g = openFold(t, "hello\n", 6, 220, ":set ts=100\r:\t\t\tab")
	if got := row(&g, 4); got != ":" {
		t.Errorf("row 4 = %q, want :", got)
	}
	if got := row(&g, 5); got != "ab" || g.CursorX != 2 || g.CursorY != 5 {
		t.Errorf("220 row 5 = %q cursor (%d,%d)", got, g.CursorX, g.CursorY)
	}
}

// TestColonTabMidSecondRow: the tab is not at the margin. Its width is the
// stop on that row, and the following character is drawn after it.
func TestColonTabMidSecondRow(t *testing.T) {
	keys := ":" + strings.Repeat("b", 70) + "\x16\tx"
	g := openFold(t, "hello\n", 8, 60, keys)
	want := strings.Repeat("b", 11) + "     x"
	if got := row(&g, 7); got != want {
		t.Errorf("row 7 = %q, want %q", got, want)
	}
	if g.CursorY != 7 || g.CursorX != 17 {
		t.Errorf("cursor = (%d,%d), want (17,7)", g.CursorX, g.CursorY)
	}
}

// TestExPromptTabSecondRow: the painted ex prompt (Q) folds a tab from the
// row, the same way the vi colon line does. The block grows downward.
func TestExPromptTabSecondRow(t *testing.T) {
	keys := "Q" + strings.Repeat("a", 81) + "\x16\t"
	g := openFold(t, "hello\n", 10, 60, keys)
	if got := spacesAt(&g, 0); got != ":"+strings.Repeat("a", 59) {
		t.Errorf("row 0 = %q", got)
	}
	want1 := strings.Repeat("a", 22) + "  "
	if got := spacesAt(&g, 1); !strings.HasPrefix(got, want1) {
		t.Errorf("row 1 = %q, want prefix %q", got, want1)
	}
	if g.CursorY != 1 || g.CursorX != 24 {
		t.Errorf("cursor = (%d,%d), want (24,1)", g.CursorX, g.CursorY)
	}
}
