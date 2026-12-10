package regex

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
)

// Differential tests for the optimised MatchAt / MatchLast (start-position
// prefilter, pure-literal fast path, reused machine, inline literal runs).
// The reference below is the matcher as it was before those changes, kept
// verbatim except that node dispatch is a type switch here (so later changes
// to the node methods cannot leak into the reference): a fresh machine per
// call, the backtracker tried at every start position, MatchLast built on
// MatchAt.

type refMachine struct {
	in    []rune
	ic    bool
	caps  []int
	intr  func() bool
	steps int
}

func (m *refMachine) poll() {
	if m.intr == nil {
		return
	}
	if m.steps++; m.steps%pollEvery == 0 && m.intr() {
		panic(matchInterrupted{})
	}
}

func (m *refMachine) eq(a, b rune) bool {
	if m.ic {
		return unicode.ToLower(a) == unicode.ToLower(b)
	}
	return a == b
}

func refMatch(n node, m *refMachine, pos int, k func(int) bool) bool {
	switch n := n.(type) {
	case emptyNode:
		return k(pos)
	case *litNode:
		if pos < len(m.in) && m.eq(m.in[pos], n.r) {
			return k(pos + 1)
		}
		return false
	case anyNode:
		if pos < len(m.in) {
			return k(pos + 1)
		}
		return false
	case *classNode:
		if pos >= len(m.in) {
			return false
		}
		ch := m.in[pos]
		matched := n.pred(ch)
		if m.ic && !matched {
			matched = n.pred(unicode.ToLower(ch)) || n.pred(unicode.ToUpper(ch))
		}
		if matched != n.neg {
			return k(pos + 1)
		}
		return false
	case *concatNode:
		var rec func(i, pos int) bool
		rec = func(i, pos int) bool {
			if i == len(n.nodes) {
				return k(pos)
			}
			return refMatch(n.nodes[i], m, pos, func(p int) bool { return rec(i+1, p) })
		}
		return rec(0, pos)
	case *altNode:
		for _, a := range n.alts {
			m.poll()
			if refMatch(a, m, pos, k) {
				return true
			}
		}
		return false
	case *starNode:
		var rec func(pos int) bool
		rec = func(pos int) bool {
			m.poll()
			if refMatch(n.sub, m, pos, func(p int) bool {
				if p == pos {
					return false
				}
				return rec(p)
			}) {
				return true
			}
			return k(pos)
		}
		return rec(pos)
	case *intervalNode:
		var rec func(count, pos int) bool
		rec = func(count, pos int) bool {
			m.poll()
			if n.hi == -1 || count < n.hi {
				if refMatch(n.sub, m, pos, func(p int) bool {
					if p == pos && count >= n.lo {
						return false
					}
					return rec(count+1, p)
				}) {
					return true
				}
			}
			if count >= n.lo {
				return k(pos)
			}
			return false
		}
		return rec(0, pos)
	case *groupNode:
		o1, o2 := m.caps[2*n.idx], m.caps[2*n.idx+1]
		m.caps[2*n.idx] = pos
		if refMatch(n.sub, m, pos, func(p int) bool {
			save := m.caps[2*n.idx+1]
			m.caps[2*n.idx+1] = p
			if k(p) {
				return true
			}
			m.caps[2*n.idx+1] = save
			return false
		}) {
			return true
		}
		m.caps[2*n.idx], m.caps[2*n.idx+1] = o1, o2
		return false
	case *backrefNode:
		if 2*n.idx+1 >= len(m.caps) {
			return false
		}
		s, e := m.caps[2*n.idx], m.caps[2*n.idx+1]
		if s < 0 || e < 0 {
			return false
		}
		length := e - s
		if pos+length > len(m.in) {
			return false
		}
		// Exact even under ic, as nvi's memcmp (D484).
		for i := 0; i < length; i++ {
			if m.in[pos+i] != m.in[s+i] {
				return false
			}
		}
		return k(pos + length)
	case bolNode:
		if pos == 0 {
			return k(pos)
		}
		return false
	case eolNode:
		if pos == len(m.in) {
			return k(pos)
		}
		return false
	case wordStartNode:
		cur := pos < len(m.in) && isWordRune(m.in[pos])
		prev := pos > 0 && isWordRune(m.in[pos-1])
		if cur && !prev {
			return k(pos)
		}
		return false
	case wordEndNode:
		prev := pos > 0 && isWordRune(m.in[pos-1])
		cur := pos < len(m.in) && isWordRune(m.in[pos])
		if prev && !cur {
			return k(pos)
		}
		return false
	}
	panic(fmt.Sprintf("refMatch: unknown node %T", n))
}

