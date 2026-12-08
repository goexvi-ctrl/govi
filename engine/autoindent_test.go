package engine

import "testing"

// aiFixF is the insmap fixture F of NVI_OPERATIONS_DIVERGENCES.md.
const aiFixF = "alpha beta gamma\n\tindented line\n  two spaces\nlast\n"

type aiCase struct {
	name    string
	initial string
	set     string // ex :set arguments; "" for none
	keys    string
	want    string
	line    int64 // cursor after the keys (1-based line, rune column)
	col     int
}

func runAICases(t *testing.T, cases []aiCase) {
	t.Helper()
	for _, c := range cases {
		e, _, _ := newTestEngine(t, c.initial)
		if c.set != "" {
			if err := e.exExecute("set " + c.set); err != nil {
				t.Fatalf("%s: set %s: %v", c.name, c.set, err)
			}
		}
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%s: keys %q\n got %q\nwant %q", c.name, c.keys, got, c.want)
		}
		if cur := e.scr.cursor; cur.Line != c.line || cur.Col != c.col {
			t.Errorf("%s: keys %q: cursor (%d,%d), want (%d,%d)", c.name, c.keys, cur.Line, cur.Col, c.line, c.col)
		}
	}
}

// TestAutoindentEmptyLineResolved covers D045: a line that holds nothing but
// its autoindent when the insert ends is emptied, and otherwise a run of
// leading blanks is rewritten as the fewest tabs and spaces (nvi v_txt.c
// txt_ai_resolve). Expected results are nvi's (goterm probe, 2026-12-07).
func TestAutoindentEmptyLineResolved(t *testing.T) {
	runAICases(t, []aiCase{
		{"A-cr", aiFixF, "ai", "jA\r\x1b", "alpha beta gamma\n\tindented line\n\n  two spaces\nlast", 3, 0},
		{"o", aiFixF, "ai", "jo\x1b", "alpha beta gamma\n\tindented line\n\n  two spaces\nlast", 3, 0},
		{"O", aiFixF, "ai", "jO\x1b", "alpha beta gamma\n\n\tindented line\n  two spaces\nlast", 2, 0},
		{"cr-cr-x", aiFixF, "ai", "jA\r\rx\x1b", "alpha beta gamma\n\tindented line\n\n\tx\n  two spaces\nlast", 4, 1},
		{"cr-cr-cr", aiFixF, "ai", "jA\r\r\r\x1b", "alpha beta gamma\n\tindented line\n\n\n\n  two spaces\nlast", 5, 0},
		{"S", aiFixF, "ai", "jS\x1b", "alpha beta gamma\n\n  two spaces\nlast", 2, 0},
		{"cc", aiFixF, "ai", "jcc\x1b", "alpha beta gamma\n\n  two spaces\nlast", 2, 0},
		{"cc-x", aiFixF, "ai", "jccx\x1b", "alpha beta gamma\n\tx\n  two spaces\nlast", 2, 1},
		{"R-cr", aiFixF, "ai", "jR\r\x1b", "alpha beta gamma\n\nindented line\n  two spaces\nlast", 3, 0},
		{"o-text", aiFixF, "ai", "jo  \x1b", "alpha beta gamma\n\tindented line\n\t  \n  two spaces\nlast", 3, 2},
		{"o-cr-y", aiFixF, "ai", "jo\ry\x1b", "alpha beta gamma\n\tindented line\n\n\ty\n  two spaces\nlast", 4, 1},
		{"o-dot", aiFixF, "ai", "jo\x1bj.", "alpha beta gamma\n\tindented line\n\n  two spaces\n\nlast", 5, 0},
		{"cc-dot", aiFixF, "ai", "jcc\x1bj.", "alpha beta gamma\n\n\nlast", 3, 0},
		{"o-undo", aiFixF, "ai", "jo\x1bu", "alpha beta gamma\n\tindented line\n  two spaces\nlast", 2, 0},
		{"o-spaces", "    four\nx\n", "ai", "o\x1b", "    four\n\nx", 2, 0},
		{"o-ctrlT", aiFixF, "ai sw=4", "jo\x14\x1b", "alpha beta gamma\n\tindented line\n\n  two spaces\nlast", 3, 0},
		{"i-ctrlT", "\nx\n", "ai sw=4", "i\x14\x1b", "\nx", 1, 0},
		{"A-cr-ctrlT", "\t\tfoo\nx\n", "ai sw=4", "A\r\x14\x1b", "\t\tfoo\n\nx", 2, 0},
		// An erase into the autoindent shrinks it (nvi K_VERASE --tp->ai); an
		// erase back onto an earlier inserted line takes up that line's.
		{"o-bs-x", aiFixF, "ai", "jo\bx\x1b", "alpha beta gamma\n\tindented line\nx\n  two spaces\nlast", 3, 0},
		{"o-bs-space", "\t\tfoo\n", "ai", "o\b \x1b", "\t\tfoo\n\t ", 2, 1},
		{"o-cr-bs-bs-x", aiFixF, "ai", "jo\r\b\bx\x1b", "alpha beta gamma\n\tindented line\n\tx\n  two spaces\nlast", 3, 1},
		{"o-cr-bs-bs", aiFixF, "ai", "jo\r\b\b\x1b", "alpha beta gamma\n\tindented line\n\n  two spaces\nlast", 3, 0},
		// Leading blanks are made minimal when the line keeps text.
		{"mixed", " \t  x\ny\n", "ai", "oz\x1b", " \t  x\n\t  z\ny", 2, 3},
		{"nine-spaces", "         x\ny\n", "ai", "oz\x1b", "         x\n\t z\ny", 2, 2},
		{"typed-spaces", "x\n", "ai", "o        \ry\x1b", "x\n        \n\ty", 3, 1},
		// Without autoindent nothing changes.
		{"noai-o", aiFixF, "", "jo\x1b", "alpha beta gamma\n\tindented line\n\n  two spaces\nlast", 3, 0},
		{"noai-S", aiFixF, "", "jS\x1b", "alpha beta gamma\n\n  two spaces\nlast", 2, 0},
		{"noai-spaces", "x\n", "", "o         y\x1b", "x\n         y", 2, 9},
	})
}

