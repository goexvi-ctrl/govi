package tcell

import (
	"fmt"
	"strings"
	"testing"
)

// lrFixture is catalog D143's fixture: a 120-column line, "short", and a
// 200-column line.
func lrFixture() string {
	l1 := strings.Repeat("0123456789", 12)
	l3 := ""
	for i := 0; i < 20; i++ {
		l3 += fmt.Sprintf("%c123456789", 'a'+i)
	}
	return l1 + "\nshort\n" + l3 + "\n"
}

// D143: a leftright screen draws one row per line, shifted, in the terminal
// and in the GoVi.app grid alike, as nvi does on a 24x80 screen.
func TestLeftRightPaint(t *testing.T) {
	l1 := strings.Repeat("0123456789", 12)
	l3 := ""
	for i := 0; i < 20; i++ {
		l3 += fmt.Sprintf("%c123456789", 'a'+i)
	}
	cases := []struct {
		name string
		keys string
		rows []string // the first text rows, trailing blanks trimmed
		row3 string   // the first row past the end of the file
		cx   int
		cy   int
	}{
		// Shifted 48: no ~ past the end of the file (vs_line draws it only
		// on an unshifted row), and "short" is gone.
		{"dollar", ":set leftright\r$", []string{l1[48:], "", l3[48:128]}, "", 71, 0},
		{"unshifted", ":set leftright\r", []string{l1[:80], "short", l3[:80]}, "~", 0, 0},
		// The number is drawn only on an unshifted row.
		{"number", ":set leftright nu\r", []string{"      1 " + l1[:72], "      2 short", "      3 " + l3[:72]}, "~", 8, 0},
		{"number shifted", ":set leftright nu\r73|", []string{l1[16:96], "", l3[16:96]}, "", 56, 0},
		// With list a line that ends left of the shift shows just its $.
		{"list", ":set leftright list\r$jj", []string{"$", "$", l3[128:] + "$"}, "", 71, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			eng, fe, sim := setupMatch(t, lrFixture(), 80, 24)
			typeRunes(eng, c.keys)
			g := matchGrid(t, eng, fe, sim, 80, 24)
			rows := frameRows(fe)
			for i, want := range c.rows {
				if rows[i] != want {
					t.Errorf("row %d = %q, want %q", i, rows[i], want)
				}
			}
			if rows[3] != c.row3 {
				t.Errorf("row 3 = %q, want %q", rows[3], c.row3)
			}
			if g.CursorX != c.cx || g.CursorY != c.cy {
				t.Errorf("cursor (%d,%d), want (%d,%d)", g.CursorX, g.CursorY, c.cx, c.cy)
			}
		})
	}
}

// D143: the colon line of a leftright screen scrolls sideways on the bottom
// row instead of folding onto more rows; the text rows stay put.
func TestLeftRightColonPaint(t *testing.T) {
	eng, fe, sim := setupMatch(t, lrFixture(), 80, 24)
	typeRunes(eng, ":set leftright\r:"+strings.Repeat("abcdefghij", 10))
	g := matchGrid(t, eng, fe, sim, 80, 24)
	rows := frameRows(fe)
	if want := strings.Repeat("bcdefghija", 7)[:69]; rows[23] != want {
		t.Errorf("colon row = %q, want %q", rows[23], want)
	}
	if rows[1] != "short" {
		t.Errorf("row 1 = %q, want \"short\" (the screen did not scroll)", rows[1])
	}
	if g.CursorX != 69 || g.CursorY != 23 {
		t.Errorf("cursor (%d,%d), want (69,23)", g.CursorX, g.CursorY)
	}
}

// D143: split screens shift each on its own, drawn the same way by both
// frontends. :E opens a new screen (unshifted, as vs_split makes it) whose
// cursor at the end of the line shifts it 48, as in nvi; 0 there brings
// only that screen back.
func TestLeftRightSplitPaint(t *testing.T) {
	l1 := strings.Repeat("0123456789", 12)
	eng, fe, sim := setupMatch(t, lrFixture(), 80, 24)
	typeRunes(eng, ":set leftright\r$:E\r")
	matchGrid(t, eng, fe, sim, 80, 24)
	rows := frameRows(fe)
	if rows[0] != l1[48:] || rows[12] != l1[48:] {
		t.Errorf("rows 0 and 12 = %q, %q, want both shifted 48", rows[0], rows[12])
	}
	typeRunes(eng, "0")
	g := matchGrid(t, eng, fe, sim, 80, 24)
	rows = frameRows(fe)
	if rows[0] != l1[48:] || rows[12] != l1[:80] || rows[13] != "short" {
		t.Errorf("rows 0, 12, 13 = %q, %q, %q", rows[0], rows[12], rows[13])
	}
	if g.CursorX != 0 || g.CursorY != 12 {
		t.Errorf("cursor (%d,%d), want (0,12)", g.CursorX, g.CursorY)
	}
}
