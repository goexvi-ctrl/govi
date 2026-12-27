package engine

import (
	"math/rand/v2"
	"reflect"
	"testing"
)

// randomDisplayLine is a line of every kind of character the display treats
// in its own way.
func randomDisplayLine(rng *rand.Rand, fold bool) DisplayLine {
	kinds := []rune("ab\t\x01\x7f\u0085日😀\u0301\u20dd\xe9")
	kinds = append(kinds, 0x10FFFE, 'x', 'y')
	text := make([]rune, rng.IntN(40))
	for i := range text {
		text[i] = kinds[rng.IntN(len(kinds))]
	}
	var ps *PrintSet
	if rng.IntN(3) == 0 {
		ps = &PrintSet{NoPrint: []rune{'y', 0x301}}
	}
	var f rowFold
	if fold {
		f = rowFold{first: 5 + rng.IntN(10), rest: 9 + rng.IntN(10)}
	}
	dl := makeDisplayLineF(text, 1+rng.IntN(9), rng.IntN(3) == 0, ps, f)
	if n := len(text); n > 0 && rng.IntN(2) == 0 {
		a := rng.IntN(n)
		dl.Spans = []Span{{Start: a, End: a + 1 + rng.IntN(n-a), Style: StyleReverse}}
	}
	return dl
}

// DisplayCellsRange gives the cells DisplayCells does, for the columns asked
// for, whatever they cut.
func TestDisplayCellsRange(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for range 20_000 {
		dl := randomDisplayLine(rng, true)
		all := DisplayCells(dl)
		from := rng.IntN(len(all) + 5)
		to := from + rng.IntN(30)
		got, base := DisplayCellsRange(dl, from, to)
		if base > from || base+len(got) < min(to, len(all)) || base+len(got) > len(all) {
			t.Fatalf("%q [%d,%d): cells [%d,%d) of %d", string(dl.Text), from, to, base, base+len(got), len(all))
		}
		if want := all[base : base+len(got)]; len(got) > 0 && !reflect.DeepEqual(got, want) {
			t.Fatalf("%q [%d,%d): got %v, want %v", string(dl.Text), from, to, got, want)
		}
	}
}

// LeftRightLayout lays a row out as it did when it made the cells of the
// whole line first (layoutWhole).
func TestLeftRightLayoutVisible(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for range 20_000 {
		dl := randomDisplayLine(rng, false)
		off, tab, width := rng.IntN(50), 1+rng.IntN(9), 1+rng.IntN(30)
		if rng.IntN(3) == 0 {
			off = 0
		}
		dollar := rng.IntN(2) == 0
		got, want := LeftRightLayout(dl, off, tab, width, dollar), layoutWhole(dl, off, tab, width, dollar)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%q off %d tab %d width %d: got %v, want %v", string(dl.Text), off, tab, width, got, want)
		}
	}
}

func layoutWhole(dl DisplayLine, off, tabstop, width int, dollar bool) []LRGlyph {
	if width < 1 {
		width = 1
	}
	if tabstop < 1 {
		tabstop = 8
	}
	n := len(dl.Text)
	if n == 0 {
		if dollar && dl.List && off == 0 {
			return []LRGlyph{{Index: 0, X: 0, Cells: []Cell{{Rune: '$'}}}}
		}
		return nil
	}
	cells := DisplayCells(DisplayLine{Text: dl.Text, Widths: dl.Widths, Spans: dl.Spans, List: dl.List, Print: dl.Print})
	start := make([]int, n+1) // start[i]: the first cell of rune i in cells
	for i, w := range dl.Widths {
		start[i+1] = start[i] + int(w)
	}

	// Skip the columns scrolled off the left (vs_line "the hard way, for
	// leftright scrolling screens").
	i, inChar := 0, 0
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
		}
	}

	var out []LRGlyph
	x := 0
	for ; i < n; i, inChar = i+1, 0 {
		r := dl.Text[i]
		w := int(dl.Widths[i])
		if w == 0 {
			// A combining mark: it is drawn on the character before it
			// (DisplayCells put it there), and it takes no column.
			continue
		}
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
			g.Cells = cells[start[i]+inChar : start[i]+inChar+cw]
		}
		out = append(out, g)
		x += cw
		if x >= width {
			return out
		}
	}
	if dollar && dl.List {
		out = append(out, LRGlyph{Index: n, X: x, Cells: []Cell{{Rune: '$'}}})
	}
	return out
}
