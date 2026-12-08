package engine

import "testing"

// Where the cursor ends up after an operator (D005, D007, D008, D086).
//
// nvi picks the cursor from the VM_RCM_* flag a command ends with (vi/vi.c):
// a linewise y or d over a motion keeps the sticky column (VM_RCM) on the
// range's first line, yy leaves the cursor alone, and dd and the G H M L
// targets go to the first nonblank (VM_RCM_SETFNB). The shift operators run
// :< / :> (ex/ex_shift.c), which keep a cursor whose line is in the range.
// Every expected position was checked against nvi; lines are 1-based,
// columns are rune indexes.

type opCurCase struct {
	name, text, keys string
	line             int64
	col              int
}

func runOpCurCases(t *testing.T, cases []opCurCase) {
	t.Helper()
	for _, c := range cases {
		e, _, _ := newTestEngine(t, c.text)
		drive(e, c.keys)
		if e.scr.cursor.Line != c.line || e.scr.cursor.Col != c.col {
			t.Errorf("%s: %q: cursor at %d,%d, want %d,%d", c.name, c.keys,
				e.scr.cursor.Line, e.scr.cursor.Col, c.line, c.col)
		}
	}
}

// The motion battery's f1 fixture.
const opCurF1 = "alpha beta, gamma.delta\n\tTabbed (paren [br] {cb}) x\n\n  indented  word   \nfoo.  Bar baz?  Quux! end\n\n   \nlast)  line  ((unm\nx\n"

// TestLinewiseYankDeleteCursor covers D005 and D008: a linewise yank or
// delete leaves the column alone (the sticky column) instead of moving to
// column 0 or the first nonblank.
func TestLinewiseYankDeleteCursor(t *testing.T) {
	runOpCurCases(t, []opCurCase{
		{"yy", "ab cd\nef\n", "wyy", 1, 3},
		{"yj", "ab cd\nef\n", "wyj", 1, 3},
		{"yk", "ab cd\nef gh\n", "jwyk", 1, 3},
		{"6lyy", opCurF1, "6lyy", 1, 6},
		{"3yy", opCurF1, "4j6l3yy", 5, 6},
		{"Y", opCurF1, "6lY", 1, 6},
		{"yj", opCurF1, "6lyj", 1, 6},
		// The sticky column is a screen column: column 13 is past the tab.
		{"yk", opCurF1, "j6lyk", 1, 13},
		{"y+", opCurF1, "j6ly+", 2, 6},
		{"y-", opCurF1, "j6ly-", 1, 13},
		{"y_", opCurF1, "j6ly_", 2, 6},
		{"y'a backward", opCurF1, "j6lma4jy'a", 2, 6},
		{"y'a after G", opCurF1, "4j6lmaG6ly'a", 5, 0},
		{"dj", opCurF1, "j6ldj", 2, 13},
		{"d2j", opCurF1, "4j6ld2j", 5, 6},
		{"d+ clamps to the line", opCurF1, "4j6ld+", 5, 2},
		{"dk", opCurF1, "4j6ldk", 4, 0},
		{"d'a", opCurF1, "j6lma4jd'a", 2, 2},
		// G H M L set the first nonblank (vi/v_scroll.c goto_adjust).
		{"dG", opCurF1, "4j6ldG", 4, 2},
		{"dL", opCurF1, "4j6ldL", 4, 2},
		{"yG", opCurF1, "4j6lyG", 5, 0},
		{"dM on a tab line", "a\nb\nc\n\tfoo\n\tbar\ne\nf\n", "dM", 1, 1},
		// The sticky column survives the operator, end-of-line included.
		{"yj then j j", opCurF1, "4j6lyjjj", 7, 2},
		{"$yk", opCurF1, "4j$yk", 4, 18},
		{"$yj then j", opCurF1, "3j$yjj", 5, 24},
		{"$dk then j", opCurF1, "4j$dkj", 5, 2},
		{"Y then j", opCurF1, "3j$kYj", 4, 18},
		// yy resets the sticky column to the cursor (VM_RCM_SET).
		{"yy then j", opCurF1, "3j$kyyj", 4, 0},
		// Counts and dot repeats.
		{"yj.", opCurF1, "4j6lyj.", 5, 6},
		{"y2j. then j", opCurF1, "j6ly2j.j", 3, 0},
		{"d3_", "zero one two\n    three four\n    five six\n    seven\n    eight nine\n    ten\n", "jwd3_", 2, 4},
		{"y3_", "zero one two\n    three four\n    five six\n    seven\n    eight nine\n    ten\n", "wy3_", 1, 5},
		// d} to the end of the file sets the first nonblank, y} does not.
		{"y} to EOF", "zero\n    one\n    two\n    three\n", "jj0y}", 3, 0},
		// A section backward from column 0 sets the first nonblank.
		{"d[[", "{\n  aa bb\n  cc dd\n  ee ff\n", "jj0d[[", 1, 2},
		// On a line of only blanks the sticky column and nonblank() both
		// land on a blank (D066): nonblank() gives the last one.
		{"d_ onto blanks", "ab\n   \nef\n", "jlld_", 2, 1},
		{"dd onto blanks", "a\n  \nb\n", "Gdd", 2, 1},
		{"dG onto blanks", "ab\n   \nef\ngh\n", "jjdG", 2, 2},
		{"d} onto blanks", "ab\n   \n\nef\ngh\n", "3G0d}", 2, 2},
		// A redo restores the cursor the command left (D008).
		{"dduu", "a\n  b\nc\n", "dduu", 1, 2},
		{"djuu", opCurF1, "j6ldjuu", 2, 13},
		{"dGuu", opCurF1, "4j6ldGuu", 4, 2},
	})
}