// TestAutoindentCRBlanks covers D046 and the indent taken at <CR>: the indent
// comes from the part of the line before the cursor (nvi v_txt_auto with
// tp->cno), and the <blank>s after the split are dropped with autoindent, and
// always in R mode (nvi v_txt.c K_CR).
func TestAutoindentCRBlanks(t *testing.T) {
	runAICases(t, []aiCase{
		{"blank-run", "\tfoo  bar\n", "ai", "fbhi\rx\x1b", "\tfoo \n\txbar", 2, 1},
		{"blank-run-2", "\tfoo  bar\n", "ai", "fbhhi\rx\x1b", "\tfoo\n\txbar", 2, 1},
		{"dot", "\tfoo  bar\n\tfoo  bar\n", "ai", "fbhi\rx\x1bjfbh.", "\tfoo \n\txbar\n\tfoo \n\txbar", 4, 1},
		{"cw", aiFixF, "ai", "jwcw\r\x1b", "alpha beta gamma\n\t\n\tline\n  two spaces\nlast", 3, 0},
		{"col0", aiFixF, "ai", "j0i\r\x1b", "alpha beta gamma\n\nindented line\n  two spaces\nlast", 3, 0},
		{"noai", "\tfoo  bar\n", "", "fbhi\rx\x1b", "\tfoo \nx bar", 2, 0},
		{"R-noai", aiFixF, "", "jR\r\x1b", "alpha beta gamma\n\nindented line\n  two spaces\nlast", 3, 0},
		{"R-noai-blanks", "\tfoo  bar\n", "", "fbhhR\rx\x1b", "\tfoo\nxar", 2, 0},
	})
}

// TestAutoindentReplaceCR covers D023: r<CR> with autoindent discards the
// blanks after the replaced character and indents the new line like the
// first part, with the cursor on the last indent character (nvi v_replace).
func TestAutoindentReplaceCR(t *testing.T) {
	runAICases(t, []aiCase{
		{"spaces", "  abc def\n", "ai", "fdr\r", "  abc \n  ef", 2, 1},
		{"tab", aiFixF, "ai", "jwr\r", "alpha beta gamma\n\t\n\tndented line\n  two spaces\nlast", 3, 0},
		{"tab-2", aiFixF, "ai", "jwwr\r", "alpha beta gamma\n\tindented \n\tine\n  two spaces\nlast", 3, 0},
		{"count", "  abc def\n", "ai", "fd2r\r", "  abc \n  f", 2, 1},
		{"dot", "  abc def ghi\n", "ai", "fdr\rfg.", "  abc \n  ef \n  hi", 3, 1},
		{"blanks", "  abc   def\n", "ai", "fcllr\r", "  abc \n  def", 2, 1},
		{"at-end", "  abc  \n", "ai", "$r\r", "  abc \n", 2, 0},
		{"undo", "  abc def\n", "ai", "fdr\ru", "  abc def", 1, 6},
		{"noai", aiFixF, "", "jwr\r", "alpha beta gamma\n\t\nndented line\n  two spaces\nlast", 3, 0},
	})
}
