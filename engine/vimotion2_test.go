package engine

import (
	"fmt"
	"strings"
	"testing"
)

func curAt(t *testing.T, e *Engine, line int64, col int, what string) {
	t.Helper()
	if e.scr.cursor.Line != line || e.scr.cursor.Col != col {
		t.Fatalf("%s: cursor at %+v, want line %d col %d", what, e.scr.cursor, line, col)
	}
}

func TestMatchMotion(t *testing.T) {
	e, _, _ := newTestEngine(t, "a(bcd)e\n")
	drive(e, "f(") // onto the '('
	drive(e, "%")
	curAt(t, e, 1, 5, "% to closing") // ')'
	drive(e, "%")
	curAt(t, e, 1, 1, "% back to opening")
}

// nvi's v_match pairs angle brackets too (vim's default matchpairs does not).
func TestMatchMotionAngle(t *testing.T) {
	e, _, _ := newTestEngine(t, "a <b> c\n")
	drive(e, "%") // first bracket at/after col 0 is the '<'
	curAt(t, e, 1, 4, "% to closing '>'")
	drive(e, "%")
	curAt(t, e, 1, 2, "% back to opening '<'")
	drive(e, "d%") // inclusive operator span, backward
	if got := bufText(e); got != "a  c" {
		t.Fatalf("d%% over <b>: buffer = %q, want %q", got, "a  c")
	}
}

func TestParagraphMotions(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\nb\n\nc\nd\n\ne\n")
	drive(e, "}")
	curAt(t, e, 3, 0, "} to first blank")
	drive(e, "}")
	curAt(t, e, 6, 0, "} to second blank")
	drive(e, "{")
	curAt(t, e, 3, 0, "{ back to first blank")
}

// TestParagraphNvi checks { and } against nvi vi/v_paragraph.c: lines
// holding only blanks are paragraph boundaries (D059), counts cross
// text/blank transitions rather than single blank lines, and at the end of
// the file an operator from at or before the first non-blank cuts whole lines,
// while one from the last character of the last line fails (D061). Lines are
// 1-based here; the cursor wants are what nvi shows.
func TestParagraphNvi(t *testing.T) {
	const (
		ws    = "a b\nc d\n   \ne f\ng h\n"
		para2 = "a b\nc d\n\ne f\ng h\n"
		runs  = "a\n\n\nb\n\nc\nd\n"
		ind   = "  a b\n  c d\n\n  e f\n  g h\n"
		text6 = "alpha beta gamma delta\nthree four five six\nseven\neight\nnine\nten\n"
	)
	cases := []struct {
		name, content, keys, want string
		line                      int64
		col, bells                int
	}{
		// D059: whitespace-only lines end a paragraph.
		{"ws }", ws, "}", "", 3, 0, 0},
		{"ws G{", ws, "G{", "", 3, 0, 0},
		{"ws d}", ws, "d}", "   \ne f\ng h", 1, 0, 0},
		{"ws >}", ws, ">}", "\ta b\n\tc d\n   \ne f\ng h", 1, 1, 0},
		{"tab }", "a\n\t\nb\n", "}", "", 2, 0, 0},
		{"ws y}P", ws, "y}GP", "a b\nc d\n   \ne f\na b\nc d\ng h", 5, 0, 0},
		// A run of blank lines is one boundary; counts cross transitions.
		{"runs j}", runs, "j}", "", 5, 0, 0},
		{"runs 2}", runs, "2}", "", 5, 0, 0},
		{"runs 3}", runs, "3}", "", 7, 0, 0},
		{"runs G2{", runs, "G2{", "", 3, 0, 0},
		{"runs G3{", runs, "G3{", "", 1, 0, 0},
		{"runs 3G{", runs, "3G{", "", 1, 0, 0},
		{"runs jd}", runs, "jd}", "a\n\nc\nd", 2, 0, 0},
		{"runs Gd3{", runs, "Gd3{", "d", 1, 0, 0},
		// D061: operators running into the end of the file.
		{"text6 Gd}", text6, "Gd}", "alpha beta gamma delta\nthree four five six\nseven\neight\nnine", 5, 0, 0},
		{"para2 Gd}", para2, "Gd}", "a b\nc d\n\ne f", 4, 0, 0},
		{"para2 4Gd}", para2, "4Gd}", "a b\nc d\n", 3, 0, 0},
		{"para2 4Gd}u", para2, "4Gd}u", "a b\nc d\n\ne f\ng h", 4, 0, 0},
		{"para2 G$d}", para2, "G$d}", "a b\nc d\n\ne f\ng h", 5, 2, 1},
		{"para2 G$}", para2, "G$}", "", 5, 2, 1},
		{"para2 Gy}P", para2, "Gy}P", "a b\nc d\n\ne f\ng h\ng h", 5, 0, 0},
		{"para2 4Gc}", para2, "4Gc}X\x1b", "a b\nc d\n\nX", 4, 0, 0},
		{"para2 4Gd}.", "a b\nc d\n\ne f\ng h\n\ni j\n", "4Gd}.", "a b\nc d\n", 3, 0, 0},
		{"ind 4Gd}", ind, "4Gd}", "  a b\n  c d\n", 3, 0, 0},
		{"ind Gd}", ind, "Gd}", "  a b\n  c d\n\n  e f", 4, 2, 0},
		{"one char d}", "x\n", "d}", "x", 1, 0, 1},
		{"blank tail jd}", "a\n\n\n", "jd}", "a", 1, 0, 0},
		// Kept govi behavior (nvi bug, v_paragraphf uses the zeroed len of the
		// line past EOF): } goes to the end of the last line, and a
		// characterwise d} cuts through it.
		{"text6 }", text6, "}", "", 6, 2, 0},
		{"text6 wd}", text6, "wd}", "alpha ", 1, 5, 0},
		// { from line 1 column 0: a motion stays put, an operator fails.
		{"sof {", para2, "{", "", 1, 0, 0},
		{"sof d{", para2, "d{", "a b\nc d\n\ne f\ng h", 1, 0, 1},
	}
	for _, c := range cases {
		e, fe, _ := newTestEngine(t, c.content)
		drive(e, c.keys)
		want := c.want
		if want == "" && c.keys != "" && !strings.ContainsAny(c.keys, "dcyP><") {
			want = strings.TrimSuffix(c.content, "\n")
		}
		if got := bufText(e); got != want {
			t.Errorf("%s: buffer = %q, want %q", c.name, got, want)
		}
		if e.scr.cursor.Line != c.line || e.scr.cursor.Col != c.col {
			t.Errorf("%s: cursor at %+v, want line %d col %d", c.name, e.scr.cursor, c.line, c.col)
		}
		if fe.bells != c.bells {
			t.Errorf("%s: bells = %d, want %d", c.name, fe.bells, c.bells)
		}
	}
}

