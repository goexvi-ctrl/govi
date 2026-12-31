package textfmt

import (
	"errors"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
)

// run runs the command and returns what it wrote to stdout and stderr.
func run(stdin string, args ...string) (out, errOut string, status int) {
	var o, e strings.Builder
	status = Run(args, strings.NewReader(stdin), &o, &e)
	return o.String(), e.String(), status
}

// formatTests are run by TestFormat and, against a real fmt, by TestSystem.
// ours marks those where fmt gives something else on purpose.
var formatTests = []struct {
	name, args, in, want string
	ours                 bool
}{
	{name: "empty"},
	{name: "join", in: "one\ntwo\nthree\n", want: "one two three\n"},
	{name: "no final newline", in: "one\ntwo", want: "one two\n"},
	{name: "empty lines kept", in: "\n\none\n\n\ntwo\n\n", want: "\n\none\n\n\ntwo\n\n"},
	{name: "crlf", in: "one\r\ntwo\r\n\r\nthree\r\n", want: "one two\n\nthree\n"},

	// Trimming.
	{name: "trailing blanks", in: "one  \ntwo\t\n", want: "one two\n"},
	{name: "blank line", in: "one\n \t \ntwo\n", want: "one\n\ntwo\n"},
	{name: "blanks at the end of the file", in: "one\n\n   ", want: "one\n\n"},
	{name: "dot line trimmed", in: ".sp  2\t3  \n", want: ".sp  2\t3\n"},
	{name: "dot line ending in a tab", in: ".sp\t\n", want: ".sp\n", ours: true},
	{name: "control characters", in: "o\x01ne\x1b\n\f\na\x7f\u0085b\n", want: "one\n\nab\n"},
	{name: "backspace", in: "\bab\bc é\bx\n", want: "ac x\n"},

	// Goal and maximum. "aaaa bbbb" is 9 columns, with " cccc" 14.
	{name: "at the goal", args: "9 20", in: "aaaa bbbb cccc", want: "aaaa bbbb\ncccc\n"},
	{name: "past the goal is nearer", args: "13 20", in: "aaaa bbbb cccc", want: "aaaa bbbb cccc\n"},
	{name: "nearer but past the maximum", args: "13 13", in: "aaaa bbbb cccc", want: "aaaa bbbb\ncccc\n"},
	{name: "equally near", args: "10 20", in: "aaaa bbb ccc d", want: "aaaa bbb ccc\nd\n"},
	{name: "long word", args: "5 6", in: "a bcdefghij k", want: "a\nbcdefghij\nk\n"},
	{name: "long word first", args: "5 20", in: "abcdefg h i", want: "abcdefg\nh i\n"},
	{name: "long word moved takes one more", args: "5 20", in: "abcd abcdefg h i", want: "abcd\nabcdefg h\ni\n"},
	{name: "never hyphenated", args: "3 3", in: "well-known", want: "well-known\n"},

	// Spacing.
	{name: "interword spacing", in: "a   b\tc\n", want: "a   b   c\n"},
	{name: "sentence at a join", in: "One.\nTwo?\nThree!\nfour,\nfive\n", want: "One.  Two?  Three!  four, five\n"},
	{name: "sentence and trailing blank", in: "One. \nTwo.   \nthree\n", want: "One.  Two.  three\n"},
	{name: "sentence inside a line", in: "One. Two.\n", want: "One. Two.\n"},
	{name: "sentence at a break", args: "5 5", in: "One.\nTwo.\n", want: "One.\nTwo.\n"},
	{name: "squeeze", args: "-s", in: "a   b\tc.    D. e\n", want: "a b c.  D.  e\n"},
	{name: "squeeze keeps indentation", args: "-s", in: "    a   b\n", want: "    a b\n"},
	{name: "sentence characters", args: "-s -d :", in: "a:   b.   c\n", want: "a:  b. c\n"},
	{name: "wide sentence character", args: "-d 。", in: "漢。\n漢\n", want: "漢。  漢\n"},

	// Indentation and paragraphs.
	{name: "indentation kept", args: "12 12", in: "  aaaa bbbb cccc\n", want: "  aaaa bbbb\n  cccc\n"},
	{name: "change of indentation", in: "  one\ntwo\nthree\n    four\n", want: "  one\ntwo three\n    four\n"},
	{name: "-p", args: "-p", in: "  one\ntwo\nthree\n", want: "  one two three\n"},
	{name: "-p body indentation", args: "-p 16 16", in: "    aaa bbb\nccc ddd eee fff\n", want: "    aaa bbb ccc\nddd eee fff\n"},
	{name: "-p next paragraph", args: "-p", in: "  one\ntwo\n  three\nfour\n", want: "  one two\n  three four\n"},
	{name: "-p long first line", args: "-p 10", in: "  aaa bbb ccc ddd eee fff ggg\nhhh iii\n",
		want: "  aaa bbb\n  ccc ddd\n  eee fff\nggg hhh\niii\n"},

	// Tabs.
	{name: "tab in, tab out", in: "\tone\n\ttwo\n", want: "\tone two\n"},
	{name: "spaces to tabs", in: "          one\n", want: "\t  one\n"},
	{name: "tab and spaces are one indentation", in: "\tone\n        two\n", want: "\tone two\n"},
	{name: "-l 0", args: "-l 0", in: "\tone\n", want: "        one\n"},
	{name: "-l 4", args: "-l 4", in: "\t one\n", want: "\t\t one\n"},
	{name: "-t 4", args: "-t4", in: "\tone\n\t\ttwo\n", want: "    one\n\ttwo\n"},

	// Lines that begin with a dot.
	{name: "dot line", in: "one\n.sp\ntwo\nthree\n", want: "one\n.sp\ntwo three\n"},
	{name: "indented dot is text", in: " one\n .two\n", want: " one .two\n"},
	{name: "-n", args: "-n", in: "one\n.two\n", want: "one .two\n"},

	// -c: spaces, never tabs.
	{name: "center", args: "-c -w 11", in: "abc\n  a longer line than that\nx  y \n",
		want: "    abc\na longer line than that\n    x  y\n"},
	{name: "center without tabs", args: "-c 40", in: "\thello\n", want: "                  hello\n"},
	{name: "center ignores others", args: "-cs 11", in: "x   y\n.z\n", want: "   x   y\n     .z\n"},
	{name: "center empty line", args: "-c 11", in: "\n", want: "\n", ours: true},

	// -m.
	{name: "headers joined without -m", in: "To: a\nCc: b\n", want: "To: a Cc: b\n"},
	{name: "headers", args: "-m", in: "To: a\nCc: b\n\nbye\nnow\n", want: "To: a\nCc: b\n\nbye now\n"},
	{name: "body right after headers", args: "-m", in: "To: a\none\ntwo\nCc: b\n", want: "To: a\none two Cc: b\n"},
	{name: "header folded", args: "-m 20 20", in: "Subject: one two three four five six\nTo: a\n",
		want: "Subject: one two\n  three four five\n  six\nTo: a\n"},
	{name: "header refilled", args: "-m", in: "To: a,\n    b,\n  c\nCc: d\n", want: "To: a, b, c\nCc: d\n"},
	{name: "not headers", args: "-m", in: "to: a\nX:b\nhttp://a/\n", want: "to: a X:b http://a/\n"},
	{name: "short line after a header", args: "-m", in: "To: a\n\nHi\nthere\n", want: "To: a\n\nHi there\n", ours: true},

	// Characters.
	{name: "wide", args: "8 8", in: "漢字 漢字", want: "漢字\n漢字\n"},
	{name: "narrow", args: "5 5", in: "éé éé", want: "éé éé\n"},
	{name: "combining", args: "5 5", in: "e\u0301e\u0301 e\u0301e\u0301", want: "e\u0301e\u0301 e\u0301e\u0301\n", ours: true},
	{name: "no-break space", args: "3 3", in: "a\u00a0b c", want: "a\u00a0b\nc\n"},
	{name: "emoji sequence", args: "5 5", in: "👨‍👩‍👧 ab", want: "👨‍👩‍👧 ab\n", ours: true},
	{name: "joiner kept", in: "می\u200cخواهم\n", want: "می\u200cخواهم\n", ours: true},
	{name: "not UTF-8", in: "\xff\xfe a\n\x80\n", want: "\xff\xfe a \x80\n", ours: true},
}

