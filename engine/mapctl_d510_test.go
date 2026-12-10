package engine

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// mapCtlFixture is D510's fixture: a.txt line 1 "a1 word", line 2 a single
// ^^ (0x1e), line 3 a single ^] (0x1d), line 4 a single ^\ (0x1c); b.txt
// b1..b40; tags "word<Tab>b.txt<Tab>20". The engine has a.txt open, in the
// fixture's directory, on a 24x80 terminal.
func mapCtlFixture(t *testing.T) *Engine {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	writeTemp(t, dir, "a.txt", "a1 word\n\x1e\n\x1d\n\x1c\nl5\n")
	writeTemp(t, dir, "b.txt", prefixedLines("b", 40))
	writeTemp(t, dir, "tags", "word\tb.txt\t20\n")
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.Open("a.txt"); err != nil {
		t.Fatal(err)
	}
	e.Resize(23, 80)
	return e
}

// prefixedLines is "<prefix>1" .. "<prefix>n", one per line.
func prefixedLines(prefix string, n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "%s%d\n", prefix, i)
	}
	return b.String()
}

// TestMapCtrlCommandBytes is D510: ^^, ^] and ^\ replayed from a map
// right-hand side or an @ buffer arrive as the raw bytes 0x1e, 0x1d and
// 0x1c, and run the same commands as the typed keys (nvi's vikeys[036],
// [035], [034]); they used to be "isn't a vi command". Checked against the
// nvi oracle with goterm.
func TestMapCtrlCommandBytes(t *testing.T) {
	name := func(e *Engine) string { return filepath.Base(e.scr.name) }

	e := mapCtlFixture(t)
	typeColon(e, "e b.txt")
	typeColon(e, "e #")
	typeColon(e, "map Q \x16\x1e")
	drive(e, "Q")
	if name(e) != "b.txt" || e.scr.msgKind == MsgError {
		t.Errorf("map ^^: in %s, message %q; want b.txt", name(e), e.scr.msg)
	}

	e = mapCtlFixture(t)
	drive(e, "w")
	typeColon(e, "map Q \x16\x1d")
	drive(e, "Q")
	if name(e) != "b.txt" || e.scr.cursor.Line != 20 {
		t.Errorf("map ^]: in %s line %d (message %q); want b.txt line 20", name(e), e.scr.cursor.Line, e.scr.msg)
	}

	e = mapCtlFixture(t)
	typeColon(e, "e b.txt")
	typeColon(e, "e #")
	drive(e, "2G\"ay$1G@a")
	if name(e) != "b.txt" {
		t.Errorf("@a holding ^^: in %s, message %q; want b.txt", name(e), e.scr.msg)
	}

	e = mapCtlFixture(t)
	drive(e, "3G\"ay$1Gw@a")
	if name(e) != "b.txt" || e.scr.cursor.Line != 20 {
		t.Errorf("@a holding ^]: in %s line %d (message %q); want b.txt line 20", name(e), e.scr.cursor.Line, e.scr.msg)
	}

	e = mapCtlFixture(t)
	typeColon(e, "map Q \x16\x1c")
	drive(e, "Q")
	if e.scr.mode != ModeExText {
		t.Errorf("map ^\\: mode %v, message %q; want ex mode", e.scr.mode, e.scr.msg)
	}

	// A count is refused as for the typed key, and an operator reports the
	// key as no motion, by its ^ name.
	e = mapCtlFixture(t)
	typeColon(e, "e b.txt")
	typeColon(e, "e #")
	typeColon(e, "map Q 2\x16\x1e")
	drive(e, "Q")
	if e.scr.msg != "Usage: ^^" {
		t.Errorf("map 2^^: message %q, want the usage", e.scr.msg)
	}
	e = mapCtlFixture(t)
	drive(e, "w")
	typeColon(e, "map Q d\x16\x1d")
	drive(e, "Q")
	if e.scr.msg != "^] may not be used as a motion command" {
		t.Errorf("map d^]: message %q", e.scr.msg)
	}
	// ^_ is no command either way.
	e = mapCtlFixture(t)
	typeColon(e, "map Q \x16\x1f")
	drive(e, "Q")
	if e.scr.msg != "^_ isn't a vi command" {
		t.Errorf("map ^_: message %q", e.scr.msg)
	}
}

// TestSigQuitDuringInsert: a SIGQUIT in text input (a typed ^\ is text;
// nvi does not catch SIGQUIT, so there is no reference) ends the input as
// <Esc> would and goes to ex mode. The insert is the dot command afterwards:
// the next command used to inherit its changed flag, which made a motion the
// dot command.
func TestSigQuitDuringInsert(t *testing.T) {
	e, _, _ := newTestEngine(t, "line1 abc\nline2 abc\nline3 abc\nline4 abc\n")
	drive(e, "xiZ")
	e.OnSignal(syscall.SIGQUIT)
	if e.scr.mode != ModeExText {
		t.Fatalf("mode %v, want ex mode", e.scr.mode)
	}
	drive(e, "vi\r")
	drive(e, "j0.")
	if got := bufText(e); got != "Zine1 abc\nZline2 abc\nline3 abc\nline4 abc" {
		t.Errorf("after j0.: %q; want the insert repeated on line 2", got)
	}
	if e.scr.cursor.Line != 2 {
		t.Errorf("cursor line %d, want 2", e.scr.cursor.Line)
	}
	drive(e, "u")
	if got := bufLine(e, 2); got != "line2 abc" {
		t.Errorf("u: line 2 %q", got)
	}
}
