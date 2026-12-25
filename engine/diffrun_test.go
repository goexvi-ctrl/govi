package engine

import (
	"strings"
	"testing"
)

// These cover the differences a run of govistress's diff mode found
// (2026-12-24); the expected results are nvi's.

// TestFailedCommandDropsBuffer: x, X and D on an empty line fail, and the
// buffer named for them goes with them (D580).
func TestFailedCommandDropsBuffer(t *testing.T) {
	const text = "\nab cd\n"
	for _, cmd := range []string{"x", "X", "D", "3x"} {
		viCase(t, cmd+" then i", text, "\"a"+cmd+"ix\x1b", "x\nab cd")
	}
	viCase(t, "then a motion and x", text, "\"axjx", "\nb cd")
	viCase(t, "then dw into the unnamed buffer", text, "\"axjdw\"ap", "\ncd")
}

// TestTildeOnEmptyLineSetsDot: ~ on an empty line succeeds, so . repeats it
// (D581).
func TestTildeOnEmptyLineSetsDot(t *testing.T) {
	viCase(t, "~j.", "\nfoo bar\n", "~j.", "\nFoo bar")
	viCase(t, "after another change", "\nfoo bar\n", "jx1G~j.", "\nOo bar")
}

// TestSearchMotionToLineEnd: an operator with a typed search that matches at
// the end of a line stops before the line's last character; . and dn take
// the end of the line itself (D582).
func TestSearchMotionToLineEnd(t *testing.T) {
	const one = "abc def\n"
	viCase(t, "d/$", one, "d/$\r", "f")
	viCase(t, "wd?$", one, "wd?$\r", "abc f")
	viCase(t, "d?b*", one, "d?b*\r", "f")
	viCase(t, "c/$", one, "c/$\rXY\x1b", "XYf")
	viCase(t, "y/$", one, "y/$\rP", "abc deabc def")
	viCase(t, "back to its own position", one, "$d?$\r", "abc def")
	viCase(t, "repeated", one, "0wd/$\r0.", "")
	viCase(t, "dn", one, "/$\r0dn", "")
	const three = "abc def\n\nghi jkl\n"
	viCase(t, "from an empty line back", three, "jd?$\r", "abc de\n\nghi jkl")
	viCase(t, "to a later line", three, "jd/$\r", "abc def\nl")
	viCase(t, "incremental", one, ":set searchincr\rd/$\r", "f")
}

// TestPrintKeepsColumn: :p, :nu, :# and :l leave the cursor in the column of
// the last address (D583).
func TestPrintKeepsColumn(t *testing.T) {
	const text = "foo bar baz\n  two three\nxyz\n"
	for _, c := range []struct {
		keys string
		want Pos
	}{
		{"w:p\r", Pos{Line: 1, Col: 4}},
		{"w:.p\r", Pos{Line: 1, Col: 4}},
		{"w:.#\r", Pos{Line: 1, Col: 4}},
		{"w:l\r", Pos{Line: 1, Col: 4}},
		{"w:1p\r", Pos{Line: 1, Col: 0}},
		{"w:p 2\r", Pos{Line: 2, Col: 4}},
		{"w:.,2p\r", Pos{Line: 2, Col: 0}},
		{"w$j:p 2\r", Pos{Line: 3, Col: 2}},
		{"wmaG:'ap\r", Pos{Line: 1, Col: 4}},
		{"G:/two/p\r", Pos{Line: 2, Col: 2}},
		{"G:?bar?p\r", Pos{Line: 1, Col: 4}},
		{"w:g/foo/p\r", Pos{Line: 1, Col: 4}},
	} {
		e, _, _ := newTestEngine(t, text)
		drive(e, c.keys)
		if got := e.cursor(); got != c.want {
			t.Errorf("%q: cursor %+v, want %+v", c.keys, got, c.want)
		}
	}
}

// TestCountReplacesZeroAddress: a count starts at the second address, so a
// first address of 0 does not matter (D584).
func TestCountReplacesZeroAddress(t *testing.T) {
	const text = "a\nb\nc\nd\n"
	viCase(t, "d", text, ":0,1d2\r", "c\nd")
	viCase(t, "d with a buffer", text, ":0,2d a 2\r", "a\nd")
	viCase(t, "ya", text, ":0,1ya 2\rP", "a\nb\na\nb\nc\nd")
	viCase(t, ">", text, ":0,2>2\r", "a\n\tb\n\tc\nd")
	viCase(t, "no count", text, ":0,1d\r", "a\nb\nc\nd")
	viCase(t, "a count of 0", text, ":0,1d 0\r", "a\nb\nc\nd")
	viCase(t, "copy has no count", text, ":0,1co 2\r", "a\nb\nc\nd")
	viCase(t, "a second address of 0", text, ":0,0d2\r", "a\nb\nc\nd")
}

