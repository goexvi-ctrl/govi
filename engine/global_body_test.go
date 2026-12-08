package engine

import (
	"slices"
	"testing"
)

const globalF8 = "alpha one\nbeta two\ngamma three\ndelta four\nepsilon five\nzeta six\neta seven\ntheta eight\n"

// TestExGlobalBodyLeadingColon covers D230: a :g / :v body written with a
// leading colon runs (nvi ex.c strips leading colons from every command).
func TestExGlobalBodyLeadingColon(t *testing.T) {
	const text = "alpha\nbeta\ngamma\ndelta\nepsilon\n"
	for _, c := range []struct{ cmd, want string }{
		{"g/a/:s/a/X/", "Xlpha\nbetX\ngXmma\ndeltX\nepsilon"},
		{"g/a/ :s/a/X/", "Xlpha\nbetX\ngXmma\ndeltX\nepsilon"},
		{"g/a/:d", "epsilon"},
		{"v/a/:d", "alpha\nbeta\ngamma\ndelta"},
	} {
		e, _, _ := newTestEngine(t, text)
		if err := e.exExecute(c.cmd); err != nil {
			t.Errorf("%s: %v", c.cmd, err)
		}
		if got := bufText(e); got != c.want {
			t.Errorf("%s: buffer %q, want %q", c.cmd, got, c.want)
		}
	}
}

// TestExGlobalSubstSplit covers D096 and D232: the body of a :g is the rest
// of the line as written (nvi ex_g_setup), so an unclosed :s replacement keeps
// its CR (which splits the line) and its trailing blanks. The global ends on
// the last line a body inserted: for a split that is the line before the last
// piece, since nvi inserts the leading pieces before the original line.
func TestExGlobalSubstSplit(t *testing.T) {
	for _, c := range []struct {
		cmd, want string
		line      int64
	}{
		{"g/e/s/e/\r", "alpha on\n\nb\nta two\ngamma thr\ne\nd\nlta four\n\npsilon five\nz\nta six\n\nta seven\nth\nta eight", 15},
		{"g/e/s/e/\r/", "alpha on\n\nb\nta two\ngamma thr\ne\nd\nlta four\n\npsilon five\nz\nta six\n\nta seven\nth\nta eight", 15},
		{"g/zeta/s/e/x\r\ry", "alpha one\nbeta two\ngamma three\ndelta four\nepsilon five\nzx\n\nyta six\neta seven\ntheta eight", 7},
		{"g/zeta/s/e/X  ", "alpha one\nbeta two\ngamma three\ndelta four\nepsilon five\nzX  ta six\neta seven\ntheta eight", 6},
		{"v/e/s/^/\t", globalF8[:len(globalF8)-1], 8}, // no line lacks an e
	} {
		e, _, _ := newTestEngine(t, globalF8)
		if err := e.exExecute(c.cmd); err != nil {
			t.Errorf("%q: %v", c.cmd, err)
			continue
		}
		if got := bufText(e); got != c.want {
			t.Errorf("%q: buffer %q, want %q", c.cmd, got, c.want)
		}
		if c.cmd[0] == 'g' && e.cursor().Line != c.line {
			t.Errorf("%q: cursor line %d, want %d", c.cmd, e.cursor().Line, c.line)
		}
	}

	// An all-blank body prints, like an empty one.
	e, _, _ := newTestEngine(t, globalF8)
	if err := e.exExecute("g/zeta/  "); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(e.scr.pendingOutput, []string{"zeta six"}) {
		t.Errorf("g/zeta/<blanks>: output %q, want the line printed", e.scr.pendingOutput)
	}
}

