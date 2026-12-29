package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Operator motions that differed from nvi (catalog D058, D269, D264, D268,
// D270, D238, D228, D029, D068). Each expected result was checked against
// nvi on the same keys.

// TestOpSentenceForward covers D058: ) as an operator target follows nvi's
// vi/v_sentence.c v_sentencef. From column 0 a ) that ends on a blank line or
// in column 0 is linewise and stops before that line; from any other column
// the range is exclusive and an end in column 0 keeps the line break before
// it, joining the lines.
func TestOpSentenceForward(t *testing.T) {
	const s3 = "One. Two.  Three.\n\nFour. Five.\n"
	viCase(t, "$d) across an empty line", s3, "$d)", "One. Two.  Three\nFour. Five.")
	viCase(t, "$y)P", s3, "$y)P", "One. Two.  Three.\n.\n\nFour. Five.")
	viCase(t, "d3) over a blank line", "One. Two.  Three.\n   \nFour. Five.\n", "d3)",
		"   \nFour. Five.")
	viCase(t, "d) from column 0 to a column-0 end", "abc. def\nx\n", "d)", "x")
	viCase(t, "ld) joins mid-file", "One.\nTwo\nx\n", "ld)", "OTwo\nx")
	viCase(t, "wwd) to an empty line", "a. b\n\nc\n", "wwd)", "a. \nc")
	// Kept on purpose (D058 nvi-bug review): nvi backs an end of file in
	// mid-line up a line, so d3) would keep the last sentence.
	viCase(t, "d3) to the end of the file", "One. Two.  Three.\nFour. Five.\n", "d3)", "")

	e, _, _ := newTestEngine(t, "One.\nTwo\nx\n")
	drive(e, "ld)")
	if got := e.scr.regs.Get(0); len(got.Lines) != 2 || string(got.Lines[0].Unpack()) != "ne." || len(got.Lines[1].Unpack()) != 0 {
		t.Errorf("ld) register %q, want \"ne.\" and the line break", got.Lines)
	}
}

// TestOpDollarCount covers D269: a counted $ motion that starts at or before
// the first nonblank is linewise (nvi vi/v_right.c v_dollar), and $ as a
// motion fails on an empty line except for c.
func TestOpDollarCount(t *testing.T) {
	viCase(t, "3d$ from an empty line", "\na\nb\nc\n", "3d$", "c")
	viCase(t, "3d$ from column 0 of an indented line", "  a\n  b\nc\nd\n", "3d$", "d")
	viCase(t, "w2d$ stays characterwise", "ab cd\nx\ny\n", "w2d$", "ab \ny")
	viCase(t, "3c$ from an empty line", "\na\nb\nc\n", "3c$X\x1b", "X\nc")
	viCase(t, "2d$ to an empty line fails", "a\n\nc\n", "2d$", "a\n\nc")
	viCase(t, "D on an empty line fails and keeps dot", "abc\n\nxyz\n", "xjDj.", "bc\n\nyz")
	viCase(t, "C on an empty line", "\na\n", "CX\x1b", "X\na")

	e, fe, _ := newTestEngine(t, "\na\n")
	drive(e, "D")
	if fe.bells != 1 {
		t.Errorf("D on an empty line: %d bells, want 1", fe.bells)
	}
}

// TestEmptyBufferWordMotion covers D264: the word motions fail in an empty
// file (nvi vi/getc.c cs_init), so cw inserts nothing; C and cc still do.
func TestEmptyBufferWordMotion(t *testing.T) {
	viCase(t, "cw", "", "cwX\x1b", "")
	viCase(t, "cb", "", "cbX\x1b", "")
	viCase(t, "dwix", "", "dwix\x1b", "x")
	viCase(t, "C", "", "CX\x1b", "X")
	viCase(t, "cc", "", "ccX\x1b", "X")
}

// TestSearchOffsetSameLine covers D268: an operator with a line-offset search
// fails only when the offset line and the match's column are where the
// command started (nvi vi/v_search.c v_correct), not when the match is later
// on the cursor's line.
func TestSearchOffsetSameLine(t *testing.T) {
	const f = "aa bb aa bb aa bb aa\nsecond\nthird\n"
	viCase(t, "d/bb/+0", f, "d/bb/+0\r", "second\nthird")
	viCase(t, "d/bb/-0", f, "d/bb/-0\r", "second\nthird")
	viCase(t, "y/bb/+0 P", f, "y/bb/+0\rP", "aa bb aa bb aa bb aa\n"+f[:len(f)-1])
	viCase(t, "wrapped to the start", "aa x\nb\n", "d/aa/+0\r", "aa x\nb")
}

// TestOpMarkAtCursor covers D270: an operator whose ` motion does not move
// the cursor fails (nvi vi/v_mark.c mark, v_nomove).
func TestOpMarkAtCursor(t *testing.T) {
	const f = "a b\n  c d\ne f\n"
	viCase(t, ">`a", f, "jjma>`a", "a b\n  c d\ne f")
	viCase(t, "d`a", f, "jjwmad`a", "a b\n  c d\ne f")
	viCase(t, "c`a", f, "jjmac`aZ\x1b", "a b\n  c d\ne f")

	e, fe, _ := newTestEngine(t, f)
	drive(e, "jjmay`a")
	if got := e.scr.regs.Get(0); len(got.Lines) != 0 {
		t.Errorf("y`a at the cursor yanked %q", got.Lines)
	}
	if fe.bells != 1 {
		t.Errorf("y`a at the cursor: %d bells, want 1", fe.bells)
	}
}

// TestBackquoteMarkPastLineEnd covers D238: a ` mark whose column no longer
// exists acts as ' (nvi vi/v_mark.c: "BQMARKS for character positions that
// no longer existed acted as FQMARKS"), and is linewise for an operator.
func TestBackquoteMarkPastLineEnd(t *testing.T) {
	viCase(t, "`ax", "alpha beta gamma\n", "$ma0xxx`ax", "a beta gamma")
	viCase(t, "`ax after :s", "alpha beta gamma\n", "$ma:s/.*/ab/\r`ax", "b")
	viCase(t, "`ax to the first nonblank", "  hello world\nb\n", "$ma0xxxxxxxx`ax", "orld\nb")
	viCase(t, "d`a is linewise", "  hello world\nb\n", "$ma0xxxxxxxxd`a", "b")
	viCase(t, "`a after a split", "alpha beta gamma\n", "wmai\r\x1bgg`ax", "lpha \nbeta gamma")

	e, _, _ := newTestEngine(t, "alpha beta gamma\n")
	drive(e, "$ma0xxx`a")
	curAt(t, e, 1, 0, "`a to a vanished column")
}

// TestOpCtrlAMotion covers D228: ^A after an operator is its motion, the
// search for the cursor word (nvi vi/v_search.c v_searchw is V_MOVE).
func TestOpCtrlAMotion(t *testing.T) {
	const f = "foo bar\nxx foo baz\n"
	ctl := func(name, initial, keys, want string) {
		t.Helper()
		e, _, _ := newTestEngine(t, initial)
		driveCtl(e, keys)
		if got := bufText(e); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	ctl("d^A", f, "d\x01", "foo baz")
	ctl("y^AP", f, "y\x01P", "foo bar\nxx foo bar\nxx foo baz")
	ctl("c^A", f, "c\x01Z\x1b", "Zfoo baz")
	ctl("d^A from a blank", "  foo bar\nx foo\n", "d\x01", "  foo")
	ctl("d^A wraps to itself", "foo bar\n", "d\x01", "foo bar")
	ctl("d^A dot", "foo a foo b foo c\n", "d\x01.", "foo c")

	e, _, _ := newTestEngine(t, f)
	driveCtl(e, "d\x01")
	curAt(t, e, 1, 0, "cursor after d^A")
	if e.scr.lastPattern == "" {
		t.Error("d^A did not set the last search pattern")
	}
}

// TestOpNonMotion covers D029: after an operator, a command that is not a
// motion fails with nvi's message and does nothing (vi/vi.c v_cmd); z, Z, [
// and ] read their character first.
func TestOpNonMotion(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 100; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	numbered := b.String()

	e, _, _ := newTestEngine(t, numbered)
	driveCtl(e, "d\x06")
	if e.scr.top != 1 || e.scr.cursor.Line != 1 {
		t.Errorf("d^F scrolled: top %d cursor %v", e.scr.top, e.scr.cursor)
	}
	if want := "^F may not be used as a motion command"; e.scr.msg != want {
		t.Errorf("d^F message %q, want %q", e.scr.msg, want)
	}

	for _, keys := range []string{"dz.", "dz\r", "dz5."} {
		e, _, _ = newTestEngine(t, numbered)
		drive(e, "30G")
		top := e.scr.top
		drive(e, keys)
		if e.scr.top != top || e.scr.cursor.Line != 30 {
			t.Errorf("30G%s: top %d -> %d, cursor %v", keys, top, e.scr.top, e.scr.cursor)
		}
		if want := "z may not be used as a motion command"; e.scr.msg != want {
			t.Errorf("30G%s message %q, want %q", keys, e.scr.msg, want)
		}
	}

	const f = "abc def\nghi\n"
	viCase(t, "dZZ does not exit", f, "dZZx", "bc def\nghi")
	viCase(t, "dZx is a usage error", f, "dZxx", "bc def\nghi")
	viCase(t, "d[x is a usage error", f, "d[xx", "bc def\nghi")
	viCase(t, "dm fails before its mark name", f, "dmax\x1b", "axbc def\nghi")
	viCase(t, "dr fails before its character", f, "drx", "bc def\nghi")
	viCase(t, "dc does not restart the operator", f, "dcw", "abc def\nghi")
	viCase(t, "d. is a usage error", f, "d.x", "bc def\nghi")
	viCase(t, "dv", f, "dvx", "bc def\nghi")

	e, _, _ = newTestEngine(t, f)
	drive(e, "dyw")
	curAt(t, e, 1, 4, "dyw: the w runs alone")
	drive(e, "dK")
	if want := "K isn't a vi command"; e.scr.msg != want {
		t.Errorf("dK message %q, want %q", e.scr.msg, want)
	}

	// d^] does not push a tag.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tags"), []byte("abc\tother.txt\t1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "other.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, _, _ = newTestEngine(t, f)
	name := e.scr.name
	e.exExecute("set tags=" + filepath.Join(dir, "tags"))
	drive(e, "d")
	e.Input(KeyEvent{Rune: ']', Mods: ModCtrl})
	if e.scr.name != name {
		t.Errorf("d^] switched to %q", e.scr.name)
	}
	if want := "^] may not be used as a motion command"; e.scr.msg != want {
		t.Errorf("d^] message %q, want %q", e.scr.msg, want)
	}
}

// TestInitialPrevContextMark covers D068: a file is loaded with the
// previous-context mark at the cursor (nvi common/exf.c file_cinit), so the
// ' and ` motions to it work before any jump; an empty file has none.
func TestInitialPrevContextMark(t *testing.T) {
	const f = "a\nb\nc\n"
	viCase(t, "d''", f, "d''", "b\nc")
	viCase(t, "jd''", f, "jd''", "c")
	viCase(t, "y''P", f, "y''P", "a\na\nb\nc")
	viCase(t, "jjd``", "  a\nb\nc\n", "jjd``", "c")

	e, fe, _ := newTestEngine(t, "")
	drive(e, "''")
	if fe.bells != 1 {
		t.Errorf("'' in an empty file: %d bells, want 1", fe.bells)
	}
}

// D544: ex starts on the last line, and a -c command runs there; the
// previous-context mark starts there with the cursor (nvi file_cinit).
func TestInitialPrevContextMarkEx(t *testing.T) {
	const f = "a\nb\n  c\n"
	e, _, _ := newTestEngine(t, f)
	e.EnterEx()
	e.TakeMessage()
	if out := e.ExFeedLine("''="); strings.Join(out, "|") != "3" {
		t.Errorf("ex: ''= gives %q, want 3", out)
	}
	e.ExFeedLine("''d")
	if got := e.scr.store.Lines(); got != 2 || string(e.scr.lineRunes(1)) != "a" {
		t.Errorf("ex: after ''d %d lines, the first %q", got, string(e.scr.lineRunes(1)))
	}

	e, _, _ = newTestEngine(t, f)
	e.RunStartupCmd("''=", false)
	if out := e.TakeStartupOutput(); strings.Join(out, "|") != "3" {
		t.Errorf("-c: ''= gives %q, want 3", out)
	}

	// In vi, after a -c command that leaves the cursor alone.
	e, _, _ = newTestEngine(t, f)
	e.RunStartupCmd("set ai", false)
	drive(e, "kd''")
	if got := e.scr.store.Lines(); got != 1 {
		t.Errorf("vi: d'' from the line above leaves %d lines, want 1", got)
	}
}
