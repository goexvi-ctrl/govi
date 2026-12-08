package conformance

import "testing"

// errMsgCases are batch scripts whose stdout is an error message (D198): the
// "script, N: " prefix, nvi's words for no match and no previous RE, and the
// RE error that Spencer's parser reports first for a malformed pattern. A
// failing command ends the script, so most of these exit 1; the :! cases do
// not fail and the script goes on.
var errMsgCases = []struct {
	name  string
	input string
	cmds  []string
}{
	{"no-match", "abc\n", []string{"s/zzz/X/"}},
	{"no-match-range", "abc\ndef\n", []string{"%s/zzz/X/"}},
	{"no-match-confirm", "abc\ndef\n", []string{"%s/zzz/X/c"}},
	{"no-match-in-global", "abc\ndef\n", []string{"g/abc/s/zzz/X/", "%p"}},
	{"no-prev-re-amp", "abc\n", []string{"&"}},
	{"no-prev-re-tilde", "abc\n", []string{"~"}},
	{"no-prev-re-subst-empty", "abc\n", []string{"s//X/"}},
	{"no-prev-re-global-empty", "abc\n", []string{"g//d"}},
	{"no-prev-search", "abc\n", []string{"//"}},
	{"re-paren-open-end", "abc\n", []string{`s/\(/X/`}},
	{"re-paren-open-text", "abc\n", []string{`g/\(a/d`}},
	{"re-paren-close", "abc\n", []string{`g/\)/d`}},
	{"re-brace-open-end", "abc\n", []string{`s/a\{/X/`}},
	{"re-brace-bad-count", "abc\n", []string{`g/a\{x/d`}},
	{"re-brace-reversed-open", "abc\n", []string{`g/a\{2,1/d`}},
	{"re-brace-reversed", "abc\n", []string{`g/a\{2,1\}/d`}},
	{"re-brace-too-big-open", "abc\n", []string{`g/a\{300/d`}},
	{"re-brace-unclosed", "abc\n", []string{`g/a\{1/d`}},
	{"re-brace-unclosed-comma", "abc\n", []string{`g/a\{1,2/d`}},
	{"re-brace-unattached", "abc\n", []string{`g/\{1\}/d`}},
	{"re-bracket", "abc\n", []string{`g/[a/d`}},
	{"re-range", "abc\n", []string{`g/[z-a]/d`}},
	{"re-class", "abc\n", []string{`g/[[:foo:]]/d`}},
	{"re-backref", "abc\n", []string{`g/\(a\)\2/d`}},
	{"re-star-star", "abc\n", []string{`g/a**/d`}},
	{"re-empty", "abc\n", []string{`g/a\{0\}/d`}},
	{"re-ere-paren-open-end", "abc\n", []string{"set extended", `g/(/d`}},
	{"re-ere-brace-reversed-open", "abc\n", []string{"set extended", `g/a{2,1/d`}},
	{"re-ere-brace-unclosed", "abc\n", []string{"set extended", `g/a{1/d`}},
	{"bang-status", "abc\ndef\n", []string{"1", "!false", "!false", "%p"}},
	{"subst-usage", "abc\n", []string{"s/a/b/q"}},
}

// TestBatchErrorMessages runs errMsgCases through both binaries and compares
// exit status, file and stdout byte for byte.
func TestBatchErrorMessages(t *testing.T) {
	oracle := FindOracle()
	if oracle == "" {
		t.Skip("no nvi oracle found")
	}
	govi, err := GoviBinary()
	if err != nil {
		t.Fatalf("GoviBinary: %v", err)
	}
	for _, tc := range errMsgCases {
		t.Run(tc.name, func(t *testing.T) {
			sess := ExSession{Input: tc.input, Commands: tc.cmds}
			want := RunBatchBinaryFull(oracle, sess, 0)
			got := RunBatchBinaryFull(govi, sess, 0)
			if isInfraErr(want.ExitErr) {
				t.Fatalf("oracle infra: %v", want.ExitErr)
			}
			if isInfraErr(got.ExitErr) {
				t.Fatalf("govi infra: %v", got.ExitErr)
			}
			if (want.ExitErr == nil) != (got.ExitErr == nil) {
				t.Errorf("exit: nvi %v, govi %v", want.ExitErr, got.ExitErr)
			}
			if normalizeBuf(got.Content) != normalizeBuf(want.Content) {
				t.Errorf("file:\n govi %q\n nvi  %q", normalizeBuf(got.Content), normalizeBuf(want.Content))
			}
			if got.Stdout != want.Stdout {
				t.Errorf("stdout for %v:\n govi %q\n nvi  %q", tc.cmds, got.Stdout, want.Stdout)
			}
		})
	}
}
