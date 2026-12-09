package engine

import (
	"math"
	"testing"
)

// G-5: a <tab> wider than 127 columns overflowed the old int8 widths and
// was drawn as no columns at all.  nvi does not limit tabstop (options.c:
// tabstop is OPT_NUM, OPT_NOZERO only), so on a 220-column screen
// ":set ts=200" puts "hello" after "\thello" at column 200, as nvi does.
func TestWideTabWidth(t *testing.T) {
	e, _, _ := newTestEngine(t, "\thello\n")
	e.Resize(10, 220)
	drive(e, ":set ts=200\r")
	drive(e, "ll")
	v := view{e.scr}
	dl := v.Line(1)
	if dl.Widths[0] != 200 {
		t.Fatalf("tab width = %d, want 200", dl.Widths[0])
	}
	if got := DisplayLineWidth(dl); got != 205 {
		t.Fatalf("line width = %d, want 205", got)
	}
	cells := DisplayCells(dl)
	if len(cells) != 205 || cells[200].Rune != 'h' {
		t.Fatalf("cells: %d, cell 200 = %q", len(cells), cells[200].Rune)
	}
	if got := e.scr.displayCursorColOf(1, e.scr.cursor.Col); got != 202 {
		t.Fatalf("cursor column = %d, want 202 (col %d)", got, e.scr.cursor.Col)
	}

	// Folded, a tab is cut at the right margin: ts=300 on 220 columns
	// fills the first row and "hello" starts the second (nvi TAB_RESET).
	drive(e, ":set ts=300\r")
	dl = v.Line(1)
	if dl.Widths[0] != 220 || e.scr.screenLines(1) != 2 {
		t.Fatalf("ts=300: tab width %d, rows %d; want 220, 2", dl.Widths[0], e.scr.screenLines(1))
	}

	// Unfolded (the wrapmargin column count), the tab is the whole tabstop.
	if w := makeDisplayLine([]rune("\tx"), 100000, false).Widths; w[0] != 100000 || w[1] != 1 {
		t.Fatalf("unfolded ts=100000: widths %v", w)
	}
	if w := makeDisplayLine([]rune("\t"), math.MaxInt, false).Widths; w[0] != math.MaxInt32 {
		t.Fatalf("unfolded ts=MaxInt: width %d, want MaxInt32", w[0])
	}
}
