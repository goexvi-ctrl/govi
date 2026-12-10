package engine

import (
	"testing"
)

// splitStatusFixture is the fixture of D511 and D512: args a.txt b.txt
// c.txt (a.txt "a1 foo", a2..a5; b1..b3; c1..c5), tags
// "foo<Tab>c.txt<Tab>4", the cursor on a.txt line 3, a 24x80 terminal.
func splitStatusFixture(t *testing.T) *Engine {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	writeTemp(t, dir, "a.txt", "a1 foo\na2\na3\na4\na5\n")
	writeTemp(t, dir, "b.txt", prefixedLines("b", 3))
	writeTemp(t, dir, "c.txt", prefixedLines("c", 5))
	writeTemp(t, dir, "tags", "foo\tc.txt\t4\n")
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.OpenArgs([]string{"a.txt", "b.txt", "c.txt"}); err != nil {
		t.Fatal(err)
	}
	e.Resize(23, 80)
	drive(e, "3G")
	return e
}

// TestSplitCloseStatusNoPeriod is D511: the screen left when a split screen
// closes shows its file status line (nvi vs_join / vs_bg set SC_STATUS,
// msgq_status), which has no period; govi gave it the period of a colon
// command's last message. Checked against the nvi oracle with goterm.
func TestSplitCloseStatusNoPeriod(t *testing.T) {
	cases := []struct{ name, keys, want string }{
		{":E b.txt :q", ":E b.txt\r:q\r", "a.txt: unmodified: line 3"},
		{":E :q!", ":E\r:q!\r", "a.txt: unmodified: line 3"},
		{":vs b.txt :wq", ":vs b.txt\r:wq\r", "a.txt: unmodified: line 3"},
		{":N :bg", ":N\r:bg\r", "a.txt: unmodified: line 3"},
		{":E x:q!", ":E b.txt\rx:q!\r", "a.txt: unmodified: line 3"},
		{":E b.txt ^Wx^W:q", ":E b.txt\r\x17x\x17:q\r", "a.txt: modified: line 3"},
	}
	for _, c := range cases {
		e := splitStatusFixture(t)
		keys(e, c.keys)
		if len(e.screens) != 1 {
			t.Fatalf("%s: %d screens", c.name, len(e.screens))
		}
		if got := statusRow(e); got != c.want {
			t.Errorf("%s: status %q, want %q", c.name, got, c.want)
		}
	}
	// A colon command's own message still gets its period.
	e := splitStatusFixture(t)
	keys(e, ":E b.txt\r:zzz\r")
	if got := statusRow(e); got != "The zzz command is unknown." {
		t.Errorf(":zzz in the split: %q", got)
	}
}

// TestNewScreenStatusLine is D512: :Ta and :Tag find the tag before nvi's vi
// loop switches to the new screen and shows its status, so the status has
// the tag's line; the +cmd of :E runs in the new screen after the status is
// shown, and the ex command's end draws the mode line over it, so only the
// file name is left (or the +cmd's own message). Checked against the nvi
// oracle with goterm.
func TestNewScreenStatusLine(t *testing.T) {
	for _, cmd := range []string{"Ta foo", "Tag foo"} {
		e := splitStatusFixture(t)
		typeColon(e, cmd)
		if got := statusRow(e); got != "c.txt: unmodified: line 4" || e.scr.cursor.Line != 4 {
			t.Errorf(":%s: status %q, line %d; want line 4", cmd, got, e.scr.cursor.Line)
		}
	}
	for _, c := range []struct {
		cmd, msg string
		line     int64
	}{
		{"E +3 c.txt", "", 3},
		{"E +/c4 c.txt", "", 4},
		{"N +3", "", 3},
		{"E +/zzz c.txt", "Pattern not found.", 5},
		{"E c.txt", "c.txt: unmodified: line 1", 1},
	} {
		e := splitStatusFixture(t)
		typeColon(e, c.cmd)
		if len(e.screens) != 2 {
			t.Fatalf(":%s: %d screens", c.cmd, len(e.screens))
		}
		if e.scr.msg != c.msg || e.scr.cursor.Line != c.line {
			t.Errorf(":%s: message %q, line %d; want %q, line %d", c.cmd, e.scr.msg, e.scr.cursor.Line, c.msg, c.line)
		}
	}
}
