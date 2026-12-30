package engine

import "errors"

// The screen map: nvi keeps one SMAP entry (lno, soff) per text row of a
// screen (vi/vs_smap.c). govi keeps only the first entry, HMAP, as the pair
// (s.top, s.topSub); every other row follows from it, one row per wrapped
// sub-row of a line and one row per line past the end of the file (drawn as
// "~"). The map is s.mapRows rows tall (nvi t_rows), between s.minMapRows
// (t_minrows) and s.rows (t_maxrows).
//
// This file ports the parts of vs_smap.c and vs_refresh.c that position the
// screen: vs_sm_fill, vs_sm_scroll (vs_sm_up / vs_sm_down), vs_sm_1up,
// vs_sm_1down, vs_sm_cursor, vs_sm_nlines and section 6 of vs_paint. A rowAddr
// is an SMAP entry with a 0-based sub-row (nvi soff - 1).

// smScreens is vs_screens for any line number: a line past either end of
// the file takes one row.
func (s *screen) smScreens(lno int64) int {
	if lno < 1 || lno > s.lineCount() {
		return 1
	}
	return s.screenLines(lno)
}

// lineExists is nvi db_exist.
func (s *screen) lineExists(lno int64) bool {
	return lno >= 1 && lno <= s.lineCount()
}

// smNext is vs_sm_next: the row after a. It runs on past the end of the file.
func (s *screen) smNext(a rowAddr) rowAddr {
	if a.sub+1 < s.smScreens(a.lno) {
		return rowAddr{a.lno, a.sub + 1}
	}
	return rowAddr{a.lno + 1, 0}
}

// smPrev is vs_sm_prev: the row before a; false before the first row of line 1.
func (s *screen) smPrev(a rowAddr) (rowAddr, bool) {
	if a.sub > 0 {
		return rowAddr{a.lno, a.sub - 1}, true
	}
	if a.lno <= 1 {
		return rowAddr{}, false
	}
	return rowAddr{a.lno - 1, s.smScreens(a.lno-1) - 1}, true
}

// hmap is the top row of the screen (nvi HMAP).
func (s *screen) hmap() rowAddr { return rowAddr{s.top, s.topSub} }

func (s *screen) setHmap(a rowAddr) { s.top, s.topSub = a.lno, a.sub }

// setTop puts the first row of line lno at the top of the screen, with no
// leftright shift (vs_sm_fill(lno, P_TOP) sets HMAP->coff to 0).
func (s *screen) setTop(lno int64) {
	s.setHmap(rowAddr{lno, 0})
	s.leftCol = 0
}

// mapH is the map height, at least one row.
func (s *screen) mapH() int {
	if h := s.effectiveMapRows(); h > 0 {
		return h
	}
	return 1
}

// smap returns the screen map, one entry per map row (HMAP .. TMAP).
func (s *screen) smap() []rowAddr {
	n := s.mapH()
	m := make([]rowAddr, n)
	a := s.hmap()
	for i := range m {
		m[i] = a
		if i+1 < n {
			a = s.smNext(a)
		}
	}
	return m
}

// tmap is the bottom row of the map (nvi TMAP).
func (s *screen) tmap() rowAddr {
	a := s.hmap()
	for i := s.mapH() - 1; i > 0; i-- {
		a = s.smNext(a)
	}
	return a
}

// halfText is nvi HALFTEXT: half the map height.
func (s *screen) halfText() int {
	if h := s.mapH(); h != 1 {
		return h / 2
	}
	return 1
}

// halfScreen is nvi HALFSCREEN: half the maximum text height.
func (s *screen) halfScreen() int {
	if s.rows != 1 {
		return s.rows / 2
	}
	return 1
}

// isSmall is nvi IS_SMALL: the map may be shorter than the screen.
func (s *screen) isSmall() bool { return s.minMapRows != s.rows }

// smNlines is vs_sm_nlines: the number of screen rows from row from to the
// start of line to, counting no further than just past max.
func (s *screen) smNlines(from rowAddr, to int64, max int) int {
	if from.lno == to {
		return from.sub
	}
	var lcnt int
	if from.lno > to {
		lcnt = from.sub
		for lno := from.lno - 1; lno >= to && lcnt <= max; lno-- {
			lcnt += s.smScreens(lno)
		}
	} else {
		lcnt = s.smScreens(from.lno) - from.sub
		for lno := from.lno + 1; lno < to && lcnt <= max; lno++ {
			lcnt += s.smScreens(lno)
		}
	}
	return lcnt
}

