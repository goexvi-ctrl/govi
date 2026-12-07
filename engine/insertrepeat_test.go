package engine

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"strings"
	"testing"
)

// Counted inserts (5ifoo<Esc>), ^@ and '.' after an insert used to put their
// text in one rune at a time through insertRune, copying the line per rune
// when inserting mid-line. insertRunes now splices the text in once, and a
// '.' replay hands runs of plain keys to typeRuns. These tests run random key
// scripts on two engines, one with insertRuneByRune set (the old path) and
// one without, and require identical state after every key.

// genRepeatScript builds a key script rich in counted inserts and dot
// repeats, with the keys that make insert mode do more than insert a rune:
// <Enter>, <BS>, ^W, ^U, ^T, ^D (with ^ and 0 before it), ^V, ^X hex, ^@,
// arrows, ')' and '}' (showmatch), tabs, abbreviation triggers and long runs
// (wrapmargin).
func genRepeatScript(rng *rand.Rand, n int) []insertScriptKey {
	var keys []insertScriptKey
	add := func(ev KeyEvent, d string) { keys = append(keys, insertScriptKey{ev, d}) }
	r := func(c rune) { add(KeyEvent{Rune: c}, string(c)) }
	ctrl := func(c rune) { add(KeyEvent{Rune: c, Mods: ModCtrl}, "^"+string(c)) }
	count := func() {
		switch rng.IntN(4) {
		case 0:
		case 1:
			r(rune('2' + rng.IntN(8)))
		default:
			for _, d := range fmt.Sprint(1 + rng.IntN(60)) {
				r(d)
			}
		}
	}
	text := []rune("abcxyz  hello wor.ld()}{^0teh\t")
	for len(keys) < n {
		count()
		switch rng.IntN(12) {
		case 0:
			r('c')
			r('w')
		case 1:
			r('C')
		default:
			r([]rune("iaAIoOsSRiaa")[rng.IntN(12)])
		}
		for k := rng.IntN(20); k >= 0; k-- {
			switch rng.IntN(40) {
			case 0:
				add(KeyEvent{Key: KeyBackspace}, "<BS>")
			case 1:
				ctrl('w')
			case 2:
				ctrl('u')
			case 3:
				ctrl('t')
			case 4:
				ctrl('d')
			case 5:
				ctrl('v')
				r(text[rng.IntN(len(text))])
			case 6:
				ctrl('x')
				r('4')
				r('1')
			case 7:
				add(KeyEvent{Rune: 0, Mods: ModCtrl}, "^@")
			case 8:
				add(KeyEvent{Key: KeyLeft}, "<Left>")
			case 9:
				if rng.IntN(4) == 0 {
					add(KeyEvent{Key: KeyEnter}, "<CR>")
				}
			case 10:
				add(KeyEvent{Key: KeyTab, Rune: '\t'}, "<Tab>")
			case 11, 12, 13:
				// 0^D / ^^D: the arming a run's last key leaves for ^D.
				if rng.IntN(2) == 0 {
					r(text[rng.IntN(len(text))])
				}
				r([]rune("0^")[rng.IntN(2)])
				ctrl('d')
			case 14, 15, 16:
				// Words with abbreviations defined, ended by a non-word rune.
				for _, c := range []string{"teh", "wor", "xteh"}[rng.IntN(3)] {
					r(c)
				}
				r([]rune(" .)")[rng.IntN(3)])
			default:
				r(text[rng.IntN(len(text))])
			}
		}
		add(KeyEvent{Key: KeyEscape}, "<Esc>")
		for k := rng.IntN(5); k >= 0; k-- {
			switch rng.IntN(9) {
			case 0, 1, 2:
				r('.')
			case 3:
				count()
				r('.')
			case 4:
				r('u')
			default:
				r([]rune("jk0$wbx")[rng.IntN(7)])
			}
		}
	}
	return keys
}

// insertState is what the two paths must agree on after each key.
func insertState(e *Engine) string {
	s, m := e.scr, e.vi
	return fmt.Sprintf("%q|%v|mode %v|top %d|ins %q|saved %q|carat %q ai %d|match %v %v|dot %d|msg %q",
		bufText(e), s.cursor, s.mode, s.top, string(m.insertText), string(m.savedInsert),
		m.aiCarat, m.aiCount, s.matchActive, s.matchPos, len(m.dot), s.msg)
}