func TestSectionMotions(t *testing.T) {
	e, _, _ := newTestEngine(t, "code\n{\nblock\n}\nmore\n")
	drive(e, "]]")
	curAt(t, e, 2, 0, "]] to section")
	drive(e, "G")
	drive(e, "[[")
	curAt(t, e, 2, 0, "[[ back to section")
}

func TestUnderscoreMotion(t *testing.T) {
	e, _, _ := newTestEngine(t, "  one\n  two\n  three\n")
	drive(e, "2_") // count-1 = 1 line down, first non-blank
	curAt(t, e, 2, 2, "2_")
}

func TestZScreenPosition(t *testing.T) {
	e, _, _ := newTestEngine(t, "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n")
	e.Resize(5, 40)
	drive(e, "5G")  // cursor to line 5
	drive(e, "z\r") // line 5 to top
	if e.scr.top != 5 {
		t.Fatalf("z<CR>: top = %d, want 5", e.scr.top)
	}
	drive(e, "z.") // center line 5 (rows=5 -> top = 5 - 2 = 3)
	if e.scr.top != 3 {
		t.Fatalf("z.: top = %d, want 3", e.scr.top)
	}
	if row := mapRowOf(e.scr, 5); row != 2 {
		t.Fatalf("z.: line 5 at screen row %d, want 2 (middle of 5)", row)
	}
}

func TestZScreenPositionWrap(t *testing.T) {
	// One long wrapped line above a short target line: logical-line z. used to
	// leave the target ~80% down the screen.
	long := strings.Repeat("x", 25)
	e, _, _ := newTestEngine(t, long+"\nshort\n")
	e.Resize(4, 10) // 4 text rows, 10 cols -> long line uses 3 rows
	drive(e, "2G")
	drive(e, "z.")

	// nvi vs_sm_fill P_MIDDLE counts screen rows: line 2 goes on row 2 of
	// the 4, under the last two rows of the long line.
	if e.scr.top != 1 || e.scr.topSub != 1 {
		t.Fatalf("z. wrap: top = %d/%d, want 1/1", e.scr.top, e.scr.topSub)
	}
	if row := mapRowOf(e.scr, 2); row != 2 {
		t.Fatalf("z. wrap: line 2 at screen row %d, want 2", row)
	}

	// Ten single-line rows: target should land near the vertical center.
	var b strings.Builder
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&b, "line%d\n", i)
	}
	e, _, _ = newTestEngine(t, b.String())
	e.Resize(10, 40)
	drive(e, "5G")
	drive(e, "z.")
	if row := mapRowOf(e.scr, 5); row < 4 || row > 5 {
		t.Fatalf("z. center: line 5 at screen row %d, want 4 or 5", row)
	}
}

