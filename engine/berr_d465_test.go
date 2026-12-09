package engine

import "testing"

// D465: nvi M_BERR (common/msg.c msgq) is a message when verbose is set and
// only a bell otherwise. These are the vi-command sites that used to ring
// and stay silent even with verbose.

func TestViUndoBoundaryVerbose(t *testing.T) {
	// A fresh file: the first 'u' is an undo (lastStepRedo starts true, and
	// a literal u toggles before the log call, as nvi's v_undo does). It
	// fails, and the direction stays toggled, so the next 'u' is a redo.
	e, fe, _ := newTestEngine(t, "hello\n")
	if err := e.exExecute("set verbose"); err != nil {
		t.Fatal(err)
	}
	drive(e, "u")
	if e.scr.msg != "No changes to undo" || fe.bells != 0 || e.vi.lastStepRedo {
		t.Fatalf("first u: msg %q bells %d redo %v", e.scr.msg, fe.bells, e.vi.lastStepRedo)
	}
	drive(e, "u")
	if e.scr.msg != "No changes to re-do" || fe.bells != 0 || !e.vi.lastStepRedo {
		t.Fatalf("second u: msg %q bells %d redo %v", e.scr.msg, fe.bells, e.vi.lastStepRedo)
	}

	// '.' repeats the undo in the direction already chosen (VC_ISDOT does
	// not toggle), so a failed '.' stays "No changes to undo".
	e, fe, _ = newTestEngine(t, "hello\n")
	if err := e.exExecute("set verbose"); err != nil {
		t.Fatal(err)
	}
	drive(e, "u.")
	if e.scr.msg != "No changes to undo" || fe.bells != 0 || e.vi.lastStepRedo {
		t.Fatalf("u.: msg %q bells %d redo %v", e.scr.msg, fe.bells, e.vi.lastStepRedo)
	}

	e, fe, _ = newTestEngine(t, "hello\n")
	drive(e, "uu")
	if e.scr.msg != "" || fe.bells != 2 {
		t.Fatalf("no verbose: msg %q bells %d, want 2 bells", e.scr.msg, fe.bells)
	}

	// A real change still undoes, then redoes.
	e, _, _ = newTestEngine(t, "hello\n")
	drive(e, "xu")
	if got := bufText(e); got != "hello" {
		t.Fatalf("xu: %q, want hello", got)
	}
	drive(e, "u")
	if got := bufText(e); got != "ello" {
		t.Fatalf("xuu: %q, want ello", got)
	}
}

func TestViEscapeVerbose(t *testing.T) {
	// Idle <esc> is M_BERR "Already in command mode" (vi/vi.c esc:).
	e, fe, _ := newTestEngine(t, "abc\n")
	if err := e.exExecute("set verbose"); err != nil {
		t.Fatal(err)
	}
	drive(e, "\x1b")
	if e.scr.msg != "Already in command mode" || fe.bells != 0 {
		t.Fatalf("idle esc: msg %q bells %d", e.scr.msg, fe.bells)
	}

	e, fe, _ = newTestEngine(t, "abc\n")
	drive(e, "\x1b")
	if e.scr.msg != "" || fe.bells != 1 {
		t.Fatalf("idle esc, no verbose: msg %q bells %d", e.scr.msg, fe.bells)
	}

	// A count puts the parser in NOTPARTIAL. The <esc> is left in the queue
	// and the next KEY rings (common/key.c), even with verbose: no message.
	e, fe, _ = newTestEngine(t, "abc\n")
	if err := e.exExecute("set verbose"); err != nil {
		t.Fatal(err)
	}
	drive(e, "5\x1b")
	if e.scr.msg != "" || fe.bells != 1 {
		t.Fatalf("5<esc>: msg %q bells %d", e.scr.msg, fe.bells)
	}
	drive(e, "x")
	if got := bufText(e); got != "bc" {
		t.Fatalf("5<esc>x: %q, want bc", got)
	}

	// An operator is ISPARTIAL: <esc> cancels it with neither bell nor text.
	e, fe, _ = newTestEngine(t, "abc\n")
	if err := e.exExecute("set verbose"); err != nil {
		t.Fatal(err)
	}
	drive(e, "d\x1b")
	if e.scr.msg != "" || fe.bells != 0 || e.vi.op != 0 {
		t.Fatalf("d<esc>: msg %q bells %d op %q", e.scr.msg, fe.bells, e.vi.op)
	}
}

func TestDoubledOpPastEndVerbose(t *testing.T) {
	// db_get of the stop line fails, so the message is VIM_EMPTY, including
	// a count that runs past the last line of a non-empty file (vi/vi.c).
	const five = "a\nb\nc\nd\ne\n"
	e, fe, _ := newTestEngine(t, five)
	if err := e.exExecute("set verbose"); err != nil {
		t.Fatal(err)
	}
	drive(e, "100dd")
	if got := bufText(e); got != "a\nb\nc\nd\ne" || e.scr.msg != "The file is empty" || fe.bells != 0 {
		t.Fatalf("100dd: buf %q msg %q bells %d", got, e.scr.msg, fe.bells)
	}

	e, fe, _ = newTestEngine(t, five)
	drive(e, "100dd")
	if got := bufText(e); got != "a\nb\nc\nd\ne" || e.scr.msg != "" || fe.bells != 1 {
		t.Fatalf("100dd no verbose: buf %q msg %q bells %d", got, e.scr.msg, fe.bells)
	}

	e, fe, _ = newTestEngine(t, "")
	if err := e.exExecute("set verbose"); err != nil {
		t.Fatal(err)
	}
	drive(e, "dd")
	if e.scr.msg != "The file is empty" || fe.bells != 0 {
		t.Fatalf("empty dd: msg %q bells %d", e.scr.msg, fe.bells)
	}
}

func TestReplaceCountVerbose(t *testing.T) {
	// v_replace fails before it reads the character (M_BERR).
	e, fe, _ := newTestEngine(t, "\nhello\n")
	if err := e.exExecute("set verbose"); err != nil {
		t.Fatal(err)
	}
	drive(e, "r")
	if e.scr.msg != "No characters to replace" || fe.bells != 0 || e.vi.pending != 0 {
		t.Fatalf("empty r: msg %q bells %d pending %q", e.scr.msg, fe.bells, e.vi.pending)
	}

	e, fe, _ = newTestEngine(t, "abc\n")
	if err := e.exExecute("set verbose"); err != nil {
		t.Fatal(err)
	}
	drive(e, "4r")
	if e.scr.msg != "Movement past the end-of-line" || fe.bells != 0 {
		t.Fatalf("4r: msg %q bells %d", e.scr.msg, fe.bells)
	}
	drive(e, "$2r")
	if e.scr.msg != "Already at end-of-line" || fe.bells != 0 {
		t.Fatalf("$2r: msg %q bells %d", e.scr.msg, fe.bells)
	}

	e, fe, _ = newTestEngine(t, "abc\n")
	drive(e, "4r")
	if e.scr.msg != "" || fe.bells != 1 {
		t.Fatalf("4r no verbose: msg %q bells %d", e.scr.msg, fe.bells)
	}
}