// smRecord notes the buffer, the top line's text and the rows it shows, for
// smTopEdited.
func (s *screen) smRecord() {
	s.smLog, s.smTop, s.smSet, s.smCount = s.log, s.top, 0, s.lineCount()
	s.smTopText = nil
	if s.lineExists(s.top) {
		s.smTopText = s.lineView(s.top)
	}
	s.smTopRows = min(s.smScreens(s.top)-s.topSub, s.mapH())
}

// heldTop is the row at the top of the screen while messages wait for a key
// and the text keeps its place. The top line has another number once a
// command has put lines in above it or deleted some; nvi's map follows it
// (vs_change). When the line itself is gone the text starts at the cursor.
func (s *screen) heldTop() rowAddr {
	d := s.lineCount() - s.smCount
	if d == 0 || s.smLog != s.log || s.smTop != s.top || s.isLine(s.top, s.smTopText) {
		return s.hmap()
	}
	if s.isLine(s.top+d, s.smTopText) {
		return rowAddr{s.top + d, s.topSub}
	}
	if c := s.cursor.Line; d < 0 && c < s.top && c >= 1 {
		return rowAddr{c, 0}
	}
	return s.hmap()
}

// isLine reports whether line lno is there and holds text.
func (s *screen) isLine(lno int64, text []rune) bool {
	return lno >= 1 && s.lineExists(lno) && sameRunes(s.lineView(lno), text)
}

// smTopEdited reports whether an edit since the last scrollToCursor redrew a
// partly shown top line from its first row. nvi's vs_change redraws an
// inserted, deleted or changed line in the map from the row where the line
// starts on the screen, as rows soff 1, 2, ...; so a top line shown from its
// third row (HMAP->soff 3) is shown from its first row afterwards. Only when
// the line filled the whole map does nvi refill the map with HMAP kept
// (HANDLE_WEIRDNESS), or when a changed line needs exactly the rows it had on
// the screen (vs_sm_reset). The line counts as edited when the text at its
// line number is not what it was; this depends only on the buffer, not on
// how the edit reached it. The exception is smSet, the first line of an input
// of several lines, which nvi redraws when the input ends (D553).
func (s *screen) smTopEdited() bool {
	if s.smLog != s.log {
		return true
	}
	if s.smTop != s.top {
		return false // a scroll command moved the screen, not an edit
	}
	var now []rune
	if s.lineExists(s.top) {
		now = s.lineView(s.top)
	}
	if sameRunes(now, s.smTopText) && s.smSet != s.top || s.smTopRows >= s.mapH() {
		return false
	}
	return s.smScreens(s.top) != s.smTopRows
}

