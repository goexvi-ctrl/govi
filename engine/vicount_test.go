package engine

import (
	"os"
	"testing"
)

// A count on a vi command that takes none (no V_CNT in nvi's vi/v_cmd.c) is a
// usage error (nvi vi/vi.c v_cmd "Check for illegal count"): the command does
// not run, and the keys after it run as new commands.
func TestCountOnNoCountCommandIsUsage(t *testing.T) {
	cases := []struct {
		name, initial, keys, want, msg string
	}{
		{"3u", "abc\n", "x3u", "bc", "Usage: u"},
		{"3U", "abc\n", "xx3U", "c", "Usage: U"},
		{"3&", "aa\naa\n", ":s/a/X/\rj3&", "Xa\naa", "Usage: &"},
		{"3n", "ab\nab\nab\n", "/b\r3n", "ab\nab\nab", "Usage: n"},
		{"3N", "ab\nab\nab\n", "/b\r3N", "ab\nab\nab", "Usage: n"},
		{"3: then s runs", "abc\n", "3:sX\x1b", "Xbc", ""},
		{"3/", "abc\n", "3/", "abc", "Usage: /RE[/ offset]"},
		{"3?", "abc\n", "3?", "abc", "Usage: ?RE[? offset]"},
		{"3Q", "abc\n", "3Q", "abc", "Usage: Q"},
		{"register then count", "abc\n", "x\"a3u", "bc", "Usage: u"},
		{"count then register", "abc\n", "x3\"au", "bc", "Usage: u"},
		// As a motion, the operator's usage is reported and the operator is
		// cancelled.
		{"d3n", "ab\nab\n", "/b\rd3n", "ab\nab", "Usage: [buffer][count]d[count]motion"},
		{"y3'", "ab\nab\n", "y3'", "ab\nab", "Usage: [buffer][count]y[count]motion"},
		{"c3`", "ab\nab\n", "c3`", "ab\nab", "Usage: [buffer][count]c[count]motion"},
		{">3u", "ab\nab\n", ">3u", "ab\nab", "Usage: [count]>[count]motion"},
		{"!3n", "ab\nab\n", "!3n", "ab\nab", "Usage: [count]![count]motion command(s)"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, c.initial)
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%s: keys %q: buffer %q, want %q", c.name, c.keys, got, c.want)
		}
		if c.msg != "" && e.scr.msg != c.msg {
			t.Errorf("%s: keys %q: msg %q, want %q", c.name, c.keys, e.scr.msg, c.msg)
		}
		if c.msg != "" && !e.vi.idle() {
			t.Errorf("%s: keys %q: command state not reset (count=%d op=%q reg=%q)", c.name, c.keys, e.vi.count, e.vi.op, e.vi.reg)
		}
	}
}

// The key after the rejected command starts a new command: "3mj" reports the
// usage and then j moves down; "3'a" reports it and a appends.
func TestCountUsageRestRunsAsCommands(t *testing.T) {
	e, _, _ := newTestEngine(t, "ab\ncd\n")
	drive(e, "3mj")
	curAt(t, e, 2, 0, "3mj: usage, then j")
	if _, ok := e.scr.marks.Get('j'); ok {
		t.Fatal("3mj set mark j")
	}

	e, _, _ = newTestEngine(t, "ab\ncd\n")
	drive(e, "jma")
	drive(e, "k3'aX\x1b")
	if got := bufText(e); got != "aXb\ncd" {
		t.Fatalf("3'a: buffer %q, want %q (usage, then a appends)", got, "aXb\ncd")
	}
	e, _, _ = newTestEngine(t, "ab\ncd\n")
	drive(e, "jma")
	drive(e, "k3`aX\x1b")
	if got := bufText(e); got != "aXb\ncd" {
		t.Fatalf("3`a: buffer %q, want %q (usage, then a appends)", got, "aXb\ncd")
	}
}

