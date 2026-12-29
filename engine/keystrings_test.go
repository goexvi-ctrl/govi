package engine

import (
	"strings"
	"testing"
)

// TestKeyStringsInMaps: the string of a cursor or editing key is that key in
// a map's right side and in an @ buffer, as nvi's maps from the terminal's
// description make it (cl/cl_term.c); each result is nvi's under
// TERM=xterm-256color (D517).
func TestKeyStringsInMaps(t *testing.T) {
	const up, down, home, end, del, ins = "\x1bOA", "\x1bOB", "\x1bOH", "\x1bOF", "\x1b[3~", "\x1b[2~"
	for _, c := range []struct{ name, set, rhs, want string }{
		{"up", "", up + "x", "l1 l2 l3 4 l5 l6"},
		{"count", "", "2" + up + "x", "l1 l2 3 l4 l5 l6"},
		{"motion", "", "d" + up, "l1 l2 l3 l6"},
		{"editing keys", "", end + home + del + ins + "zz\x1b", "l1 l2 l3 l4 zz5 l6"},
		{"insert mode", "", "iab" + up + "cd" + down + "ef\x1b", "l1 l2 l3 l4cd abl5ef l6"},
		{"text that begins as Up", "", "iX\x1bOAdam\x1b", "l1 l2 l3 ldam4 Xl5 l6"},
		{"Home is no key in input", "", "iX\x1bOHello\x1b", "l1 l2 l3 l4 Hello Xl5 l6"},
		{"F1 is no key", "", "\x1bOPlum\x1b", "l1 l2 l3 l4 Plum l5 l6"},
		{"another form of Up", "", "\x1b[Ax", "l1 l2 l3 l4 l5 l6"},
		{"read unmapped", "", "r" + up + "zz\x1b", "l1 l2 l3 l4 Azz l5 l6"},
		{"quoted", "", "i\x16" + up + "\x1b", "l1 l2 l3 l4 \x1bOAl5 l6"},
		{"a map of k", "k 0jj", "2G" + up + "x", "l1 l2 l3 4 l5 l6"},
		{"up fails", "", "1G" + up + "dd", "l1 l2 l3 l4 l5 l6"},
	} {
		e, _, _ := newTestEngine(t, "l1\nl2\nl3\nl4\nl5\nl6\n")
		if lhs, rhs, ok := strings.Cut(c.set, " "); ok {
			e.scr.maps.command[lhs] = rhs
		}
		e.scr.maps.command["Q"] = c.rhs
		drive(e, "5GQ")
		if got := strings.ReplaceAll(bufText(e), "\n", " "); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}

	at := func(noremap bool) string {
		e, _, _ := newTestEngine(t, "2\x1bOAx\nl2\nl3\nl4\nl5\nl6\n")
		if noremap {
			drive(e, ":set noremap\r")
			e.scr.maps.command["Q"] = "\x1bOAx"
			drive(e, "5GQ")
		} else {
			drive(e, "\"ay$5G@a")
		}
		_, rest, _ := strings.Cut(bufText(e), "\n")
		return strings.ReplaceAll(rest, "\n", " ")
	}
	if got := at(false); got != "l2 3 l4 l5 l6" {
		t.Errorf("@ buffer: %q", got)
	}
	if got := at(true); strings.Contains(got, " 4 ") {
		t.Errorf("noremap: %q", got)
	}

	// A terminal with other strings.
	e, _, _ := newTestEngine(t, "l1\nl2\nl3\n")
	e.SetKeyStrings(map[string]SpecialKey{"\x1b[A": KeyUp})
	e.scr.maps.command["Q"] = "\x1b[Ax"
	drive(e, "3GQ")
	if got := bufText(e); got != "l1\n2\nl3" {
		t.Errorf("Up as ^[[A: %q", got)
	}
}

