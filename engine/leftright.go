package engine

import "math"

// The leftright option (nvi vi/vs_line.c, vi/vs_relative.c, vi/vs_refresh.c
// section 7e, vi/vs_smap.c): every line takes one screen row, and the screen
// scrolls sideways to keep the cursor on it. nvi keeps the shift in each SMAP
// entry's coff, but every way of filling the map gives all the rows the same
// value (vs_sm_next and vs_sm_prev copy it, vs_sm_fill sets the first row's
// to 0 when it fills from a line, vs_paint 7e sets every row's), so govi
// keeps one value per screen, s.leftCol. The colon line has its own
// (s.colonLeft), set to 0 when the line starts (v_txt.c builds its SMAP entry
// with coff 0).
//
// A row shifted by off > 0 is drawn the way vs_line does it: the characters
// that end at or before column off are skipped, a character that straddles
// column off shows only its part from off on, and the rest follow from screen
// column 0 over the full width -- no line number, which is drawn only on a
// row with off 0. vs_line measures the tabs of a shifted row from the row's
// screen column 0, not from the start of the line, so with an off that is not
// a multiple of the tabstop the tabs are drawn narrower or wider than the
// columns the cursor arithmetic gives them; a <tab> that straddles column off
// shows tabstop less its hidden columns. govi draws them the same way. With
// the list option a row ends in a $ when the line ends on it, and a line that
// ends before column off shows only that $ in column 0; an empty line shows
// nothing, and nor does a row past the end of the file (no ~).

// leftright reports whether the leftright option is set.
func (s *screen) leftright() bool { return s.opts.Bool("leftright") }

// LRGlyph is one character of a leftright row as LeftRightLayout lays it out:
// Index is its rune index in the DisplayLine (len(Text) for the list option's
// trailing $), X its first screen column counted from the start of the row's
// text (after the line number when one is drawn), and Cells what is drawn
// there, one Cell per column.
type LRGlyph struct {
	Index int
	X     int
	Cells []Cell
}

// LeftRightGutter reports whether a row of a leftright screen shifted off
// columns starts with the line number (nvi vs_line: only when no column is
// skipped).
func LeftRightGutter(off int) bool { return off == 0 }

// LeftRightLayout lays line dl out on one row of a leftright screen whose
// rows are shifted off columns (nvi vs_line with coff off): the characters
// drawn on the row, left to right, in at most width columns. tabstop is the
// tabstop option; dollar is false for a line that takes no $ (the colon
// line). See the comment at the top of leftright.go.
func LeftRightLayout(dl DisplayLine, off, tabstop, width int, dollar bool) []LRGlyph {
	if width < 1 {
		width = 1
	}
	if tabstop < 1 {
		tabstop = 8
	}
	n := len(dl.Text)
	if n == 0 {
		if dollar && dl.List && off == 0 {
			return lrDollar(nil, dl.InputCell, 0, 0, width)
		}
		return nil
	}
	// Skip the columns scrolled off the left (vs_line "the hard way, for
	// leftright scrolling screens").
	i, inChar := 0, 0
	input := dl.InputCell
	if off > 0 {
		scno := 0
		for ; i < n; i++ {
			scno += int(dl.Widths[i])
			if scno >= off {
				break
			}
		}
		if i < n {
			if scno != off {
				inChar = int(dl.Widths[i]) - (scno - off)
			} else {
				i++
			}
		} else {
			input = false // the cursor's cell is off the left too
		}
	}

	// The characters that may be on the row, a column each at the least, and
	// their cells. A mark here belongs to a character that is not shown, but
	// the marks at the start of the line are drawn on the first one.
	first := 0
	for k := 0; k < i; k++ {
		if dl.Widths[k] > 0 {
			for ; i < n && dl.Widths[i] == 0; i++ {
			}
			first = i
			break
		}
	}
	end := i
	for left := width; end < n && (left > 0 || dl.Widths[end] == 0); end++ {
		if dl.Widths[end] > 0 {
			left--
		}
	}
	cells := displayCells(dl, first, end, math.MaxInt)

	var out []LRGlyph
	x := 0
	next := 0 // the first cell of rune i in cells
	for ; i < n; i, inChar = i+1, 0 {
		r := dl.Text[i]
		w := int(dl.Widths[i])
		if w == 0 {
			// A combining mark: it is drawn on the character before it
			// (DisplayCells put it there), and it takes no column.
			continue
		}
		start := next
		next += w
		isTab := r == '\t' && !dl.List
		var cw int
		if isTab {
			cw = tabstop - x%tabstop - inChar
			if cw < 1 {
				cw = 1
			}
		} else {
			cw = w - inChar
		}
		g := LRGlyph{Index: i, X: x}
		cut := false
		if x+cw >= width {
			cut = x+cw > width
			cw = width - x
		}
		switch {
		case isTab:
			st := styleAt(dl.Spans, i)
			g.Cells = make([]Cell, cw)
			for k := range g.Cells {
				g.Cells[k] = Cell{Rune: ' ', Style: st}
			}
		case GlyphWidth(r) > 1 && (inChar > 0 || cut):
			// Half a wide character is drawn as a blank (vs_line "don't
			// display half a wide character").
			st := styleAt(dl.Spans, i)
			g.Cells = make([]Cell, cw)
			for k := range g.Cells {
				g.Cells[k] = Cell{Rune: ' ', Style: st}
			}
		default:
			g.Cells = cells[start+inChar : start+inChar+cw]
		}
		out = append(out, g)
		x += cw
		if x >= width {
			return out
		}
	}
	if dollar && dl.List {
		out = lrDollar(out, input, n, x, width)
	}
	return out
}