// 30G3ZZ must not write the file or quit: nvi says "Usage: ZZ".
func TestCountedZZDoesNotWriteOrQuit(t *testing.T) {
	e, _, path := newTestEngine(t, "hello\n")
	drive(e, "x3Z")
	if e.scr.msg != "Usage: ZZ" {
		t.Fatalf("3Z: msg %q, want %q", e.scr.msg, "Usage: ZZ")
	}
	drive(e, "Z")
	if e.ShouldQuit() {
		t.Fatal("3ZZ quit")
	}
	got, _ := os.ReadFile(path)
	if string(got) != "hello\n" {
		t.Fatalf("3ZZ wrote the file: %q", string(got))
	}
	if bufText(e) != "ello" {
		t.Fatalf("buffer %q, want %q", bufText(e), "ello")
	}
}

// Control-key commands without V_CNT reject a count too.
func TestCountOnCtrlCommandIsUsage(t *testing.T) {
	for _, c := range []struct {
		r   rune
		msg string
	}{
		{'g', "Usage: ^G"}, {'l', "Usage: ^L"}, {'r', "Usage: ^R"},
		{'t', "Usage: ^T"}, {'w', "Usage: ^W"}, {'z', "Usage: ^Z"},
		{'\\', "Usage: ^\\"}, {']', "Usage: ^]"}, {'^', "Usage: ^^"},
	} {
		e, _, _ := newTestEngine(t, "abc\n")
		drive(e, "3")
		e.Input(KeyEvent{Rune: c.r, Mods: ModCtrl})
		if e.scr.msg != c.msg {
			t.Errorf("3^%c: msg %q, want %q", c.r, e.scr.msg, c.msg)
		}
		if !e.vi.idle() {
			t.Errorf("3^%c: count not discarded", c.r)
		}
	}
	// Commands that do take a count still get it.
	e, _, _ := newTestEngine(t, "a\nb\nc\nd\n")
	drive(e, "2")
	e.Input(KeyEvent{Rune: 'n', Mods: ModCtrl})
	curAt(t, e, 3, 0, "2^N")
}

// Line motions with a count past either end of the file fail (nvi v_scroll.c
// v_down / v_up, and v_dollar / v_cfirst which call v_down) instead of
// clamping; a pending operator is cancelled with the buffer untouched.
func TestLineMotionCountPastEndFails(t *testing.T) {
	cases := []struct {
		name, initial, keys, want string
		line                      int64
		col                       int
	}{
		{"3j on 3 lines", "ab\ncd\nef\n", "3j", "ab\ncd\nef", 1, 0},
		{"99j", "ab\ncd\nef\n", "99j", "ab\ncd\nef", 1, 0},
		{"2j to last ok", "ab\ncd\nef\n", "2j", "ab\ncd\nef", 3, 0},
		{"j3k", "ab\ncd\nef\n", "j3k", "ab\ncd\nef", 2, 0},
		{"$-", "ab\ncd\nef\n", "$-", "ab\ncd\nef", 1, 1},
		{"l3+", "a b\nc d\ne f\n", "l3+", "a b\nc d\ne f", 1, 1},
		{"l3 Enter", "a b\nc d\ne f\n", "l3\r", "a b\nc d\ne f", 1, 1},
		{"l99_", "a b\nc d\ne f\n", "l99_", "a b\nc d\ne f", 1, 1},
		{"l99$", "a b\nc d\ne f\n", "l99$", "a b\nc d\ne f", 1, 1},
		{"dk on line 1", "ab\ncd\nef\n", "dk", "ab\ncd\nef", 1, 0},
		{"Gdj", "ab\ncd\nef\n", "Gdj", "ab\ncd\nef", 3, 0},
		{"jd5j", "ab\ncd\nef\n", "jd5j", "ab\ncd\nef", 2, 0},
		{"jd3j", "ab\ncd\nef\n", "jd3j", "ab\ncd\nef", 2, 0},
		{"jd5k", "ab\ncd\nef\n", "jd5k", "ab\ncd\nef", 2, 0},
		{"j3dj", "ab\ncd\nef\n", "j3dj", "ab\ncd\nef", 2, 0},
		{"2d2j", "ab\ncd\nef\n", "2d2j", "ab\ncd\nef", 1, 0},
		{"jd3_", "ab\ncd\nef\n", "jd3_", "ab\ncd\nef", 2, 0},
		{"jd3$", "ab\ncd\nef\n", "jd3$", "ab\ncd\nef", 2, 0},
		{"jd3+", "ab\ncd\nef\n", "jd3+", "ab\ncd\nef", 2, 0},
		{"jd3-", "ab\ncd\nef\n", "jd3-", "ab\ncd\nef", 2, 0},
		{"j>5j", "ab\ncd\nef\n", "j>5j", "ab\ncd\nef", 2, 0},
		{"jj>j", "ab\ncd\nef\n", "jj>j", "ab\ncd\nef", 3, 0},
		{"GcjX", "ab\ncd\nef\n", "GcjX\x1b", "ab\ncd\nef", 3, 0},
		{"d2j ok", "ab\ncd\nef\n", "d2j", "", 1, 0},
		// D004: C is c$ and S is c_ (nvi vi.c v_alias); Y is y_.
		{"w3CX", "abc def\n", "w3CX\x1b", "abcdef", 1, 3},
		{"3SX", "ab\n", "3SX\x1b", "ab", 1, 0},
		{"2SX ok", "ab\ncd\n", "2SX\x1b", "X", 1, 0},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, c.initial)
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%s: keys %q: buffer %q, want %q", c.name, c.keys, got, c.want)
		}
		if e.scr.cursor.Line != c.line || e.scr.cursor.Col != c.col {
			t.Errorf("%s: keys %q: cursor %+v, want line %d col %d", c.name, c.keys, e.scr.cursor, c.line, c.col)
		}
		if e.vi.op != 0 {
			t.Errorf("%s: keys %q: operator %q left pending", c.name, c.keys, e.vi.op)
		}
	}
}

