package engine

import "testing"

// Counted inserts repeat the keys typed, as nvi does (v_txt.c K_ESCAPE with
// rcount replays the recorded input, TXT_REPLAY). The expected results are
// nvi's (goterm comparisons on the insmap fixture F).

// TestCountedInsertMultiLine: a count repeats the whole typed text, <CR>s
// included, and o/O open a line for each repetition even with no text
// (D044).
func TestCountedInsertMultiLine(t *testing.T) {
	const rest = "\tindented line\n  two spaces\nlast"
	runEraseCases(t, []eraseCase{
		{"2oab\rcd\x1b", "alpha beta gamma\nab\ncd\nab\ncd\n" + rest, 5, 1, 0},
		{"2ia\rb\x1b", "a\nba\nbalpha beta gamma\n" + rest, 3, 0, 0},
		{"2Aa\rb\x1b", "alpha beta gammaa\nba\nb\n" + rest, 3, 0, 0},
		{"3o\x1b", "alpha beta gamma\n\n\n\n" + rest, 4, 0, 0},
		{"3O\x1b", "\n\n\nalpha beta gamma\n" + rest, 3, 0, 0},
		{"3Oab\rcd\x1b", "ab\ncd\nab\ncd\nab\ncd\nalpha beta gamma\n" + rest, 6, 1, 0},
		{"2Rab\rc\x1b", "ab\ncab\ncha beta gamma\n" + rest, 3, 0, 0},
		{"3o\x1bj.", "alpha beta gamma\n\n\n\n\tindented line\n\n\n\n  two spaces\nlast", 8, 0, 0},
		{"2oab\rcd\x1bj.", "alpha beta gamma\nab\ncd\nab\ncd\n\tindented line\nab\ncd\nab\ncd\n  two spaces\nlast", 10, 1, 0},
		// With autoindent each repetition's new line is autoindented, and
		// lines left holding only their autoindent are emptied.
		{":set ai\rj3o\x1b", "alpha beta gamma\n\tindented line\n\n\n\n  two spaces\nlast", 5, 0, 0},
		{":set ai\rj3o\x1bj.", "alpha beta gamma\n\tindented line\n\n\n\n  two spaces\n\n\n\nlast", 9, 0, 0},
		{":set ai\rj2Afoo\rbar\x1b", "alpha beta gamma\n\tindented linefoo\n\tbarfoo\n\tbar\n  two spaces\nlast", 4, 3, 0},
		{":set ai\rj2o\tx\ry\x1b", "alpha beta gamma\n\tindented line\n\t\tx\n\t\ty\n\t\t\tx\n\t\t\ty\n  two spaces\nlast", 6, 3, 0},
		// ^T and ^D act again in each repetition.
		{":set ai sw=4\rj3A\r\x14x\x1b", "alpha beta gamma\n\tindented line\n\t    x\n\t\tx\n\t\t    x\n  two spaces\nlast", 5, 6, 0},
		{":set ai sw=4\rj3o\x04x\x1b", "alpha beta gamma\n\tindented line\n    x\nx\nx\n  two spaces\nlast", 5, 0, 0},
		// wraplen breaks each repetition.
		{":set wraplen=20\r3ia b c d e f\x1b", "a b c d e fa b c d e\nfa b c d e falpha beta gamma\n" + rest, 2, 11, 0},
		// An abbreviation expanded while typing is repeated expanded; one
		// ended by the <Esc> of a counted insert is not expanded at all.
		{":ab foo foobar\r3ifoo \x1b", "foobar foobar foobar alpha beta gamma\n" + rest, 1, 20, 0},
		{":ab foo foobar\r3ifoo\x1b", "foofoofooalpha beta gamma\n" + rest, 1, 8, 0},
		// Unchanged cases.
		{":set ai\rj3ofoo\x1b", "alpha beta gamma\n\tindented line\n\tfoo\n\tfoo\n\tfoo\n  two spaces\nlast", 5, 3, 0},
		{"3Rab\x1b", "abababpha beta gamma\n" + rest, 1, 5, 0},
		{"3sxy\x1b", "xyha beta gamma\n" + rest, 1, 1, 0},
		{"3i\x16\x01x\x1b", "\x01x\x01x\x01xalpha beta gamma\n" + rest, 1, 5, 0},
		{"3i\x1841\x1b", "AAAalpha beta gamma\n" + rest, 1, 2, 0},
	})
}

// TestCountedInsertErase: erase keys typed in a counted insert act again in
// each repetition, so the count repeats the text as it stands after the
// editing (D043).
func TestCountedInsertErase(t *testing.T) {
	const rest = "\tindented line\n  two spaces\nlast"
	runEraseCases(t, []eraseCase{
		{"3ix\by\x1b", "yyyalpha beta gamma\n" + rest, 1, 2, 0},
		{"3iabc\b\x1b", "abababalpha beta gamma\n" + rest, 1, 5, 0},
		// The repeated <BS> erases the y typed by the pass before it.
		{"3i\by\x1b", "yalpha beta gamma\n" + rest, 1, 0, 1},
		{"3Afoo bar\x17x\x1b", "alpha beta gammafoo xfoo xfoo x\n" + rest, 1, 30, 0},
		{"3Afoo\x15x\x1b", "alpha beta gammax\n" + rest, 1, 16, 0},
		{"3A\b\bx\x1b", "alpha beta gammax\n" + rest, 1, 16, 2},
		{"3ab\rc\b\b\x1b", "abbblpha beta gamma\n" + rest, 1, 3, 0},
		{"3Ax\r\by\x1b", "alpha beta gammaxyxyxy\n" + rest, 1, 21, 0},
		{"3ofoo\x15x\x1b", "alpha beta gamma\nx\nx\nx\n" + rest, 4, 0, 0},
		{":set ai\rj3ofoo\x15\x15x\x1b", "alpha beta gamma\n\tindented line\nx\n  two spaces\nlast", 3, 0, 0},
		{"3Rx\b\by\x1b", "ylpha beta gamma\n" + rest, 1, 0, 1},
		{"3R\bx\x1b", "xlpha beta gamma\n" + rest, 1, 0, 1},
		// Counted R: text typed and then erased is gone, so 3Rxy<BS> is
		// 3Rx (decided 2026-12-07; nvi keeps the erased y, an nvi bug).
		{"3Rxy\b\x1b", "xxxlpha beta gamma\n" + rest, 1, 2, 0},
		{"2Rxy\b\x1b", "xxlpha beta gamma\n" + rest, 1, 1, 0},
		{"3Rxyz\b\b\x1b", "xxxlpha beta gamma\n" + rest, 1, 2, 0},
		{"3ix\by\x1bj.", "yyyalpha beta gamma\nyyy\tindented line\n  two spaces\nlast", 2, 2, 0},
	})
}