func TestFormat(t *testing.T) {
	for _, tc := range formatTests {
		t.Run(tc.name, func(t *testing.T) {
			out, errOut, status := run(tc.in, strings.Fields(tc.args)...)
			if out != tc.want || errOut != "" || status != 0 {
				t.Errorf("fmt %s\n in: %q\n got: %q\nwant: %q\nstatus %d, stderr %q",
					tc.args, tc.in, out, tc.want, status, errOut)
			}
		})
	}
}

// TestSystem compares Run with the fmt program that TEXTFMT_ORACLE names, on
// the cases above and on random text:
//
//	TEXTFMT_ORACLE=/usr/bin/fmt go test ./shell/textfmt
//
// It needs the macOS fmt; others format differently.
func TestSystem(t *testing.T) {
	oracle := os.Getenv("TEXTFMT_ORACLE")
	if oracle == "" {
		t.Skip("TEXTFMT_ORACLE is not set")
	}
	compare := func(args []string, in string) {
		t.Helper()
		cmd := exec.Command(oracle, args...)
		cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
		cmd.Stdin = strings.NewReader(in)
		want, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s %q: %v", oracle, args, err)
		}
		if got, _, _ := run(in, args...); got != string(want) {
			t.Errorf("fmt %q\n  in: %q\n got: %q\nwant: %q", args, in, got, want)
		}
	}
	for _, tc := range formatTests {
		if !tc.ours {
			compare(strings.Fields(tc.args), tc.in)
		}
	}
	rnd := rand.New(rand.NewSource(3))
	options := [][]string{{}, {"-s"}, {"-p"}, {"-ps", "-l0"}, {"-n", "-l4", "-t4"}, {"-d", ","}}
	for i := range 300 {
		goal := 5 + rnd.Intn(76)
		args := append(slices.Clone(options[i%len(options)]), strconv.Itoa(goal), strconv.Itoa(goal+rnd.Intn(30)))
		compare(args, randomText(rnd, 500))
	}
}

