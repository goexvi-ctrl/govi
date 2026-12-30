package engine

import (
	"strings"
	"testing"
)

// The expected results below are nvi's (build.unix/vi), checked in goterm and
// in ex batch mode, except where a comment says govi differs on purpose.

const regPu = "foo bar foo baz\nhello world\naaa bbb\none\ntwo\nthree\n"

// D214: :pu of a characterwise buffer puts the text after the addressed
// character, as p does (common/put.c), instead of opening a new line.
func TestExPutCharwise(t *testing.T) {
	runRegCases(t, []regCase{
		{"yw :pu", regPu, "yw:pu\r", "ffoo oo bar foo baz\nhello world\naaa bbb\none\ntwo\nthree", 1, 1},
		{"\"ayw :pu a", regPu, "\"ayw:pu a\r", "ffoo oo bar foo baz\nhello world\naaa bbb\none\ntwo\nthree", 1, 1},
		{"yw :2pu", regPu, "yw:2pu\r", "foo bar foo baz\nhfoo ello world\naaa bbb\none\ntwo\nthree", 2, 1},
		{"yw :$pu", regPu, "yw:$pu\r", "foo bar foo baz\nhello world\naaa bbb\none\ntwo\ntfoo hree", 6, 1},
		{"x :pu", regPu, "x:pu\r", "ofo bar foo baz\nhello world\naaa bbb\none\ntwo\nthree", 1, 1},
		{"dw :pu", regPu, "dw:pu\r", "bfoo ar foo baz\nhello world\naaa bbb\none\ntwo\nthree", 1, 1},
		// '.' and a search address carry the cursor column, a mark its own.
		{"yw j w :.pu", regPu, "ywjw:.pu\r", "foo bar foo baz\nhello wfoo orld\naaa bbb\none\ntwo\nthree", 2, 7},
		{"yw :/aaa/pu", regPu, "yw:/aaa/pu\r", "foo bar foo baz\nhello world\nafoo aa bbb\none\ntwo\nthree", 3, 1},
		{"mark column", regPu, "jlllmak0yw:'apu\r", "foo bar foo baz\nhellfoo o world\naaa bbb\none\ntwo\nthree", 2, 4},
		// More than one line: the first line is split, the cursor goes to
		// the first character put.
		{"two lines", regPu, "wy2wj:pu\r", "foo bar foo baz\nhellobar foo  world\naaa bbb\none\ntwo\nthree", 2, 5},
		{"across lines", regPu, "wwy/aaa\rG:pu\r", "foo bar foo baz\nhello world\naaa bbb\none\ntwo\ntfoo baz\nhello worldhree", 6, 1},
		{"into an empty line", "foo bar\n\nx\n", "yw:2pu\r", "foo bar\nfoo \nx", 2, 0},
		// nvi fails here with "unable to retrieve line 0"; govi puts the
		// text before the first character (:0pu) and into an empty file
		// the text becomes the file, as p does.
		{":0pu", regPu, "yw:0pu\r", "foo foo bar foo baz\nhello world\naaa bbb\none\ntwo\nthree", 1, 0},
		{"empty file", "foo bar\n", "\"aywdd:pu a\r", "foo ", 1, 0},
		// A linewise buffer still opens lines (its cursor is D083).
		{"linewise", regPu, "yy:2pu\r", "foo bar foo baz\nhello world\nfoo bar foo baz\naaa bbb\none\ntwo\nthree", 0, 0},
	})
}

// D083 (the part that is not the cursor): :put has no ! flag (ex_cmd.c syntax
// "b"), so in ":pu!" the ! is the buffer name.
func TestExPutBangIsBuffer(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\nb\n")
	drive(e, "yy:pu!\r")
	if got := bufText(e); got != "a\nb" {
		t.Errorf(":pu! put %q", got)
	}
	if e.scr.msg != "Buffer ! is empty." {
		t.Errorf(":pu! message %q", e.scr.msg)
	}
	e, _, _ = newTestEngine(t, "a\nb\n")
	drive(e, ":pu\r")
	if e.scr.msg != "The default buffer is empty." {
		t.Errorf(":pu message %q", e.scr.msg)
	}
	drive(e, ":pu x\r")
	if e.scr.msg != "Buffer x is empty." {
		t.Errorf(":pu x message %q", e.scr.msg)
	}
	// '"' is a buffer name in ex, not the default buffer.
	drive(e, "yy:pu \"\r")
	if got := bufText(e); got != "a\nb" || e.scr.msg != "Buffer \" is empty." {
		t.Errorf(":pu \" put %q, message %q", got, e.scr.msg)
	}
}

