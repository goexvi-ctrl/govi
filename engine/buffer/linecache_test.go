package buffer

import (
	"fmt"
	"strings"
	"testing"
)

// TestOrigCacheReturnsPrivateCopy verifies that mutating a slice returned by Get
// does not corrupt the cached decode, so a later Get of the same line still sees
// the original content. This is the core safety property of the decoded-line
// cache.
func TestOrigCacheReturnsPrivateCopy(t *testing.T) {
	p := NewPagedBytes([]byte("hello\nworld\n"))

	first, err := p.Get(1)
	if err != nil {
		t.Fatalf("Get(1): %v", err)
	}
	if string(first) != "hello" {
		t.Fatalf("Get(1) = %q, want %q", string(first), "hello")
	}
	// Scribble over the caller's copy.
	for i := range first {
		first[i] = 'X'
	}

	again, _ := p.Get(1)
	if string(again) != "hello" {
		t.Fatalf("after mutating caller copy, Get(1) = %q, want %q", string(again), "hello")
	}
}

// TestOrigCacheStableAcrossEdits verifies that an unedited original line reads
// the same content before and after edits to other lines shift its position.
func TestOrigCacheStableAcrossEdits(t *testing.T) {
	p := NewPagedBytes([]byte("aaa\nbbb\nccc\nddd\n"))

	// Warm the cache for the original line "ccc" (currently line 3).
	if got, _ := p.Get(3); string(got) != "ccc" {
		t.Fatalf("Get(3) = %q, want ccc", string(got))
	}

	// Insert and delete around it so "ccc" moves to a different line number.
	p.Insert(1, []rune("NEW"))  // ccc now at line 4
	p.Delete(2)                 // remove old aaa; ccc now at line 3 again then...
	p.Set(1, []rune("CHANGED")) // edit line 1

	// Find "ccc" and confirm it is intact.
	found := false
	for i := int64(1); i <= p.Lines(); i++ {
		if got, _ := p.Get(i); string(got) == "ccc" {
			found = true
		}
	}
	if !found {
		t.Fatal("original line ccc lost after edits")
	}
}

// TestOrigSeqCursorOrders exercises the sequential read cursor under forward,
// backward, strided, and random access orders, confirming every original line
// still decodes to the right content regardless of access pattern.
func TestOrigSeqCursorOrders(t *testing.T) {
	const nlines = 5000
	var b strings.Builder
	for i := 0; i < nlines; i++ {
		fmt.Fprintf(&b, "line-%d-content\n", i)
	}
	p := NewPagedBytes([]byte(b.String()))
	want := func(ln int64) string { return fmt.Sprintf("line-%d-content", ln-1) }

	orders := map[string][]int64{}
	var fwd, bwd, strided []int64
	for i := int64(1); i <= nlines; i++ {
		fwd = append(fwd, i)
		bwd = append(bwd, nlines+1-i)
	}
	for i := int64(1); i <= nlines; i += 7 {
		strided = append(strided, i)
	}
	orders["forward"] = fwd
	orders["backward"] = bwd
	orders["strided"] = strided
	// A deterministic pseudo-random order.
	rnd := []int64{1, nlines, 2500, 2, 4999, 1234, 1235, 1233, 3000, 1}
	orders["random"] = rnd

	for name, order := range orders {
		// Fresh store per order so cache/cursor state does not carry over.
		pp := NewPagedBytes([]byte(b.String()))
		for _, ln := range order {
			if got, _ := pp.Get(ln); string(got) != want(ln) {
				t.Fatalf("%s: Get(%d) = %q, want %q", name, ln, string(got), want(ln))
			}
		}
	}
	_ = p
}

// TestOrigCacheShortLinesRereadAfterEviction reads a file of empty and short lines,
// more than the cache has places for, and then reads them again. The source,
// not the cache, has to supply them, and they must still be the original
// text.
func TestOrigCacheShortLinesRereadAfterEviction(t *testing.T) {
	const nlines = 3*cacheLines + 40
	var b strings.Builder
	want := make([]string, nlines)
	for i := 0; i < nlines; i++ {
		switch {
		case i%3 == 0:
			want[i] = ""
		case i%3 == 1:
			want[i] = "a"
		default:
			want[i] = fmt.Sprintf("line-%d", i)
		}
		b.WriteString(want[i])
		b.WriteByte('\n')
	}
	p := NewPagedBytes([]byte(b.String()))

	for pass := 0; pass < 2; pass++ {
		for i := 0; i < nlines; i++ {
			got, err := p.Get(int64(i + 1))
			if err != nil {
				t.Fatalf("pass %d Get(%d): %v", pass, i+1, err)
			}
			if string(got) != want[i] {
				t.Fatalf("pass %d Get(%d) = %q, want %q", pass, i+1, string(got), want[i])
			}
		}
	}
}

// TestOrigCacheReReadsAfterEviction confirms that after the cache evicts a line,
// re-reading it from the source still returns correct content.
func TestOrigCacheReReadsAfterEviction(t *testing.T) {
	const nlines = 3000
	const lineLen = 200 // 3000*200 = 600k runes; small, fast, but exercises misses
	var b strings.Builder
	for i := 0; i < nlines; i++ {
		fmt.Fprintf(&b, "%0*d\n", lineLen, i)
	}
	p := NewPagedBytes([]byte(b.String()))

	for _, ln := range []int64{1, nlines / 2, nlines} {
		want := fmt.Sprintf("%0*d", lineLen, ln-1)
		// Read twice: first miss populates, second hits the cache.
		for pass := 0; pass < 2; pass++ {
			if got, _ := p.Get(ln); string(got) != want {
				t.Fatalf("Get(%d) pass %d mismatch", ln, pass)
			}
		}
	}
}

// TestLineCacheBounded puts lines of several lengths, past the cap on runes,
// and checks that the count of them is right and within it, that the line put
// last is there even when it is longer than the cap, and that a key is never
// given another's line. Empty lines count no runes; the table bounds them.
func TestLineCacheBounded(t *testing.T) {
	for _, n := range []int{0, 1, 64, 5000, cacheRunes, cacheRunes + 1} {
		c := newLineCache()
		var slab runeSlab
		for i := range int64(3 * cacheLines) {
			key := i
			if i%3 == 0 {
				key = slotKey(i)
			}
			line := slab.room(n)
			if n < 100 && n > 0 {
				line[0] = rune(i)
			}
			c.put(key, line)
			if got, ok := c.get(key); !ok || len(got) != n || n > 0 && n < 100 && got[0] != rune(i) {
				t.Fatalf("length %d: the line put last is not there", n)
			}
			if c.runes > max(cacheRunes, n) {
				t.Fatalf("length %d: %d runes held", n, c.runes)
			}
			if n > 100_000 && i > 20 {
				break
			}
		}
		held := 0
		for _, e := range c.e {
			held += len(e.runes)
			if got, ok := c.get(e.key); e.runes != nil && (!ok || len(got) != n) {
				t.Fatalf("length %d: key %d lost its line", n, e.key)
			}
		}
		if held != c.runes {
			t.Fatalf("length %d: %d runes counted, %d held", n, c.runes, held)
		}
		for _, e := range c.e {
			c.drop(e.key)
		}
		if c.runes != 0 {
			t.Fatalf("length %d: %d runes left after dropping every line", n, c.runes)
		}
	}
}