func refMatchAt(re *Regex, in []rune, start int) (mm Match, ok bool) {
	if start < 0 {
		start = 0
	}
	defer func() {
		if r := recover(); r != nil {
			if _, isIntr := r.(matchInterrupted); !isIntr {
				panic(r)
			}
			mm, ok = Match{}, false
		}
	}()
	m := &refMachine{in: in, ic: re.ic, caps: make([]int, 2*(re.ngroups+1)), intr: re.intr}
	bestCaps := make([]int, len(m.caps))
	for s := start; s <= len(in); s++ {
		for i := range m.caps {
			m.caps[i] = -1
		}
		m.caps[0] = s
		best := -1
		refMatch(re.root, m, s, func(p int) bool {
			if p > best {
				best = p
				copy(bestCaps, m.caps)
			}
			return p == len(in)
		})
		if best >= 0 {
			groups := make([][2]int, re.ngroups+1)
			groups[0] = [2]int{s, best}
			for g := 1; g <= re.ngroups; g++ {
				groups[g] = [2]int{bestCaps[2*g], bestCaps[2*g+1]}
			}
			return Match{Start: s, End: best, Groups: groups}, true
		}
	}
	return Match{}, false
}

func refMatchLast(re *Regex, in []rune, start int) (Match, bool) {
	if start > len(in) {
		start = len(in)
	}
	for s := start; s >= 0; s-- {
		if re.intr != nil && re.intr() {
			break
		}
		if mm, ok := refMatchAt(re, in, s); ok && mm.Start == s {
			return mm, true
		}
	}
	return Match{}, false
}

func sameMatch(a Match, aok bool, b Match, bok bool) bool {
	if aok != bok {
		return false
	}
	if !aok {
		return true
	}
	return a.Start == b.Start && a.End == b.End && slices.Equal(a.Groups, b.Groups)
}

// Pattern material. Plain letters dominate so that many patterns are pure
// literals or start with a literal prefix (the fast paths); the rest cover
// every node type, anchors in and out of position, and the parse quirks.
var (
	breTokens = []string{
		"a", "a", "b", "b", "A", "x", " ", "_", "ab", "ba", "aa", "bab",
		".", "[ab]", "[^a]", "[[:alpha:]]", "[A-Z]", "*", "*", `\{1,2\}`, `\{0,1\}`, `\{2,\}`,
		`\(`, `\(`, `\)`, `\)`, `\1`, `\2`, "^", "^", "$", "$", `\<`, `\>`, `\.`, `\*`, `\|`, "[[:<:]]",
	}
	ereTokens = []string{
		"a", "a", "b", "b", "A", "x", " ", "_", "ab", "ba", "aa", "bab",
		".", "[ab]", "[^a]", "[A-Z]", "*", "+", "?", "{1,2}", "{0,1}",
		"(", "(", ")", ")", "|", "^", "^", "$", "$", `\<`, `\>`, `\.`, `\1`,
	}
	inputRunes = []rune("aabbABx _.*^$|")
)

func randPattern(rng *rand.Rand, toks []string) string {
	var b strings.Builder
	for n := 1 + rng.IntN(6); n > 0; n-- {
		b.WriteString(toks[rng.IntN(len(toks))])
	}
	return b.String()
}

func randInput(rng *rand.Rand) []rune {
	in := make([]rune, rng.IntN(13))
	for i := range in {
		in[i] = inputRunes[rng.IntN(len(inputRunes))]
	}
	return in
}

// TestMatchDifferential compares MatchAt and MatchLast against the reference
// over randomized patterns, options, inputs and start positions, reusing each
// compiled Regex across many inputs (machine reuse must not leak state).
func TestMatchDifferential(t *testing.T) {
	rng := rand.New(rand.NewPCG(2026, 12))
	compiled, literal, prefixed, anchored := 0, 0, 0, 0
	for iter := 0; iter < 40000; iter++ {
		opts := Options{
			Magic:      rng.IntN(5) != 0,
			IgnoreCase: rng.IntN(3) == 0,
			Extended:   rng.IntN(3) == 0,
			Alt:        rng.IntN(4) == 0,
		}
		toks := breTokens
		if opts.Extended {
			toks = ereTokens
		}
		pat := randPattern(rng, toks)
		re, err := Compile(pat, opts)
		if err != nil {
			continue
		}
		compiled++
		if re.pf.literal {
			literal++
		}
		if len(re.pf.prefix) > 0 {
			prefixed++
		}
		if re.pf.anchored {
			anchored++
		}
		for k := 0; k < 12; k++ {
			in := randInput(rng)
			if k == 0 {
				in = []rune(strings.Repeat(pat, 1+rng.IntN(2))) // often matches itself
			}
			start := rng.IntN(len(in)+3) - 1
			got, gok := re.MatchAt(in, start)
			want, wok := refMatchAt(re, in, start)
			if !sameMatch(got, gok, want, wok) {
				t.Fatalf("MatchAt %q %+v on %q from %d: got %+v %v, want %+v %v (pf %+v)",
					pat, opts, string(in), start, got, gok, want, wok, re.pf)
			}
			got, gok = re.MatchLast(in, start)
			want, wok = refMatchLast(re, in, start)
			if !sameMatch(got, gok, want, wok) {
				t.Fatalf("MatchLast %q %+v on %q from %d: got %+v %v, want %+v %v (pf %+v)",
					pat, opts, string(in), start, got, gok, want, wok, re.pf)
			}
			for s := 0; s <= len(in)+1; s++ {
				if got, want := re.possibleAt(in, s), re.candidate(in, s) == s; got != want {
					t.Fatalf("possibleAt %q %+v on %q at %d = %v, candidate says %v (pf %+v)",
						pat, opts, string(in), s, got, want, re.pf)
				}
			}
		}
	}
	t.Logf("%d patterns compiled: %d pure literal, %d with a literal prefix, %d anchored", compiled, literal, prefixed, anchored)
	if literal == 0 || prefixed == 0 || anchored == 0 {
		t.Fatal("generator no longer reaches the fast paths")
	}
}