// The manual page: "fmt -w 72", "fmt -72" and "fmt 72 72" are the same, the
// goal defaults to 65, and the maximum to 10 more than the goal.
func TestWidths(t *testing.T) {
	text := randomText(rand.New(rand.NewSource(1)), 400)
	for _, same := range [][][]string{
		{{"-w", "72"}, {"-w72"}, {"-72"}, {"72", "72"}, {"--", "72", "72"}},
		{{}, {"65"}, {"65", "75"}},
	} {
		want, _, _ := run(text, same[0]...)
		for _, args := range same[1:] {
			if got, errOut, _ := run(text, args...); got != want {
				t.Errorf("fmt %q differs from fmt %q (stderr %q)", args, same[0], errOut)
			}
		}
	}
}

func randomText(rnd *rand.Rand, words int) string {
	letters := []rune("abcdé漢")
	var b strings.Builder
	for range words {
		for range 1 + rnd.Intn(12) {
			b.WriteRune(letters[rnd.Intn(len(letters))])
		}
		b.WriteString([]string{"", "", "", "", ".", "?", ","}[rnd.Intn(7)])
		b.WriteString([]string{" ", " ", " ", " ", " ", "  ", "\t", "\n", "\n", " \n  ", "\n\t", "\n\n", "\n."}[rnd.Intn(13)])
	}
	b.WriteString("end\n") // so that no dot line ends in a tab
	return b.String()
}

// Whatever the text and the widths, no word is lost, changed or split, no
// line of more than one word is over the maximum, and no line ends in a
// blank.
func TestProperties(t *testing.T) {
	rnd := rand.New(rand.NewSource(2))
	for range 300 {
		o := DefaultOptions()
		o.Goal = 1 + rnd.Intn(60)
		o.Max = o.Goal + rnd.Intn(15)
		o.OutputTab = 0
		in := randomText(rnd, 100)
		var b strings.Builder
		if err := Format(&b, strings.NewReader(in), o); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(strings.Fields(b.String()), strings.Fields(in)) {
			t.Fatalf("goal %d max %d: words changed\n in: %q\nout: %q", o.Goal, o.Max, in, b.String())
		}
		for line := range strings.Lines(b.String()) {
			line = strings.TrimSuffix(line, "\n")
			if strings.TrimRight(line, " \t") != line {
				t.Fatalf("trailing blank: %q", line)
			}
			if line != "" && line[0] != '.' && len(strings.Fields(line)) > 1 && textWidth(line) > o.Max {
				t.Fatalf("max %d: line of %d: %q", o.Max, textWidth(line), line)
			}
		}
	}
}

