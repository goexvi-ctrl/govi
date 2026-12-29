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
	{"start-context-mark", "a\nb\nc\n", []string{"''=", "'',.p", "''d"}}, // D544
	// \\/ and \\? are / and ? as addresses (D528).
	{"addr-backslash", "one\ntwo\nthree\nfour\n", []string{"1", `\/three/p`, `\?two?p`, `1,\/t/p`, `\/t/;\/r/p`, `1m\/four/`, "%p"}},
	// A command's output goes out as it is, in its place among the lines the
	// script prints; that of :w !cmd is printed as :p prints lines (D526).
	{"bang-raw", "a\n", []string{`!printf 'a\rb\tc\r\n'`, `!printf '\n\n'`, `!printf 'x\n\n'`}},
	{"bang-no-newline", "a\n", []string{`!printf x`, "1p"}},
	{"bang-order", "a\n", []string{"1p|1p|!echo x", "1p"}},
	{"write-bang-lines", "a\n", []string{`w !printf 'a\r\n\tb\001\n\n\n'`, `w !printf '\n'`, `w !printf x`, "1p"}},
	{"write-bang-list", "a\n", []string{"set list", `w !printf 'a\tb\n'`}},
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
	// A :g body is run as written: a leading colon is skipped (D230), and an
	// unclosed :s replacement keeps its trailing blanks and its CR, which
	// splits the line (D096, D232). The global ends on the last line a body
	// inserted, which for a split is the line before the last piece.
	{"global-colon-subst", "alpha\nbeta\ngamma\ndelta\nepsilon\n", []string{"g/a/:s/a/X/", "%p", ".="}},
	{"global-colon-delete", "alpha\nbeta\ngamma\ndelta\nepsilon\n", []string{"g/a/:d", "%p", ".="}},
	{"vglobal-colon-delete", "alpha\nbeta\ngamma\ndelta\nepsilon\n", []string{"v/a/:d", "%p", ".="}},
	{"global-subst-cr-split", "alpha one\nbeta two\nzeta six\n", []string{"g/e/s/e/\r", ".=", "%p"}},
	{"global-subst-cr-closed", "alpha one\nbeta two\nzeta six\n", []string{"g/e/s/e/x\r\ry/g", ".=", "%p"}},
	{"subst-cr-unclosed", "alpha one\nbeta two\n", []string{"s/e/\r", ".=", "%p"}},
	{"subst-cr-split-mark", "alpha one\nbeta two\n", []string{"2mark a", "2s/e/x\r\ry/", "'a=", ".="}},
	{"global-subst-trailing-blanks", "abc\nbcd\n", []string{"g/b/s/b/  ", "v/z/s/c/\t", "%s/\t/T/", "%s/$/|/", "%p"}},
	// Each body runs on its matched line, with lines changed by earlier
	// bodies followed (D094). nvi aborts g/e/t. with "Illegal address" (an
	// nvi bug, ex_g_insdel); govi duplicates every line, so it is not here.
	{"global-join-pairs", "alpha one\nbeta two\ngamma three\ndelta four\n", []string{"g/e/.,+1j", "%p", ".="}},
	{"global-line-numbers", "a1\nb\na2\na3\n", []string{"g/a/.=", "g/a/="}},
	{"global-copy-ends", "aa foo\nbb\ncc foo\n", []string{"g/foo/t0", "g/foo/t$", "%p", ".="}},
	// Address offsets (nvi ex_line; D079), ":ka" (D074), "|" after an
	// address (the default print), and :j counts (nvi ex_join; D085).
	// Error cases are in the engine tests: a failing command makes the
	// oracle exit 1.
	{"addr-offsets", "a\nb\nc\nd\ne\nf\ng\n", []string{"3 + 1p", "2 2p", "/c/ 1p", "3^p", "2;.1p", "3--p"}},
	{"mark-k-attached", "a\nb\nc\nd\n", []string{"3ka", "1p", "'ap", "'a,$d", "%p"}},
	{"addr-pipe-default", "a\nb\nc\nd\n", []string{"2|d", "%p"}},
	{"join-counts", substFixture, []string{"1j 2", "2,2j", "%p", ".="}},
	{"join-count-range", substFixture, []string{"2,3j 2", "%p", ".="}},
	{"join-count-past-end", substFixture, []string{"1j!9", "%p"}},
	// Counts past the end stop at the last line, and :s takes the address
	// 0 (D080).
	{"count-past-end", substFixture, []string{"ya 9", "1pu", "3,4s/o/0/ 9", "%p"}},
	{"subst-zero", substFixture, []string{"0,2s/o/0/", "%p"}},
	// The redo cursor is where :d left it (D099).
	{"undo-redo-cursor", "a\nb\nc\nd\ne\n", []string{"2,3d", "u", "u", ".="}},
	// The # l p flags print the new current line, + and - move it, and :s
	// prints each changed line (D088). The print commands' own flags are
	// left out: nvi prints those lines twice (an nvi bug).
	{"print-flags", exFq, []string{"2,3t$ #", "2d #", "2d 2 l", "1,3j p", "%s/foo/X/ #", "1s/X/Y/ p#l", "2= #", "2,3t0 +", ".=", "2d -", ".="}},
	// In :g, a i c take their text from the body, not the input (D095).
	{"global-aci-text", "a line\ntwo spaces\nlast\nmore a\n", []string{"g/one/a", "g/s/i|Z", "g/l/c", "%p", ".="}},
	// :v has no ! flag, so '!' delimits its RE (D098).
	{"vglobal-bang-delim", exFq, []string{"v!foo!d", "%p"}},
	// The shell's $0 is its base name (D154).
	{"shell-argv0", "a\n", []string{"%!echo $0", "%p"}},
	// :z and its types, counts and flags (D073).
	{"z-types", zLines, []string{"set window=7", "z", "2z", "6z+", "6z-", "6z.", "9z^", "6z=", "6z=3", "12z", "1", "z3"}},
	{"z-flags", zLines, []string{"6z.3 #", ".=", "6z=3 #", ".=", "6z3 -l", ".=", "6z-.2", "6z 3 p"}},
	{"z-counts", zLines, []string{"6z0", ".=", "6z.0", "6z=0", "6z4294967298", ".=", "3z.1", "''=", "g/1/z1", "g/1/z=1"}},
	{"z-number", zLines, []string{"set nu window=5", "4z", "4z=", "4z^ #"}},
}

// zLines is twelve lines for the :z cases.
const zLines = "l1\nl2\nl3\nl4\nl5\nl6\nl7\nl8\nl9\nl10\nl11\nl12\n"

// exFq is the catalog's "fq" fixture.
const exFq = "aa foo\nbb bar\ncc foo bar\ndd baz\nee foo\nff qux\n"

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
