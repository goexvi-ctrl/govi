package engine

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"govi/engine/buffer"
	"govi/engine/undo"
)

func dlEqual(a, b DisplayLine) bool {
	if a.List != b.List || len(a.Text) != len(b.Text) || len(a.Widths) != len(b.Widths) {
		return false
	}
	for i := range a.Text {
		if a.Text[i] != b.Text[i] {
			return false
		}
	}
	for i := range a.Widths {
		if a.Widths[i] != b.Widths[i] {
			return false
		}
	}
	return true
}

// fuzzDisplayLine builds a line that exercises every runeWidth branch: tabs,
// control chars, DEL, plain ASCII, an accented (narrow non-ASCII) rune, and a
// wide CJK rune -- so a stale memo would show up as a width as well as a text
// mismatch.
func fuzzDisplayLine(rng *rand.Rand) []rune {
	palette := []rune{'a', 'b', ' ', '\t', '\x01', '\x1f', '\x7f', '世', 'é', 'Z'}
	n := rng.IntN(14)
	out := make([]rune, n)
	for i := range out {
		out[i] = palette[rng.IntN(len(palette))]
	}
	return out
}

// fuzzRune returns one rune from fuzzDisplayLine's palette.
func fuzzRune(rng *rand.Rand) rune {
	palette := []rune{'a', 'b', ' ', '\t', '\x01', '\x1f', '\x7f', '世', 'é', 'Z'}
	return palette[rng.IntN(len(palette))]
}

// TestDisplayMemoMatchesFresh drives the engine through random edits, undo, and
// tabstop/list option changes, and after every mutation checks that the
// memoized displayLine equals a freshly computed makeDisplayLine for every line.
// The memo is populated before each mutation, so any missed invalidation (stale
// text or widths after an edit, or after a tabstop/list change) is caught.
func TestDisplayMemoMatchesFresh(t *testing.T) {
	steps := 4000
	if testing.Short() {
		steps = 800
	}
	var seed strings.Builder
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&seed, "seed line %d\twith\ttabs and 世 wide\n", i)
	}
	e, _, _ := newTestEngine(t, seed.String())
	s := e.scr
	rng := rand.New(rand.NewPCG(99, 2024))

	verify := func(stepDesc string) {
		t.Helper()
		tab := s.opts.Int("tabstop")
		list := s.opts.Bool("list")
		n := s.store.Lines()
		for lno := int64(1); lno <= n; lno++ {
			got := s.displayLine(lno)
			fresh := makeDisplayLineF(cloneRunesEngine(s.lineRunes(lno)), tab, list, nil, s.rowFold())
			if !dlEqual(got, fresh) {
				t.Fatalf("memo stale after %s at line %d:\n memo  text=%q widths=%v list=%v\n fresh text=%q widths=%v list=%v",
					stepDesc, lno, string(got.Text), got.Widths, got.List,
					string(fresh.Text), fresh.Widths, fresh.List)
			}
		}
	}

	verify("init")
	for step := 0; step < steps; step++ {
		// Populate the memo for every line so a later staleness shows up.
		n := s.store.Lines()
		for lno := int64(1); lno <= n; lno++ {
			s.displayLine(lno)
		}

		switch rng.IntN(8) {
		case 0, 1, 2: // edit a line's content
			if n > 0 {
				lno := int64(rng.IntN(int(n))) + 1
				e.beginChange()
				s.setLine(lno, fuzzDisplayLine(rng))
				e.endChange()
			}
		case 3: // insert a line
			lno := int64(rng.IntN(int(n)+1)) + 1
			e.beginChange()
			s.insertLine(min64(lno, n+1), fuzzDisplayLine(rng))
			e.endChange()
		case 4: // delete a line
			if n > 1 {
				lno := int64(rng.IntN(int(n))) + 1
				e.beginChange()
				s.deleteLine(lno)
				e.endChange()
			}
		case 5: // toggle list (caught via dlList, not the gen)
			if s.opts.Bool("list") {
				e.RunEx("set nolist")
			} else {
				e.RunEx("set list")
			}
		case 6: // change tabstop (caught via dlTab, not the gen)
			e.RunEx(fmt.Sprintf("set tabstop=%d", 1+rng.IntN(8)))
		case 7: // undo (a content change that must bump the gen)
			e.RunEx("undo")
		}

		verify(fmt.Sprintf("step %d", step))
	}
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

