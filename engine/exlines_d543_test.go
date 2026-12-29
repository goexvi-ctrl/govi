package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The results are nvi's (D543).
var contCases = []struct{ script, want, err string }{
	{"3s/r/X\\\nY/\n1d", "two thX Yee four", ""},
	{"4s/r/\\\n/", "one two three fou ", ""},
	{"3s/r/X\\\nY\\\nZ/\n2d", "one thX Y Zee four", ""},
	{"3s/r/X\\\nY/|1d", "two thX Yee four", ""},
	{"g/o/s/o/0/\\\ns/e/E/", "0nE tw0 three f0ur", ""},
	{"v/o/d\n1d", "two four", ""},
	{"g/one/a\\\n  in \\\n.\\\ns/$/!/\n$d", "one   in ! two three", ""},
	{"\"a comment \\\n1d", "two three four", ""},
	{"2a\\\nfoo\n.", "one two three four", "Usage: [line] a[ppend][!]\n" + pendingDiscardedMsg},
	{"3s/r/X\\\nY/\nbogus", "one two thX Yee four", "The bogus command is unknown\n" + pendingDiscardedMsg},
}

// TestContinuedLines: a backslash at the end of a line takes in the next one
// in the replacement of a :s and the commands of a :g, in a sourced file and
// in one command line.
func TestContinuedLines(t *testing.T) {
	const text = "one\ntwo\nthree\nfour\n"
	for _, c := range contCases {
		e, _, _ := newTestEngine(t, text)
		file := filepath.Join(t.TempDir(), "s.ex")
		if err := os.WriteFile(file, []byte(c.script+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		err := e.exExecute("so " + file)
		msg := ""
		if err != nil {
			msg = err.Error()
			for _, l := range []string{", 1: ", ", 3: "} { // a command's first line
				msg = strings.ReplaceAll(msg, file+l, "")
			}
		}
		if got := strings.ReplaceAll(bufText(e), "\n", " "); got != c.want || msg != c.err {
			t.Errorf("so %q: %q, error %q; want %q, %q", c.script, got, msg, c.want, c.err)
		}

		e, _, _ = newTestEngine(t, text)
		_ = e.exExecute(c.script)
		if got := strings.ReplaceAll(bufText(e), "\n", " "); got != c.want {
			t.Errorf("%q: %q, want %q", c.script, got, c.want)
		}
	}

	// A ^V before the <newline> of a file quotes it for the other commands;
	// a quoted ^V does not.
	for _, c := range []struct {
		lines string
		cmds  []string
	}{
		{"map Q x\x16\ny\nset ai", []string{"map Q x\x16\ny", "set ai"}},
		{"map Q x\x16\x16\nset ai", []string{"map Q x\x16\x16", "set ai"}},
		{" s/a/\\\n  b/ \n\n1p\\", []string{"s/a/\\\n  b/ ", "", "1p\\"}},
	} {
		lines := strings.Split(c.lines, "\n")
		var got []string
		for i := 0; i < len(lines); {
			var cmd string
			cmd, i = commandLines(lines, i)
			got = append(got, cmd)
		}
		if strings.Join(got, "|") != strings.Join(c.cmds, "|") {
			t.Errorf("%q: %q, want %q", c.lines, got, c.cmds)
		}
	}
}

// TestContinuedLineExMode: ex mode in a window reads the next line with no
// prompt, and an interrupt drops what was entered.
func TestContinuedLineExMode(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
	drive(e, "Q")
	drive(e, "2s/w/X\\\r")
	if got := string(e.scr.colonLineRunes()); got != "" {
		t.Errorf("prompt of a continued line: %q", got)
	}
	drive(e, "Y/\r")
	if got := bufText(e); got != "one\ntX\nYo\nthree" {
		t.Errorf("text %q", got)
	}
	if got := string(e.scr.colonLineRunes()); got != ":" {
		t.Errorf("prompt after it: %q", got)
	}
	drive(e, "1s/o/\\\r")
	e.Input(InterruptEvent{})
	drive(e, "1d\r")
	if got := bufText(e); got != "tX\nYo\nthree" {
		t.Errorf("after an interrupt: %q", got)
	}
}