// D084: :@ / :* take nvi's "b" argument: a buffer, then nothing; the buffer
// may be any non-digit. With addresses the buffer runs once per line.
func TestExAtBufferArgument(t *testing.T) {
	const f = "s/o/0/\n2d\nfoo\nbar\nfoo bar\nbaz\n"
	runRegCases(t, []regCase{
		{":ya a, :@a", f, ":1ya a\r:3\r:@a\r", "s/o/0/\n2d\nf0o\nbar\nfoo bar\nbaz", 0, 0},
		{":@A", f, "\"ayy:3\r:@A\r", "s/o/0/\n2d\nf0o\nbar\nfoo bar\nbaz", 0, 0},
		{":@ a", f, "\"ayy:3\r:@ a\r", "s/o/0/\n2d\nf0o\nbar\nfoo bar\nbaz", 0, 0},
		{":@a x", f, "\"ayy:3\r:@a x\r", f[:len(f)-1], 0, 0},
		{":2,3@a", "s/o/0/\nfoo\nfoo\nfoo\n", ":1ya a\r:2,3@a\r", "s/o/0/\nf0o\nf0o\nfoo", 0, 0},
		{":3@a", "s/o/0/\nfoo\nfoo\nfoo\n", ":1ya a\r:3@a\r", "s/o/0/\nfoo\nf0o\nfoo", 0, 0},
	})
	msgs := []struct{ keys, want string }{
		{"\"ayy:@a x\r", "Usage: @ [buffer]."},
		{"\"1yy:@1\r", "Usage: @ [buffer]."},
		{"\"ayy:*a x\r", "Usage: * [buffer]."},
		{"yy:@\"\r", "Buffer \" is empty."},
		{"\"ayy:@!\r", "Buffer ! is empty."},
		{":@$\r", "Buffer $ is empty."},
		{":@b\r:@@\r", "Buffer b is empty."}, // nvi records b before it looks
	}
	for _, m := range msgs {
		e, _, _ := newTestEngine(t, f)
		drive(e, m.keys)
		if bufText(e) != f[:len(f)-1] || e.scr.msg != m.want {
			t.Errorf("%q: buffer %q, message %q, want %q", m.keys, bufText(e), e.scr.msg, m.want)
		}
	}
}

// D274: a shift and :c cut the lines they replace into the default buffer
// (ex/ex_shift.c and ex/ex_append.c: cut(sp, NULL, ..., CUT_LINEMODE)).
func TestShiftAndChangeCutDefaultBuffer(t *testing.T) {
	runRegCases(t, []regCase{
		{"yyj>>p", regF8, "yyj>>p", "alpha one\n\tbeta two\nbeta two\ngamma three\ndelta four\nepsilon five\nzeta six\neta seven\ntheta eight", 3, 0},
		{":>", "a1\nb2\nc3\n", ":1y\r:2,3>\r:$pu\r", "a1\n\tb2\n\tc3\nb2\nc3", 0, 0},
		{":< of unindented lines", "a1\nb2\nc3\n", ":1y\r:2,3<\r:$pu\r", "a1\nb2\nc3\nb2\nc3", 0, 0},
		{":c", "a1\nb2\nc3\n", ":1y\r:2c\rnew\r.\r \r:$pu\r", "a1\nnew\nc3\nb2", 0, 0},
	})
	// The numbered buffers are not rotated.
	e, _, _ := newTestEngine(t, "a1\nb2\nc3\n")
	drive(e, "dd>>")
	if got := e.scr.regs.Get('1'); len(got.Lines) != 1 || string(got.Lines[0].Unpack()) != "a1" {
		t.Errorf(">> changed \"1 to %q", got.Lines)
	}
}

// D278: > and < skip only empty lines; a line of blanks is shifted too.
func TestShiftAllBlankLine(t *testing.T) {
	runRegCases(t, []regCase{
		{"j>>", "a\n   \nb\n", "j>>", "a\n\t   \nb", 2, 1},
		{"j<<", "a\n   \nb\n", "j<<", "a\n\nb", 2, 0},
		{":%>", "a\n\n  \nb\n", ":%>\r", "\ta\n\n\t  \n\tb", 0, 0},
	})
}

