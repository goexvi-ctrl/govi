package shell

import "testing"

// The wanted outputs are what github.com/pborman/cfmt v1.0.0, the program,
// writes for the same input and flags.
func TestCfmt(t *testing.T) {
	const goSrc = "// This is a long comment that goes on and on and on well past the eighty column limit of a reasonable line, it really does.\n// short\n// more words here\nfunc main() {\n\treturn\n}\n"
	const hashSrc = "\t# indented hash comment with quite a lot of words in it so that it has to wrap around at the target width of forty\n\t# second\nx = 1\n"
	for _, tc := range []struct {
		name, src, stdin, want string
		status                 int
	}{
		{"slashes", "cfmt", goSrc,
			"// This is a long comment that goes on and on and on well past the eighty column\n" +
				"// limit of a reasonable line, it really does.  short more words here\n" +
				"func main() {\n\treturn\n}\n", 0},
		{"indented-hash", "cfmt", hashSrc,
			"\t# indented hash comment with quite a lot of words in it so that it has\n" +
				"\t# to wrap around at the target width of forty second\n" +
				"x = 1\n", 0},
		{"dashes-paragraphs", "cfmt",
			"-- sql comment one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen\n--\n-- para two\nselect 1;\n",
			"-- sql comment one two three four five six seven eight nine ten eleven twelve\n" +
				"-- thirteen fourteen fifteen sixteen\n--\n-- para two\nselect 1;\n", 0},
		{"no-comment", "cfmt", "no comment here\nat all\n", "no comment here\nat all\n", 0},
		{"target", "cfmt -n 40", hashSrc,
			"\t# indented hash comment with\n\t# quite a lot of words in it so\n" +
				"\t# that it has to wrap around at\n\t# the target width of forty\n" +
				"\t# second\nx = 1\n", 0},
		{"delim-long-target", "cfmt --delim=// --target=50", goSrc,
			"// This is a long comment that goes on and on and\n" +
				"// on well past the eighty column limit of a\n" +
				"// reasonable line, it really does.  short more\n" +
				"// words here\nfunc main() {\n\treturn\n}\n", 0},
		{"in-pipeline", "cfmt -n 40 | wc -l", hashSrc, "       6\n", 0},
		{"too-narrow", "cfmt -n 1", "// one two three\n",
			"cfmt: comment does not fit in 1 columns\n", 1},
		{"argument", "cfmt file", "", "cfmt: unexpected argument \"file\" (cfmt reads standard input)\n", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, status := runIn(t, tc.src, tc.stdin)
			if got != tc.want {
				t.Errorf("output:\n got: %q\nwant: %q", got, tc.want)
			}
			if status != tc.status {
				t.Errorf("status: got %d, want %d", status, tc.status)
			}
		})
	}
}

// A panic inside the formatter must not leave its comment behind for the
// next run to prepend.
func TestCfmtRecovers(t *testing.T) {
	if got, status := runIn(t, "cfmt -n 1", "// stale words\n"); status != 1 {
		t.Fatalf("narrow: status %d, output %q", status, got)
	}
	got, status := runIn(t, "cfmt", "// fresh\ncode\n")
	if want := "// fresh\ncode\n"; got != want || status != 0 {
		t.Errorf("after a panic: got %q status %d, want %q status 0", got, status, want)
	}
}
