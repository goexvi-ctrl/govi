package grid

import (
	"math"
	"strings"
	"testing"

	"govi/engine"
)

// The GUI host hands the grid functions cell coordinates straight from the
// mouse, and a drag can leave the window in any direction (D440). These tests
// throw negative, past-the-grid, huge and reversed coordinates at every
// function that takes them: none may panic, and only cells inside the grid
// may count.

const (
	huge  = math.MaxInt32
	nhuge = math.MinInt32
)

// boundsView is a 24x80 screen showing two short lines, ~ rows and a status
// line reading "status line".
func boundsView() *fakeView {
	return &fakeView{lines: []string{"abc", "def"}, top: 1, msg: "status line"}
}

// D440: the copy that crashed GoVi.app (a drag from the status line up and
// out past the right edge), and its neighbours.
func TestScreenLinearRangeTextOutOfRange(t *testing.T) {
	g := Compose(boundsView(), 24, 80)
	if got := gridRow(&g, 23); got != "status line" {
		t.Fatalf("status row = %q", got)
	}
	tests := []struct {
		name string
		a, b Cell
		want string
	}{
		{"D440 start past right edge", Cell{5, 23}, Cell{81, 22}, "\nstatus"},
		{"D440 corners swapped", Cell{81, 22}, Cell{5, 23}, "\nstatus"},
		{"start past right edge", Cell{100, 0}, Cell{200, 1}, "\ndef"},
		{"end left of column 0", Cell{2, 0}, Cell{-1, 1}, "c\n"},
		{"end left of column 0 reversed", Cell{-1, 1}, Cell{2, 0}, "c\n"},
		{"start above the grid", Cell{-5, -3}, Cell{2, 0}, "abc"},
		{"both left of column 0 on one row", Cell{-9, 0}, Cell{-1, 0}, ""},
		{"both past the right edge on one row", Cell{80, 0}, Cell{90, 0}, ""},
		{"reversed on one row", Cell{2, 0}, Cell{0, 0}, "abc"},
		{"below the grid", Cell{0, 30}, Cell{5, 40}, ""},
		{"above the grid", Cell{0, -10}, Cell{5, -5}, ""},
		{"one cell", Cell{1, 1}, Cell{1, 1}, "e"},
		{"past the bottom", Cell{1, 1}, Cell{huge, huge}, "ef" + strings.Repeat("\n~", 21) + "\nstatus line"},
		{"extremes", Cell{nhuge, nhuge}, Cell{huge, huge}, "abc\ndef" + strings.Repeat("\n~", 21) + "\nstatus line"},
		{"extremes reversed", Cell{huge, huge}, Cell{nhuge, nhuge}, "abc\ndef" + strings.Repeat("\n~", 21) + "\nstatus line"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ScreenLinearRangeText(g, ScreenSelection{A: tt.a, B: tt.b}); got != tt.want {
				t.Errorf("ScreenLinearRangeText(%v, %v) = %q, want %q", tt.a, tt.b, got, tt.want)
			}
		})
	}
	// An empty grid (no compose yet) copies nothing.
	if got := ScreenLinearRangeText(Grid{}, ScreenSelection{A: Cell{0, 0}, B: Cell{5, 5}}); got != "" {
		t.Errorf("empty grid: %q", got)
	}
}

func TestScreenRangeTextOutOfRange(t *testing.T) {
	g := Compose(boundsView(), 24, 80)
	tests := []struct {
		name string
		a, b Cell
		want string
	}{
		{"corner above and left", Cell{-5, -5}, Cell{1, 1}, "ab\nde"},
		{"corners swapped", Cell{1, 1}, Cell{-5, -5}, "ab\nde"},
		{"x reversed", Cell{1, 0}, Cell{-3, 0}, "ab"},
		{"past the right edge", Cell{85, 0}, Cell{90, 1}, ""},
		{"left of the grid", Cell{-9, 0}, Cell{-1, 1}, ""},
		{"below the grid", Cell{0, 24}, Cell{5, 30}, ""},
		{"extremes", Cell{nhuge, nhuge}, Cell{huge, huge}, "abc\ndef" + strings.Repeat("\n~", 21) + "\nstatus line"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ScreenRangeText(g, ScreenSelection{A: tt.a, B: tt.b}); got != tt.want {
				t.Errorf("ScreenRangeText(%v, %v) = %q, want %q", tt.a, tt.b, got, tt.want)
			}
		})
	}
	if got := ScreenRangeText(Grid{}, ScreenSelection{A: Cell{0, 0}, B: Cell{5, 5}}); got != "" {
		t.Errorf("empty grid: %q", got)
	}
}

