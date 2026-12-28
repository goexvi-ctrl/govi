package engine

import (
	"os"
	"strings"
	"testing"
)

// shownMsg is the text of the bottom row.
func shownMsg(e *Engine) string {
	m, _ := e.curView().Message()
	return m
}

// D597: the first edit of a buffer whose file another program changed says so,
// once for each change.
func TestDiskChangeNotice(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"x", "x"},
		{"insert, before any text", "i"},
		{"insert", "iab"},
		{"replace", "R"},
		{"open", "o"},
		{"change", "cw"},
		{"colon", ":s/o/0/\r"},
		{"put", "yyp"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, path := newTestEngine(t, "one\ntwo\n")
			e.Resize(23, 80)
			keys(e, "l")
			rewriteInPlace(t, path, "theirs\n")
			keys(e, "l")
			if m := shownMsg(e); strings.Contains(m, diskChangedMsg) {
				t.Fatalf("a motion shows %q", m)
			}
			keys(e, tc.keys)
			if m := shownMsg(e); m != diskChangedMsg {
				t.Fatalf("message = %q, want %q", m, diskChangedMsg)
			}
			if e.scr.marea != nil {
				t.Fatal("the notice waits for a key")
			}
			keys(e, "\x1bx")
			if m := shownMsg(e); strings.Contains(m, diskChangedMsg) {
				t.Fatalf("the next edit shows it again: %q", m)
			}
			fileIs(t, path, "theirs\n")
		})
	}
}

// Nothing is said when the file is as it was read, or as govi wrote it.
func TestDiskChangeNoNotice(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\n")
	e.Resize(23, 80)
	quiet := func(k string) {
		t.Helper()
		keys(e, k)
		if m := shownMsg(e); strings.Contains(m, "changed on disk") {
			t.Fatalf("after %q: %q", k, m)
		}
	}
	quiet("x")
	quiet(":w\r")
	quiet("x")
	quiet(":w\r")
	quiet("\x07") // ^G
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	quiet("x") // :w would make the file again
}

// The command's own message is shown too, after the notice.
func TestDiskChangeNoticeWithMessage(t *testing.T) {
	e, _, path := newTestEngine(t, strings.Repeat("line\n", 9))
	e.Resize(23, 80)
	rewriteInPlace(t, path, "theirs\n")
	keys(e, "7dd")
	if m := shownMsg(e); m != diskChangedMsg+"; 7 lines deleted" {
		t.Fatalf("message = %q", m)
	}
}

// Each change of the file is one notice: again after a write that was forced,
// or refused, only when the file changes again.
func TestDiskChangeNoticeAgain(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\n")
	e.Resize(23, 300)
	keys(e, "x")
	rewriteInPlace(t, path, "theirs\n")
	keys(e, ":w\r")
	if m := shownMsg(e); !strings.Contains(m, "modified more recently") || strings.Contains(m, diskChangedMsg) {
		t.Fatalf(":w message = %q", m)
	}
	keys(e, ":w!\r")
	rewriteInPlace(t, path, "theirs again\n")
	keys(e, "x")
	if m := shownMsg(e); m != diskChangedMsg {
		t.Fatalf("message = %q", m)
	}
	keys(e, ":e!\rx")
	if m := shownMsg(e); strings.Contains(m, diskChangedMsg) {
		t.Fatalf("after :e!: %q", m)
	}
}

// ^G and :f say it whenever it is so.
func TestDiskChangeStatus(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\n")
	e.Resize(23, 200)
	rewriteInPlace(t, path, "theirs\n")
	for _, k := range []string{"\x07", ":f\r", "\x07"} {
		keys(e, k)
		if m := shownMsg(e); !strings.Contains(m, ": unmodified, changed on disk: line 1 of 2") {
			t.Fatalf("%q shows %q", k, m)
		}
	}
	// Under another name the file read is no longer the one to compare.
	keys(e, ":f "+path+".new\r")
	if m := shownMsg(e); strings.Contains(m, "changed on disk") {
		t.Fatalf(":f name shows %q", m)
	}
}

// While a status row is too short for it, text input is not interrupted; the
// notice comes when the input ends.
func TestDiskChangeNarrow(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\n")
	e.Resize(23, 30)
	rewriteInPlace(t, path, "theirs\n")
	keys(e, "iab")
	if e.scr.marea != nil || shownMsg(e) != "" {
		t.Fatalf("in insert mode: %q", shownMsg(e))
	}
	keys(e, "\x1b")
	if e.scr.marea == nil {
		t.Fatalf("after <Esc>: %q, want the notice on two lines", shownMsg(e))
	}
	if got := string(e.scr.lineView(1)); got != "abone" {
		t.Fatalf("line 1 = %q", got)
	}
}
