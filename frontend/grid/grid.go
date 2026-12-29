// Package grid composes the engine's semantic View into a flat character grid:
// a rectangle of styled glyph cells plus a cursor position. It is the layout
// step shared by non-cell-addressable frontends (a GUI canvas, a golden
// renderer) that, unlike a terminal, must be handed an already-laid-out screen.
//
// All vi presentation logic — line wrapping, the line-number gutter, tilde
// filler, the status line, ex-mode transcript, pending-output overlays, and
// cursor placement (including the showmatch flash) — lives here, reusing the
// engine's display helpers so a GUI renders identically to the tcell terminal
// frontend. The grid has no terminal or GUI dependency.
package grid

import (
	"strconv"

	"govi/engine"
)

// Glyph is one cell of the composed screen: the rune to paint, combining
// marks drawn on it, and its style. A zero Rune is an empty cell (painted
// as background). Comb is empty when the cell has no combining marks.
type Glyph struct {
	Comb  []rune
	Rune  rune
	Style engine.Style
}

// Why a cell is in reverse video, for a host that does not draw every kind the
// same way. The grid sets them together with engine.StyleReverse; a reversed
// cell with neither is an error message.
const (
	// StyleSelected marks a cell the host's selection covers.
	StyleSelected engine.Style = 1 << 7
	// StyleDivider marks the text nvi writes in standout because the screen
	// is split or ex output begins: a pane's status line, the "+=+=" row and
	// the split screen's continue prompt.
	StyleDivider engine.Style = 1 << 6
)

const (
	selectedStyle = engine.StyleReverse | StyleSelected
	dividerStyle  = engine.StyleReverse | StyleDivider
)

// Grid is a Rows x Cols rectangle of glyphs in row-major order, with the cursor
// the frontend should draw. Rows includes the bottom status row.
type Grid struct {
	Rows, Cols    int
	Cells         []Glyph
	CursorX       int
	CursorY       int
	CursorVisible bool
}

// At returns the glyph at (x, y); out-of-range coordinates return an empty cell.
func (g *Grid) At(x, y int) Glyph {
	if x < 0 || y < 0 || x >= g.Cols || y >= g.Rows {
		return Glyph{}
	}
	return g.Cells[y*g.Cols+x]
}

func (g *Grid) set(x, y int, r rune, st engine.Style) {
	if x < 0 || y < 0 || x >= g.Cols || y >= g.Rows {
		return
	}
	g.Cells[y*g.Cols+x] = Glyph{Rune: r, Style: st}
}

// addComb draws combining mark r on the cell at (x, y). The mark takes no
// column; it belongs to the glyph already in the cell.
func (g *Grid) addComb(x, y int, r rune) {
	if x < 0 || y < 0 || x >= g.Cols || y >= g.Rows {
		return
	}
	c := &g.Cells[y*g.Cols+x]
	c.Comb = append(c.Comb, r)
}

// drawText paints a plain string left-aligned on row y in the default style.
func (g *Grid) drawText(s string, y int) {
	g.drawTextAt(s, 0, y, g.Cols, engine.StyleNormal)
}

// drawRow paints s, text in display form (the colon line, a message, ex
// output), on row y from column x0 in at most w columns, rune i in style
// style(i), and returns the column after the last rune drawn. A wide
// character takes two columns; the second is a continuation cell (Rune 0),
// blank, as in the text rows. One that would cross the right edge is not
// drawn.
func (g *Grid) drawRow(s string, x0, y, w int, style func(i int) engine.Style) int {
	x, i := 0, 0
	base := -1
	for _, r := range s {
		cw := engine.GlyphWidth(r)
		if cw == 0 {
			// A combining mark draws on the preceding glyph.
			if base >= 0 {
				g.addComb(x0+base, y, r)
			}
			i++
			continue
		}
		if x+cw > w {
			break
		}
		st := style(i)
		g.set(x0+x, y, r, st)
		if cw == 2 {
			g.set(x0+x+1, y, 0, st)
		}
		base = x
		x += cw
		i++
	}
	return x
}

// textRows is the number of buffer rows, reserving the bottom row for the
// status/message line (matching the terminal frontend's layout).
func textRows(rows int) int {
	if rows <= 1 {
		return 1
	}
	return rows - 1
}

// Selection is a half-open caret range [A, B) in buffer coordinates that the
// host wants drawn highlighted (reverse video). A and B may be given in either
// order.
type Selection struct {
	A, B engine.Pos
}

