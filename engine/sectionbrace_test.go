package engine

import (
	"strings"
	"testing"

	"govi/engine/register"
)

// TestSectionBraceStopsOperator covers D417: as an operator target ]] also
// stops at a line starting with }, and the range runs through that line
// (nvi vi/v_section.c v_sectionf: ISMOTION && p[0] == '}', adjust2). From at
// or before the first nonblank whole lines go (VM_LMODE); from later in the
// line the range is characterwise and takes the } itself. A bare ]] does
// not stop there. Expected results are nvi's.
func TestSectionBraceStopsOperator(t *testing.T) {
	for _, c := range []struct {
		file, keys, want string
		line             int64
		col              int
	}{
		{"a\nbc\n}\nd e\n", "d]]", "d e", 1, 0},
		{"ab\nbc\n}\nd e\n", "ld]]", "a\nd e", 1, 0},
		{"ab\nbc\n} x\nd e\n", "ld]]", "a x\nd e", 1, 1},
		{"ab\nbc\n}\nd e\n}\nf\n", "d2]]", "f", 1, 0},
		{"ab\nbc\n}\nd e\n{\nf\n", "ld2]]", "a\n{\nf", 1, 0},
		{"ab\n}\nd e\n} x\nf\n", "2d]]", "f", 1, 0},
		// A count past the last } cuts to the end of the file (D377).
		{"ab\n}\nd e\n} x\nf\n", "3d]]", "", 1, 0},
		{"ab\nbc\nd e\n} x\n", "ld]]", "a x", 1, 1},
		{"ab\nbc\n}\nd e\n", "ly]]P", "ab\nbc\n}b\nbc\n}\nd e", 1, 1},
		{"ab\nbc\n}\nd e\n", "c]]X\x1b", "X\nd e", 1, 0},
		{"ab\nbc\n}\nd e\n", ">]]", "\tab\n\tbc\n\t}\nd e", 1, 1},
		{"ab\nbc\n}\nd e\nf\n}\ng\n", "ld]]j.", "a\ng", 2, 0},
		// A { on the last line ends the range before it (adjust1, ret1).
		{"ab\nbc\nd e\n{ x\n", "d]]", "{ x", 1, 0},
		// Without an operator } is no section boundary.
		{"ab\nbc\n}\nd e\n", "]]x", "ab\nbc\n}\nd ", 4, 1},
	} {
		e, _, _ := newTestEngine(t, c.file)
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%q on %q: text %q, want %q", c.keys, c.file, got, c.want)
		}
		if cur := e.scr.cursor; cur.Line != c.line || cur.Col != c.col {
			t.Errorf("%q on %q: cursor %d,%d, want %d,%d", c.keys, c.file,
				cur.Line, cur.Col, c.line, c.col)
		}
	}
	// The yank takes the } and the text before it, and leaves the cursor.
	e, _, _ := newTestEngine(t, "ab\nbc\n}\nd e\n")
	drive(e, "ly]]")
	r := e.scr.regs.Get(0)
	var got []string
	for _, ln := range r.Lines {
		got = append(got, string(ln.Unpack()))
	}
	if r.Kind != register.CharWise || strings.Join(got, "|") != "b|bc|}" {
		t.Errorf("ly]]: register %v %q, want characterwise b|bc|}", r.Kind, got)
	}
}
