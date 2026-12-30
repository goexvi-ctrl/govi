package engine

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// lrFixture is catalog D143's fixture: a 120-column line, "short", and a
// 200-column line.
func lrFixture() string {
	l1 := strings.Repeat("0123456789", 12)
	l3 := ""
	for i := 0; i < 20; i++ {
		l3 += fmt.Sprintf("%c123456789", 'a'+i)
	}
	return l1 + "\nshort\n" + l3 + "\n"
}

type lrCase struct {
	name       string
	content    string // "" is lrFixture
	rows, cols int    // text rows and columns; 0 is 23x80 (a 24x80 terminal)
	keys       string // driveCtl keys
	line       int64  // the cursor line, 0 to skip
	col        int    // the cursor column, -1 to skip
	left       int    // s.leftCol, -1 to skip
	x          int    // the cursor's screen column, -1 to skip
}

// TestLeftRightShift checks the shift, the cursor's screen column and the
// column j and k keep against nvi (vs_paint 7e, vs_line, vs_column), with
// the values the goterm comparison of D143 gave on a 24x80 screen.
func TestLeftRightShift(t *testing.T) {
	many := strings.Repeat("x", 60) + "\n\n" + strings.Repeat("y", 60) + "\n"
	cases := []lrCase{
		{name: "dollar", keys: ":set leftright\r$", line: 1, col: 119, left: 48, x: 71},
		{name: "80l", keys: ":set leftright\r80l", line: 1, col: 80, left: 16, x: 64},
		{name: "79l", keys: ":set leftright\r79l", line: 1, col: 79, left: 0, x: 79},
		{name: "72l", keys: ":set leftright\r72l", line: 1, col: 72, left: 0, x: 72},
		{name: "back to 0", keys: ":set leftright\r$0", line: 1, col: 0, left: 0, x: 0},
		// A shift makes the cursor's column the one j keeps (nvi
		// leftright_warp: rcm = vs_column), so 100|j onto "short" and j
		// again land on column 4, not 99.
		{name: "100|j", keys: ":set leftright\r100|j", line: 2, col: 4, left: 0, x: 4},
		{name: "100|jj", keys: ":set leftright\r100|jj", line: 3, col: 4, left: 0, x: 4},
		// An empty line counts as a shift to 0 even from 0, so it resets
		// the column too.
		{name: "empty line", content: many, keys: ":set leftright\r50|jj", line: 3, col: 0, left: 0, x: 0},
		{name: "sidescroll=4", keys: ":set leftright sidescroll=4\r$", line: 1, col: 119, left: 40, x: 79},
		{name: "sidescroll=100", keys: ":set leftright sidescroll=100\r$", line: 1, col: 119, left: 100, x: 19},
		{name: "sidescroll=1", keys: ":set leftright sidescroll=1\r81|", line: 1, col: 80, left: 1, x: 79},
		{name: "back by 4", keys: ":set leftright sidescroll=4\r$40|", line: 1, col: 39, left: 36, x: 3},
		{name: "A esc", keys: ":set leftright\rA12345\x1b", line: 1, col: 124, left: 48, x: 76},
		{name: "A typing", keys: ":set leftright\rA12345", line: 1, col: 125, left: 48, x: 77},
		{name: "A on 79", content: strings.Repeat("x", 79) + "\n", keys: ":set leftright\rA", line: 1, col: 79, left: 0, x: 79},
		{name: "A on 80", content: strings.Repeat("x", 80) + "\n", keys: ":set leftright\rA", line: 1, col: 80, left: 16, x: 64},
		{name: "number $", keys: ":set leftright nu\r$", line: 1, col: 119, left: 48, x: 71},
		{name: "number 72|", keys: ":set leftright nu\r72|", line: 1, col: 71, left: 0, x: 79},
		{name: "number 73|", keys: ":set leftright nu\r73|", line: 1, col: 72, left: 16, x: 56},
		{name: "list $jj", keys: ":set leftright list\r$jj", line: 3, col: 199, left: 128, x: 71},
		{name: "narrow", rows: 9, cols: 20, keys: ":set leftright\r$", line: 1, col: 119, left: 112, x: 7},
		{name: "noleftright", keys: ":set leftright\r$:set noleftright\r", line: 1, col: 119, left: -1, x: -1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			content := c.content
			if content == "" {
				content = lrFixture()
			}
			e, _, _ := newTestEngine(t, content)
			if c.rows == 0 {
				e.Resize(23, 80)
			} else {
				e.Resize(c.rows, c.cols)
			}
			driveCtl(e, c.keys)
			s := e.scr
			if c.line != 0 && (s.cursor.Line != c.line || s.cursor.Col != c.col) {
				t.Errorf("cursor %+v, want line %d col %d", s.cursor, c.line, c.col)
			}
			if c.left >= 0 && s.leftCol != c.left {
				t.Errorf("leftCol %d, want %d", s.leftCol, c.left)
			}
			if c.x >= 0 {
				if got := s.lrCursorX(); got != c.x {
					t.Errorf("cursor x %d, want %d", got, c.x)
				}
			}
			if s.leftright() && s.screenLines(1) != 1 {
				t.Errorf("screenLines(1) = %d, want 1", s.screenLines(1))
			}
		})
	}
}

