package engine

import "testing"

// TestJoinNviRules covers nvi's join rules (ex/ex_join.c ex_join) for J, :j
// and :j! (D227). The ")" test looks at the next line's first character
// before its blanks are stripped, so an indented ")" still gets a separator;
// :j! appends each line verbatim; an empty line adds nothing (no separator);
// and while the joined text is still empty the next line is taken verbatim.
// Expected results are nvi's.
func TestJoinNviRules(t *testing.T) {
	viCase(t, "J indented )", "Hello\n  )World\n", "J", "Hello )World")
	viCase(t, "J tab-indented )", "Hello\n\t)World\n", "J", "Hello )World")
	viCase(t, "J . indented )", "Hello.\n  )World\n", "J", "Hello.  )World")
	viCase(t, "J unindented )", "Hello\n)World\n", "J", "Hello)World")
	viCase(t, "3J indented ) mid", "a\n  ) b\nc\n", "3J", "a ) b c")
	viCase(t, "J trailing blank, indented )", "abc \n  )x\n", "J", "abc )x")
	viCase(t, "J empty line", "a\n\n", "J", "a")
	viCase(t, "J blank line", "a\n  \n", "J", "a ")
	viCase(t, "J . empty line", "a.\n\n", "J", "a.")
	viCase(t, "3J empty last line", "abc\ndef\n\n", "3J", "abc def")
	viCase(t, "3J empty middle line", "abc\n\ndef\n", "3J", "abc def")
	viCase(t, "J empty first line", "\n  cd\n", "J", "  cd")
	viCase(t, "3J empty first lines", "\n\n  x\n", "3J", "  x")
	viCase(t, "J u", "Hello\n  )World\n", "Ju", "Hello\n  )World")

	exCase := func(name, initial, cmd, want string) {
		t.Helper()
		e, _, _ := newTestEngine(t, initial)
		typeColon(e, cmd)
		if got := bufText(e); got != want {
			t.Errorf("%s: :%s on %q\n got %q\nwant %q", name, cmd, initial, got, want)
		}
	}
	exCase(":j indented )", "Hello\n  )World\n", "1,2j", "Hello )World")
	exCase(":j . indented )", "Hello.\n  )World\n", "1,2j", "Hello.  )World")
	exCase(":j empty line", "a\n\n", "1,2j", "a")
	exCase(":j empty last line", "abc\ndef\n\n", "1,3j", "abc def")
	exCase(":j blank then )", "a\n  \n  )b\n", "1,3j", "a )b")
	exCase(":j empty first lines", "\n\n \n  z\n", "1,4j", " z")
	exCase(":j! verbatim", "Hello\n  World\n", "1,2j!", "Hello  World")
	exCase(":j! blank line", "a\n   \nb\n", "1,3j!", "a   b")
	exCase(":j! tab", "a\n\tb\n", "1j!", "a\tb")
	exCase(":j! three", "a\n b\n  c\n", "1,3j!", "a b  c")
	exCase(":j! empty line", "a\n\nb\n", "1,3j!", "ab")
	exCase(":j! .", "a.\nb\n", "1j!", "a.b")
	exCase(":j! empty first line", "\n  cd\n", "1j!", "  cd")

	// Cursor: on the separator, or on the last char of the first part when
	// there is none (nvi).
	e, _, _ := newTestEngine(t, "Hello\n  )World\n")
	drive(e, "J")
	curAt(t, e, 1, 5, "J indented )")
	e, _, _ = newTestEngine(t, "a\n\n")
	drive(e, "J")
	curAt(t, e, 1, 0, "J empty line")
	e, _, _ = newTestEngine(t, "abc\ndef\n\n")
	drive(e, "3J")
	curAt(t, e, 1, 3, "3J empty last line")
	e, _, _ = newTestEngine(t, "Hello\n  World\n")
	typeColon(e, "1,2j!")
	curAt(t, e, 1, 4, ":j!")
	e, _, _ = newTestEngine(t, "a\n   \nb\n")
	typeColon(e, "1,3j!")
	curAt(t, e, 1, 3, ":j! blank line")
}

