package engine

// gLines is the list of line numbers a running :g/:v still has to visit (nvi
// flags each matched line in its recno record and follows the flag). The
// line-edit primitives shift it across every line insert and delete the body
// commands make, so a body that adds or moves lines (t, copy, m) does not
// mistrack later matches.
//
// A plain slice made every insert or delete scan the whole list, so a :g/./d
// on n lines took O(n^2). Here the shifts are lazy: each entry keeps its
// starting value in base, and a Fenwick tree over the entry indices holds the
// suffix adjustments, so an entry's current value is base[i] plus a prefix
// sum. Line edits keep the entries in order (an insert at line k moves every
// entry >= k up by one, a delete moves every entry > k down by one), so the
// entries touched by an edit are always a suffix, found by binary search.
// Each edit costs O(log^2 n).
//
// Values are stored doubled. A live entry for line k holds 2k; an entry
// whose line was deleted holds the odd value 2k-1, which sorts just before
// the entries still at or after line k. The sequence stays non-decreasing and
// a live line can never tie with a deleted one, so finding the entry for a
// deleted line never has to step over earlier deleted entries.
type gLines struct {
	base []int64 // the doubled starting values, strictly increasing
	tree []int64 // Fenwick tree of suffix adjustments, 1-based; nil: none yet
}

// newGLines tracks lines, which must be strictly increasing. It keeps the
// slice, and changes it.
func newGLines(lines []int64) *gLines {
	for i := range lines {
		lines[i] *= 2
	}
	return &gLines{base: lines}
}

// Len is the number of entries, visited or not.
func (g *gLines) Len() int { return len(g.base) }

// Line is entry i's current line number, or -1 when that line was deleted.
func (g *gLines) Line(i int) int64 {
	v := g.raw(i)
	if v&1 != 0 {
		return -1
	}
	return v / 2
}

// Lines returns every entry's current line (-1 for deleted ones); nil-safe.
func (g *gLines) Lines() []int64 {
	if g == nil {
		return nil
	}
	out := make([]int64, g.Len())
	for i := range out {
		out[i] = g.Line(i)
	}
	return out
}

// inserted records a line inserted at at: every entry on line at or later
// gets a line number one higher.
func (g *gLines) inserted(at int64) {
	g.addFrom(g.lowerBound(2*at), 2)
}

// deleted records the deletion of line at: its entry, if any, becomes a
// deleted one, and every entry on a later line gets a line number one lower.
func (g *gLines) deleted(at int64) {
	k := g.lowerBound(2 * at)
	if k < len(g.base) && g.raw(k) == 2*at {
		// Entry k goes from 2at to 2at-1 (deleted); the -1 added again from
		// k+1 on makes the later entries go down by 2, one line.
		g.addFrom(k, -1)
		g.addFrom(k+1, -1)
		return
	}
	g.addFrom(k, -2)
}

// raw is entry i's current doubled value.
func (g *gLines) raw(i int) int64 {
	v := g.base[i]
	if g.tree == nil {
		return v
	}
	for j := i + 1; j > 0; j -= j & -j {
		v += g.tree[j]
	}
	return v
}

// addFrom adds d to every entry with index >= i.
func (g *gLines) addFrom(i int, d int64) {
	if i >= len(g.base) {
		return
	}
	if g.tree == nil {
		g.tree = make([]int64, len(g.base)+1)
	}
	for j := i + 1; j < len(g.tree); j += j & -j {
		g.tree[j] += d
	}
}

// lowerBound is the first index whose raw value is >= v (Len if none).
func (g *gLines) lowerBound(v int64) int {
	lo, hi := 0, len(g.base)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if g.raw(m) < v {
			lo = m + 1
		} else {
			hi = m
		}
	}
	return lo
}
