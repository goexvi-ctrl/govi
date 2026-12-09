package conformance

import (
	"strings"
	"testing"

	"govi/engine/regex"
)

// D338 is kept (user decision, 2026-12-08): in a g substitution nvi starts
// each search after the first at the end of the last match as a new string
// (ex/ex_subst.c: regexec(re, s + offset, ..., REG_STARTEND | REG_NOTBOL)),
// so Spencer's matcher does not see the character before it, and a \< or \>
// can never match there (regex/engine.c: lastc is OUT, and REG_NOTBOL keeps
// it from counting as the beginning of the line). govi sees the character
// before. "ab<e>)" with :s#\>..#Y#g gives "abY>)" in nvi, "abYY" in govi.
//
// d338Explains reports whether that, and only that, accounts for the
// difference between nvi's and govi's buffers after trial. It models nvi's
// substitute loop on each line with govi's matcher twice: with the character
// before a later search visible, which must give govi's buffer, and with it
// hidden, which must give nvi's. The hidden case is modeled only for a
// pattern every match of which starts with a \< or \> (pattern begins with
// them, possibly with ^, and nothing makes them optional): a search can then
// never match at its start, so it is the search from one character on. Any
// other difference, or one the model does not reproduce exactly, is still
// reported.
func d338Explains(trial reTrial, nviContent, goviContent string) bool {
	if !trial.global || !leadingWordAssertion(trial.pat, trial.extended) {
		return false
	}
	re, err := regex.Compile(trial.pat, regex.Options{
		IgnoreCase: trial.icase,
		Magic:      trial.magic,
		Extended:   trial.extended,
	})
	if err != nil {
		return false
	}
	lines := strings.Split(normalizeBuf(trial.input), "\n")
	visible := make([]string, len(lines))
	hidden := make([]string, len(lines))
	for i, l := range lines {
		in := []rune(l)
		visible[i] = string(nviSubstLine(re, in, []rune(trial.repl), trial.magic, false))
		hidden[i] = string(nviSubstLine(re, in, []rune(trial.repl), trial.magic, true))
	}
	v, h := strings.Join(visible, "\n"), strings.Join(hidden, "\n")
	return v != h && v == normalizeBuf(goviContent) && h == normalizeBuf(nviContent)
}