// Compose lays out view v into a rows x cols grid. rows is the full height
// including the status row.
func Compose(v engine.View, rows, cols int) Grid {
	return ComposeSel(v, rows, cols, nil)
}

// ComposeSel is Compose with an optional selection highlighted over the editor
// text.
func ComposeSel(v engine.View, rows, cols int, sel *Selection) Grid {
	if rows < 1 {
		rows = 1
	}
	if cols < 1 {
		cols = 1
	}
	g := Grid{Rows: rows, Cols: cols, Cells: make([]Glyph, rows*cols)}

	if v.Mode() == engine.ModeExText {
		g.composeExMode(v)
		return g
	}
	if v.Split() {
		// Multiple screens: draw each pane in its own row/column band, every pane
		// carrying its own status-line divider, with the cursor in the active pane.
		// This mirrors the terminal frontend's paintScreen so a GUI split renders
		// identically. The buffer selection is in the active screen's coordinates,
		// so it is applied only to the active pane.
		// A pane gets a divider only when another pane follows it inside
		// the layout, which ":set columns=N" can make narrower than the grid.
		layoutW := 0
		for _, sv := range v.Screens() {
			layoutW = max(layoutW, sv.Coff()+sv.Cols())
		}
		for _, sv := range v.Screens() {
			var paneSel *Selection
			if sv.Active() {
				paneSel = sel
			}
			g.composeScreen(sv, min(cols, layoutW), paneSel)
		}
	} else {
		g.composeEditor(v, sel)
	}
	// An ex-output overlay is drawn over the bottom of the buffer: a "+=+="
	// divider, the output lines, and a continue prompt on the last row, with the
	// buffer still visible above (nvi vs_msg).
	if out := v.PendingOutput(); out != nil {
		g.composeOverlay(v, out)
	}
	// A colon line wider than the window wraps and scrolls, as the terminal
	// frontend's wrapColonLine does. It runs after the overlay because the
	// terminal paints the overlay first and then scrolls both.
	g.wrapColonLine(v)
	return g
}

// layoutSize is the size the terminal frontend paints into (paintNow): each
// screen's own Cols and Rows, clamped to the grid. After :set columns or
// :set lines the engine has laid out at that size and the rest of the window
// stays blank. A view that reports no geometry uses the whole grid. A split
// display is the union of its panes.
func (g *Grid) layoutSize(v engine.View) (w, h int) {
	if !v.Split() {
		h, w = fitView(v, g.Rows, g.Cols)
		return w, h
	}
	w, h = g.Cols, g.Rows
	lw, lh := 1, 1
	for _, sv := range v.Screens() {
		lw = max(lw, sv.Coff()+sv.Cols())
		lh = max(lh, sv.Roff()+sv.Rows()+1)
	}
	return min(w, lw), min(h, lh)
}

// fitView clamps a window size to the screen the engine laid out, when the
// view reports one (Viewport Cols and Rows). A zero means the caller already
// gave the size to use, which is what the fake views in tests do. A split
// view is left alone: its panes are mapped in pane-local coordinates.
func fitView(v engine.View, rows, cols int) (int, int) {
	if rows < 1 {
		rows = 1
	}
	if cols < 1 {
		cols = 1
	}
	if v.Split() {
		return rows, cols
	}
	vp := v.Viewport()
	if vp.Cols > 0 && vp.Cols < cols {
		cols = vp.Cols
	}
	if vp.Rows > 0 && vp.Rows+1 < rows {
		rows = vp.Rows + 1
	}
	return rows, cols
}

