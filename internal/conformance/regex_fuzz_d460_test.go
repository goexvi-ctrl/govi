package conformance

import "strings"

// D460, kept by decision (user, 2026-12-09): Spencer's engine (nvi regex/)
// steps zero-width assertions one at a time, so a word assertion next to
// another assertion (\>$, \<^, \<\<, \>\>, [[:>:]] repeated) can fail at a
// position that satisfies both. govi closes the assertions to a fixed point
// and matches there. A trial whose pattern has such a pair and whose
// contents differ is counted as kept, not as a divergence.
func d460Explains(trial reTrial) bool {
	return adjacentWordAssertion(trial.pat)
}

// adjacentWordAssertion reports whether pat has two zero-width assertions
// next to each other (group parentheses between them do not count), at
// least one of them \< or \> (or the [[:<:]] / [[:>:]] spellings).
func adjacentWordAssertion(pat string) bool {
	prevAssert, prevWord := false, false
	for i := 0; i < len(pat); {
		rest := pat[i:]
		word, assert, n := false, false, 0
		switch {
		case strings.HasPrefix(rest, `\<`), strings.HasPrefix(rest, `\>`):
			word, assert, n = true, true, 2
		case strings.HasPrefix(rest, "[[:<:]]"), strings.HasPrefix(rest, "[[:>:]]"):
			word, assert, n = true, true, 7
		case rest[0] == '^' || rest[0] == '$':
			assert, n = true, 1
		case strings.HasPrefix(rest, `\(`), strings.HasPrefix(rest, `\)`):
			i += 2
			continue
		case rest[0] == '(' || rest[0] == ')':
			i++
			continue
		case rest[0] == '\\' && len(rest) > 1:
			n = 2
		default:
			n = 1
		}
		if assert && prevAssert && (word || prevWord) {
			return true
		}
		prevAssert, prevWord = assert, word
		i += n
	}
	return false
}