func TestZScreenPositionLineAndWindow(t *testing.T) {
	e, _, _ := newTestEngine(t, "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n")
	e.Resize(10, 40)

	// 12z.: line 12 clamps to 10, centered in the full window.
	drive(e, "1G")
	drive(e, "12z.")
	if e.scr.cursor.Line != 10 {
		t.Fatalf("12z.: cursor line = %d, want 10", e.scr.cursor.Line)
	}
	if row := mapRowOf(e.scr, 10); row < 4 || row > 5 {
		t.Fatalf("12z.: line 10 at screen row %d, want near center", row)
	}

	// 8z<CR>: explicit line at top.
	drive(e, "8z\r")
	if e.scr.top != 8 || e.scr.cursor.Line != 8 {
		t.Fatalf("8z<CR>: top=%d cursor=%d, want 8/8", e.scr.top, e.scr.cursor.Line)
	}

	// 8z3.: a 3-row map (vs_crel) with line 8 in its middle.
	drive(e, "8z3.")
	if e.scr.rows != 10 {
		t.Fatalf("8z3.: full rows = %d, want 10", e.scr.rows)
	}
	if e.scr.mapRows != 3 {
		t.Fatalf("8z3.: mapRows = %d, want 3", e.scr.mapRows)
	}
	if e.scr.top != 7 || e.scr.cursor.Line != 8 {
		t.Fatalf("8z3.: top=%d cursor=%d, want 7/8", e.scr.top, e.scr.cursor.Line)
	}
	if row := mapRowOf(e.scr, 8); row != 1 {
		t.Fatalf("8z3.: line 8 at screen row %d, want 1 (middle)", row)
	}

	// z3- puts the line at the bottom of the small map, z3<enter> at the top.
	drive(e, "5G")
	drive(e, "z3-")
	if e.scr.mapRows != 3 || e.scr.top != 3 {
		t.Fatalf("z3-: mapRows=%d top=%d, want 3/3", e.scr.mapRows, e.scr.top)
	}
	drive(e, "6G")
	drive(e, "z3\r")
	if e.scr.mapRows != 3 || e.scr.top != 6 {
		t.Fatalf("z3<CR>: mapRows=%d top=%d, want 3/6", e.scr.mapRows, e.scr.top)
	}

	// j expands the map when the cursor passes the reduced window (nvi IS_SMALL).
	drive(e, "1G")
	drive(e, "z3.")
	if e.scr.mapRows != 3 {
		t.Fatalf("z3.: mapRows = %d, want 3", e.scr.mapRows)
	}
	drive(e, "jjj") // line 4 is below the 3-row map
	if e.scr.mapRows != 4 {
		t.Fatalf("after jjj: mapRows = %d, want 4", e.scr.mapRows)
	}
	if e.scr.cursor.Line != 4 {
		t.Fatalf("after jjj: cursor line = %d, want 4", e.scr.cursor.Line)
	}
}

func TestExecBuffer(t *testing.T) {
	e, _, _ := newTestEngine(t, "dd\nfoo\nbar\n")
	drive(e, `"ayy`) // register a = "dd"
	drive(e, "j")    // line 2
	drive(e, "@a")   // run "dd" -> delete line 2
	if bufText(e) != "dd\nbar" {
		t.Fatalf("@a: got %q", bufText(e))
	}
}

func TestInsertCtrlW(t *testing.T) {
	e, _, _ := newTestEngine(t, "\n")
	drive(e, "ifoo bar")
	e.Input(KeyEvent{Rune: 'w', Mods: ModCtrl}) // erase "bar"
	drive(e, "baz\x1b")
	if bufText(e) != "foo baz" {
		t.Fatalf("^W: got %q", bufText(e))
	}
}

