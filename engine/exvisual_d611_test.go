package engine

import (
	"fmt"
	"strings"
	"testing"
)

// D611: the position, window size and flags of ex mode's :visual. The window
// sizes are those of vi's own z in nvi (50z5-), since the keys nvi types for
// "50vi -5" leave the 5 as the next command's count.
func TestExVisualPosition(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 100; i++ {
		fmt.Fprintf(&b, "  line %d\n", i)
	}
	text := b.String()
	for _, c := range []struct {
		cmd          string
		line         int64
		top, bot     int64
		number, list bool
	}{
		{"50vi -", 50, 28, 50, false, false},
		{"50vi +", 50, 50, 72, false, false},
		{"50vi ^", 28, 6, 28, false, false},
		{"50vi -5", 50, 46, 50, false, false},
		{"50vi - 5", 50, 46, 50, false, false},
		{"50vi .5", 50, 48, 52, false, false},
		{"50vi +5", 50, 50, 54, false, false},
		{"50vi -#", 50, 28, 50, true, false},
		{"50vi -l", 50, 28, 50, false, true},
		{"50vi -#l", 50, 28, 50, false, false},
	} {
		e, _, _ := newTestEngine(t, text)
		e.Resize(23, 80)
		drive(e, "3GQ")
		e.ExFeedLine(c.cmd)
		// The terminal host tells its size again when it leaves ex mode.
		e.Resize(23, 80)
		if e.ExActive() || e.scr.cursor != (Pos{Line: c.line, Col: 2}) {
			t.Errorf("%s: cursor %+v (ex %v), want line %d column 2", c.cmd, e.scr.cursor, e.ExActive(), c.line)
		}
		if n, l := e.scr.opts.b["number"], e.scr.opts.b["list"]; n != c.number || l != c.list {
			t.Errorf("%s: number %v list %v, want %v %v", c.cmd, n, l, c.number, c.list)
		}
		drive(e, "H")
		top := e.scr.cursor.Line
		drive(e, "L")
		if bot := e.scr.cursor.Line; top != c.top || bot != c.bot {
			t.Errorf("%s: screen %d-%d, want %d-%d", c.cmd, top, bot, c.top, c.bot)
		}
		// Back through ex mode the window is whole again.
		drive(e, "Q")
		e.ExFeedLine("50vi")
		drive(e, "H")
		top = e.scr.cursor.Line
		drive(e, "L")
		if n := e.scr.cursor.Line - top + 1; n != 23 {
			t.Errorf("%s, Q, 50vi: %d lines on the screen, want 23", c.cmd, n)
		}
	}
	for cmd, want := range map[string]string{
		"50vi =":  "Usage: [line] vi[sual] [-|.|+|^] [window_size] [flags]",
		"50vi -x": "Usage: [line] vi[sual] [-|.|+|^] [window_size] [flags]",
		"50vi -0": "Count may not be zero",
	} {
		e, _, _ := newTestEngine(t, text)
		drive(e, "3GQ")
		if got := strings.Join(e.ExFeedLine(cmd), "\n"); !e.ExActive() || !strings.Contains(got, want) {
			t.Errorf("%s: ex %v, output %q, want %q", cmd, e.ExActive(), got, want)
		}
	}
}

// A size the screen already has leaves the window of a z command alone; a new
// size, or :set lines, gives the whole window back.
func TestResizeKeepsSmallWindow(t *testing.T) {
	text := strings.Repeat("a\n", 100)
	bottom := func(e *Engine) int64 { drive(e, "HmaL"); return e.scr.cursor.Line }
	e, _, _ := newTestEngine(t, text)
	e.Resize(23, 80)
	drive(e, "50z5+")
	e.Resize(23, 80)
	if n := bottom(e); n != 54 {
		t.Errorf("same size: L at %d, want 54", n)
	}
	e.Resize(20, 80)
	if n := bottom(e); n < 60 {
		t.Errorf("new size: L at %d, want the whole window", n)
	}

	// The same with a split.
	e, _, _ = newTestEngine(t, text)
	e.Resize(43, 80)
	drive(e, ":E\r50z5+")
	if len(e.screens) != 2 {
		t.Fatalf("%d screens, want 2", len(e.screens))
	}
	e.Resize(43, 80)
	if n := bottom(e); n != 54 {
		t.Errorf("split, same size: L at %d, want 54", n)
	}
	e.Resize(39, 80)
	if n := bottom(e); n < 60 {
		t.Errorf("split, new size: L at %d, want the whole window", n)
	}
}