// TestMatchDifferentialLongLines repeats the comparison on longer lines built
// from words, where the prefilter skips most start positions.
func TestMatchDifferentialLongLines(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 9))
	words := []string{"the", "quick", "brown", "fox", "Foo", "foo", "FOO", "lazy", "dog;", "foobar", "  ", "\t", "x"}
	pats := []string{
		"foo", "Foo", "quick", "lazy dog", `\<foo`, `foo\>`, "^the", "dog;$", "^\tx$", `fo*`, `f[o]o`,
		`\(foo\)bar`, `fo\{2\}`, `o\{1,\}b`, "q.ick", `\(o\)\1`, "x$", "^", "$", "^$", "oo", `[[:alpha:]]*`,
	}
	for iter := 0; iter < 400; iter++ {
		var b strings.Builder
		for n := rng.IntN(40); n > 0; n-- {
			b.WriteString(words[rng.IntN(len(words))])
			b.WriteByte(' ')
		}
		in := []rune(b.String())
		for _, p := range pats {
			for _, ic := range []bool{false, true} {
				re, err := Compile(p, Options{Magic: true, IgnoreCase: ic})
				if err != nil {
					t.Fatal(err)
				}
				// Walk the line like :s///g does.
				for pos := 0; pos <= len(in); {
					got, gok := re.MatchAt(in, pos)
					want, wok := refMatchAt(re, in, pos)
					if !sameMatch(got, gok, want, wok) {
						t.Fatalf("%q ic=%v on %q from %d: got %+v %v, want %+v %v", p, ic, string(in), pos, got, gok, want, wok)
					}
					if !gok {
						break
					}
					pos = max(got.End, got.Start+1)
				}
				start := rng.IntN(len(in) + 1)
				got, gok := re.MatchLast(in, start)
				want, wok := refMatchLast(re, in, start)
				if !sameMatch(got, gok, want, wok) {
					t.Fatalf("MatchLast %q ic=%v on %q from %d: got %+v %v, want %+v %v", p, ic, string(in), start, got, gok, want, wok)
				}
			}
		}
	}
}