// composeScreen draws one split pane (engine.ScreenView) into its band of the
// grid: the text rows at [roff, roff+rows), the line-number gutter, tilde and
// blank filler, the per-screen status/modeline divider at roff+rows (reverse
// video, like nvi's vs_modeline), the vertical-split '|' divider in the
// sacrificed column to its right, and -- for the active pane -- the cursor. It
// mirrors the terminal frontend's paintScreen so a GUI split renders the same.
// sel, if non-nil, highlights a buffer selection on this pane.
func (g *Grid) composeScreen(sv engine.ScreenView, termW int, sel *Selection) {
	roff := sv.Roff()
	coff := sv.Coff()
	rows := sv.Rows()
	cols := sv.Cols()
	statusRow := roff + rows

	gutter := engine.GutterWidth(sv.LineCount(), sv.Number())
	textW := cols - gutter
	if textW < 1 {
		textW = 1
	}
	vp := sv.Viewport()
	top := vp.Top
	mapRows := vp.MapRows
	if mapRows <= 0 || mapRows > rows {
		mapRows = rows
	}

	row := 0
	lno := top
	skip := vp.TopSub // rows of the top line above the screen
	for vp.LeftRight && row < mapRows && lno <= sv.LineCount() {
		dl := sv.Line(lno)
		ds, de := selSpan(dl, lno, sel)
		g.drawLeftRight(dl, lno, vp, coff, roff+row, cols, gutter, ds, de)
		row++
		lno++
	}
	for row < mapRows && lno <= sv.LineCount() {
		dl := sv.Line(lno)
		cells, base := engine.VisibleCells(dl, skip, mapRows-row, textW, cols)
		ds, de := selSpan(dl, lno, sel) // selected display-column interval
		// The gutter occupies the first row only; continuation rows start at
		// column 0 and span the full width (nvi draws the number once).
		i, first := 0, true
		for (i < base+len(cells) || first) && row < mapRows {
			w, x := textW, coff+gutter
			if !first {
				w, x = cols, coff
			}
			if skip > 0 {
				skip--
				i += w
				first = false
				continue
			}
			if gutter > 0 && first {
				g.drawGutter(lno, coff, roff+row, gutter)
			}
			for j := i; j < i+w && j < base+len(cells); j++ {
				c := &cells[j-base]
				st := c.Style
				if j >= ds && j < de {
					st |= selectedStyle
				}
				// Continuation cells (Rune == 0) follow a wide glyph; leave them
				// blank but advance the column so wrap math stays aligned.
				// Combining marks draw on the glyph's cell.
				if c.Rune != 0 {
					g.set(x, roff+row, c.Rune, st)
					for _, r := range c.Comb {
						g.addComb(x, roff+row, r)
					}
				} else if st&engine.StyleReverse != 0 {
					g.set(x, roff+row, ' ', st)
				}
				x++
			}
			i += w
			row++
			first = false
		}
		lno++
	}
	// Tilde filler for map rows past the end of the buffer (none on a
	// shifted leftright screen).
	for ; row < mapRows; row++ {
		if tildes(vp) {
			g.set(coff, roff+row, '~', engine.StyleNormal)
		}
	}
	// Blank filler below a reduced z[count] map.
	for ; row < rows; row++ {
		for x := 0; x < cols; x++ {
			g.set(coff+x, roff+row, ' ', engine.StyleNormal)
		}
	}

	g.drawStatus(sv, coff, statusRow, cols)

	// Vertical-split divider: a '|' in the sacrificed column to the right of this
	// pane, on the text rows only (nvi vs_vsplit). A full-width screen ends at the
	// terminal edge and gets none.
	if coff+cols < termW {
		for r := roff; r < statusRow; r++ {
			g.set(coff+cols, r, '|', engine.StyleNormal)
		}
	}

	if sv.Active() {
		g.placeCursorPane(sv, coff, roff, statusRow, gutter, cols, mapRows)
	}
}

// drawStatus draws a split pane's status/colon/message line at (coff, row), cols
// wide, as the inter-screen divider: the text is drawn in reverse video while
// the trailing pad stays normal, matching nvi's vs_modeline (standout text +
// clrtoeol). The blank divider column between vertically split screens is left
// untouched. All of the text but an error message is marked StyleDivider.
func (g *Grid) drawStatus(sv engine.ScreenView, coff, row, cols int) {
	msg, _ := sv.Message()
	inv := sv.MessageInverse()
	end := g.drawRow(msg, coff, row, cols, func(i int) engine.Style {
		if engine.InSpans(inv, i) {
			return engine.StyleReverse
		}
		return dividerStyle
	})
	for x := end; x < cols; x++ {
		g.set(coff+x, row, ' ', engine.StyleNormal)
	}
}

