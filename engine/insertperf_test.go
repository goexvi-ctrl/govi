package engine

import (
	"crypto/sha256"
	"fmt"
	"math/rand/v2"
	"runtime"
	"strings"
	"testing"
)

// Insert-mode cost and undo behaviour. Typing used to copy the whole line
// several times per keystroke and keep a before-image of it per keystroke in
// the undo log, so typing a line of length L cost O(L^2) time and memory. The
// undo log now folds repeated edits of one line into one record and the store
// grows the line in place; these tests pin the observable behaviour (the
// buffer after undo, redo, ., U) and bound the cost.

// insertScriptKey is one key of a generated script.
type insertScriptKey struct {
	ev   KeyEvent
	desc string
}

// genInsertScript builds a deterministic, insert-heavy key script: insert
// commands (i a A I o O), long runs of typed text, backspaces, ^W, <Enter>,
// arrow keys (which move inside the line, so the next text goes mid-line),
// <Esc>, and command-mode u, ., U, x, j, k, 0, $.
func genInsertScript(rng *rand.Rand, n int) []insertScriptKey {
	var keys []insertScriptKey
	add := func(ev KeyEvent, d string) { keys = append(keys, insertScriptKey{ev, d}) }
	r := func(c rune) { add(KeyEvent{Rune: c}, string(c)) }
	for len(keys) < n {
		r([]rune("iaAIoO")[rng.IntN(6)])
		for k := rng.IntN(6); k >= 0; k-- {
			for j := rng.IntN(300); j >= 0; j-- {
				r(rune('a' + rng.IntN(26)))
				if rng.IntN(9) == 0 {
					r(' ')
				}
			}
			switch rng.IntN(6) {
			case 0:
				add(KeyEvent{Key: KeyBackspace}, "<BS>")
			case 1:
				add(KeyEvent{Rune: 'w', Mods: ModCtrl}, "^W")
			case 2:
				add(KeyEvent{Key: KeyEnter}, "<CR>")
			case 3:
				for j := rng.IntN(20); j >= 0; j-- {
					add(KeyEvent{Key: KeyLeft}, "<Left>")
				}
			case 4:
				add(KeyEvent{Key: KeyRight}, "<Right>")
			}
		}
		add(KeyEvent{Key: KeyEscape}, "<Esc>")
		for k := rng.IntN(4); k >= 0; k-- {
			r([]rune("u.Uxjk0$uu")[rng.IntN(10)])
		}
	}
	return keys
}

// TestLongInsertUndoRedo runs generated insert-heavy scripts and checks, at
// every <Esc>, that u restores exactly the buffer from before the insert and
// a second u (nvi's u toggles) restores exactly the buffer the insert
// produced. The scripts also exercise ., U and x between inserts. It hashes
// the buffer, cursor and viewport top after every key; the hash is logged so
// the transcript can be compared across builds (it was identical before and
// after the undo log started coalescing records and the store started growing
// lines in place).
func TestLongInsertUndoRedo(t *testing.T) {
	var seed strings.Builder
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&seed, "line %d with\ttab and some words\n", i)
	}
	for _, rs := range []uint64{1, 2, 3} {
		t.Run(fmt.Sprint(rs), func(t *testing.T) {
			e, _, _ := newTestEngine(t, seed.String())
			rng := rand.New(rand.NewPCG(rs, 99))
			keys := genInsertScript(rng, 6000)
			h := sha256.New()
			before := bufText(e)
			for i, k := range keys {
				if k.ev.Key != KeyEscape && e.scr.mode == ModeCommand && strings.ContainsRune("iaAIoO", k.ev.Rune) {
					before = bufText(e)
				}
				e.Input(k.ev)
				fmt.Fprintf(h, "%s\x00%s\x00%d.%d top %d\x00", k.desc, bufText(e), e.scr.cursor.Line, e.scr.cursor.Col, e.scr.top)
				if k.ev.Key != KeyEscape {
					continue
				}
				after := bufText(e)
				e.Input(KeyEvent{Rune: 'u'})
				if got := bufText(e); got != before {
					t.Fatalf("key %d: u after a long insert did not restore the buffer:\n got  %.200q\n want %.200q", i, got, before)
				}
				e.Input(KeyEvent{Rune: 'u'})
				if got := bufText(e); got != after {
					t.Fatalf("key %d: second u did not redo the insert:\n got  %.200q\n want %.200q", i, got, after)
				}
				fmt.Fprintf(h, "uu\x00%d.%d\x00", e.scr.cursor.Line, e.scr.cursor.Col)
			}
			t.Logf("transcript sha256 %x", h.Sum(nil))
		})
	}
}