// D102: with autoindent, a/i/c text lines start with the indent of the
// addressed line, then of the line before; ^D at the indent moves it back a
// shiftwidth; ! turns it off. A batch script never gets it (G_SCRIPTED).
func TestExInputAutoindent(t *testing.T) {
	const ff = "alpha beta gamma\n\tindented line\n  two spaces\nlast\n"
	runRegCases(t, []regCase{
		{"vi :2a", regF8, ":set ai\r:2a\r  new\rx\r.\r ", "alpha one\nbeta two\n  new\n  x\ngamma three\ndelta four\nepsilon five\nzeta six\neta seven\ntheta eight", 0, 0},
		{"vi :2a indented", ff, ":set ai\r:2a\rfoo\rbar\r.\r ", "alpha beta gamma\n\tindented line\n\tfoo\n\tbar\n  two spaces\nlast", 0, 0},
		{"Q 2a", ff, "Q:set ai\r2a\r\tfoo\rbar\r.\rvi\r", "alpha beta gamma\n\tindented line\n\t\tfoo\n\t\tbar\n  two spaces\nlast", 0, 0},
		{"Q ^D", ff, "Q:set ai\r2a\r\tfoo\r\x04bar\r.\rvi\r", "alpha beta gamma\n\tindented line\n\t\tfoo\n\tbar\n  two spaces\nlast", 0, 0},
		{"vi :2,3c", ff, ":set ai\r:2,3c\r\tfoo\rbar\r.\r ", "alpha beta gamma\n\tfoo\n\tbar\nlast", 0, 0},
		{"vi :3i", ff, ":set ai\r:3i\rx\r.\r ", "alpha beta gamma\n\tindented line\n  x\n  two spaces\nlast", 0, 0},
		{"empty line keeps indent", ff, ":set ai\r:2a\r\rx\r.\r ", "alpha beta gamma\n\tindented line\n\t\n\tx\n  two spaces\nlast", 0, 0},
		{"! turns it off", ff, ":set ai\r:2a!\rx\r.\r ", "alpha beta gamma\n\tindented line\nx\n  two spaces\nlast", 0, 0},
		{":0a", ff, ":set ai\r:0a\rx\r.\r ", "x\nalpha beta gamma\n\tindented line\n  two spaces\nlast", 0, 0},
		// ^D after a typed 0 or ^ is discarded: from vi nvi reads the line
		// in canonical mode, where ^D comes through only at its start.
		{"0^D", "\tx\ny\n", ":set ai\r:1a\r0\x04z\rw\r.\r ", "\tx\n\t0z\n\tw\ny", 0, 0},
		// nvi fails ("unable to retrieve line 2") when :c changes the last
		// line; govi takes no indent.
		{":2,$c", ff, ":set ai\r:2,$c\rx\r.\r ", "alpha beta gamma\nx", 0, 0},
	})

	// A line host (the terminal's cooked ex) prints the indent as the
	// prompt and gets back the rest of the line; the host reports a ^D.
	e, _, _ := newTestEngine(t, ff)
	e.EnterEx()
	e.ExFeedLine("set ai")
	e.ExFeedLine("2a")
	if p := e.ExPrompt(); p != "\t" {
		t.Errorf("first prompt %q", p)
	}
	e.ExFeedLine("\tfoo")
	if p := e.ExPrompt(); p != "\t\t" {
		t.Errorf("second prompt %q", p)
	}
	if rest, redraw := e.ExInputCtrlD(""); rest != "" || !redraw || e.ExPrompt() != "\t" {
		t.Errorf("^D: %q, %v, prompt %q", rest, redraw, e.ExPrompt())
	}
	if rest, redraw := e.ExInputCtrlD("ba"); rest != "ba" || redraw || e.ExPrompt() != "\t" {
		t.Errorf("^D after text: %q, %v, prompt %q", rest, redraw, e.ExPrompt())
	}
	e.ExFeedLine("bar")
	e.ExFeedLine(".")
	if got := bufText(e); got != "alpha beta gamma\n\tindented line\n\t\tfoo\n\tbar\n  two spaces\nlast" {
		t.Errorf("line host: %q", got)
	}
	if rest, redraw := e.ExInputCtrlD("x"); rest != "x" || redraw {
		t.Errorf("ExInputCtrlD with no input active: %q, %v", rest, redraw)
	}

	// 0^D and ^^D take the indent away; after ^^D the next line has it
	// again (nvi ex_txt).
	e, _, _ = newTestEngine(t, "\tx\n")
	e.EnterEx()
	e.ExFeedLine("set ai")
	e.ExFeedLine("a")
	for _, c := range []string{"^", "0"} {
		if rest, redraw := e.ExInputCtrlD(c); rest != "" || !redraw || e.ExPrompt() != "" {
			t.Errorf("%s^D: %q, %v, prompt %q", c, rest, redraw, e.ExPrompt())
		}
		e.ExFeedLine(c + "a")
		e.ExFeedLine(c + "b")
	}
	e.ExFeedLine(".")
	if got := bufText(e); got != "\tx\n^a\n\t^b\n0a\n0b" {
		t.Errorf("^^D and 0^D: %q", got)
	}

	// A batch script has no autoindent.
	e, _, _ = newTestEngine(t, ff)
	e.EnterEx()
	exLines(t, e, "set ai", "2a", "x", ".")
	if got := bufText(e); got != "alpha beta gamma\n\tindented line\nx\n  two spaces\nlast" {
		t.Errorf("batch: %q", got)
	}
}

