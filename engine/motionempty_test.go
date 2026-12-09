package engine

import (
	"strings"
	"testing"
)

// Tests for D374-D382: operators with ranges nvi refuses, empty files,
// sentence and section motions at the end of the file, messages that stay
// up while a command is typed, searches in an empty file, ex argument
// errors and the word motions on a blank last line. Expected results are
// nvi's (checked with the goterm oracle).

type motionCase struct {
	text  string
	keys  string
	want  string // buffer afterwards
	cur   Pos
	bells int
	msg   string // e.scr.msg afterwards ("" for none)
}

func runMotionCases(t *testing.T, cases []motionCase) {
	t.Helper()
	for _, c := range cases {
		e, fe, _ := newTestEngine(t, c.text)
		drive(e, c.keys)
		got := bufText(e)
		if got != c.want || e.scr.cursor != c.cur || fe.bells != c.bells || e.scr.msg != c.msg {
			t.Errorf("%q on %q: buffer %q cursor %v bells %d msg %q; want %q %v %d %q",
				c.keys, c.text, got, e.scr.cursor, fe.bells, e.scr.msg, c.want, c.cur, c.bells, c.msg)
		}
	}
}

// TestOperatorEmptyRangeFails: 0 as a motion from column 0, and ^ from the
// first nonblank, fail with the bell (nvi vi/v_left.c v_zero, v_first:
// "succeeded if used as a command ... but failed if used as a motion
// component"), so a c0 there does not insert and its keys run as commands
// (D374).
func TestOperatorEmptyRangeFails(t *testing.T) {
	const five = "a\nbc\n\nd e\nfgh ijk.\n"
	runMotionCases(t, []motionCase{
		{five, "d0", "a\nbc\n\nd e\nfgh ijk.", Pos{1, 0}, 1, ""},
		{five, "y0P", "a\nbc\n\nd e\nfgh ijk.", Pos{1, 0}, 1, "The default buffer is empty"},
		{five, "c0X\x1b", "a\nbc\n\nd e\nfgh ijk.", Pos{1, 0}, 3, ""},
		{five, "2Gd0", "a\nbc\n\nd e\nfgh ijk.", Pos{2, 0}, 1, ""},
		{five, ">0", "a\nbc\n\nd e\nfgh ijk.", Pos{1, 0}, 1, ""},
		{"  indented text\nplain\n", "d^", "  indented text\nplain", Pos{1, 2}, 1, ""},
		{"  indented text\nplain\n", "c^X\x1b", " indented text\nplain", Pos{1, 1}, 2, ""},
		{"  indented text\nplain\n", "y^P", "  indented text\nplain", Pos{1, 2}, 1, "The default buffer is empty"},
		{"a\n   \nb\n", "j$d^", "a\n   \nb", Pos{2, 2}, 1, ""},
		{"", "d0", "", Pos{1, 0}, 1, ""},
		// Away from the column the motions still work.
		{"abc\n", "$d0", "c", Pos{1, 0}, 0, ""},
		{"  ind\n", "0d^", "ind", Pos{1, 0}, 0, ""},
		{"abc\ndef\n", "lld0j.", "c\ndef", Pos{2, 0}, 1, ""},
		{"abc\n", ":set verbose\rd0", "abc", Pos{1, 0}, 1, "Already in the first column"},
	})
}

// TestOperatorEmptyFile: in an empty file only c and ! may act on a motion
// that succeeds (G H L M } 'a _); the others fail with VIM_EMPTY, the bell
// (nvi vi/vi.c v_motion; D375).
func TestOperatorEmptyFile(t *testing.T) {
	runMotionCases(t, []motionCase{
		{"", "dG", "", Pos{1, 0}, 1, ""},
		{"", "dH", "", Pos{1, 0}, 1, ""},
		{"", "dL", "", Pos{1, 0}, 1, ""},
		{"", "dM", "", Pos{1, 0}, 1, ""},
		{"", "d}", "", Pos{1, 0}, 1, ""},
		{"", "maGd'a", "", Pos{1, 0}, 1, ""},
		{"", "yGP", "", Pos{1, 0}, 1, "The default buffer is empty"},
		{"", "<G", "", Pos{1, 0}, 1, ""},
		{"", ">G", "", Pos{1, 0}, 1, ""},
		{"", "d_", "", Pos{1, 0}, 1, ""},
		{"", "d)", "", Pos{1, 0}, 1, ""},
		{"", "dGu", "", Pos{1, 0}, 2, ""},
		{"", ":set tildeop\r~G", "", Pos{1, 0}, 1, ""},
		{"", ":set verbose\rdG", "", Pos{1, 0}, 1, "The file is empty"},
		{"", ":set verbose\rdd", "", Pos{1, 0}, 1, "The file is empty"},
		{"", "cGX\x1b", "X", Pos{1, 0}, 0, ""},
		{"", "c}X\x1b", "X", Pos{1, 0}, 0, ""},
	})
}

