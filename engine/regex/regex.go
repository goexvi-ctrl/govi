// Package regex implements a vi-compatible regular expression engine. vi uses
// POSIX basic regular expressions (BRE) by default, with an optional extended
// (ERE) mode gated on nvi's :set extended. Neither mode is Go's RE2-based
// regexp package (RE2 forbids backreferences). This is a backtracking matcher
// over runes, mirroring nvi's bundled Spencer regex (regex/) plus the vi
// search layer (common/search.c, ex/ex_subst.c re_conv).
//
// The engine works on a single line of runes at a time, matching vi's
// line-oriented search and substitute semantics.
//
// Design notes:
//
//   - One matcher, two parse modes. Options.Extended selects ERE syntax
//     (( ) | + ? {m,n} unescaped) vs BRE (\( \) \{m,n\}, no alternation).
//     Both share the same AST nodes and backtracker.
//   - Backtracking, not RE2. Like Spencer it is a recursive continuation-
//     passing matcher -- required for BRE backreferences, exponential on
//     pathological nested quantifiers. The Interrupt hook lets ^C abort a
//     blown-up match.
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
package regex

import (
	"fmt"
	"sync/atomic"
)

// Options controls compilation.
type Options struct {
	IgnoreCase bool // the 'ignorecase' option; folds case, including in [classes]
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
	// Interrupt, when set, is polled during matching (every pollEvery
	// quantifier iterations); returning true aborts the attempt, which then
	// reports no match. The engine passes its ^C flag; nil means never
	// interrupted.
	Interrupt func() bool
}

// Regex is a compiled pattern. It may be used from several goroutines at
// once, and re-entrantly (an Interrupt hook may itself match with it).
type Regex struct {
	root    node
	ngroups int
	ic      bool
	intr    func() bool
	pf      prefilter // where a match can start (prefilter.go)

	// spare is a machine (match state and capture buffers) kept for reuse,
	// so a run of MatchAt calls -- a search or substitute over many lines --
	// allocates it once. A call takes it with an atomic swap and puts it back
	// when done; a call that finds it taken (concurrent or re-entrant use)
	// makes its own.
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
	return &Regex{
		root:    root,
		ngroups: p.ngroups,
		ic:      opts.IgnoreCase,
		intr:    opts.Interrupt,
		pf:      analyse(root, p.ngroups, opts.IgnoreCase),
	}, nil
}

// MatchAt returns the leftmost-longest match beginning at or after start, or
// ok=false. POSIX semantics, like Spencer's engine: among matches at the
// leftmost matching position, the longest wins. The backtracker explores every
// way to match at that position (the continuation always declines) and keeps
// the captures from the first walk that reached the longest end; exploration
// stops early once a match runs to the end of the input, since nothing can be
// longer. Start positions where the pattern's leading literal runes (or its ^
// anchor) rule a match out are skipped without running the backtracker, and a
// pattern that is entirely literal is matched by comparison alone (see
// prefilter.go).
func (re *Regex) MatchAt(in []rune, start int) (mm Match, ok bool) {
	if start < 0 {
		start = 0
	}
	if re.pf.literal {
		return re.matchLiteral(in, start)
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
	for s := start; s <= len(in); s++ {
		if s = re.candidate(in, s); s < 0 {
			break
		}
		if mm, ok = re.tryAt(m, s); ok {
			return mm, true
		}
	}
	return Match{}, false
}

// tryAt runs the backtracker for a match beginning exactly at s.
func (re *Regex) tryAt(m *machine, s int) (Match, bool) {
	for i := range m.caps {
		m.caps[i] = -1
	}
	m.caps[0] = s
	m.best = -1
	re.root.match(m, s, m.accept)
	if m.best < 0 {
		return Match{}, false
	}
	groups := make([][2]int, re.ngroups+1)
	groups[0] = [2]int{s, m.best}
	for g := 1; g <= re.ngroups; g++ {
		groups[g] = [2]int{m.bestCaps[2*g], m.bestCaps[2*g+1]}
	}
	return Match{Start: s, End: m.best, Groups: groups}, true
}

// matchHere returns the match beginning exactly at s, if there is one: what
// MatchAt(in, s) returns when its match starts at s.
func (re *Regex) matchHere(in []rune, s int) (mm Match, ok bool) {
	if !re.possibleAt(in, s) {
		return Match{}, false
	}
	if re.pf.literal {
		// matchLiteral finds the first match at or after s; only one at s
		// counts here.
		if mm, ok = re.matchLiteral(in, s); ok && mm.Start == s {
			return mm, true
		}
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
	return re.tryAt(m, s)
}

// getMachine returns a machine ready to match in: the Regex's spare one if it
// is free, else a new one.
func (re *Regex) getMachine(in []rune) *machine {
	m := re.spare.Swap(nil)
	if m == nil {
		n := 2 * (re.ngroups + 1)
		m = &machine{ic: re.ic, intr: re.intr, caps: make([]int, n), bestCaps: make([]int, n)}
		m.accept = m.record
	}
	m.in = in
	m.steps = 0
	return m
}

// putMachine returns m for reuse. It drops the input so a kept machine does
// not pin the caller's line.
func (re *Regex) putMachine(m *machine) {
	m.in = nil
	re.spare.Store(m)
}

// MatchLast returns the rightmost match beginning at or before start (used for
// backward search). It tries starts downward; a match found at s is the one
// MatchAt(in, s) would return.
func (re *Regex) MatchLast(in []rune, start int) (Match, bool) {
	if start > len(in) {
		start = len(in)
	}
	for s := start; s >= 0; s-- {
		if re.intr != nil && re.intr() {
			break // interrupted: stop rescanning earlier positions
		}
		if mm, ok := re.matchHere(in, s); ok {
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