// placeCursorPane positions the cursor for the active split pane, offsetting the
// single-pane placeCursor math by the pane's row/column origin.
func (g *Grid) placeCursorPane(sv engine.ScreenView, coff, roff, statusRow, gutter, cols, mapRows int) {
	if sv.Mode() == engine.ModeExColon && !sv.SearchIncrCursor() {
		msg, _ := sv.Message()
		g.CursorX = coff + engine.DisplayStringColumns(engine.ColonCursorText(sv, msg), 8)
		g.CursorY = statusRow
		g.CursorVisible = true
		return
	}
	cur := sv.Cursor()
	if mp, ok := sv.MatchHighlight(); ok {
		cur = mp // showmatch: flash the cursor at the matching bracket
	}
	vp := sv.Viewport()
	top := vp.Top
	if cur.Line < top {
		// GUI scrolling can move the viewport below the cursor line; there is
		// no cell to draw the cursor on.
		g.CursorVisible = false
		return
	}

	y := -vp.TopSub // rows of the top line above the screen
	for ln := top; ln < cur.Line; ln++ {
		y += wrapRowsOf(vp, sv.Line(ln), cols, gutter)
	}
	var x int
	if vp.LeftRight {
		x = coff + leftRightCursor(sv.Line(cur.Line), cur.Col, sv.Mode(), vp, cols, gutter)
	} else {
		dx := engine.CursorDisplayColumn(sv.Line(cur.Line), cur.Col, sv.Mode())
		sub, sx := engine.WrapCellPos(dx, cols, gutter)
		y += sub
		x = coff + sx
	}

	if y < 0 || y >= mapRows {
		g.CursorVisible = false
		return
	}
	g.CursorX = x
	g.CursorY = roff + y
	g.CursorVisible = true
}

// divideStr is nvi's ex-output divider (vs_divider DIVIDESTR).
const divideStr = "+=+=+=+=+=+=+=+"

// composeOverlay overlays one page of command output on the current screen
// (the whole grid unless it is split; see engine.OutputBox): a divider in
// inverse video (only where the output begins), the lines, then a continue
// prompt on the screen's bottom row, as the terminal frontend does. Error
// messages are in inverse video, and so is the bottom row of a split screen.
//
// The ex input screen of an a/i/c typed from vi (PendingOutputInput) has the
// text line being typed on the last row, with the cursor at its end.
func (g *Grid) composeOverlay(v engine.View, lines []string) {
	prompt, first, input := v.PendingOutputPrompt(), v.PendingOutputFirst(), v.PendingOutputInput()
	inv := v.PendingOutputInverse()
	// The overlay sits in the laid-out screen, not the whole window: after
	// :set lines the continue prompt is on that screen's bottom row.
	lw, lh := g.layoutSize(v)
	x0, top0, bw, last, split := engine.OutputBox(v, lw, lh)
	// The block ends above the bottom row, which holds the continue prompt,
	// or the colon line when prompt == "".
	bottom := last - 1
	n := len(lines)
	sep := 0
	if first {
		sep = 1
	}
	top := bottom - (n + sep) + 1
	if top < top0 {
		top = top0
	}
	for y := top; y <= bottom; y++ {
		for x := 0; x < bw; x++ {
			g.set(x0+x, y, ' ', engine.StyleNormal) // clear the block row
		}
	}
	y := top
	if first && y <= bottom {
		g.drawTextAt(divideStr, x0, y, bw, dividerStyle)
		y++
	}
	skip := n - (bottom - y + 1)
	if skip < 0 {
		skip = 0
	}
	for i := skip; i < n && y <= bottom; i++ {
		var spans []engine.Span
		if i < len(inv) {
			spans = inv[i]
		}
		g.drawSpansAt(lines[i], x0, y, bw, spans)
		y++
	}
	if !input && prompt == "" {
		return // the colon line and its cursor are drawn as usual
	}
	for x := 0; x < bw; x++ {
		g.set(x0+x, last, ' ', engine.StyleNormal)
	}
	st := engine.StyleNormal
	if split && !input {
		st = dividerStyle
	}
	g.drawTextAt(prompt, x0, last, bw, st)
	// The cursor waits just after the prompt (nvi vs_wait), or at the end of
	// the text line being typed (on the '^' of a pending ^V).
	cur := prompt
	if input {
		cur = engine.ColonCursorText(v, prompt)
	}
	cx := engine.DisplayStringColumns(cur, 8)
	if !input && cx > bw-1 {
		cx = bw - 1
	}
	g.CursorX = x0 + cx
	g.CursorY = last
	g.CursorVisible = true
}

// drawSpansAt draws s on row y from column x0, at most w columns, the runes
// in spans in reverse video (an error message, nvi vs_output SA_INVERSE).
func (g *Grid) drawSpansAt(s string, x0, y, w int, spans []engine.Span) {
	g.drawRow(s, x0, y, w, func(i int) engine.Style {
		if engine.InSpans(spans, i) {
			return engine.StyleReverse
		}
		return engine.StyleNormal
	})
}

// drawTextAt draws s on row y from column x0, at most w columns, in style st.
func (g *Grid) drawTextAt(s string, x0, y, w int, st engine.Style) {
	g.drawRow(s, x0, y, w, func(int) engine.Style { return st })
}

