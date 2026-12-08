package engine

import "testing"

// ctrlEv is a control key as the terminal host delivers it: the letter
// with the Ctrl modifier (frontend/tcell translateKey).
func ctrlEv(r rune) KeyEvent { return KeyEvent{Rune: r, Mods: ModCtrl} }

func inputEvents(e *Engine, evs ...KeyEvent) {
	for _, ev := range evs {
		e.Input(ev)
	}
}

func key(r rune) KeyEvent { return KeyEvent{Rune: r} }

// TestFindControlChar: the character of f F t T is read as typed, a
// control character too, so f^A finds a ^A and not an "a"; ^V before it is
// skipped (a second ^V too) and <escape> after it still cancels; ^@ is the
// character NUL (D316; nvi vi/vi.c v_cmd KEY, v_key). Checked against the
// nvi oracle.
func TestFindControlChar(t *testing.T) {
	const text = "one a\x01two\x02 x\x00y end\n"
	for _, c := range []struct {
		name  string
		evs   []KeyEvent
		col   int
		bells int
	}{
		{"f^A", []KeyEvent{key('f'), ctrlEv('a')}, 5, 0},
		{"f^A raw", []KeyEvent{key('f'), key(0x01)}, 5, 0},
		{"t^A", []KeyEvent{key('t'), ctrlEv('a')}, 4, 0},
		{"$F^A", []KeyEvent{key('$'), key('F'), ctrlEv('a')}, 5, 0},
		{"$T^A", []KeyEvent{key('$'), key('T'), ctrlEv('a')}, 6, 0},
		{"f^B", []KeyEvent{key('f'), ctrlEv('b')}, 9, 0},
		{"f^V^A", []KeyEvent{key('f'), ctrlEv('v'), ctrlEv('a')}, 5, 0},
		{"f^V^V^A", []KeyEvent{key('f'), ctrlEv('v'), ctrlEv('v'), ctrlEv('a')}, 5, 0},
		{"f^V<Esc>", []KeyEvent{key('f'), ctrlEv('v'), {Key: KeyEscape}}, 0, 0},
		{"f^@", []KeyEvent{key('f'), ctrlEv('@')}, 12, 0},
		{"f^@ raw", []KeyEvent{key('f'), {Rune: 0, Mods: ModCtrl}}, 12, 0},
		{"f^C quoted", []KeyEvent{key('f'), ctrlEv('v'), ctrlEv('c')}, 0, 1},
		{"f^Hnone", []KeyEvent{key('f'), {Key: KeyBackspace}}, 0, 1},
		{"f^A;", []KeyEvent{key('f'), ctrlEv('a'), key('0'), key(';')}, 5, 0},
	} {
		e, fe, _ := newTestEngine(t, text)
		inputEvents(e, c.evs...)
		if e.scr.cursor.Col != c.col || fe.bells != c.bells {
			t.Errorf("%s: col %d, %d bells; want col %d, %d bells", c.name, e.scr.cursor.Col, fe.bells, c.col, c.bells)
		}
	}

	// df^A deletes through the ^A.
	e, _, _ := newTestEngine(t, text)
	inputEvents(e, key('d'), key('f'), ctrlEv('a'))
	if got := bufText(e); got != "two\x02 x\x00y end" {
		t.Errorf("df^A: %q", got)
	}

	// m^A names its own mark, not a.
	e, fe, _ := newTestEngine(t, text)
	inputEvents(e, key('w'), key('m'), ctrlEv('a'), key('$'), key('`'), key('a'))
	if fe.bells != 1 || e.scr.cursor.Col != 17 {
		t.Errorf("m^A `a: col %d, %d bells; want 17, 1 bell", e.scr.cursor.Col, fe.bells)
	}
	inputEvents(e, key('`'), ctrlEv('a'))
	if e.scr.cursor.Col != 4 {
		t.Errorf("m^A `^A: col %d, want 4", e.scr.cursor.Col)
	}

	// An unquoted ^C ends the command.
	e, _, _ = newTestEngine(t, text)
	inputEvents(e, key('f'), ctrlEv('c'))
	if e.scr.msg != "Interrupted" || e.vi.pending != 0 || e.scr.cursor.Col != 0 {
		t.Errorf("f^C: message %q, pending %q, col %d", e.scr.msg, e.vi.pending, e.scr.cursor.Col)
	}
}

// TestBracketUsageNoBell: [ or ] followed by any key but itself fails with
// "Usage: [[" or "Usage: ]]" and no bell (D316; nvi vi/vi.c v_cmd, the '['
// ']' 'Z' special case, v_emsg VIM_USAGE). #x has its usage and no bell
// too (D199).
func TestBracketUsageNoBell(t *testing.T) {
	for _, c := range []struct{ keys, msg string }{
		{"[x", "Usage: [["},
		{"]x", "Usage: ]]"},
		{"3]x", "Usage: ]]"},
		{"[]", "Usage: [["},
		{"][", "Usage: ]]"},
		{"d[x", "Usage: [buffer][count]d[count]motion"},
		{"#x", "Usage: [count]# +|-|#"},
	} {
		e, fe, _ := newTestEngine(t, "one\ntwo 12\n")
		drive(e, c.keys)
		if e.scr.msg != c.msg || fe.bells != 0 {
			t.Errorf("%q: message %q, %d bells; want %q, no bell", c.keys, e.scr.msg, fe.bells, c.msg)
		}
		// The count went with the failed command.
		drive(e, "x")
		if got := bufText(e); got != "ne\ntwo 12" {
			t.Errorf("%q then x: %q", c.keys, got)
		}
	}
}

