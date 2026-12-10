package engine

import (
	"reflect"
	"strings"
	"testing"

	"govi/engine/mark"
)

// fz12 is twelve lines l1..l12.
const fz12 = "l1\nl2\nl3\nl4\nl5\nl6\nl7\nl8\nl9\nl10\nl11\nl12\n"

// D073: :z prints a window of lines (nvi ex/ex_z.c). The expected output
// is nvi's, from ex batch runs on the same file. A batch script starts on
// the last line. The window option is 7 here unless a count is given, so
// the window is 6 lines.
func TestExZForms(t *testing.T) {
	dash := zDashes
	cases := []struct{ cmds, out, err string }{
		// No type: the line at the top; with no address, the next line.
		{"z", "", ""},
		{"2z", "l2|l3|l4|l5|l6|l7", ""},
		{"1;z3", "l1|l2|l3|l4", ""},
		{"6z+", "l6|l7|l8|l9|l10|l11", ""},
		{"6z-", "l1|l2|l3|l4|l5|l6", ""},
		{"6z.", "l4|l5|l6|l7|l8", ""},
		{"9z^", "l1|l2|l3|l4|l5|l6", ""},
		{"6z=", "l4|l5|" + dash + "|l6|" + dash + "|l7", ""},
		{"6z=3", "l5|" + dash + "|l6|" + dash, ""},
		{"12z", "l12", ""},
		// The last line printed is the current line; = leaves it on the
		// line. The flags print the current line again, but not after =
		// (nvi tests E_CLRFLAG in the parsed flags, where it is E_C_EQUAL).
		{"6z.3 #;.=", "     5  l5|     6  l6|     7  l7|     7  l7|7", ""},
		{"6z=3 #;.=", "     5  l5|" + dash + "|     6  l6|" + dash + "|6", ""},
		{"6z3 -l;.=", "l6$|l7$|l8$|l7$|7", ""},
		// More than one type is no type.
		{"6z-.2", "l6|l7", ""},
		// A zero count prints nothing for + - ^ and everything for . =,
		// as nvi's unsigned arithmetic does; a count past 2^32 wraps.
		{"6z0;.=", "|5", ""},
		{"6z.0", "l1|l2|l3|l4|l5|l6|l7|l8|l9|l10|l11|l12", ""},
		{"6z4294967298;.=", "l6|l7|7", ""},
		// z. sets the previous context mark.
		{"3z.1;''=", "l3|12", ""},
		// Inside :g the address is the default one.
		{"g/1/z1", "l2|l11|l12", ""},
		{"0z", "", "The z command doesn't permit an address of 0"},
		{"20z", "", "Illegal address: only 12 lines in the file"},
		{"6z!", "", "Usage: " + zUsage},
		{"6z 1 2", "", "Usage: " + zUsage},
		// The argument is parsed before the address is checked.
		{"0z x", "", "Usage: " + zUsage},
		{"20z 3 x", "", "Usage: " + zUsage},
		{"z99999999999999999999", "", "Address value overflow"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, fz12)
		e.SetBatchMode()
		e.EnterEx()
		e.scr.cursor = Pos{Line: 12}
		if _, msg := exBatch(e, "set window=7"); msg != "" {
			t.Fatal(msg)
		}
		var outs []string
		errText := ""
		for _, cmd := range strings.Split(c.cmds, ";") {
			out, msg := exBatch(e, cmd)
			outs = append(outs, out)
			if msg != "" {
				errText = msg
				break
			}
		}
		if got := strings.Join(outs, "|"); got != c.out || errText != c.err {
			t.Errorf("%q: output %q error %q, want %q %q", c.cmds, got, errText, c.out, c.err)
		}
	}
}

// D073: from vi :z shows the lines in the overlay and leaves the cursor on
// the last line printed, at column 0 (nvi ex_pr; v_ex_done). The window
// is the window option less one.
func TestExZVi(t *testing.T) {
	e, _, _ := newTestEngine(t, "  a1\n  b2\n  c3\n  d4\n  e5\n  f6\n  g7\n  h8\n")
	e.Resize(24, 80)
	drive(e, ":set window=4\r") // three lines
	drive(e, "3G$:z\r")
	if lines, _, _ := page(e); !reflect.DeepEqual(lines, []string{"  d4", "  e5", "  f6"}) {
		t.Fatalf(":z overlay %q", lines)
	}
	drive(e, "\x1b")
	if c := e.scr.cursor; c != (Pos{Line: 6, Col: 0}) {
		t.Fatalf(":z cursor %+v, want line 6 column 0", c)
	}
	// z= keeps the cursor on the line.
	drive(e, ":4z=\r")
	want := []string{"  c3", zDashes, "  d4", zDashes}
	if lines, _, _ := page(e); !reflect.DeepEqual(lines, want) {
		t.Fatalf(":4z= overlay %q, want %q", lines, want)
	}
	drive(e, "\x1b")
	if c := e.scr.cursor; c.Line != 4 {
		t.Fatalf(":4z= cursor %+v, want line 4", c)
	}
	// z. sets the previous context mark.
	drive(e, "2G:6z.\r\x1b")
	if m, ok := e.scr.marks.Get(mark.PrevContext); !ok || m.Line != 2 {
		t.Fatalf("'' after :6z. = %+v %v, want line 2", m, ok)
	}
	drive(e, ":0z\r")
	if got := msgOf(e); got != "The z command doesn't permit an address of 0." {
		t.Fatalf(":0z message %q", got)
	}
}

// D073: the hyphens of :z= break at the screen width, as on nvi's ex
// screen.
func TestExZDashesNarrow(t *testing.T) {
	e, _, _ := newTestEngine(t, fz12)
	e.Resize(9, 30)
	e.EnterEx()
	e.ExFeedLine("set window=7") // takes the file's message
	out := e.ExFeedLine("5z=3")
	want := []string{"l4", strings.Repeat("-", 30), strings.Repeat("-", 10), "l5",
		strings.Repeat("-", 30), strings.Repeat("-", 10)}
	if !reflect.DeepEqual(out, want) {
		t.Fatalf("5z=3 at 30 columns: %q, want %q", out, want)
	}
}
