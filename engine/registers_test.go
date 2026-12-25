package engine

import (
	"os"
	"testing"
)

// regCase runs keys on initial and checks the buffer text and the cursor
// (1-based line, 0-based column; line 0 skips the cursor check). The expected
// results are nvi's.
type regCase struct {
	name, initial, keys, want string
	line                      int64
	col                       int
}

func runRegCases(t *testing.T, cases []regCase) {
	t.Helper()
	for _, c := range cases {
		e, _, _ := newTestEngine(t, c.initial)
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%s: keys %q\n got %q\nwant %q", c.name, c.keys, got, c.want)
			continue
		}
		if c.line != 0 && (e.scr.cursor.Line != c.line || e.scr.cursor.Col != c.col) {
			t.Errorf("%s: keys %q: cursor %+v, want line %d col %d", c.name, c.keys, e.scr.cursor, c.line, c.col)
		}
	}
}

const (
	regF5    = "a1\nb2\nc3\nd4\ne5\n"
	regFq    = "aa foo\nbb bar\ncc foo bar\ndd baz\nee foo\nff qux\n"
	regText6 = "alpha beta gamma delta\nthree four five six\nseven\neight\nnine\nten\n"
	regF8    = "alpha one\nbeta two\ngamma three\ndelta four\nepsilon five\nzeta six\neta seven\ntheta eight\n"
)

// D082: :d / :ya take a buffer (A-Z appends) and then a count; :pu takes a
// buffer (ex/ex_cmd.c syntax "bca1", "bca", "b"). The cursor after :pu is
// D083, not checked here.
func TestExBufferAndCount(t *testing.T) {
	runRegCases(t, []regCase{
		{"d a, d A", regF5, ":2d a\r:3d A\r:$pu a\r", "a1\nc3\ne5\nb2\nd4", 0, 0},
		{"ya a, ya A", regF5, ":2ya a\r:3ya A\r:$pu a\r", "a1\nb2\nc3\nd4\ne5\nb2\nc3", 0, 0},
		{"d a 2", regF5, ":2d a 2\r:$pu a\r", "a1\nd4\ne5\nb2\nc3", 0, 0},
		{"ya a 2", regF5, ":2ya a 2\r:$pu a\r", "a1\nb2\nc3\nd4\ne5\nb2\nc3", 0, 0},
		{"d A2", regF5, ":2d A2\r", "a1\nd4\ne5", 2, 0},
		{"ya A then vi \"ap", regF5, ":ya A\r:2ya A\rG\"ap", "a1\nb2\nc3\nd4\ne5\na1\nb2", 6, 0},
		{"d A twice", regF5, ":d A\r:d A\r:pu a\r", "c3\na1\nb2\nd4\ne5", 0, 0},
		{"g/re/ya A", regFq, ":g/foo/ya A\rG\"ap", "aa foo\nbb bar\ncc foo bar\ndd baz\nee foo\nff qux\naa foo\ncc foo bar\nee foo", 7, 0},
		{"d flag is no buffer", regF5, ":2d #\r:pu\r", "a1\nc3\nb2\nd4\ne5", 3, 0},
		{"l is a buffer", regF5, ":2d l\r:pu l\r", "a1\nc3\nb2\nd4\ne5", 3, 0},
	})
	for _, c := range []struct{ cmd, err string }{
		{"2d 2 a", "Usage: [line [,line]] d[elete][flags] [buffer] [count] [flags]"},
		{"2ya 2 a", "Usage: [line [,line]] ya[nk] [buffer] [count]"},
		{"2ya b c", "Usage: [line [,line]] ya[nk] [buffer] [count]"},
		{"2d 0", "Count may not be zero"},
		{"2ya a 0", "Count may not be zero"},
		{"pu 3", "Usage: [line] pu[t] [buffer]"},
	} {
		e, _, _ := newTestEngine(t, regF5)
		err := e.exExecute(c.cmd)
		if err == nil || err.Error() != c.err {
			t.Errorf(":%s: err = %v, want %q", c.cmd, err, c.err)
		}
		if got := bufText(e); got != "a1\nb2\nc3\nd4\ne5" {
			t.Errorf(":%s changed the buffer: %q", c.cmd, got)
		}
	}
}