// TestInsertInterrupt: ^C ends the insert like <Esc> but without the count
// repeat, and reports "Interrupted" (nvi v_txt.c E_INTERRUPT: goto
// k_escape) (D222).
func TestInsertInterrupt(t *testing.T) {
	const rest = "\tindented line\n  two spaces\nlast"
	runEraseCases(t, []eraseCase{
		{"ifoo\x03x", "foalpha beta gamma\n" + rest, 1, 2, 0},
		{"Rfoo\x03x", "foha beta gamma\n" + rest, 1, 2, 0},
		{"ofoo\x03x", "alpha beta gamma\nfo\n" + rest, 2, 1, 0},
		{"3ifoo\x03x", "foalpha beta gamma\n" + rest, 1, 2, 0},
		{"3ofoo\x03", "alpha beta gamma\nfoo\n" + rest, 2, 2, 0},
		// '.' of an insert ended by ^C inserts the text once, count or not.
		{"3ifoo\x03.", "fofoooalpha beta gamma\n" + rest, 1, 4, 0},
		{"3ifoo\x033.", "fofoooalpha beta gamma\n" + rest, 1, 4, 0},
		{"ifoo\x03j.", "fooalpha beta gamma\nfoo\tindented line\n  two spaces\nlast", 2, 2, 0},
		{"cwfoo\x03w.", "foo foo gamma\n" + rest, 1, 6, 0},
		{"Rfoo\b\b\x03", "flpha beta gamma\n" + rest, 1, 0, 0},
		{":set ai\rjo\x03", "alpha beta gamma\n\tindented line\n\n  two spaces\nlast", 3, 0, 0},
		{"i\x03", "alpha beta gamma\n" + rest, 1, 0, 0},
	})
	for _, keys := range []string{"ifoo\x03", "3ofoo\x03", "i\x03"} {
		e, _, _ := newTestEngine(t, insmapF)
		driveCtl(e, keys)
		if e.scr.mode != ModeCommand || e.scr.msg != "Interrupted" {
			t.Errorf("keys %q: mode %v msg %q, want command mode and \"Interrupted\"", keys, e.scr.mode, e.scr.msg)
		}
	}
	// The GUI hosts send ^C as the bare control rune 3.
	e, _, _ := newTestEngine(t, insmapF)
	driveCtl(e, "ifoo")
	e.Input(KeyEvent{Rune: 3})
	driveCtl(e, "x")
	if got := bufText(e); got != "foalpha beta gamma\n"+rest {
		t.Errorf("GUI ^C: got %q", got)
	}
}

// TestCountedInsertArrow: an arrow key applies the count of the insert so
// far, as nvi's <Esc><motion>a does, and the insert goes on without it.
func TestCountedInsertArrow(t *testing.T) {
	e, _, _ := newTestEngine(t, insmapF)
	driveCtl(e, "3ifoo")
	e.Input(KeyEvent{Key: KeyLeft})
	driveCtl(e, "bar\x1b")
	const want = "foofoofobaroalpha beta gamma\n\tindented line\n  two spaces\nlast"
	if got, cur := bufText(e), e.scr.cursor; got != want || cur != (Pos{Line: 1, Col: 10}) {
		t.Errorf("3ifoo<Left>bar<Esc>: got %q cursor %v, want %q (1,10)", got, cur, want)
	}
}

// TestHugeInsertCount covers a counted insert whose count is too large to
// carry out: govi used to panic allocating the repeated text ("makeslice:
// len out of range"). The text goes in once and an error is shown; a large
// but reasonable count still repeats. A count too large to hold at all is
// refused before the insert starts (D030, TestViCountOverflow).
func TestHugeInsertCount(t *testing.T) {
	for _, keys := range []string{
		"9223372036854775807ix\x1b",
		"9223372036854775807ax\x1b",
		"9223372036854775807oab\x1b",
	} {
		e, _, _ := newTestEngine(t, "abc")
		driveTerm(e, keys)
		got := bufText(e)
		if got != "xabc" && got != "axbc" && got != "abc\nab" {
			t.Errorf("keys %q: got %q, want the text inserted once", keys, got)
		}
		if e.scr.msgKind != MsgError {
			t.Errorf("keys %q: no error message (msg %q)", keys, e.scr.msg)
		}
	}
	e, _, _ := newTestEngine(t, "abc")
	driveTerm(e, "1000ix\x1b")
	if got := bufText(e); len(got) != 1003 {
		t.Errorf("1000ix: got %d bytes, want 1003", len(got))
	}
}
