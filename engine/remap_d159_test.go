package engine

import (
	"path/filepath"
	"testing"
	"time"
)

// TestRemap is D159: with the remap option (on by default) the keys of a
// map's rhs are mapped again as they are read (nvi common/key.c
// v_event_get), in the mode they are read in, except the first keys of an
// rhs that begins with its own lhs (CH_NOMAP). Results are the nvi
// oracle's (goterm). The fixture is mapFixture.
func TestRemap(t *testing.T) {
	cases := []struct {
		name  string
		cmds  []string
		keys  string
		lines []string // the first lines of the buffer
		mode  Mode
	}{
		{"chain", []string{"map X Y", "map Y dd"}, "X", []string{"\tindented line"}, ModeCommand},
		{"chain of three", []string{"map a b", "map b c", "map c x"}, "a", []string{"lpha beta gamma"}, ModeCommand},
		{"map X xX", []string{"map X xX"}, "X", []string{""}, ModeCommand},
		{"map x xx", []string{"map x xx"}, "x", []string{""}, ModeCommand},
		{"count", []string{"map X Y", "map Y x"}, "3X", []string{"ha beta gamma"}, ModeCommand},
		{"operator motion", []string{"map X Y", "map Y w"}, "dX", []string{"beta gamma"}, ModeCommand},
		{"count operator", []string{"map X Y", "map Y dw"}, "2X", []string{"gamma"}, ModeCommand},
		// nvi's . does not repeat a command run from a map.
		{"dot", []string{"map X Y", "map Y x"}, "X..", []string{"lpha beta gamma"}, ModeCommand},
		{"undo", []string{"map X Y", "map Y xx"}, "Xu", []string{"alpha beta gamma"}, ModeCommand},
		{"input map", []string{"map! X Y", "map! Y z"}, "AX\x1b", []string{"alpha beta gammaz"}, ModeCommand},
		{"input then command", []string{"map Q ix\x16\x1bY", "map Y dd"}, "jQ", []string{"alpha beta gamma", "  two spaces"}, ModeCommand},
		{"f character unmapped", []string{"map X fY", "map Y dd", "s/beta/Yeta/"}, "0X", []string{"alpha Yeta gamma"}, ModeCommand},
		{"map n nz.", []string{"map n nz."}, "/indented\rggn", []string{"alpha beta gamma", "\tindented line"}, ModeCommand},
		{"rhs repeats lhs", []string{"map! { {\x16\rx"}, "A{\x1b", []string{"alpha beta gamma{", "x", "\tindented line"}, ModeCommand},
		// "ab" is not mapped again: a appends, and b and x are text.
		{"longer lhs repeated", []string{"map ab abx", "map x dd"}, "jab", []string{"alpha beta gamma", "\tbxindented line"}, ModeInsert},
		{"abbreviation", []string{"ab foo X", "map! X Y", "map! Y Z"}, "ofoo \x1b", []string{"alpha beta gamma", "Z "}, ModeCommand},
		{"noremap", []string{"set noremap", "map X Y", "map Y dd"}, "X", []string{"alpha beta gamma"}, ModeCommand},
		{"noremap rhs repeats lhs", []string{"set noremap", "map x xx"}, "x", []string{"pha beta gamma"}, ModeCommand},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, mapFixture)
		for _, cmd := range c.cmds {
			if err := e.exExecute(cmd); err != nil {
				t.Fatalf("%s: %q: %v", c.name, cmd, err)
			}
		}
		drive(e, c.keys)
		for i, want := range c.lines {
			if got := bufLine(e, int64(i+1)); got != want {
				t.Errorf("%s: line %d %q, want %q", c.name, i+1, got, want)
			}
		}
		if e.scr.mode != c.mode {
			t.Errorf("%s: mode %v, want %v", c.name, e.scr.mode, c.mode)
		}
	}

	// An @ buffer's keys are mapped, and the map's rhs again.
	e, _, _ := newTestEngine(t, mapFixture)
	for _, cmd := range []string{"map X Y", "map Y dd", "s/.*/X/"} {
		if err := e.exExecute(cmd); err != nil {
			t.Fatal(err)
		}
	}
	drive(e, "\"ayyj@a")
	if got := bufText(e); got != "X\n  two spaces\nlast" {
		t.Errorf("@a: buffer %q", got)
	}
}

