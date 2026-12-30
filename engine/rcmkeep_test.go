package engine

import "testing"

// TestKeepColumnD069 checks which commands leave the column j and k go back
// to alone (nvi sp->rcm, set only after a command with a VM_RCM_SET flag).
// The cursor comes down from column 5, or from the end of the line, to a line
// of four characters; then the keys run, and k goes back up. Every result is
// nvi's, taken from the oracle.
func TestKeepColumnD069(t *testing.T) {
	const (
		esc  = "\x1b"
		long = "abcdefghijklmnop\n"
	)
	keep := []string{
		// No VM_RCM flag, or VM_RCM or VM_RCM_SETLAST only.
		"ma", "\x07", "\x0c", "\x12", "\x17", "\x1e", "\x05\x19", "Zq",
		"99j", "99k", "99$",
		// Refused while the keys are read.
		esc, esc + esc, "3" + esc, "\"a" + esc, "f" + esc, "m" + esc, "z5" + esc, "@" + esc,
		"g", "v", "\x0b", ".", "2.", "3m", "\"aj", "\"a3\"", "[q", "\x03", "\x16\x07",
		// A motion that fails under an operator.
		"yfz", "dfz", "cfz", "d'b", "y`b", "y99j", "Y", "99Y", "99S", "y%", "y;", ">99j", "!99j",
		"y/zz\r", "d/" + esc, "yn", "y\x01", "!j" + esc, "!k" + esc,
	}
	set := []string{
		"fz", "tz", "%", "l", ";", "`b", "'b", "n", "/zz\r", "/" + esc, "99G", "99dd",
		":f\r", ":" + esc, "d" + esc, "dq", "d3g", "yf" + esc, "r" + esc, "zq", "#q",
		"\x14", "\x1d", "u", "@b", "@@", "!!" + esc, "yy",
	}
	for _, start := range []struct {
		keys string
		col  int
	}{{"1G5lj", 5}, {"1G$j", 15}} {
		run := func(keys string, want int) {
			t.Helper()
			e, _, _ := newTestEngine(t, long+long+"  xy\n"+long+long+long)
			e.Resize(24, 200) // room for the messages with the file's path
			drive(e, start.keys+"j")
			drive(e, keys)
			if c := e.scr.cursor; c != (Pos{Line: 3, Col: 3}) {
				t.Errorf("%s j %q: cursor %v, want line 3 col 3", start.keys, keys, c)
				return
			}
			drive(e, "k")
			if c := e.scr.cursor; c != (Pos{Line: 2, Col: want}) {
				t.Errorf("%s j %q k: cursor %v, want line 2 col %d", start.keys, keys, c, want)
			}
		}
		for _, k := range keep {
			run(k, start.col)
		}
		for _, k := range set {
			run(k, 3)
		}
	}
}

// TestKeepColumnEmptyLineD069: on an empty line x, X and s fail in their own
// functions and set the column; D is d$, whose motion fails, and keeps it.
func TestKeepColumnEmptyLineD069(t *testing.T) {
	for _, tc := range []struct {
		keys string
		want int
	}{{"x", 0}, {"X", 0}, {"D", 5}, {"99S", 5}, {"\x01", 5}, {"\x1d", 5}, {"y\x01", 0}} {
		e, _, _ := newTestEngine(t, "abcdefgh\n\nabcdefgh\n")
		drive(e, "5lj")
		drive(e, tc.keys)
		drive(e, "k")
		if c := e.scr.cursor; c != (Pos{Line: 1, Col: tc.want}) {
			t.Errorf("%q k: cursor %v, want line 1 col %d", tc.keys, c, tc.want)
		}
	}
}

// TestKeepColumnShiftD069: >k moves the cursor up with its text, and the
// column is then the cursor's.
func TestKeepColumnShiftD069(t *testing.T) {
	const long = "abcdefghijklmnop\n"
	e, _, _ := newTestEngine(t, long+long+"  xy\n")
	drive(e, "5ljj>k")
	drive(e, "k")
	if c := e.scr.cursor; c != (Pos{Line: 2, Col: 4}) { // display column 11
		t.Errorf(">k k: cursor %v, want line 2 col 4", c)
	}
}

// TestKeepColumnReplayD069: @ sets the column before its buffer runs, and
// what the buffer or a . runs then sets or keeps it as if typed.
func TestKeepColumnReplayD069(t *testing.T) {
	const long = "abcdefghijklmnop\n"
	e, _, _ := newTestEngine(t, "ma\n"+long+long+"  xy\n"+long)
	drive(e, "\"by$2G5ljj@b")
	drive(e, "k")
	if c := e.scr.cursor; c != (Pos{Line: 3, Col: 3}) {
		t.Errorf("@b of ma, k: cursor %v, want line 3 col 3", c)
	}
	e, _, _ = newTestEngine(t, "jk\n"+long+long+"  xy\n"+long)
	drive(e, "\"by$2G5lj@b")
	drive(e, "k")
	if c := e.scr.cursor; c != (Pos{Line: 2, Col: 5}) {
		t.Errorf("@b of jk, k: cursor %v, want line 2 col 5", c)
	}
}

// TestKeepColumnScreensD069: each screen has its own column, and ^W keeps
// the one of the screen it goes to.
func TestKeepColumnScreensD069(t *testing.T) {
	const long = "abcdefghijklmnop\n"
	e, _, _ := newTestEngine(t, long+long+"  xy\n"+long)
	drive(e, ":split\r")
	drive(e, "1G5ljj")
	drive(e, "\x17\x17")
	drive(e, "k")
	if c := e.scr.cursor; c != (Pos{Line: 2, Col: 5}) {
		t.Errorf("^W^W k: cursor %v, want line 2 col 5", c)
	}
}