// TestMatchConcurrentAndReentrant uses one Regex from several goroutines and
// from inside its own Interrupt hook. Each call must get its own match state:
// the results must equal the reference's. Run under -race this also checks
// the spare-machine handoff.
func TestMatchConcurrentAndReentrant(t *testing.T) {
	var re *Regex
	var inner []string
	hook := func() bool {
		// Re-entrant use while the outer match holds the spare machine.
		m, ok := re.MatchAt([]rune("xxaab"), 0)
		inner = append(inner, fmt.Sprint(m.Start, m.End, m.Groups, ok))
		return false
	}
	var err error
	// Use a long input (> pollEvery) without a mandatory literal substring so
	// the linear NFA polls the interrupt hook and exercises re-entrancy.
	re, err = Compile(`\(a*\)*[bc]`, Options{Magic: true, Interrupt: hook})
	if err != nil {
		t.Fatal(err)
	}
	in := []rune(strings.Repeat("a", pollEvery*2) + "d")
	got, gok := re.MatchAt(in, 0)
	if gok {
		t.Fatalf("outer match: got %+v, want no match", got)
	}
	if len(inner) == 0 {
		t.Fatal("the hook never ran; the test does not exercise re-entrancy")
	}
	hookOff := re.intr
	re.intr = nil
	m, ok := refMatchAt(re, []rune("xxaab"), 0)
	re.intr = hookOff
	for _, s := range inner {
		if want := fmt.Sprint(m.Start, m.End, m.Groups, ok); s != want {
			t.Fatalf("re-entrant NFA match: got %s, want %s", s, want)
		}
	}

	// Also exercise re-entrancy inside the iterative backtracking VM.
	inner = nil
	var reBT *Regex
	hookBT := func() bool {
		m, ok := reBT.MatchAt([]rune("aaabb"), 0)
		inner = append(inner, fmt.Sprint(m.Start, m.End, m.Groups, ok))
		return false
	}
	reBT, err = Compile(`^\(a*\)*\([ab]\)\2$`, Options{Magic: true, Interrupt: hookBT})
	if err != nil {
		t.Fatal(err)
	}
	inBT := []rune(strings.Repeat("a", 14) + "b")
	got, gok = reBT.MatchAt(inBT, 0)
	hookBTOff := reBT.intr
	reBT.intr = nil
	want, wok := refMatchAt(reBT, inBT, 0)
	mBT, okBT := refMatchAt(reBT, []rune("aaabb"), 0)
	reBT.intr = hookBTOff
	if !sameMatch(got, gok, want, wok) {
		t.Fatalf("outer backref match: got %+v %v, want %+v %v", got, gok, want, wok)
	}
	if len(inner) == 0 {
		t.Fatal("the backref hook never ran; the test does not exercise re-entrancy")
	}
	for _, s := range inner {
		if want := fmt.Sprint(mBT.Start, mBT.End, mBT.Groups, okBT); s != want {
			t.Fatalf("re-entrant backref match: got %s, want %s", s, want)
		}
	}

	var shared []*Regex
	for _, p := range []string{`\(a\)\(b*\)\1`, "ab", `b\{1,\}a`, "^a", `[ab]*x`, `\(a*b*\)\{0,255\}`, `\(\(a\{0,2\}\)\{0,80\}\)\{0,80\}`} {
		re, err := Compile(p, Options{Magic: true})
		if err != nil {
			t.Fatal(err)
		}
		shared = append(shared, re)
	}
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			rng := rand.New(rand.NewPCG(uint64(g), 1))
			for i := 0; i < 3000; i++ {
				re := shared[rng.IntN(len(shared))]
				in := randInput(rng)
				got, gok := re.MatchAt(in, 0)
				want, wok := refMatchAt(re, in, 0)
				if !sameMatch(got, gok, want, wok) {
					t.Errorf("goroutine %d: %q: got %+v %v, want %+v %v", g, string(in), got, gok, want, wok)
					return
				}
			}
		}(g)
	}
	wg.Wait()
}

// TestMatchLastLongLineLinear: a backward search on a long line whose only
// prefix occurrence is at the start tests each start position in O(1). When
// matchHere scanned forward to the next prefix occurrence from every position,
// this took tens of seconds; the bound leaves wide room for -race and slow
// machines.
func TestMatchLastLongLineLinear(t *testing.T) {
	const n = 400000
	in := []rune("foo" + strings.Repeat("a", n))
	for _, opts := range []Options{{Magic: true}, {Magic: true, IgnoreCase: true}} {
		re, err := Compile(`foo\(a\)`, opts)
		if err != nil {
			t.Fatal(err)
		}
		begin := time.Now()
		m, ok := re.MatchLast(in, len(in))
		if el := time.Since(begin); el > 3*time.Second {
			t.Errorf("MatchLast %+v on a %d-rune line took %v", opts, len(in), el)
		}
		if !ok || m.Start != 0 || m.End != 4 {
			t.Errorf("MatchLast %+v = %+v %v, want [0,4)", opts, m, ok)
		}
	}
}