// TestLeftRightOvershoot is D505: a sidescroll step that jumps past the
// cursor makes nvi crash (vs_paint 7e leaves the offset beyond the cursor
// column and the cursor's screen column underflows). govi stops the shift at
// the cursor's column, which goes to the left of the screen. Steps that do
// not overshoot are unchanged (they match nvi).
func TestLeftRightOvershoot(t *testing.T) {
	long := strings.Repeat("0123456789", 30) + "\nshort\n"
	cases := []lrCase{
		{name: "80l by 100", content: long, keys: ":set leftright sidescroll=100\r80l", line: 1, col: 80, left: 80, x: 0},
		{name: "81l by 100", content: long, keys: ":set leftright sidescroll=100\r81l", line: 1, col: 81, left: 81, x: 0},
		{name: "$ by 100", content: long, keys: ":set leftright sidescroll=100\r$", line: 1, col: 299, left: 299, x: 0},
		{name: "81| by 160", content: long, keys: ":set leftright sidescroll=160\r81|", line: 1, col: 80, left: 80, x: 0},
		{name: "$ by 159", content: long, keys: ":set leftright sidescroll=159\r$", line: 1, col: 299, left: 299, x: 0},
		{name: "narrow 21|", content: long, rows: 9, cols: 20, keys: ":set leftright sidescroll=40\r21|", line: 1, col: 20, left: 20, x: 0},
		{name: "narrow 150|", content: long, rows: 9, cols: 20, keys: ":set leftright sidescroll=40\r150|", line: 1, col: 149, left: 149, x: 0},
		{name: "narrow number 13|", content: long, rows: 9, cols: 20, keys: ":set leftright number\r13|", line: 1, col: 12, left: 12, x: 0},
		{name: "narrow number o", content: long, rows: 9, cols: 20, keys: ":set leftright number\roabcdefghijkl", line: 2, col: 12, left: 12, x: 0},
		// No overshoot: as nvi.
		{name: "80l by 79", content: long, keys: ":set leftright sidescroll=79\r80l", line: 1, col: 80, left: 79, x: 1},
		{name: "$ by 79", content: long, keys: ":set leftright sidescroll=79\r$", line: 1, col: 299, left: 237, x: 62},
		{name: "narrow 21| by 20", content: long, rows: 9, cols: 20, keys: ":set leftright sidescroll=20\r21|", line: 1, col: 20, left: 20, x: 0},
		{name: "narrow number 12|", content: long, rows: 9, cols: 20, keys: ":set leftright number\r12|", line: 1, col: 11, left: 0, x: 19},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, _, _ := newTestEngine(t, c.content)
			if c.rows == 0 {
				e.Resize(23, 80)
			} else {
				e.Resize(c.rows, c.cols)
			}
			driveCtl(e, c.keys)
			s := e.scr
			if s.cursor.Line != c.line || s.cursor.Col != c.col {
				t.Errorf("cursor %+v, want line %d col %d", s.cursor, c.line, c.col)
			}
			if s.leftCol != c.left {
				t.Errorf("leftCol %d, want %d", s.leftCol, c.left)
			}
			if got := s.lrCursorX(); got != c.x {
				t.Errorf("cursor x %d, want %d", got, c.x)
			}
		})
	}
}

