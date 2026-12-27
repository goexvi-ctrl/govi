package tcell

import (
	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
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
// combining marks drawn on r; they take no column of their own. st is the
// style as the engine has it: tcell's takes 80 bytes, most of a frame.
type frameCell struct {
	comb string
	r    rune
	st   engine.Style
	cont bool
}

var blankFrameCell = frameCell{r: ' '}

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
	if f.flushed {
		f.frame, f.shown = f.shown, f.frame
		f.shownW, f.shownH = f.frameW, f.frameH
		f.flushed = false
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
func (f *Frontend) setCell(x, y int, r rune, st engine.Style) {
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
	c.comb += string(r)
}

// setContinuation marks (x, y) as the right half of the wide glyph composed at
// (x-1, y).
func (f *Frontend) setContinuation(x, y int) {
	if x < 0 || y < 0 || x >= f.frameW || y >= f.frameH {
		return
	}
	f.frame[y*f.frameW+x] = frameCell{r: ' ', cont: true}
}

// flushFrame copies the composed frame into tcell's back buffer, one Put per
// cell. A continuation cell gets continuationFill when tcell stored the glyph
// to its left as two cells wide; otherwise (the glyph did not fit at the end of
// a row, or tcell measures it narrower than the engine) it is a blank, as it
// was when paintNow cleared the screen first.
func (f *Frontend) flushFrame() {
	w := f.frameW
	f.scrollShown()
	f.flushed = true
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
				s += c.comb
			}
			_, cw := f.scr.Put(x, y, s, styleFor(c.st))
			wide = cw > 1
		}
	}
}

// minScrollGain is how many cells a scroll must save to be worth sending: the
// escape sequences for it are about 25 bytes, and a frame that saves little
// more than that is better drawn in place.
const minScrollGain = 64

// scrollShown looks for text that the frame about to be flushed shows some rows
// above or below where the last frame had it, and has the terminal move it, so
// that a one-line scroll or a deleted line does not send the whole screen
// again. It need not be right: flushFrame writes every cell afterwards, and
// tcell sends the ones that differ from what the terminal then shows.
func (f *Frontend) scrollShown() {
	if f.forceSync || f.shownW != f.frameW || f.shownH != f.frameH || len(f.shown) != len(f.frame) {
		return
	}
	scr, ok := f.scr.(interface{ Scroll(top, bottom, n int) bool })
	if !ok {
		return
	}
	w, h := f.frameW, f.frameH
	inPlace, onBlank := rowCosts(f.shown, f.frame, w, h)
	total := 0
	for _, c := range inPlace {
		total += c
	}
	if total <= minScrollGain {
		return // typing, or moving the cursor: nothing to gain
	}
	if top, bottom, n := findScroll(rowSums(f.shown, w, h), rowSums(f.frame, w, h), inPlace, onBlank); n != 0 {
		scr.Scroll(top, bottom, n)
	}
}

// rowSums returns a hash of the text of each row of a frame.
func rowSums(frame []frameCell, w, h int) []uint64 {
	sums := make([]uint64, h)
	for y := range sums {
		sum := uint64(14695981039346656037) // FNV-1a, a rune at a time
		for i := y * w; i < (y+1)*w; i++ {
			sum = (sum ^ uint64(frame[i].r)) * 1099511628211
		}
		sums[y] = sum
	}
	return sums
}

// rowCosts returns, for each row of frame now, how many cells have to be sent
// to draw it over the same row of was, and over a blank row. Blanks are not
// counted: most are at the end of a row and are erased all at once.
func rowCosts(was, now []frameCell, w, h int) (inPlace, onBlank []int) {
	inPlace, onBlank = make([]int, h), make([]int, h)
	for i := range now {
		if now[i].r != ' ' {
			onBlank[i/w]++
			if now[i].r != was[i].r {
				inPlace[i/w]++
			}
		}
	}
	return inPlace, onBlank
}

// findScroll finds the move of rows that saves the most drawing when a frame
// follows another: rows top through bottom up by n, or down by -n. n is 0 when
// no move saves enough. was and now are the rows' sums in the two frames, and
// inPlace and onBlank the costs of drawing them.
//
// A row that moves into place saves what it costs to draw in place, which is
// little if the rows are alike. A row in the region that is not the one wanted
// has to be drawn anew, taken here to cost as much as drawing it on a blank
// row, and so does a row left empty.
func findScroll(was, now []uint64, inPlace, onBlank []int) (top, bottom, n int) {
	h := len(now)
	best := minScrollGain
	for d := 1 - h; d < h; d++ {
		if d == 0 {
			continue
		}
		// Row y of the new frame is row y+d of the old one. Find the run of rows
		// with the greatest total saving.
		gain, start := 0, 0
		for y := max(0, -d); y < min(h, h-d); y++ {
			if gain <= 0 {
				gain, start = 0, y
			}
			gain += inPlace[y]
			if now[y] != was[y+d] {
				gain -= onBlank[y]
			}
			if gain <= best {
				continue
			}
			t, b := start, y+d // the region
			lo, hi := y+1, y+d // the rows left empty
			if d < 0 {
				t, b = start+d, y
				lo, hi = start+d, start-1
			}
			total := gain
			for e := lo; e <= hi; e++ {
				total += inPlace[e] - onBlank[e]
			}
			if total > best {
				top, bottom, n, best = t, b, d, total
			}
		}
	}
	return top, bottom, n
}