// TestUndoEmptyInput: a text input that changed nothing is still a change
// for u and U, as nvi's txt_resolve writes the line back however the input
// ends (vi/v_txt.c), so u after GA<Esc> rings no bell and returns the
// cursor to where the input was; U with nothing logged fails silently
// (common/log.c log_setline); u with nothing to undo still rings (D316).
// Checked against the nvi oracle.
func TestUndoEmptyInput(t *testing.T) {
	const text = "one\ntwo\nbbb\n"
	for _, c := range []struct {
		keys  string
		bells int
		cur   Pos
	}{
		{"U", 0, Pos{1, 0}},
		{"u", 1, Pos{1, 0}},
		{"GA\x1bu", 0, Pos{3, 2}},
		{"GA\x1bku", 0, Pos{3, 2}},
		{"GA\x1buu", 0, Pos{3, 2}},
		{"GA\x1buuu", 0, Pos{3, 2}},
		{"i\x1bu", 0, Pos{1, 0}},
		{"wR\x1bu", 0, Pos{2, 0}},
		{"jA\x1bU", 0, Pos{2, 0}},
		{"xjU", 0, Pos{2, 0}},
		{"xuA\x1bu", 0, Pos{1, 2}},
	} {
		e, fe, _ := newTestEngine(t, text)
		drive(e, c.keys)
		if fe.bells != c.bells || e.scr.cursor != c.cur {
			t.Errorf("%q: %d bells, cursor %v; want %d, %v", c.keys, fe.bells, e.scr.cursor, c.bells, c.cur)
		}
	}

	// The empty input ends the redo chain: after xuA<Esc>, uu does not
	// bring the x back.
	e, _, _ := newTestEngine(t, text)
	drive(e, "xuA\x1buu")
	if got := bufText(e); got != "one\ntwo\nbbb" {
		t.Errorf("xuA<Esc>uu: %q", got)
	}

	// A U with nothing logged still fails: the rest of a map is discarded.
	e, fe, _ := newTestEngine(t, text)
	e.RunEx("map K Ux")
	drive(e, "K")
	if got := bufText(e); got != text[:len(text)-1] {
		t.Errorf("map K Ux: %q", got)
	}
	if fe.bells != 1 {
		t.Errorf("map K Ux: %d bells, want 1 (mapped keys discarded)", fe.bells)
	}
}

// TestTildeEmptyFile: ~ in an empty file fails with nvi's "The file is
// empty", an M_BERR message: the bell, or the message with verbose (D316;
// vi/v_ulcase.c VIM_EMPTY). On an empty line of a file it does nothing,
// silently.
func TestTildeEmptyFile(t *testing.T) {
	e, fe, _ := newTestEngine(t, "")
	drive(e, "~")
	if fe.bells != 1 || e.scr.msg != "" {
		t.Errorf("~: %d bells, message %q; want a bell", fe.bells, e.scr.msg)
	}
	e, fe, _ = newTestEngine(t, "")
	e.RunEx("set verbose")
	drive(e, "~")
	if fe.bells != 0 || e.scr.msg != "The file is empty" {
		t.Errorf("verbose ~: %d bells, message %q", fe.bells, e.scr.msg)
	}
	e, fe, _ = newTestEngine(t, "\na\n")
	drive(e, "~")
	if fe.bells != 0 || e.scr.msg != "" || e.scr.dirty() {
		t.Errorf("~ on an empty line: %d bells, message %q, dirty %v", fe.bells, e.scr.msg, e.scr.dirty())
	}
}

// TestOpenEmptyFileShowMode: o and O in an empty file add no line before
// the input (nvi vi/v_itxt.c io), so showmode says "Insert" while the file
// is unmodified; elsewhere the new line is a change ("*Insert", D150).
func TestOpenEmptyFileShowMode(t *testing.T) {
	for _, c := range []struct{ text, keys, mode string }{
		{"", "o", "Insert"},
		{"", "O", "Insert"},
		{"", "oab", "Insert"},
		{"a\n", "o", "*Insert"},
		{"a\n", "O", "*Insert"},
	} {
		e, _, _ := newTestEngine(t, c.text)
		e.RunEx("set showmode")
		drive(e, c.keys)
		if got := showMode(e); got != c.mode {
			t.Errorf("%q in %q: showmode %q, want %q", c.keys, c.text, got, c.mode)
		}
	}
	// A file already modified keeps its "*".
	e, _, _ := newTestEngine(t, "a\n")
	e.RunEx("set showmode")
	drive(e, "dd")
	drive(e, "o")
	if got := showMode(e); got != "*Insert" {
		t.Errorf("dd then o: showmode %q, want *Insert", got)
	}
}
