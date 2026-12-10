package engine

import (
	"strings"
	"testing"
)

// D409: ^V or ^Q is no vi command. nvi's v_key skips it wherever v_cmd
// reads a key (vi/vi.c K_VLNEXT), so it says nothing and the next key runs
// as a command, a count digit or a motion. Checked against the nvi oracle.
func TestCtrlVInCommandMode(t *testing.T) {
	const text = "abcdef\nline2\n"
	for _, c := range []struct {
		name, keys, want string
	}{
		{"^Vx", "\x16x", "bcdef\nline2"},
		{"^Qx", "\x11x", "bcdef\nline2"},
		{"2^Vx", "2\x16x", "cdef\nline2"},
		{"d^Vl", "d\x16l", "bcdef\nline2"},
		{"^V^Vx", "\x16\x16x", "bcdef\nline2"},
		{"x^V.", "x\x16.", "cdef\nline2"},
		{"^Vx.", "\x16x.", "cdef\nline2"},
		{"\"a^Vyl", "\"a\x16yl$\"ap", "abcdefa\nline2"},
	} {
		// Both the Ctrl key a terminal sends and the raw control rune.
		for _, ctl := range []bool{true, false} {
			e, fe, _ := newTestEngine(t, text)
			if ctl {
				driveCtl(e, c.keys)
			} else {
				drive(e, c.keys)
			}
			if got := bufText(e); got != c.want || e.scr.msg != "" || fe.bells != 0 {
				t.Errorf("%s (ctrl %v): buffer %q msg %q bells %d; want %q, no message, no bell",
					c.name, ctl, got, e.scr.msg, fe.bells, c.want)
			}
		}
	}

	// A lone ^V says nothing, and a message already up stays.
	e, fe, _ := newTestEngine(t, text)
	if err := e.exExecute("set verbose"); err != nil {
		t.Fatal(err)
	}
	drive(e, "h")
	driveCtl(e, "\x16")
	if e.scr.msg != "Already in the first column" || fe.bells != 0 || e.vi.idle() {
		t.Fatalf("^V: msg %q bells %d idle %v", e.scr.msg, fe.bells, e.vi.idle())
	}
	// The key after it is the command: one command for the pair.
	cc := e.scr.ccnt
	driveCtl(e, "x")
	if got := bufText(e); got != "bcdef\nline2" || e.scr.ccnt != cc || !e.vi.idle() {
		t.Fatalf("^Vx: buffer %q ccnt %d (was %d) idle %v", got, e.scr.ccnt, cc, e.vi.idle())
	}

	// ^V <escape> is a lone <escape>: "Already in command mode" with
	// verbose, the bell without.
	e, fe, _ = newTestEngine(t, text)
	if err := e.exExecute("set verbose"); err != nil {
		t.Fatal(err)
	}
	driveCtl(e, "\x16\x1b")
	if e.scr.msg != "Already in command mode" || fe.bells != 0 {
		t.Fatalf("^V<esc> verbose: msg %q bells %d", e.scr.msg, fe.bells)
	}
	e, fe, _ = newTestEngine(t, text)
	driveCtl(e, "\x16\x1b")
	if e.scr.msg != "" || fe.bells != 1 {
		t.Fatalf("^V<esc>: msg %q bells %d", e.scr.msg, fe.bells)
	}

	// ^O is still not a command.
	e, _, _ = newTestEngine(t, text)
	driveCtl(e, "\x0f")
	if e.scr.msg != "^O isn't a vi command" {
		t.Fatalf("^O: msg %q", e.scr.msg)
	}
}

// D410: with verbose, a text-input message (nvi M_BERR in v_txt.c) goes at
// the next key, as showmatch's "Unmatched" does (D371). Checked against the
// nvi oracle.
func TestTextInputVerboseMessageGoes(t *testing.T) {
	for _, c := range []struct {
		name, set, file, keys, msg string
	}{
		{"erase", "set verbose", "abc\n", "A\x15\x15", "No more characters to erase"},
		{"backup", "set verbose", "abc\n", "0i\b", "Already at the beginning of the insert"},
		{"beautify", "set verbose beautify", "abc\n", "A\x01", "Illegal character; quote to enter"},
	} {
		for _, next := range []string{"x", "\x1b"} {
			e, fe, _ := newTestEngine(t, c.file)
			if err := e.exExecute(c.set); err != nil {
				t.Fatal(err)
			}
			driveCtl(e, c.keys)
			if e.scr.msg != c.msg || fe.bells != 0 {
				t.Fatalf("%s: msg %q bells %d, want %q", c.name, e.scr.msg, fe.bells, c.msg)
			}
			driveCtl(e, next)
			if e.scr.msg != "" {
				t.Errorf("%s then %q: msg %q stays", c.name, next, e.scr.msg)
			}
		}
	}
}

// D416: with verbose, a failed motion or operator shows nvi's M_BERR message
// and rings no bell; without verbose it rings once and says nothing.
// Checked against the nvi oracle.
func TestFailedMotionVerboseNoBell(t *testing.T) {
	for _, c := range []struct {
		file, keys, msg string
	}{
		{"abc\ndef\n", "h", "Already in the first column"},
		{"abc\ndef\n", "dh", "Already in the first column"},
		{"abc\ndef\n", "dk", "Already at the beginning of the file"},
		{"abc\ndef\n", "d|", "Already in the first column"},
		{"abc\ndef\n", "d0", "Already in the first column"},
		{"", "dG", "The file is empty"},
		{"", "dd", "The file is empty"},
	} {
		e, fe, _ := newTestEngine(t, c.file)
		if err := e.exExecute("set verbose"); err != nil {
			t.Fatal(err)
		}
		drive(e, c.keys)
		if e.scr.msg != c.msg || fe.bells != 0 {
			t.Errorf("%q verbose: msg %q bells %d, want %q and no bell", c.keys, e.scr.msg, fe.bells, c.msg)
		}
		e, fe, _ = newTestEngine(t, c.file)
		drive(e, c.keys)
		if e.scr.msg != "" || fe.bells != 1 {
			t.Errorf("%q: msg %q bells %d, want one bell", c.keys, e.scr.msg, fe.bells)
		}
	}
}

