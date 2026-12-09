package tcell

import (
	tc "github.com/gdamore/tcell/v2"
)

// Frame composition. paintNow draws the whole screen into f.frame and present
// then copies every cell into tcell's back buffer exactly once. tcell's
// CellBuffer.Put marks a cell for redraw whenever the new content differs from
// the content it currently holds, so painting over a Clear()ed buffer made every
// non-blank cell differ (from the cleared space) and re-sent all visible text on
// every frame. Writing each cell once with its final content lets tcell's diff
// against what the terminal shows send only the cells that actually changed.

// frameCell is one composed cell. cont marks the right half of a wide glyph
// (the engine's DisplayCells continuation cell, Rune == 0). comb holds
// combining marks drawn on r; they take no column of their own.
type frameCell struct {
	r    rune
	comb []rune
	st   tc.Style
	cont bool
}

var blankFrameCell = frameCell{r: ' ', st: tc.StyleDefault}

// continuationFill is what flushFrame stores in the column covered by the right
// half of a wide glyph. tcell does not draw that column while the glyph to its
// left is wide (its draw loop steps over it), so the value is never shown; it
// only has to stay the same from frame to frame, so the cell is not marked for
// redraw, and must not be a plain space: the goexvi-ctrl tcell fork erases a
// dirty trailing run of blank cells with clr_eol, and a space here would start
// that erase on the glyph's right half, which a terminal may treat as erasing
// the whole glyph.
const continuationFill = "\u00a0"

// beginFrame resets the frame to a blank w x h screen.
func (f *Frontend) beginFrame(w, h int) {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	n := w * h
	if cap(f.frame) < n {
		f.frame = make([]frameCell, n)
	}
	f.frame = f.frame[:n]
	f.frameW, f.frameH = w, h
	for i := range f.frame {
		f.frame[i] = blankFrameCell
	}
}

// setCell composes rune r with style st at (x, y). Later writes to the same
// cell replace earlier ones (an overlay drawn over the buffer); coordinates
// outside the frame are ignored.
func (f *Frontend) setCell(x, y int, r rune, st tc.Style) {
	if x < 0 || y < 0 || x >= f.frameW || y >= f.frameH {
		return
	}
	if r == 0 {
		r = ' '
	}
	f.frame[y*f.frameW+x] = frameCell{r: r, st: st}
}

// addComb draws combining mark r on the cell at (x, y).
func (f *Frontend) addComb(x, y int, r rune) {
	if x < 0 || y < 0 || x >= f.frameW || y >= f.frameH {
		return
	}
	c := &f.frame[y*f.frameW+x]
	c.comb = append(c.comb, r)
}

// setContinuation marks (x, y) as the right half of the wide glyph composed at
// (x-1, y).
func (f *Frontend) setContinuation(x, y int) {
	if x < 0 || y < 0 || x >= f.frameW || y >= f.frameH {
		return
	}
	f.frame[y*f.frameW+x] = frameCell{r: ' ', st: tc.StyleDefault, cont: true}
}

// flushFrame copies the composed frame into tcell's back buffer, one Put per
// cell. A continuation cell gets continuationFill when tcell stored the glyph
// to its left as two cells wide; otherwise (the glyph did not fit at the end of
// a row, or tcell measures it narrower than the engine) it is a blank, as it
// was when paintNow cleared the screen first.
func (f *Frontend) flushFrame() {
	w := f.frameW
	for y := 0; y < f.frameH; y++ {
		row := f.frame[y*w : (y+1)*w]
		wide := false // tcell stored the previous column's glyph as two cells
		for x := range row {
			c := &row[x]
			if c.cont && wide {
				f.scr.Put(x, y, continuationFill, tc.StyleDefault)
				wide = false
				continue
			}
			s := string(c.r)
			if len(c.comb) > 0 {
				s = string(append([]rune{c.r}, c.comb...))
			}
			_, cw := f.scr.Put(x, y, s, c.st)
			wide = cw > 1
		}
	}
}
