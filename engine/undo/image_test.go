package undo

import (
	"runtime"
	"strings"
	"testing"

	"govi/engine/buffer"
)

// TestSetCallerMayMutate proves Set copies line: the caller's slice can be
// reused/overwritten after the call without disturbing the stored line or the
// undo record (the after-image, restored on redo).
func TestSetCallerMayMutate(t *testing.T) {
	for _, tc := range []struct {
		name  string
		store buffer.LineStore
	}{
		{"mem", buffer.NewMemFromLines([][]rune{rs("aaa"), rs("bbb")})},
		{"paged", buffer.NewPagedBytes([]byte("aaa\nbbb\n"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := New(tc.store)
			line := rs("BBBB") // caller-held replacement
			l.Begin(Pos{})
			l.Set(2, line)
			l.End(Pos{})

			// Scribble over the caller's slice; the store and log must not change.
			for i := range line {
				line[i] = 'Y'
			}

			if got, _ := tc.store.Get(2); string(got) != "BBBB" {
				t.Fatalf("stored line corrupted by caller mutation: %q", string(got))
			}
			l.Undo()
			if got, _ := tc.store.Get(2); string(got) != "bbb" {
				t.Fatalf("undo before-image corrupted: %q", string(got))
			}
			l.Redo()
			if got, _ := tc.store.Get(2); string(got) != "BBBB" {
				t.Fatalf("redo after-image corrupted: %q", string(got))
			}
		})
	}
}

// TestStoreImageIsRetainable confirms that an Image of a line keeps the
// line's content after later edits, as the undo log needs, whether the line
// is one of the file or an edited one.
func TestStoreImageIsRetainable(t *testing.T) {
	for _, tc := range []struct {
		name  string
		store buffer.LineStore
	}{
		{"mem", buffer.NewMemFromLines([][]rune{rs("x")})},
		{"paged", buffer.NewPagedBytes([]byte("x\n"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			orig := tc.store.Image(1)
			tc.store.Set(1, rs("first"))
			kept := tc.store.Image(1)
			tc.store.Insert(1, rs("second"))
			tc.store.Set(2, rs("third"))
			tc.store.Delete(1)
			for im, want := range map[buffer.Image]string{orig: "x", kept: "first"} {
				if got, err := tc.store.Runes(im); err != nil || string(got) != want {
					t.Fatalf("image after later edits: %q, %v; want %q", string(got), err, want)
				}
			}
		})
	}
}

// TestChangeMemory: a change to every line of a file keeps one small copy of
// each line. Holding a line as runes before and after the change took 20
// times the size of the file.
func TestChangeMemory(t *testing.T) {
	const lines, width = 100_000, 50
	store := buffer.NewPagedBytes([]byte(strings.Repeat(strings.Repeat("x", width-1)+"\n", lines)))
	line := []rune(strings.Repeat("y", width-1))
	heap := func() uint64 {
		var m runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&m)
		return m.HeapAlloc
	}
	l := New(store)
	before := heap()
	l.Begin(Pos{})
	for i := int64(1); i <= lines; i++ {
		l.Set(i, line)
	}
	l.End(Pos{})
	if per := (heap() - before) / lines; per > 4*width+50 {
		t.Errorf("a changed line of %d characters takes %d bytes", width, per)
	}
	l.Undo()
	if got, err := store.Get(lines); err != nil || got[0] != 'x' {
		t.Errorf("after undo: %q, %v", string(got), err)
	}
}

// TestShortLivedText: the text a line has for a moment, between two commands
// of a :g or in a register that the next line replaces, does not stay in
// memory with the text undo keeps. The two were packed into the same chunks,
// and :g/x/d kept every line it deleted.
func TestShortLivedText(t *testing.T) {
	const lines, width = 20_000, 1000
	line := make([]rune, width-1)
	for _, tc := range []struct {
		name string
		max  uint64 // bytes for each line
		do   func(l *Log, store buffer.LineStore, i int64)
	}{
		{"delete", 100, func(l *Log, store buffer.LineStore, i int64) {
			store.Own(1)
			l.Begin(Pos{})
			l.Delete(1)
			l.End(Pos{})
		}},
		{"changes", width + 300, func(l *Log, store buffer.LineStore, i int64) {
			for k := range 5 {
				store.Own(i)
				for j := range line {
					line[j] = rune('a' + k)
				}
				l.Begin(Pos{})
				l.Set(i, line)
				l.End(Pos{})
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := buffer.NewPagedBytes([]byte(strings.Repeat(strings.Repeat("x", width-1)+"\n", lines)))
			heap := func() uint64 {
				var m runtime.MemStats
				runtime.GC()
				runtime.ReadMemStats(&m)
				return m.HeapAlloc
			}
			l := New(store)
			before := heap()
			l.Begin(Pos{})
			for i := int64(1); i <= lines; i++ {
				tc.do(l, store, i)
			}
			l.End(Pos{})
			if per := (heap() - before) / lines; per > tc.max {
				t.Errorf("a line takes %d bytes, more than %d", per, tc.max)
			}
			l.Undo()
			if got, err := store.Get(lines); err != nil || string(got) != strings.Repeat("x", width-1) {
				t.Errorf("after undo: %.20q, %v", string(got), err)
			}
		})
	}
}