// TestLeftRightOff checks that :set noleftright goes back to folding the
// lines, with the cursor where it was in the wrapped layout.
func TestLeftRightOff(t *testing.T) {
	e, _, _ := newTestEngine(t, lrFixture())
	e.Resize(23, 80)
	driveCtl(e, ":set leftright\r$:set noleftright\r")
	if got := e.scr.screenLines(1); got != 2 {
		t.Errorf("screenLines(1) = %d, want 2", got)
	}
	if got := e.scr.cursorSub(); got != 1 {
		t.Errorf("cursor row %d, want 1", got)
	}
	if vp := e.scr.viewport(); vp.LeftRight {
		t.Errorf("viewport still leftright: %+v", vp)
	}
}

// TestLeftRightRuler: nvi's ruler is vs_column, which takes the line
// number's width off even on a shifted row that draws no number.
func TestLeftRightRuler(t *testing.T) {
	for _, c := range []struct{ set, want string }{
		{"leftright ruler", "1,120"},
		{"leftright nu ruler", "1,112"},
	} {
		e, _, _ := newTestEngine(t, lrFixture())
		e.Resize(23, 80)
		driveCtl(e, ":set "+c.set+"\r$")
		got := strings.TrimSpace(view{e.scr}.statusLine())
		if got != c.want {
			t.Errorf(":set %s, $: ruler %q, want %q", c.set, got, c.want)
		}
	}
}

// TestLeftRightRowStart checks the column H, M, L and the scroll commands
// take from a shifted row (nvi c_sboff, and c_scoff 255 for a line that
// ends left of the shift), and that nonblank from past the end of the line
// gives column 0.
func TestLeftRightRowStart(t *testing.T) {
	cases := []struct {
		name, content, keys string
		rows                int
		line                int64
		col                 int
	}{
		{"H short", "aaaa\n" + strings.Repeat("b", 150) + "\n  cc\n" + strings.Repeat("d", 100) + "\n", ":set leftright\rj$H", 23, 1, 0},
		{"L short", strings.Repeat("b", 150) + "\naaaa\n  cc\n", ":set leftright\r$L", 23, 3, 0},
		{"M short", strings.Repeat("b", 150) + "\naaaa\n  cc\n", ":set leftright\r$M", 23, 2, 0},
		{"H blanks", strings.Repeat(" ", 90) + "x\n" + strings.Repeat("b", 150) + "\n", ":set leftright\rj$H", 23, 1, 90},
		{"H exact", strings.Repeat("a", 80) + "  xy\n" + strings.Repeat("b", 150) + "\n", ":set leftright\rj$H", 23, 1, 82},
		{"H ends at shift", strings.Repeat("a", 80) + "\n" + strings.Repeat("b", 150) + "\n", ":set leftright\rj$H", 23, 1, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, _, _ := newTestEngine(t, c.content)
			e.Resize(c.rows, 80)
			driveCtl(e, c.keys)
			if got := e.scr.cursor; got.Line != c.line || got.Col != c.col {
				t.Errorf("cursor %+v, want line %d col %d", got, c.line, c.col)
			}
		})
	}
}

// TestLeftRightScrollKeepsShift: ^F and ^D move the map by lines and keep
// the shift; the cursor goes to the first character shown on its row.
func TestLeftRightScrollKeepsShift(t *testing.T) {
	var b strings.Builder
	b.WriteString(strings.Repeat("b", 150) + "\n")
	for i := 0; i < 40; i++ {
		b.WriteString(strings.Repeat("c", 120) + "\n")
	}
	e, _, _ := newTestEngine(t, b.String())
	e.Resize(5, 80)
	driveCtl(e, ":set leftright\r$")
	if e.scr.leftCol != 80 {
		t.Fatalf("leftCol %d, want 80", e.scr.leftCol)
	}
	driveCtl(e, "\x04") // ^D
	if e.scr.leftCol != 80 || e.scr.cursor.Col != 80 {
		t.Errorf("after ^D leftCol %d cursor %+v, want 80 and col 80", e.scr.leftCol, e.scr.cursor)
	}
	driveCtl(e, "G") // a map fill starts from shift 0
	if e.scr.leftCol != 0 {
		t.Errorf("after G leftCol %d, want 0", e.scr.leftCol)
	}
}