// leadingWordAssertion reports whether every match of pat must start with a
// \< or \>: pat begins with a run of ^, \< and \> holding at least one of the
// word assertions, no quantifier follows the run, and (ERE) there is no
// alternation that could give another way to match.
func leadingWordAssertion(pat string, extended bool) bool {
	if extended && strings.Contains(pat, "|") {
		return false
	}
	word := false
	i := 0
	for i < len(pat) {
		switch {
		case pat[i] == '^':
			i++
		case strings.HasPrefix(pat[i:], `\<`), strings.HasPrefix(pat[i:], `\>`):
			word = true
			i += 2
		default:
			goto done
		}
	}
done:
	if !word {
		return false
	}
	rest := strings.TrimPrefix(pat[i:], `\`)
	return rest == "" || !strings.ContainsAny(rest[:1], "*+?{")
}

// nviSubstLine is nvi's ex_subst.c loop for one line with the g flag:
// regexec from offset; the first search may match at the beginning of the
// line, later ones not (REG_NOTBOL); an empty match right after a match is
// skipped by copying one character; after a match at the end of the line,
// the last search (REG_NOTEOL) can only find an empty match, which is
// skipped. With hidePrev a later search cannot see the character before it,
// so (for a pattern that starts with \< or \>) it cannot match at its start.
func nviSubstLine(re *regex.Regex, in, repl []rune, magic, hidePrev bool) []rune {
	var out []rune
	offset, emptyOK, later := 0, true, false
	for {
		if later && !emptyOK && offset == len(in) {
			break
		}
		m, ok := re.MatchAt(in, offset)
		if ok && later && hidePrev && m.Start == offset {
			if offset+1 > len(in) {
				ok = false
			} else {
				m, ok = re.MatchAt(in, offset+1)
			}
		}
		if !ok {
			break
		}
		later = true
		if !emptyOK && m.Start == offset && m.End == offset {
			emptyOK = true
			if offset == len(in) {
				break
			}
			out = append(out, in[offset])
			offset++
			continue
		}
		out = append(out, in[offset:m.Start]...)
		out = append(out, nviReplacement(repl, in, m, magic)...)
		offset, emptyOK = m.End, false
	}
	return append(out, in[offset:]...)
}

// nviReplacement expands the replacements the fuzzer makes (genRepl): & (\&
// under nomagic) is the match, \1-\9 a group, any other escaped character
// itself (nvi re_sub).
func nviReplacement(repl, in []rune, m regex.Match, magic bool) []rune {
	var out []rune
	whole := func() { out = append(out, in[m.Start:m.End]...) }
	for i := 0; i < len(repl); i++ {
		c := repl[i]
		switch {
		case c == '\\' && i+1 < len(repl):
			i++
			n := repl[i]
			switch {
			case n >= '1' && n <= '9':
				if g := int(n - '0'); g < len(m.Groups) && m.Groups[g][0] >= 0 {
					out = append(out, in[m.Groups[g][0]:m.Groups[g][1]]...)
				}
			case n == '&' && !magic:
				whole()
			default:
				out = append(out, n)
			}
		case c == '&' && magic:
			whole()
		default:
			out = append(out, c)
		}
	}
	return out
}

// TestD338Model checks d338Explains on D338's own case and on cases it must
// not explain away.
func TestD338Model(t *testing.T) {
	tr := reTrial{input: "ab<e>)\n", pat: `\>..`, repl: "Y", global: true, magic: true}
	if !d338Explains(tr, "abY>)\n", "abYY\n") {
		t.Fatal("D338's own case not explained")
	}
	// The fuzzer's seed 1796773375734737000, trial 134.
	tr.input = ")$|${-\t1<e>)\n\t1?]c?_.\n"
	if !d338Explains(tr, ")$|${-\t1Y>)\n\t1YcY.", ")$|${-\t1YY\n\t1YcY.") {
		t.Fatal("seed 1796773375734737000 not explained")
	}
	// "a.b" with \<.: the second search starts at the ".", where \< fails
	// either way, and finds the "b", whose "." before it nvi sees too. Both
	// give "X.X", so there is nothing to explain.
	tr = reTrial{input: "a.b\n", pat: `\<.`, repl: "X", global: true, magic: true}
	if d338Explains(tr, "X.X\n", "X.X\n") {
		t.Fatal("explained buffers that do not differ")
	}
	// A difference the model does not reproduce is not explained.
	tr = reTrial{input: "ab<e>)\n", pat: `\>..`, repl: "Y", global: true, magic: true}
	if d338Explains(tr, "abY>)\n", "abZZ\n") {
		t.Fatal("explained a different govi buffer")
	}
	// Without g there is no later search.
	tr.global = false
	if d338Explains(tr, "abY>)\n", "abYY\n") {
		t.Fatal("explained a substitution without g")
	}
	// A pattern that does not start with the assertion is not modeled.
	tr = reTrial{input: "ab<e>)\n", pat: `.\>.`, repl: "Y", global: true, magic: true}
	if d338Explains(tr, "abY>)\n", "abYY\n") {
		t.Fatal("explained a pattern without a leading assertion")
	}
	for _, c := range []struct {
		pat      string
		extended bool
		want     bool
	}{
		{`\<ab`, false, true},
		{`^\>a`, false, true},
		{`\<*a`, false, false},
		{`\<\{2\}`, false, false},
		{`\<a|b`, true, false},
		{`\<a|b`, false, true},
		{`^a`, false, false},
		{`a\<`, false, false},
	} {
		if got := leadingWordAssertion(c.pat, c.extended); got != c.want {
			t.Errorf("leadingWordAssertion(%q, %v) = %v, want %v", c.pat, c.extended, got, c.want)
		}
	}
}
