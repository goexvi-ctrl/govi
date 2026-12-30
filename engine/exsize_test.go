package engine

import (
	"strings"
	"testing"
)

// TestSetExSize: a batch session's options follow nvi's opts_init for the
// size the host found (D305): window is lines - 1 and scroll (lines - 1) / 2,
// each at least 1, and ex output is formatted for the columns.
func TestSetExSize(t *testing.T) {
	cases := []struct{ lines, cols, scroll, window int }{
		{24, 80, 11, 23},
		{10, 40, 4, 9},
		{3, 9, 1, 2},
		{2, 80, 1, 1},
		{1, 20, 1, 1},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, "abc\n")
		e.SetExSize(c.lines, c.cols)
		o := e.scr.opts
		if o.Int("lines") != c.lines || o.Int("columns") != c.cols ||
			o.Int("scroll") != c.scroll || o.Int("window") != c.window {
			t.Errorf("SetExSize(%d, %d): lines=%d columns=%d scroll=%d window=%d, want scroll=%d window=%d",
				c.lines, c.cols, o.Int("lines"), o.Int("columns"), o.Int("scroll"), o.Int("window"),
				c.scroll, c.window)
		}
		if got := e.exCols(); got != c.cols {
			t.Errorf("SetExSize(%d, %d): exCols = %d", c.lines, c.cols, got)
		}
	}
}

// newUnsizedEngine is an engine whose screen has not been started, as the
// editor is while EXINIT and -c run (termH stays 0 until the first Resize).
func newUnsizedEngine(t *testing.T) *Engine {
	t.Helper()
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	return e
}

// TestStartupSizeD356: before the screen exists, lines and columns are the
// terminal size (value and default), and scroll and window derive from lines,
// so EXINIT and -c see them (nvi opts_init). The screen is not started.
func TestStartupSizeD356(t *testing.T) {
	cases := []struct{ lines, cols, scroll, window int }{
		{24, 80, 11, 23},
		{10, 60, 4, 9},
		{1, 20, 1, 1},
	}
	for _, c := range cases {
		e := newUnsizedEngine(t)
		if e.termH != 0 {
			t.Fatal("new engine already has a screen")
		}
		e.SetStartupSize(c.lines, c.cols)
		if e.termH != 0 {
			t.Fatal("SetStartupSize started the screen")
		}
		o := e.scr.opts
		if o.Int("lines") != c.lines || o.Int("columns") != c.cols ||
			o.Int("scroll") != c.scroll || o.Int("window") != c.window {
			t.Errorf("SetStartupSize(%d, %d): lines=%d columns=%d scroll=%d window=%d, want scroll=%d window=%d",
				c.lines, c.cols, o.Int("lines"), o.Int("columns"), o.Int("scroll"), o.Int("window"),
				c.scroll, c.window)
		}
	}

	e := newUnsizedEngine(t)
	e.SetStartupSize(10, 60)
	if err := e.runStartupScript("EXINIT", "set columns? lines?"); err != nil {
		t.Fatal(err)
	}
	out := strings.Join(e.TakeStartupOutput(), "\n")
	if !strings.Contains(out, "columns=60") || !strings.Contains(out, "lines=10") {
		t.Fatalf("EXINIT output %q", out)
	}

	// -w after the size wins, and is a change from the lines-1 default.
	e = newUnsizedEngine(t)
	e.SetStartupSize(10, 60)
	e.SetStartupWindow(4)
	if e.IntOption("window") != 4 || e.IntOption("lines") != 10 || e.IntOption("scroll") != 4 {
		t.Fatalf("after -w: window %d lines %d scroll %d", e.IntOption("window"), e.IntOption("lines"), e.IntOption("scroll"))
	}
	if err := e.runStartupScript("EXINIT", "set"); err != nil {
		t.Fatal(err)
	}
	out = strings.Join(e.TakeStartupOutput(), "\n")
	if !strings.Contains(out, "window=4") {
		t.Fatalf("set output %q, want window=4 listed", out)
	}

	// -w before the size is not overwritten; the default is still lines-1.
	e = newUnsizedEngine(t)
	e.SetStartupWindow(4)
	e.SetStartupSize(10, 60)
	if e.IntOption("window") != 4 {
		t.Fatalf("window %d, want 4", e.IntOption("window"))
	}
	if err := e.runStartupScript("EXINIT", "set"); err != nil {
		t.Fatal(err)
	}
	out = strings.Join(e.TakeStartupOutput(), "\n")
	if !strings.Contains(out, "window=4") {
		t.Fatalf("set output %q, want window=4 listed", out)
	}

	// set window= during startup clamps to lines-1, not to the missing screen.
	e = newUnsizedEngine(t)
	e.SetStartupSize(10, 60)
	if err := e.runStartupScript("EXINIT", "set window=5"); err != nil {
		t.Fatal(err)
	}
	if e.IntOption("window") != 5 {
		t.Fatalf("window %d, want 5", e.IntOption("window"))
	}
	e = newUnsizedEngine(t)
	e.SetStartupSize(10, 60)
	if err := e.runStartupScript("EXINIT", "set window=100"); err != nil {
		t.Fatal(err)
	}
	if e.IntOption("window") != 9 {
		t.Fatalf("window %d, want 9", e.IntOption("window"))
	}
}

// TestStartupSetWidthD356: :set output of a startup file or -c is laid out for
// the terminal's width, not for 80 columns, and a :set columns before it does
// not count (nvi sp->cols).
func TestStartupSetWidthD356(t *testing.T) {
	const names = "set nu? ai? aw? ic? list? magic? warn? terse?"
	for _, c := range []struct{ cols, rows int }{{40, 4}, {80, 2}, {132, 1}} {
		for _, cmd := range []string{names, "set columns=70|" + names} {
			e := newUnsizedEngine(t)
			e.SetStartupSize(24, c.cols)
			e.SetStartupCols(c.cols)
			if err := e.runStartupScript("EXINIT", cmd); err != nil {
				t.Fatal(err)
			}
			out := e.TakeStartupOutput()
			if len(out) != c.rows {
				t.Errorf("%d columns, %q: %d rows %q, want %d", c.cols, cmd, len(out), out, c.rows)
			}
		}
	}
}