// sameRunes reports whether a and b hold the same text, cheaply when they
// are the same slice.
func sameRunes(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	if len(a) == 0 || &a[0] == &b[0] {
		return true
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// smFillTop is vs_sm_fill(lno, P_TOP).
func (s *screen) smFillTop(lno int64) { s.setTop(lno) }

// smFillTopOOB is vs_sm_fill(OOBLNO, P_TOP): keep HMAP, unless the top line
// no longer has the row it started on (after a reformat or an edit).
func (s *screen) smFillTopOOB() {
	if s.topSub > 0 && s.smScreens(s.top) <= s.topSub {
		s.topSub = 0
	}
}

// smFillMiddle is vs_sm_fill(lno, P_MIDDLE): the first row of lno goes on
// the middle row of the map, or line 1 goes at the top when lno is too near
// the start of the file.
func (s *screen) smFillMiddle(lno int64) {
	s.leftCol = 0 // vs_sm_fill sets the middle row's coff to 0
	p := rowAddr{lno, 0}
	for i := s.mapH() / 2; i > 0; i-- {
		var ok bool
		if p, ok = s.smPrev(p); !ok {
			s.setTop(1)
			return
		}
	}
	s.setHmap(p)
}

// smFillBottomAt is vs_sm_fill(OOBLNO, P_BOTTOM) with TMAP set to t.
func (s *screen) smFillBottomAt(t rowAddr) {
	p := t
	for i := s.mapH() - 1; i > 0; i-- {
		var ok bool
		if p, ok = s.smPrev(p); !ok {
			s.setTop(1)
			return
		}
	}
	s.setHmap(p)
}

// smFillBottom is vs_sm_fill(lno, P_BOTTOM): the last row of lno goes on the
// bottom row of the map.
func (s *screen) smFillBottom(lno int64) {
	s.leftCol = 0 // vs_sm_fill sets TMAP->coff to 0
	s.smFillBottomAt(rowAddr{lno, s.smScreens(lno) - 1})
}

// smFillFill is vs_sm_fill(lno, P_FILL): line 1 at the top or the last line
// at the bottom when lno is within half a map of either end, otherwise lno in
// the middle.
func (s *screen) smFillFill(lno int64) {
	s.leftCol = 0 // vs_sm_fill fills from line 1 or the last line, coff 0
	half := s.halfText()
	if s.smNlines(rowAddr{1, 0}, lno, half) <= half {
		s.setTop(1)
		return
	}
	last := s.lineCount()
	t := rowAddr{last, s.smScreens(last) - 1}
	if s.smNlines(t, lno, half) <= half {
		s.smFillBottomAt(t)
		return
	}
	s.smFillMiddle(lno)
}

// sm1up is vs_sm_1up: scroll the map up one row. The curses deleteln
// that scrolls it pushes the status row off the screen (vs_deleteln).
func (s *screen) sm1up() {
	s.scrolledUp = true
	s.setHmap(s.smNext(s.hmap()))
}

// sm1down is vs_sm_1down: scroll the map down one row.
func (s *screen) sm1down() {
	if p, ok := s.smPrev(s.hmap()); ok {
		s.setHmap(p)
	}
}

// cursorSub is the 0-based sub-row of its line that holds the cursor
// (vs_screens(sp, lno, &cno) - 1).
func (s *screen) cursorSub() int {
	if s.cursor.Col == 0 {
		return 0
	}
	sub, _ := WrapCellPos(s.displayColOf(s.cursor.Line, s.cursor.Col), s.cols, s.gutterW())
	if max := s.smScreens(s.cursor.Line) - 1; sub > max {
		sub = max
	}
	return sub
}

// smCursor is vs_sm_cursor: the index in m of the map row holding the
// cursor; false when the cursor is not on the screen.
func (s *screen) smCursor(m []rowAddr) (int, bool) {
	lno := s.cursor.Line
	if len(m) == 0 || lno < m[0].lno || lno > m[len(m)-1].lno {
		return 0, false
	}
	i := 0
	for m[i].lno != lno {
		i++
	}
	sub := s.cursorSub()
	for ; i < len(m); i++ {
		if (i < len(m)-1 && m[i+1].lno != lno) || m[i].sub >= sub {
			return i, true
		}
	}
	return 0, false
}

// rowCol is the column a scroll command leaves the cursor on when it lands on
// map row a: the first character shown on the row (nvi c_sboff).
func (s *screen) rowCol(a rowAddr) int {
	if !s.lineExists(a.lno) {
		return 0
	}
	if s.leftright() {
		// A line that ends left of the shift gives column 0 (c_scoff 255).
		if c, past := s.lrRowStart(a.lno); !past {
			return c
		}
		return 0
	}
	return s.rowStartCol(a)
}

// scrollCmd names the vi command a screen-map scroll is for (nvi scroll_t).
type scrollCmd int

const (
	scrollCtrlB scrollCmd = iota
	scrollCtrlD
	scrollCtrlE
	scrollCtrlF
	scrollCtrlU
	scrollCtrlY
	scrollZCarat
	scrollZPlus
)

// errNotOnScreen is smScroll's failure when the cursor is not on the screen,
// which nvi's vs_sm_scroll fails without a message. It happens after z with a
// window size shrinks the map away from the cursor (z3+), or after a GUI
// scroll; the refresh that follows brings the cursor back.
var errNotOnScreen = errors.New("cursor not on the screen")

// smScroll is vs_sm_scroll: scroll the map count rows for command cmd and
// return where the cursor goes. ok is false when the screen cannot move (nvi
// v_eof / v_sof), and nothing has changed then. keep is true when the cursor
// stays where it is. err is errNotOnScreen when the cursor is not on the
// screen, and nothing has changed then either.
func (s *screen) smScroll(count int, cmd scrollCmd) (to Pos, keep, ok bool, err error) {
	m := s.smap()
	smp, found := s.smCursor(m)
	if !found {
		return Pos{}, false, false, errNotOnScreen
	}
	switch cmd {
	case scrollCtrlB, scrollCtrlU, scrollCtrlY, scrollZCarat:
		to, keep, ok = s.smDown(count, cmd, smp)
	default:
		to, keep, ok = s.smUp(count, cmd, smp)
	}
	if !ok || keep {
		return to, keep, ok, nil
	}
	// At the start of a line go for the first nonblank, as historic vi did.
	if cmd != scrollCtrlE && cmd != scrollCtrlY && to.Col == 0 {
		to.Col = s.nviNonblank(to.Line)
	}
	return to, keep, ok, nil
}

// smUp is vs_sm_up: scroll the map toward the end of the file.
func (s *screen) smUp(count int, cmd scrollCmd, smp int) (Pos, bool, bool) {
	tm := s.tmap()
	if s1 := s.smNext(tm); s1.lno > tm.lno && !s.lineExists(s1.lno) {
		if cmd == scrollCtrlE || cmd == scrollZPlus || smp == s.mapH()-1 {
			return Pos{}, false, false
		}
		cur := s.smap()[smp]
		if s1 := s.smNext(cur); s1.lno > cur.lno && !s.lineExists(s1.lno) {
			return Pos{}, false, false
		}
	}

	cursorSet := false
	var ssmp int
	if s.isSmall() {
		if count >= s.rows || cmd == scrollCtrlF {
			// Compress the map and repaint; the cursor goes to the top row.
			s1 := s.tmap()
			s2 := s1
			s.mapRows = s.minMapRows
			for ; count > 0; count-- {
				s2 = s.smNext(s1)
				if s2.lno != s1.lno && !s.lineExists(s2.lno) {
					break
				}
				s1 = s2
			}
			s.smFillBottomAt(s2)
			h := s.hmap()
			return Pos{Line: h.lno, Col: s.rowCol(h)}, false, true
		}
		// Open up the map one row per line scrolled; the cursor moves down
		// with its row.
		var found bool
		ssmp, found = s.smCursor(s.smap())
		cursorSet = cmd == scrollCtrlE || !found
		for ; count > 0 && s.mapRows != s.rows; count-- {
			tm := s.tmap()
			if s1 := s.smNext(tm); tm.lno != s1.lno && !s.lineExists(s1.lno) {
				break
			}
			s.mapRows++
			if !cursorSet {
				ssmp++
			}
		}
		if !cursorSet && count == 0 {
			a := s.smap()[ssmp]
			return Pos{Line: a.lno, Col: s.rowCol(a)}, false, true
		}
		if count == 0 {
			return Pos{}, true, true
		}
	}

	echanged, zset := false, false
	last := s.mapH() - 1
	for ; count > 0; count-- {
		tm := s.tmap()
		if s1 := s.smNext(tm); tm.lno != s1.lno && !s.lineExists(s1.lno) {
			break
		}
		s.sm1up()
		switch cmd {
		case scrollCtrlE:
			if smp > 0 {
				smp--
			} else {
				echanged = true
			}
		case scrollZPlus:
			if zset {
				if smp > 0 {
					smp--
				}
			} else {
				smp = last
				zset = true
			}
		}
	}
	if cursorSet {
		return Pos{}, true, true
	}
	m := s.smap()
	switch cmd {
	case scrollCtrlE:
		if !echanged {
			return Pos{}, true, true
		}
		// The cursor was pushed off the top: keep it near its column on
		// the new top row (vs_colpos of the row's offset plus rcm % cols).
		a := m[smp]
		return Pos{Line: a.lno, Col: s.colAtDisplay(a.lno, s.forcedRowCol(a))}, false, true
	case scrollCtrlF:
		if count == 0 {
			smp = 0
			break
		}
		fallthrough
	case scrollCtrlD:
		// Move the cursor toward the end of the file by the rows not
		// scrolled, over rows that exist.
		for ; count > 0; count-- {
			if smp == last || !s.lineExists(m[smp+1].lno) {
				break
			}
			smp++
		}
	case scrollZPlus:
		// z+ puts the cursor on the first new line.
	}
	a := m[smp]
	return Pos{Line: a.lno, Col: s.rowCol(a)}, false, true
}

// smDown is vs_sm_down: scroll the map toward the start of the file.
func (s *screen) smDown(count int, cmd scrollCmd, smp int) (Pos, bool, bool) {
	atSOF := func() bool { return s.top == 1 && s.topSub == 0 }
	if atSOF() && (cmd == scrollCtrlY || cmd == scrollZCarat || smp == 0) {
		return Pos{}, false, false
	}

	cursorSet := cmd == scrollCtrlY
	if s.isSmall() {
		if count >= s.rows || cmd == scrollCtrlB {
			// Compress the map and repaint; the cursor goes to the bottom row.
			s1 := s.hmap()
			s2 := s1
			s.mapRows = s.minMapRows
			for ; count > 0; count-- {
				var ok bool
				if s2, ok = s.smPrev(s1); !ok {
					return Pos{}, false, false
				}
				if s2.lno == 1 && s2.sub == 0 {
					break
				}
				s1 = s2
			}
			s.setHmap(s2)
			s.smFillTopOOB()
			return s.smPositionBottom(), false, true
		}
		// Open up the map one row per line scrolled; the cursor moves up
		// with its row.
		ssmp, found := s.smCursor(s.smap())
		cursorSet = cmd == scrollCtrlY || !found
		for ; count > 0 && s.mapRows != s.rows; count-- {
			if atSOF() {
				break
			}
			s.mapRows++
			s.sm1down()
		}
		if !cursorSet && count == 0 {
			a := s.smap()[ssmp]
			return Pos{Line: a.lno, Col: s.rowCol(a)}, false, true
		}
		if count == 0 {
			return Pos{}, true, true
		}
	}

	ychanged, zset := false, false
	last := s.mapH() - 1
	for ; count > 0; count-- {
		if atSOF() {
			break
		}
		s.sm1down()
		switch cmd {
		case scrollCtrlY:
			if smp < last {
				smp++
			} else {
				ychanged = true
			}
		case scrollZCarat:
			if zset {
				if smp < last {
					smp++
				}
			} else {
				smp = 0
				zset = true
			}
		}
	}
	if cmd != scrollCtrlY && cursorSet {
		return Pos{}, true, true
	}
	m := s.smap()
	switch cmd {
	case scrollCtrlB:
		if count == 0 {
			// The cursor goes to the last row of the screen that exists.
			for smp = last; smp > 0; smp-- {
				if s.lineExists(m[smp].lno) {
					break
				}
			}
			break
		}
		fallthrough
	case scrollCtrlU:
		if count < smp {
			smp -= count
		} else {
			smp = 0
		}
	case scrollCtrlY:
		if !ychanged {
			return Pos{}, true, true
		}
		a := m[smp]
		return Pos{Line: a.lno, Col: s.colAtDisplay(a.lno, s.forcedRowCol(a))}, false, true
	case scrollZCarat:
		// z^ puts the cursor on the first new line.
	}
	a := m[smp]
	return Pos{Line: a.lno, Col: s.rowCol(a)}, false, true
}

// forcedRowCol is the display column a ^E or ^Y that pushed the cursor off
// the screen keeps it near on row a: the row's first column plus sp->rcm %
// cols (vs_sm_up / vs_sm_down: the SMAP entry's coff with leftright, its
// (soff - 1) * cols without).
func (s *screen) forcedRowCol(a rowAddr) int {
	if s.leftright() {
		return s.leftCol + s.desiredCol%max(s.cols, 1)
	}
	return a.sub*s.cols + s.desiredCol%max(s.cols, 1)
}

// smPositionBottom is vs_sm_position(sp, rp, 0, P_BOTTOM): the bottom row of
// the map, or the last row of the file when the file ends on the screen.
func (s *screen) smPositionBottom() Pos {
	m := s.smap()
	i := len(m) - 1
	if !s.lineExists(m[i].lno) {
		last := s.lineCount()
		for ; m[i].lno > last && i > 0; i-- {
		}
	}
	return Pos{Line: m[i].lno, Col: s.rowCol(m[i])}
}

// paintPosition is section 6 of nvi's vs_paint (vi/vs_refresh.c): move the
// map so the cursor is on the screen. An on-screen cursor leaves it alone; a
// line within half a screen of an edge scrolls to it; a farther one is put in
// the middle, or the start or end of the file goes to the edge of the screen
// when that is near. Finally a cursor on a wrapped line cut off at the top or
// bottom of the screen scrolls the rest of the way in ("adjust").
func (s *screen) paintPosition() {
	lno := s.cursor.Line

	// 6a: small screens grow toward their full size before they scroll.
	if s.isSmall() {
		h, t := s.hmap(), s.tmap()
		switch {
		case lno < h.lno:
			lcnt := s.smNlines(h, lno, s.rows)
			if lcnt <= s.halfScreen() {
				for ; lcnt > 0 && s.mapRows != s.rows; lcnt-- {
					s.mapRows++
					s.sm1down()
				}
			} else {
				s.mapRows = s.minMapRows
				s.smFillFill(lno)
				s.paintAdjust()
				return
			}
		case lno > t.lno:
			lcnt := s.smNlines(t, lno, s.rows)
			if lcnt <= s.halfScreen() {
				for ; lcnt > 0 && s.mapRows != s.rows; lcnt-- {
					s.mapRows++
				}
			} else {
				s.mapRows = s.minMapRows
				s.smFillFill(lno)
				s.paintAdjust()
				return
			}
		}
	}

	half := s.halfText()
	h := s.hmap()
	if lno >= h.lno {
		// 6b: line down, or the current screen.
		t := s.tmap()
		if lno <= t.lno {
			s.paintAdjust()
			return
		}
		if lcnt := s.smNlines(t, lno, half); lcnt < half {
			for ; lcnt > 0; lcnt-- {
				s.sm1up()
			}
			s.paintAdjust()
			return
		}
		s.paintBottom(lno)
		return
	}

	// 6d: line up.
	if lcnt := s.smNlines(h, lno, half); lcnt < half {
		if s.lineExists(h.lno) {
			for ; lcnt > 0; lcnt-- {
				s.sm1down()
			}
			s.paintAdjust()
			return
		}
		s.paintBottom(lno)
		return
	}
	if s.smNlines(rowAddr{1, 0}, lno, half) < half {
		s.smFillTop(1)
	} else {
		s.smFillMiddle(lno)
	}
	s.paintAdjust()
}

// paintBottom is vs_paint's "bottom" label: within half a screen of the end
// of the file, put the last line at the bottom; otherwise lno in the middle.
func (s *screen) paintBottom(lno int64) {
	last := s.lineCount()
	if s.smNlines(rowAddr{lno, 0}, last+1, s.mapH()) < s.halfText() {
		s.smFillBottom(last)
	} else {
		s.smFillMiddle(lno)
	}
	s.paintAdjust()
}

// paintAdjust is vs_paint's "adjust" label: when the cursor line is cut off
// at the top or bottom of the screen and the cursor's own row is not shown,
// scroll by rows until it is, or refill the map when that is more than half
// a screen away.
func (s *screen) paintAdjust() {
	if s.leftright() {
		return // nvi skips this for leftright; section 7e shifts instead
	}
	lno := s.cursor.Line
	h, t := s.hmap(), s.tmap()
	if lno != h.lno && lno != t.lno {
		return
	}
	cnt := s.cursorSub()
	half := s.halfText()
	if lno == h.lno && cnt < h.sub {
		if h.sub-cnt > half {
			s.topSub = cnt
		} else {
			for s.topSub > cnt && s.top == lno {
				s.sm1down()
			}
		}
	}
	t = s.tmap()
	if lno == t.lno && cnt > t.sub {
		if cnt-t.sub > half {
			s.smFillBottomAt(rowAddr{lno, cnt})
		} else {
			for t.lno == lno && cnt > t.sub {
				s.sm1up()
				t = s.tmap()
			}
		}
	}
}
