package grid

import (
	"strings"

	"govi/engine"
)

// Cell is a screen cell coordinate (column x, row y) in the composed grid.
type Cell struct {
	X, Y int
}

// ScreenSelection is a screen-rectangle selection stored by two corners (either
// order). ApplyScreenSel and ScreenRangeText normalize it to a half-open
// [minX, maxX] x [minY, maxY] inclusive rectangle of cells.
type ScreenSelection struct {
	A, B Cell
}

func (s ScreenSelection) norm() (x1, y1, x2, y2 int) {
	x1, y1 = s.A.X, s.A.Y
	x2, y2 = s.B.X, s.B.Y
	if x2 < x1 {
		x1, x2 = x2, x1
	}
	if y2 < y1 {
		y1, y2 = y2, y1
	}
	return x1, y1, x2, y2
}

// ordered returns the selection corners in reading order (top-to-bottom, left-to-right).
func (s ScreenSelection) ordered() (start, end Cell) {
	if s.A.Y < s.B.Y || (s.A.Y == s.B.Y && s.A.X <= s.B.X) {
		return s.A, s.B
	}
	return s.B, s.A
}

// The host hands these functions cell coordinates straight from the mouse,
// and a drag can leave the window in any direction, so every corner may be
// negative or past the grid. Each function clamps to the grid before it
// indexes or allocates: cells outside the grid are never selected.

// linearSpan returns the columns [x0, x1] that a reading-order selection from
// start through end covers on row y, clamped to the grid's columns. ok is
// false when the selection covers no cell of row y (the start lies past the
// right edge, or the end left of column 0).
func linearSpan(g Grid, start, end Cell, y int) (x0, x1 int, ok bool) {
	x0, x1 = 0, g.Cols-1
	if y == start.Y {
		x0 = max(start.X, 0)
	}
	if y == end.Y {
		x1 = min(end.X, g.Cols-1)
	}
	return x0, x1, x0 <= x1
}

// linearRows returns the grid rows [y0, y1] a reading-order selection from
// start through end touches; y0 > y1 when it touches none.
func linearRows(g Grid, start, end Cell) (y0, y1 int) {
	return max(start.Y, 0), min(end.Y, g.Rows-1)
}

func forEachLinearCell(g Grid, sel ScreenSelection, fn func(x, y int)) {
	start, end := sel.ordered()
	y0, y1 := linearRows(g, start, end)
	for y := y0; y <= y1; y++ {
		x0, x1, ok := linearSpan(g, start, end, y)
		if !ok {
			continue
		}
		for x := x0; x <= x1; x++ {
			fn(x, y)
		}
	}
}

// ApplyScreenLinearSel paints StyleReverse and StyleSelected on cells from sel.A through sel.B in
// reading order (terminal-style), not as an axis-aligned rectangle.
func ApplyScreenLinearSel(g *Grid, sel *ScreenSelection) {
	if sel == nil {
		return
	}
	forEachLinearCell(*g, *sel, func(x, y int) {
		i := y*g.Cols + x
		g.Cells[i].Style |= selectedStyle
	})
}

// ApplyScreenLinearSelView is ApplyScreenLinearSel but skips the line-number
// gutter on buffer rows, so a multi-row selection does not reverse-video the
// line numbers on its continuation rows (:set number).
func ApplyScreenLinearSelView(g *Grid, v engine.View, rows, cols int, sel *ScreenSelection) {
	if sel == nil {
		return
	}
	gutter := engine.GutterWidth(v.LineCount(), v.Number())
	forEachLinearCell(*g, *sel, func(x, y int) {
		if x < gutter && editorRowKindAt(v, rows, cols, y) == rowBuffer {
			return
		}
		g.Cells[y*g.Cols+x].Style |= selectedStyle
	})
}

// ScreenLinearRangeText returns text from sel.A through sel.B in reading order,
// one line per grid row with trailing blanks trimmed. Corners may be given in
// either order and may lie outside the grid: only cells inside it are copied,
// and a row the selection crosses without covering any of its cells (a start
// past the right edge, an end left of column 0) gives an empty line.
func ScreenLinearRangeText(g Grid, sel ScreenSelection) string {
	start, end := sel.ordered()
	y0, y1 := linearRows(g, start, end)
	var rows []string
	for y := y0; y <= y1; y++ {
		x0, x1, ok := linearSpan(g, start, end, y)
		if !ok {
			rows = append(rows, "")
			continue
		}
		rows = append(rows, rowText(g, y, x0, x1))
	}
	return strings.Join(rows, "\n")
}

// rowText returns the cells [x0, x1] of row y, which the caller has clamped
// to the grid, with empty cells as blanks and trailing empty cells trimmed.
func rowText(g Grid, y, x0, x1 int) string {
	runes := make([]rune, 0, x1-x0+1)
	last := 0
	for x := x0; x <= x1; x++ {
		gl := g.At(x, y)
		r := gl.Rune
		if r == 0 {
			r = ' '
			runes = append(runes, r)
			continue
		}
		runes = append(runes, r)
		runes = append(runes, gl.Comb...)
		last = len(runes)
	}
	return string(runes[:last])
}

// clampRect clamps the rectangle selection sel to the grid. ok is false when
// no cell of the grid lies inside it.
func clampRect(g Grid, sel ScreenSelection) (x1, y1, x2, y2 int, ok bool) {
	x1, y1, x2, y2 = sel.norm()
	x1, y1 = max(x1, 0), max(y1, 0)
	x2, y2 = min(x2, g.Cols-1), min(y2, g.Rows-1)
	return x1, y1, x2, y2, x1 <= x2 && y1 <= y2
}

