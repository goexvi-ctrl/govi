package buffer

// Decoded-line cache for the original (read-only) source.
//
// The original's content is immutable for the lifetime of the store: edits go to
// the add buffer and the treap only ever remaps which original line numbers are
// visible -- it never changes what original line N contains. That makes a cache
// keyed by the 0-based original line number correct by construction, with no
// invalidation ever required. Edited lines, which the store keeps packed
// (Image), share the cache under negative keys; the store drops one when it
// changes the line (slotKey, Paged.setSlot). The cache collapses the dominant editing hot path, where
// (*original).line otherwise re-pread+re-decodes the same lines on every redraw
// and on every :g/:%s scan pass.
//
// The cache is bounded by total decoded runes and by entry count, so neither a
// file of very long lines nor a file of empty lines can blow memory. The piece
// table exists precisely to edit files too large to hold in RAM, so the cache
// must stay bounded too.

// origCacheRuneBudget caps the decoded runes held in the cache (32 MiB at 4
// bytes/rune). It holds whole working files; for larger originals it keeps a
// window that every redraw fits, and a pass over the file reads and decodes
// each line again, which takes no longer than it did with a larger cache.
const origCacheRuneBudget = 8 << 20

// origCacheEntryLimit caps how many lines the cache holds. The rune budget
// alone does not: an empty line adds nothing to the rune count, so a
// whole-file pass over millions of blank lines used to keep every entry
// (D436). A normal source line is long enough that the rune budget fills
// first -- 8 Mi runes across 8-rune lines is exactly this many entries --
// so the cap does not shrink the window those files get. It only stops
// empty and very short lines.
const origCacheEntryLimit = 1 << 20

type origCacheEntry struct {
	oln        int64
	runes      []rune // canonical decoded line; never mutated after insertion
	prev, next *origCacheEntry
}

// origCache is an LRU of decoded lines keyed by original line number, bounded
// by origCacheRuneBudget and origCacheEntryLimit. Not safe for concurrent
// use; the store is driven from a single goroutine.
type origCache struct {
	m          map[int64]*origCacheEntry
	head, tail *origCacheEntry // head = most-recently-used
	runes      int
	// entryLimit is how many lines this cache holds (origCacheEntryLimit).
	// newOrigCache sets it; zero would evict down to a single entry.
	entryLimit int
}

func newOrigCache() *origCache {
	return &origCache{m: make(map[int64]*origCacheEntry), entryLimit: origCacheEntryLimit}
}

// get returns the canonical decoded runes for oln and true on a hit, moving the
// entry to the most-recently-used position. The returned slice is the cache's
// own copy and must not be mutated by the caller.
func (c *origCache) get(oln int64) ([]rune, bool) {
	e, ok := c.m[oln]
	if !ok {
		return nil, false
	}
	c.toFront(e)
	return e.runes, true
}

// put records runes as the decoded content of oln, then evicts least-recently
// -used entries until within the rune budget and the entry limit. runes must
// be a slice the cache can own (the caller must not mutate it afterward).
func (c *origCache) put(oln int64, runes []rune) {
	if e, ok := c.m[oln]; ok {
		c.runes += len(runes) - len(e.runes)
		e.runes = runes
		c.toFront(e)
		c.evict()
		return
	}
	e := &origCacheEntry{oln: oln, runes: runes}
	c.m[oln] = e
	c.runes += len(runes)
	c.pushFront(e)
	c.evict()
}

// drop forgets oln, if it is there.
func (c *origCache) drop(oln int64) {
	if e, ok := c.m[oln]; ok {
		c.unlink(e)
		delete(c.m, oln)
		c.runes -= len(e.runes)
	}
}

// evict drops least-recently-used entries until both the rune budget and the
// entry limit are satisfied, always keeping at least one entry (a single
// line may itself be larger than the rune budget).
func (c *origCache) evict() {
	for len(c.m) > 1 && (c.runes > origCacheRuneBudget || len(c.m) > c.entryLimit) {
		t := c.tail
		if t == nil {
			return
		}
		c.unlink(t)
		delete(c.m, t.oln)
		c.runes -= len(t.runes)
	}
}

func (c *origCache) toFront(e *origCacheEntry) {
	if c.head == e {
		return
	}
	c.unlink(e)
	c.pushFront(e)
}

func (c *origCache) pushFront(e *origCacheEntry) {
	e.prev = nil
	e.next = c.head
	if c.head != nil {
		c.head.prev = e
	}
	c.head = e
	if c.tail == nil {
		c.tail = e
	}
}

func (c *origCache) unlink(e *origCacheEntry) {
	if e.prev != nil {
		e.prev.next = e.next
	} else if c.head == e {
		c.head = e.next
	}
	if e.next != nil {
		e.next.prev = e.prev
	} else if c.tail == e {
		c.tail = e.prev
	}
	e.prev, e.next = nil, nil
}