// TestTildeCountCrossesLines covers a count on ~ running past the end of the
// line (D024): nvi (vi/v_ulcase.c v_ulcase) goes on at the start of the
// following lines; the line break uses up no count; the end of the file, and
// an empty line, take what is left. Expected results and cursors are nvi's.
func TestTildeCountCrossesLines(t *testing.T) {
	for _, c := range []struct {
		name, initial, keys, want string
		line                      int64
		col                       int
	}{
		{"l99~", "abc\ndef\nghi\n", "l99~", "aBC\nDEF\nGHI", 3, 2},
		{"99~", "abc\ndef\nghi\n", "99~", "ABC\nDEF\nGHI", 3, 2},
		{"l3~", "abc\ndef\nghi\n", "l3~", "aBC\nDef\nghi", 2, 1},
		{"l4~", "abc\ndef\nghi\n", "l4~", "aBC\nDEf\nghi", 2, 2},
		{"2~ in line", "abc\ndef\nghi\n", "2~", "ABc\ndef\nghi", 1, 2},
		{"$5~", "abc\ndef\nghi\n", "$5~", "abC\nDEF\nGhi", 3, 1},
		{"jl99~ to EOF", "abc\ndef\nghi\n", "jl99~", "abc\ndEF\nGHI", 3, 2},
		{"empty line stops", "abc\n\ndef\nghi\n", "l9~", "aBC\n\ndef\nghi", 2, 0},
		{"empty last line", "abc\ndef\n\n", "jl99~", "abc\ndEF\n", 3, 0},
		{"one-char last line", "abc def ghij\nx\n", "$5~", "abc def ghiJ\nX", 2, 0},
		{"from an empty line", "\nabc\n", "5~", "\nabc", 1, 0},
		{"30~", "one two\nthree four five six\n", "30~", "ONE TWO\nTHREE FOUR FIVE SIX", 2, 18},
		{"10~", "one two\nthree four five six\n", "10~", "ONE TWO\nTHRee four five six", 2, 3},
		{"dot", "abc\ndef\nghi\njkl\nmno\n", "l4~.", "aBC\nDEF\nGHI\njkl\nmno", 3, 2},
		{"u", "abc\ndef\nghi\n", "l99~u", "abc\ndef\nghi", 1, 1},
		{"u u", "abc\ndef\nghi\n", "l99~uu", "aBC\nDEF\nGHI", 3, 2},
	} {
		e, _, _ := newTestEngine(t, c.initial)
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%s: keys %q on %q\n got %q\nwant %q", c.name, c.keys, c.initial, got, c.want)
		}
		curAt(t, e, c.line, c.col, c.name)
	}
}

// TestCountedPutCharwise covers a count on P and p with a characterwise
// buffer (D017). nvi's P (vi/v_put.c v_Put) puts every copy at the original
// cursor, so the copies come out whole; govi's counted p
// deliberately gives clean copies too (nvi's interleaves them -- an nvi bug,
// [KEEP]).
func TestCountedPutCharwise(t *testing.T) {
	for _, c := range []struct {
		name, initial, keys, want string
		col                       int
	}{
		{"yw3P", "abc def\n", "yw3P", "abc abc abc abc def", 0},
		{"yw$3P", "abc def\n", "yw$3P", "abc deabc abc abc f", 6},
		{"y/e 2P", "abc def\n", "y/e\r2P", "abc dabc dabc def", 0},
		{"named yw3P", "abc def\n", "\"ayw3\"aP", "abc abc abc abc def", 0},
		{"yw3P .", "abc def\n", "yw3P.", "abc abc abc abc abc abc abc def", 0},
		{"yw3P w .", "abc def\n", "yw3Pw.", "abc abc abc abc abc abc abc def", 4},
		{"yw3P u", "abc def\n", "yw3Pu", "abc def", 0},
		{"xl3P", "abc def\n", "xl3P", "baaac def", 1},
		{"multi-line 3P", "abc\ndef\n", "ly/e\r0k3P", "bc\ndbc\ndbc\ndabc\ndef", 0},
		// Counted p: clean copies, also of text that crosses a line.
		{"multi-line p", "abc\ndef\n", "ly/e\r1G0p", "abc\ndbc\ndef", 1},
		{"multi-line 2p", "abc\ndef\n", "ly/e\r1G02p", "abc\ndbc\ndbc\ndef", 1},
		{"multi-line 3p", "abc\ndef\n", "ly/e\r1G03p", "abc\ndbc\ndbc\ndbc\ndef", 1},
		{"multi-line $2p", "abc\ndef\n", "ly/e\r1G$2p", "abcbc\ndbc\nd\ndef", 3},
		{"three-line 2p", "abc\nx\ndef\n", "ly/e\r1G02p", "abc\nx\ndbc\nx\ndbc\nx\ndef", 1},
		{"multi-line p.", "abc\ndef\n", "ly/e\r1G02p1G0.", "abc\ndbc\ndbc\ndbc\ndbc\ndef", 1},
		{"multi-line 2p u", "abc\ndef\n", "ly/e\r1G02pu", "abc\ndef", 0},
		{"yw3p", "abc def\n", "yw3p", "aabc abc abc bc def", 1},
		{"y/e 2p", "abc def\n", "y/e\r2p", "aabc dabc dbc def", 1},
		{"x3p", "abc def\n", "x3p", "baaac def", 1},
	} {
		e, _, _ := newTestEngine(t, c.initial)
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%s: keys %q on %q\n got %q\nwant %q", c.name, c.keys, c.initial, got, c.want)
		}
		curAt(t, e, 1, c.col, c.name)
	}
}
