package engine

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

// sliceGLines is the plain-slice :g line list gLines replaced: every edit
// walks the whole list. It is the model the tests check gLines against.
type sliceGLines []int64

func (m sliceGLines) inserted(at int64) {
	for i, ln := range m {
		if ln >= at {
			m[i] = ln + 1
		}
	}
}

func (m sliceGLines) deleted(at int64) {
	for i, ln := range m {
		switch {
		case ln == at:
			m[i] = -1
		case ln > at:
			m[i] = ln - 1
		}
	}
}

// TestGLinesMatchesSliceModel covers G-33: the lazy :g line list gives the
// same line for every entry as the plain slice did, across random line
// inserts and deletes anywhere in the file.
func TestGLinesMatchesSliceModel(t *testing.T) {
	rng := rand.New(rand.NewPCG(33, 1))
	for round := range 300 {
		nlines := int64(1 + rng.IntN(40))
		var start []int64
		for ln := int64(1); ln <= nlines; ln++ {
			if rng.IntN(3) == 0 {
				start = append(start, ln)
			}
		}
		g := newGLines(start)
		m := sliceGLines(slices.Clone(start))
		for step := range 60 {
			if nlines > 0 && rng.IntN(2) == 0 {
				at := 1 + rng.Int64N(nlines)
				g.deleted(at)
				m.deleted(at)
				nlines--
			} else {
				at := 1 + rng.Int64N(nlines+1)
				g.inserted(at)
				m.inserted(at)
				nlines++
			}
			if got := g.Lines(); !slices.Equal(got, []int64(m)) {
				t.Fatalf("round %d step %d: got %v, want %v", round, step, got, m)
			}
		}
	}
	if (*gLines)(nil).Lines() != nil {
		t.Errorf("nil gLines: Lines not nil")
	}
}

// TestGlobalLinearTime covers G-33: :g/./d and :g/./t. on a large file run in
// about linear time. With the old list (every line edit scanned every match)
// :g/./d took about 5 s on 80000 lines and grew fourfold per doubling, so on
// 400000 lines it would take over two minutes; now it takes about half a
// second (a few seconds under the race detector), so the bound is generous.
func TestGlobalLinearTime(t *testing.T) {
	if testing.Short() {
		t.Skip("timing test")
	}
	for _, c := range []struct {
		cmd      string
		n, lines int64
	}{
		{"g/./d", 400000, 1}, // the empty file still has one (empty) line
		{"g/./t.", 100000, 200000},
	} {
		e, _, _ := newTestEngine(t, strings.Repeat("x\n", int(c.n)))
		start := time.Now()
		if err := e.exExecute(c.cmd); err != nil {
			t.Fatalf("%s: %v", c.cmd, err)
		}
		if d := time.Since(start); d > 30*time.Second {
			t.Errorf("%s on %d lines took %v", c.cmd, c.n, d)
		}
		if got := e.scr.lineCount(); got != c.lines {
			t.Errorf("%s: %d lines, want %d", c.cmd, got, c.lines)
		}
	}
}

// BenchmarkGlobalDelete times :g/./d on 100000 lines (G-33).
func BenchmarkGlobalDelete(b *testing.B) {
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		e := benchEngine(b, 100000)
		b.StartTimer()
		if err := e.exExecute("g/./d"); err != nil {
			b.Fatal(err)
		}
	}
}