// TestLeftRightColonLine: the colon line scrolls sideways on its own row,
// starting unshifted for each command (nvi's info line SMAP entry).
func TestLeftRightColonLine(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(23, 80)
	driveCtl(e, ":set leftright\r:"+strings.Repeat("abcdefghij", 10))
	if e.scr.colonLeft != 32 {
		t.Fatalf("colonLeft %d, want 32", e.scr.colonLeft)
	}
	msg, _ := view{e.scr}.Message()
	if want := strings.Repeat("bcdefghija", 7)[:69]; msg != want {
		t.Errorf("colon line %q, want %q", msg, want)
	}
	driveCtl(e, "\r:b") // the long line fails as a command
	if e.scr.colonLeft != 0 {
		t.Errorf("a new colon line starts at shift %d", e.scr.colonLeft)
	}
	if msg, _ := (view{e.scr}).Message(); msg != ":b" {
		t.Errorf("colon line %q, want \":b\"", msg)
	}
	// With number set the first shift comes at the screen width less the
	// number (nvi SCREEN_COLS), as for a text row.
	e, _, _ = newTestEngine(t, "x\n")
	e.Resize(23, 80)
	driveCtl(e, ":set leftright nu\r:"+strings.Repeat("c", 75))
	if e.scr.colonLeft != 16 {
		t.Errorf("colonLeft with number %d, want 16", e.scr.colonLeft)
	}
}

func lrText(gl []LRGlyph) string {
	var b strings.Builder
	for _, g := range gl {
		for _, c := range g.Cells {
			if c.Rune == 0 {
				b.WriteByte('_')
				continue
			}
			b.WriteRune(c.Rune)
		}
	}
	return b.String()
}

// TestLeftRightLayout checks vs_line's drawing of a shifted row.
func TestLeftRightLayout(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		list  bool
		off   int
		width int
		want  string
	}{
		{"unshifted", "abcdef", false, 0, 4, "abcd"},
		{"shifted", "abcdef", false, 2, 10, "cdef"},
		// vs_line measures the tabs of a shifted row from its screen
		// column 0: the tab under column 3 shows 8 less its 2 hidden
		// columns, and b is drawn at 6, not at 8-3 = 5; the tab after it
		// ends at screen column 8, one column wide.
		{"tab from the row", "a\tb\tc", false, 3, 20, "      b c"},
		{"tab aligned", "a\tb\tc", false, 8, 20, "b       c"},
		{"control split", "x\x01y", false, 2, 10, "Ay"},
		{"list dollar", "abc", true, 1, 10, "bc$"},
		{"list past end", "abc", true, 10, 10, "$"},
		{"list empty shifted", "", true, 10, 10, ""},
		{"list empty", "", true, 0, 10, "$"},
		{"list cut", "abcdef", true, 0, 6, "abcdef"},
		{"list tab", "a\tb", true, 2, 10, "Ib$"},
		{"wide split left", "\u65e5x", false, 1, 10, " x"},
		{"wide split right", "ab\u65e5", false, 0, 3, "ab "},
		{"wide whole", "\u65e5x", false, 0, 10, "\u65e5_x"},
		{"ends at the shift", "abc", false, 3, 10, ""},
	}
	for _, c := range cases {
		dl := makeDisplayLine([]rune(c.text), 8, c.list)
		got := lrText(LeftRightLayout(dl, c.off, 8, c.width, true))
		if got != c.want {
			t.Errorf("%s: %q off %d width %d = %q, want %q", c.name, c.text, c.off, c.width, got, c.want)
		}
	}
	// The cursor: the last column of its character, or the first in
	// insert mode, or just past the line.
	dl := makeDisplayLine([]rune("a\tb"), 8, false)
	gl := LeftRightLayout(dl, 0, 8, 80, true)
	for _, c := range []struct {
		col    int
		insert bool
		want   int
	}{{0, false, 0}, {1, false, 7}, {1, true, 1}, {2, false, 8}, {3, true, 9}} {
		if got := LeftRightCursorX(gl, c.col, c.insert); got != c.want {
			t.Errorf("cursor x of col %d insert %v = %d, want %d", c.col, c.insert, got, c.want)
		}
	}
	if got := LeftRightIndexAt(dl, gl, 5); got != 1 {
		t.Errorf("index at x 5 = %d, want 1", got)
	}
	if got := LeftRightIndexAt(dl, gl, 30); got != 3 {
		t.Errorf("index at x 30 = %d, want 3", got)
	}
}

