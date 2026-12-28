package grid

import (
	"strings"
	"testing"

	"govi/engine"
)

// fakeView is a minimal engine.View for exercising the composer without a full
// engine.
type fakeView struct {
	lines         []string
	cursor        engine.Pos
	mode          engine.Mode
	top           int64
	msg           string
	number        bool
	transcript    []string
	transcriptInv []bool
	msgInv        []engine.Span
}

func (f *fakeView) LineCount() int64 { return int64(len(f.lines)) }
func (f *fakeView) Line(lno int64) engine.DisplayLine {
	runes := []rune(f.lines[lno-1])
	w := make([]int32, len(runes))
	for i := range w {
		w[i] = 1
	}
	return engine.DisplayLine{Text: runes, Widths: w}
}
func (f *fakeView) Cursor() engine.Pos        { return f.cursor }
func (f *fakeView) Mode() engine.Mode         { return f.mode }
func (f *fakeView) Viewport() engine.Viewport { return engine.Viewport{Top: f.top} }
func (f *fakeView) Message() (string, engine.MessageKind) {
	return f.msg, engine.MsgInfo
}
func (f *fakeView) Name() string                          { return "" }
func (f *fakeView) Modified() bool                        { return false }
func (f *fakeView) Number() bool                          { return f.number }
func (f *fakeView) List() bool                            { return false }
func (f *fakeView) ExTranscript() []string                { return f.transcript }
func (f *fakeView) ExTranscriptInverse() []bool           { return f.transcriptInv }
func (f *fakeView) PendingOutput() []string               { return nil }
func (f *fakeView) PendingOutputPrompt() string           { return "" }
func (f *fakeView) PendingOutputFirst() bool              { return true }
func (f *fakeView) PendingOutputInverse() [][]engine.Span { return nil }
func (f *fakeView) WindowTitle() string                   { return "" }
func (f *fakeView) MessageInverse() []engine.Span         { return f.msgInv }
func (f *fakeView) PendingOutputInput() bool              { return false }
func (f *fakeView) MatchHighlight() (engine.Pos, bool) {
	return engine.Pos{}, false
}
func (f *fakeView) SearchIncrCursor() bool { return false }
func (f *fakeView) ColonLiteralNext() bool { return false }
func (f *fakeView) Split() bool            { return false }
func (f *fakeView) Screens() []engine.ScreenView {
	return []engine.ScreenView{fakePane{f}}
}

// fakePane adapts fakeView to engine.ScreenView as a single full pane.
type fakePane struct{ *fakeView }

func (p fakePane) Roff() int    { return 0 }
func (p fakePane) Coff() int    { return 0 }
func (p fakePane) Rows() int    { return int(p.fakeView.LineCount()) }
func (p fakePane) Cols() int    { return 0 }
func (p fakePane) Active() bool { return true }

func gridRow(g *Grid, y int) string {
	var b strings.Builder
	for x := 0; x < g.Cols; x++ {
		r := g.At(x, y).Rune
		if r == 0 {
			r = ' '
		}
		b.WriteRune(r)
	}
	return strings.TrimRight(b.String(), " ")
}

func TestComposeBasic(t *testing.T) {
	v := &fakeView{
		lines:  []string{"hello", "world"},
		cursor: engine.Pos{Line: 1, Col: 0},
		top:    1,
		msg:    "\"f\" 2 lines",
	}
	g := Compose(v, 5, 20) // 4 text rows + status

	if got := gridRow(&g, 0); got != "hello" {
		t.Errorf("row 0 = %q, want %q", got, "hello")
	}
	if got := gridRow(&g, 1); got != "world" {
		t.Errorf("row 1 = %q, want %q", got, "world")
	}
	if got := gridRow(&g, 2); got != "~" {
		t.Errorf("row 2 (tilde) = %q", got)
	}
	if got := gridRow(&g, 4); got != "\"f\" 2 lines" {
		t.Errorf("status = %q", got)
	}
	if !g.CursorVisible || g.CursorX != 0 || g.CursorY != 0 {
		t.Errorf("cursor = (%d,%d) vis=%v", g.CursorX, g.CursorY, g.CursorVisible)
	}
}