// composeExMode renders ex (Q) mode the way a GUI equivalent of nvi's line
// terminal looks: the whole window is a scrolling transcript that grows
// downward, with the current input line (the ":" prompt plus what is being
// typed) immediately after the output -- not pinned to the bottom. When the
// content overflows, the oldest lines scroll off the top, and the cursor sits on
// the input line just after the prompt. An error message is in reverse video
// (nvi vs_msg in ex mode writes it in standout).
func (g *Grid) composeExMode(v engine.View) {
	prompt, _ := v.Message()
	transcript := v.ExTranscript()
	inv := v.ExTranscriptInverse()
	// A prompt that fills its row continues on the next, the same wrap as
	// the vi colon line. A short prompt is still one row, so the layout of
	// a one-line prompt is unchanged. The block stays top-anchored.
	_, py := engine.WalkDisplayString(prompt, g.Cols, nil)
	promptRows := py + 1
	if promptRows < 1 {
		promptRows = 1
	}
	total := len(transcript) + promptRows
	start := 0
	if total > g.Rows {
		start = total - g.Rows // overflow: show the tail (scroll up)
	}
	y := 0
	if start < len(transcript) {
		for i := start; i < len(transcript); i++ {
			if i < len(inv) && inv[i] {
				g.drawTextAt(transcript[i], 0, y, g.Cols, engine.StyleReverse)
			} else {
				g.drawText(transcript[i], y)
			}
			y++
		}
	}
	promptSkip := 0
	if start > len(transcript) {
		promptSkip = start - len(transcript)
	}
	cx, cy := engine.WalkDisplayString(prompt, g.Cols, func(x, row int, r rune, cw int) {
		if row < promptSkip {
			return
		}
		if cw == 0 {
			g.addComb(x, y+row-promptSkip, r)
			return
		}
		g.set(x, y+row-promptSkip, r, engine.StyleNormal)
		if cw == 2 {
			g.set(x+1, y+row-promptSkip, 0, engine.StyleNormal)
		}
	})
	if cur := engine.ColonCursorText(v, prompt); cur != prompt {
		// On the '^' of a pending ^V, as a tty shows it.
		cx, cy = engine.WalkDisplayString(cur, g.Cols, nil)
	}
	cy = y + cy - promptSkip
	if cy >= g.Rows {
		cy = g.Rows - 1
	}
	if cy < 0 {
		cy = 0
	}
	g.CursorX = cx
	g.CursorY = cy
	g.CursorVisible = true
}

// composeEditor draws the wrapped buffer text, gutter, tilde filler, status
// line, and positions the cursor. sel, if non-nil, is drawn highlighted.
// The text is drawn at the screen's own size (layoutSize), so :set columns
// and :set lines shrink the drawing the way the terminal does; cells outside
// that rectangle stay blank.
func (g *Grid) composeEditor(v engine.View, sel *Selection) {
	cols, layoutH := g.layoutSize(v)
	rows := textRows(g.Rows)
	if layoutH < g.Rows {
		rows = layoutH - 1
		if rows < 1 {
			rows = 1
		}
	}
	vp := v.Viewport()
	top := vp.Top
	mapRows := vp.MapRows
	if mapRows <= 0 || mapRows > rows {
		mapRows = rows
	}
	gutter := engine.GutterWidth(v.LineCount(), v.Number())
	textW := cols - gutter
	if textW < 1 {
		textW = 1
	}

	row := 0
	lno := top
	skip := vp.TopSub // rows of the top line above the screen
	for vp.LeftRight && row < mapRows && lno <= v.LineCount() {
		dl := v.Line(lno)
		ds, de := selSpan(dl, lno, sel)
		g.drawLeftRight(dl, lno, vp, 0, row, cols, gutter, ds, de)
		row++
		lno++
	}
	for row < mapRows && lno <= v.LineCount() {
		dl := v.Line(lno)
		cells, base := engine.VisibleCells(dl, skip, mapRows-row, textW, cols)
		ds, de := selSpan(dl, lno, sel) // selected display-column interval
		// The gutter occupies the first row only; continuation rows start at
		// column 0 and span the full width (nvi draws the number once).
		i, first := 0, true
		for (i < base+len(cells) || first) && row < mapRows {
			w, x := textW, gutter
			if !first {
				w, x = cols, 0
			}
			if skip > 0 {
				skip--
				i += w
				first = false
				continue
			}
			if gutter > 0 && first {
				g.drawGutter(lno, 0, row, gutter)
			}
			for j := i; j < i+w && j < base+len(cells); j++ {
				c := &cells[j-base]
				st := c.Style
				if j >= ds && j < de {
					st |= selectedStyle
				}
				// Continuation cells (Rune == 0) follow a wide glyph; the wide
				// rune is drawn at the leading cell, so leave these blank but keep
				// the column advancing so wrap math stays aligned.
				// Combining marks draw on the glyph's cell.
				if c.Rune != 0 {
					g.set(x, row, c.Rune, st)
					for _, r := range c.Comb {
						g.addComb(x, row, r)
					}
				} else if st&engine.StyleReverse != 0 {
					g.set(x, row, ' ', st)
				}
				x++
			}
			i += w
			row++
			first = false
		}
		lno++
	}
	// Tilde filler for map rows past the end of the buffer (none on a
	// shifted leftright screen).
	for ; row < mapRows; row++ {
		if tildes(vp) {
			g.set(0, row, '~', engine.StyleNormal)
		}
	}
	// Blank filler below a reduced z[count] map.
	for ; row < rows; row++ {
		for x := 0; x < cols; x++ {
			g.set(x, row, ' ', engine.StyleNormal)
		}
	}

	msg, _ := v.Message()
	g.drawSpansAt(msg, 0, rows, cols, v.MessageInverse())

	g.placeCursor(v, mapRows, rows, gutter, cols)
}

