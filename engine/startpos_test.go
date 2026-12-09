package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The starting line of ex mode, of the -c/+cmd command, and of an :edit +cmd
// is the last line of the file in nvi (common/exf.c file_cinit, ex/ex.c
// E_MOVETOEND), so an ex script with no address edits the last line, not the
// first. D174, D172, D116.

const fiveLines = "alpha one\nbeta two\ngamma three\ndelta four\n  epsilon five\n"

func numberedText(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

// D174: ex mode starts on the last line, at its first nonblank.
func TestEnterExStartsOnLastLine(t *testing.T) {
	e, _, _ := newTestEngine(t, fiveLines)
	e.EnterEx()
	if got := e.scr.cursor; got != (Pos{Line: 5, Col: 2}) {
		t.Fatalf("ex start cursor = %+v, want line 5 col 2", got)
	}
	e.TakeMessage()
	if out := e.ExFeedLine(".="); strings.Join(out, "|") != "5" {
		t.Errorf(".= = %q, want 5", out)
	}
	// A bare <enter> at the last line is an address error (nvi wording).
	if out := e.ExFeedLine(""); strings.Join(out, "|") != "Illegal address: only 5 lines in the file" {
		t.Errorf("enter at EOF = %q", out)
	}
	// :vi lands on that line.
	e.ExFeedLine("vi")
	if e.ExActive() || e.scr.cursor.Line != 5 {
		t.Errorf("after :vi: ex %v, line %d; want vi on line 5", e.ExActive(), e.scr.cursor.Line)
	}
}

// D172: the -c command runs on the last line, column 0; a failure is
// reported with nvi's "-c option, 1:" prefix and leaves the buffer alone.
func TestRunStartupCmdOnLastLine(t *testing.T) {
	e, _, _ := newTestEngine(t, fiveLines)
	if e.RunStartupCmd("s/one/ONE/", false) {
		t.Fatal("s/one/ONE/ on the last line succeeded; want no match")
	}
	out := e.TakeStartupOutput()
	if len(out) != 1 || !strings.HasPrefix(out[0], "-c option, 1: ") {
		t.Errorf("output = %q, want one -c option, 1: error", out)
	}
	if got := string(e.scr.lineRunes(1)); got != "alpha one" {
		t.Errorf("line 1 = %q; the command must not run on line 1", got)
	}
	if e.scr.cursor.Line != 5 || e.ExActive() {
		t.Errorf("cursor line %d, ex %v; want line 5 in vi", e.scr.cursor.Line, e.ExActive())
	}

	// A change autoprints (nvi's screen is still ex at that point).
	e, _, _ = newTestEngine(t, fiveLines)
	if !e.RunStartupCmd("2s/two/TWO/", false) {
		t.Fatal("2s/two/TWO/ failed")
	}
	if out := e.TakeStartupOutput(); strings.Join(out, "|") != "beta TWO" {
		t.Errorf("autoprint = %q, want beta TWO", out)
	}
	if e.scr.cursor.Line != 2 {
		t.Errorf("cursor line %d, want 2", e.scr.cursor.Line)
	}

	// A bare address moves without printing (E_NOPRDEF); batch mode turns
	// autoprint off.
	e, _, _ = newTestEngine(t, fiveLines)
	e.RunStartupCmd("3", false)
	if out := e.TakeStartupOutput(); len(out) != 0 || e.scr.cursor.Line != 3 {
		t.Errorf("-c 3: output %q, line %d; want none, 3", out, e.scr.cursor.Line)
	}
	e, _, _ = newTestEngine(t, fiveLines)
	e.SetBatchMode()
	e.RunStartupCmd("s/five/5/", true)
	if out := e.TakeStartupOutput(); len(out) != 0 {
		t.Errorf("batch autoprint = %q, want none", out)
	}
	if got := string(e.scr.lineRunes(5)); got != "  epsilon 5" {
		t.Errorf("line 5 = %q", got)
	}
	// The ex start position does not override the -c result.
	e.EnterEx()
	if e.scr.cursor != (Pos{Line: 5, Col: 2}) {
		t.Errorf("after -c then EnterEx: cursor %+v", e.scr.cursor)
	}
}

// D116 (re-check): the vi screen opens with the -c landing line centered
// (nvi vi.c v_init SC_SCR_CENTER): +$ on 30 lines at 11 text rows shows
// lines 25..30, not 20..30.
func TestStartupCmdCentersFirstScreen(t *testing.T) {
	e, _, _ := newTestEngine(t, numberedText(30))
	e.RunStartupCmd("$", false)
	e.Resize(11, 40)
	if e.scr.top != 25 || e.scr.cursor.Line != 30 {
		t.Errorf("top %d, line %d; want top 25, line 30", e.scr.top, e.scr.cursor.Line)
	}
}

// D116: :e +cmd runs on the last line of the new file.
func TestEditPlusCmdRunsOnLastLine(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\nthree\n")
	b := filepath.Join(filepath.Dir(path), "b.txt")
	if err := os.WriteFile(b, []byte("bee1\nbee2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	typeColon(e, "e +s/bee/XX/ "+b)
	if got := screenText(e.scr); got != "bee1\nXX2" {
		t.Errorf(":e +s/bee/XX/ b.txt -> %q, want the last line changed", got)
	}
	// On the current file the command also starts at the last line: no
	// match there, so it fails.
	e, _, _ = newTestEngine(t, "bee\ntwo\nthree\n")
	if err := e.RunEx("e +s/bee/XX/"); err == nil {
		t.Error(":e +s/bee/XX/ succeeded; want no match on line 3")
	}
	if got := string(e.scr.lineRunes(1)); got != "bee" || e.scr.cursor.Line != 3 {
		t.Errorf("line 1 %q, cursor line %d; want bee, 3", got, e.scr.cursor.Line)
	}
}

// D116: re-editing with +N centers the line like any file nvi has seen
// (file_cinit FR_CURSORSET), so :e +2 on a 3-line file keeps line 1 at the
// top and :e! +20 of 30 lines puts line 20 mid-screen.
func TestEditPlusNPlacement(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
	typeColon(e, "e +2")
	if e.scr.cursor.Line != 2 || e.scr.top != 1 {
		t.Errorf(":e +2: line %d top %d, want 2, 1", e.scr.cursor.Line, e.scr.top)
	}
	e, _, _ = newTestEngine(t, numberedText(30))
	e.Resize(11, 40)
	typeColon(e, "e! +20")
	if e.scr.cursor.Line != 20 || e.scr.top != 15 {
		t.Errorf(":e! +20: line %d top %d, want 20, 15", e.scr.cursor.Line, e.scr.top)
	}
}

// D116: :vs takes a +cmd like :edit (nvi's C_VSPLIT entry is ex_edit).
func TestVsplitPlusCmd(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\nthree\n")
	e.Resize(23, 80)
	b := filepath.Join(filepath.Dir(path), "b.txt")
	if err := os.WriteFile(b, []byte("bee1\nbee2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.RunEx("vs +1 " + b); err != nil {
		t.Fatalf(":vs +1 b.txt: %v", err)
	}
	if len(e.screens) != 2 || e.scr.name != b || e.scr.cursor.Line != 1 {
		t.Errorf("screens %d, name %q, line %d; want 2, b.txt, 1", len(e.screens), e.scr.name, e.scr.cursor.Line)
	}
}

// A successful :s autoprints in ex mode (nvi ex_subst.c E_AUTOPRINT).
func TestExSubstAutoprint(t *testing.T) {
	e, _, _ := newTestEngine(t, fiveLines)
	e.EnterEx()
	e.TakeMessage()
	if out := e.ExFeedLine("2s/two/TWO/"); strings.Join(out, "|") != "beta TWO" {
		t.Errorf("2s autoprint = %q", out)
	}
	// A failed :s prints nothing but the error.
	if out := e.ExFeedLine("2s/zzz/y/"); len(out) != 1 || !strings.HasPrefix(out[0], "No match") {
		t.Errorf("failed :s = %q", out)
	}
}