// TestMatchDifferentialStructured compares MatchAt and MatchLast against the
// frozen reference on structured patterns with nested groups, nullable
// quantifiers, alternations, backreferences, and large (>64-state) NFAs.
func TestMatchDifferentialStructured(t *testing.T) {
	cases := []struct {
		pat  string
		opts Options
		ins  []string
	}{
		{`((()|a)a*)*`, Options{Magic: true, Extended: true}, []string{"", "a", "aa", "b", "ba"}},
		{`((a|())a*)*`, Options{Magic: true, Extended: true}, []string{"", "a", "aa", "b"}},
		{`((a*)|(b*))*`, Options{Magic: true, Extended: true}, []string{"", "a", "b", "ab", "ba"}},
		{`((a*)(b*))*`, Options{Magic: true, Extended: true}, []string{"", "a", "b", "ab", "aabb"}},
		{`((a?){1,2})*`, Options{Magic: true, Extended: true}, []string{"", "a", "aa", "aaa", "b"}},
		{`(a|ab)(c|bc)`, Options{Magic: true, Extended: true}, []string{"abc", "ac", "abbc", "xabc"}},
		{`a*b|c`, Options{Magic: true, Extended: true}, []string{"c", "aaac", "aaab", "aaaa"}},
		{`(a{65,70})`, Options{Magic: true, Extended: true}, []string{strings.Repeat("a", 64), strings.Repeat("a", 68), strings.Repeat("a", 80)}},
		{`\(a*\)\1`, Options{Magic: true}, []string{"", "a", "aa", "aaa", "aaaa", "baab"}},
		{`\(a*\)*\1`, Options{Magic: true}, []string{"", "a", "aa", "aaa"}},
		{`\(a\{0,1\}\)\1`, Options{Magic: true}, []string{"", "a", "aa", "b"}},
		{`\(a\)\{0,2\}\1`, Options{Magic: true}, []string{"", "a", "aa", "aaa", "b"}},
		{`\(a\)\1`, Options{Magic: true, IgnoreCase: true}, []string{"aA", "Aa", "aAA", "ab"}},
		{`\<^a\>$`, Options{Magic: true}, []string{"a", "ab", " a", ""}},
		{`\<a\>\<b\>`, Options{Magic: true}, []string{"ab", "a b"}},
	}
	for _, tc := range cases {
		re, err := Compile(tc.pat, tc.opts)
		if err != nil {
			t.Fatalf("compile %q: %v", tc.pat, err)
		}
		for _, s := range tc.ins {
			in := []rune(s)
			for start := -1; start <= len(in)+1 && start <= 5; start++ {
				got, gok := re.MatchAt(in, start)
				want, wok := refMatchAt(re, in, start)
				if !sameMatch(got, gok, want, wok) {
					t.Fatalf("MatchAt %q %+v on %q from %d: got %+v %v, want %+v %v",
						tc.pat, tc.opts, s, start, got, gok, want, wok)
				}
				got, gok = re.MatchLast(in, start)
				want, wok = refMatchLast(re, in, start)
				if !sameMatch(got, gok, want, wok) {
					t.Fatalf("MatchLast %q %+v on %q from %d: got %+v %v, want %+v %v",
						tc.pat, tc.opts, s, start, got, gok, want, wok)
				}
			}
		}
	}
}

// TestBackrefPrescreenIgnoreCase: under ignorecase the group matches without
// case but the back-reference compares the captured text exactly (nvi's
// Spencer regex uses memcmp, D484). The prescreen NFA that stands in for the
// back-reference (a copy of the group, compiled with ic) must still accept
// every line the real pattern matches, including letters that only a folded
// class accepts (the Kelvin sign lowercases to 'k').
func TestBackrefPrescreenIgnoreCase(t *testing.T) {
	cases := []struct {
		pat, in string
		want    string // the matched text, "" for no match
	}{
		{`\(d\)\1`, "xDd", ""},
		{`\(d\)\1`, "xdd", "dd"},
		{`\(d\)\1`, "xDD", "DD"},
		{`\(d\)\1`, "Dd dD DD", "DD"},
		{`\([K]\)\1`, "K\u212a", ""},
		{`\([K]\)\1`, "kk", "kk"},
		{`\([k]\)\1`, "\u212a\u212a", "\u212a\u212a"},
		{`\([^K]\)\1`, "\u212aK", ""},
		{`\([I]\)\1`, "i\u0130", ""},
		{"\\([\u2126]\\)\\1", "\u2126\u03c9 \u2126\u2126", "\u2126\u2126"},
		{`x\([k-m]*\)y\1`, "xKly\u212aL", ""},
		{`x\([k-m]*\)y\1`, "xK\u212aly-xK\u212aly\u212al", ""},
		{`x\([k-m]*\)y\1`, "xK\u212aly-xK\u212alyK\u212al", "xK\u212alyK\u212al"},
		{`\(a\)\(\1b\)\2`, "AAbAB AAbAb", "AAbAb"},
	}
	for _, tc := range cases {
		re, err := Compile(tc.pat, Options{Magic: true, IgnoreCase: true})
		if err != nil {
			t.Fatalf("compile %q: %v", tc.pat, err)
		}
		in := []rune(tc.in)
		want, wok := refMatchAt(re, in, 0)
		if wok != (tc.want != "") || wok && string(in[want.Start:want.End]) != tc.want {
			t.Errorf("reference %q on %q: got %+v %v, want %q", tc.pat, tc.in, want, wok, tc.want)
		}
		got, gok := re.MatchAt(in, 0)
		if !sameMatch(got, gok, want, wok) {
			t.Errorf("MatchAt %q on %q: got %+v %v, want %+v %v", tc.pat, tc.in, got, gok, want, wok)
		}
		got, gok = re.MatchLast(in, len(in))
		want, wok = refMatchLast(re, in, len(in))
		if !sameMatch(got, gok, want, wok) {
			t.Errorf("MatchLast %q on %q: got %+v %v, want %+v %v", tc.pat, tc.in, got, gok, want, wok)
		}
	}
}

// forceCountNFA returns a copy of re that routes matching through the
// counter-based NFA engine instead of the flat NFA or literal fast path.
func forceCountNFA(re *Regex) *Regex {
	pf := re.pf
	pf.literal = false
	return &Regex{
		root:    re.root,
		ngroups: re.ngroups,
		ic:      re.ic,
		intr:    re.intr,
		pf:      pf,
		cnfa:    compileCountNFA(re.root, re.ic),
	}
}