// wrapColonLine draws a colon line too long for the window over several rows,
// scrolling the grid up to make room, as the terminal frontend does. The
// command line is a text line on the bottom row (nvi vs_line, SC_TINPUT_INFO);
// when the cursor goes past the last column the screen scrolls and the line
// goes on below. The width is the window's, matching wrapColonLine, not the
// :set columns width. A line taller than the window keeps scrolling, so its
// start goes off the top and the cursor stays on the bottom row (D467). The
// grid keeps no state between frames, so unlike the terminal the rows go
// again when the line gets shorter.
func (g *Grid) wrapColonLine(v engine.View) {
	w, h := g.Cols, g.Rows
	if v.Mode() != engine.ModeExColon || v.Split() || w < 1 || h < 2 {
		return
	}
	msg, _ := v.Message()
	// The cursor is at the end, or on the '^' of a pending ^V, which then
	// needs no row of its own (D487).
	cx, endY := engine.ColonLayout(engine.ColonCursorText(v, msg), w, nil)
	k := endY
	if k <= 0 {
		return
	}
	// The line's first row goes on row top, above the grid when the line
	// is taller than it.
	sc := min(k, h-1)
	copy(g.Cells, g.Cells[sc*w:])
	top := h - 1 - k
	for i := (h - 1 - sc) * w; i < len(g.Cells); i++ {
		g.Cells[i] = Glyph{}
	}
	engine.ColonLayout(msg, w, func(x, y int, r rune, cw int) {
		if cw == 0 {
			g.addComb(x, top+y, r)
			return
		}
		g.set(x, top+y, r, engine.StyleNormal)
		if cw == 2 {
			g.set(x+1, top+y, 0, engine.StyleNormal)
		}
	})
	if v.SearchIncrCursor() {
		return
	}
	cy := top + endY
	if cy > h-1 {
		cy = h - 1
	}
	g.CursorX = cx
	g.CursorY = cy
	g.CursorVisible = true
}

func (g *Grid) drawGutter(lno int64, coff, row, gutter int) {
	label := strconv.FormatInt(lno, 10)
	pad := gutter - 1 - len(label)
	x := coff
	for i := 0; i < pad; i++ {
		g.set(x, row, ' ', engine.StyleNormal)
		x++
	}
	for _, r := range label {
		g.set(x, row, r, engine.StyleNormal)
		x++
	}
	g.set(x, row, ' ', engine.StyleNormal)
}

