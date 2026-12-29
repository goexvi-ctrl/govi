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
