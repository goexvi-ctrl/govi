package engine

import "testing"

// TestSubstConfirmQuitInterrupted covers D233's message: q (or an interrupt)
// at a :s///c prompt quits the command by setting the interrupt flag (nvi
// ex/ex_subst.c lquit), so vi reports "Interrupted". The changes already
// accepted stay.
func TestSubstConfirmQuitInterrupted(t *testing.T) {
	for _, quit := range []KeyEvent{{Rune: 'q'}, {Rune: 'c', Mods: ModCtrl}} {
		e, _, _ := newTestEngine(t, "four score\nfoo boo\nmoo\n")
		if err := e.exExecute("s/o/0/gc"); err != nil {
			t.Fatal(err)
		}
		drive(e, "y")
		e.Input(quit)
		if e.scr.subConfirm != nil {
			t.Fatalf("%+v: confirm still pending", quit)
		}
		if e.scr.msg != "Interrupted" || e.scr.msgKind != MsgError {
			t.Errorf("%+v: msg = %q (%v), want Interrupted", quit, e.scr.msg, e.scr.msgKind)
		}
		if got := bufText(e); got != "f0ur score\nfoo boo\nmoo" {
			t.Errorf("%+v: buffer %q", quit, got)
		}
		curAt(t, e, 1, 7, "after quit")
	}

	// An interrupt delivered out of band (SIGINT) does the same.
	e, _, _ := newTestEngine(t, "four score\n")
	if err := e.exExecute("s/o/0/gc"); err != nil {
		t.Fatal(err)
	}
	e.Input(InterruptEvent{})
	if e.scr.subConfirm != nil || e.scr.msg != "Interrupted" {
		t.Errorf("interrupt: pending %v, msg %q", e.scr.subConfirm != nil, e.scr.msg)
	}
}
