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

// TestOrigCacheLRUBounded drives the LRU directly past its rune budget and
// confirms it stays bounded, evicts least-recently-used entries, and keeps the
// most-recently-used ones.
func TestOrigCacheLRUBounded(t *testing.T) {
	c := newOrigCache()
	const lineLen = 1000
	// Insert well past the budget.
	nlines := int64(origCacheRuneBudget/lineLen) * 3
	mk := func(i int64) []rune { return make([]rune, lineLen) }
	for i := int64(0); i < nlines; i++ {
		c.put(i, mk(i))
	}
	if c.runes > origCacheRuneBudget {
		t.Fatalf("cache rune count %d exceeds budget %d", c.runes, origCacheRuneBudget)
	}
	if int64(len(c.m)) != int64(c.runes/lineLen) {
		t.Fatalf("map size %d inconsistent with runes %d", len(c.m), c.runes)
	}
	// The most-recently-inserted line must still be present; the oldest evicted.
	if _, ok := c.get(nlines - 1); !ok {
		t.Fatal("most-recently-used entry was evicted")
	}
	if _, ok := c.get(0); ok {
		t.Fatal("least-recently-used entry was not evicted")
	}

	// Re-touch an entry, then push more: the touched one should survive longer
	// than untouched neighbours.
	keep := nlines - 2
	c.get(keep) // move to front
	for i := nlines; i < nlines+10; i++ {
		c.put(i, mk(i))
	}
	if _, ok := c.get(keep); !ok {
		t.Fatal("recently-touched entry was evicted before colder ones")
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

// TestOrigCacheEntryLimitBoundsShortLines is D436: an empty line adds no
// runes, so the rune budget never evicted, and a whole-file pass kept one
// entry per line. The entry limit must stop that, for empty lines and for
// one-rune lines (which also fill the map long before the rune budget),
// while still keeping the most recently used line and dropping the oldest.
func TestOrigCacheEntryLimitBoundsShortLines(t *testing.T) {
	check := func(t *testing.T, line []rune) {
		t.Helper()
		c := newOrigCache()
		n := origCacheEntryLimit + 1000
		for i := 0; i < n; i++ {
			c.put(int64(i), line)
		}
		if len(c.m) > origCacheEntryLimit {
			t.Fatalf("cached %d lines, limit %d", len(c.m), origCacheEntryLimit)
		}
		if len(c.m) < origCacheEntryLimit {
			t.Fatalf("cached %d lines, want the full limit %d", len(c.m), origCacheEntryLimit)
		}
		if c.runes != len(c.m)*len(line) {
			t.Fatalf("rune count %d, want %d", c.runes, len(c.m)*len(line))
		}
		if c.runes > origCacheRuneBudget {
			t.Fatalf("rune count %d exceeds budget %d", c.runes, origCacheRuneBudget)
		}
		if _, ok := c.get(int64(n - 1)); !ok {
			t.Fatal("most-recently-used entry was evicted")
		}
		if _, ok := c.get(0); ok {
			t.Fatal("least-recently-used entry was not evicted")
		}
	}
	t.Run("empty", func(t *testing.T) { check(t, nil) })
	t.Run("one", func(t *testing.T) { check(t, []rune{'a'}) })
}

// TestOrigCacheEntryLimitLeavesRuneWindow checks that a normal source line
// still fills the cache by the rune budget, not by the entry cap, so the
// window those files get is unchanged.
func TestOrigCacheEntryLimitLeavesRuneWindow(t *testing.T) {
	c := newOrigCache()
	const lineLen = 64
	line := make([]rune, lineLen)
	n := origCacheRuneBudget/lineLen + 10
	for i := 0; i < n; i++ {
		c.put(int64(i), line)
	}
	if c.runes > origCacheRuneBudget {
		t.Fatalf("cache rune count %d exceeds budget %d", c.runes, origCacheRuneBudget)
	}
	want := origCacheRuneBudget / lineLen
	if len(c.m) != want {
		t.Fatalf("cached %d lines, want %d (the rune budget)", len(c.m), want)
	}
	if len(c.m) >= origCacheEntryLimit {
		t.Fatalf("entry cap %d bound a %d-rune line", origCacheEntryLimit, lineLen)
	}
}

// TestOrigCacheShortLinesRereadAfterEviction reads a file of empty lines and
// short lines through a cache whose entry limit is a handful, then re-reads
// the lines the limit evicted. The source, not the cache, has to supply them,
// and they must still be the original text.
func TestOrigCacheShortLinesRereadAfterEviction(t *testing.T) {
	const nlines = 40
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
	p.orig.cache.entryLimit = 4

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
	if len(p.orig.cache.m) > p.orig.cache.entryLimit {
		t.Fatalf("cache holds %d entries, limit %d", len(p.orig.cache.m), p.orig.cache.entryLimit)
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