// TestCountNFADifferential forces every backreference-free pattern onto the
// counter-based NFA engine and checks exact equality with the frozen reference
// for MatchAt and MatchLast across randomized, structured, and deeply nested
// patterns (including >8 counter slots and >64 empty-check slots).
func TestCountNFADifferential(t *testing.T) {
	rng := rand.New(rand.NewPCG(2026, 457))
	checked := 0
	for iter := 0; iter < 25000; iter++ {
		opts := Options{
			Magic:      rng.IntN(5) != 0,
			IgnoreCase: rng.IntN(3) == 0,
			Extended:   rng.IntN(3) == 0,
			Alt:        rng.IntN(4) == 0,
		}
		toks := breTokens
		if opts.Extended {
			toks = ereTokens
		}
		pat := randPattern(rng, toks)
		re, err := Compile(pat, opts)
		if err != nil || hasBackref(re.root) {
			continue
		}
		cre := forceCountNFA(re)
		checked++
		for k := 0; k < 8; k++ {
			in := randInput(rng)
			if k == 0 {
				in = []rune(strings.Repeat(pat, 1+rng.IntN(2)))
			}
			start := rng.IntN(len(in)+3) - 1
			got, gok := cre.MatchAt(in, start)
			want, wok := refMatchAt(re, in, start)
			if !sameMatch(got, gok, want, wok) {
				t.Fatalf("countNFA MatchAt %q %+v on %q from %d: got %+v %v, want %+v %v",
					pat, opts, string(in), start, got, gok, want, wok)
			}
			got, gok = cre.MatchLast(in, start)
			want, wok = refMatchLast(re, in, start)
			if !sameMatch(got, gok, want, wok) {
				t.Fatalf("countNFA MatchLast %q %+v on %q from %d: got %+v %v, want %+v %v",
					pat, opts, string(in), start, got, gok, want, wok)
			}
		}
	}
	t.Logf("countNFA differential checked %d random backreference-free patterns", checked)

	// Structured patterns including spillover of cntVec (>8 nested intervals)
	// and zeroVec (>64 nested empty-checking loops).
	deepCnt := "a"
	for i := 0; i < 10; i++ {
		deepCnt = "(" + deepCnt + "){1,2}"
	}
	deepZero := "a*"
	for i := 0; i < 70; i++ {
		deepZero = "(" + deepZero + ")*"
	}
	structured := []struct {
		pat  string
		opts Options
		ins  []string
	}{
		{`((()|a)a*)*`, Options{Magic: true, Extended: true}, []string{"", "a", "aa", "b", "ba"}},
		{`((a|())a*)*`, Options{Magic: true, Extended: true}, []string{"", "a", "aa", "b"}},
		{`((a*)|(b*))*`, Options{Magic: true, Extended: true}, []string{"", "a", "b", "ab", "ba"}},
		{`((a*)(b*))*`, Options{Magic: true, Extended: true}, []string{"", "a", "b", "ab", "aabb"}},
		{`((a?){1,2})*`, Options{Magic: true, Extended: true}, []string{"", "a", "aa", "aaa", "b"}},
		{`((a*){2,3}){1,2}`, Options{Magic: true, Extended: true}, []string{"", "a", "aa", "aaa", "b"}},
		{`(a|ab)(c|bc)`, Options{Magic: true, Extended: true}, []string{"abc", "ac", "abbc", "xabc"}},
		{`a*b|c`, Options{Magic: true, Extended: true}, []string{"c", "aaac", "aaab", "aaaa"}},
		{`((a*){0,1})b`, Options{Magic: true, Extended: true}, []string{"b", "ab", "aab", "xb"}},
		{`((a*)+)b`, Options{Magic: true, Extended: true}, []string{"b", "ab", "aab", "xb"}},
		{`\<^a\>$`, Options{Magic: true}, []string{"a", "ab", " a", ""}},
		{`((^|a){1,3})`, Options{Magic: true, Extended: true}, []string{"", "a", "aa", "ba"}},
		{`((\<|a){2,4})`, Options{Magic: true, Extended: true}, []string{"", "a", "aa", " a", "b"}},
		{`(($|a*){1,3})`, Options{Magic: true, Extended: true}, []string{"", "a", "aa", "ab"}},
		{`((a*){2,2})`, Options{Magic: true, Extended: true}, []string{"", "a", "aa", "b"}},
		{`((a*)(b*)){1,3}`, Options{Magic: true, Extended: true}, []string{"", "a", "b", "ab", "ba", "aba"}},
		{`(((x{0,2}))((y{0,2}))){1,3}`, Options{Magic: true, Extended: true}, []string{"", "x", "y", "xy", "yx", "xxyy"}},
		{`((a*b*){2,})`, Options{Magic: true, Extended: true}, []string{"", "a", "b", "ab", "ba", "aba"}},
		{`((a?){3,})`, Options{Magic: true, Extended: true}, []string{"", "a", "aa", "aaa", "aaaa"}},
		{`a\{2,4\}`, Options{Magic: true}, []string{"", "a", "aa", "aaa", "aaaa", "aaaaa"}},
		{`\(a*\)\{2,4\}`, Options{Magic: true}, []string{"", "a", "aa", "aaa", "baab"}},
		{deepCnt, Options{Magic: true, Extended: true}, []string{"", "a", "aa", "aaa", "baab"}},
		{deepZero + "b", Options{Magic: true, Extended: true}, []string{"b", "ab", "aab", "aa"}},
	}
	for _, tc := range structured {
		re, err := Compile(tc.pat, tc.opts)
		if err != nil {
			t.Fatalf("compile %q: %v", tc.pat, err)
		}
		cre := forceCountNFA(re)
		for _, s := range tc.ins {
			in := []rune(s)
			for start := -1; start <= len(in)+1 && start <= 5; start++ {
				got, gok := cre.MatchAt(in, start)
				want, wok := refMatchAt(re, in, start)
				if !sameMatch(got, gok, want, wok) {
					t.Fatalf("countNFA MatchAt %q on %q from %d: got %+v %v, want %+v %v",
						tc.pat, s, start, got, gok, want, wok)
				}
				got, gok = cre.MatchLast(in, start)
				want, wok = refMatchLast(re, in, start)
				if !sameMatch(got, gok, want, wok) {
					t.Fatalf("countNFA MatchLast %q on %q from %d: got %+v %v, want %+v %v",
						tc.pat, s, start, got, gok, want, wok)
				}
			}
		}
	}
}