// D419: the ruler shows the screen column the cursor is drawn in (nvi
// vs_column), so on a tab it is the tab's last column in command mode and
// its first in text input. Checked against the nvi oracle.
func TestRulerTabColumn(t *testing.T) {
	ruler := func(e *Engine) string {
		msg, _ := (view{e.scr}).Message()
		return strings.TrimSpace(msg)
	}
	for _, c := range []struct {
		file, set, keys, want string
	}{
		{"\tx\n", "set ruler", "0", "1,8"},
		{"a\tx\n", "set ruler", "l", "1,8"},
		{"a\tx\n", "set ruler", "ll", "1,9"},
		{"\tx\n", "set ruler number", "0", "1,8"},
		{"\tx\n", "set ruler list", "0", "1,2"},
		{"\tx\n", "set ruler", "0i", "1,1"},
		{"x\n", "set ruler", "A", "1,2"},
		{"\n", "set ruler", "", "1,1"},
	} {
		e, _, _ := newTestEngine(t, c.file)
		e.Resize(5, 40)
		if err := e.exExecute(c.set); err != nil {
			t.Fatal(err)
		}
		drive(e, c.keys)
		e.scr.msg = ""
		if got := ruler(e); got != c.want {
			t.Errorf("%q %s %q: ruler %q, want %q", c.file, c.set, c.keys, got, c.want)
		}
	}

	// The split-screen modeline uses the same column.
	e, _, _ := newTestEngine(t, "\tx\n")
	e.Resize(12, 40)
	if err := e.exExecute("set ruler"); err != nil {
		t.Fatal(err)
	}
	drive(e, ":sp\r0")
	if ml := (screenView{view: view{e.scr}}).modeline(); !strings.Contains(ml, "1,8") {
		t.Fatalf("modeline %q, want ruler 1,8", ml)
	}
}

// D474: a character with a combining mark is one character for the word
// and character-search motions, as a precomposed one is: the mark has no
// column (D464), so w goes on past it, the operators take it with its
// letter, and f of a mark lands on the letter it is drawn on.
func TestCombiningMarkWordMotions(t *testing.T) {
	const decomp = "e\u0301x y\n"
	for _, c := range []struct {
		file, keys string
		col        int
		buf        string
	}{
		{decomp, "w", 4, "e\u0301x y"},
		{"e\u0301x\nnext\n", "w", 0, "e\u0301x\nnext"},
		{"\u00e9x y\n", "w", 3, "\u00e9x y"},
		{decomp, "e", 2, "e\u0301x y"},
		{"ab\u0301 c\n", "e", 1, "ab\u0301 c"},
		{"ab\u0301 c\n", "ee", 4, "ab\u0301 c"},
		{decomp, "$b", 0, "e\u0301x y"},
		{decomp, "W", 4, "e\u0301x y"},
		{decomp, "dw", 0, "y"},
		{decomp, "de", 0, " y"},
		{"ab\u0301 c\n", "de", 0, " c"},
		{"ab\u0301\n", "dw", 0, ""},
		{decomp, "cwz\x1b", 0, "z y"},
		{"x.\u0301y\n", "w", 1, "x.\u0301y"},
		{"x.\u0301y\n", "ww", 3, "x.\u0301y"},
		// f, t, F and T of a mark.
		{"ae\u0301xe\u0301\n", "f\u0301", 1, "ae\u0301xe\u0301"},
		{"ae\u0301xe\u0301\n", "f\u0301;", 4, "ae\u0301xe\u0301"},
		{"ae\u0301xe\u0301\n", "df\u0301", 0, "xe\u0301"},
		{"ae\u0301xe\u0301\n", "2df\u0301", 0, ""},
		{"abe\u0301\n", "t\u0301", 1, "abe\u0301"},
		{"ab\u0301c\n", "dtc", 0, "c"},
		{"ae\u0301x\n", "$F\u0301", 1, "ae\u0301x"},
		{"ae\u0301x\n", "$T\u0301", 3, "ae\u0301x"},
		{"ae\u0301xy\n", "$dT\u0301", 3, "ae\u0301y"},
		{"ab\u0301c\n", "fc", 3, "ab\u0301c"},
		{"ab\u0301c\n", "dfb", 0, "c"},
	} {
		e, fe, _ := newTestEngine(t, c.file)
		drive(e, c.keys)
		if got := bufText(e); e.cursor().Col != c.col || got != c.buf || fe.bells != 0 {
			t.Errorf("%q %q: col %d buffer %q bells %d, want col %d buffer %q",
				c.file, c.keys, e.cursor().Col, got, fe.bells, c.col, c.buf)
		}
	}

	// On its own the cursor's mark is not found: f of it fails.
	e, fe, _ := newTestEngine(t, "e\u0301x\n")
	drive(e, "f\u0301")
	if e.cursor().Col != 0 || fe.bells != 1 {
		t.Fatalf("f of own mark: col %d bells %d", e.cursor().Col, fe.bells)
	}
}
