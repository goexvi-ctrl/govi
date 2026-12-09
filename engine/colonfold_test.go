package engine

import (
	"strings"
	"testing"
)

// A tab on a wrapped colon line takes its stop from the start of the row,
// and one that reaches the margin is cut there (nvi vs_line TAB_OFF /
// TAB_RESET). D463, D424.

func TestFormatColonLineSecondRowTab(t *testing.T) {
	// 60 columns. ':' + 81 a's is column 22 of the second row; a tabstop of
	// 8 from there is 2 spaces, so the cursor column is 24. Counted from
	// the start of the line it would have been 6 spaces (column 28).
	line := append([]rune{':'}, []rune(strings.Repeat("a", 81))...)
	line = append(line, '\t')
	got := []rune(FormatColonLine(line, 8, false, 60))
	if len(got) != 84 {
		t.Fatalf("len = %d, want 84", len(got))
	}
	if string(got[60:82]) != strings.Repeat("a", 22) || got[82] != ' ' || got[83] != ' ' {
		t.Fatalf("second row = %q", string(got[60:]))
	}
}

func TestFormatColonLineTabAfterWrap(t *testing.T) {
	// ':' + 70 b's, then a tab and x, on 60 columns. The tab is at column
	// 11 of the second row (11%8 == 3), so it is 5 spaces and x follows.
	line := append([]rune{':'}, []rune(strings.Repeat("b", 70))...)
	line = append(line, '\t', 'x')
	got := []rune(FormatColonLine(line, 8, false, 60))
	if len(got) != 77 {
		t.Fatalf("len = %d, want 77", len(got))
	}
	want := strings.Repeat("b", 11) + "     x"
	if string(got[60:]) != want {
		t.Fatalf("second row = %q, want %q", string(got[60:]), want)
	}
}

func TestFormatColonLineTabCutAtMargin(t *testing.T) {
	// :set ts=50, then two tabs and ab, on 80 columns. The second tab is
	// cut at the margin, so ab starts at column 0 of the next row.
	got := []rune(FormatColonLine([]rune(":\t\tab"), 50, false, 80))
	if len(got) != 82 || string(got[80:]) != "ab" {
		t.Fatalf("got len %d tail %q", len(got), string(got[80:]))
	}
	for i := 1; i < 80; i++ {
		if got[i] != ' ' {
			t.Fatalf("col %d = %q, want space", i, got[i])
		}
	}

	// A tab wider than the screen (ts=100 on 80 columns) is cut the same way.
	got = []rune(FormatColonLine([]rune(":\tab"), 100, false, 80))
	if len(got) != 82 || string(got[80:]) != "ab" {
		t.Fatalf("wide tab len %d tail %q", len(got), string(got[80:]))
	}

	// Three tabs at ts=100 on 220 columns: the third is cut, ab at column 0.
	got = []rune(FormatColonLine([]rune(":\t\t\tab"), 100, false, 220))
	if len(got) != 222 || string(got[220:]) != "ab" {
		t.Fatalf("three tabs len %d tail %q", len(got), string(got[220:]))
	}
}

func TestFormatColonLineHugeTabstop(t *testing.T) {
	// A tabstop of a billion must not allocate a billion spaces. The tab
	// fills only the rest of the row.
	got := []rune(FormatColonLine([]rune(":\tX"), 1000000000, false, 40))
	if len(got) != 41 || got[0] != ':' || got[40] != 'X' {
		t.Fatalf("len %d got %q", len(got), string(got))
	}
	for i := 1; i < 40; i++ {
		if got[i] != ' ' {
			t.Fatalf("col %d = %q, want space", i, got[i])
		}
	}
}

func TestFormatColonLineUnfoldedAndList(t *testing.T) {
	// width 0 is one unbroken row, and a short tab on a wide row is too.
	if got := FormatColonLine([]rune("a\tb"), 8, false, 0); got != "a       b" {
		t.Fatalf("width 0 = %q", got)
	}
	if got := FormatColonLine([]rune("a\tb"), 8, false, 80); got != "a       b" {
		t.Fatalf("width 80 = %q", got)
	}
	// list mode still shows ^I; the width does not turn it into spaces.
	if got := FormatColonLine([]rune("a\tb"), 8, true, 4); got != "a^Ib" {
		t.Fatalf("list = %q", got)
	}
}

func TestWalkDisplayStringExactFill(t *testing.T) {
	if x, y := WalkDisplayString("abcd", 5, nil); x != 4 || y != 0 {
		t.Fatalf("short = (%d,%d), want (4,0)", x, y)
	}
	if x, y := WalkDisplayString("abcde", 5, nil); x != 0 || y != 1 {
		t.Fatalf("exact = (%d,%d), want (0,1)", x, y)
	}
	if x, y := WalkDisplayString("abcdef", 5, nil); x != 1 || y != 1 {
		t.Fatalf("over = (%d,%d), want (1,1)", x, y)
	}
}

func TestColonDisplaySecondRowTab(t *testing.T) {
	e, _, _ := newTestEngine(t, "hello\n")
	e.Resize(7, 60)
	drive(e, ":"+strings.Repeat("a", 81)+"\x16\t")
	got := []rune((view{e.scr}).colonDisplayMessage())
	if len(got) != 84 || string(got[82:]) != "  " {
		t.Fatalf("message len %d tail %q", len(got), string(got[82:]))
	}
}

func TestColonDisplayHugeTabstop(t *testing.T) {
	e, _, _ := newTestEngine(t, "hello\n")
	e.Resize(6, 40)
	drive(e, ":set ts=1000000000\r:\tX")
	got := []rune((view{e.scr}).colonDisplayMessage())
	if len(got) != 41 || got[40] != 'X' {
		t.Fatalf("message len %d", len(got))
	}
}

// A combining mark takes no column: it is put at its base character's cell
// with width 0, and a leading mark with no base is dropped.
func TestWalkDisplayStringCombiningMark(t *testing.T) {
	type put struct{ x, y, cw int }
	var got []put
	x, y := WalkDisplayString("́éx", 5, func(px, py int, r rune, cw int) {
		got = append(got, put{px, py, cw})
	})
	want := []put{{0, 0, 1}, {0, 0, 0}, {1, 0, 1}}
	if x != 2 || y != 0 || len(got) != len(want) {
		t.Fatalf("end (%d,%d), puts %v; want (2,0), %v", x, y, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("puts %v, want %v", got, want)
		}
	}
}