// TestSentenceBlankLastLine: ) from a last line that is empty or only
// blanks fails without a bell (nvi vi/v_sentence.c v_sentencef returns 1
// there without v_eof; D376). From the middle of a blank last line it goes
// to column 0, as nvi's cs_init puts it there.
func TestSentenceBlankLastLine(t *testing.T) {
	runMotionCases(t, []motionCase{
		{"a. b\n\n", "G)", "a. b\n", Pos{2, 0}, 0, ""},
		{"a\n\n\n", "G)", "a\n\n", Pos{3, 0}, 0, ""},
		{"x y\nz.\n \n", "G$)", "x y\nz.\n ", Pos{3, 0}, 0, ""},
		{"a. b\n\n", "Gd)", "a. b\n", Pos{2, 0}, 0, ""},
		{"a. b\n\n", "Gy)P", "a. b\n", Pos{2, 0}, 0, "The default buffer is empty"},
		{"a. b\n\n", "Gc)X\x1b", "a. b\n", Pos{2, 0}, 2, ""},
		{"a b \n", "$)", "a b ", Pos{1, 3}, 0, ""},
		{"x y\n   \n", "G$)", "x y\n   ", Pos{2, 0}, 0, ""},
		// A count, or a last line with text, still rings.
		{"a\n\n", "G2)", "a\n", Pos{2, 0}, 1, ""},
		{"a\nbc\n", "G$)", "a\nbc", Pos{2, 1}, 1, ""},
	})
}

// TestSectionToEOFLinewise: an operator with ]] that finds no later section
// cuts to the end of the last line, in line mode when it starts at or before
// the first nonblank (nvi vi/v_section.c v_sectionf VM_LMODE, ret1; D377).
func TestSectionToEOFLinewise(t *testing.T) {
	const five = "a\nbc\n\nd e\nfgh ijk.\n"
	const ff = "a\nb\n\fc\nd\n\ne\n\ff\ng\n"
	runMotionCases(t, []motionCase{
		{five, "y]]P", "a\nbc\n\nd e\nfgh ijk.\na\nbc\n\nd e\nfgh ijk.", Pos{1, 0}, 0, ""},
		{five, "jy]]P", "a\nbc\n\nd e\nfgh ijk.\nbc\n\nd e\nfgh ijk.", Pos{2, 0}, 0, ""},
		{ff, "d99999]]", "", Pos{1, 0}, 0, "8 lines deleted"},
		{ff, "3Gd99999]]", "a\nb", Pos{2, 0}, 0, "6 lines deleted"},
		{"a\n  bc\n\nd e\n  fgh\n", "jd]]", "a", Pos{1, 0}, 0, ""},
		// Past the first nonblank it stays characterwise.
		{"a\n  bc\n\nd e\n  fgh\n", "j$d]]", "a\n  b", Pos{2, 2}, 0, ""},
		{five, "2Gld]]", "a\nb", Pos{2, 0}, 0, ""},
	})
}