// reversedCells counts the cells painted reverse beyond what Compose drew.
func reversedCells(base, g Grid) int {
	n := 0
	for i := range g.Cells {
		if g.Cells[i].Style&engine.StyleReverse != 0 && base.Cells[i].Style&engine.StyleReverse == 0 {
			n++
		}
	}
	return n
}

func TestApplyScreenSelOutOfRange(t *testing.T) {
	v := boundsView()
	v.number = true // ApplyScreenLinearSelView skips the gutter on buffer rows
	base := Compose(v, 24, 80)
	tests := []struct {
		name                 string
		a, b                 Cell
		linear, rect, inView int
	}{
		// The rectangle is the corners' bounding box clipped to the grid; the
		// linear selection runs in reading order and skips the 8-column
		// gutter on buffer rows (rows 0 and 1) in the View variant.
		{"D440", Cell{5, 23}, Cell{81, 22}, 6, 75 * 2, 6},
		{"start past right edge", Cell{100, 0}, Cell{2, 1}, 3, 78 * 2, 0},
		{"end left of column 0", Cell{78, 0}, Cell{-1, 1}, 2, 79 * 2, 2},
		{"rect with a corner outside", Cell{-5, -5}, Cell{1, 1}, 80 + 2, 4, 80 - 8},
		{"start past the right edge of row 0", Cell{80, 0}, Cell{huge, 3}, 80 * 3, 0, 80*3 - 8},
		{"below", Cell{0, 24}, Cell{huge, huge}, 0, 0, 0},
		{"extremes", Cell{nhuge, nhuge}, Cell{huge, huge}, 24 * 80, 24 * 80, 24*80 - 2*8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sel := &ScreenSelection{A: tt.a, B: tt.b}
			g := Compose(v, 24, 80)
			ApplyScreenLinearSel(&g, sel)
			if n := reversedCells(base, g); n != tt.linear {
				t.Errorf("ApplyScreenLinearSel painted %d cells, want %d", n, tt.linear)
			}
			g = Compose(v, 24, 80)
			ApplyScreenSel(&g, sel)
			if n := reversedCells(base, g); n != tt.rect {
				t.Errorf("ApplyScreenSel painted %d cells, want %d", n, tt.rect)
			}
			g = Compose(v, 24, 80)
			ApplyScreenLinearSelView(&g, v, 24, 80, sel)
			if n := reversedCells(base, g); n != tt.inView {
				t.Errorf("ApplyScreenLinearSelView painted %d cells, want %d", n, tt.inView)
			}
		})
	}
}

// Locate, ScreenToBuffer and SelectionEditRange map host cells to carets: a
// cell off the screen maps like the nearest cell on it, never into a
// neighbouring wrap row or out of the buffer.
func TestLocateOutOfRange(t *testing.T) {
	v := &fakeView{lines: []string{"abcdefghij", "xy"}, top: 1} // 4 columns: abcd/efgh/ij/xy
	tests := []struct {
		name string
		x, y int
		want engine.Pos
	}{
		{"left of a continuation row", -3, 1, engine.Pos{Line: 1, Col: 4}},
		{"right of the first row", 99, 0, engine.Pos{Line: 1, Col: 4}},
		{"just right of the first row", 4, 0, engine.Pos{Line: 1, Col: 4}},
		{"right of the last wrap row", 99, 2, engine.Pos{Line: 1, Col: 10}},
		{"above the screen", 1, -7, engine.Pos{Line: 1, Col: 1}},
		{"below the screen", 1, 99, engine.Pos{Line: 2, Col: 1}},
		{"extremes low", nhuge, nhuge, engine.Pos{Line: 1, Col: 0}},
		{"extremes high", huge, huge, engine.Pos{Line: 2, Col: 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Locate(v, 5, 4, tt.x, tt.y); got != tt.want {
				t.Errorf("Locate(%d, %d) = %+v, want %+v", tt.x, tt.y, got, tt.want)
			}
		})
	}
	// A degenerate layout (no columns, no rows) still answers.
	_ = Locate(v, 0, 0, huge, nhuge)
	_ = Locate(v, -5, -5, nhuge, huge)
}

