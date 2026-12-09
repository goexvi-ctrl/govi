package regex

import (
	"math"
	"slices"
)

// Start-position prefilter, mandatory-substring screen, and pure-literal fast
// path.
//
// Most patterns typed in vi begin with ordinary characters ("foo", "\<word",
// "^#include") or contain a mandatory literal substring (".*foo"). Compile
// analyses the pattern once (analyse) so MatchAt and MatchLast can reject
// non-matching lines or skip impossible start positions without running the
// NFA. The analysis only ever rules out positions where no match can exist, so
// the leftmost(-longest) match, its captures and every other result are
// unchanged.
//
// When the whole pattern is a literal string (optionally anchored with ^
// and/or $, with no groups), the comparison that finds a candidate position
// already decides the match, and the NFA is not run at all.

// prefilter is the compile-time summary of what every match must look like.
type prefilter struct {
	// anchored: every match must begin at offset 0 (the pattern starts with
	// a ^ anchor, possibly inside groups). No other start can match.
	anchored bool
	// prefix lists runes that every match begins with, in order. Under
	// ignorecase they are stored lower-cased and compared lower-cased.
	prefix []rune
	// must is the longest mandatory contiguous literal rune sequence that
	// every match must contain somewhere within it (like Spencer's findmust).
	// Under ignorecase it is stored lower-cased.
	must []rune
	// minLen is a sound lower bound on the number of runes every match consumes.
	minLen int
	// literal: the pattern is precisely [^]prefix[$] with no groups, so a
	// match exists at s iff the prefix occurs at s and the anchors hold, and
	// it is [s, s+len(prefix)).
	literal bool
	eol     bool // literal pattern ends with $
}

// nodeInfo describes how a node starts.
//
//	pre:  runes any match of the node begins with.
//	cont: the node always consumes exactly pre (it is literal runes and
//	      zero-width assertions only), so the prefix may continue with the
//	      next node of an enclosing concatenation.
//	pure: the node is literal runes only, with no assertion or capture: it
//	      matches at pos iff pre occurs at pos.
type nodeInfo struct {
	pre        []rune
	cont, pure bool
}

func describe(n node) nodeInfo {
	switch n := n.(type) {
	case *litNode:
		return nodeInfo{pre: []rune{n.r}, cont: true, pure: true}
	case emptyNode:
		return nodeInfo{cont: true, pure: true}
	case bolNode, eolNode, wordStartNode, wordEndNode:
		// Zero-width: consumes nothing, so what follows still starts the
		// match; but it constrains the match, so it is not pure.
		return nodeInfo{cont: true}
	case *concatNode:
		info := nodeInfo{cont: true, pure: true}
		for _, c := range n.nodes {
			ci := describe(c)
			info.pre = append(info.pre, ci.pre...)
			info.pure = info.pure && ci.pure
			if !ci.cont {
				info.cont, info.pure = false, false
				break
			}
		}
		return info
	case *groupNode:
		// A group consumes what its body consumes; it records captures, so
		// it is never pure.
		ci := describe(n.sub)
		return nodeInfo{pre: ci.pre, cont: ci.cont}
	case *intervalNode:
		// At least one repetition is required, so a match begins with a
		// match of the operand; how many follow is unknown.
		if n.lo >= 1 {
			return nodeInfo{pre: describe(n.sub).pre}
		}
	}
	// *, \{0,n\}, ., [...], back-references and alternation: no known start.
	return nodeInfo{}
}

// findMust computes the longest mandatory contiguous literal rune sequence in n
// (best). If isFull is true, every match of n consists solely of the literal
// runes in full (possibly with zero-width assertions or group boundaries).
func findMust(n node) (best, full []rune, isFull bool) {
	switch n := n.(type) {
	case *litNode:
		r := []rune{n.r}
		return r, r, true
	case emptyNode, bolNode, eolNode, wordStartNode, wordEndNode:
		return nil, nil, true
	case *groupNode:
		return findMust(n.sub)
	case *concatNode:
		var run []rune
		allFull := true
		for _, c := range n.nodes {
			cb, cf, cFull := findMust(c)
			if cFull {
				run = append(run, cf...)
				if len(run) > len(best) {
					best = slices.Clone(run)
				}
			} else {
				allFull = false
				if len(cb) > len(best) {
					best = cb
				}
				run = run[:0]
			}
		}
		if allFull {
			return best, run, true
		}
		return best, nil, false
	case *intervalNode:
		if n.lo == 0 {
			return nil, nil, false
		}
		sb, sf, sFull := findMust(n.sub)
		if sFull && len(sf) > 0 {
			rep := n.lo
			capped := false
			if rep*len(sf) > 64 {
				rep = max(1, 64/len(sf))
				capped = true
			}
			out := make([]rune, 0, rep*len(sf))
			for i := 0; i < rep; i++ {
				out = append(out, sf...)
			}
			if !capped && n.lo == n.hi {
				return out, out, true
			}
			return out, nil, false
		}
		return sb, nil, false
	}
	return nil, nil, false
}