// TestMessageStaysWhileTyping: a message stays on the message line while the
// next command is only partly typed, as nvi repaints that line only when a
// command ends; so "3'z" shows the count usage while z waits (D379).
func TestMessageStaysWhileTyping(t *testing.T) {
	const five = "a\nbc\n\nd e\nfgh ijk.\n"
	for _, c := range []struct{ keys, want string }{
		{"3'z", "Usage: '['a-z]"},
		{"3''", "Usage: '['a-z]"},
		{"G3`z", "Usage: `[`a-z]"},
		{"maG3'<", "Usage: '['a-z]"},
		{"d3'z", "Usage: [buffer][count]d[count]motion"},
		{"3`2", "Usage: `[`a-z]"},
		{"3`\"", "Usage: `[`a-z]"},
		{"3mz", "Usage: m[a-z]"},
		// The command that ends takes it down; so does text input.
		{"3mj", ""},
		{"3'a", ""},
		{"3`j", ""},
	} {
		e, fe, _ := newTestEngine(t, five)
		drive(e, c.keys)
		got, _ := view{s: e.scr}.Message()
		if got != c.want || fe.bells != 0 {
			t.Errorf("%q: message line %q, %d bells; want %q, none", c.keys, got, fe.bells, c.want)
		}
		// Only the display keeps it: the pending command has no message
		// of its own.
		if c.want != "" && e.scr.msg != "" {
			t.Errorf("%q: e.scr.msg = %q, want empty", c.keys, e.scr.msg)
		}
		if c.keys == "3'a" && strings.Contains(bufText(e), "X") {
			t.Errorf("unexpected text")
		}
	}
	// A command that moves to another screen leaves none behind.
	e, _, _ := newTestEngine(t, five)
	typeColon(e, "Edit")
	drive(e, "3'")
	first := e.scr
	e.Input(KeyEvent{Rune: 'w', Mods: ModCtrl})
	if e.scr == first || first.linger != "" {
		t.Errorf("^W: linger %q left on the screen it left", first.linger)
	}
	// A lingering message is drawn in inverse like the error it was.
	e, _, _ = newTestEngine(t, five)
	drive(e, "3'z")
	if inv := (view{s: e.scr}).MessageInverse(); len(inv) != 1 {
		t.Errorf("3'z: inverse runs %v, want the whole message", inv)
	}
}

// TestSearchEmptyFile: in an empty file a search fails with "File empty;
// nothing to search" before it looks at the pattern, so it neither keeps the
// pattern nor complains of a missing one (nvi common/search.c search_init;
// D380).
func TestSearchEmptyFile(t *testing.T) {
	runMotionCases(t, []motionCase{
		{"", "/o\rn", "", Pos{1, 0}, 0, "No previous search pattern"},
		{"", "?o\rN", "", Pos{1, 0}, 0, "No previous search pattern"},
		{"", "/\r", "", Pos{1, 0}, 0, "File empty; nothing to search"},
		{"", "//\r", "", Pos{1, 0}, 0, "File empty; nothing to search"},
		{"", "/^\r", "", Pos{1, 0}, 0, "File empty; nothing to search"},
		{"", "/$\r", "", Pos{1, 0}, 0, "File empty; nothing to search"},
		{"", "/o/+1\r", "", Pos{1, 0}, 0, "File empty; nothing to search"},
		{"", "d/o\r", "", Pos{1, 0}, 0, "File empty; nothing to search"},
		{"", "/o\riab o\x1b0n", "ab o", Pos{1, 0}, 0, "No previous search pattern"},
		{"", ":/o/\rn", "", Pos{1, 0}, 0, "No previous search pattern"},
		// A pattern from before the file became empty is kept.
		{"xo\n", "/o\rddn", "", Pos{1, 0}, 0, "File empty; nothing to search"},
		// Kept as govi (nvi says "Error: unable to retrieve line 1").
		{"", "maG`a", "", Pos{1, 0}, 0, ""},
	})
}

