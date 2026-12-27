package engine

// changeGhost is the text of an in-line change that is still shown while
// the replacement is typed over it.
//
// nvi does not delete the text of a change within one line (cw, c$, C, s,
// cf, ...) when the change starts: it copies the line into its input buffer,
// replaces the last character of the changed text with a '$' end mark, and
// overwrites the changed characters as the user types; what is left of
// them goes at <Esc> (vi/v_itxt.c v_change, TXT_EMARK | TXT_OVERWRITE;
// vi/v_txt.c txt_emark). So cw on "abc def" shows "ab$ def", and typing X
// shows "Xb$ def".
//
// govi deletes the changed text at once, as before; the ghost only puts what
// nvi would still show back into the displayed line, after the insert point.
// It is dropped when the input leaves the line (<CR>, an arrow key, ^T, ^D,
// <Esc>), as nvi's overwrite characters go at a <CR>. Characters erased
// while typing show the original text again, not what was typed (govi does
// not keep erased text drawn, D056).
type changeGhost struct {
	line   int64  // the line of the change
	anchor int    // rune column where the change starts
	text   []rune // the changed text, its last character turned into the end mark
	at     Pos    // the cursor the ghost was last valid for
	ins    int    // the insert point: at.Col, or after a ^V / ^X placeholder
}

// shown returns the runes displayed for line lno while a ghost is on it.
// It is shown only while the cursor is where the input left it, at the
// insert point on the line of the change.
func (g *changeGhost) shown(s *screen, lno int64) ([]rune, bool) {
	if g.text == nil || lno != g.line || s.cursor != g.at || s.mode != ModeInsert {
		return nil, false
	}
	line := s.lineView(lno)
	rest := g.rest(s, line)
	if len(rest) == 0 {
		return nil, false
	}
	col := clampIdx(g.ins, len(line))
	out := make([]rune, 0, len(line)+len(rest))
	out = append(out, line[:col]...)
	out = append(out, rest...)
	out = append(out, line[col:]...)
	return out, true
}

// rest returns the part of the ghost not yet typed over. As in nvi's
// txt_insch the typed text covers the changed text by display columns, not
// characters: a ^A typed over "abc" leaves "c" (the ghost holds one rune per
// cell, see changeGhostText).
func (g *changeGhost) rest(s *screen, line []rune) []rune {
	if g.anchor < 0 || g.ins < g.anchor || g.ins > len(line) {
		return nil
	}
	tab, list, ps := s.opts.Int("tabstop"), s.opts.Bool("list"), s.printSet()
	col := 0
	for _, r := range line[:g.anchor] {
		col += runeWidthP(r, col, tab, list, ps)
	}
	typed := 0
	for _, r := range line[g.anchor:g.ins] {
		w := runeWidthP(r, col, tab, list, ps)
		col += w
		typed += w
	}
	i := 0
	for ; i < len(g.text) && typed > 0; i++ {
		typed -= runeWidth(g.text[i], 0, tab, false)
	}
	return g.text[i:]
}

func (g *changeGhost) clear() { *g = changeGhost{} }

// changeGhostText returns the text a change of runes [c1, c2) of line lno
// shows before anything is typed: the cells the runes are drawn as (a
// <tab> as blanks, ^A as '^' and 'A'), the last cell replaced by the '$' end
// mark, as nvi's txt_emark keeps the line from shifting.
func (s *screen) changeGhostText(lno int64, c1, c2 int) []rune {
	dl := s.displayLine(lno)
	if c1 < 0 || c2 > len(dl.Text) || c1 >= c2 {
		return nil
	}
	lo, hi := DisplayColumn(dl, c1), DisplayColumn(dl, c2)
	cells, base := DisplayCellsRange(dl, lo, hi)
	var text []rune
	for _, c := range cells[lo-base : min(hi-base, len(cells))] {
		if c.Rune != 0 { // not the second cell of a wide character
			text = append(text, c.Rune)
		}
	}
	if len(text) == 0 {
		return nil
	}
	text[len(text)-1] = '$'
	return text
}

// startChangeGhost shows the changed text of an in-line change (see
// changeGhost); text is from changeGhostText, taken before the deletion.
func (m *vimode) startChangeGhost(e *Engine, lno int64, col int, text []rune) {
	s := e.scr
	if len(text) == 0 {
		s.ghost.clear()
		return
	}
	s.ghost = changeGhost{line: lno, anchor: col, text: text, at: s.cursor, ins: s.cursor.Col}
}

// trackChangeGhost follows the input after a key while a ghost is shown:
// it stays while the input goes on along the line of the change, and goes
// when the input leaves it or ends.
func (m *vimode) trackChangeGhost(e *Engine, ev KeyEvent) {
	s := e.scr
	g := &s.ghost
	if g.text == nil {
		return
	}
	leave := ev.Key == KeyEnter || ev.Key == KeyLeft || ev.Key == KeyRight ||
		ev.Key == KeyUp || ev.Key == KeyDown || ev.Rune == '\r' || ev.Rune == '\n' ||
		ev.Mods&ModCtrl != 0 && ev.Key == KeyNone && (ev.Rune == 't' || ev.Rune == 'd' || ev.Rune == 'j')
	// Once typed past the end mark, the change is all typed over: erasing
	// back does not bring the mark again (nvi's overwrite characters are
	// then the typed ones).
	ins := s.cursor.Col
	if m.phLen > 0 {
		ins = m.phCol + m.phLen // a pending ^V / ^X types over the change too
	}
	if leave || !m.inserting || s.cursor.Line != g.line || ins < g.anchor {
		g.clear()
		return
	}
	g.at, g.ins = s.cursor, ins
	if len(g.rest(s, s.lineView(g.line))) == 0 {
		g.clear()
	}
}