// cloneRunesEngine copies a rune slice so the fresh DisplayLine does not alias
// the live buffer line (makeDisplayLine keeps the slice in Text).
func cloneRunesEngine(r []rune) []rune {
	out := make([]rune, len(r))
	copy(out, r)
	return out
}

// TestDisplayMemoIncremental is the companion of TestDisplayMemoMatchesFresh
// for the per-line invalidation: the memo is kept across edits and only the
// entries an edit touched are dropped (or, for a line that only grew at its
// end, extended). It runs change sets of several mixed mutations between
// checks (so one sync replays a run of journal entries), typing at the end of
// a line (the in-place Extend path and the memo's extension of a stale entry,
// also under :set list), undo and redo, a run longer than the log's journal,
// a second screen sharing the buffer and log (as the cedit window shares its
// history buffer), a log swapped under the screen without any reset, and a
// session-style Restore. After every step each screen's memo must match a
// fresh build for every line, including the memoized display width, and the
// scroll fast path must agree with the full visibility test.
func TestDisplayMemoIncremental(t *testing.T) {
	steps := 3000
	if testing.Short() {
		steps = 600
	}
	var seed strings.Builder
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&seed, "seed %d\tx 世\n", i)
	}
	e, _, _ := newTestEngine(t, seed.String())
	s := e.scr
	// A second view of the same buffer and log, like the cedit window.
	other := e.newSiblingScreen()
	other.store, other.log = s.store, s.log
	other.rows, other.cols, other.mapRows, other.minMapRows = s.rows, 23, s.rows, s.rows
	rng := rand.New(rand.NewPCG(7, 2026))

	verify := func(sc *screen, desc string) {
		t.Helper()
		tab := sc.opts.Int("tabstop")
		list := sc.opts.Bool("list")
		for lno := int64(1); lno <= sc.store.Lines(); lno++ {
			got := sc.displayLine(lno)
			fresh := makeDisplayLineF(cloneRunesEngine(sc.lineRunes(lno)), tab, list, nil, sc.rowFold())
			if !dlEqual(got, fresh) {
				t.Fatalf("memo stale after %s at line %d:\n memo  %q %v\n fresh %q %v",
					desc, lno, string(got.Text), got.Widths, string(fresh.Text), fresh.Widths)
			}
			if w, fw := sc.displayWidth(lno), DisplayLineWidth(fresh); w != fw {
				t.Fatalf("memo width %d, fresh %d after %s at line %d", w, fw, desc, lno)
			}
			if cap(got.Widths) != len(got.Widths) || cap(got.Text) != len(got.Text) {
				t.Fatalf("handed-out DisplayLine has spare capacity after %s at line %d", desc, lno)
			}
		}
	}
	// checkVis compares the scroll fast path with the full test for the
	// current top and cursor, then for a random top and cursor.
	checkVis := func(sc *screen, desc string) {
		t.Helper()
		for k := 0; k < 2; k++ {
			n := sc.lineCount()
			if sc.top > n {
				sc.top = n
			}
			if sc.cursor.Line > n {
				sc.cursor.Line = n
			}
			fast := sc.cursorVisibleFast()
			c := sc.cursor.Line
			slow := c >= sc.top && c <= sc.bottomLine(sc.top)
			if fast != slow {
				t.Fatalf("visibility fast=%v full=%v after %s (top %d cursor %d)", fast, slow, desc, sc.top, c)
			}
			if k == 0 {
				sc.top = int64(rng.IntN(int(n))) + 1
				sc.cursor.Line = max(1, sc.top+int64(rng.IntN(15)-3))
			}
		}
	}
	randLine := func() int64 { return int64(rng.IntN(int(s.store.Lines()))) + 1 }
	typing := randLine() // the line insert-mode typing keeps extending

	mutate := func() string {
		switch rng.IntN(7) {
		case 0, 1, 2: // type a run at the end of a line
			if rng.IntN(4) == 0 {
				typing = randLine()
			}
			for k := rng.IntN(20); k >= 0; k-- {
				s.extendLine(typing, []rune{fuzzRune(rng)})
			}
			return "extend"
		case 3:
			s.setLine(randLine(), fuzzDisplayLine(rng))
			return "set"
		case 4:
			s.insertLine(int64(rng.IntN(int(s.store.Lines())+1))+1, fuzzDisplayLine(rng))
			return "insert"
		case 5:
			if s.store.Lines() > 2 {
				s.deleteLine(randLine())
			}
			return "delete"
		default:
			s.appendLine(randLine(), fuzzDisplayLine(rng))
			return "append"
		}
	}

	for step := 0; step < steps; step++ {
		// Populate both memos (and the scroll memo) so staleness would show.
		for _, sc := range []*screen{s, other} {
			for lno := int64(1); lno <= sc.store.Lines(); lno++ {
				sc.displayLine(lno)
			}
			sc.cursorVisibleFast()
		}
		var desc string
		switch op := rng.IntN(20); {
		case op < 10: // one change set of several mutations
			e.beginChange()
			var parts []string
			for k := rng.IntN(5); k >= 0; k-- {
				parts = append(parts, mutate())
			}
			e.endChange()
			desc = strings.Join(parts, "+")
		case op < 13: // one keystroke's worth: a single extend of the cursor line
			e.beginChange()
			s.extendLine(typing, []rune{'a' + rune(rng.IntN(26))})
			e.endChange()
			desc = "type"
		case op == 13:
			s.log.Undo()
			desc = "undo"
		case op == 14:
			s.log.Redo()
			desc = "redo"
		case op == 15: // more changes than the journal holds
			e.beginChange()
			for k := 0; k < 1100; k++ {
				s.setLine(randLine(), fuzzDisplayLine(rng))
			}
			e.endChange()
			desc = "journal overflow"
		case op == 16:
			if s.opts.Bool("list") {
				e.RunEx("set nolist")
			} else {
				e.RunEx("set list")
			}
			desc = "toggle list"
		case op == 17:
			e.RunEx(fmt.Sprintf("set tabstop=%d", 1+rng.IntN(8)))
			desc = "tabstop"
		case op == 18: // swap in a new buffer and log behind the screens' backs
			var lines [][]rune
			for k := rng.IntN(30) + 1; k > 0; k-- {
				lines = append(lines, fuzzDisplayLine(rng))
			}
			store := buffer.NewMemFromLines(lines)
			log := undo.New(store)
			s.store, s.log = store, log
			other.store, other.log = store, log
			typing = 1
			desc = "swap log"
		default:
			s.log.Restore(s.log.Snapshot())
			desc = "restore"
		}
		if typing > s.store.Lines() {
			typing = s.store.Lines()
		}
		if typing < 1 {
			e.beginChange()
			s.insertLine(1, []rune("x"))
			e.endChange()
			typing = 1
		}
		for i, sc := range []*screen{s, other} {
			d := fmt.Sprintf("step %d %s (screen %d)", step, desc, i)
			verify(sc, d)
			checkVis(sc, d)
		}
	}
}

