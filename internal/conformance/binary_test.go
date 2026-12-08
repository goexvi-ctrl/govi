package conformance

import "testing"

// batchOutputCases add scripts with explicit output (:p, :nu, :=) so batch
// stdout conformance covers more than message suppression.
var batchOutputCases = []struct {
	name  string
	input string
	cmds  []string
}{
	{"print-range", "a\nb\nc\n", []string{"1,2p"}},
	{"print-after-subst", "one two\n", []string{"s/one/1/", "1p"}},
	{"line-number", "a\nb\nc\n", []string{"$="}},
	// A batch script starts on the last line (nvi file_cinit), so commands
	// with no address act there (D174). These stay out of exConformanceCases,
	// whose engine runner types the commands on the vi colon line, which
	// starts on line 1.
	{"start-line", "a\nb\nc\n", []string{".="}},
	{"start-print", "a\nb\nc\n", []string{"p"}},
	{"start-subst", "x\nx\nx\n", []string{"s/x/y/"}},
	{"start-delete", "a\nb\nc\n", []string{"d", ".="}},
	{"start-append", "a\nb\n", []string{"a", "new", ".", "%p"}},
	{"start-step", "a\nb\nc\n", []string{"1", "", "p"}},
	// A missing address before or after , and ; is the current line, and ;
	// makes the address before it current (nvi ex_range; D078).
	{"range-comma-dollar", "a\nb\nc\nd\ne\n", []string{"2", ",$d"}},
	{"range-comma-only", "a\nb\nc\nd\ne\n", []string{"2", ",d"}},
	{"range-semicolon-only", "a\nb\nc\nd\ne\n", []string{"2", ";d"}},
	{"range-comma-offset", "a\nb\nc\nd\ne\n", []string{"2", ",+1d"}},
	{"range-trailing-comma", "a\nb\nc\nd\ne\n", []string{"2", "1,,p"}},
	{"range-comma-start", "a\nb\nc\nd\ne\n", []string{",p", ",$p"}},
	{"range-percent-semicolon", "a\nb\nc\nd\ne\n", []string{"%;p"}},
	{"range-pair-semicolon", "a\nb\nc\nd\ne\n", []string{"2,4;p"}},
	{"range-addr-comma-semicolon", "a\nb\nc\nd\ne\n", []string{"2,;p"}},
	{"range-semicolon-search", "a\nb\nc\nd\ne\n", []string{"1;/c/p", "2;+1p", ".="}},
	{"range-comma-percent", "a\nb\nc\n", []string{"2,%p"}},
	// :r with no file reads the current file; the current line in ex is the
	// last line read (nvi ex_read.c; D129). nolock: nvi cannot lock the
	// file it is editing a second time and says so.
	{"read-current-file", "a\nb\n", []string{"set nolock", "1r", ".=", "%p"}},
	{"read-file-cursor", "a\nb\nc\n", []string{"set nolock", "0r buf.txt", ".="}},
	// Substitute flag forms and the & / ~ repeats (D089, D092): ! as the
	// delimiter, ":sg" and ":s g", the c and g suffixes as toggles that &
	// does not inherit (unless edcompatible), & with flags over a range, &
	// using the substitute RE and ~ / r the last search RE.
	{"subst-bang-delim", substFixture, []string{"%s!foo!X!"}},
	{"subst-sg", substFixture, []string{"1s/foo/X/", "2sg", "%p"}},
	{"subst-s-blank-g", substFixture, []string{"1s/foo/X/", "2s g", "%p"}},
	{"subst-s-blank-r", substFixture, []string{"1s/foo/X/", "/qux/", "3s r"}},
	{"subst-gg", substFixture, []string{"1s/o/0/gg"}},
	{"subst-amp-no-g", substFixture, []string{"1s/o/0/g", "2&"}},
	{"subst-amp-g-range", substFixture, []string{"1s/foo/X/", "%&g"}},
	{"subst-amp-after-search", substFixture, []string{"1s/foo/X/", "/baz/", "&"}},
	{"subst-tilde-after-search", substFixture, []string{"1s/foo/X/", "/baz/", "~"}},
	{"subst-amp-r", substFixture, []string{"1s/foo/X/", "/baz/", "2&r"}},
	{"subst-ed-g-off", substFixture, []string{"set edcompatible", "1s/o/0/g", "2&g"}},
	{"subst-ed-g-on", substFixture, []string{"set edcompatible", "1s/o/0/", "2&g"}},
	{"subst-ed-inherit", substFixture, []string{"set edcompatible", "1s/o/0/g", "2&"}},
	{"subst-in-global", substFixture, []string{"g/o/s/foo/X/"}},
	{"subst-amp-in-global", substFixture, []string{"1s/foo/X/", "g/o/&g"}},
}

// substFixture is the catalog's "fs" fixture.
const substFixture = "foo bar foo\nfoo baz\nqux foo foo foo\nnone\nHello World\n"

// TestExBatchBinaryConformance runs the ex conformance scripts through BOTH
// real binaries in batch mode -- `nvi -e -s FILE` vs `govi -e -s FILE`, the
// same script on stdin -- pinning govi's command line and -s batch loop
// (including message suppression) to nvi, not just the engine (which
// TestExConformance covers in-process).
func TestExBatchBinaryConformance(t *testing.T) {
	oracle := FindOracle()
	if oracle == "" {
		t.Skip("no nvi oracle found")
	}
	govi, err := GoviBinary()
	if err != nil {
		t.Fatalf("GoviBinary: %v", err)
	}

	cases := exConformanceCases
	cases = append(cases[:len(cases):len(cases)], batchOutputCases...)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sess := ExSession{Input: tc.input, Commands: tc.cmds}

			wantBuf, wantOut, err := RunBatchBinary(oracle, sess)
			if err != nil {
				t.Fatalf("oracle: %v", err)
			}
			gotBuf, gotOut, err := RunBatchBinary(govi, sess)
			if err != nil {
				t.Fatalf("govi binary: %v", err)
			}
			if normalizeBuf(gotBuf) != normalizeBuf(wantBuf) {
				t.Errorf("cmds %v on %q:\n govi %q\n nvi  %q",
					tc.cmds, tc.input, normalizeBuf(gotBuf), normalizeBuf(wantBuf))
			}
			if gotOut != wantOut {
				t.Errorf("stdout for %v on %q:\n govi %q\n nvi  %q",
					tc.cmds, tc.input, gotOut, wantOut)
			}
		})
	}
}
