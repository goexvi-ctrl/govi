// Package regex implements a vi-compatible regular expression engine. vi uses
// POSIX basic regular expressions (BRE) by default, with an optional extended
// (ERE) mode gated on nvi's :set extended. Neither mode is Go's RE2-based
// regexp package (RE2 forbids backreferences). This engine mirrors nvi's
// bundled Spencer regex (regex/) plus the vi search layer (common/search.c,
// ex/ex_subst.c re_conv).
//
// The engine works on a single line of runes at a time, matching vi's
// line-oriented search and substitute semantics.
//
// Design notes:
//
//   - One engine, two parse modes. Options.Extended selects ERE syntax
//     (( ) | + ? {m,n} unescaped) vs BRE (\( \) \{m,n\}, no alternation).
//     Both share the same AST and compiled bytecode.
//   - Linear-time NFA simulation for all patterns without backreferences:
//     patterns up to maxNFAInsts compile to a flat NFA run with a state-set
//     simulation (uint64 bitmask up to 64 states, []uint64 bitset above), and
//     larger patterns (such as deeply nested counted repeats) compile in
//     O(|pattern|) time to a counter-based NFA. Both find leftmost-longest
//     match bounds in linear time in the line length with no recursion,
//     followed by an iterative PikeVM pass on [Start, End] when capturing
//     groups are present.
//   - Only patterns containing backreferences use the iterative explicit-stack
//     backtracking VM, optionally prescreened by an over-approximating NFA, so
//     Go stack depth is O(1) even on multi-megabyte lines. The Interrupt hook
//     lets ^C abort any long match.
//   - Vi-layer constructs folded in: \< \> word boundaries (nvi re_conv
//     rewrites these to [[:<:]] / [[:>:]] before regcomp; we accept both
//     spellings) and magic/nomagic (nvi re_conv flips .*[ textually before
//     regcomp; reConv does the same, so the parser only sees magic syntax).
//   - Spencer ERE has no backreferences: in Extended mode \1 is a literal
//     '1', matching nvi. BRE \(...\)\1 still works when Extended is false.
//   - Runes, not bytes: deliberate UTF-8 modernization, not ASCII byte
//     reproduction.
//   - Empty pattern compile is allowed; "repeat the last RE" is handled above
//     this package in the search/substitute layer.
//
// Parts of the parser, the character-name table and the matching rules are
// Henry Spencer's, rewritten in Go and changed; this is not his original
// software. His notice is in LICENSE.nvi at the top of the source tree.
package regex

import (
	"fmt"
	"sync/atomic"
)

// Options controls compilation.
type Options struct {
	IgnoreCase bool // the 'ignorecase' option; folds case, including in [classes], but a back-reference still compares its captured text exactly (nvi memcmp, D484)
	// Magic is the 'magic' option (vi default true). When false it is nvi
	// nomagic -- '.', '*' and '[' are literal unless backslash-escaped (\. \* \[
	// take on their special meaning) -- NOT Spencer's REG_NOSPEC ("all literal").
	// Applies under both BRE and ERE (nvi re_conv runs before regcomp either way).
	Magic bool
	// Extended selects POSIX ERE syntax (nvi :set extended / REG_EXTENDED).
	// Default false is BRE, matching nvi's default noextended.
	Extended bool
	// Alt enables BRE-style \| alternation for internally generated cscope
	// patterns only. User BREs never set this ( \| is a literal '|' ). When
	// Extended is true, alternation is the unescaped ERE | and Alt is ignored.
	Alt bool
	// Interrupt, when set, is polled during matching (every pollEvery steps);
	// returning true aborts the attempt, which then reports no match. The
	// engine passes its ^C flag; nil means never interrupted.
	Interrupt func() bool
}

// Regex is a compiled pattern. It may be used from several goroutines at
// once, and re-entrantly (an Interrupt hook may itself match with it).
type Regex struct {
	root      node
	ngroups   int
	ic        bool
	intr      func() bool
	pf        prefilter // prefilter and literal fast path (prefilter.go)
	nfa       *nfaProg  // non-nil when matched by the flat linear-time NFA engine
	cnfa      *cntProg  // non-nil when matched by the counter-based linear-time NFA engine
	bt        *btProg   // non-nil only for patterns containing backreferences
	prescreen *nfaProg  // optional over-approximating NFA for backref prescreening

	// spare is a machine (reusable match buffers) kept for reuse, so a run of
	// MatchAt / MatchLast calls -- a search or substitute over many lines --
	// allocates once. A call takes it with an atomic swap and puts it back when
	// done; a call that finds it taken (concurrent or re-entrant use) makes its
	// own.
	spare atomic.Pointer[machine]
}

