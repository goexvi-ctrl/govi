package conformance

import (
	"strings"
	"testing"
)

// D359, kept by decision (user, 2026-12-09): nvi's re_conv rewrites \< and
// \> to [[:<:]] / [[:>:]] without noticing it is inside a bracket
// expression, so "[\<]" is "RE error: invalid character class" in nvi while
// govi takes '\' and '<' as members. A trial whose pattern has \< or \>
// inside a bracket expression and whose result differs is counted as kept.
func d359Explains(trial reTrial) bool {
	return wordEscapeInBracket(trial.pat)
}

// wordEscapeInBracket reports whether pat has a bracket expression that
// contains the two characters \< or \>. Outside a bracket a backslash
// quotes the next character; inside one it is an ordinary member.
func wordEscapeInBracket(pat string) bool {
	for i := 0; i < len(pat); i++ {
		switch pat[i] {
		case '\\':
			i++
		case '[':
			j := i + 1
			if j < len(pat) && pat[j] == '^' {
				j++
			}
			if j < len(pat) && pat[j] == ']' {
				j++ // a leading ']' is a member
			}
			for j < len(pat) && pat[j] != ']' {
				if strings.HasPrefix(pat[j:], "[:") || strings.HasPrefix(pat[j:], "[.") || strings.HasPrefix(pat[j:], "[=") {
					end := strings.Index(pat[j+2:], string(pat[j+1])+"]")
					if end < 0 {
						return false
					}
					j += 2 + end + 2
					continue
				}
				if pat[j] == '\\' && j+1 < len(pat) && (pat[j+1] == '<' || pat[j+1] == '>') {
					return true
				}
				j++
			}
			i = j
		}
	}
	return false
}

func TestWordEscapeInBracket(t *testing.T) {
	for _, c := range []struct {
		pat  string
		want bool
	}{
		{`[\<]`, true},
		{`c[\<bb{0}[^DCb.]`, true},
		{`[^a\>]x`, true},
		{`[]\>]`, true},
		{`[[:alpha:]\<]`, true},
		{`\<abc\>`, false},
		{`\[\<`, false},
		{`[ab]\<`, false},
		{`[[:<:]]`, false},
	} {
		if got := wordEscapeInBracket(c.pat); got != c.want {
			t.Errorf("wordEscapeInBracket(%q) = %v, want %v", c.pat, got, c.want)
		}
	}
}