func TestFiles(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for name, text := range map[string]string{a: "one\n", b: "two\n"} {
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The files are one text, so a paragraph can run from one into the next.
	if out, errOut, status := run("in\n", a, "-", b); out != "one in two\n" || errOut != "" || status != 0 {
		t.Errorf("got %q, stderr %q, status %d", out, errOut, status)
	}
	// A file that cannot be read does not stop the others.
	for _, bad := range []string{filepath.Join(dir, "none"), dir} {
		out, errOut, status := run("", a, bad, b)
		if out != "one two\n" || !strings.HasPrefix(errOut, "fmt: "+bad+": ") || status != 66 {
			t.Errorf("%s: got %q, stderr %q, status %d", bad, out, errOut, status)
		}
	}
	// After -w a number is a file name, not a goal.
	t.Chdir(dir)
	if err := os.WriteFile("20", []byte("twenty\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, errOut, _ := run("", "-w", "72", "20"); out != "twenty\n" {
		t.Errorf("-w 72 20: got %q, stderr %q", out, errOut)
	}
}

func TestUsageErrors(t *testing.T) {
	for _, tc := range []struct{ args, want string }{
		{"-x", "illegal option -- x"},
		{"-sé", "illegal option -- é"},
		{"-w", "option requires an argument -- w"},
		{"-w 7x", "width must be positive"},
		{"-0", "width must be nonzero"},
		{"0", "goal length must be positive"},
		{"5 0", "max length must be positive"},
		{"70 60", "max length must be >= goal length"},
		{"-t 0", "tab width must be positive"},
		{"-l x", "output tab width must be non-negative"},
		{"-t 99999999", "tab width must be at most 1000000"},
		{"-c -w 99999999", "width to center in must be at most 1000000"},
	} {
		out, errOut, status := run("text\n", strings.Fields(tc.args)...)
		if out != "" || !strings.HasPrefix(errOut, "fmt: "+tc.want+"\n") || status != 64 {
			t.Errorf("fmt %s: got %q, stderr %q, status %d", tc.args, out, errOut, status)
		}
	}
	if out, errOut, status := run("text\n", "-h"); out != "" || !strings.HasPrefix(errOut, "usage: fmt") || status != 0 {
		t.Errorf("fmt -h: got %q, stderr %q, status %d", out, errOut, status)
	}
	// A width too large for an int is only a way to say "one line".
	if out, _, status := run("one\ntwo\n", "99999999999999999999"); out != "one two\n" || status != 0 {
		t.Errorf("huge goal: got %q, status %d", out, status)
	}
	if err := Format(io.Discard, strings.NewReader("text"), Options{}); err == nil {
		t.Error("empty Options accepted")
	}
}

func TestIOErrors(t *testing.T) {
	bad := errors.New("bad disk")
	var out, errOut strings.Builder
	in := io.MultiReader(strings.NewReader("one\ntwo\n"), iotest.ErrReader(bad))
	if status := Run(nil, in, &out, &errOut); status != 66 || out.String() != "one two\n" ||
		errOut.String() != "fmt: standard input: bad disk\n" {
		t.Errorf("read: status %d, got %q, stderr %q", status, out.String(), errOut.String())
	}
	if err := Format(io.Discard, iotest.ErrReader(bad), DefaultOptions()); err != bad {
		t.Errorf("Format: got %v, want %v", err, bad)
	}

	// The reader of a pipe has gone away: stop, and say nothing.
	pr, pw := io.Pipe()
	pr.Close()
	errOut.Reset()
	if status := Run(nil, strings.NewReader("one\n"), pw, &errOut); status != 1 || errOut.String() != "" {
		t.Errorf("closed pipe: status %d, stderr %q", status, errOut.String())
	}
}