// d150j on a 100-line file deletes nothing (it used to delete to the end).
func TestBigCountDeleteDoesNothing(t *testing.T) {
	content := ""
	for i := 1; i <= 100; i++ {
		content += "line\n"
	}
	for _, keys := range []string{"d150j", "d100j", "5Gd100k"} {
		e, fe, _ := newTestEngine(t, content)
		drive(e, keys)
		if n := e.scr.store.Lines(); n != 100 {
			t.Errorf("%s: %d lines left, want 100", keys, n)
		}
		if fe.bells == 0 {
			t.Errorf("%s: no bell", keys)
		}
		if e.scr.msg != "" {
			t.Errorf("%s: msg %q; nvi only rings the bell without verbose", keys, e.scr.msg)
		}
	}
	e, _, _ := newTestEngine(t, content)
	drive(e, "d99j")
	if bufText(e) != "" {
		t.Errorf("d99j: buffer %q, want the empty buffer", bufText(e))
	}
}

// A failed y leaves the default buffer empty, and Y with a count past the end
// yanks nothing.
func TestFailedYankLeavesBufferEmpty(t *testing.T) {
	for _, keys := range []string{"jy5jP", "ykP", "3YP"} {
		e, _, _ := newTestEngine(t, "ab\ncd\nef\n")
		if keys == "3YP" {
			e, _, _ = newTestEngine(t, "ab\ncd\n")
		}
		before := bufText(e)
		drive(e, keys)
		if got := bufText(e); got != before {
			t.Errorf("%s: buffer %q, want %q", keys, got, before)
		}
	}
}

// ^J ^N ^P are j/k aliases (nvi v_down / v_up): they fail past the ends and
// work as operator targets.
func TestCtrlLineMotions(t *testing.T) {
	ctrl := func(e *Engine, r rune) { e.Input(KeyEvent{Rune: r, Mods: ModCtrl}) }
	e, _, _ := newTestEngine(t, "ab\ncd\nef\n")
	drive(e, "3")
	ctrl(e, 'n')
	curAt(t, e, 1, 0, "3^N fails")
	drive(e, "j3")
	ctrl(e, 'p')
	curAt(t, e, 2, 0, "3^P fails")
	drive(e, "3")
	ctrl(e, 'j')
	curAt(t, e, 2, 0, "3^J fails")

	e, _, _ = newTestEngine(t, "ab\ncd\nef\n")
	drive(e, "d")
	ctrl(e, 'n')
	if got := bufText(e); got != "ef" {
		t.Fatalf("d^N: buffer %q, want %q", got, "ef")
	}
	e, _, _ = newTestEngine(t, "ab\ncd\nef\n")
	drive(e, "Gd")
	ctrl(e, 'p')
	if got := bufText(e); got != "ab" {
		t.Fatalf("Gd^P: buffer %q, want %q", got, "ab")
	}
}

