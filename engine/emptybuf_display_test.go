package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func emptyBufKeys(e *Engine, s string) {
	for _, r := range s {
		switch r {
		case 0x1b:
			e.Input(KeyEvent{Key: KeyEscape})
		case '\r':
			e.Input(KeyEvent{Key: KeyEnter})
		default:
			e.Input(KeyEvent{Rune: r})
		}
	}
}

func checkDisplayMatchesBuffer(t *testing.T, e *Engine, what string) {
	t.Helper()
	v := view{e.scr}
	for l := int64(1); l <= e.scr.store.Lines(); l++ {
		got := string(v.Line(l).Text)
		want := string(e.scr.lineRunes(l))
		if got != want {
			t.Errorf("%s: line %d displays %q but buffer holds %q", what, l, got, want)
		}
	}
}

// :r into an empty file: the store clamps Insert(2) to line 1, but the
// journal records line 2, so the memo's phantom-line entry for line 1 survives.
func TestEmptyBufferReadIntoEmptyFile(t *testing.T) {
	e, _, _ := newTestEngine(t, "")
	src := filepath.Join(t.TempDir(), "src.txt")
	os.WriteFile(src, []byte("first\nsecond\n"), 0o644)
	_ = view{e.scr}.Line(1) // paint once: memoizes the phantom line 1
	emptyBufKeys(e, ":r "+src+"\r")
	checkDisplayMatchesBuffer(t, e, ":r into empty file")
}

// p into an empty buffer after yanking from another buffer state.
func TestEmptyBufferPutIntoEmptyBuffer(t *testing.T) {
	e, _, _ := newTestEngine(t, "hello\n")
	emptyBufKeys(e, "yy")
	emptyBufKeys(e, "dd") // buffer now empty (Lines()==0)
	_ = view{e.scr}.Line(1)
	emptyBufKeys(e, "p")
	checkDisplayMatchesBuffer(t, e, "p into emptied buffer")
}

func TestEmptyBufferUndoPutIntoEmpty(t *testing.T) {
	e, _, _ := newTestEngine(t, "hello\n")
	emptyBufKeys(e, "ddpu")
	t.Logf("after ddpu: lines=%d line1=%q", e.scr.store.Lines(), string(e.scr.lineRunes(1)))
}

func TestEmptyBufferVariants(t *testing.T) {
	for _, keys := range []string{":r !echo hi\r", "!!echo hi\r", ":a\rtext\r.\r", ":$a\rtext\r.\r", ":0r !echo hi\r", "ihello\x1b"} {
		e, _, _ := newTestEngine(t, "")
		_ = view{e.scr}.Line(1)
		emptyBufKeys(e, keys)
		checkDisplayMatchesBuffer(t, e, keys)
	}
}
