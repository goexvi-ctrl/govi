package engine

import (
	"slices"
	"testing"
)

func TestCombiningMarkWidth(t *testing.T) {
	if got := runeWidth('\u0301', 0, 8, false); got != 0 {
		t.Errorf("runeWidth(U+0301) = %d, want 0", got)
	}
	if got := GlyphWidth('\u0301'); got != 0 {
		t.Errorf("GlyphWidth(U+0301) = %d, want 0", got)
	}
	if got := GlyphWidth('\u20dd'); got != 0 { // enclosing circle
		t.Errorf("GlyphWidth(U+20DD) = %d, want 0", got)
	}
	if got := GlyphWidth('é'); got != 1 {
		t.Errorf("GlyphWidth(U+00E9) = %d, want 1", got)
	}
	dl := makeDisplayLine([]rune("e\u0301x"), 8, false)
	if got := DisplayLineWidth(dl); got != 2 {
		t.Fatalf("display width = %d, want 2", got)
	}
	cells := DisplayCells(dl)
	if len(cells) != 2 {
		t.Fatalf("len(cells) = %d, want 2", len(cells))
	}
	if cells[0].Rune != 'e' || !slices.Equal(cells[0].Comb, []rune{'\u0301'}) {
		t.Fatalf("cell 0 = %+v, want e + U+0301", cells[0])
	}
	if cells[1].Rune != 'x' || cells[1].Comb != nil {
		t.Fatalf("cell 1 = %+v, want x", cells[1])
	}
	// A mark with no base yet draws on the following character.
	lead := DisplayCells(makeDisplayLine([]rune("\u0301e"), 8, false))
	if len(lead) != 1 || lead[0].Rune != 'e' || !slices.Equal(lead[0].Comb, []rune{'\u0301'}) {
		t.Fatalf("leading mark cells = %+v", lead)
	}
	// A wide character keeps its continuation cell; the mark stays on the glyph.
	wide := DisplayCells(makeDisplayLine([]rune("日\u0301"), 8, false))
	if len(wide) != 2 || wide[0].Rune != '日' || !slices.Equal(wide[0].Comb, []rune{'\u0301'}) || wide[1].Rune != 0 {
		t.Fatalf("wide+mark cells = %+v", wide)
	}
}

// D464: l, h, $ and | do not stop on a combining mark. x deletes the mark
// with the character it is drawn on.
func TestCombiningMarkMotions(t *testing.T) {
	e, _, _ := newTestEngine(t, "e\u0301x\n")
	if e.cursor().Col != 0 {
		t.Fatalf("start col %d", e.cursor().Col)
	}
	drive(e, "l")
	if got := e.cursor().Col; got != 2 {
		t.Fatalf("l col %d, want 2 (on x, not the mark)", got)
	}
	drive(e, "h")
	if got := e.cursor().Col; got != 0 {
		t.Fatalf("h col %d, want 0 (on e)", got)
	}
	drive(e, "$")
	if got := e.cursor().Col; got != 2 {
		t.Fatalf("$ col %d, want 2", got)
	}
	drive(e, "0|")
	// "|" with no count is column 1, the e. "2|" is display column 1, the x.
	drive(e, "|")
	if got := e.cursor().Col; got != 0 {
		t.Fatalf("| col %d, want 0", got)
	}
	drive(e, "2|")
	if got := e.cursor().Col; got != 2 {
		t.Fatalf("2| col %d, want 2", got)
	}

	// A trailing mark is not a place to stop, and l there is already at eol.
	e, _, _ = newTestEngine(t, "e\u0301\n")
	drive(e, "$")
	if got := e.cursor().Col; got != 0 {
		t.Fatalf("$ on e+mark col %d, want 0", got)
	}
	drive(e, "l")
	if got := e.cursor().Col; got != 0 {
		t.Fatalf("l at end col %d, want 0", got)
	}

	// x takes the mark with the base character.
	e, _, _ = newTestEngine(t, "e\u0301x\n")
	drive(e, "x")
	if got := bufText(e); got != "x" {
		t.Fatalf("x left %q, want x", got)
	}
	// D takes a trailing mark.
	e, _, _ = newTestEngine(t, "ab\u0301\n")
	drive(e, "D")
	if got := bufText(e); got != "" {
		t.Fatalf("D left %q, want empty", got)
	}

	// Esc from insert backs onto the mark, then rests on the base.
	e, _, _ = newTestEngine(t, "\n")
	drive(e, "ie\u0301\x1b")
	if got := bufText(e); got != "e\u0301" {
		t.Fatalf("insert left %q", got)
	}
	if got := e.cursor().Col; got != 0 {
		t.Fatalf("after Esc col %d, want 0 (on e, not the mark)", got)
	}
}