// TestShiftCursor covers D007 and D086: after > < (and :> :<) the cursor
// stays on its line when that line was in the range, moved by the change in
// indent characters; otherwise it goes to the first nonblank of the last
// line of the range.
func TestShiftCursor(t *testing.T) {
	const ne = "the quick brown fox\n  jumps over  the lazy dog\n\nfoo(bar) baz.  Next sentence here\n\ttabbed line with text\nlast line\n"
	const ind = "zero one two\n    three four\n    five six\n    seven\n    eight nine\n    ten\n"
	const fq = "aa foo\nbb bar\ncc foo bar\ndd baz\nee foo\nff qux\n"
	runOpCurCases(t, []opCurCase{
		{">k", "a b\nc d\ne\n", "jw>k", 2, 3},
		{"<k", "  a b\n  c d\n", "jw<k", 2, 0},
		{">'a", ne, "majj>'a", 3, 0},
		{"$<k", ne, "jjjj$<k", 5, 19},
		{">k.", ind, "jjw>k.", 3, 6},
		{">2k", ind, "jjjw>2k", 4, 5},
		{">j", ind, "jjw>j", 3, 5},
		{">G", ind, "jjw>G", 3, 5},
		{">{", ind, "jjw>{", 3, 5},
		{">`a", ind, "wmajj>`a", 3, 6},
		{"<'a", ind, "jjwmajjw<'a", 5, 5},
		{"<'a.", ind, "jjwmajjw<'a.", 5, 5},
		{">k on an empty line", "a\n\n  b\n", "j>k", 2, 0},
		// The removed indent is subtracted from the column, but the column is
		// first clamped to the new line's length (nvi vs_line repaints the
		// line before ex_shift.c adjusts the cursor); a cursor inside the
		// removed indent keeps its column.
		{"<<", ind, "jjw<<", 3, 0},
		{"$<<", "\t\ta b\n", "$<<", 1, 2},
		{"9l<<", "    abcdefgh\n", "09l<<", 1, 3},
		{"3l<< clamped then shifted", "  a b\n", "03l<<", 1, 0},
		{"l<< inside the indent", "    abcdefgh\n", "03l<<", 1, 3},
		{"3<<", ind, "jjw3<<", 3, 0},
		{"3<< j.", ind, "jjw3<<j.", 4, 0},
		{":<", "            abcdefgh\n", "014l:<\r", 1, 3},
		// :> and :< over a range (D086).
		{":2> :2> :3> :%<", fq, ":2>\r:2>\r:3>\r:%<\r", 3, 0},
		{":1,3>", ind, "jjw:1,3>\r", 3, 5},
		{":%>", ind, "jjw:%>\r", 3, 5},
		{":1> 3", ind, "w:1> 3\r", 1, 6},
		{":1,2>>>", ind, "jw:1,2>>>\r", 2, 7},
		{":3>>", ind, "jjw:3>>\r", 3, 6},
		{":'a,.>", ind, "jjwmajjw:'a,.>\r", 5, 11},
		// Outside the range: the first nonblank of the last line.
		{":1,3> from below", ind, "jjjjw:1,3>\r", 3, 5},
		{":4,5<", ind, "jjw:4,5<\r", 5, 0},
	})
}

// TestLinewisePutCursor covers D276: a linewise put leaves the cursor at
// nvi's nonblank() of the first line put (common/put.c), the last blank of
// a line of only blanks.
func TestLinewisePutCursor(t *testing.T) {
	runOpCurCases(t, []opCurCase{
		{"jyGP", "ab\n   \nef\n", "jyGP", 2, 2},
		{"yyp", "   \nab\n", "yyp", 2, 2},
		{"yyp text", "  ab\ncd\n", "yyp", 2, 2},
	})
}
