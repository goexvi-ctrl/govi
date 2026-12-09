package regex

import (
	"strings"
	"testing"
	"time"
)

func mustCompile(t *testing.T, pat string, ic bool) *Regex {
	t.Helper()
	re, err := Compile(pat, Options{Magic: true, IgnoreCase: ic})
	if err != nil {
		t.Fatalf("compile %q: %v", pat, err)
	}
	return re
}

// Compile errors and their texts follow Spencer's regcomp/regerror (what nvi
// bundles and displays after an "RE error: " prefix).
func TestCompileErrors(t *testing.T) {
	cases := []struct{ pat, want string }{
		{`a**`, "repetition-operator operand invalid"},
		{`a*\{2\}`, "repetition-operator operand invalid"},
		{`a\{2\}\{2\}`, "repetition-operator operand invalid"},
		{`\{2\}`, "repetition-operator operand invalid"},
		{`\}`, "parentheses not balanced"},
		{`a\)`, "parentheses not balanced"},
		{`\(a`, "parentheses not balanced"},
		{`a\`, `trailing backslash (\)`},
		{`a\{3,1\}`, "invalid repetition count(s)"},
		{`a\{256\}`, "invalid repetition count(s)"},
		{`a\{2x\}`, "invalid repetition count(s)"},
		{`a\{2`, "braces not balanced"},
		{`a\{1,`, "braces not balanced"},
		{`a\{1,2`, "braces not balanced"},
		{`a\{1x`, "braces not balanced"},
		// D198: a bad count is REG_BADBR before the missing close is
		// noticed (Spencer p_count / "count <= count2" run first), and a
		// "\(" that ends the pattern is REG_EPAREN, not REG_EMPTY.
		{`a\{`, "invalid repetition count(s)"},
		{`a\{x`, "invalid repetition count(s)"},
		{`a\{,2\}`, "invalid repetition count(s)"},
		{`a\{2,1`, "invalid repetition count(s)"},
		{`a\{300`, "invalid repetition count(s)"},
		{`a\{1,300`, "invalid repetition count(s)"},
		{`a\{1,2,3\}`, "invalid repetition count(s)"},
		{`a\{99999999999999999999\}`, "invalid repetition count(s)"},
		{`\(`, "parentheses not balanced"},
		{`a\(`, "parentheses not balanced"},
		{`\(\(a\)`, "parentheses not balanced"},
		{`\(a\)\2`, "invalid backreference number"},
		{`[[.foo.]]`, "invalid collating element"},
		// Spencer repeat REP(0,0) drops the operand; a pattern left empty is
		// REG_EMPTY. \{0,\} / \{0,n>0\} stay valid.
		{`a\{0\}`, "empty (sub)expression"},
		{`a\{0,0\}`, "empty (sub)expression"},
		{`\(a\{0\}\)`, "empty (sub)expression"},
		{`a\{0\}b\{0\}`, "empty (sub)expression"},
		{`[z-a]`, "invalid character range"},
		{`[abc`, "brackets ([ ]) not balanced"},
		{`[[:bogus:]]`, "invalid character class"},
		{`\1`, "invalid backreference number"},
	}
	for _, tc := range cases {
		_, err := Compile(tc.pat, Options{Magic: true})
		if err == nil {
			t.Errorf("compile %q: no error, want %q", tc.pat, tc.want)
			continue
		}
		if err.Error() != tc.want {
			t.Errorf("compile %q: error %q, want %q", tc.pat, err.Error(), tc.want)
		}
	}
	// The same rules in nomagic: \* not in first position and not after an
	// atom is a bad repetition; a first \* is a literal star.
	if _, err := Compile(`a\*\*`, Options{Magic: false}); err == nil || err.Error() != "repetition-operator operand invalid" {
		t.Errorf(`nomagic a\*\*: err %v`, err)
	}
	re := mustCompileOpts(t, `\*x`, Options{Magic: false})
	if m, ok := re.MatchAt([]rune("z*x"), 0); !ok || m.Start != 1 || m.End != 3 {
		t.Errorf(`nomagic \*x: got %+v ok=%v, want 1-3`, m, ok)
	}
	// Still-valid forms.
	for _, ok := range []string{`*a`, `^*a`, `a\{2,\}`, `a\{0,255\}`, `a\{0,1\}`, `a\{0,\}`, `x\(\)y`, `[]a]`, `[a-]`} {
		if _, err := Compile(ok, Options{Magic: true}); err != nil {
			t.Errorf("compile %q: unexpected error %v", ok, err)
		}
	}
	// \{0\} drops the atom: a\{0\}b is just b (Spencer DROP).
	reDrop := mustCompileOpts(t, `a\{0\}b`, Options{Magic: true})
	if m, ok := reDrop.MatchAt([]rune("abc"), 0); !ok || m.Start != 1 || m.End != 2 {
		t.Errorf(`a\{0\}b on "abc": got %+v ok=%v, want 1-2`, m, ok)
	}
}

func mustCompileOpts(t *testing.T, pat string, o Options) *Regex {
	t.Helper()
	re, err := Compile(pat, o)
	if err != nil {
		t.Fatalf("compile %q: %v", pat, err)
	}
	return re
}

func TestMatchBasic(t *testing.T) {
	cases := []struct {
		pat, in    string
		start, end int // expected whole-match offsets, or -1 if no match
	}{
		{"abc", "xabcx", 1, 4},
		{"a.c", "xazcx", 1, 4},
		{"a*", "aaab", 0, 3},
		{"ab*c", "ac", 0, 2},
		{"ab*c", "abbbc", 0, 5},
		{"^abc", "abcdef", 0, 3},
		{"abc$", "xxabc", 2, 5},
		{"^$", "", 0, 0},
		{"[a-c]x", "zbx", 1, 3},
		{"[^0-9]", "12a3", 2, 3},
		{"[[:digit:]]*", "42abc", 0, 2},
		// Collating [[.c.]] and equivalence [[=c=]] elements: in the C locale
		// each is just its own character, usable as a range endpoint.
		{"[[=a=]]", "z a", 2, 3},
		{"[[.-.]]x", "a-x", 1, 3},
		{"[[.a.]-[.c.]]", "zb", 1, 2},
		// Named collating elements resolve through Spencer's cname.h table:
		// [[.tab.]] matches a tab, [[.comma.]] a ',', and a named endpoint
		// works in a range (nvi regcomp.c p_b_coll_elem, fixed 2026-07-06).
		{"[[.tab.]]", "a\tb", 1, 2},
		{"[[.comma.]]x", "a,x", 1, 3},
		{"[[.newline.]]", "a\nb", 1, 2},
		{"[[.space.]-[.tilde.]]", "\t!", 1, 2},
		{`\(ab\)\1`, "abab", 0, 4},
		{`a\{2,3\}`, "aaaa", 0, 3},
		{`a\{2\}`, "aaaa", 0, 2},
		{`\<word\>`, "a word here", 2, 6},
		// No BRE alternation: \| is an escaped ordinary '|' (Spencer/nvi).
		{`foo\|bar`, "a foo|bar b", 2, 9},
		{`foo\|bar`, "xbar", -1, -1},
		// POSIX leftmost-longest (Spencer): the greedy-prefix parse is not
		// enough when a later optional part could extend the match.
		{`a*\(ab\)\{0,1\}`, "aab", 0, 3},
		{`ab*\(bc\)\{0,1\}`, "abbc", 0, 4},
		{`x*\(xy\)\{0,1\}z*`, "xxy", 0, 3},
		// * after ^ is an ordinary character (Spencer p_simp_re starordinary):
		// the anchor is not a repeatable atom.
		{`^*a`, "*ab", 0, 2},
		{`^*a`, "x*a", -1, -1},
		// Only the very first ^ anchors (Spencer p_bre EATs it before its
		// loop): the second ^ of ^^ is a literal, as is a mid-pattern ^.
		// Found by the BRE fuzzer (seed 1783752283655725000, %s#^^#2X2#g).
		{`^^`, "^abc", 0, 1},
		{`^^`, "abc", -1, -1},
		{`^^^`, "^^z", 0, 2},
		{`a^b`, "a^b", 0, 3},
		// ^ right after \( anchors (recursive p_bre); later in the group it
		// is ordinary.
		{`\(^a\)Z`, "aZb", 0, 2},
		{`\(b^c\)`, "b^c", 0, 3},
		// $ is symmetric already: anchor only as the last atom (or before
		// \)); elsewhere, and before a repetition, it is ordinary.
		{`$$`, "a$", 1, 2},
		{`a$b`, "a$b", 0, 3},
		// A leading * is ordinary too, at the top level and in a group.
		{`*a`, "z*a", 1, 3},
		{`\(*a\)`, "z*a", 1, 3},
		{`\.`, "a.b", 1, 2},
		{"xyz", "abc", -1, -1},
		// POSIX/nvi: an escaped ordinary character is that literal character.
		// \t is the letter t and \n the letter n, never tab/newline (vim).
		{`a\tb`, "xatbx", 1, 4},
		{`a\tb`, "a\tb", -1, -1},
		{`a\nb`, "xanbx", 1, 4},
	}
	for _, tc := range cases {
		re := mustCompile(t, tc.pat, false)
		m, ok := re.MatchAt([]rune(tc.in), 0)
		if tc.start < 0 {
			if ok {
				t.Errorf("%q on %q: expected no match, got %+v", tc.pat, tc.in, m)
			}
			continue
		}
		if !ok {
			t.Errorf("%q on %q: expected match, got none", tc.pat, tc.in)
			continue
		}
		if m.Start != tc.start || m.End != tc.end {
			t.Errorf("%q on %q: got [%d,%d), want [%d,%d)", tc.pat, tc.in, m.Start, m.End, tc.start, tc.end)
		}
	}
}

func TestIgnoreCase(t *testing.T) {
	re := mustCompile(t, "abc", true)
	if _, ok := re.MatchAt([]rune("xABCy"), 0); !ok {
		t.Fatal("ignorecase match failed")
	}
}

// TestEREMatch pins POSIX ERE syntax (nvi :set extended / REG_EXTENDED) against
// Spencer's p_ere rules: unescaped ( ) | + ? {m,n}, no backreferences (\1 is
// literal '1'), empty branches REG_EMPTY, {0} drops like BRE \{0\}.
func TestEREMatch(t *testing.T) {
	ere := Options{Magic: true, Extended: true}
	cases := []struct {
		pat, in    string
		start, end int
	}{
		{"ab|cd", "xcdy", 1, 3},
		{"ab|cd", "acbd", -1, -1},
		{"a+b", "aaab", 0, 4},
		{"a+b", "b", -1, -1},
		{"ab?c", "ac", 0, 2},
		{"ab?c", "abc", 0, 3},
		{"(ab)+c", "ababc", 0, 5},
		{"a(b|c)d", "acd", 0, 3},
		{"ab|abc", "xabcy", 1, 4}, // leftmost-longest
		{"a{2,3}", "aaaa", 0, 3},
		{"a{2}", "aaaa", 0, 2},
		{"(ab)", "xaby", 1, 3},
		{`foo\|bar`, "a foo|bar b", 2, 9}, // \| still literal |
		{`\<word\>`, "a word here", 2, 6}, // vi-layer word boundary
		{`(a)\1`, "a1", 0, 2},             // ERE: \1 is literal '1'
		{`(a)\1`, "aa", -1, -1},
		{"()", "x", 0, 0},
		{"a+", "xa+y", 1, 2}, // one-or-more a
	}
	for _, tc := range cases {
		re := mustCompileOpts(t, tc.pat, ere)
		m, ok := re.MatchAt([]rune(tc.in), 0)
		if tc.start < 0 {
			if ok {
				t.Errorf("ERE %q on %q: expected no match, got %+v", tc.pat, tc.in, m)
			}
			continue
		}
		if !ok {
			t.Errorf("ERE %q on %q: expected match, got none", tc.pat, tc.in)
			continue
		}
		if m.Start != tc.start || m.End != tc.end {
			t.Errorf("ERE %q on %q: got [%d,%d), want [%d,%d)", tc.pat, tc.in, m.Start, m.End, tc.start, tc.end)
		}
	}
}

func TestERECompileErrors(t *testing.T) {
	ere := Options{Magic: true, Extended: true}
	cases := []struct{ pat, want string }{
		{"*", "repetition-operator operand invalid"},
		{"+", "repetition-operator operand invalid"},
		{"?", "repetition-operator operand invalid"},
		{"a|", "empty (sub)expression"},
		{"|a", "empty (sub)expression"},
		{"a{0}", "empty (sub)expression"},
		{"a{0,0}", "empty (sub)expression"},
		{"(a{0})", "empty (sub)expression"},
		{"a)", "parentheses not balanced"},
		{"(a", "parentheses not balanced"},
		{"a{3,1}", "invalid repetition count(s)"},
		{"a{2", "braces not balanced"},
		// D198: Spencer's order of checks, as in the BRE cases.
		{"(", "parentheses not balanced"},
		{"a(", "parentheses not balanced"},
		{"a{2,1", "invalid repetition count(s)"},
		{"a{300", "invalid repetition count(s)"},
		{"a{1,2,3}", "invalid repetition count(s)"},
		{"a{1,", "braces not balanced"},
		{"a{1x", "braces not balanced"},
	}
	for _, tc := range cases {
		_, err := Compile(tc.pat, ere)
		if err == nil {
			t.Errorf("ERE compile %q: no error, want %q", tc.pat, tc.want)
			continue
		}
		if err.Error() != tc.want {
			t.Errorf("ERE compile %q: error %q, want %q", tc.pat, err.Error(), tc.want)
		}
	}
	// {0,} and {0,1} stay valid (not REP(0,0)).
	for _, ok := range []string{"a{0,}", "a{0,1}", "a{0,255}", "a+", "a?", "a|b", "(a|b)+"} {
		if _, err := Compile(ok, ere); err != nil {
			t.Errorf("ERE compile %q: unexpected error %v", ok, err)
		}
	}
	// Drop: a{0}b is just b.
	re := mustCompileOpts(t, "a{0}b", ere)
	if m, ok := re.MatchAt([]rune("abc"), 0); !ok || m.Start != 1 || m.End != 2 {
		t.Errorf("ERE a{0}b on abc: got %+v ok=%v, want 1-2", m, ok)
	}
}

// TestERENomagic checks nvi re_conv's magic flip still applies under extended:
// bare . * [ are literal; \. \* \[ regain special meaning.
func TestERENomagic(t *testing.T) {
	o := Options{Magic: false, Extended: true}
	// bare a.c is three literals
	re := mustCompileOpts(t, "a.c", o)
	if m, ok := re.MatchAt([]rune("axc"), 0); ok {
		t.Fatalf("nomagic ERE a.c should not match axc, got %+v", m)
	}
	if m, ok := re.MatchAt([]rune("a.c"), 0); !ok || m.Start != 0 || m.End != 3 {
		t.Fatalf("nomagic ERE a.c on a.c: got %+v ok=%v", m, ok)
	}
	// \. is any
	re = mustCompileOpts(t, `a\.c`, o)
	if m, ok := re.MatchAt([]rune("axc"), 0); !ok || m.Start != 0 || m.End != 3 {
		t.Fatalf(`nomagic ERE a\.c on axc: got %+v ok=%v`, m, ok)
	}
	// ERE | still special under nomagic
	re = mustCompileOpts(t, "ab|cd", o)
	if m, ok := re.MatchAt([]rune("xcdy"), 0); !ok || m.Start != 1 || m.End != 3 {
		t.Fatalf("nomagic ERE ab|cd: got %+v ok=%v", m, ok)
	}
}

func TestGroups(t *testing.T) {
	re := mustCompile(t, `\(aa*\)\(bb*\)`, false)
	m, ok := re.MatchAt([]rune("aabbb"), 0)
	if !ok {
		t.Fatal("no match")
	}
	if m.Groups[1] != [2]int{0, 2} {
		t.Errorf("group1 = %v, want [0 2]", m.Groups[1])
	}
	if m.Groups[2] != [2]int{2, 5} {
		t.Errorf("group2 = %v, want [2 5]", m.Groups[2])
	}
}

func TestMatchLast(t *testing.T) {
	re := mustCompile(t, "a", false)
	m, ok := re.MatchLast([]rune("abaca"), 5)
	if !ok || m.Start != 4 {
		t.Fatalf("MatchLast = %+v ok=%v, want start 4", m, ok)
	}
}

// TestWordBoundaryBracketKludge covers Spencer's [[:<:]] / [[:>:]] forms, which
// are word-boundary anchors (equivalent to \< / \>), not character classes.
func TestWordBoundaryBracketKludge(t *testing.T) {
	cases := []struct {
		pat, in    string
		start, end int
	}{
		{`[[:<:]]cat`, "scatter cat", 8, 11},         // skips "cat" inside "scatter"
		{`cat[[:>:]]`, "category cat", 9, 12},        // skips "cat" starting "category"
		{`[[:<:]]cat[[:>:]]`, "category cat", 9, 12}, // whole word only
	}
	for _, c := range cases {
		re := mustCompile(t, c.pat, false)
		in := []rune(c.in)
		got := -1
		for i := 0; i <= len(in); i++ {
			if m, ok := re.MatchAt(in, i); ok {
				got = m.Start
				if m.Start != c.start || m.End != c.end {
					t.Errorf("%q on %q: [%d,%d), want [%d,%d)", c.pat, c.in, m.Start, m.End, c.start, c.end)
				}
				break
			}
		}
		if got == -1 {
			t.Errorf("%q on %q: no match", c.pat, c.in)
		}
	}
}

// TestBackrefValidation pins Spencer/nvi's rule that a backreference is valid
// only to a group already closed before it; otherwise compilation errors.
func TestBackrefValidation(t *testing.T) {
	invalid := []string{`\1`, `\2`, `\9`, `\(a\)\2`, `\(a\1\)`}
	for _, p := range invalid {
		if _, err := Compile(p, Options{Magic: true}); err == nil {
			t.Errorf("Compile(%q): want error (backref to unclosed/missing group), got nil", p)
		}
	}
	valid := []string{`\(a\)\1`, `\(a\)\(b\)\2\1`, `\(a\(b\)\2\)`}
	for _, p := range valid {
		if _, err := Compile(p, Options{Magic: true}); err != nil {
			t.Errorf("Compile(%q): unexpected error %v", p, err)
		}
	}
}

// TestInterruptAbortsPathologicalMatch pins the ^C escape hatch across both
// engines: a backreference-free nested quantifier now finishes in linear time
// without even needing an interrupt, while a long NFA scan and a pathological
// backtracking match with backreferences both poll Interrupt and abort
// promptly once it fires.
func TestInterruptAbortsPathologicalMatch(t *testing.T) {
	// Nested quantifiers without backreferences finish linearly without Interrupt.
	reLin, err := Compile(`\(a*\)*b`, Options{Magic: true})
	if err != nil {
		t.Fatal(err)
	}
	in64 := []rune(strings.Repeat("a", 64))
	if _, ok := reLin.MatchAt(in64, 0); ok {
		t.Fatal("must not match")
	}

	// Long NFA scan polls Interrupt and aborts.
	calls := 0
	reNFA, err := Compile(`\(a*\)*[bc]`, Options{Magic: true, Interrupt: func() bool { calls++; return true }})
	if err != nil {
		t.Fatal(err)
	}
	inLong := []rune(strings.Repeat("a", pollEvery*4))
	start := time.Now()
	if _, ok := reNFA.MatchAt(inLong, 0); ok {
		t.Fatal("must not match")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("interrupt did not abort NFA match (took %v)", d)
	}
	if calls == 0 {
		t.Fatal("interrupt hook was never polled in NFA")
	}
	if _, ok := reNFA.MatchLast(inLong, len(inLong)); ok {
		t.Fatal("MatchLast must not match either")
	}

	// Pathological backreference pattern whose over-approximating prescreen
	// succeeds (^a*[ab][ab]$ matches "...ab") while the actual backreference
	// fails, exercising Interrupt polling inside the iterative backtracking VM.
	btCalls := 0
	reBT, err := Compile(`^\(a*\)*\([ab]\)\2$`, Options{Magic: true, Interrupt: func() bool { btCalls++; return true }})
	if err != nil {
		t.Fatal(err)
	}
	inBT := []rune(strings.Repeat("a", 64) + "b")
	start = time.Now()
	if _, ok := reBT.MatchAt(inBT, 0); ok {
		t.Fatal("must not match")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("interrupt did not abort backref match (took %v)", d)
	}
	if btCalls == 0 {
		t.Fatal("interrupt hook was never polled in backref VM")
	}
	if _, ok := reBT.MatchLast(inBT, len(inBT)); ok {
		t.Fatal("MatchLast must not match either")
	}
}

// TestInterruptFalseLeavesMatchingIntact: with a hook installed that never
// fires, results are identical to matching without one.
func TestInterruptFalseLeavesMatchingIntact(t *testing.T) {
	re, err := Compile(`\(ab\)*c`, Options{Magic: true, Interrupt: func() bool { return false }})
	if err != nil {
		t.Fatal(err)
	}
	m, ok := re.MatchAt([]rune("xababc"), 0)
	if !ok || m.Start != 1 || m.End != 6 {
		t.Fatalf("match = %+v ok=%v, want [1,6)", m, ok)
	}
	if g := m.Groups[1]; g != [2]int{3, 5} {
		t.Fatalf("group 1 = %v, want [3,5) (last iteration)", g)
	}
}

// D229: [:graph:] is C isgraph (a blank is not graph) and [:punct:] is C
// ispunct (the ASCII symbols $ + < = > ^ ` | ~ are punct). Checked against
// nvi on every printable ASCII character.
func TestPosixClassGraphPunct(t *testing.T) {
	const all = " !\"#$%&'()*+,-./09:;<=>?@AZ[\\]^_`az{|}~\t\x7f"
	cases := []struct{ class, want string }{
		{"graph", "!\"#$%&'()*+,-./09:;<=>?@AZ[\\]^_`az{|}~"},
		{"punct", "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"},
	}
	for _, c := range cases {
		re := mustCompile(t, "[[:"+c.class+":]]", false)
		var got []rune
		for _, r := range all {
			if _, ok := re.MatchAt([]rune{r}, 0); ok {
				got = append(got, r)
			}
		}
		if string(got) != c.want {
			t.Errorf("[[:%s:]] matches %q, want %q", c.class, string(got), c.want)
		}
	}
}

// D188: nomagic is nvi's re_conv, a textual rewrite blind to brackets:
// \[ opens a bracket expression, so \[d\] is [d\] (matching 'd' or '\'),
// and a bare . inside it gains a backslash (\[.] is [\.]).
func TestNomagicBracket(t *testing.T) {
	const in = `a.c [d] abc \\ x*y`
	cases := []struct {
		pat, want string // want: the characters of in that match, in order
		ere       bool
	}{
		{`\[d\]`, `d\\`, false},
		{`\[d]`, `d`, false},
		{`\[.]`, `.\\`, false},
		{`\[\.]`, `.`, false},
		{`\[a-c\]`, `acabc\\`, false},
		{`[d]`, `[d]`, false}, // literal "[d]": one three-rune match
		{`\[d\]`, `d\\`, true},
	}
	for _, c := range cases {
		re := mustCompileOpts(t, c.pat, Options{Magic: false, Extended: c.ere})
		rs := []rune(in)
		var got []rune
		for pos := 0; pos <= len(rs); {
			m, ok := re.MatchAt(rs, pos)
			if !ok {
				break
			}
			got = append(got, rs[m.Start:m.End]...)
			pos = max(m.End, m.Start+1)
		}
		if string(got) != c.want {
			t.Errorf("nomagic %q (ere=%v) matched %q, want %q", c.pat, c.ere, string(got), c.want)
		}
	}
}

// TestLinearTimeAndStackSafety verifies D453: no recursion proportional to
// input length (no stack overflow on multi-megabyte lines) and linear time on
// patterns without backreferences (including nested quantifiers, long non-
// matching star tails, Spencer quadratic traps, large >64-state NFAs, and
// iterative backreference execution).
func TestLinearTimeAndStackSafety(t *testing.T) {
	// 1. :s/.*/x/ on a 5M-character line must not stack-overflow.
	reDotStar := mustCompile(t, ".*", false)
	in5M := []rune(strings.Repeat("a", 5_000_000))
	m, ok := reDotStar.MatchAt(in5M, 0)
	if !ok || m.Start != 0 || m.End != len(in5M) {
		t.Fatalf(".* on 5M line: got %+v %v", m, ok)
	}

	// 2. .*foo and .*[fF][oO][oO] (without must prefilter) on a 40K line.
	in40K := in5M[:40_000]
	for _, pat := range []string{".*foo", ".*[fF][oO][oO]"} {
		re := mustCompile(t, pat, false)
		begin := time.Now()
		if m, ok := re.MatchAt(in40K, 0); ok {
			t.Fatalf("%q on 40K: unexpected match %+v", pat, m)
		}
		if m, ok := re.MatchLast(in40K, len(in40K)); ok {
			t.Fatalf("MatchLast %q on 40K: unexpected match %+v", pat, m)
		}
		if el := time.Since(begin); el > 2*time.Second {
			t.Fatalf("%q on 40K took %v (want linear)", pat, el)
		}
	}

	// 3. Nested quantifiers on long runs of 'a'.
	in100K := in5M[:100_000]
	for _, pat := range []string{`\(a*\)*b`, `\(a*\)*[bc]`} {
		re := mustCompile(t, pat, false)
		begin := time.Now()
		if m, ok := re.MatchAt(in100K, 0); ok {
			t.Fatalf("%q on 100K: unexpected match %+v", pat, m)
		}
		if el := time.Since(begin); el > 2*time.Second {
			t.Fatalf("%q on 100K took %v (want linear)", pat, el)
		}
	}

	// 4. Class star on a 1M line.
	reNotComma := mustCompile(t, `[^,]*,`, false)
	in1M := make([]rune, 1_000_001)
	for i := 0; i < 1_000_000; i++ {
		in1M[i] = 'x'
	}
	in1M[1_000_000] = ','
	m, ok = reNotComma.MatchAt(in1M, 0)
	if !ok || m.Start != 0 || m.End != len(in1M) {
		t.Fatalf("[^,]*, on 1M: got %+v %v", m, ok)
	}

	// 5. Patterns that are O(N^2) in Spencer's coldp++ and dissect loops.
	reQuadStart := mustCompileOpts(t, `a*b|c`, Options{Magic: true, Extended: true})
	in100Kc := append(append([]rune(nil), in100K...), 'c')
	m, ok = reQuadStart.MatchAt(in100Kc, 0)
	if !ok || m.Start != 100_000 || m.End != 100_001 {
		t.Fatalf("a*b|c on 100K+c: got %+v %v", m, ok)
	}
	reQuadDissect := mustCompileOpts(t, `(.*)x.*`, Options{Magic: true, Extended: true})
	inX100K := append([]rune{'x'}, in100K...)
	m, ok = reQuadDissect.MatchAt(inX100K, 0)
	if !ok || m.Start != 0 || m.End != 100_001 || m.Groups[1] != [2]int{0, 0} {
		t.Fatalf("(.*)x.* on x+100K: got %+v %v", m, ok)
	}

	// 6. Large (>64 states) NFA.
	reLarge := mustCompile(t, `\(a\{80,100\}\)`, false)
	m, ok = reLarge.MatchAt(in100K, 0)
	if !ok || m.Start != 0 || m.End != 100 || m.Groups[1] != [2]int{0, 100} {
		t.Fatalf("large NFA a{80,100}: got %+v %v", m, ok)
	}

	// 7. Backreference on a long line (iterative VM: no Go stack overflow).
	reBR := mustCompile(t, `.*\(abc\)\1`, false)
	inBR := []rune(strings.Repeat("x", 200_000) + "abcabc")
	m, ok = reBR.MatchAt(inBR, 0)
	if !ok || m.Start != 0 || m.End != 200_006 || m.Groups[1] != [2]int{200_000, 200_003} {
		t.Fatalf("backref on 200K line: got %+v %v", m, ok)
	}

	// 8. Large nested interval compiles cleanly without using the backtracker.
	reHugeBound := mustCompileOpts(t, `((a{100}){50})`, Options{Magic: true, Extended: true})
	if reHugeBound.bt != nil {
		t.Fatal("((a{100}){50}) must not use backtracker")
	}
	m, ok = reHugeBound.MatchAt(in100K, 0)
	if !ok || m.Start != 0 || m.End != 5000 || m.Groups[1] != [2]int{0, 5000} {
		t.Fatalf("((a{100}){50}): got %+v %v", m, ok)
	}
}

// TestD457LargeAndNestedCountedRepeats verifies D457: no backreference-free
// pattern ever falls back to the exponential backtracker, large counted
// repeats of nullable bodies run in linear time, and deeply nested repeats
// compile in O(|pattern|) time and memory via the counter-based NFA.
func TestD457LargeAndNestedCountedRepeats(t *testing.T) {
	// 1. D457 reproducer 1: \(a*b*\)\{0,255\}
	reAB := mustCompile(t, `\(a*b*\)\{0,255\}`, false)
	if reAB.bt != nil {
		t.Fatal(`\(a*b*\)\{0,255\} must not use backtracker`)
	}
	for _, reps := range []int{20, 40, 200, 1000} {
		in := []rune(strings.Repeat("ab", reps) + "z")
		wantEnd := min(reps, 255) * 2
		begin := time.Now()
		m, ok := reAB.MatchAt(in, 0)
		if el := time.Since(begin); el > 2*time.Second {
			t.Fatalf(`\(a*b*\)\{0,255\} on %d reps took %v`, reps, el)
		}
		if !ok || m.Start != 0 || m.End != wantEnd {
			t.Fatalf(`\(a*b*\)\{0,255\} on %d reps: got %+v %v, want [0,%d)`, reps, m, ok, wantEnd)
		}
	}

	// 2. D457 reproducer 2: \(x\{0,3\}y\{0,3\}\)\{1,200\}
	reXY := mustCompile(t, `\(x\{0,3\}y\{0,3\}\)\{1,200\}`, false)
	if reXY.bt != nil {
		t.Fatal(`\(x\{0,3\}y\{0,3\}\)\{1,200\} must not use backtracker`)
	}
	for _, reps := range []int{20, 40, 200, 1000} {
		in := []rune(strings.Repeat("xy", reps) + "z")
		wantEnd := min(reps, 200) * 2
		begin := time.Now()
		m, ok := reXY.MatchAt(in, 0)
		if el := time.Since(begin); el > 2*time.Second {
			t.Fatalf(`\(x\{0,3\}y\{0,3\}\)\{1,200\} on %d reps took %v`, reps, el)
		}
		if !ok || m.Start != 0 || m.End != wantEnd || m.Groups[1] != [2]int{wantEnd - 2, wantEnd} {
			t.Fatalf(`\(x\{0,3\}y\{0,3\}\)\{1,200\} on %d reps: got %+v %v, want [0,%d) g1=[%d,%d)`,
				reps, m, ok, wantEnd, wantEnd-2, wantEnd)
		}
		ml, ok := reXY.MatchLast(in, len(in))
		if !ok || ml.Start != len(in) || ml.End != len(in) {
			t.Fatalf(`MatchLast \(x\{0,3\}y\{0,3\}\)\{1,200\} on %d reps: got %+v %v`, reps, ml, ok)
		}
	}

	// 3. Nested nullable counted repeats exceeding maxNFAInsts run on countNFA.
	ere := Options{Magic: true, Extended: true}
	reNestedXY := mustCompileOpts(t, `((x{0,3}y{0,3}){1,200}){1,200}`, ere)
	if reNestedXY.cnfa == nil || reNestedXY.bt != nil {
		t.Fatalf("expected countNFA for nested xy repeat, got nfa=%v cnfa=%v bt=%v",
			reNestedXY.nfa != nil, reNestedXY.cnfa != nil, reNestedXY.bt != nil)
	}
	inXY40 := []rune(strings.Repeat("xy", 40) + "z")
	begin := time.Now()
	m, ok := reNestedXY.MatchAt(inXY40, 0)
	if el := time.Since(begin); el > 2*time.Second {
		t.Fatalf("nested xy repeat on 40 reps took %v", el)
	}
	if !ok || m.Start != 0 || m.End != 80 {
		t.Fatalf("nested xy repeat on 40 reps: got %+v %v, want [0,80)", m, ok)
	}

	reNestedA := mustCompileOpts(t, `(a{0,255}){0,255}`, ere)
	if reNestedA.cnfa == nil || reNestedA.bt != nil {
		t.Fatalf("expected countNFA for (a{0,255}){0,255}")
	}
	inA100 := []rune(strings.Repeat("a", 100))
	m, ok = reNestedA.MatchAt(inA100, 0)
	if !ok || m.Start != 0 || m.End != 100 || m.Groups[1] != [2]int{0, 100} {
		t.Fatalf("(a{0,255}){0,255} on 100 a's: got %+v %v", m, ok)
	}

	// 4. Deeply nested 255-bounds compile in O(|pattern|) time and memory.
	for _, pat := range []string{
		`((a{255}){255})`,
		`((a{255}){255}){255}`,
		`((((a{0,255}){0,255}){0,255}){0,255})`,
	} {
		cStart := time.Now()
		re := mustCompileOpts(t, pat, ere)
		if el := time.Since(cStart); el > 500*time.Millisecond {
			t.Fatalf("compile %q took %v (want O(|pattern|))", pat, el)
		}
		if re.cnfa == nil || re.bt != nil {
			t.Fatalf("%q: want countNFA without backtracker", pat)
		}
		// Short non-matching line finishes immediately.
		if _, ok := re.MatchAt([]rune("xyz"), 0); ok != strings.Contains(pat, "{0,") {
			t.Fatalf("%q on xyz: unexpected match=%v", pat, ok)
		}
	}

	// 5. Interrupt hook aborts long countNFA execution promptly.
	calls := 0
	reIntr := mustCompileOpts(t, `((a|aa){0,255}){0,255}[bc]`, Options{
		Magic:    true,
		Extended: true,
		Interrupt: func() bool {
			calls++
			return true
		},
	})
	if reIntr.cnfa == nil || reIntr.bt != nil {
		t.Fatal("expected countNFA for interrupt test")
	}
	inIntr := []rune(strings.Repeat("a", 500))
	begin = time.Now()
	if _, ok := reIntr.MatchAt(inIntr, 0); ok {
		t.Fatal("interrupted countNFA must not match")
	}
	if el := time.Since(begin); el > 2*time.Second {
		t.Fatalf("countNFA interrupt took %v", el)
	}
	if calls == 0 {
		t.Fatal("countNFA never polled interrupt hook")
	}
}