// TestScrollFastPathTypingWraps types at the end of the bottom line of the
// screen until it wraps past the last row, through real insert-mode keys. The
// scroll fast path reuses its row count while only the cursor line changes;
// once the line no longer fits it must report "not visible" so scrollFull
// scrolls, exactly as the full test would.
func TestScrollFastPathTypingWraps(t *testing.T) {
	e, _, _ := newTestEngine(t, "1\n2\n3\n4\n5\n6\n7\n8\n")
	e.Resize(6, 10) // 5 text rows + status
	s := e.scr
	drive(e, "4jA") // cursor on line 5, the bottom row
	if s.top != 1 || s.cursor.Line != 5 {
		t.Fatalf("setup: top %d cursor %d", s.top, s.cursor.Line)
	}
	for i := 0; i < 30; i++ {
		top := s.top
		drive(e, "x")
		c := s.cursor.Line
		if c < s.top || c > s.bottomLine(s.top) {
			t.Fatalf("after %d keys the cursor line %d is off screen (top %d)", i+1, c, s.top)
		}
		// Recheck from the pre-key top with a fresh memo: the fast path and
		// the full test must agree on whether line 5 still fit.
		saved := s.top
		s.top = top
		s.vis = visMemo{}
		fresh := s.cursorVisibleFast()
		full := c >= top && c <= s.bottomLine(top)
		s.top = saved
		if fresh != full {
			t.Fatalf("after %d keys: fast %v, full %v", i+1, fresh, full)
		}
	}
	if s.top == 1 {
		t.Fatalf("typing a line past the bottom row never scrolled")
	}
	drive(e, "\x1b")
	if got := s.lineRunes(5); string(got) != "5"+strings.Repeat("x", 30) {
		t.Fatalf("line 5 = %q", string(got))
	}
}