// TestSearchMatchingNothingAtLineEnd: patterns that can match the empty text
// (x*) do not find the end of the line the cursor's last character is on, nor
// the end of a line going backward (D582).
func TestSearchMatchingNothingAtLineEnd(t *testing.T) {
	viCase(t, "forward from the last character", "abc def\n", "$d/b*\r", "f")
	viCase(t, "backward to the line's own end", "abc def\n", "d?x*\r", "f")
	viCase(t, "dN", "abc def\n", "/x*\r0dN", "f")
	viCase(t, "moves to the next line", "abc\nxyz\n", "$/x*\rrQ", "abc\nQyz")
	viCase(t, "from an empty line", "abc\n\nxyz\n", "j/$\rrQ", "abc\n\nxyQ")
}

// TestGlobalSetsContextMark: :g always sets the previous context mark, also
// with no absolute address and with no match (D585).
func TestGlobalSetsContextMark(t *testing.T) {
	const text = "a\n.b\nc.\n"
	viCase(t, "a match", text, "3G:g/a/p\r1G''ix\x1b", "a\n.b\nxc.")
	viCase(t, "no match", text, "3G:g/zz/p\r1G2G:g/zz/p\r3G''ix\x1b", "a\nx.b\nc.")
	viCase(t, "'' after the command", text, "jw:g/c/p\r''ix\x1b", "a\nx.b\nc.")
}

// TestHeldEscapePlacesScreen: an <escape> held back because it may begin a
// terminal key runs with the next key; that key's command must see the
// screen the insert left (D586).
func TestHeldEscapePlacesScreen(t *testing.T) {
	text := strings.Repeat("line\n", 40)
	for _, c := range []struct {
		key  rune
		line int64
	}{{'H', 8}, {'M', 19}, {'L', 30}} {
		e, _, _ := newTestEngine(t, text)
		e.SetTermKeys(map[string]KeyEvent{"\x1b[A": {Key: KeyUp}})
		e.Resize(23, 80)
		drive(e, "20G10oxx")
		e.Input(KeyEvent{Key: KeyEscape})
		if e.scr.mode != ModeInsert {
			t.Fatal("the <escape> was not held")
		}
		e.Input(KeyEvent{Rune: c.key})
		if got := e.cursor().Line; got != c.line {
			t.Errorf("%c: line %d, want %d", c.key, got, c.line)
		}
	}
}

// TestGlobalKeepsColumn: a matched line shorter than the cursor's column does
// not change where :g/x/d leaves the cursor (D587).
func TestGlobalKeepsColumn(t *testing.T) {
	const text = "one two three\nfoo bar baz qux\nfive six\nfoo x y z abc\nlast line here\n"
	viCase(t, "a short line", text, "$:g/five/d\rrQ", "one two three\nfoo bar baz qux\nfoo x y z abQ\nlast line here")
	viCase(t, "several lines", text, "ww:g/foo/d\rrQ", "one two three\nfive six\nlast linQ here")
	viCase(t, "a body that moves it", text, "$:g/foo/s/o/0/\rrQ", "one two three\nf0o bar baz qux\nfive six\nQ0o x y z abc\nlast line here")
}

// TestInsertIndentWidth: ^T counts a control character as two columns and a
// wide character as two, as they are drawn (D588).
func TestInsertIndentWidth(t *testing.T) {
	driveCase := func(set, keys, want string) {
		t.Helper()
		e, _, _ := newTestEngine(t, "\n")
		drive(e, set)
		driveCtl(e, keys)
		if got := bufText(e); got != want {
			t.Errorf("%q%q: got %q, want %q", set, keys, got, want)
		}
	}
	driveCase("", "i\x16\x04abcde \x14x\x1b", "\x04abcde\t\tx")
	driveCase(":set sw=4\r", "i日本\x14x\x1b", "日本\tx")
	driveCase(":set sw=4\r", "iab\x14x\x1b", "ab  x")
}