// TestExSubstSplitMovesMarks: when a replacement splits a line, nvi inserts
// the leading pieces before the line (ex_subst.c db_insert, then db_set of
// the last piece), so a mark on the line follows the last piece.
func TestExSubstSplitMovesMarks(t *testing.T) {
	e, _, _ := newTestEngine(t, "alpha one\nbeta two\n")
	if err := e.exExecute("2mark a"); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("2s/e/x\r\ry/"); err != nil {
		t.Fatal(err)
	}
	if got := bufText(e); got != "alpha one\nbx\n\nyta two" {
		t.Fatalf("buffer %q", got)
	}
	if m, ok := e.scr.marks.Get('a'); !ok || m.Line != 4 {
		t.Errorf("mark a = %+v (set %v), want line 4", m, ok)
	}
	// The cursor is on the first piece, as before (ex_subst.c sp->lno).
	if e.cursor().Line != 2 {
		t.Errorf("cursor line %d, want 2", e.cursor().Line)
	}
	if err := e.exExecute("u"); err != nil {
		t.Fatal(err)
	}
	if got := bufText(e); got != "alpha one\nbeta two" {
		t.Errorf("after undo: %q", got)
	}
}

// TestExGlobalOutputOverlay covers the vi-mode half of D094: the lines a :g
// body prints one per match (":g/e/.=") are collected into the overlay, as
// nvi's vs_msg does; a single line stays on the message line.
func TestExGlobalOutputOverlay(t *testing.T) {
	e, _, _ := newTestEngine(t, globalF8)
	if err := e.exExecute("g/e/.="); err != nil {
		t.Fatal(err)
	}
	want := []string{"1", "2", "3", "4", "5", "6", "7", "8"}
	if !slices.Equal(e.scr.pendingOutput, want) || e.scr.msg != "" {
		t.Errorf("g/e/.=: overlay %q msg %q, want %q", e.scr.pendingOutput, e.scr.msg, want)
	}

	e, _, _ = newTestEngine(t, globalF8)
	if err := e.exExecute("g/e/="); err != nil {
		t.Fatal(err)
	}
	if len(e.scr.pendingOutput) != 8 || e.scr.pendingOutput[0] != "8" {
		t.Errorf("g/e/=: overlay %q, want 8 lines of 8", e.scr.pendingOutput)
	}

	e, _, _ = newTestEngine(t, globalF8)
	if err := e.exExecute("g/zeta/.="); err != nil {
		t.Fatal(err)
	}
	if len(e.scr.pendingOutput) != 0 || e.scr.msg != "6" {
		t.Errorf("g/zeta/.=: overlay %q msg %q, want only the message 6", e.scr.pendingOutput, e.scr.msg)
	}
}

// TestExGlobalIterations covers the rest of D094: each body runs on its
// matched line, following the lines earlier bodies joined or copied.
func TestExGlobalIterations(t *testing.T) {
	for _, c := range []struct {
		text, cmd, want string
		line            int64
	}{
		{globalF8, "g/e/.,+1j", "alpha one beta two\ngamma three delta four\nepsilon five zeta six\neta seven theta eight", 4},
		// nvi aborts this one with "Illegal address" (ex_g_insdel shifts the
		// remaining range twice per inserted line: an nvi bug); every
		// matching line is duplicated instead.
		{"aa foo\nbb\ncc foo\n", "g/foo/t.", "aa foo\naa foo\nbb\ncc foo\ncc foo", 5},
		{"aa foo\nbb bar\ncc foo bar\ndd baz\nee foo\nff qux\n", "g/foo/.,+1j", "aa foo bb bar\ncc foo bar dd baz\nee foo ff qux", 3},
	} {
		e, _, _ := newTestEngine(t, c.text)
		if err := e.exExecute(c.cmd); err != nil {
			t.Errorf("%s: %v", c.cmd, err)
			continue
		}
		if got := bufText(e); got != c.want {
			t.Errorf("%s: buffer %q, want %q", c.cmd, got, c.want)
		}
		if e.cursor().Line != c.line {
			t.Errorf("%s: cursor line %d, want %d", c.cmd, e.cursor().Line, c.line)
		}
	}
}