// D019: nvi reads [buffer][count][buffer] and then the command key, so a
// digit after "3"a" is the command ("3 isn't a vi command") and a second
// buffer is an error; the yank that follows still goes to the default buffer.
func TestCountBeforeBuffer(t *testing.T) {
	dup := "alpha beta gamma delta\nalpha beta gamma delta\nthree four five six\nseven\neight\nnine\nten"
	runRegCases(t, []regCase{
		{"3\"a3yyp", regText6, "3\"a3yyp", dup, 2, 0},
		{"\"a3\"byyp", regText6, "\"a3\"byyp", dup, 2, 0},
		{"3\"a0yyp", regText6, "3\"a0yyp", dup, 2, 0},
		{"\"a3yy still counts", regText6, "\"a3yyj\"ap",
			"alpha beta gamma delta\nthree four five six\nalpha beta gamma delta\nthree four five six\nseven\nseven\neight\nnine\nten", 3, 0},
		{"2\"ayy still counts", regText6, "2\"ayyG\"ap",
			"alpha beta gamma delta\nthree four five six\nseven\neight\nnine\nten\nalpha beta gamma delta\nthree four five six", 7, 0},
	})
	for _, c := range []struct{ keys, msg string }{
		{"3\"a3", "3 isn't a vi command"},
		{"\"a\"", "Only one buffer may be specified"},
		{"\"a3\"", "Only one buffer may be specified"},
		{"3\"a\"", "\" isn't a vi command"},
		{"3\"a0", "Usage: 0"},
	} {
		e, _, _ := newTestEngine(t, regText6)
		drive(e, c.keys)
		if e.scr.msg != c.msg {
			t.Errorf("%q: msg %q, want %q", c.keys, e.scr.msg, c.msg)
		}
		if e.vi.reg != 0 || e.vi.haveCount {
			t.Errorf("%q: the partial command was not discarded", c.keys)
		}
	}
}

// D015: what goes into "1 (common/cut.c cut(), vi/v_delete.c, vi/v_itxt.c).
func TestNumberedBufferFill(t *testing.T) {
	runRegCases(t, []regCase{
		{"d/ in a line", "abc def\nx\ndd\n", "d/de\r\"1p", "dabc ef\nx\ndd", 1, 1},
		{"d%", "a(b)c\n", "ld%\"1p", "ac(b)", 1, 2},
		{"dn", "abc abc\n", "/c\rdn\"1p", "abcc ab", 1, 3},
		{"d`", "abc def\nx\n", "wmb0d`b\"1p", "dabc ef\nx", 1, 1},
		{"named dd", "abc def\nx\n", "\"add\"1p", "x\nabc def", 2, 0},
		{"named append dd", "abc def\nx\n", "\"Add\"1p", "x\nabc def", 2, 0},
		{"explicit \"1yy", "abc def\nx\n", "\"1yyj\"1p", "abc def\nx\nabc def", 3, 0},
		{"\"2dd keeps \"1", "abc def\nx\n", "dd\"2dd\"1p\"2p", "x\nx", 2, 0},
		{"rotation with append", "abc def\nx y\nz\n", "dddd\"Ayy\"1p\"2p\"ap", "z\nx y\nabc def\nz", 4, 0},
		{"d} to EOF", regText6, "d}\"1p", "alpha beta gamma delta\nthree four five six\nseven\neight\nnine\nten", 1, 0},
	})
	for _, c := range []struct{ name, initial, keys string }{
		{"cc", "abc def\nx\n", "ccX\x1b"},
		{"S", "abc def\nx\n", "SX\x1b"},
		{"cj", "abc def\nx\n", "cjQ\x1b"},
		{"C", "abc def\nx\n", "CQ\x1b"},
		{"s", "abc def\nx\n", "sQ\x1b"},
		{"x", "abc def\nx\n", "x"},
		{"D", "abc def\nx\n", "D"},
		{"dw", "abc def\nx\n", "dw"},
		{"\"a2dw", regText6, "\"a2dw"},
		{":d", "abc def\nx\n", ":d\r"},
		{"filter", regF8, "!!tr a-z A-Z\r"},
	} {
		e, _, _ := newTestEngine(t, c.initial)
		drive(e, c.keys)
		if txt := e.scr.regs.Get('1'); !txt.Empty() {
			t.Errorf("%s: \"1 holds %q, want it empty", c.name, txt.Lines)
		}
	}
}

// D016: an A-Z append always starts a new line in the buffer.
func TestAppendCharwise(t *testing.T) {
	runRegCases(t, []regCase{
		{"yw yw", "abc def\nx\n", "\"aywj\"Ayw\"ap", "abc def\nxabc \nx", 2, 1},
		{"dw dw", "abc def\n  xy zz\n", "\"adw\"Adw$\"ap", "abc \ndef\n  xy zz", 1, 0},
		{"yw yw P", "abc def\nx\n", "\"aywj\"Ayw\"aP", "abc def\nabc \nxx", 2, 0},
		{"default gets the appended part", "abc def\nx\n", "\"aywj\"Aywp", "abc def\nxx", 2, 1},
		{"yy yw", "abc def\nx\n", "\"ayyj\"Ayw\"ap", "abc def\nx\nabc def\nx", 3, 0},
		{"yw yy", "abc def\nx\n", "\"aywj\"Ayy\"ap", "abc def\nx\nabc \nx", 3, 0},
	})
}

