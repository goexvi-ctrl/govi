package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// topRowText is what the first row of the text area shows.
func topRowText(e *Engine) string {
	v := e.curView()
	return string(v.Line(v.Viewport().Top).Text)
}

// TestTextBehindMessagesD206: while messages wait for a key, the text above
// them is what was there: the old file after ^^ (D206), and the same lines
// when the command has moved the cursor off the screen (D411).
func TestTextBehindMessagesD206(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\n")
	other := filepath.Join(filepath.Dir(path), "other")
	if err := os.WriteFile(other, []byte("OTHER\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	drive(e, ":e "+other+"\r:e!#\r")
	if a := e.scr.marea; a != nil && a.waiting() {
		drive(e, " ")
	}
	was := topRowText(e)
	drive(e, "x")
	e.scr.opts.b["autowrite"] = true
	driveCtl(e, "\x1e")
	if e.scr.marea == nil {
		t.Fatalf("^^ with a change to write: no messages waiting, %q", e.scr.msg)
	}
	if got := topRowText(e); got != was[1:] {
		t.Errorf("behind the messages: %q, want %q", got, was[1:])
	}
	drive(e, " ")
	if got := topRowText(e); got == was[1:] {
		t.Errorf("after the key: still %q", got)
	}

	e, _, _ = newTestEngine(t, strings.Join(numbered(1, 60), "\n")+"\n")
	drive(e, ":40,42p\r")
	if e.scr.marea == nil || e.scr.top != 1 || e.scr.cursor.Line != 42 {
		t.Errorf(":40,42p: top %d, cursor %d", e.scr.top, e.scr.cursor.Line)
	}
	drive(e, " ")
	if s := e.scr; s.top == 1 || s.cursor.Line != 42 {
		t.Errorf("after the key: top %d, cursor %d", s.top, s.cursor.Line)
	}
}

// On a leftright screen the command typed at the messages' prompt shifts as
// any other does, though the text above keeps its place.
func TestLongCommandAtMessagesLeftright(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\n")
	drive(e, ":set leftright\r:set wm?|set ts?\r")
	if a := e.scr.marea; a == nil || !a.waiting() {
		t.Fatal("no messages waiting")
	}
	drive(e, ":"+strings.Repeat("y", e.scr.cols+10)+"zz")
	if got := (view{s: e.scr}).colonDisplayMessage(); !strings.HasSuffix(got, "yzz") || len(got) >= e.scr.cols {
		t.Errorf("the command's row: %q", got)
	}
}

// A command that changes the number of lines above the screen leaves the text
// on it in place while the messages wait; when it deletes the top line too,
// the text starts at the cursor.
func TestTextBehindMessagesKeepsPlace(t *testing.T) {
	for _, tc := range []struct{ cmd, want string }{
		{"1,5d", "line 20"},
		{"1co0", "line 20"},
		{"1,5d|u", "line 20"},
		{"45d", "line 20"},
		{"18,22d", "line 23"},
		{"1,59d", "line 60"},
	} {
		e, _, _ := newTestEngine(t, strings.Join(numbered(1, 60), "\n")+"\n")
		drive(e, "20Gz\r")
		want := topRowText(e)
		if tc.want != "line 20" {
			want = strings.Replace(want, "20", tc.want[5:], 1)
		}
		drive(e, ":"+tc.cmd+"|set wm?|set ts?\r")
		if a := e.scr.marea; a == nil || !a.waiting() {
			t.Fatalf("%s: no messages waiting", tc.cmd)
		}
		if got := topRowText(e); got != want {
			t.Errorf("%s: top row %q, want %q", tc.cmd, got, want)
		}
	}
}
