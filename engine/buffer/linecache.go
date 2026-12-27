package buffer

// lineCache keeps the lines decoded last, for the redraws, the word motions
// and the searches that ask for the same few lines again and again.
//
// Unedited lines have their 0-based number in the original as key. The
// original never changes, so what is kept for one is right for ever. Edited
// lines, which the store keeps packed (Image), have negative keys (slotKey),
// and the store drops one when it changes the line.
//
// It is a table with one place for each key, which a run of consecutive lines
// fills evenly. A pass over a file decodes every line again: that takes no
// longer than finding it in a map of a million lines did, and a cache that
// held them all took over 50 MB. Not safe for concurrent use; the store is
// driven from a single goroutine.
type lineCache struct {
	e     []cachedLine // nil until the first put
	runes int          // held in e
	hand  int          // the entry evict looks at next

	// slab is where the lines are decoded to.
	slab runeSlab
}

type cachedLine struct {
	key   int64
	runes []rune // never modified; nil: the entry is not used
}

const (
	// cacheLines is how many lines the cache has places for, a power of 2.
	cacheLines = 1024
	// cacheRunes caps the runes held (16 MB at 4 bytes a rune), except that
	// the line put last is always kept. Only files of long lines reach it.
	cacheRunes = 4 << 20
)

func newLineCache() *lineCache { return &lineCache{} }

func (c *lineCache) at(key int64) *cachedLine { return &c.e[uint64(key)%cacheLines] }

// get returns the runes kept for key. They must not be modified.
func (c *lineCache) get(key int64) ([]rune, bool) {
	if c.e == nil {
		return nil, false
	}
	e := c.at(key)
	return e.runes, e.key == key && e.runes != nil
}

// put keeps runes, which must not be nil or change any more, for key.
func (c *lineCache) put(key int64, runes []rune) {
	if c.e == nil {
		c.e = make([]cachedLine, cacheLines)
	}
	e := c.at(key)
	c.runes += len(runes) - len(e.runes)
	*e = cachedLine{key, runes}
	for c.runes > cacheRunes && c.runes > len(runes) {
		if old := &c.e[c.hand]; old != e {
			c.runes -= len(old.runes)
			*old = cachedLine{}
		}
		c.hand = (c.hand + 1) % cacheLines
	}
}

// drop forgets key, if it is there.
func (c *lineCache) drop(key int64) {
	if _, ok := c.get(key); ok {
		e := c.at(key)
		c.runes -= len(e.runes)
		*e = cachedLine{}
	}
}

// runeSlab hands out room for lines from slices it allocates a few kB at a
// time, which is much cheaper than an allocation for each line. A line that
// is kept keeps its slab. The zero runeSlab is ready to use, and a nil one
// allocates each line.
type runeSlab struct{ free []rune }

const slabRunes = 2048

// room returns a slice of n zero runes, never nil, with no spare capacity.
func (s *runeSlab) room(n int) []rune {
	if s == nil || n > slabRunes/8 {
		return make([]rune, n)
	}
	if n > len(s.free) || s.free == nil {
		s.free = make([]rune, slabRunes)
	}
	r := s.free[:n:n]
	s.free = s.free[n:]
	return r
}