// D101: a/i/c typed from vi switch to nvi's ex input screen: the command,
// "Entering ex input mode.", the lines typed, the line being typed at the
// bottom, and after the "." the continue prompt. The line is read raw:
// <Esc> and ^X are text; an interrupt drops the line being typed.
func TestExInputScreenFromVi(t *testing.T) {
	e, _, _ := newTestEngine(t, regF8)
	drive(e, ":2a\r")
	v := e.curView()
	if got := strings.Join(v.PendingOutput(), "|"); got != ":2a|Entering ex input mode." || !v.PendingOutputInput() || v.PendingOutputFirst() {
		t.Fatalf("input screen %q input=%v first=%v", got, v.PendingOutputInput(), v.PendingOutputFirst())
	}
	drive(e, "new1\rne")
	v = e.curView()
	if got := strings.Join(v.PendingOutput(), "|"); got != ":2a|Entering ex input mode.|new1" || v.PendingOutputPrompt() != "ne" {
		t.Fatalf("typing: %q, line %q", got, v.PendingOutputPrompt())
	}
	drive(e, "w2\r.\r")
	v = e.curView()
	if got := strings.Join(v.PendingOutput(), "|"); got != ":2a|Entering ex input mode.|new1|new2|." ||
		v.PendingOutputInput() || v.PendingOutputFirst() || v.PendingOutputPrompt() != promptLastPage {
		t.Fatalf("after .: %q input=%v first=%v prompt %q", got, v.PendingOutputInput(), v.PendingOutputFirst(), v.PendingOutputPrompt())
	}
	drive(e, " ")
	if e.curView().PendingOutput() != nil || bufText(e) != "alpha one\nbeta two\nnew1\nnew2\ngamma three\ndelta four\nepsilon five\nzeta six\neta seven\ntheta eight" {
		t.Fatalf("after the prompt: %q", bufText(e))
	}
	if e.scr.cursor.Line != 4 {
		t.Errorf("cursor %+v", e.scr.cursor)
	}

	runRegCases(t, []regCase{
		{"<Esc> is text", "a\nb\n", ":a\rfoo\r\x1b\r.\r ", "a\nfoo\n\x1b\nb", 0, 0},
		{"^X is text", "a\nb\n", ":a\r\x1841\r.\r ", "a\n\x1841\nb", 0, 0},
		{"^D without ai", "a\nb\n", ":a\rfoo\x04\r.\r ", "a\nfoo\nb", 0, 0},
		{"interrupt", "a\nb\n", ":a\rn1\rpart\x03", "a\nn1\nb", 2, 0},
		// The text after | is the first line of input (nvi save_cmd), so
		// ":2a|x" appends x and does not run :x.
		{":a|foo", "a\nb\n", ":a|foo\rbar\r.\r ", "a\nfoo\nbar\nb", 0, 0},
		{":2a|x", "a\nb\nc\n", ":2a|x\r.\r ", "a\nb\nx\nc", 0, 0},
	})
	e, _, _ = newTestEngine(t, "a\nb\n")
	drive(e, ":a\rn1\rpart\x03")
	if e.quit || e.scr.msg != "Interrupted" || e.curView().PendingOutput() != nil {
		t.Errorf("interrupt: msg %q overlay %q", e.scr.msg, e.curView().PendingOutput())
	}
	e, _, _ = newTestEngine(t, "a\nb\nc\n")
	drive(e, ":2a|x\r.\r ")
	if e.quit {
		t.Errorf(":2a|x ran :x")
	}

	// Q mode echoes the typed lines into its transcript, with no screen.
	e, _, _ = newTestEngine(t, "a\nb\n")
	drive(e, "Q1a\rx\r.\r")
	if got := strings.Join(e.scr.exTranscript, "|"); !strings.HasSuffix(got, "x|.") || strings.Contains(got, "Entering") {
		t.Errorf("Q transcript %q", got)
	}
}
