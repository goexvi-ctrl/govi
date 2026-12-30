package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// D627: the blanks at the end of a line of a :so or startup file belong to
// the command, as on a typed line. The results are nvi's.
func TestFileLineKeepsTrailingBlanksD627(t *testing.T) {
	for _, tc := range []struct{ line, keys, want string }{
		{"map q ix ", "q\x1b", "x a"},
		{"map q ix\x16 ", "q\x1b", "x a"},
		{"map q ix\\ ", "q\x1b", "x\\ a"},
		{" \t map q ix ", "q\x1b", "x a"},
		{"ab q x ", "Oq \x1b", "x  \na"},
		{"set ts=4 ", "", "a"},
		{"set nu \t", "", "a"},
		{"s/a/x/ ", "", "x"},
		{"g/a/s/a/x/ ", "", "x"},
		{"   ", "", "a"},
	} {
		e, _, path := newTestEngine(t, "a\n")
		f := filepath.Join(filepath.Dir(path), "s.ex")
		if err := os.WriteFile(f, []byte(tc.line+"\nset sw=5\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mustEx(t, e, "so "+f)
		drive(e, tc.keys)
		if got := bufText(e); got != tc.want || e.scr.opts.Int("shiftwidth") != 5 {
			t.Errorf("%q: %q, want %q (sw=%d)", tc.line, got, tc.want, e.scr.opts.Int("shiftwidth"))
		}
	}
	for _, tc := range []struct{ line, opt, want string }{
		{"set filec=\\\t", "filec", "\t"},
		{"set tags=a\\ ", "tags", "a "},
		{"set tags=a\\ b\\  ", "tags", "a b "},
		{"set tags=a ", "tags", "a"},
	} {
		e := New(&captureFrontend{}, Options{})
		cleanupEngine(t, e)
		e.runStartupScript("rc", tc.line+"\n")
		if got := e.scr.opts.Str(tc.opt); got != tc.want {
			t.Errorf("%q: %s=%q, want %q", tc.line, tc.opt, got, tc.want)
		}
		if out := e.TakeStartupOutput(); len(out) != 0 {
			t.Errorf("%q: %q", tc.line, out)
		}
	}
}

// D633: a pair of ^V at the end of a line of a :so file is one ^V, and the
// next line is a command of its own; nvi takes it into the value.
func TestFileLineEndsInQuotedCtrlVD633(t *testing.T) {
	for _, tc := range []struct{ line, keys, tags, want string }{
		{"set tags=\x16\x16", "", "\x16", "a"},
		{"set tags=x\x16\x16\x16\x16", "", "x\x16\x16", "a"},
		{"map q ix\x16\x16", "qy\x1b", "tags", "xya"},
	} {
		e, _, path := newTestEngine(t, "a\n")
		f := filepath.Join(filepath.Dir(path), "s.ex")
		if err := os.WriteFile(f, []byte(tc.line+"\nset sw=5\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mustEx(t, e, "so "+f)
		drive(e, tc.keys)
		if got := e.scr.opts.Str("tags"); got != tc.tags || bufText(e) != tc.want || e.scr.opts.Int("shiftwidth") != 5 {
			t.Errorf("%q: tags=%q, text %q, sw=%d", tc.line, got, bufText(e), e.scr.opts.Int("shiftwidth"))
		}
	}
}
