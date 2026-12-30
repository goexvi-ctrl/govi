package engine

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// D183: a control character a message quotes is shown as ^X, a <tab> as ^I
// (nvi msgq_str, KEY_NAME), on the ex screen and at startup as in vi. The
// messages are nvi's.
func TestMessageControlCharsD183(t *testing.T) {
	setErr := func(name string) string {
		return ": set: no " + name + " option: 'set all' gives all option values"
	}
	for _, tc := range []struct{ line, want string }{
		{"set nu\r", setErr("nu^M")},
		{"set a\x16\x01b", setErr("a^Ab")},
		{"set z\x1b[7mz", setErr("z^[[7mz")},
		{"set ts=4\x01", ": set: ts option: 4^A is an illegal number"},
	} {
		// A startup file.
		e := New(&captureFrontend{}, Options{})
		cleanupEngine(t, e)
		e.runStartupScript("rc", tc.line+"\n")
		if got := e.TakeStartupLines(); len(got) != 1 || got[0].Text != "rc, 1"+tc.want || !got[0].Inverse {
			t.Errorf("startup %q: %v", tc.line, got)
		}

		// The -c command.
		e, _, _ = newTestEngine(t, "a\n")
		e.RunStartupCmd(tc.line, false)
		if got := e.TakeStartupOutput(); !slices.Equal(got, []string{"-c option, 1" + tc.want}) {
			t.Errorf("-c %q: %q", tc.line, got)
		}

		// Ex mode.
		e, _, _ = newTestEngine(t, "a\n")
		e.EnterEx()
		if got, want := e.ExFeedLine(tc.line), strings.TrimPrefix(tc.want, ": "); !slices.Equal(got, []string{want}) {
			t.Errorf("ex %q: %q, want %q", tc.line, got, want)
		}
	}
}

// D183: a <tab> in a message is ^I in vi too, and one in a line of output is
// still a blank there; ex prints a line of output as it is.
func TestMessageTabD183(t *testing.T) {
	e, _, path := newTestEngine(t, "a\tb\n")
	e.Resize(24, 100)
	mustEx(t, e, "cd "+filepath.Dir(path))
	line := func() string { m, _ := (view{e.scr}).Message(); return m }
	// On the colon line ^V^V is a ^V, which quotes the <tab> for ex.
	drive(e, ":so no\x16\x16\x16\tfile\r")
	if got := line(); got != "Error: no^Ifile: No such file or directory." {
		t.Errorf("message %q", got)
	}
	drive(e, ":w q\x16\x16\x16\tw\r")
	if got := line(); got != "q^Iw: new file: 1 lines, 4 characters." {
		t.Errorf("write message %q", got)
	}
	drive(e, ":set tags=x\x16\x16\x16\ty|set tags?\r")
	if got := line(); got != `tags="x y"` {
		t.Errorf("output %q", got)
	}
	e.EnterEx()
	e.TakeMessage()
	if got := e.ExFeedLine("set tags?"); !slices.Equal(got, []string{"tags=\"x\ty\""}) {
		t.Errorf("ex output %q", got)
	}
	if got := e.ExFeedLine("w! \x01w"); !slices.Equal(got, []string{"^Aw: new file: 1 lines, 4 characters"}) {
		t.Errorf("ex write message %q", got)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "\x01w")); err != nil {
		t.Error(err)
	}
	if got := e.ExFeedLine("f q\x16\tz"); len(got) != 1 || !strings.HasPrefix(got[0], "q^Iz: name changed") {
		t.Errorf("ex :f %q", got)
	}
}