// lrDollar adds the $ of list mode at column x, after a line of n runes; with
// input, a blank cell for the cursor comes before it (DisplayLine.InputCell).
func lrDollar(out []LRGlyph, input bool, n, x, width int) []LRGlyph {
	if input {
		out = append(out, LRGlyph{Index: n, X: x, Cells: []Cell{{Rune: ' '}}})
		x++
	}
	if x < width {
		out = append(out, LRGlyph{Index: n, X: x, Cells: []Cell{{Rune: '$'}}})
	}
	return out
}

// LeftRightCursorX returns the screen column, counted from the start of the
// row's text, where the cursor at rune col of line dl goes on a leftright row
// laid out by LeftRightLayout: the last column of its character, or the
// first in insert mode (nvi vs_line). A cursor past the last character is
// just after it.
func LeftRightCursorX(gl []LRGlyph, col int, insert bool) int {
	end := 0
	for _, g := range gl {
		if g.Index == col && len(g.Cells) > 0 {
			if insert {
				return g.X
			}
			return g.X + len(g.Cells) - 1
		}
		if g.Index < col {
			end = g.X + len(g.Cells)
		}
	}
	return end
}

// LeftRightIndexAt returns the rune index of line dl drawn at screen column x
// (counted from the start of the row's text) of a leftright row, for a mouse
// click: the character covering x, or len(Text) past the last one.
func LeftRightIndexAt(dl DisplayLine, gl []LRGlyph, x int) int {
	for _, g := range gl {
		if g.Index < len(dl.Text) && x >= g.X && x < g.X+len(g.Cells) {
			return g.Index
		}
		if g.X > x {
			return g.Index
		}
	}
	return len(dl.Text)
}

// viewport is the screen's Viewport.
func (s *screen) viewport() Viewport {
	vp := Viewport{Top: s.top, TopSub: s.topSub, Rows: s.rows, MapRows: s.mapRows, Cols: s.cols}
	if s.leftright() {
		vp.LeftRight, vp.LeftCol, vp.Tabstop = true, s.leftCol, s.opts.Int("tabstop")
	}
	return vp
}

// setRCM sets the column j and k keep from the cursor, after a command that
// sets it (nvi vi.c: vs_column after the refresh). On a leftright screen that
// is the column vs_column gives once the screen is shifted to the cursor.
func (s *screen) setRCM() {
	if !s.leftright() {
		s.desiredCol = s.displayCursorColOf(s.cursor.Line, s.cursor.Col)
		return
	}
	s.scrollToCursor()
	s.desiredCol = s.vsColumn()
}

// lrGlyphs lays out line lno of s on its leftright row.
func (s *screen) lrGlyphs(lno int64) []LRGlyph {
	return LeftRightLayout(s.displayLine(lno), s.leftCol, s.opts.Int("tabstop"), s.lrRowWidth(), true)
}

// lrRowWidth is the text width of the screen's leftright rows: the screen
// less the line number, which a shifted row does not draw.
func (s *screen) lrRowWidth() int {
	if LeftRightGutter(s.leftCol) {
		return max(s.cols-s.gutterW(), 1)
	}
	return max(s.cols, 1)
}

// lrRowStart is the first character vs_line shows on line lno's leftright
// row (nvi SMAP c_sboff): the one covering column leftCol, or the one after a
// character that ends there. past reports a line that ends before column
// leftCol (c_scoff 255); the index is then the line's length.
func (s *screen) lrRowStart(lno int64) (col int, past bool) {
	if s.leftCol == 0 || !s.lineExists(lno) {
		return 0, false
	}
	dl := s.displayLine(lno)
	if len(dl.Text) == 0 {
		return 0, false
	}
	scno := 0
	for i, w := range dl.Widths {
		scno += int(w)
		if scno >= s.leftCol {
			if scno != s.leftCol {
				return i, false
			}
			return i + 1, false
		}
	}
	return len(dl.Text), true
}