// TestLargeCountedRepeatsDifferential checks large counted repeats of nullable
// and non-nullable bodies, nested repeats, and patterns just below and above
// maxNFAInsts against both the frozen reference (on inputs where the reference
// finishes) and between the flat NFA and counter-based NFA on long inputs.
func TestLargeCountedRepeatsDifferential(t *testing.T) {
	cases := []struct {
		pat      string
		opts     Options
		wantFlat bool // true => compiled to flat nfaProg, false => compiled to countNFA
		refIns   []string
		longIns  []string
	}{
		// Just below maxNFAInsts (compacted flat NFA):
		{`\(a*b*\)\{0,255\}`, Options{Magic: true}, true,
			[]string{"", "a", "b", "ab", "ba", "aba", "z", "zabz"},
			[]string{strings.Repeat("ab", 40) + "z", strings.Repeat("ba", 100) + "z"}},
		{`\(a*b*\)\{0,255\}`, Options{Magic: true, IgnoreCase: true}, true,
			[]string{"", "A", "bA", "zAbZ"},
			[]string{strings.Repeat("Ab", 30) + "z"}},
		{`\(a\*b\*\)\{0,255\}`, Options{Magic: false}, true,
			[]string{"", "a", "ab", "ba", "zab"},
			[]string{strings.Repeat("ab", 30) + "z"}},
		{`\(x\{0,3\}y\{0,3\}\)\{1,200\}`, Options{Magic: true}, true,
			[]string{"", "x", "y", "xy", "yx", "xxyy", "z", "zxyz"},
			[]string{strings.Repeat("xy", 40) + "z", strings.Repeat("xxyy", 30) + "z"}},
		{`\(x\{0,3\}y\{0,3\}\)\{1,200\}`, Options{Magic: true, IgnoreCase: true}, true,
			[]string{"", "Xy", "Yx", "zXYz"},
			[]string{strings.Repeat("Xy", 35) + "z"}},
		{`((a*)(b*)){0,255}`, Options{Magic: true, Extended: true}, true,
			[]string{"", "a", "b", "ab", "ba", "ababa", "z"},
			[]string{strings.Repeat("ab", 40) + "z"}},
		{`(a{255})`, Options{Magic: true, Extended: true}, true,
			[]string{"", "a", strings.Repeat("a", 254), strings.Repeat("a", 255), "x" + strings.Repeat("a", 260)},
			[]string{strings.Repeat("a", 300)}},
		{`(a{254,255})`, Options{Magic: true, Extended: true}, true,
			[]string{"", strings.Repeat("a", 253), strings.Repeat("a", 254), strings.Repeat("a", 255), "x" + strings.Repeat("a", 260)},
			[]string{strings.Repeat("a", 300)}},
		{`(a{255,})`, Options{Magic: true, Extended: true}, true,
			[]string{"", strings.Repeat("a", 254), strings.Repeat("a", 255), strings.Repeat("a", 260)},
			[]string{strings.Repeat("a", 400)}},
		{`((a{80}){80})`, Options{Magic: true, Extended: true}, true,
			[]string{"", "a", strings.Repeat("a", 100)},
			nil},
		{`((a{90}){89})`, Options{Magic: true, Extended: true}, true,
			[]string{"", "a", strings.Repeat("a", 100)},
			nil},
		{`((a{20}){20})`, Options{Magic: true, Extended: true}, true,
			[]string{"", "a", strings.Repeat("a", 400), "x" + strings.Repeat("a", 410)},
			[]string{strings.Repeat("a", 450)}},

		// Above maxNFAInsts (counter-based NFA, never backtracker):
		{`((a{90}){90})`, Options{Magic: true, Extended: true}, false,
			[]string{"", "a", strings.Repeat("a", 100)},
			nil},
		{`((a{100}){100})`, Options{Magic: true, Extended: true}, false,
			[]string{"", "a", strings.Repeat("a", 100)},
			nil},
		{`(a{0,255}){0,255}`, Options{Magic: true, Extended: true}, false,
			[]string{"", "a", "aa", "b", "bab"},
			nil},
		{`(a{1,255}){1,255}`, Options{Magic: true, Extended: true}, false,
			[]string{"", "a", "aa", "b", "bab"},
			nil},
		{`((x{0,3}y{0,3}){1,200}){1,200}`, Options{Magic: true, Extended: true}, false,
			[]string{"", "x", "y", "xy", "yx", "z", "zxyz"},
			nil},
		{`((a*b*){0,100}){0,100}`, Options{Magic: true, Extended: true}, false,
			[]string{"", "a", "b", "ab", "ba", "z", "zab"},
			nil},
		{`((a*b*){0,100}){0,100}`, Options{Magic: true, Extended: true, IgnoreCase: true}, false,
			[]string{"", "A", "bA", "zAb"},
			nil},
		{`\(\(a\*b\*\)\{0,100\}\)\{0,100\}`, Options{Magic: false}, false,
			[]string{"", "a", "b", "ab", "ba", "z", "zab"},
			nil},
		{`\(\(a\{0,2\}\)\{0,80\}\)\{0,80\}`, Options{Magic: true}, false,
			[]string{"", "a", "aa", "baab"},
			nil},
		{`((a{255}){255})`, Options{Magic: true, Extended: true}, false,
			[]string{"", "a", "aaa"},
			nil},
	}

	for _, tc := range cases {
		re, err := Compile(tc.pat, tc.opts)
		if err != nil {
			t.Fatalf("compile %q %+v: %v", tc.pat, tc.opts, err)
		}
		if re.bt != nil {
			t.Fatalf("%q %+v unexpectedly fell back to backtracker", tc.pat, tc.opts)
		}
		if tc.wantFlat && re.nfa == nil {
			t.Fatalf("%q %+v: expected flat NFA, got countNFA", tc.pat, tc.opts)
		}
		if !tc.wantFlat && re.cnfa == nil {
			t.Fatalf("%q %+v: expected countNFA, got flat NFA (%d insts)", tc.pat, tc.opts, len(re.nfa.insts))
		}
		for _, s := range tc.refIns {
			in := []rune(s)
			for start := 0; start <= len(in) && start <= 3; start++ {
				got, gok := re.MatchAt(in, start)
				want, wok := refMatchAt(re, in, start)
				if !sameMatch(got, gok, want, wok) {
					t.Fatalf("MatchAt %q %+v on %q from %d: got %+v %v, want %+v %v",
						tc.pat, tc.opts, s, start, got, gok, want, wok)
				}
				got, gok = re.MatchLast(in, start)
				want, wok = refMatchLast(re, in, start)
				if !sameMatch(got, gok, want, wok) {
					t.Fatalf("MatchLast %q %+v on %q from %d: got %+v %v, want %+v %v",
						tc.pat, tc.opts, s, start, got, gok, want, wok)
				}
			}
		}
		// Cross-check flat NFA vs countNFA on longer inputs where refMatch is exponential.
		if tc.wantFlat && len(tc.longIns) > 0 {
			cre := forceCountNFA(re)
			for _, s := range tc.longIns {
				in := []rune(s)
				for _, start := range []int{0, 1, len(in) / 2, len(in)} {
					got, gok := re.MatchAt(in, start)
					want, wok := cre.MatchAt(in, start)
					if !sameMatch(got, gok, want, wok) {
						t.Fatalf("flat vs countNFA MatchAt %q len=%d from %d: flat %+v %v, count %+v %v",
							tc.pat, len(in), start, got, gok, want, wok)
					}
					got, gok = re.MatchLast(in, start)
					want, wok = cre.MatchLast(in, start)
					if !sameMatch(got, gok, want, wok) {
						t.Fatalf("flat vs countNFA MatchLast %q len=%d from %d: flat %+v %v, count %+v %v",
							tc.pat, len(in), start, got, gok, want, wok)
					}
				}
			}
		}
	}
}