// anchoredAtStart reports whether every match of n must begin at offset 0.
func anchoredAtStart(n node) bool {
	switch n := n.(type) {
	case bolNode:
		return true
	case *concatNode:
		return len(n.nodes) > 0 && anchoredAtStart(n.nodes[0])
	case *groupNode:
		return anchoredAtStart(n.sub)
	case *altNode:
		for _, a := range n.alts {
			if !anchoredAtStart(a) {
				return false
			}
		}
		return len(n.alts) > 0
	}
	return false
}

// minMatchLen returns a sound lower bound on the number of runes any match of
// n must consume, saturating at maxMinLen to avoid overflow on nested bounds.
func minMatchLen(n node) int {
	const maxMinLen = math.MaxInt / 2
	switch n := n.(type) {
	case *litNode, anyNode, *classNode:
		return 1
	case *groupNode:
		return minMatchLen(n.sub)
	case *concatNode:
		total := 0
		for _, c := range n.nodes {
			v := minMatchLen(c)
			if v >= maxMinLen-total {
				return maxMinLen
			}
			total += v
		}
		return total
	case *altNode:
		if len(n.alts) == 0 {
			return 0
		}
		best := minMatchLen(n.alts[0])
		for _, a := range n.alts[1:] {
			if v := minMatchLen(a); v < best {
				best = v
			}
		}
		return best
	case *intervalNode:
		if n.lo == 0 {
			return 0
		}
		sub := minMatchLen(n.sub)
		if sub == 0 {
			return 0
		}
		if n.lo > maxMinLen/sub {
			return maxMinLen
		}
		return n.lo * sub
	}
	return 0
}

// analyse builds the prefilter for a compiled pattern.
func analyse(root node, ngroups int, ic bool) prefilter {
	must, _, _ := findMust(root)
	pf := prefilter{
		anchored: anchoredAtStart(root),
		prefix:   describe(root).pre,
		must:     must,
		minLen:   minMatchLen(root),
	}
	if ic {
		for i, r := range pf.prefix {
			pf.prefix[i] = foldLower(r)
		}
		for i, r := range pf.must {
			pf.must[i] = foldLower(r)
		}
	}
	if ngroups == 0 {
		pf.literal, pf.eol = literalShape(root)
	}
	return pf
}

// literalShape reports whether root is [^] literal-runes [$]: a lone literal,
// a lone ^ or $, or a concatenation of literals with at most a leading ^ and
// a trailing $. eol reports the trailing $.
func literalShape(root node) (ok, eol bool) {
	nodes := []node{root}
	if c, isConcat := root.(*concatNode); isConcat {
		nodes = c.nodes
	}
	for i, n := range nodes {
		switch n.(type) {
		case *litNode:
		case bolNode:
			if i != 0 {
				return false, false
			}
		case eolNode:
			if i != len(nodes)-1 {
				return false, false
			}
			eol = true
		default:
			return false, false
		}
	}
	return true, eol
}

// prefixAt reports whether the prefix occurs at in[s:].
func (re *Regex) prefixAt(in []rune, s int) bool {
	p := re.pf.prefix
	if s+len(p) > len(in) {
		return false
	}
	if re.ic {
		for i, r := range p {
			if foldLower(in[s+i]) != r {
				return false
			}
		}
		return true
	}
	for i, r := range p {
		if in[s+i] != r {
			return false
		}
	}
	return true
}

