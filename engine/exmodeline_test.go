package engine

import (
	"strings"
	"testing"
)

// D104: ^X on the colon line is hex entry, as in insert mode (nvi v_txt
// K_HEXCHAR). The pending ^X and its digits stay visible; a key that is
// not a hex digit ends the entry, and with no digits the ^X itself is
// entered.
func TestColonCtrlXHex(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	drive(e, ":ab\x1841")
	if got := (view{e.scr}).colonDisplayMessage(); got != ":ab^X41" {
		t.Fatalf("pending hex display = %q, want %q", got, ":ab^X41")
	}
	drive(e, "z")
	if got := string(e.scr.colon); got != "abAz" {
		t.Fatalf("colon after ^X41z = %q, want %q", got, "abAz")
	}
	drive(e, "\x18z")
	if got := string(e.scr.colon); got != "abAz\x18z" {
		t.Fatalf("colon after ^Xz = %q, want ^X entered literally", got)
	}
	// An erase with no digits cancels the ^X.
	drive(e, "\x18\x7f")
	if got := string(e.scr.colon); got != "abAz\x18z" {
		t.Fatalf("colon after ^X<BS> = %q, want it unchanged", got)
	}
}

// D177: in ex mode :visual is nvi's C_VISUAL_EX form, which takes no file
// name ("Usage: ..." and ex mode continues); with an address it enters vi
// on that line, at its first nonblank.
func TestExModeVisualForms(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n  two\nthree\n")
	e.enterExMode()
	out := e.ExFeedLine("vi b.txt")
	if len(out) != 1 || !strings.HasPrefix(out[0], "Usage: [line] vi[sual]") {
		t.Fatalf("vi b.txt output = %q, want the usage message", out)
	}
	if !e.ExActive() {
		t.Fatal("vi b.txt left ex mode")
	}
	e.ExFeedLine("2vi")
	if e.ExActive() {
		t.Fatal("2vi stayed in ex mode")
	}
	if e.scr.cursor != (Pos{Line: 2, Col: 2}) {
		t.Fatalf("cursor after 2vi = %+v, want line 2 col 2", e.scr.cursor)
	}
}

// D235: with secure set, vi's ! is refused when the ! is typed (nvi vi.c
// checks V_SECURE before reading the motion), so the keys after it run as
// vi commands.
func TestSecureBangRefusedAtOnce(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
	e.Resize(23, 80) // the message fits on the status line
	if err := e.exExecute("set secure"); err != nil {
		t.Fatal(err)
	}
	drive(e, "!")
	if e.scr.msg != secureBangMsg {
		t.Fatalf("msg after ! = %q, want %q", e.scr.msg, secureBangMsg)
	}
	drive(e, "jx")
	if got := string(e.scr.lineRunes(2)); got != "wo" {
		t.Fatalf("line 2 after !jx = %q, want %q (j and x run as commands)", got, "wo")
	}
}

// D245: leaving vi for ex sends the other screens to the background (nvi
// v_dtoh); :vi comes back to the current screen alone, full size, and the
// others are listed by :display and brought back by :q.
func TestQBackgroundsOtherScreens(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\n")
	e.Resize(23, 80)
	drive(e, ":E\r")
	if len(e.screens) != 2 {
		t.Fatalf(":E made %d screens, want 2", len(e.screens))
	}
	cur := e.scr
	drive(e, "Q")
	if len(e.screens) != 1 || len(e.bg) != 1 || e.scr != cur {
		t.Fatalf("after Q: %d screens, %d background, want 1 and 1", len(e.screens), len(e.bg))
	}
	if want := "1 screens backgrounded; use :display to list them"; e.scr.msg != want {
		t.Fatalf("Q message = %q, want %q", e.scr.msg, want)
	}
	if e.scr.roff != 0 || e.scr.rows != 23 || e.scr.cols != 80 {
		t.Fatalf("geometry after Q = roff %d rows %d cols %d, want 0 23 80", e.scr.roff, e.scr.rows, e.scr.cols)
	}
	// :q in ex mode brings the background screen back, in vi, with its
	// status on its own status line (not in the ex output).
	out := e.ExFeedLine("q")
	if len(out) != 0 {
		t.Fatalf(":q output = %q, want none", out)
	}
	if e.ExActive() || len(e.screens) != 1 || len(e.bg) != 0 {
		t.Fatalf("after :q: ex=%v screens=%d bg=%d", e.ExActive(), len(e.screens), len(e.bg))
	}
	if !strings.HasSuffix(e.scr.msg, ": unmodified: line 1") {
		t.Fatalf("status after :q = %q, want the file status", e.scr.msg)
	}
}