// typeLongLine types n runes at the end of a new line through real insert
// mode and returns the bytes allocated while doing so.
func typeLongLine(t *testing.T, n int) uint64 {
	e, _, _ := newTestEngine(t, "a\nb\n")
	v := view{e.scr}
	drive(e, "o")
	var ms0, ms1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&ms0)
	for i := 0; i < n; i++ {
		e.Input(KeyEvent{Rune: rune('a' + i%26)})
		if i%64 == 0 {
			for lno := e.scr.top; lno <= e.scr.lineCount(); lno++ {
				v.Line(lno) // a frontend repaint
			}
		}
	}
	runtime.ReadMemStats(&ms1)
	drive(e, "\x1b")
	if got := e.scr.lineLen(2); got != n {
		t.Fatalf("typed line has %d runes, want %d", got, n)
	}
	drive(e, "u")
	if got := bufText(e); got != "a\nb" {
		t.Fatalf("undo after typing %d runes: %.80q", n, got)
	}
	return ms1.TotalAlloc - ms0.TotalAlloc
}

// TestTypingLongLineIsLinear bounds the bytes allocated while typing one long
// line. Copying the line per keystroke would allocate O(L^2) bytes: at L =
// 16000 that is gigabytes, and quadrupling L multiplies it by 16. The bound
// allows generous per-key overhead but not a per-key copy of the line.
func TestTypingLongLineIsLinear(t *testing.T) {
	if testing.Short() {
		t.Skip("allocation measurement")
	}
	small := typeLongLine(t, 4000)
	large := typeLongLine(t, 16000)
	t.Logf("allocated %d bytes for 4000 runes, %d for 16000", small, large)
	if perKey := large / 16000; perKey > 2048 {
		t.Fatalf("typing allocated %d bytes per key (line of 16000 runes); the line is being copied per keystroke", perKey)
	}
	if large > 8*small {
		t.Fatalf("allocation grew %.1fx for 4x the line length: quadratic", float64(large)/float64(small))
	}
}

// TestTypingRetainsLittle bounds what typing a long line leaves live: the
// buffer holds the line once and the undo log holds one record for the
// insert, not a copy per keystroke.
func TestTypingRetainsLittle(t *testing.T) {
	if testing.Short() {
		t.Skip("heap measurement")
	}
	const n = 20000
	e, _, _ := newTestEngine(t, "a\nb\n")
	var ms0, ms1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&ms0)
	drive(e, "o")
	for i := 0; i < n; i++ {
		e.Input(KeyEvent{Rune: rune('a' + i%26)})
	}
	drive(e, "\x1b")
	runtime.GC()
	runtime.ReadMemStats(&ms1)
	live := int64(ms1.HeapAlloc) - int64(ms0.HeapAlloc)
	t.Logf("live heap grew %d bytes typing %d runes", live, n)
	// The line itself is 4n bytes (twice that while the store's copy has
	// growth room, plus the undo record's after-image aliasing it); the dot
	// buffer and insert text hold a few words per key. A before-image per
	// keystroke would be 2n^2 bytes = 800 MB.
	if live > 200*n {
		t.Fatalf("typing %d runes left %d bytes live", n, live)
	}
	runtime.KeepAlive(e)
}
