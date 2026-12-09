package engine

import "testing"

func TestShowmatchFindsOpen(t *testing.T) {
	e, _, _ := newTestEngine(t, "\n")
	e.exExecute("set showmatch")
	drive(e, "i(abc")
	if e.scr.matchActive {
		t.Fatal("no match should be active before a close bracket")
	}
	e.Input(KeyEvent{Rune: ')'}) // type the closing paren
	if !e.scr.matchActive {
		t.Fatal("showmatch should activate on ')'")
	}
	if e.scr.matchPos != (Pos{Line: 1, Col: 0}) {
		t.Fatalf("matchPos = %+v, want line1 col0 (the '(')", e.scr.matchPos)
	}
	// The insertion point itself is unchanged (after the ')').
	if e.scr.cursor.Col != 5 {
		t.Fatalf("cursor col = %d, want 5", e.scr.cursor.Col)
	}
}

func TestShowmatchNested(t *testing.T) {
	e, _, _ := newTestEngine(t, "\n")
	e.exExecute("set sm")
	drive(e, "i(a{b")
	e.Input(KeyEvent{Rune: '}'})
	if !e.scr.matchActive || e.scr.matchPos.Col != 2 { // the '{'
		t.Fatalf("nested } match = %+v active=%v, want col2", e.scr.matchPos, e.scr.matchActive)
	}
}

// nvi flashes only for ')' and '}' (v_txt.c); ']' triggering showmatch is vim.
func TestShowmatchNotOnRightBracket(t *testing.T) {
	e, _, _ := newTestEngine(t, "\n")
	e.exExecute("set sm")
	drive(e, "i[a")
	e.Input(KeyEvent{Rune: ']'})
	if e.scr.matchActive {
		t.Fatal("']' must not trigger showmatch (nvi flashes only for ')' and '}')")
	}
	if bufText(e) != "[a]" {
		t.Fatalf("']' should still be inserted: %q", bufText(e))
	}
}

func TestShowmatchClearedByNextKey(t *testing.T) {
	e, _, _ := newTestEngine(t, "\n")
	e.exExecute("set sm")
	drive(e, "i()")
	if !e.scr.matchActive {
		t.Fatal("expected match active")
	}
	e.Input(KeyEvent{Rune: 'x'}) // next key clears the flash and is inserted
	if e.scr.matchActive {
		t.Fatal("match should clear on next key")
	}
	if bufText(e) != "()x" {
		t.Fatalf("next key not inserted normally: %q", bufText(e))
	}
}

func TestShowmatchClearedByTimeout(t *testing.T) {
	e, _, _ := newTestEngine(t, "\n")
	e.exExecute("set sm")
	drive(e, "i()")
	if !e.MatchPending() {
		t.Fatal("expected MatchPending")
	}
	e.Input(TimeoutEvent{})
	if e.scr.matchActive {
		t.Fatal("match should clear on timeout")
	}
}

func TestShowmatchOffByDefault(t *testing.T) {
	e, _, _ := newTestEngine(t, "\n")
	drive(e, "i()")
	if e.scr.matchActive {
		t.Fatal("showmatch off by default; no flash")
	}
}

func TestShowmatchNoMatch(t *testing.T) {
	e, _, _ := newTestEngine(t, "\n")
	e.exExecute("set sm")
	drive(e, "iabc")
	e.Input(KeyEvent{Rune: ')'}) // unmatched close
	if e.scr.matchActive {
		t.Fatal("unmatched ) should not activate showmatch")
	}
}

