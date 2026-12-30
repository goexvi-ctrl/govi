package engine

import (
	"math"
	"unicode"

	"golang.org/x/text/width"

	"govi/engine/buffer"
)

// numberGutter is the fixed width of the :set number line-number gutter, matching
// nvi's O_NUMBER_LENGTH (O_NUMBER_FMT "%7lu ": a 7-column right-justified number
// plus one trailing space). nvi reserves this width regardless of line count.
const numberGutter = 8

// GutterWidth returns the width of the line-number gutter, or 0 when numbering is
// off. It is shared by the engine's wrap/scroll math and the frontend so both
// agree on the text area width. lineCount is unused (the width is fixed, as in
// nvi) but kept in the signature for callers that pass it.
func GutterWidth(lineCount int64, number bool) int {
	if !number {
		return 0
	}
	return numberGutter
}

// Display layout helpers. The engine is authoritative over how buffer runes map
// to display cells (tab expansion, control-character representation, rune width)
// so every frontend renders identically. These are pure functions with no
// terminal dependency; frontends call DisplayCells to turn a DisplayLine into a
// flat run of styled cells to paint.

// runeWidth returns the number of display columns rune r occupies when it
// begins at display column col, given the tabstop. Tabs advance to the next
// tabstop unless list mode is on, in which case they occupy two columns (^I).
// Control characters render as a two-cell ^X form; East Asian wide and
// fullwidth runes (e.g. 日) occupy two columns; a combining mark occupies
// none (it draws on the preceding character); other runes occupy one. This is
// the editor's wcwidth equivalent and is independent of the rune's UTF-8 byte
// length (the buffer already holds decoded runes). A raw file byte that is not
// valid UTF-8 (buffer.RawByte) and a C1 control character (U+0080-U+009F)
// occupy four columns, \xNN, as in nvi. nvi's KEY_COL (common/conv.h) instead
// gives a zero-width character one column, and vs_line.c draws a space in
// front of it; the local nvi shows the mark's bytes, so govi draws it on the
// preceding character.
func runeWidth(r rune, col, tabstop int, list bool) int {
	switch {
	case r == '\t':
		if list {
			return 2
		}
		return tabstop - col%tabstop
	case r < 0x20:
		return 2 // ^A .. ^Z etc.
	case r == 0x7f:
		return 2 // ^?
	case r < 0x80:
		return 1 // printable ASCII: skip the East Asian width trie (hot path)
	case r < 0xa0:
		return 4 // a C1 control character, shown as \xNN
	case r >= rawByteRuneMin:
		if _, ok := buffer.RawByte(r); ok {
			return 4 // an undecodable file byte, shown as \xNN
		}
	}
	return GlyphWidth(r)
}

// combiningMark reports whether r is a nonspacing or enclosing mark
// (Unicode Mn or Me). It takes no column and is drawn on the preceding
// character. A spacing mark (Mc) keeps its column.
func combiningMark(r rune) bool {
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r)
}

// GlyphWidth returns the number of columns a printable rune takes on the
// screen: 0 for a combining mark, 2 for an East Asian wide or fullwidth
// character (e.g. 日), else 1. Frontends use it to lay out text the engine
// has already put in display form (the colon line, messages, ex output),
// where control characters and tabs no longer appear.
func GlyphWidth(r rune) int {
	if combiningMark(r) {
		return 0
	}
	if r < 0x1100 {
		return 1 // no wide characters below the Hangul Jamo block
	}
	switch width.LookupRune(r).Kind() {
	case width.EastAsianWide, width.EastAsianFullwidth:
		return 2
	}
	return 1
}

// ColonLayout lays msg out on rows w columns wide, the way a colon command
// wraps. nvi draws that line with vs_line (vi/vs_line.c): one screen of
// columns per row, and a wide character that does not fit is not split, it
// starts the next row. put, when not nil, is called for each character with
// its row (from 0), column and width. The return is the cell just past the
// text: the start of the next row when the text fills its last row, which is
// where the cursor sits. It is WalkDisplayString, named for this use.
func ColonLayout(msg string, w int, put func(x, y int, r rune, cw int)) (x, y int) {
	return WalkDisplayString(msg, w, put)
}

// isC1 reports whether r is a C1 control character, U+0080-U+009F. nvi
// shows one as \xNN, four columns (common/key.c v_key_name: iswprint is
// false and it is not below 0x20 or <del>).
func isC1(r rune) bool { return r >= 0x80 && r < 0xa0 }