// D259: a filter cuts the lines it replaces into the default buffer
// (ex/ex_filter.c).
func TestFilterSavesDefaultBuffer(t *testing.T) {
	runRegCases(t, []regCase{
		{"!! tr", regF8, "yyj!!tr a-z A-Z\rGp",
			"alpha one\nBETA TWO\ngamma three\ndelta four\nepsilon five\nzeta six\neta seven\ntheta eight\nbeta two", 9, 0},
		{"!j sort", regF8, "yyj!jsort -r\rGp",
			"alpha one\ngamma three\nbeta two\ndelta four\nepsilon five\nzeta six\neta seven\ntheta eight\nbeta two\ngamma three", 9, 0},
		{":%!true", regF8, "yy:%!true\rp", "alpha one\nbeta two\ngamma three\ndelta four\nepsilon five\nzeta six\neta seven\ntheta eight", 1, 0},
	})
}

// D020: a put that fails on an empty buffer uses up its count.
func TestFailedPutDropsCount(t *testing.T) {
	runRegCases(t, []regCase{
		{"3p<CR>", regF8, "3p\r", "alpha one\nbeta two\ngamma three\ndelta four\nepsilon five\nzeta six\neta seven\ntheta eight", 2, 0},
		{"3\"ap<CR>", regF8, "3\"ap\r", "alpha one\nbeta two\ngamma three\ndelta four\nepsilon five\nzeta six\neta seven\ntheta eight", 2, 0},
		{"\"z3Pj", regF8, "\"z3Pj", "alpha one\nbeta two\ngamma three\ndelta four\nepsilon five\nzeta six\neta seven\ntheta eight", 2, 0},
	})
}

// D018: a counted linewise P stacks whole copies of the buffer and leaves the
// cursor on the first line put (vi/v_put.c, common/put.c); a put into an empty
// file makes the buffer the file with the cursor at (1,0).
func TestCountedPutLinewise(t *testing.T) {
	runRegCases(t, []regCase{
		{"yy3P", "a\nb\n", "yy3P", "a\na\na\na\nb", 1, 0},
		{"yy2P", "a\nb\n", "yy2P", "a\na\na\nb", 1, 0},
		{"jyy2P", "a\nb\n", "jyy2P", "a\nb\nb\nb", 2, 0},
		{"lyjj0l3P", "ab cd\nef gh\n", "lyjj0l3P", "ab cd\nab cd\nef gh\nab cd\nef gh\nab cd\nef gh\nef gh", 2, 0},
		{"yjG3P", "ab cd\nef gh\nx\n", "yjG3P", "ab cd\nef gh\nab cd\nef gh\nab cd\nef gh\nab cd\nef gh\nx", 3, 0},
		{"yy3Pu", "a\nb\n", "yy3Pu", "a\nb", 1, 0},
		// Counted p is unchanged: each copy goes after the first line put.
		{"lyj3p", "ab cd\nef gh\n", "lyj3p", "ab cd\nab cd\nab cd\nab cd\nef gh\nef gh\nef gh\nef gh", 4, 0},
		{"yy3p", "a\nb\n", "yy3p", "a\na\na\na\nb", 4, 0},
		// Into an empty file.
		{"empty p", "  ab cd\nef\n", ":%d\rp", "  ab cd\nef", 1, 0},
		{"empty P", "  ab cd\nef\n", ":%d\rP", "  ab cd\nef", 1, 0},
		{"empty 3p", "  ab cd\nef\n", ":%d\r3p", "  ab cd\n  ab cd\n  ab cd\nef\nef\nef", 3, 2},
		{"empty 3P", "  ab cd\nef\n", ":%d\r3P", "  ab cd\nef\n  ab cd\nef\n  ab cd\nef", 1, 2},
		{"empty 2pu", "  ab cd\nef\n", "yj:%d\r2pu", "", 1, 0},
	})
}

// TestRegisterOutlivesBuffer: a line cut from a file is put as it was after
// the file is left for another, whose buffer has a line of that number too.
func TestRegisterOutlivesBuffer(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\n")
	other := path + ".other"
	if err := os.WriteFile(other, []byte("ONE\nTWO\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	drive(e, "yy:e "+other+"\rp")
	if got := bufText(e); got != "ONE\none\nTWO" {
		t.Errorf("after yy, :e and p: %q", got)
	}
}