// TestShowmatchUnmatched covers D371: a ')' or '}' with no open bracket
// before it is nvi's M_BERR "Unmatched )" (vi/v_txt.c txt_showmatch): the
// bell, or the message with verbose, which the next key erases. Only the
// bracket's own kind counts, as in nvi: "[bar)" is unmatched. Replayed
// input ('.', a count) does not check.
func TestShowmatchUnmatched(t *testing.T) {
	e, fe, _ := newTestEngine(t, "foo bar\n")
	e.exExecute("set sm")
	drive(e, "A)")
	if fe.bells != 1 || e.scr.msg != "" || e.scr.matchActive {
		t.Errorf("A): bells %d msg %q active %v, want one bell, no message, no flash", fe.bells, e.scr.msg, e.scr.matchActive)
	}
	drive(e, "\x1b.")
	if fe.bells != 1 {
		t.Errorf("'.' replay rang: bells %d, want 1", fe.bells)
	}

	for _, c := range []struct{ text, key, msg string }{
		{"foo bar\n", "}", "Unmatched }"},
		{"foo bar\n", ")", "Unmatched )"},
		{"foo [bar\n", ")", "Unmatched )"},
	} {
		e, fe, _ := newTestEngine(t, c.text)
		e.exExecute("set sm verbose")
		drive(e, "A"+c.key)
		if e.scr.msg != c.msg || e.scr.msgKind != MsgError || fe.bells != 0 {
			t.Errorf("%q A%s verbose: msg %q kind %v bells %d, want %q, no bell", c.text, c.key, e.scr.msg, e.scr.msgKind, fe.bells, c.msg)
		}
		drive(e, "x")
		if e.scr.msg != "" {
			t.Errorf("%q A%sx: msg %q, want it erased by the next key", c.text, c.key, e.scr.msg)
		}
	}

	// A matched bracket still flashes and rings nothing.
	e, fe, _ = newTestEngine(t, "foo(bar\n")
	e.exExecute("set sm")
	drive(e, "A))")
	if fe.bells != 1 {
		t.Errorf("foo(bar A)): bells %d, want 1 (the second ')')", fe.bells)
	}
}

// typeaheadFrontend is a captureFrontend whose host reports keys read ahead.
type typeaheadFrontend struct {
	captureFrontend
	ahead bool
}

func (f *typeaheadFrontend) KeysTypedAhead() bool { return f.ahead }

// TestShowmatchKeysWaiting: with keys already read and waiting, nvi skips
// txt_showmatch (v_txt.c "if there aren't keys waiting"): no flash and no
// "Unmatched" bell. D371.
func TestShowmatchKeysWaiting(t *testing.T) {
	fe := &typeaheadFrontend{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	e.Resize(10, 40)
	e.exExecute("set sm")
	drive(e, "i(a")
	fe.ahead = true
	drive(e, ")")
	if e.scr.matchActive {
		t.Error("flash with keys waiting")
	}
	drive(e, ")")
	if fe.bells != 0 {
		t.Errorf("unmatched with keys waiting: bells %d, want 0", fe.bells)
	}
	fe.ahead = false
	drive(e, ")")
	if fe.bells != 1 {
		t.Errorf("unmatched with no keys waiting: bells %d, want 1", fe.bells)
	}
}

// TestShowmatchAboveScreen covers D372: a match before the first character
// on the screen is not shown (nvi txt_showmatch compares with the screen's
// top, vs_sm_position P_TOP): no flash, the cursor stays after the ')'.
func TestShowmatchAboveScreen(t *testing.T) {
	text := "(open\n"
	for i := 2; i <= 60; i++ {
		text += "line\n"
	}
	e, fe, _ := newTestEngine(t, text)
	e.exExecute("set sm")
	drive(e, "50GA)")
	if e.scr.matchActive || e.MatchPending() {
		t.Errorf("match above the screen: active %v", e.scr.matchActive)
	}
	if fe.bells != 0 {
		t.Errorf("match above the screen rang: bells %d", fe.bells)
	}
	// On the screen it still flashes.
	drive(e, "\x1b1GA)")
	if !e.scr.matchActive || e.scr.matchPos != (Pos{Line: 1, Col: 0}) {
		t.Errorf("match on the screen: active %v pos %+v", e.scr.matchActive, e.scr.matchPos)
	}
}