// TestLeftRightNoTabCut: a leftright line is not folded, so a tab is never
// cut at the right margin (nvi vs_columns: no TAB_RESET with leftright).
func TestLeftRightNoTabCut(t *testing.T) {
	e, _, _ := newTestEngine(t, "\t\t\tx\n")
	e.Resize(10, 10)
	driveCtl(e, ":set leftright\r")
	if got := e.scr.displayWidth(1); got != 25 {
		t.Errorf("displayWidth = %d, want 25", got)
	}
	driveCtl(e, "$")
	if e.scr.leftCol != 16 || e.scr.lrCursorX() != 8 {
		t.Errorf("leftCol %d x %d, want 16 and 8", e.scr.leftCol, e.scr.lrCursorX())
	}
}

// TestLeftRightShiftMath covers lrShift's step arithmetic, including
// sidescroll values that would overflow a step at a time.
func TestLeftRightShiftMath(t *testing.T) {
	cases := []struct {
		off, cnt, first, cols, ss int
		want                      int
		changed                   bool
	}{
		{0, 120, 80, 80, 16, 48, true},
		{0, 80, 80, 80, 16, 0, false},
		{0, 81, 80, 80, 16, 16, true},
		{0, 73, 72, 80, 16, 16, true},
		{0, 72, 72, 80, 16, 0, false},
		{48, 10, 80, 80, 16, 0, true},
		{48, 40, 80, 80, 16, 32, true},
		{48, 48, 80, 80, 16, 32, true},
		{48, 49, 80, 80, 16, 48, false},
		{40, 39, 80, 80, 4, 36, true},
		{0, 0, 80, 80, 16, 0, true}, // an empty line
		{5, 4, 80, 80, 3, 2, true},
		{0, 1000000, 80, 80, 1, 1000000 - 80, true},
		// A step past the cursor stops at its column (D505).
		{0, 100, 80, 80, math.MaxInt, 99, true},
		{10, 100, 80, 80, math.MaxInt, 99, true},
		{0, 81, 80, 80, 100, 80, true},
		{0, 300, 80, 80, 100, 299, true},
		{0, 13, 12, 20, 16, 12, true},
		{0, 81, 80, 80, 81, 80, true},
		{0, 81, 80, 80, 79, 79, true}, // lands on the cursor: kept
		{math.MaxInt, 5, 80, 80, math.MaxInt, 0, true},
	}
	for _, c := range cases {
		got, ok := lrShift(c.off, c.cnt, c.first, c.cols, c.ss)
		if got != c.want || ok != c.changed {
			t.Errorf("lrShift(%d, %d, %d, %d, %d) = %d %v, want %d %v",
				c.off, c.cnt, c.first, c.cols, c.ss, got, ok, c.want, c.changed)
		}
	}
}

// D143: with leftright, an incremental search shifts the screen to the match
// while the pattern is typed (nvi txt_isrch calls vs_refresh), and back when
// the search is given up. Positions are nvi's, from the goterm comparison.
func TestLeftRightSearchIncr(t *testing.T) {
	line := ""
	for i := 0; i < 30; i++ {
		line += fmt.Sprintf("w%d ", i)
	}
	for _, c := range []struct {
		keys         string
		col, left, x int
	}{
		{"/w2", 6, 0, 6},
		{"/w29", 106, 32, 74},
		{"/w29x", 106, 32, 74},        // no match: the screen stays
		{"/w29\x7f\x7f\x7f", 0, 0, 0}, // erased
		{"/w29x\x03", 0, 0, 0},        // given up
		{"/w29\r", 106, 32, 74},
		{"d/w29", 106, 32, 74},
	} {
		e, _, _ := newTestEngine(t, line+"\nshort\n")
		e.Resize(23, 80)
		driveCtl(e, ":set leftright searchincr\r"+c.keys)
		s := e.scr
		if x := s.lrCursorX(); s.cursor.Col != c.col || s.leftCol != c.left || x != c.x {
			t.Errorf("%q: column %d shift %d screen column %d, want %d %d %d",
				c.keys, s.cursor.Col, s.leftCol, x, c.col, c.left, c.x)
		}
	}
}