// rawByteRuneMin is the first rune buffer.RawByte can accept; runeWidth tests
// it before the call so ordinary text takes no extra branch.
const rawByteRuneMin = buffer.RawByteBase + 0x80

// hexName returns the \xNN form nvi shows for a byte that is not a
// printable character (common/key.c v_key_name: "\\x" and two lowercase hex
// digits): a raw file byte or a C1 control character. It returns false for
// any other r.
func hexName(r rune) ([4]rune, bool) {
	var c byte
	if isC1(r) {
		c = byte(r)
	} else if b, ok := buffer.RawByte(r); ok {
		c = b
	} else {
		return [4]rune{}, false
	}
	const hex = "0123456789abcdef"
	return [4]rune{'\\', 'x', rune(hex[c>>4]), rune(hex[c&0xf])}, true
}

// KeyName returns how nvi shows the character r (common/key.c v_key_name,
// without the noprint, print and octal options): ^X for a control
// character, ^? for <del>, \xNN for a C1 control character or a raw file
// byte, else r itself.
func KeyName(r rune) string { return exCharName(r) }

// FormatRawBytes returns runes as a string with each raw-byte rune and C1
// control character written as \xNN and everything else unchanged (ex :print
// output).
func FormatRawBytes(runes []rune) string {
	out := make([]rune, 0, len(runes))
	for _, r := range runes {
		if nm, ok := hexName(r); ok {
			out = append(out, nm[:]...)
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

// DisplayStringColumns returns how many terminal columns string s occupies when
// drawn left-to-right with the given tabstop (control characters as ^X, wide
// runes as two columns).
func DisplayStringColumns(s string, tabstop int) int {
	col := 0
	for _, r := range s {
		col += runeWidth(r, col, tabstop, false)
	}
	return col
}

// WalkDisplayString lays s out on rows of width columns. s is text already
// in display form (a colon line, a message): tabs and controls are gone, and
// a wide rune takes GlyphWidth columns. put, when not nil, is called for each
// rune with its row (from 0), column, and column width (0 for a combining
// mark, at its base character's cell). A rune that does not
// fit on the rest of a row goes to column 0 of the next row; a rune wider
// than the row is drawn at column 0 anyway. The return is the cell just past
// the text, which is column 0 of the next row when the text fills its last
// row. width < 1 is treated as 1.
func WalkDisplayString(s string, width int, put func(x, y int, r rune, cw int)) (x, y int) {
	if width < 1 {
		width = 1
	}
	baseX, baseY, have := 0, 0, false
	for _, r := range s {
		cw := GlyphWidth(r)
		if cw == 0 {
			// A combining mark draws on the preceding character: put is
			// called with width 0 and that character's cell. A mark with
			// nothing before it is dropped.
			if have && put != nil {
				put(baseX, baseY, r, 0)
			}
			continue
		}
		if x+cw > width && x > 0 {
			x, y = 0, y+1
		}
		if put != nil {
			put(x, y, r, cw)
		}
		baseX, baseY, have = x, y, true
		x += cw
	}
	if x >= width {
		x, y = 0, y+1
	}
	return x, y
}

// makeDisplayLine builds a DisplayLine from logical buffer runes, computing the
// per-rune display width using the given tabstop and list option. Text aliases
// the caller's slice and must be treated as read-only by the frontend.
func makeDisplayLine(runes []rune, tabstop int, list bool) DisplayLine {
	return makeDisplayLineP(runes, tabstop, list, nil)
}

// makeDisplayLineP is makeDisplayLine with the noprint option's characters
// (ps, nil when there are none) shown in their \xNN form.
func makeDisplayLineP(runes []rune, tabstop int, list bool, ps *PrintSet) DisplayLine {
	return makeDisplayLineF(runes, tabstop, list, ps, rowFold{})
}

// makeDisplayLineF is makeDisplayLineP for a line folded onto screen rows as
// f describes (see rowFold); the zero rowFold is one unbroken row.
func makeDisplayLineF(runes []rune, tabstop int, list bool, ps *PrintSet, f rowFold) DisplayLine {
	widths := appendFoldWidths(make([]int32, 0, len(runes)), runes, 0, tabstop, list, ps, f)
	return DisplayLine{Text: runes, Widths: widths, List: list, Print: ps}
}

// rowFold describes how a line folds onto the rows of a screen, nvi's
// historic line-folding display (vi/vs_line.c, vi/vs_relative.c vs_columns
// TAB_RESET): first is the number of text columns on a line's first row (the
// screen width less the number gutter), rest the number on each later row.
// The column count starts again at 0 on every row, so tab stops are measured
// from the start of the row, and a <tab> that reaches the right margin is cut
// there: the next character starts at column 0 of the next row. Any other
// character that does not fit goes on with its remaining columns on the next
// row. The zero rowFold is one unbroken row (an unfolded width, ex output).
// The colon line folds the same way in FormatColonLine.
type rowFold struct{ first, rest int }

func (f rowFold) on() bool { return f.first > 0 && f.rest > 0 }

// foldPos returns the column within its row, and that row's width, at which
// a character would start after w columns of a line folded by f.
func foldPos(w int, f rowFold) (col, rowW int) {
	if !f.on() {
		return w, 0
	}
	if w < f.first {
		return w, f.first
	}
	return (w - f.first) % f.rest, f.rest
}

// appendFoldWidths appends the display widths of runes to widths, the runes
// following start columns of the line, as folded by f.  A folded <tab> is cut
// at the right margin, so it is never wider than a row (up to 500 columns);
// an unfolded one is as wide as the tabstop, which nvi does not limit, and is
// held as up to MaxInt32 columns, far more than any screen shows.
func appendFoldWidths(widths []int32, runes []rune, start, tabstop int, list bool, ps *PrintSet, f rowFold) []int32 {
	col, rowW := foldPos(start, f)
	for _, r := range runes {
		w := runeWidthP(r, col, tabstop, list, ps)
		switch {
		case !f.on():
			col += w
		case r == '\t' && !list && col+w >= rowW:
			// The tab is cut at the right margin (nvi TAB_RESET).
			w = rowW - col
			col, rowW = 0, f.rest
		default:
			col += w
			for col >= rowW {
				col -= rowW
				rowW = f.rest
			}
		}
		widths = append(widths, int32(min(w, math.MaxInt32)))
	}
	return widths
}

// PrintSet holds the noprint and octal options for the display (nvi
// common/key.c v_key_name): a character listed in noprint is shown as a
// control character is (^X) if it is one, else as \xNN, or as \ooo with
// octal set. A <tab> is a control character: it still expands to the tabstop (nvi
// vs_line.c handles it before the character name). With octal set, a C1
// control character and a raw file byte, which are always shown by name, are
// shown as \ooo too (D451, D566).
// A nil *PrintSet is an empty noprint with nooctal.
type PrintSet struct {
	NoPrint []rune
	Octal   bool
}

// name returns the cells a noprint character, or with octal set a C1 control
// character or a raw file byte, is shown as, or false when r is neither (or is a control
// character, which already shows as ^X).
func (ps *PrintSet) name(r rune) ([]rune, bool) {
	if ps == nil || r < 0x20 || r == 0x7f {
		return nil, false
	}
	for _, c := range ps.NoPrint {
		if c == r {
			return ps.byteName(r), true
		}
	}
	if ps.Octal {
		if _, ok := hexName(r); ok {
			return ps.byteName(r), true
		}
	}
	return nil, false
}

// byteName returns nvi's name for the low byte of r (v_key_name): \xNN, or
// \ooo with octal set.
func (ps *PrintSet) byteName(r rune) []rune {
	b := r & 0xff // nvi names the low byte of the character
	if ps.Octal {
		return []rune{'\\', rune('0' + b>>6&3), rune('0' + b>>3&7), rune('0' + b&7)}
	}
	const hex = "0123456789abcdef"
	return []rune{'\\', 'x', rune(hex[b>>4]), rune(hex[b&0xf])}
}

// expand returns runes with each noprint character replaced by its name, for
// the ex print commands (nvi ex_prchars names every character).
func (ps *PrintSet) expand(runes []rune) []rune {
	if ps == nil {
		return runes
	}
	out := make([]rune, 0, len(runes))
	for _, r := range runes {
		if nm, ok := ps.name(r); ok {
			out = append(out, nm...)
			continue
		}
		out = append(out, r)
	}
	return out
}

// runeWidthP is runeWidth with the noprint characters of ps taken into
// account.
func runeWidthP(r rune, col, tabstop int, list bool, ps *PrintSet) int {
	if ps != nil {
		if nm, ok := ps.name(r); ok {
			return len(nm)
		}
	}
	return runeWidth(r, col, tabstop, list)
}

// DisplayLineWidth returns the total display width of dl, including the trailing
// $ when list mode is on and the cursor's cell of the line being typed.
func DisplayLineWidth(dl DisplayLine) int {
	w := 0
	for _, n := range dl.Widths {
		w += int(n)
	}
	if dl.List {
		w++
	}
	if dl.InputCell {
		w++
	}
	return w
}

// Numbered-wrap layout. With :set number, nvi draws the 8-column gutter once,
// on a line's FIRST screen row, and lets continuation rows use the full
// screen width starting at column 0 (vs_screens counts the gutter in the
// line's total display columns and divides by the full width). The engine's
// row math and every frontend must share this layout, so it lives here. With
// gutter 0 it degenerates to plain uniform wrapping. A gutter is clamped to
// cols-1 so every row advances at least one text cell.

// WrapRowCount returns the number of screen rows a line of w display columns
// occupies at screen width cols with a number gutter of g columns.
func WrapRowCount(w, cols, g int) int {
	if cols < 1 {
		cols = 1
	}
	if g > cols-1 {
		g = cols - 1
	}
	if g < 0 {
		g = 0
	}
	if w <= 0 {
		return 1
	}
	return (g + w + cols - 1) / cols
}

// WrapCellPos maps text display column d of a line to the screen row within
// the line and the screen x column (gutter included) where it is drawn.
func WrapCellPos(d, cols, g int) (row, x int) {
	if cols < 1 {
		cols = 1
	}
	if g > cols-1 {
		g = cols - 1
	}
	if g < 0 {
		g = 0
	}
	return (g + d) / cols, (g + d) % cols
}

// WrapRowStart returns the text display column of the first cell shown on
// screen row `row` of a line (0 for the first row).
func WrapRowStart(row, cols, g int) int {
	if row <= 0 {
		return 0
	}
	if cols < 1 {
		cols = 1
	}
	if g > cols-1 {
		g = cols - 1
	}
	if g < 0 {
		g = 0
	}
	return row*cols - g
}

// Cell is one display cell produced from a DisplayLine: the glyph to paint and
// its style. Tabs and control characters expand into multiple Cells. Comb
// holds combining marks drawn on this cell; they take no column of their own.
type Cell struct {
	Comb  []rune
	Rune  rune
	Style Style
}

// lastGlyph is the index of the last cell that holds a glyph, skipping the
// blank continuation of a wide character. -1 when cells is empty or holds
// only continuations.
func lastGlyph(cells []Cell) int {
	for i := len(cells) - 1; i >= 0; i-- {
		if cells[i].Rune != 0 {
			return i
		}
	}
	return -1
}

// DisplayCells expands a DisplayLine into the flat sequence of cells a frontend
// paints left to right, applying tab expansion and control-character
// representation. List mode shows tabs as ^I and appends a trailing $.
func DisplayCells(dl DisplayLine) []Cell { return displayCells(dl, 0, len(dl.Text), math.MaxInt) }

// DisplayCellsRange returns the cells of dl that cover columns [from, to): the
// cells of a very long line take many times the memory of its text, and only
// those on the screen are drawn. cells[0] is column base, which is from or, when
// a character straddles it, a little less; there may be cells after to as well.
// base+len(cells) is at most to only when the line ends there.
func DisplayCellsRange(dl DisplayLine, from, to int) (cells []Cell, base int) {
	i := 0
	for ; i < len(dl.Text); i++ {
		w := int(dl.Widths[i])
		if base+w > from {
			break
		}
		base += w
	}
	if base == 0 {
		i = 0 // with the marks at the start of the line, which wait for a base
	}
	return displayCells(dl, i, len(dl.Text), to-base), base
}

// VisibleCells is DisplayCellsRange for a line drawn on at most rows rows after
// the first skip, which are above the screen. The first row of the line has
// firstW columns of text and the others cols.
func VisibleCells(dl DisplayLine, skip, rows, firstW, cols int) (cells []Cell, base int) {
	from := 0
	if skip > 0 {
		from = firstW + (skip-1)*cols
	}
	return DisplayCellsRange(dl, from, from+rows*max(firstW, cols))
}

// displayCells returns the cells of runes [i1, i2) of dl, and the $ of list
// mode when i2 is its end. It stops after a character when it has limit cells.
// Rune i1 is not a combining mark, unless it is the first of the line.
func displayCells(dl DisplayLine, i1, i2, limit int) []Cell {
	cells := make([]Cell, 0, min(i2-i1, max(limit, 0))+1)
	var pending []rune // combining marks waiting for a base character
	col := 0
	for i := i1; i < i2; i++ {
		r := dl.Text[i]
		if len(cells) >= limit && dl.Widths[i] > 0 {
			return cells
		}
		st := styleAt(dl.Spans, i)
		if nm, ok := dl.Print.name(r); ok {
			for _, c := range nm {
				cells = append(cells, Cell{Rune: c, Style: st})
			}
			if k := lastGlyph(cells); k >= 0 && len(pending) > 0 {
				cells[k].Comb = append(cells[k].Comb, pending...)
				pending = nil
			}
			col += len(nm)
			continue
		}
		if combiningMark(r) {
			// Width 0: draw on the preceding glyph. A mark before any
			// glyph waits for the next one (a leading mark has no column).
			// A mark listed in noprint was named above and is not reached.
			if k := lastGlyph(cells); k >= 0 {
				cells[k].Comb = append(cells[k].Comb, r)
			} else {
				pending = append(pending, r)
			}
			continue
		}
		switch {
		case r == '\t':
			if dl.List {
				cells = append(cells, Cell{Rune: '^', Style: st})
				cells = append(cells, Cell{Rune: 'I', Style: st})
				col += 2
			} else {
				w := int(dl.Widths[i])
				for k := 0; k < w; k++ {
					cells = append(cells, Cell{Rune: ' ', Style: st})
				}
				col += w
			}
		case r < 0x20:
			cells = append(cells, Cell{Rune: '^', Style: st})
			cells = append(cells, Cell{Rune: r + 0x40, Style: st})
			col += 2
		case r == 0x7f:
			cells = append(cells, Cell{Rune: '^', Style: st})
			cells = append(cells, Cell{Rune: '?', Style: st})
			col += 2
		default:
			if nm, ok := hexName(r); ok {
				// An undecodable file byte: four cells, \xNN.
				for _, c := range nm {
					cells = append(cells, Cell{Rune: c, Style: st})
				}
				col += 4
				if k := lastGlyph(cells); k >= 0 && len(pending) > 0 {
					cells[k].Comb = append(cells[k].Comb, pending...)
					pending = nil
				}
				continue
			}
			// A rune may occupy more than one column (East Asian wide). Emit the
			// glyph followed by continuation cells (Rune == 0) so the flat cell
			// list length equals the line's display width. Leading marks that
			// had no base of their own draw on this glyph.
			w := int(dl.Widths[i])
			if w < 1 {
				w = 1
			}
			cells = append(cells, Cell{Rune: r, Comb: pending, Style: st})
			pending = nil
			for k := 1; k < w; k++ {
				cells = append(cells, Cell{Rune: 0, Style: st})
			}
			col += w
		}
		if len(pending) > 0 {
			if k := lastGlyph(cells); k >= 0 {
				cells[k].Comb = append(cells[k].Comb, pending...)
				pending = nil
			}
		}
	}
	if dl.InputCell && i2 == len(dl.Text) {
		cells = append(cells, Cell{Rune: ' ', Style: StyleNormal})
	}
	if dl.List && i2 == len(dl.Text) {
		cells = append(cells, Cell{Rune: '$', Style: StyleNormal})
	}
	return cells
}

// FormatVisibleControls renders tabs and control characters in ^X form (as in
// :list output, without the trailing $).
func FormatVisibleControls(runes []rune) string {
	out := make([]rune, 0, len(runes)*2)
	for _, r := range runes {
		switch {
		case r == '\t':
			out = append(out, '^', 'I')
		case r < 0x20:
			out = append(out, '^', r+0x40)
		case r == 0x7f:
			out = append(out, '^', '?')
		default:
			if nm, ok := hexName(r); ok {
				out = append(out, nm[:]...)
				continue
			}
			out = append(out, r)
		}
	}
	return string(out)
}

// FormatColonLine renders the in-progress colon/ex command line. Control
// characters appear in ^X form; tabs expand to tab stops unless list is set.
//
// width is the screen width the line folds onto, the same rule as a buffer
// line (nvi vi/vs_line.c, TAB_OFF / TAB_RESET): the column starts again at 0
// on every row, so tab stops are measured from the start of the row, and a
// tab that reaches the right margin is cut there. Only the spaces that fit
// on the row are emitted, so a tabstop larger than the screen does not
// allocate a tabstop's worth of spaces. width <= 0 keeps one unbroken row,
// for a caller that does not know the screen.
func FormatColonLine(runes []rune, tabstop int, list bool, width int) string {
	out := make([]rune, 0, len(runes)*2)
	col := 0
	// emit appends one display glyph and keeps col as the column the next
	// glyph will start on, wrapping the same way WalkDisplayString does.
	// The flat string has no row markers; the wrap is implied by the widths.
	emit := func(r rune) {
		cw := GlyphWidth(r)
		if width > 0 && col > 0 && col+cw > width {
			col = 0
		}
		out = append(out, r)
		col += cw
		if width > 0 && col >= width {
			col = 0
		}
	}
	for _, r := range runes {
		switch {
		case r == '\t' && !list:
			if width > 0 && col >= width {
				col = 0
			}
			// tabstop - col%tabstop is in 1..tabstop. Compare against the
			// room left on the row without adding, so a tabstop near
			// MaxInt cannot overflow.
			n := tabstop - col%tabstop
			if width > 0 && n > width-col {
				n = width - col
			}
			for i := 0; i < n; i++ {
				emit(' ')
			}
		case r == '\t':
			emit('^')
			emit('I')
		case r < 0x20:
			emit('^')
			emit(r + 0x40)
		case r == 0x7f:
			emit('^')
			emit('?')
		default:
			if nm, ok := hexName(r); ok {
				for _, c := range nm {
					emit(c)
				}
				continue
			}
			emit(r)
		}
	}
	return string(out)
}

// FormatListLine formats buffer runes for ex :list output (and :print/:number
// when the list option is set): tabs and control characters in ^X form, plus a
// trailing $.
func FormatListLine(runes []rune) string {
	if len(runes) == 0 {
		return "$"
	}
	return FormatVisibleControls(runes) + "$"
}

// DisplayColumn returns the display column (0-based) at which logical rune
// index col begins, accounting for tab/control expansion. A col at or past the
// end of the line returns the column just past the last cell (not including the
// list-mode trailing $).
func DisplayColumn(dl DisplayLine, col int) int {
	if col < 0 {
		return 0
	}
	out := 0
	for i := 0; i < col && i < len(dl.Widths); i++ {
		out += int(dl.Widths[i])
	}
	return out
}

// CursorDisplayColumn returns where the cursor should appear for logical rune
// index col. In command mode the cursor sits on the last display cell of the
// character (nvi vs_line.c: scno-1); in insert/replace it sits on the first
// (scno-chlen).
func CursorDisplayColumn(dl DisplayLine, col int, mode Mode) int {
	start := DisplayColumn(dl, col)
	if col < 0 || col >= len(dl.Widths) {
		return start
	}
	w := int(dl.Widths[col])
	if mode == ModeInsert || mode == ModeReplace {
		return start
	}
	// A combining mark has no column. Command mode sits on the preceding
	// character; there is nothing to sit on before column 0.
	if w < 1 {
		if start > 0 {
			return start - 1
		}
		return 0
	}
	return start + w - 1
}

// baseColLeft returns the greatest index at or before col that is not a
// combining mark, or 0 when the line is empty or every rune up to col is one.
func baseColLeft(runes []rune, col int) int {
	if len(runes) == 0 {
		return 0
	}
	if col >= len(runes) {
		col = len(runes) - 1
	}
	if col < 0 {
		return 0
	}
	for col > 0 && combiningMark(runes[col]) {
		col--
	}
	return col
}

// prevBase returns the base character before col. ok is false when none
// remains (col is the first base, or the line starts with marks only up to col).
func prevBase(runes []rune, col int) (int, bool) {
	for i := col - 1; i >= 0; i-- {
		if !combiningMark(runes[i]) {
			return i, true
		}
	}
	return col, false
}

// nextBase returns the next base character after col. ok is false when col
// is the last base; the returned index is then len(runes), past any trailing
// marks, so an operator can take the whole grapheme.
func nextBase(runes []rune, col int) (int, bool) {
	for i := col + 1; i < len(runes); i++ {
		if !combiningMark(runes[i]) {
			return i, true
		}
	}
	return len(runes), false
}

// snapCommandCol moves a command-mode cursor off a combining mark onto the
// base it belongs to, or onto the next base when the line starts with marks.
func snapCommandCol(runes []rune, col int) int {
	if col < 0 || col >= len(runes) || !combiningMark(runes[col]) {
		return col
	}
	if base := baseColLeft(runes, col); !combiningMark(runes[base]) {
		return base
	}
	for i := col; i < len(runes); i++ {
		if !combiningMark(runes[i]) {
			return i
		}
	}
	return col
}

func styleAt(spans []Span, i int) Style {
	for _, s := range spans {
		if i >= s.Start && i < s.End {
			return s.Style
		}
	}
	return StyleNormal
}
