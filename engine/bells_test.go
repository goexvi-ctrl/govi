package engine

import (
	"fmt"
	"strings"
	"testing"
)

// TestUnboundKeysNoBell: a key that is not a vi command says "X isn't a vi
// command" and rings no bell, the control keys included (D203; nvi vi/vi.c
// v_cmd, an M_ERR message). Checked against the nvi oracle.
func TestUnboundKeysNoBell(t *testing.T) {
	for _, c := range []struct {
		key  KeyEvent
		name string
	}{
		{KeyEvent{Rune: 'v'}, "v"},
		{KeyEvent{Rune: 'V'}, "V"},
		{KeyEvent{Rune: 'g'}, "g"},
		{KeyEvent{Rune: 'K'}, "K"},
		{KeyEvent{Rune: 'q'}, "q"},
		{KeyEvent{Rune: '='}, "="},
		{KeyEvent{Rune: '*'}, "*"},
		{KeyEvent{Rune: '\\'}, "\\"},
		{KeyEvent{Rune: 0x7f}, "^?"},
		{KeyEvent{Rune: 'o', Mods: ModCtrl}, "^O"},
		{KeyEvent{Rune: 'x', Mods: ModCtrl}, "^X"},
		{KeyEvent{Rune: 'k', Mods: ModCtrl}, "^K"},
		{KeyEvent{Rune: 0, Mods: ModCtrl}, "^@"},
		{KeyEvent{Rune: '_', Mods: ModCtrl}, "^_"},
	} {
		e, fe, _ := newTestEngine(t, "one two\nthree\n")
		e.Input(c.key)
		want := c.name + " isn't a vi command"
		if e.scr.msg != want || fe.bells != 0 {
			t.Errorf("%s: message %q, %d bells; want %q, no bell", c.name, e.scr.msg, fe.bells, want)
		}
	}
}

// TestBoundaryBells: the motions nvi fails at a boundary ring one bell and
// leave the cursor and the text alone (D203; nvi v_left / v_sol, v_right /
// v_eol, v_word.c, v_section.c, vs_sm_position, M_BERR). Checked against the
// nvi oracle, which also rings none for a bare ( at the start of the file.
func TestBoundaryBells(t *testing.T) {
	const text = "one two three\nfour five six\nseven eight\nnine ten\neleven twelve\nthirteen\n"
	for _, c := range []struct {
		keys  string
		bells int
		cur   Pos
	}{
		{"h", 1, Pos{1, 0}},
		{"3h", 1, Pos{1, 0}},
		{"\b", 1, Pos{1, 0}},
		{"X", 1, Pos{1, 0}},
		{"3X", 1, Pos{1, 0}},
		{"b", 1, Pos{1, 0}},
		{"3B", 1, Pos{1, 0}},
		{"[[", 1, Pos{1, 0}},
		{"3[[", 1, Pos{1, 0}},
		{"dh", 1, Pos{1, 0}},
		{"db", 1, Pos{1, 0}},
		{"$l", 1, Pos{1, 12}},
		{"$3l", 1, Pos{1, 12}},
		{"$ ", 1, Pos{1, 12}},
		{"$dl", 0, Pos{1, 11}},
		{"G$w", 1, Pos{6, 7}},
		{"G$3W", 1, Pos{6, 7}},
		{"G$e", 1, Pos{6, 7}},
		{"G$E", 1, Pos{6, 7}},
		{"G$dw", 0, Pos{6, 6}},
		{"G]]", 1, Pos{6, 0}},
		{"(", 0, Pos{1, 0}},
		{"3k", 1, Pos{1, 0}},
		{"w", 0, Pos{1, 4}},
	} {
		e, fe, _ := newTestEngine(t, text)
		before := bufText(e)
		drive(e, c.keys)
		if fe.bells != c.bells || e.scr.cursor != c.cur {
			t.Errorf("%q: %d bells, cursor %v; want %d, %v", c.keys, fe.bells, e.scr.cursor, c.bells, c.cur)
		}
		if c.bells > 0 && bufText(e) != before {
			t.Errorf("%q changed the text: %q", c.keys, bufText(e))
		}
	}

	// x and l on an empty line fail; s there works (nvi v_subst).
	for _, c := range []struct {
		keys  string
		bells int
	}{{"x", 1}, {"l", 1}, {"dl", 1}, {"cl", 1}, {"s", 0}} {
		e, fe, _ := newTestEngine(t, "\nab\n")
		drive(e, c.keys)
		if fe.bells != c.bells {
			t.Errorf("empty line %q: %d bells, want %d", c.keys, fe.bells, c.bells)
		}
		if c.bells > 0 && (e.scr.mode != ModeCommand || e.scr.dirty()) {
			t.Errorf("empty line %q: mode %v, dirty %v", c.keys, e.scr.mode, e.scr.dirty())
		}
	}
}

// TestHLCountPastScreen: a count to H or L that runs past the screen, or
// past the end of the file on it, fails with the bell and no movement; an
// operator with it does nothing (D203 / D070 family; nvi vs_sm_position).
func TestHLCountPastScreen(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&b, "line %d text\n", i)
	}
	for _, c := range []struct {
		keys  string
		bells int
		line  int64
		lines int64
	}{
		{"10H", 1, 1, 30},
		{"9H", 0, 9, 30},
		{"10L", 1, 1, 30},
		{"9L", 0, 1, 30},
		{"Gd10H", 1, 30, 30},
		{"Gd9H", 0, 29, 29},
		{"d10L", 1, 1, 30},
	} {
		e, fe, _ := newTestEngine(t, b.String())
		e.Resize(9, 40) // the 10-row terminal of the oracle runs
		drive(e, c.keys)
		if fe.bells != c.bells || e.scr.cursor.Line != c.line || e.scr.lineCount() != c.lines {
			t.Errorf("%q: %d bells, line %d of %d; want %d, line %d of %d", c.keys,
				fe.bells, e.scr.cursor.Line, e.scr.lineCount(), c.bells, c.line, c.lines)
		}
	}
	// A short file: H and L may not count past its last line.
	e, fe, _ := newTestEngine(t, "a\nb\nc\n")
	drive(e, "4H")
	drive(e, "4L")
	if fe.bells != 2 || e.scr.cursor.Line != 1 {
		t.Errorf("4H 4L on 3 lines: %d bells, line %d", fe.bells, e.scr.cursor.Line)
	}
}

// TestUnknownSecondKeyNoBell: Z or z with a key that is no type, and @ with
// a buffer that cannot run, ring no bell; nvi reports them in a message
// (D203; the message texts are D036, D133 and D202). The command still
// fails.
func TestUnknownSecondKeyNoBell(t *testing.T) {
	for _, keys := range []string{"Zx", "ZQ", "zx", "z=", "3zx", "@b", "@@", "@!"} {
		e, fe, _ := newTestEngine(t, "one\ntwo\n")
		drive(e, keys)
		if fe.bells != 0 {
			t.Errorf("%q: %d bells, want none", keys, fe.bells)
		}
	}
}