// TestExArgErrorBeforeAddress: nvi parses an ex command's arguments before
// it verifies the addresses, so a bad count, buffer, line or key is
// reported ahead of "Illegal address" (ex/ex.c ex_cmd; D381).
func TestExArgErrorBeforeAddress(t *testing.T) {
	cases := []struct{ text, cmd, want string }{
		{"", "ya 0", "Count may not be zero"},
		{"", "ya 2 x", "Usage: [line [,line]] ya[nk] [buffer] [count]"},
		{"", "ya x y", "Usage: [line [,line]] ya[nk] [buffer] [count]"},
		{"", `ya "x`, "Usage: [line [,line]] ya[nk] [buffer] [count]"},
		{"", "ya 1x", "Usage: [line [,line]] ya[nk] [buffer] [count]"},
		{"", "d 0", "Count may not be zero"},
		{"", "d x y", "Usage: [line [,line]] d[elete][flags] [buffer] [count] [flags]"},
		{"", "dl 0", "Count may not be zero"},
		{"", "co", "Usage: [line [,line]] co[py] line [flags]"},
		{"", "co x", "x: bad line specification"},
		{"", "t", "Usage: [line [,line]] t line [flags]"},
		{"", "m", "Usage: [line [,line]] m[ove] line"},
		{"", "> 0", "Count may not be zero"},
		{"", "< 0", "Count may not be zero"},
		{"", "<<< 0", "Count may not be zero"},
		{"", "> 1x", "Usage: [line [,line]] >[>...] [count] [flags]"},
		{"", "j 0", "Count may not be zero"},
		{"", "j x", "Usage: [line [,line]] j[oin][!] [count] [flags]"},
		{"", "k", "Usage: [line] k key"},
		{"", "ma", "Usage: [line] ma[rk] key"},
		{"", "l 0", "Count may not be zero"},
		{"", "p 0", "Count may not be zero"},
		{"", "nu 0", "Count may not be zero"},
		{"", "# 0", "Count may not be zero"},
		{"", "c 0", "Count may not be zero"},
		{"", "= x", "Usage: [line] = [flags]"},
		// Address errors stay when the arguments are fine.
		{"", "ya", "Illegal address: the file is empty"},
		{"", "d", "Illegal address: the file is empty"},
		{"", "co 0", "Illegal address: the file is empty"},
		{"", "k a", "Illegal address: the file is empty"},
		{"a\nb\nc\n", "9ya 0", "Count may not be zero"},
		{"a\nb\nc\n", "9co x", "x: bad line specification"},
		{"a\nb\nc\n", "9k", "Usage: [line] k key"},
		{"a\nb\nc\n", "0d 0", "Count may not be zero"},
		{"a\nb\nc\n", "9ya", "Illegal address: only 3 lines in the file"},
		{"a\nb\nc\n", "0d", "The delete command doesn't permit an address of 0"},
		{"a\nb\nc\n", "9k a", "Illegal address: only 3 lines in the file"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, c.text)
		err := e.exExecute(c.cmd)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf(":%s on %q: %q, want %q", c.cmd, c.text, got, c.want)
		}
	}
}

// TestWordBlankLastLine: nvi's character stream takes a line of only blanks
// as an empty one, in column 0 (vi/getc.c cs_init). On such a last line w W
// e E go to column 0 without a bell, and dw de cw ce yw take every blank up
// to the cursor (D382).
func TestWordBlankLastLine(t *testing.T) {
	runMotionCases(t, []motionCase{
		{"   \n", "Gw", "   ", Pos{1, 0}, 0, ""},
		{"   \n", "GW", "   ", Pos{1, 0}, 0, ""},
		{"   \n", "Ge", "   ", Pos{1, 0}, 0, ""},
		{"   \n", "GE", "   ", Pos{1, 0}, 0, ""},
		{"   \n", "G2w", "   ", Pos{1, 0}, 0, ""},
		{"   \n", "Gwx", "  ", Pos{1, 0}, 0, ""},
		{"   \n", "Gdw", "", Pos{1, 0}, 0, ""},
		{"   \n", "GdW", "", Pos{1, 0}, 0, ""},
		{"   \n", "Gde", "", Pos{1, 0}, 0, ""},
		{"   \n", "GdE", "", Pos{1, 0}, 0, ""},
		{"   \n", "GcwX\x1b", "X", Pos{1, 0}, 0, ""},
		{"   \n", "GceX\x1b", "X", Pos{1, 0}, 0, ""},
		{"   \n", "Gyw$p", "      ", Pos{1, 3}, 0, ""},
		{"   \n", "Gyw", "   ", Pos{1, 2}, 0, ""},
		{"   \n", "Gye", "   ", Pos{1, 2}, 0, ""},
		{"   \n", "G0ldw", " ", Pos{1, 0}, 0, ""},
		{"\t\t\n", "Gdw", "", Pos{1, 0}, 0, ""},
		{"a\n   \n", "Gdw", "a\n", Pos{2, 0}, 0, ""},
		{"a\n   \n", "1Gde", "  ", Pos{1, 0}, 0, ""},
		{"a\n   \n  \n", "2Gw", "a\n   \n  ", Pos{3, 0}, 0, ""},
		// Column 0 of the line is the end of the file: the bell.
		{"   \n", "G0w", "   ", Pos{1, 0}, 1, ""},
		// A blank line with more after it, and a line with text, are
		// unchanged.
		{"a\n   \nb\n", "2Gw", "a\n   \nb", Pos{3, 0}, 0, ""},
		{"a  \n", "G$dw", "a ", Pos{1, 1}, 0, ""},
	})
}