// With verbose set, the failed line motions show nvi's v_eof / v_sof text.
func TestLineMotionPastEndVerbose(t *testing.T) {
	for _, c := range []struct{ keys, msg string }{
		{"5j", "Movement past the end-of-file"},
		{"Gj", "Already at end-of-file"},
		{"k", "Already at the beginning of the file"},
		{"j5k", "Movement past the beginning of the file"},
	} {
		e, _, _ := newTestEngine(t, "ab\ncd\nef\n")
		drive(e, ":set verbose\r")
		drive(e, c.keys)
		if e.scr.msg != c.msg {
			t.Errorf("%s: msg %q, want %q", c.keys, e.scr.msg, c.msg)
		}
	}
}

// A '.' whose replayed command fails (here 5. of a C, whose c$ goes past the
// end) stops there: the rest of the recorded keys -- the inserted "xx" -- must
// not run as new commands (two x deletes). The count 5 is still kept for the
// next dot, as in nvi (vi/vi.c v_cmd stores it in DOT before the command
// runs), so j0. fails the same way; 1. then works on the second line.
func TestDotStopsWhenReplayFails(t *testing.T) {
	e, _, _ := newTestEngine(t, "abcd\nefgh\n")
	drive(e, "llCxx\x1b")
	if got := bufText(e); got != "abxx\nefgh" {
		t.Fatalf("setup: buffer %q", got)
	}
	drive(e, "5.")
	if got := bufText(e); got != "abxx\nefgh" {
		t.Fatalf("5. after a failed C ran the leftover keys: buffer %q", got)
	}
	drive(e, "j0.")
	if got := bufText(e); got != "abxx\nefgh" {
		t.Fatalf("j0. did not keep the count 5: buffer %q", got)
	}
	drive(e, "1.")
	if got := bufText(e); got != "abxx\nxx" {
		t.Fatalf("1.: buffer %q, want %q", got, "abxx\nxx")
	}
}

// TestUnknownKeyDropsPrefix (D604): a key that is no vi command ends the
// command, so the count and the buffer typed before it are not left for the
// next one (nvi vi/vi.c v_cmd). Checked against the nvi oracle.
func TestUnknownKeyDropsPrefix(t *testing.T) {
	const text = "1\n2\n3\n4\n5\n6"
	for _, c := range []struct{ keys, want string }{
		{"3gjx", "1\n\n3\n4\n5\n6"},
		{"3=jx", "1\n\n3\n4\n5\n6"},
		{"3\x0bjx", "1\n\n3\n4\n5\n6"},
		{"3g2jx", "1\n2\n\n4\n5\n6"},
		{"\"agddj\"ap", "2\n3\n4\n5\n6"}, // buffer a is empty
		{"\"a\x0bddj\"ap", "2\n3\n4\n5\n6"},
		{"\"a3gddjp", "2\n3\n1\n4\n5\n6"},
	} {
		e, _, _ := newTestEngine(t, text+"\n")
		driveTerm(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%q: text %q, want %q", c.keys, got, c.want)
		}
	}
	// It fails a map, as it does with no count: the mapped keys after it
	// are discarded.
	e, _, _ := newTestEngine(t, text+"\n")
	if err := e.RunEx("map ; 3gj"); err != nil {
		t.Fatal(err)
	}
	driveTerm(e, ";x")
	if got, want := bufText(e), "\n2\n3\n4\n5\n6"; got != want {
		t.Errorf("mapped 3gj: text %q, want %q", got, want)
	}
}