func TestInsertRepeatMatchesRuneByRune(t *testing.T) {
	defer func() { insertRuneByRune = false }()
	setups := [][]string{
		nil,
		{"set autoindent"},
		{"set showmatch"},
		{"set wrapmargin=28"},
		{"ab teh the", "ab wor WORLD"},
		{"set autoindent", "set showmatch", "set sw=4"},
	}
	var seed strings.Builder
	for i := 0; i < 12; i++ {
		fmt.Fprintf(&seed, "  line %d (with) {words}\tand.tabs\n", i)
	}
	for si, setup := range setups {
		for _, rs := range []uint64{1, 2} {
			t.Run(fmt.Sprintf("%d-%d", si, rs), func(t *testing.T) {
				rng := rand.New(rand.NewPCG(rs, uint64(si)))
				compareInsertPaths(t, seed.String(), setup, genRepeatScript(rng, 2500))
			})
		}
	}
	// A '.' replay whose batched run ends with '0' one column past the
	// autoindent, so the ^D after it depends on the arming typeRuns computes
	// for the run's last key; and the same at the boundary from the other
	// side.
	k := func(s string) []insertScriptKey {
		var keys []insertScriptKey
		for _, r := range s {
			switch r {
			case '<':
				keys = append(keys, insertScriptKey{KeyEvent{Key: KeyLeft}, "<Left>"})
			case 'D':
				keys = append(keys, insertScriptKey{KeyEvent{Rune: 'd', Mods: ModCtrl}, "^D"})
			case '\x1b':
				keys = append(keys, insertScriptKey{KeyEvent{Key: KeyEscape}, "<Esc>"})
			default:
				keys = append(keys, insertScriptKey{KeyEvent{Rune: r}, string(r)})
			}
		}
		return keys
	}
	for _, script := range []string{"o<a0D\x1bj.j.", "o<<a0D\x1bj.j.", "oa0D\x1bj.", "oab0D\x1bj.", "o<^0D\x1bj."} {
		t.Run(script, func(t *testing.T) {
			compareInsertPaths(t, "    indented\n    more\n    and more\n", []string{"set autoindent"}, k(script))
		})
	}
}

// compareInsertPaths runs keys on two engines opened on content after the
// setup ex commands, one with insertRuneByRune set, and requires the same
// state after every key and through 40 undos afterwards.
func compareInsertPaths(t *testing.T, content string, setup []string, keys []insertScriptKey) {
	t.Helper()
	ref, _, _ := newTestEngine(t, content)
	got, _, _ := newTestEngine(t, content)
	defer dropRecovery(ref, got)
	for _, cmd := range setup {
		typeColon(ref, cmd)
		typeColon(got, cmd)
	}
	var trail []string
	for i, k := range keys {
		trail = append(trail, k.desc)
		insertRuneByRune = true
		ref.Input(k.ev)
		insertRuneByRune = false
		got.Input(k.ev)
		if a, b := insertState(ref), insertState(got); a != b {
			lo := max(0, len(trail)-60)
			t.Fatalf("key %d (...%s):\n rune by rune: %s\n spliced:      %s", i, strings.Join(trail[lo:], ""), a, b)
		}
	}
	// The undo history must agree too: walk it back.
	for i := 0; i < 40; i++ {
		insertRuneByRune = true
		ref.Input(KeyEvent{Rune: 'u'})
		insertRuneByRune = false
		got.Input(KeyEvent{Rune: 'u'})
		if a, b := insertState(ref), insertState(got); a != b {
			t.Fatalf("undo %d:\n rune by rune: %s\n spliced:      %s", i, a, b)
		}
	}
}

// TestCountInsertIsLinear bounds what 2000ihello world <Esc> allocates when
// inserting before existing text: a line copy per inserted rune would be
// about 24,000 copies of a line growing to 96 KB, gigabytes in all.
func TestCountInsertIsLinear(t *testing.T) {
	if testing.Short() {
		t.Skip("allocation measurement")
	}
	e, _, _ := newTestEngine(t, "tail text\n")
	defer dropRecovery(e)
	var ms0, ms1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&ms0)
	drive(e, "2000ihello world \x1b")
	runtime.ReadMemStats(&ms1)
	want := strings.Repeat("hello world ", 2000) + "tail text"
	if got := bufText(e); got != want {
		t.Fatalf("buffer: %.60q...", got)
	}
	if alloc := ms1.TotalAlloc - ms0.TotalAlloc; alloc > 8<<20 {
		t.Fatalf("2000ihello world <Esc> allocated %d bytes", alloc)
	}
	// '.' with a count repeats it through the same path.
	drive(e, "0")
	runtime.ReadMemStats(&ms0)
	drive(e, "3.")
	runtime.ReadMemStats(&ms1)
	if got := e.scr.lineLen(1); got != len([]rune(want))+3*12 {
		t.Fatalf("after 3.: line length %d", got)
	}
	if alloc := ms1.TotalAlloc - ms0.TotalAlloc; alloc > 4<<20 {
		t.Fatalf("3. allocated %d bytes", alloc)
	}
	drive(e, "u")
	if got := bufText(e); got != want {
		t.Fatalf("u after 3.: %.60q...", got)
	}
}