func (g *Grid) placeCursor(v engine.View, mapRows, statusRow, gutter, cols int) {
	if v.Mode() == engine.ModeExColon && !v.SearchIncrCursor() {
		msg, _ := v.Message()
		g.CursorX = engine.DisplayStringColumns(engine.ColonCursorText(v, msg), 8)
		g.CursorY = statusRow
		g.CursorVisible = true
		return
	}
	cur := v.Cursor()
	if mp, ok := v.MatchHighlight(); ok {
		cur = mp // showmatch: flash the cursor at the matching bracket
	}
	vp := v.Viewport()
	top := vp.Top
	if cur.Line < top {
		// GUI scrolling can move the viewport below the cursor line; there is
		// no cell to draw the cursor on.
		g.CursorVisible = false
		return
	}

	y := -vp.TopSub // rows of the top line above the screen
	for ln := top; ln < cur.Line; ln++ {
		y += wrapRowsOf(vp, v.Line(ln), cols, gutter)
	}
	var x int
	if vp.LeftRight {
		x = leftRightCursor(v.Line(cur.Line), cur.Col, v.Mode(), vp, cols, gutter)
	} else {
		dx := engine.CursorDisplayColumn(v.Line(cur.Line), cur.Col, v.Mode())
		sub, sx := engine.WrapCellPos(dx, cols, gutter)
		y += sub
		x = sx
	}

	if y < 0 || y >= mapRows {
		g.CursorVisible = false
		return
	}
	g.CursorX = x
	g.CursorY = y
	g.CursorVisible = true
}

// selSpan returns the half-open display-column interval [ds, de) of sel on the
// logical line lno, or (0, 0) if the line is not within the selection.
func selSpan(dl engine.DisplayLine, lno int64, sel *Selection) (int, int) {
	if sel == nil {
		return 0, 0
	}
	a, b := sel.A, sel.B
	if a.Line > b.Line || (a.Line == b.Line && a.Col > b.Col) {
		a, b = b, a
	}
	if lno < a.Line || lno > b.Line {
		return 0, 0
	}
	startCol := 0
	if lno == a.Line {
		startCol = a.Col
	}
	endCol := len(dl.Text)
	if lno == b.Line {
		endCol = b.Col
	}
	ds := engine.DisplayColumn(dl, startCol)
	de := engine.DisplayColumn(dl, endCol)
	if de < ds {
		de = ds
	}
	return ds, de
}

// Locate maps a screen cell (x, y) to the buffer caret position it sits on,
// inverting the editor layout (gutter, wrapping, scroll). It is the counterpart
// to composeEditor used by a GUI to turn a mouse click into a caret. A click
// past the last line returns the end of the last line.
func Locate(v engine.View, rows, cols, x, y int) engine.Pos {
	rows, cols = fitView(v, rows, cols)
	tr := textRows(rows)
	if y < 0 {
		y = 0
	}
	if y >= tr {
		y = tr - 1
	}
	// A cell left of the screen maps like column 0, one right of it like the
	// column just past the last (the caret after the row's last character), so
	// a drag that leaves the screen sideways stays on its row.
	x = min(max(x, 0), max(cols, 1))
	gutter := engine.GutterWidth(v.LineCount(), v.Number())

	vp := v.Viewport()
	row := -vp.TopSub // rows of the top line above the screen
	lno := vp.Top
	for lno <= v.LineCount() {
		dl := v.Line(lno)
		segs := wrapRowsOf(vp, dl, cols, gutter)
		for seg := 0; seg < segs; seg++ {
			if row == y && vp.LeftRight {
				x0, w := leftRightRow(vp, cols, gutter)
				gl := engine.LeftRightLayout(dl, vp.LeftCol, vp.Tabstop, w, true)
				return engine.Pos{Line: lno, Col: engine.LeftRightIndexAt(dl, gl, x-x0)}
			}
			if row == y {
				// Continuation rows carry no gutter: their cells map from
				// screen column 0 (nvi's once-per-line number layout).
				off := x
				if seg == 0 {
					off = x - gutter
				}
				dcol := engine.WrapRowStart(seg, cols, gutter) + off
				if dcol < 0 {
					dcol = 0
				}
				return engine.Pos{Line: lno, Col: caretRuneIndex(dl, dcol)}
			}
			row++
			if row >= tr {
				break
			}
		}
		if row >= tr {
			break
		}
		lno++
	}
	last := v.LineCount()
	return engine.Pos{Line: last, Col: len(v.Line(last).Text)}
}