// lrCursorX is the cursor's screen column on its leftright row, the line
// number included (nvi vip->sc_col).
func (s *screen) lrCursorX() int {
	x := LeftRightCursorX(s.lrGlyphs(s.cursor.Line), s.cursor.Col, s.mode == ModeInsert || s.mode == ModeReplace)
	if LeftRightGutter(s.leftCol) {
		x += s.gutterW()
	}
	return x
}

// vsColumn is nvi's vs_column on a leftright screen: the column of the line
// the cursor is drawn on, which becomes the column j and k keep (sp->rcm)
// and the ruler's. It is the shift plus the cursor's screen column less the
// line number's width -- which nvi takes off even when a shifted row draws no
// number, so with the number option set the column is 8 short on a shifted
// screen.
func (s *screen) vsColumn() int {
	c := s.leftCol + s.lrCursorX() - s.gutterW()
	if c < 0 {
		return 0
	}
	return c
}

// lrEnd is vs_columns for the cursor (vs_paint 7e): the column just past the
// cursor's character, counted from the start of the line. A cursor just past
// the end of the line (insert mode) counts one column more.
func lrEnd(dl DisplayLine, col int) int {
	if len(dl.Text) == 0 {
		return 0
	}
	end := 0
	for i := 0; i <= col && i < len(dl.Widths); i++ {
		end += int(dl.Widths[i])
	}
	if col >= len(dl.Widths) {
		end++
	}
	return end
}

// lrShift is the shift of vs_paint section 7e: from off, the shift that
// brings the column just past the cursor's character, cnt, onto the screen,
// by steps of ss (the sidescroll option). first is the width of an unshifted
// row (the screen less the line number), cols the width of a shifted one.
// changed is false when the screen need not move. A step past the cursor
// stops with the cursor's column at the left. nvi takes an empty line's
// cnt of 0 as a move to the left, which "moves" to shift 0 even when the
// shift was already 0.
func lrShift(off, cnt, first, cols, ss int) (int, bool) {
	ss = max(ss, 1)
	if off >= cnt {
		k := (off-cnt)/ss + 1
		if k > off/ss {
			return 0, true
		}
		return off - k*ss, true
	}
	if off == 0 && off+first < cnt || off != 0 && off+cols < cnt {
		need := cnt - cols - off // > 0 unless off == 0 and first < cols
		k := 1
		if need > ss {
			k = (need + ss - 1) / ss
		}
		// A step can overshoot the cursor: nvi then shows a window
		// without it and crashes on the negative cursor column (vs_paint
		// computes cnt - off as a size_t). govi stops at the cursor's
		// column, which is put at the left of the screen (D505).
		if ss > (math.MaxInt-off)/k || off+k*ss >= cnt {
			return cnt - 1, true
		}
		return off + k*ss, true
	}
	return off, false
}

// lrAdjust is section 7e of nvi's vs_paint: on a leftright screen, shift the
// rows so the cursor is on the screen. A shift makes the cursor's column the
// one j and k keep (nvi recomputes sp->rcm with vs_column after a warp). On
// the colon line only that line shifts, and the column kept is unchanged --
// but for an incremental search that has moved the cursor to a match, which
// nvi's txt_isrch shows as it would be shown without the line being typed.
func (s *screen) lrAdjust() {
	if !s.leftright() || s.cols < 1 {
		return
	}
	ss := s.opts.Int("sidescroll")
	first := max(s.cols-s.gutterW(), 1) // nvi SCREEN_COLS, the colon line's too
	if s.mode == ModeExColon {
		s.lrAdjustColon()
		if s.isrch == nil || !s.isrch.shown {
			return
		}
	}
	if !s.lineExists(s.cursor.Line) && s.cursor.Line != 1 {
		return
	}
	var dl DisplayLine
	if s.lineExists(s.cursor.Line) {
		dl = s.displayLine(s.cursor.Line)
	}
	col := s.cursor.Col
	if s.mode != ModeInsert && s.mode != ModeReplace && col >= len(dl.Text) && len(dl.Text) > 0 {
		col = len(dl.Text) - 1
	}
	off, ok := lrShift(s.leftCol, lrEnd(dl, col), first, s.cols, ss)
	if !ok {
		return
	}
	s.leftCol = off
	s.desiredCol = s.vsColumn()
}

// lrAdjustColon is lrAdjust's part for the line being typed. It is shifted
// also while a message area is up and the text keeps its place.
func (s *screen) lrAdjustColon() {
	if s.mode != ModeExColon || s.cols < 1 || !s.colonShifts() {
		return
	}
	dl := s.colonDisplayLine()
	first := max(s.cols-s.gutterW(), 1)
	if off, ok := lrShift(s.colonLeft, lrEnd(dl, len(dl.Text)), first, s.cols, s.opts.Int("sidescroll")); ok {
		s.colonLeft = off
	}
}