func TestScreenToBufferOutOfRange(t *testing.T) {
	v := boundsView()
	tests := []struct {
		x, y int
		ok   bool
		want engine.Pos
	}{
		{-1, 0, false, engine.Pos{}}, // left of the screen, like the gutter
		{huge, 1, true, engine.Pos{Line: 2, Col: 3}},
		{0, -1, false, engine.Pos{}},
		{0, 23, false, engine.Pos{}},
		{0, huge, false, engine.Pos{}},
		{nhuge, nhuge, false, engine.Pos{}},
	}
	for _, tt := range tests {
		p, ok := ScreenToBuffer(v, 24, 80, tt.x, tt.y)
		if ok != tt.ok || p != tt.want {
			t.Errorf("ScreenToBuffer(%d, %d) = %+v, %v; want %+v, %v", tt.x, tt.y, p, ok, tt.want, tt.ok)
		}
	}
}

func TestSelectionEditRangeOutOfRange(t *testing.T) {
	v := boundsView()
	tests := []struct {
		name string
		a, b Cell
		ok   bool
	}{
		{"D440", Cell{5, 23}, Cell{81, 22}, false},
		{"extremes", Cell{nhuge, nhuge}, Cell{huge, huge}, false},
		{"above the screen", Cell{0, -5}, Cell{1, 0}, false},
		{"past the right edge on buffer rows", Cell{huge, 0}, Cell{1, 1}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, ok := SelectionEditRange(v, 24, 80, ScreenSelection{A: tt.a, B: tt.b}); ok != tt.ok {
				t.Errorf("ok = %v, want %v", ok, tt.ok)
			}
		})
	}
}

func TestCellOfOutOfRange(t *testing.T) {
	v := boundsView()
	for _, p := range []engine.Pos{
		{Line: -5, Col: 0}, {Line: 0, Col: 0}, {Line: 99, Col: 0},
		{Line: 1, Col: -3}, {Line: 1, Col: huge}, {Line: math.MaxInt64, Col: nhuge},
	} {
		x, y, ok := CellOf(v, 24, 80, p)
		if ok && (x < 0 || x >= 80 || y < 0 || y >= 23) {
			t.Errorf("CellOf(%+v) = (%d, %d) visible, off the screen", p, x, y)
		}
	}
	if x, y, ok := CellOf(v, 24, 80, engine.Pos{Line: 1, Col: huge}); !ok || x != 3 || y != 0 {
		t.Errorf("CellOf past the end of line 1 = (%d, %d, %v), want (3, 0, true)", x, y, ok)
	}
}

func TestPaneAtOutOfRange(t *testing.T) {
	v := boundsView()
	for _, c := range []Cell{{-1, 0}, {0, -1}, {nhuge, nhuge}, {huge, huge}, {huge, 0}} {
		if _, r := PaneAt(v, 80, c.X, c.Y); r != PaneNone {
			t.Errorf("PaneAt(%v) region = %v, want PaneNone", c, r)
		}
	}
	for _, i := range []int{-1, 1, huge, nhuge} {
		if got := PaneBelow(v, i); got != -1 {
			t.Errorf("PaneBelow(%d) = %d", i, got)
		}
		if got := PaneRight(v, i); got != -1 {
			t.Errorf("PaneRight(%d) = %d", i, got)
		}
	}
}
