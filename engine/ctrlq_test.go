package engine

import "testing"

// TestCtrlQLiteralNext covers D366 (and the ^Q half of D222): with the tty's
// flow control off, which govi's raw mode always is, ^Q is nvi's
// literal-next character like ^V (common/key.c keylist), in text input, on
// the colon line, and for the character a vi command reads (r, f, "x). ^S
// is still inserted. The ex a/i/c text is read from the tty in nvi, where
// only ^V quotes: ^Q goes in as itself. Expected results are nvi's, from
// the goterm probe with stty -ixon.
func TestCtrlQLiteralNext(t *testing.T) {
	runInskeyCases(t, []inskeyCase{
		{"^S inserted, ^Q quotes c", "F\n", "ia\x13b\x11c\x1b", "a\x13bcF"},
		{"^Q <Esc>", "F\n", "ia\x11\x1bb\x1b", "a\x1bbF"},
		{"^V ^Q", "F\n", "A\x16\x11x\x1b", "F\x11x"},
		{"^Q ^Q", "F\n", "A\x11\x11x\x1b", "F\x11x"},
		{"R ^Q ^A", "Fgh\n", "R\x11\x01\x1b", "\x01gh"},
		{"r ^Q <Esc>", "Fgh\n", "r\x11\x1b", "\x1bgh"},
		{"command-mode ^Q x", "Fgh\n", "\x11x", "gh"},
		{"colon ^Q |", "F\n", ":s/F/a\x11|b/\r", "a|b"},
		{"ex a ^Q literal", "Fgh\n", ":a\rx\x11\x1by\r.\r", "Fgh\nx\x11\x1by"},
	})

	// A pending ^Q shows the '^' a pending ^V shows.
	e, _, _ := newTestEngine(t, "F\n")
	driveTerm(e, "A\x11")
	if got := string(e.scr.lineView(1)); got != "F^" {
		t.Errorf("pending ^Q: line %q, want %q", got, "F^")
	}

	// A GUI host's raw ^Q rune quotes as well.
	e, _, _ = newTestEngine(t, "F\n")
	driveTerm(e, "A")
	e.Input(KeyEvent{Rune: 0x11})
	e.Input(KeyEvent{Key: KeyEscape})
	driveTerm(e, "\x1b")
	if got := bufText(e); got != "F\x1b" {
		t.Errorf("raw ^Q rune: %q, want %q", got, "F\x1b")
	}

	// f^Qx looks for an x (none: the command fails), not for a ^Q.
	e, fe, _ := newTestEngine(t, "F\x11gh\n")
	driveTerm(e, "f\x11x")
	curAt(t, e, 1, 0, "f^Qx")
	if fe.bells != 1 {
		t.Errorf("f^Qx: bells %d, want 1", fe.bells)
	}

	// "^Qa names buffer a.
	e, _, _ = newTestEngine(t, "Fgh\n")
	driveTerm(e, "\"\x11ax")
	if got := bufText(e); got != "gh" {
		t.Errorf("\"^Qax: %q, want %q", got, "gh")
	}
	if got := e.scr.regs.Get('a'); len(got.Lines) != 1 || string(got.Lines[0].Unpack()) != "F" {
		t.Errorf("\"^Qax: buffer a %q, want [F]", got.Lines)
	}

	// On the colon line ^Q<Esc> enters an <Esc> and leaves the line open.
	e, _, _ = newTestEngine(t, "F\n")
	driveTerm(e, ":\x11\x1b")
	if e.scr.mode != ModeExColon || string(e.scr.colon) != "\x1b" {
		t.Errorf(":^Q<Esc>: mode %v colon %q, want the line open with ^[", e.scr.mode, string(e.scr.colon))
	}
}