// TestMapOfKey: a map whose left side is the string of a cursor, editing or
// function key is run by the key, whichever form of the string the map has
// (D608).
func TestMapOfKey(t *testing.T) {
	shiftUp := KeyEvent{Key: KeyUp, Mods: ModShift}
	for _, c := range []struct {
		lhs  string
		ev   KeyEvent
		runs bool
	}{
		{"\x1bOA", KeyEvent{Key: KeyUp}, true},
		{"\x1b[A", KeyEvent{Key: KeyUp}, true},
		{"\x1b[B", KeyEvent{Key: KeyUp}, false},
		{"\x1b[1;2A", shiftUp, true},
		{"\x1b[a", shiftUp, true},
		{"\x1b[A", shiftUp, false},
		{"\x1b[1;2A", KeyEvent{Key: KeyUp}, false},
		{"\x1b[1;5D", KeyEvent{Key: KeyLeft, Mods: ModCtrl}, true},
		{"\x1b[5~", KeyEvent{Key: KeyPageUp}, true},
		{"\x1b[5;3~", KeyEvent{Key: KeyPageUp, Mods: ModAlt}, true},
		{"\x1b[Z", KeyEvent{Key: KeyBacktab}, true},
		{"\x1bOP", KeyEvent{Key: KeyFunc, FuncN: 1}, true},
		{"\x1b[15~", KeyEvent{Key: KeyFunc, FuncN: 5}, true},
		{"\x1b[24~", KeyEvent{Key: KeyFunc, FuncN: 12}, true},
		{"\x1b[24;2~", KeyEvent{Key: KeyFunc, FuncN: 12, Mods: ModShift}, true},
		{"\x1b[5~x", KeyEvent{Key: KeyPageUp}, false},
	} {
		e, _, _ := newTestEngine(t, "a\nb\nc\nd\n")
		e.scr.maps.command[c.lhs] = "$iX\x1b"
		drive(e, "2G")
		e.Input(c.ev)
		if got := strings.Contains(bufText(e), "X"); got != c.runs {
			t.Errorf("%q with %+v: ran %v, want %v", c.lhs, c.ev, got, c.runs)
		}
	}

	// A count, a map of a character and the key, :map!, and where keys are
	// read unmapped.
	up := KeyEvent{Key: KeyUp}
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\nfour\n")
	e.scr.maps.command["\x1bOA"] = "x"
	e.scr.maps.command["\x17\x1bOA"] = "~"
	e.scr.maps.insert["\x1bOA"] = "UP"
	drive(e, "2")
	e.Input(up)
	if got := string(e.scr.lineRunes(1)); got != "e" {
		t.Errorf("count: %q", got)
	}
	drive(e, "2G\x17")
	e.Input(up)
	if got := string(e.scr.lineRunes(2)); got != "Two" {
		t.Errorf("^W<Up>: %q", got)
	}
	drive(e, "3Gi")
	e.Input(up)
	drive(e, "\x1b:s/$/")
	e.Input(up)
	drive(e, "/\r")
	if got := string(e.scr.lineRunes(3)); got != "UPthreeUP" {
		t.Errorf(":map!: %q", got)
	}
	drive(e, "4Gfo") // on the "o"
	drive(e, "0f")
	e.Input(up)
	drive(e, "\x1b")
	if got := string(e.scr.lineRunes(4)); got != "four" {
		t.Errorf("f<Up>: %q", got)
	}

	// Keys with no map and no command leave no trace.
	for _, k := range []SpecialKey{KeyBacktab, KeyOther} {
		e, _, _ := newTestEngine(t, "one\n")
		e.Input(KeyEvent{Key: k})
		drive(e, "ia")
		e.Input(KeyEvent{Key: k})
		drive(e, "b\x1b:s/$/c")
		e.Input(KeyEvent{Key: k})
		drive(e, "d/\r")
		if got := bufText(e); got != "abonecd" || e.scr.msg != "" {
			t.Errorf("key %v: %q, message %q", k, got, e.scr.msg)
		}
	}
}

// TestKeyFollowsMapOfItsCommand: in command mode nvi's <Up> is a map to k, and
// so on, so with remap a map of k is for <Up> as well; each result is nvi's
// (D609). In text input the arrows stay plain movement (D223).
func TestKeyFollowsMapOfItsCommand(t *testing.T) {
	up := KeyEvent{Key: KeyUp}
	run := func(lhs, rhs string, set string, evs ...any) *Engine {
		e, _, _ := newTestEngine(t, "l1\nl2\nl3\nl4\nl5\nl6\n")
		e.SetTermKeys(map[string]KeyEvent{"\x1bOA": up})
		e.scr.maps.command[lhs] = rhs
		drive(e, set+"2G")
		for _, ev := range evs {
			switch v := ev.(type) {
			case string:
				drive(e, v)
			case SpecialKey:
				e.Input(KeyEvent{Key: v})
			}
		}
		return e
	}
	for _, c := range []struct {
		lhs, rhs, set string
		evs           []any
		line          int64
	}{
		{"k", "0jj", "", []any{KeyUp}, 4},
		{"k", "0jj", ":set noremap\r", []any{KeyUp}, 1},
		{"k", "0jj", "", []any{"\x1bOA"}, 4}, // the bytes came apart
		{"j", "jj", "", []any{KeyDown}, 6},   // the second j is mapped again, until one fails
		{"^", "3G", "", []any{KeyHome}, 3},
		{"$", "3G", "", []any{KeyEnd}, 3},
		{"x", "3G", "", []any{KeyDelete}, 3},
		{"i", "3G", "", []any{KeyInsert}, 3},
		{"\x06", "3G", "", []any{KeyPageDown}, 3},
		{"\x02", "3G", "", []any{KeyPageUp}, 3},
		{"kk", "5G", "", []any{KeyUp, "k"}, 5},
		{"kk", "5G", "", []any{KeyUp, "x"}, 1},
		{"j", "5G", "", []any{KeyUp}, 1},
	} {
		e := run(c.lhs, c.rhs, c.set, c.evs...)
		if got := e.cursor().Line; got != c.line {
			t.Errorf("map %q %q, %v: line %d, want %d", c.lhs, c.rhs, c.evs, got, c.line)
		}
	}
	if got := bufText(run("k", "j", "", "d", KeyUp)); got != "l1\nl4\nl5\nl6" {
		t.Errorf("d<Up> with a map of k to j: %q", got)
	}
	e := run("k", "0jj", "", "iZ", KeyUp, "Y\x1b")
	if got := bufText(e); got != "lY1\nZl2\nl3\nl4\nl5\nl6" {
		t.Errorf("text input: %q", got)
	}
}