func TestComposeWrap(t *testing.T) {
	// A 24-column line in a 10-wide text area wraps across 3 rows; the cursor at
	// rune 15 lands on the second wrapped row.
	long := strings.Repeat("abcdefghij", 3)[:24]
	v := &fakeView{
		lines:  []string{long},
		cursor: engine.Pos{Line: 1, Col: 15},
		top:    1,
	}
	g := Compose(v, 6, 10)
	if got := gridRow(&g, 0); got != "abcdefghij" {
		t.Errorf("row 0 = %q", got)
	}
	if g.CursorY != 1 || g.CursorX != 5 {
		t.Errorf("wrapped cursor = (%d,%d), want (5,1)", g.CursorX, g.CursorY)
	}
}

func TestLocate(t *testing.T) {
	v := &fakeView{
		lines: []string{"hello", "world"},
		top:   1,
	}
	// Click on the 'r' of "world" (row 1, col 2).
	p := Locate(v, 5, 20, 2, 1)
	if p.Line != 2 || p.Col != 2 {
		t.Errorf("Locate(2,1) = %+v, want line 2 col 2", p)
	}
	// Click far right of line 0 lands at end-of-line caret (col 5).
	p = Locate(v, 5, 20, 19, 0)
	if p.Line != 1 || p.Col != 5 {
		t.Errorf("Locate past EOL = %+v, want line 1 col 5", p)
	}
	// Click below the last line clamps to the end of the last line.
	p = Locate(v, 5, 20, 0, 4)
	if p.Line != 2 || p.Col != 5 {
		t.Errorf("Locate below buffer = %+v, want line 2 col 5", p)
	}
}

func TestLocateWithGutter(t *testing.T) {
	v := &fakeView{lines: []string{"abc"}, top: 1, number: true}
	// Gutter is 8 wide (nvi O_NUMBER_LENGTH); clicking screen column 8 is buffer col 0.
	if p := Locate(v, 4, 20, 8, 0); p.Col != 0 {
		t.Errorf("Locate col 8 with gutter = %+v, want col 0", p)
	}
	if p := Locate(v, 4, 20, 10, 0); p.Col != 2 {
		t.Errorf("Locate col 10 with gutter = %+v, want col 2", p)
	}
}

func TestCellOf(t *testing.T) {
	v := &fakeView{lines: []string{"hello", "world"}, top: 1}
	// CellOf is the inverse of the layout: (line 2, col 2) -> cell (2, 1).
	x, y, ok := CellOf(v, 5, 20, engine.Pos{Line: 2, Col: 2})
	if !ok || x != 2 || y != 1 {
		t.Errorf("CellOf(2,2) = (%d,%d,%v), want (2,1,true)", x, y, ok)
	}
	// Round-trips with Locate.
	p := Locate(v, 5, 20, x, y)
	if p.Line != 2 || p.Col != 2 {
		t.Errorf("Locate round-trip = %+v, want {2,2}", p)
	}
	// A line scrolled above the viewport is not visible.
	if _, _, ok := CellOf(v, 5, 20, engine.Pos{Line: 1, Col: 0}); !ok {
		t.Error("line 1 should be visible at top 1")
	}
}

func TestCellOfWithGutter(t *testing.T) {
	v := &fakeView{lines: []string{"abc"}, top: 1, number: true}
	x, y, ok := CellOf(v, 4, 20, engine.Pos{Line: 1, Col: 2})
	if !ok || x != 10 || y != 0 { // gutter 8 + col 2
		t.Errorf("CellOf with gutter = (%d,%d,%v), want (10,0,true)", x, y, ok)
	}
}

func TestComposeSelection(t *testing.T) {
	v := &fakeView{lines: []string{"hello", "world"}, top: 1, cursor: engine.Pos{Line: 1, Col: 0}}
	// Select "llo\nwo" : from line 1 col 2 to line 2 col 2.
	sel := &Selection{A: engine.Pos{Line: 1, Col: 2}, B: engine.Pos{Line: 2, Col: 2}}
	g := ComposeSel(v, 5, 20, sel)

	rev := func(x, y int) bool { return g.At(x, y).Style&engine.StyleReverse != 0 }
	// Line 1: cols 0,1 normal; 2,3,4 selected.
	if rev(0, 0) || rev(1, 0) {
		t.Error("line 1 cols 0-1 should not be selected")
	}
	if !rev(2, 0) || !rev(4, 0) {
		t.Error("line 1 cols 2-4 should be selected")
	}
	// Line 2: cols 0,1 selected; 2.. normal.
	if !rev(0, 1) || !rev(1, 1) {
		t.Error("line 2 cols 0-1 should be selected")
	}
	if rev(2, 1) {
		t.Error("line 2 col 2 should not be selected")
	}
}