// TestRemapKeepsMapRules: what D254, D508, D509 and D510 made of a map's
// keys holds for the keys of a map reached through another: a failed
// command discards the rest with one bell, a file switch places the screen
// before the motions after it, and ^^ from the rhs edits the alternate
// file.
func TestRemapKeepsMapRules(t *testing.T) {
	e, fe, _ := newTestEngine(t, prefixedLines("a", 6))
	for _, cmd := range []string{"map Q W", "map W kkx"} {
		if err := e.exExecute(cmd); err != nil {
			t.Fatal(err)
		}
	}
	fe.bells = 0
	drive(e, "Q")
	if fe.bells != 1 || bufLine(e, 1) != "a1" {
		t.Errorf("failed k: %d bells, line 1 %q; want 1 bell, a1", fe.bells, bufLine(e, 1))
	}

	e = mapPlaceFixture(t, "a.txt")
	for _, cmd := range []string{"map Q W", "map W :e b.txt\x16\rjj"} {
		if err := e.exExecute(cmd); err != nil {
			t.Fatal(err)
		}
	}
	drive(e, "Q")
	if s := e.scr; filepath.Base(s.name) != "b.txt" || s.top != 1 || s.cursor.Line != 3 {
		t.Errorf("e jj: in %s top %d line %d; want b.txt top 1 line 3", filepath.Base(s.name), s.top, s.cursor.Line)
	}

	e = mapCtlFixture(t)
	typeColon(e, "e b.txt")
	typeColon(e, "e #")
	typeColon(e, "map Q W")
	typeColon(e, "map W \x16\x1e")
	drive(e, "Q")
	if filepath.Base(e.scr.name) != "b.txt" {
		t.Errorf("^^: in %s; want b.txt", filepath.Base(e.scr.name))
	}
}

// TestRemapInterrupt: a map that keeps expanding runs until it is
// interrupted, as in nvi, which has no limit and checks for an interrupt
// as it expands (common/key.c). nvi's message is "Interrupted", or
// "Interrupted: mapped keys discarded" when mapped keys were still queued
// (vi/vi.c gc_err_noflush); the terminal's ^C key that follows keeps it.
// A map that keeps adding count digits ends as an interrupt too, with no
// "Number larger" message (vi/vi.c v_count). Checked against the nvi
// oracle with goterm.
func TestRemapInterrupt(t *testing.T) {
	// The interrupt is already set when the expansion starts.
	e, fe, _ := newTestEngine(t, mapFixture)
	for _, cmd := range []string{"map X Y", "map Y X"} {
		if err := e.exExecute(cmd); err != nil {
			t.Fatal(err)
		}
	}
	e.Interrupt()
	drive(e, "X")
	if e.scr.msg != "Interrupted" || bufLine(e, 1) != "alpha beta gamma" {
		t.Errorf("X<->Y: msg %q line 1 %q", e.scr.msg, bufLine(e, 1))
	}
	ctrl(e, 'c')
	if e.scr.msg != "Interrupted" || fe.bells != 1 {
		t.Errorf("X<->Y, the ^C key: msg %q, %d bells", e.scr.msg, fe.bells)
	}
	drive(e, "jx")
	if bufLine(e, 2) != "indented line" {
		t.Errorf("after the loop: line 2 %q", bufLine(e, 2))
	}

	// Text input: the rest of the expansion is mapped keys.
	e, _, _ = newTestEngine(t, mapFixture)
	if err := e.exExecute("map! a aaaa"); err != nil {
		t.Fatal(err)
	}
	drive(e, "A")
	e.Interrupt()
	drive(e, "a")
	const discarded = "Interrupted: mapped keys discarded"
	if e.scr.msg != discarded || bufLine(e, 1) != "alpha beta gammaa" {
		t.Errorf("map! a aaaa: msg %q line 1 %q", e.scr.msg, bufLine(e, 1))
	}
	ctrl(e, 'c')
	if e.scr.msg != discarded || e.scr.mode != ModeCommand {
		t.Errorf("map! a aaaa, the ^C key: msg %q mode %v", e.scr.msg, e.scr.mode)
	}
	// A later ^C is a plain one.
	drive(e, "l")
	ctrl(e, 'c')
	if e.scr.msg != "Interrupted" {
		t.Errorf("a later ^C: msg %q", e.scr.msg)
	}

	// Count digits from a map: the ^C ends the count as an interrupt.
	e, fe, _ = newTestEngine(t, mapFixture)
	if err := e.exExecute("map x 2x"); err != nil {
		t.Fatal(err)
	}
	e.Interrupt()
	drive(e, "x")
	fe.bells = 0
	ctrl(e, 'c')
	if e.scr.msg != "Interrupted" || fe.bells != 1 || bufLine(e, 1) != "alpha beta gamma" {
		t.Errorf("map x 2x: msg %q, %d bells, line 1 %q", e.scr.msg, fe.bells, bufLine(e, 1))
	}
	// So does a typed count too large.
	e, _, _ = newTestEngine(t, mapFixture)
	drive(e, "99999999999999999999999")
	ctrl(e, 'c')
	if e.scr.msg != "Interrupted" {
		t.Errorf("typed count: msg %q", e.scr.msg)
	}
}

// TestRemapLoopStops: an endless map stops when the interrupt comes while
// it runs, as the terminal front end delivers a ^C out of band.
func TestRemapLoopStops(t *testing.T) {
	for _, c := range []struct{ name, keys string }{
		{"X<->Y", "X"},
		{"text input", "Aa"},
		{"count", "x"},
	} {
		e, _, _ := newTestEngine(t, mapFixture)
		for _, cmd := range []string{"map X Y", "map Y X", "map! a aaaa", "map x 2x"} {
			if err := e.exExecute(cmd); err != nil {
				t.Fatal(err)
			}
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			drive(e, c.keys)
		}()
		time.Sleep(50 * time.Millisecond)
		e.Interrupt()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: the map did not stop", c.name)
		}
	}
}