// Match is the result of a successful match: rune offsets into the input.
// Groups[0] is the whole match; Groups[i] is the i-th \(...\) capture, with
// {-1,-1} for a group that did not participate.
type Match struct {
	Start, End int
	Groups     [][2]int
}

// Compile parses pattern under the given options.
func Compile(pattern string, opts Options) (*Regex, error) {
	src := []rune(pattern)
	if !opts.Magic {
		src = reConv(src)
	}
	p := &parser{
		src:      src,
		extended: opts.Extended,
		alt:      opts.Alt && !opts.Extended, // ERE uses unescaped |; ignore Alt
	}
	root, err := p.parseAlternation(true)
	if err != nil {
		return nil, err
	}
	if !p.eof() {
		// Unmatched group close left unconsumed, or other early stop.
		return nil, fmt.Errorf("parentheses not balanced")
	}
	// Spencer: REQUIRE nonempty (REG_EMPTY) after {0}-drops leave nothing.
	if _, ok := root.(omitNode); ok {
		return nil, fmt.Errorf("empty (sub)expression")
	}
	pf := analyse(root, p.ngroups, opts.IgnoreCase)
	re := &Regex{
		root:    root,
		ngroups: p.ngroups,
		ic:      opts.IgnoreCase,
		intr:    opts.Interrupt,
		pf:      pf,
	}
	if !pf.literal {
		if hasBackref(root) {
			re.bt = compileBT(root, opts.IgnoreCase)
			re.prescreen = compilePrescreenNFA(root, opts.IgnoreCase)
		} else if prog, ok := compileNFA(root, opts.IgnoreCase); ok {
			re.nfa = prog
		} else {
			re.cnfa = compileCountNFA(root, opts.IgnoreCase)
		}
	}
	return re, nil
}

// MatchAt returns the leftmost-longest match beginning at or after start, or
// ok=false. POSIX semantics, like Spencer's engine: among matches at the
// leftmost matching position, the longest wins.
func (re *Regex) MatchAt(in []rune, start int) (mm Match, ok bool) {
	if start < 0 {
		start = 0
	}
	if start > len(in) {
		return Match{}, false
	}
	if re.pf.literal {
		return re.matchLiteral(in, start)
	}
	if re.pf.anchored && start > 0 {
		return Match{}, false
	}
	if re.pf.minLen > len(in)-start {
		return Match{}, false
	}
	if len(re.pf.must) > len(re.pf.prefix) && !re.hasMust(in, start) {
		return Match{}, false
	}
	m := re.getMachine(in)
	// An interrupt during the match unwinds as a matchInterrupted panic from
	// machine.poll; report it as no match -- the search/substitute layers see
	// the failure with the interrupt flag set and message "Interrupted".
	defer func() {
		if r := recover(); r != nil {
			if _, isIntr := r.(matchInterrupted); !isIntr {
				panic(r)
			}
			mm, ok = Match{}, false
		}
		re.putMachine(m)
	}()

	if re.nfa != nil {
		return re.matchAtNFA(m, start)
	}
	if re.cnfa != nil {
		return re.matchAtCountNFA(m, start)
	}
	return re.matchAtBT(m, start)
}

func (re *Regex) matchAtNFA(m *machine, start int) (Match, bool) {
	prog := re.nfa
	var ms, me int
	if re.pf.anchored {
		// Anchored at 0 (start == 0 already checked).
		if len(re.pf.prefix) > 0 && !re.prefixAt(m.in, 0) {
			return Match{}, false
		}
		end := prog.findEndAnchored(m, 0)
		if end < 0 {
			return Match{}, false
		}
		ms, me = 0, end
	} else {
		coldp, _ := prog.fast(re, m, start)
		if coldp < 0 {
			return Match{}, false
		}
		// In the common case the leftmost match starts right at coldp.
		if end := prog.findEndAnchored(m, coldp); end >= 0 {
			ms, me = coldp, end
		} else {
			// Rare case where a partial match began at coldp and died before a
			// later match succeeded (e.g. a*b|c on "aaa...c"). Find the exact
			// leftmost-longest span in one linear pass rather than retrying
			// every start position.
			ms, me = prog.findBoundsMinStart(m, coldp+1)
			if me < 0 {
				return Match{}, false
			}
		}
	}
	return re.finishNFAMatch(m, ms, me), true
}

