package main

import (
	"os"
	"testing"
)

// TestRun_batchSubstConfirm (D383): a :s with the c flag in a script reads
// its answers from the script, as nvi's ex_subst.c does with ex_txt: the
// line with the match is printed, then a ^ line under the match ending in
// "[ynq]" with no newline; the next script line is the answer, its first
// character counting (y, q, anything else no). The answers are not command
// lines: an error after them is reported at the command's line. q, or the
// end of the script at a question, stops the script with no message, or
// with nvi's "pending commands discarded" when a :g or a '|' had more to
// run. The expected output is nvi's (the exit status of a script that ends
// without :q is govi's, 0).
func TestRun_batchSubstConfirm(t *testing.T) {
	const fix = "foo foo\nfoo\nbar foo\n"
	cases := []struct {
		name, script string
		code         int
		stdout, file string
	}{
		{"g-flag", "%s/foo/X/gc\ny\nn\ny\nn\n%p\nwq\n", 0,
			"foo foo\n^^^[ynq]X foo\n  ^^^[ynq]foo\n^^^[ynq]bar foo\n    ^^^[ynq]X foo\nX\nbar foo\n",
			"X foo\nX\nbar foo\n"},
		{"first-char", "%s/foo/X/gc\nyes\n\nnope\ny\n%p\nwq\n", 0,
			"foo foo\n^^^[ynq]X foo\n  ^^^[ynq]foo\n^^^[ynq]bar foo\n    ^^^[ynq]X foo\nfoo\nbar X\n",
			"X foo\nfoo\nbar X\n"},
		{"no-g-flag", "%s/foo/X/c\ny\ny\ny\np\nwq\n", 0,
			"foo foo\n^^^[ynq]foo\n^^^[ynq]bar foo\n    ^^^[ynq]bar X\n",
			"X foo\nX\nbar X\n"},
		{"number", "set nu\n%s/foo/X/gc\nn\ny\ny\nn\nwq\n", 0,
			"foo foo\n        ^^^[ynq]foo foo\n            ^^^[ynq]foo\n        ^^^[ynq]bar foo\n            ^^^[ynq]",
			"foo X\nX\nbar foo\n"},
		{"print-flag", "%s/foo/X/gcp\ny\nn\ny\nn\nwq\n", 0,
			"foo foo\n^^^[ynq]X foo\n  ^^^[ynq]X foo\nfoo\n^^^[ynq]X\nbar foo\n    ^^^[ynq]",
			"X foo\nX\nbar foo\n"},
		{"ctrl-d-dropped", "2s/foo/X/c\n\x04y\n%p\n", 0,
			"foo\n^^^[ynq]foo foo\nX\nbar foo\n", fix},
		{"eof", "%s/foo/X/gc\n", 1, "foo foo\n^^^[ynq]", fix},
		{"quit", "%s/foo/X/gc\ny\nq\n%p\nwq\n", 1, "foo foo\n^^^[ynq]X foo\n  ^^^[ynq]", fix},
		{"error-line", "%s/foo/X/gc\ny\nn\ny\nn\nbogus\n", 1,
			"foo foo\n^^^[ynq]X foo\n  ^^^[ynq]foo\n^^^[ynq]bar foo\n    ^^^[ynq]script, 2: The bogus command is unknown\n",
			fix},
		{"bar-rest", "%s/foo/X/c|%p\ny\nn\ny\n", 0,
			"foo foo\n^^^[ynq]foo\n^^^[ynq]bar foo\n    ^^^[ynq]X foo\nfoo\nbar X\n", fix},
		// D384: the body of a :g asks too, line by line.
		{"global", "g/foo/s/foo/X/c|s/$/!/\ny\nn\ny\n%p\nwq\n", 0,
			"foo foo\n^^^[ynq]foo\n^^^[ynq]bar foo\n    ^^^[ynq]X foo!\nfoo!\nbar X!\n",
			"X foo!\nfoo!\nbar X!\n"},
		{"global-print-flag", "g/foo/s/foo/X/gcp\ny\nn\ny\nn\n%p\n", 0,
			"foo foo\n^^^[ynq]X foo\n  ^^^[ynq]X foo\nfoo\n^^^[ynq]X\nbar foo\n    ^^^[ynq]X foo\nX\nbar foo\n", fix},
		{"global-quit", "g/foo/s/foo/X/c\ny\nq\n%p\n", 1,
			"foo foo\n^^^[ynq]foo\n^^^[ynq]script, 1: Ex command failed: pending commands discarded\n", fix},
		{"global-eof", "g/foo/s/foo/X/c\ny\n", 1,
			"foo foo\n^^^[ynq]foo\n^^^[ynq]script, 1: Ex command failed: pending commands discarded\n", fix},
		{"global-no-match", "g/zzz/s/foo/X/c\n%p\n", 0, "foo foo\nfoo\nbar foo\n", fix},
		{"no-match", "%s/zzz/X/c\n%p\n", 1, "script, 1: No match found\n", fix},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			file := writeFixture(t, fix)
			code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, false, c.script)
			if code != c.code {
				t.Errorf("exit %d, want %d (stderr %q)", code, c.code, stderr)
			}
			if stdout != c.stdout {
				t.Errorf("stdout %q\n want %q", stdout, c.stdout)
			}
			if stderr != "" {
				t.Errorf("stderr %q, want none", stderr)
			}
			if got, err := os.ReadFile(file); err != nil || string(got) != c.file {
				t.Errorf("file %q, %v; want %q", got, err, c.file)
			}
		})
	}
}