// CellOf maps a buffer caret position to the screen cell it occupies, the
// inverse of Locate. visible reports whether the position is within the laid-out
// area; when false x and y are meaningless. A GUI uses this to place overlays
// (e.g. spelling squiggles) anchored to buffer positions.
func CellOf(v engine.View, rows, cols int, p engine.Pos) (x, y int, visible bool) {
	rows, cols = fitView(v, rows, cols)
	tr := textRows(rows)
	gutter := engine.GutterWidth(v.LineCount(), v.Number())
	vp := v.Viewport()
	top := vp.Top
	if p.Line < top {
		return 0, 0, false
	}
	row := -vp.TopSub // rows of the top line above the screen
	for lno := top; lno <= v.LineCount(); lno++ {
		dl := v.Line(lno)
		if lno == p.Line && vp.LeftRight {
			if row < 0 || row >= tr {
				return 0, 0, false
			}
			x0, w := leftRightRow(vp, cols, gutter)
			gl := engine.LeftRightLayout(dl, vp.LeftCol, vp.Tabstop, w, true)
			if len(gl) > 0 && p.Col < gl[0].Index {
				return 0, 0, false // scrolled off the left
			}
			x := engine.LeftRightCursorX(gl, p.Col, true)
			return x0 + x, row, x < w
		}
		if lno == p.Line {
			dcol := engine.DisplayColumn(dl, p.Col)
			sub, sx := engine.WrapCellPos(dcol, cols, gutter)
			yy := row + sub
			if yy < 0 || yy >= tr {
				return 0, 0, false
			}
			return sx, yy, true
		}
		row += wrapRowsOf(vp, dl, cols, gutter)
		if row >= tr {
			return 0, 0, false
		}
	}
	return 0, 0, false
}

// caretRuneIndex converts a display column to the caret rune index on dl: the
// index of the rune whose cell contains dcol, or len(runes) at/after the end.
func caretRuneIndex(dl engine.DisplayLine, dcol int) int {
	if dcol < 0 {
		dcol = 0
	}
	acc := 0
	for i, w := range dl.Widths {
		if w == 0 {
			continue // a combining mark belongs to the previous character
		}
		if dcol < acc+int(w) {
			return i
		}
		acc += int(w)
	}
	return len(dl.Widths)
}

// wrapRowsOf returns how many screen rows a display line occupies at screen
// width cols with a number gutter of g columns (drawn on the first row only):
// one on a leftright screen.
func wrapRowsOf(vp engine.Viewport, dl engine.DisplayLine, cols, g int) int {
	if vp.LeftRight {
		return 1
	}
	return engine.WrapRowCount(engine.DisplayLineWidth(dl), cols, g)
}

// tildes reports whether rows past the end of the file show a ~: not on a
// shifted leftright screen (nvi vs_line draws it only when no column is
// skipped).
func tildes(vp engine.Viewport) bool { return !vp.LeftRight || vp.LeftCol == 0 }

// leftRightRow returns where the text of a leftright row starts (after the
// line number, which only an unshifted row has) and how wide it is.
func leftRightRow(vp engine.Viewport, cols, gutter int) (x0, w int) {
	if engine.LeftRightGutter(vp.LeftCol) {
		return gutter, max(cols-gutter, 1)
	}
	return 0, max(cols, 1)
}

// leftRightCursor is the cursor's column on a leftright row.
func leftRightCursor(dl engine.DisplayLine, col int, mode engine.Mode, vp engine.Viewport, cols, gutter int) int {
	x0, w := leftRightRow(vp, cols, gutter)
	gl := engine.LeftRightLayout(dl, vp.LeftCol, vp.Tabstop, w, true)
	insert := mode == engine.ModeInsert || mode == engine.ModeReplace
	return x0 + min(engine.LeftRightCursorX(gl, col, insert), w-1)
}

// drawLeftRight draws line lno's one row of a leftright screen at (coff, y):
// the line number when the row is not shifted, then the characters
// engine.LeftRightLayout lays out. Cells of display columns [ds, de) of the
// whole line are selected.
func (g *Grid) drawLeftRight(dl engine.DisplayLine, lno int64, vp engine.Viewport, coff, y, cols, gutter, ds, de int) {
	x0, w := leftRightRow(vp, cols, gutter)
	if gutter > 0 && engine.LeftRightGutter(vp.LeftCol) {
		g.drawGutter(lno, coff, y, gutter)
	}
	for _, gg := range engine.LeftRightLayout(dl, vp.LeftCol, vp.Tabstop, w, true) {
		dcol := -1 // the list option's $ is never selected
		if gg.Index < len(dl.Text) {
			dcol = engine.DisplayColumn(dl, gg.Index)
		}
		for k, c := range gg.Cells {
			st := c.Style
			if dcol >= ds && dcol < de {
				st |= selectedStyle
			}
			x := coff + x0 + gg.X + k
			if c.Rune != 0 {
				g.set(x, y, c.Rune, st)
				for _, r := range c.Comb {
					g.addComb(x, y, r)
				}
			} else if st&engine.StyleReverse != 0 {
				g.set(x, y, ' ', st)
			}
		}
	}
}