func (re *Regex) finishNFAMatch(m *machine, start, end int) Match {
	if re.ngroups == 0 {
		return Match{Start: start, End: end, Groups: [][2]int{{start, end}}}
	}
	groups := re.nfa.pikeVM(m, start, end, re.ngroups)
	return Match{Start: start, End: end, Groups: groups}
}

func (re *Regex) matchAtCountNFA(m *machine, start int) (Match, bool) {
	prog := re.cnfa
	var ms, me int
	if re.pf.anchored {
		if len(re.pf.prefix) > 0 && !re.prefixAt(m.in, 0) {
			return Match{}, false
		}
		end := prog.findEndAnchored(m, 0)
		if end < 0 {
			return Match{}, false
		}
		ms, me = 0, end
	} else {
		coldp, _ := prog.fast(re, m, start)
		if coldp < 0 {
			return Match{}, false
		}
		if end := prog.findEndAnchored(m, coldp); end >= 0 {
			ms, me = coldp, end
		} else {
			ms, me = prog.findBoundsMinStart(m, coldp+1)
			if me < 0 {
				return Match{}, false
			}
		}
	}
	return re.finishCountNFAMatch(m, ms, me), true
}

func (re *Regex) finishCountNFAMatch(m *machine, start, end int) Match {
	if re.ngroups == 0 {
		return Match{Start: start, End: end, Groups: [][2]int{{start, end}}}
	}
	groups := re.cnfa.pikeVM(m, start, end, re.ngroups)
	return Match{Start: start, End: end, Groups: groups}
}

func (re *Regex) matchAtBT(m *machine, start int) (Match, bool) {
	in := m.in
	s := start
	if re.prescreen != nil {
		coldp, _ := re.prescreen.fast(re, m, s)
		if coldp < 0 {
			return Match{}, false
		}
		if coldp > s {
			s = coldp
		}
	}
	for ; s <= len(in); s++ {
		if s = re.candidate(in, s); s < 0 {
			break
		}
		if mm, ok := re.bt.execAt(m, s, re.ngroups); ok {
			return mm, true
		}
	}
	return Match{}, false
}

// getMachine returns a machine ready to match in: the Regex's spare one if it
// is free, else a new one.
func (re *Regex) getMachine(in []rune) *machine {
	m := re.spare.Swap(nil)
	if m == nil {
		m = &machine{ic: re.ic, intr: re.intr}
		if re.bt != nil {
			n := 2 * (re.ngroups + 1)
			m.caps = make([]int, n)
			m.bestCaps = make([]int, n)
		}
	}
	m.in = in
	m.steps = 0
	return m
}

// putMachine returns m for reuse. It drops the input so a kept machine does
// not pin the caller's line.
func (re *Regex) putMachine(m *machine) {
	m.in = nil
	// The backtracker's stacks grow with the line; do not keep a huge one
	// alive in the spare machine after a match on a very long line.
	const keepStack = 1 << 16
	if cap(m.btFrames) > keepStack {
		m.btFrames = nil
	}
	if cap(m.btPos) > keepStack {
		m.btPos = nil
	}
	if cap(m.btCnt) > keepStack {
		m.btCnt = nil
	}
	if cap(m.capPool) > 1<<18 {
		m.capPool = nil
	}
	if cap(m.cntCapsA) > 1<<16 {
		m.cntCapsA = nil
		m.cntCapsB = nil
	}
	if cap(m.cntConsume) > 1<<14 || cap(m.cntBoundsC) > 1<<14 || len(m.cntVisited) > 1<<14 {
		m.cntConsume = nil
		m.cntSeeds = nil
		m.cntBoundsA = nil
		m.cntBoundsB = nil
		m.cntBoundsC = nil
		m.cntWork = nil
		m.cntPikeStack = nil
		m.cntVisited = nil
		m.cntConsSeen = nil
		m.cntNextSeen = nil
		m.cntNextIdx = nil
	}
	re.spare.Store(m)
}