func TestComposeExMode(t *testing.T) {
	// Ex mode grows downward: transcript then the current ":" input line,
	// contiguous and top-anchored while it fits, cursor on the input line.
	v := &fakeView{
		mode:       engine.ModeExText,
		transcript: []string{":1,2p", "one", "two"},
		msg:        ":a",
	}
	g := Compose(v, 6, 20)
	for i, want := range []string{":1,2p", "one", "two", ":a"} {
		if got := gridRow(&g, i); got != want {
			t.Errorf("ex row %d = %q, want %q", i, got, want)
		}
	}
	if !g.CursorVisible || g.CursorY != 3 || g.CursorX != 2 {
		t.Errorf("ex cursor = (%d,%d) vis=%v, want (2,3)", g.CursorX, g.CursorY, g.CursorVisible)
	}
}

func TestComposeExModeScrolls(t *testing.T) {
	// More lines than rows: the oldest scroll off, the input line stays at the
	// bottom of the visible region.
	v := &fakeView{
		mode:       engine.ModeExText,
		transcript: []string{"a", "b", "c", "d", "e"},
		msg:        ":",
	}
	g := Compose(v, 3, 20) // only 3 rows visible
	// lines = a b c d e : (6); tail of 3 = d e :
	if gridRow(&g, 0) != "d" || gridRow(&g, 1) != "e" || gridRow(&g, 2) != ":" {
		t.Errorf("scrolled ex rows = %q/%q/%q", gridRow(&g, 0), gridRow(&g, 1), gridRow(&g, 2))
	}
	if g.CursorY != 2 {
		t.Errorf("cursor row = %d, want 2", g.CursorY)
	}
}

func TestComposeColonCursorUmlaut(t *testing.T) {
	v := &fakeView{
		lines:  []string{"x"},
		cursor: engine.Pos{Line: 1, Col: 0},
		top:    1,
		mode:   engine.ModeExColon,
		msg:    ":r \u00fc",
	}
	g := Compose(v, 4, 40)
	if g.CursorX != 4 {
		t.Fatalf("colon cursor x = %d, want 4", g.CursorX)
	}
}

func TestComposeGutter(t *testing.T) {
	v := &fakeView{
		lines:  []string{"a", "b"},
		cursor: engine.Pos{Line: 2, Col: 0},
		top:    1,
		number: true,
	}
	g := Compose(v, 4, 20)
	// Gutter is right-aligned line numbers in an 8-wide column ("      1 ").
	if got := gridRow(&g, 0); got != "      1 a" {
		t.Errorf("gutter row 0 = %q", got)
	}
	if g.CursorY != 1 || g.CursorX != 8 {
		t.Errorf("cursor with gutter = (%d,%d), want (8,1)", g.CursorX, g.CursorY)
	}
}

// D304: the status row's error runs and the ex transcript's error lines are
// in reverse video (nvi vs_output / vs_msg SA_INVERSE); the rest is not.
func TestGridErrorInverse(t *testing.T) {
	v := &fakeView{lines: []string{"a"}, top: 1, msg: "abc; Bad.", msgInv: []engine.Span{{Start: 5, End: 9, Style: engine.StyleReverse}}}
	g := Compose(v, 3, 12)
	var mask strings.Builder
	for x := 0; x < 12; x++ {
		if g.Cells[2*12+x].Style&engine.StyleReverse != 0 {
			mask.WriteByte('^')
		} else {
			mask.WriteByte(' ')
		}
	}
	if got, want := mask.String(), "     ^^^^   "; got != want {
		t.Errorf("status row reverse %q, want %q", got, want)
	}

	v = &fakeView{mode: engine.ModeExText, msg: ":", transcript: []string{"out", "Bad"}, transcriptInv: []bool{false, true}}
	g = Compose(v, 4, 6)
	rev := func(x, y int) bool { return g.Cells[y*6+x].Style&engine.StyleReverse != 0 }
	if rev(0, 0) || !rev(0, 1) || !rev(2, 1) || rev(3, 1) || rev(0, 2) {
		t.Errorf("ex transcript reverse: out %v, Bad %v %v, after %v, prompt %v",
			rev(0, 0), rev(0, 1), rev(2, 1), rev(3, 1), rev(0, 2))
	}
}