// ApplyScreenSel paints StyleReverse and StyleSelected on every cell in sel.
func ApplyScreenSel(g *Grid, sel *ScreenSelection) {
	if sel == nil {
		return
	}
	x1, y1, x2, y2, ok := clampRect(*g, *sel)
	if !ok {
		return
	}
	for y := y1; y <= y2; y++ {
		for x := x1; x <= x2; x++ {
			g.Cells[y*g.Cols+x].Style |= selectedStyle
		}
	}
}

// ScreenRangeText returns the text in sel from a composed grid: one row per
// screen line, cells joined left-to-right, rows separated by '\n', trailing
// blanks on each row trimmed (matching GoviRowText). Only cells inside the
// grid are copied.
func ScreenRangeText(g Grid, sel ScreenSelection) string {
	x1, y1, x2, y2, ok := clampRect(g, sel)
	if !ok {
		return ""
	}
	rows := make([]string, 0, y2-y1+1)
	for y := y1; y <= y2; y++ {
		rows = append(rows, rowText(g, y, x1, x2))
	}
	return strings.Join(rows, "\n")
}

type editorRowKind int

const (
	rowBuffer editorRowKind = iota
	rowTilde
	rowBlank
	rowStatus
)

// ScreenToBuffer maps a screen cell to the buffer caret it sits on in editor
// (vi) mode. ok is false for gutter cells, ~ filler, blank filler, the status
// row, and all non-editor layouts (overlay, ex mode).
func ScreenToBuffer(v engine.View, rows, cols, x, y int) (engine.Pos, bool) {
	if v.PendingOutput() != nil || v.Mode() == engine.ModeExText {
		return engine.Pos{}, false
	}
	rows, cols = fitView(v, rows, cols)
	tr := textRows(rows)
	if y < 0 || y >= tr {
		return engine.Pos{}, false
	}
	gutter := engine.GutterWidth(v.LineCount(), v.Number())
	if x < gutter {
		return engine.Pos{}, false
	}
	switch editorRowKindAt(v, rows, cols, y) {
	case rowBuffer:
		return Locate(v, rows, cols, x, y), true
	default:
		return engine.Pos{}, false
	}
}

// SelectionEditRange returns the buffer caret range [a, b) covering exactly the
// text a reading-order (linear) screen selection highlights, when the selection
// lies entirely on buffer rows. ok is false when either endpoint is not buffer
// text (status/overlay/ex/~/blank row, or the line-number gutter) or any row in
// the span is not a buffer row. The gutter on interior rows is ignored, so a
// multi-line buffer selection stays editable with ":set number" on.
//
// The screen highlight/copy are cell-inclusive, so b is advanced one rune past
// the end cell to make [a, b) cover the same characters.
func SelectionEditRange(v engine.View, rows, cols int, sel ScreenSelection) (a, b engine.Pos, ok bool) {
	start, end := sel.ordered()
	pa, oka := ScreenToBuffer(v, rows, cols, start.X, start.Y)
	pb, okb := ScreenToBuffer(v, rows, cols, end.X, end.Y)
	if !oka || !okb {
		return engine.Pos{}, engine.Pos{}, false
	}
	for y := start.Y; y <= end.Y; y++ {
		if editorRowKindAt(v, rows, cols, y) != rowBuffer {
			return engine.Pos{}, engine.Pos{}, false
		}
	}
	pb = advanceRune(v, pb)
	// ordered() plus the monotonic cell->caret mapping keep pa <= pb; guard anyway.
	if pb.Line < pa.Line || (pb.Line == pa.Line && pb.Col < pa.Col) {
		pa, pb = pb, pa
	}
	return pa, pb, true
}

// advanceRune returns the caret one rune after p (the next column, or the start
// of the next line at end-of-line), clamped at the very end of the buffer.
func advanceRune(v engine.View, p engine.Pos) engine.Pos {
	if p.Col < len(v.Line(p.Line).Text) {
		return engine.Pos{Line: p.Line, Col: p.Col + 1}
	}
	if p.Line < v.LineCount() {
		return engine.Pos{Line: p.Line + 1, Col: 0}
	}
	return p
}

func editorRowKindAt(v engine.View, rows, cols, y int) editorRowKind {
	if y < 0 {
		return rowBlank // above the screen: nothing is drawn there
	}
	rows, cols = fitView(v, rows, cols)
	tr := textRows(rows)
	if y >= tr {
		return rowStatus
	}
	vp := v.Viewport()
	mapRows := vp.MapRows
	if mapRows <= 0 || mapRows > tr {
		mapRows = tr
	}
	gutter := engine.GutterWidth(v.LineCount(), v.Number())

	row := -vp.TopSub // rows of the top line above the screen
	lno := vp.Top
	for row < mapRows && lno <= v.LineCount() {
		segs := wrapRowsOf(vp, v.Line(lno), cols, gutter)
		for seg := 0; seg < segs; seg++ {
			if row == y {
				return rowBuffer
			}
			row++
			if row >= tr {
				return rowStatus
			}
		}
		lno++
	}
	for ; row < mapRows; row++ {
		if row == y {
			return rowTilde
		}
	}
	for ; row < tr; row++ {
		if row == y {
			return rowBlank
		}
	}
	return rowStatus
}