// TestInsertCtrlWModes covers CORNERS B-5: insert-mode ^W honors the altwerase
// and ttywerase options (nvi's three word-erase definitions), and stops at the
// insertion start. Verified against nvi.
func TestInsertCtrlWModes(t *testing.T) {
	const W = "\x17" // ^W
	cases := []struct{ name, opts, keys, want string }{
		{"default", "", "i/a/b/c" + W + "\x1b", "/a/b/"},               // erases "c"
		{"ttywerase", "set ttywerase", "i/a/b/c" + W + "\x1b", ""},     // erases all
		{"altwerase", "set altwerase", "i/a/b/c" + W + "\x1b", "/a/b"}, // erases "/c"
		{"default-words", "", "ifoo bar baz" + W + "\x1b", "foo bar "},
		{"bound-at-insert", "", "A xy" + W + W + "\x1b", "pre"}, // cannot erase "pre"
	}
	for _, c := range cases {
		start := "\n"
		if c.name == "bound-at-insert" {
			start = "pre\n"
		}
		e, _, _ := newTestEngine(t, start)
		if c.opts != "" {
			e.exExecute(c.opts)
		}
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// TestInsertArrowKeys covers the deliberate deviation from nvi: arrow keys move
// the cursor within insert mode and stay in insert (vim-style), rather than
// nvi's ESC-motion-a input map. So iAB<Left>C gives "ACB" (nvi/govi historically
// gave different results; this is a chosen improvement, not a parity fix).
func TestInsertArrowKeys(t *testing.T) {
	left := KeyEvent{Key: KeyLeft}
	right := KeyEvent{Key: KeyRight}
	up := KeyEvent{Key: KeyUp}
	down := KeyEvent{Key: KeyDown}

	// Left arrow moves back and keeps inserting.
	e, _, _ := newTestEngine(t, "xyz\n")
	drive(e, "iAB")
	e.Input(left)
	drive(e, "C\x1b")
	if got := bufText(e); got != "ACBxyz" {
		t.Errorf("iAB<Left>C = %q, want ACBxyz", got)
	}
	// Still in insert after the arrow (the C above was inserted, not a command).
	// Right arrow at end of run is a no-op; Left at column 0 stops.
	e2, _, _ := newTestEngine(t, "\n")
	drive(e2, "iabc")
	e2.Input(left)
	e2.Input(left)
	e2.Input(left)
	e2.Input(left) // one past column 0: stays at 0
	drive(e2, "Z\x1b")
	if got := bufText(e2); got != "Zabc" {
		t.Errorf("Left past col 0 = %q, want Zabc", got)
	}
	// Vertical arrows move between lines, staying in insert.
	e3, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
	drive(e3, "jjA") // append at end of "three"
	e3.Input(up)     // to "two"
	e3.Input(up)     // to "one"
	drive(e3, "!\x1b")
	if got := bufText(e3); got != "one!\ntwo\nthree" {
		t.Errorf("Up-arrow insert = %q, want one!/two/three", got)
	}
	// Down arrow returns and inserts on a lower line.
	e4, _, _ := newTestEngine(t, "aaa\nbbb\n")
	drive(e4, "i")
	e4.Input(down)
	drive(e4, "X\x1b")
	if got := bufText(e4); got != "aaa\nXbbb" {
		t.Errorf("Down-arrow insert = %q, want aaa/Xbbb", got)
	}
	// Right arrow moves forward within the line.
	e5, _, _ := newTestEngine(t, "\n")
	drive(e5, "iab")
	e5.Input(left)
	e5.Input(left)  // column 0
	e5.Input(right) // column 1
	drive(e5, "X\x1b")
	if got := bufText(e5); got != "aXb" {
		t.Errorf("Right-arrow insert = %q, want aXb", got)
	}
}

func TestFileInfoMessage(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\nb\nc\n")
	drive(e, "j")
	e.Input(KeyEvent{Rune: 'g', Mods: ModCtrl})
	msg, kind := (view{e.scr}).Message()
	if kind != MsgInfo || msg == "" {
		t.Fatalf("^G message = %q kind %v", msg, kind)
	}
}

// qaWrapFixture is the QA wrap fixture at its 12x40 geometry (11 text rows,
// 40 columns): lines 1 and 4 are 57 characters and wrap onto two rows.
func qaWrapFixture(t *testing.T) *Engine {
	long := "alpha beta gamma delta epsilon zeta eta theta iota kappa"
	lines := []string{long, "second short", "third line here", long, "fifth",
		"sixth", "seventh", "eighth", "ninth", "tenth", "eleventh", "twelfth"}
	e, _, _ := newTestEngine(t, strings.Join(lines, "\n")+"\n")
	e.Resize(11, 40)
	return e
}

// TestPageOverWraps checks that ^F/^B page in physical screen rows when
// wrapped lines are on screen (nvi vs_sm_up/vs_sm_down): the cursor keeps its
// screen-row index while the view scrolls under it and then walks the
// remaining rows, so it lands on nvi's line, not offset-many logical lines
// away (QA-11).
func TestPageOverWraps(t *testing.T) {
	e := qaWrapFixture(t)

	// 14 content rows in an 11-row window: ^F wants 9 rows but only 3 exist
	// below the bottom; the cursor still moves the full 9 rows (0+9 = row 6
	// of the new screen = line 8).
	e.Input(KeyEvent{Rune: 'f', Mods: ModCtrl})
	if e.scr.top != 3 {
		t.Fatalf("^F: top %d, want 3", e.scr.top)
	}
	curAt(t, e, 8, 0, "^F over wraps")

	// From the bottom (top=3, cursor line 12 = row 10), ^B scrolls back the 3
	// available rows and moves the cursor up 9 rows total, from (12,0) to
	// (4,0): screen row 4 of the new screen, below the four rows of lines 1-3.
	drive(e, "G")
	e.Input(KeyEvent{Rune: 'b', Mods: ModCtrl})
	if e.scr.top != 1 {
		t.Fatalf("G^B: top %d, want 1", e.scr.top)
	}
	curAt(t, e, 4, 0, "^B over wraps")
}

// TestHMLOverWraps checks that H/M/L target screen rows (nvi vs_sm_position),
// so M can land on a wrapped line's continuation row -- at the next nonblank
// from the row's first character -- and L targets the bottom screen row
// without scrolling (QA-10).
func TestHMLOverWraps(t *testing.T) {
	e := qaWrapFixture(t)

	// Middle row of 11 is row 5 = the continuation row of line 4; its first
	// character is rune 40, the 't' of "theta".
	drive(e, "M")
	curAt(t, e, 4, 40, "M onto a continuation row")

	// Bottom row is row 10 = line 9 (lines 1 and 4 take two rows each); the
	// screen must not scroll to reach line 11 as the line-counting code did.
	drive(e, "L")
	curAt(t, e, 9, 0, "L to the bottom screen row")
	if e.scr.top != 1 {
		t.Fatalf("L scrolled: top %d, want 1", e.scr.top)
	}

	drive(e, "H")
	curAt(t, e, 1, 0, "H to the top row")
}

// TestNumberWrapRows checks the :set number wrap layout (nvi vs_screens): the
// 8-column gutter is counted once, on the first row, and continuation rows
// span the full screen width from column 0. A 65-cell line at width 40 is 2
// rows (32 cells beside the number + 33 more), not ceil(65/32) = 3 (QA-12).
func TestNumberWrapRows(t *testing.T) {
	e, _, _ := newTestEngine(t, strings.Repeat("x", 65)+"\nshort\n")
	e.Resize(11, 40)
	if err := e.exExecute("set number"); err != nil {
		t.Fatal(err)
	}
	if got := e.scr.screenLines(1); got != 2 {
		t.Fatalf("screenLines = %d, want 2", got)
	}
	// The continuation row starts at display column 32 (width 40 - gutter 8)
	// and rune 40 (display col 40, strip col 48) sits on it.
	if got := e.scr.rowStartCol(rowAddr{lno: 1, sub: 1}); got != 32 {
		t.Fatalf("rowStartCol = %d, want 32", got)
	}
	e.scr.cursor = Pos{Line: 1, Col: 40}
	if a := e.scr.cursorRowAddr(); a != (rowAddr{lno: 1, sub: 1}) {
		t.Fatalf("cursorRowAddr = %+v, want {1 1}", a)
	}
}

// % finds a match lines away, past brackets of the same and other kinds, and
// from a bracket within its line, in both directions.
func TestMatchBracketAcrossLines(t *testing.T) {
	e, _, _ := newTestEngine(t, "a { b {\n\n} [ ( } ) ]\n} c }\nx { y\n")
	for _, c := range []struct {
		keys string
		want Pos
	}{
		{"1G0%", Pos{3, 6}}, {"3G06l%", Pos{1, 2}},
		{"1G06l%", Pos{3, 0}}, {"3G0%", Pos{1, 6}},
		{"3G02l%", Pos{3, 10}}, {"3G04l%", Pos{3, 8}},
		{"4G0%", Pos{4, 0}}, {"5G0%", Pos{5, 0}}, // no match: the cursor stays
	} {
		drive(e, c.keys)
		if e.scr.cursor != c.want {
			t.Errorf("%s: cursor %v, want %v", c.keys, e.scr.cursor, c.want)
		}
	}
}