// MatchLast returns the rightmost match beginning at or before start (used for
// backward search). A match found at s is the same one MatchAt(in, s) would
// return.
func (re *Regex) MatchLast(in []rune, start int) (mm Match, ok bool) {
	if start < 0 {
		return Match{}, false
	}
	if start > len(in) {
		start = len(in)
	}
	if re.pf.literal {
		return re.matchLiteralLast(in, start)
	}
	if re.pf.minLen > len(in) {
		return Match{}, false
	}
	if maxStart := len(in) - re.pf.minLen; start > maxStart {
		start = maxStart
	}
	if len(re.pf.must) > len(re.pf.prefix) && !re.hasMust(in, 0) {
		return Match{}, false
	}
	if re.intr != nil && re.intr() {
		return Match{}, false
	}
	m := re.getMachine(in)
	defer func() {
		if r := recover(); r != nil {
			if _, isIntr := r.(matchInterrupted); !isIntr {
				panic(r)
			}
			mm, ok = Match{}, false
		}
		re.putMachine(m)
	}()

	if re.nfa != nil {
		return re.matchLastNFA(m, start)
	}
	if re.cnfa != nil {
		return re.matchLastCountNFA(m, start)
	}
	return re.matchLastBT(m, start)
}

func (re *Regex) matchLastNFA(m *machine, start int) (Match, bool) {
	prog := re.nfa
	if re.pf.anchored {
		if len(re.pf.prefix) > 0 && !re.prefixAt(m.in, 0) {
			return Match{}, false
		}
		end := prog.findEndAnchored(m, 0)
		if end < 0 {
			return Match{}, false
		}
		return re.finishNFAMatch(m, 0, end), true
	}
	limit := start
	if len(re.pf.prefix) > 0 {
		last := re.findLastPrefix(m.in, start)
		if last < 0 {
			return Match{}, false
		}
		if end := prog.findEndAnchored(m, last); end >= 0 {
			return re.finishNFAMatch(m, last, end), true
		}
		limit = last - 1
		if limit < 0 {
			return Match{}, false
		}
	}
	ms, me := prog.findBoundsMaxStart(m, limit)
	if me < 0 {
		return Match{}, false
	}
	return re.finishNFAMatch(m, ms, me), true
}

func (re *Regex) matchLastCountNFA(m *machine, start int) (Match, bool) {
	prog := re.cnfa
	if re.pf.anchored {
		if len(re.pf.prefix) > 0 && !re.prefixAt(m.in, 0) {
			return Match{}, false
		}
		end := prog.findEndAnchored(m, 0)
		if end < 0 {
			return Match{}, false
		}
		return re.finishCountNFAMatch(m, 0, end), true
	}
	limit := start
	if len(re.pf.prefix) > 0 {
		last := re.findLastPrefix(m.in, start)
		if last < 0 {
			return Match{}, false
		}
		if end := prog.findEndAnchored(m, last); end >= 0 {
			return re.finishCountNFAMatch(m, last, end), true
		}
		limit = last - 1
		if limit < 0 {
			return Match{}, false
		}
	}
	ms, me := prog.findBoundsMaxStart(m, limit)
	if me < 0 {
		return Match{}, false
	}
	return re.finishCountNFAMatch(m, ms, me), true
}

func (re *Regex) matchLastBT(m *machine, start int) (Match, bool) {
	in := m.in
	if re.prescreen != nil {
		if coldp, _ := re.prescreen.fast(re, m, 0); coldp < 0 {
			return Match{}, false
		}
	}
	for s := start; s >= 0; s-- {
		if re.intr != nil && re.intr() {
			break
		}
		if !re.possibleAt(in, s) {
			continue
		}
		if mm, ok := re.bt.execAt(m, s, re.ngroups); ok {
			return mm, true
		}
	}
	return Match{}, false
}

// NumGroups returns the number of capturing groups.
func (re *Regex) NumGroups() int { return re.ngroups }

// reConv is the nomagic half of nvi's re_conv (ex/ex_subst.c): a textual
// rewrite done before regcomp, blind to bracket expressions, that adds a
// backslash to each bare . [ * and strips the backslash from \. \[ \*. Every
// other \X is kept. So nomagic \[d\] becomes [d\] -- a bracket expression
// holding 'd' and '\' -- and \[.] becomes [\.] (both '\' and '.'), exactly
// as in nvi. (The ~ and \~ half of re_conv is done by the search layer.)
func reConv(src []rune) []rune {
	out := make([]rune, 0, len(src)+4)
	for i := 0; i < len(src); i++ {
		switch r := src[i]; {
		case r == '\\' && i+1 < len(src):
			i++
			switch src[i] {
			case '.', '[', '*':
			default:
				out = append(out, '\\')
			}
			out = append(out, src[i])
		case r == '.' || r == '[' || r == '*':
			out = append(out, '\\', r)
		default:
			out = append(out, r)
		}
	}
	return out
}