// hasMust reports whether re.pf.must occurs anywhere in in[from:].
func (re *Regex) hasMust(in []rune, from int) bool {
	must := re.pf.must
	mlen := len(must)
	if mlen == 0 {
		return true
	}
	last := len(in) - mlen
	if from > last {
		return false
	}
	r0 := must[0]
	intr := re.intr
	if re.ic {
		for s := from; s <= last; s++ {
			if intr != nil && (s-from)&(pollEvery-1) == pollEvery-1 && intr() {
				return false
			}
			if foldLower(in[s]) == r0 {
				ok := true
				for i := 1; i < mlen; i++ {
					if foldLower(in[s+i]) != must[i] {
						ok = false
						break
					}
				}
				if ok {
					return true
				}
			}
		}
		return false
	}
	for s := from; s <= last; s++ {
		if intr != nil && (s-from)&(pollEvery-1) == pollEvery-1 && intr() {
			return false
		}
		if in[s] == r0 {
			ok := true
			for i := 1; i < mlen; i++ {
				if in[s+i] != must[i] {
					ok = false
					break
				}
			}
			if ok {
				return true
			}
		}
	}
	return false
}

// possibleAt reports whether a match could begin exactly at s: the same answer
// as candidate(in, s) == s, but it tests only s, so it costs O(len(prefix))
// rather than a scan to the next occurrence of the prefix.
func (re *Regex) possibleAt(in []rune, s int) bool {
	if s < 0 || s > len(in) || re.pf.anchored && s > 0 {
		return false
	}
	return len(re.pf.prefix) == 0 || re.prefixAt(in, s)
}

// candidate returns the first start position at or after s where a match
// could begin, or -1 if there is none. s is in [0, len(in)].
func (re *Regex) candidate(in []rune, s int) int {
	if s > len(in) || re.pf.anchored && s > 0 {
		return -1
	}
	p := re.pf.prefix
	if len(p) == 0 {
		return s
	}
	last := len(in) - len(p) // last start the prefix fits at
	if re.pf.anchored && last > 0 {
		last = 0
	}
	if re.ic {
		r0 := p[0]
		for ; s <= last; s++ {
			if foldLower(in[s]) == r0 && re.prefixAt(in, s) {
				return s
			}
		}
		return -1
	}
	r0 := p[0]
	for ; s <= last; s++ {
		if in[s] == r0 && re.prefixAt(in, s) {
			return s
		}
	}
	return -1
}

// findLastPrefix returns the largest start position <= start where re.pf.prefix
// occurs (respecting re.pf.anchored), or -1 if none.
func (re *Regex) findLastPrefix(in []rune, start int) int {
	if start < 0 {
		return -1
	}
	if start > len(in) {
		start = len(in)
	}
	if re.pf.anchored {
		if re.prefixAt(in, 0) {
			return 0
		}
		return -1
	}
	p := re.pf.prefix
	if len(p) == 0 {
		return start
	}
	s := min(start, len(in)-len(p))
	r0 := p[0]
	if re.ic {
		for ; s >= 0; s-- {
			if foldLower(in[s]) == r0 && re.prefixAt(in, s) {
				return s
			}
		}
		return -1
	}
	for ; s >= 0; s-- {
		if in[s] == r0 && re.prefixAt(in, s) {
			return s
		}
	}
	return -1
}

// matchLiteral is MatchAt for a pure-literal pattern (pf.literal).
func (re *Regex) matchLiteral(in []rune, start int) (Match, bool) {
	k := len(re.pf.prefix)
	s := start
	if re.pf.eol {
		// The match must end at len(in), so it can only start there - k.
		if s > len(in)-k {
			return Match{}, false
		}
		s = len(in) - k
		if re.pf.anchored && s != 0 {
			return Match{}, false
		}
		if !re.prefixAt(in, s) {
			return Match{}, false
		}
	} else if s = re.candidate(in, s); s < 0 {
		return Match{}, false
	}
	return Match{Start: s, End: s + k, Groups: [][2]int{{s, s + k}}}, true
}

// matchLiteralLast is MatchLast for a pure-literal pattern (pf.literal).
func (re *Regex) matchLiteralLast(in []rune, start int) (Match, bool) {
	if start < 0 {
		return Match{}, false
	}
	if start > len(in) {
		start = len(in)
	}
	k := len(re.pf.prefix)
	if re.pf.eol {
		s := len(in) - k
		if s < 0 || s > start {
			return Match{}, false
		}
		if re.pf.anchored && s != 0 {
			return Match{}, false
		}
		if !re.prefixAt(in, s) {
			return Match{}, false
		}
		return Match{Start: s, End: s + k, Groups: [][2]int{{s, s + k}}}, true
	}
	s := re.findLastPrefix(in, start)
	if s < 0 {
		return Match{}, false
	}
	return Match{Start: s, End: s + k, Groups: [][2]int{{s, s + k}}}, true
}
