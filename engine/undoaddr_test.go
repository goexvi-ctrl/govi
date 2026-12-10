package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// Tests for catalog D010, D074, D079, D080, D085, D086 (parse leftovers),
// D099, D231, D239 and D250. Every expected result was checked against nvi
// (vi and batch).

const (
	uaFive = "a\nb\nc\nd\ne\n"
	uaFq   = "aa foo\nbb bar\ncc foo bar\ndd baz\nee foo\nff qux\n"
	uaF8   = "alpha one\nbeta two\ngamma three\ndelta four\nepsilon five\nzeta six\neta seven\ntheta eight\n"
)

// uaCase runs cmd on content with the cursor on line cur and checks the error
// text ("" for none) and the buffer afterwards ("" for unchanged).
type uaCase struct {
	cmd, err, want string
}

func runUaCases(t *testing.T, content string, cur int64, cases []uaCase) {
	t.Helper()
	for _, c := range cases {
		e, _, _ := newTestEngine(t, content)
		e.gotoLine(cur)
		err := e.exExecute(c.cmd)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != c.err {
			t.Errorf("%q: error %q, want %q", c.cmd, got, c.err)
		}
		want := c.want
		if want == "" {
			want = content[:len(content)-1]
		}
		if b := bufText(e); b != want {
			t.Errorf("%q: buffer %q, want %q", c.cmd, b, want)
		}
	}
}

// D079: an address directly after another is an error, but numbers and signs
// after an address are offsets (nvi ex/ex.c ex_range, ex_line).
func TestExAddressCombinations(t *testing.T) {
	const combo = "Illegal address combination"
	runUaCases(t, uaFive, 2, []uaCase{
		{".1d", "", "a\nb\nd\ne"}, // .1 is .+1
		{"$$d", combo, ""},
		{"1$p", combo, ""},
		{"%-1p", combo, ""},
		{"%+1p", combo, ""},
		{"%1p", combo, ""},
		{"1/c/p", combo, ""},
		{"..p", combo, ""},
		{"2 /c/p", combo, ""},
		{"$1p", "Illegal address: only 5 lines in the file", ""},
		{"3 + 1d", "", "a\nb\nc\nd"}, // a sign with no number counts 1
		{"2 2d", "", "a\nb\nc\ne"},
		{"/c/ 1d", "", "a\nb\nc\ne"},
		{"3^d", "", "a\nc\nd\ne"},
		{"3--d", "", "b\nc\nd\ne"},
		{"3-+d", "", "a\nb\nd\ne"},
		{"--p", "The print command doesn't permit an address of 0", ""},
		{"---p", "Reference to a line number less than 0", ""},
	})
}

// D250: a ' with no mark name.
func TestExBareMarkAddress(t *testing.T) {
	runUaCases(t, uaFive, 2, []uaCase{
		{"'", "No mark name supplied", ""},
		{"1,'", "No mark name supplied", ""},
	})
}

// D231: colons are stripped before blanks, and only once more after the
// addresses; anything that is not a command name is an error. "|" after an
// address is the default print command, then the rest runs.
func TestExCommandNameParse(t *testing.T) {
	runUaCases(t, uaFive, 1, []uaCase{
		{": :2d", "Unknown command name", ""},
		{":: :2d", "Unknown command name", ""},
		{":: 2d", "", "a\nc\nd\ne"},
		{": 2d", "", "a\nc\nd\ne"},
		{"2:d", "", "a\nc\nd\ne"},
		{"2\"x", "Unknown command name", ""},
		{"\"comment", "", ""},
		{"2|d", "", "a\nc\nd\ne"},
		{"9", "Illegal address: only 5 lines in the file", ""},
	})
	// On the vi colon line the prompt's ':' counts: ": \"x" is no comment.
	for _, c := range []struct{ keys, msg, want string }{
		{": :2d\r", "Unknown command name.", "a\nb\nc\nd\ne"},
		{": \"x\r", "Unknown command name.", "a\nb\nc\nd\ne"},
		{":\"x\r", "", "a\nb\nc\nd\ne"},
		{":: 2d\r", "", "a\nc\nd\ne"},
	} {
		e, _, _ := newTestEngine(t, uaFive)
		drive(e, c.keys)
		if e.scr.msg != c.msg || bufText(e) != c.want {
			t.Errorf("vi %q: msg %q buffer %q, want %q %q", c.keys, e.scr.msg, bufText(e), c.msg, c.want)
		}
	}
}

// D074: ":ka" is ":k a".
func TestExMarkNameAttached(t *testing.T) {
	e, _, _ := newTestEngine(t, uaFive)
	for _, cmd := range []string{"3ka", "1", "'ad"} {
		if err := e.exExecute(cmd); err != nil {
			t.Fatalf("%q: %v", cmd, err)
		}
	}
	if got := bufText(e); got != "a\nb\nd\ne" {
		t.Fatalf("3ka then 'ad: %q", got)
	}
	e, _, _ = newTestEngine(t, uaFive)
	drive(e, "4G:ka|2\r'a")
	if e.scr.cursor.Line != 4 {
		t.Fatalf(":ka|2 then 'a: line %d, want 4", e.scr.cursor.Line)
	}
	runUaCases(t, uaFive, 1, []uaCase{
		{"2k", "Usage: [line] k key", ""},
		{"2mark", "Usage: [line] ma[rk] key", ""},
		{"2k ab", "Mark names must be a single character", ""},
		{"0ka", "The k command doesn't permit an address of 0", ""},
	})
}

// D080: addresses past the end or 0 are checked before any command runs;
// counts past the end stop at the last line. nvi fails ":2d 9" with "unable
// to retrieve line 7" (an nvi bug); govi clamps it like "d 9".
func TestExAddressPastEnd(t *testing.T) {
	const only6 = "Illegal address: only 6 lines in the file"
	runUaCases(t, uaFq, 1, []uaCase{
		{"1t9", only6, ""},
		{"1t7", only6, ""},
		{"1m7", only6, ""},
		{"1,2m$+1", only6, ""},
		{"1,2co9", only6, ""},
		{"7p", only6, ""},
		{"1t", "Usage: [line [,line]] t line [flags]", ""},
		{"1t x", "x: bad line specification", ""},
		{"1m$ p", "Usage: [line [,line]] m[ove] line", ""},
		{"1t$ p", "", "aa foo\nbb bar\ncc foo bar\ndd baz\nee foo\nff qux\naa foo"},
		{"1t0", "", "aa foo\naa foo\nbb bar\ncc foo bar\ndd baz\nee foo\nff qux"},
		{"0g/o/p", "The global command doesn't permit an address of 0", ""},
		{"0mark a", "The mark command doesn't permit an address of 0", ""},
		{"0@a", "The @ command doesn't permit an address of 0", ""},
		{"0d", "The delete command doesn't permit an address of 0", ""},
		{"2d 9", "", "aa foo"},
		{"2>9", "", "aa foo\n\tbb bar\n\tcc foo bar\n\tdd baz\n\tee foo\n\tff qux"},
		{"5s/o/0/ 2", "", "aa foo\nbb bar\ncc foo bar\ndd baz\nee f0o\nff qux"},
		{"2,3s/foo/X/ 5", "", "aa foo\nbb bar\ncc X bar\ndd baz\nee X\nff qux"},
		{"0,2s/foo/Y/", "", "aa Y\nbb bar\ncc foo bar\ndd baz\nee foo\nff qux"},
		{"0s/o/0/ 2", "", "aa f0o\nbb bar\ncc foo bar\ndd baz\nee foo\nff qux"},
		{"p 0", "Count may not be zero", ""},
	})
	// ":ya 9" yanks lines 1-6.
	e, _, _ := newTestEngine(t, uaFq)
	for _, cmd := range []string{"ya 9", "$pu"} {
		if err := e.exExecute(cmd); err != nil {
			t.Fatalf("%q: %v", cmd, err)
		}
	}
	if n := e.scr.store.Lines(); n != 12 {
		t.Fatalf(":ya 9 then :$pu: %d lines, want 12", n)
	}
	// ":0s" is legal and matches nothing (nvi ex_s starts at line 1).
	e, _, _ = newTestEngine(t, uaFq)
	if err := e.exExecute("0s/o/0/"); err == nil || err.Error() == "Invalid address" {
		t.Fatalf(":0s: %v, want a no-match error", err)
	}
}

// D085: ":j" with no address or one address joins one more line than the
// count says (nvi ex/ex_join.c); two addresses join exactly those.
func TestExJoinCount(t *testing.T) {
	runUaCases(t, uaFq, 1, []uaCase{
		{"j 3", "", "aa foo bb bar cc foo bar dd baz\nee foo\nff qux"},
		{"2j 2", "", "aa foo\nbb bar cc foo bar dd baz\nee foo\nff qux"},
		{"j!2", "", "aa foobb barcc foo bar\ndd baz\nee foo\nff qux"},
		{"2,2j", "", ""},
		{"2,3j", "", "aa foo\nbb bar cc foo bar\ndd baz\nee foo\nff qux"},
		{"2,3j 2", "", "aa foo\nbb bar\ncc foo bar dd baz\nee foo\nff qux"},
		{"j 9", "", "aa foo bb bar cc foo bar dd baz ee foo ff qux"},
		{"$j", "No following lines to join", ""},
		{"j 0", "Count may not be zero", ""},
		{"j x", "Usage: [line [,line]] j[oin][!] [count] [flags]", ""},
	})
	e, _, _ := newTestEngine(t, uaFq)
	if err := e.exExecute("j 3"); err != nil {
		t.Fatal(err)
	}
	if e.scr.cursor != (Pos{Line: 1, Col: 24}) {
		t.Fatalf(":j 3 cursor %v, want 1,24", e.scr.cursor)
	}
}

// D086 (parse): only a count and flags follow :> and :<.
func TestExShiftArgs(t *testing.T) {
	runUaCases(t, uaFq, 1, []uaCase{
		{"2><", "Usage: [line [,line]] >[>...] [count] [flags]", ""},
		{"2<>", "Usage: [line [,line]] <[<...] [count] [flags]", ""},
		{">0", "Count may not be zero", ""},
		{"2>>", "", "aa foo\n\t\tbb bar\ncc foo bar\ndd baz\nee foo\nff qux"},
		{"2> 2", "", "aa foo\n\tbb bar\n\tcc foo bar\ndd baz\nee foo\nff qux"},
	})
}

// D099: the redo cursor is where the command left it (nvi writes the
// LOG_CURSOR_END record at the start of the next command), and :u with
// nothing to undo fails, which stops a :g.
func TestExUndoRedoCursor(t *testing.T) {
	e, _, _ := newTestEngine(t, uaF8)
	for _, cmd := range []string{"2,3d", "u", "u"} {
		if err := e.exExecute(cmd); err != nil {
			t.Fatalf("%q: %v", cmd, err)
		}
	}
	if e.scr.cursor.Line != 2 {
		t.Fatalf(":2,3d :u :u: line %d, want 2", e.scr.cursor.Line)
	}
	e, _, _ = newTestEngine(t, uaF8)
	drive(e, ":2,3d\ruu")
	if e.scr.cursor.Line != 2 {
		t.Fatalf(":2,3d u u: line %d, want 2", e.scr.cursor.Line)
	}
	// A batch script starts on the last line; the redo still lands on 2.
	e, _, _ = newTestEngine(t, uaF8)
	e.EnterEx()
	exLines(t, e, "2,3d", "u", "u")
	if e.scr.cursor.Line != 2 {
		t.Fatalf("batch 2,3d u u: line %d, want 2", e.scr.cursor.Line)
	}

	e, _, _ = newTestEngine(t, uaF8)
	e.EnterEx()
	for _, c := range []struct{ cmd, err string }{
		{"g/a/u", "No changes to undo\n" + pendingDiscardedMsg},
		{"u", "No changes to undo"},
	} {
		if _, err := e.ExBatchLine(c.cmd); err == nil || err.Error() != c.err {
			t.Errorf("ex %q: %v, want %q", c.cmd, err, c.err)
		}
	}
	// In vi it only rings the bell, and the :g stops.
	e, fe, _ := newTestEngine(t, uaF8)
	drive(e, ":g/a/u\r")
	if fe.bells != 1 || e.scr.msg != "" {
		t.Fatalf("vi :g/a/u: %d bells, msg %q; want 1 bell, no message", fe.bells, e.scr.msg)
	}
	drive(e, ":set verbose\r")
	drive(e, ":u\r")
	if e.scr.msg != "No changes to undo." {
		t.Fatalf("vi :u with verbose: msg %q", e.scr.msg)
	}
}

// D239: the dot command belongs to the screen. A new screen has none; going
// back to the old screen, or editing another file in the same screen, keeps it.
func TestDotPerScreen(t *testing.T) {
	e, _, _ := newTestEngine(t, "AAA BBB CCC\n")
	other := filepath.Join(t.TempDir(), "b.txt")
	if err := os.WriteFile(other, []byte("AAA BBB CCC\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	drive(e, "dw:E "+other+"\r.")
	if got := bufText(e); got != "AAA BBB CCC" || e.scr.msg != "No command to repeat" {
		t.Fatalf("new screen: buffer %q msg %q", got, e.scr.msg)
	}
	driveCtl(e, "\x17.") // ^W back to the first screen
	if got := bufText(e); got != "CCC" {
		t.Fatalf("first screen after ^W and .: %q", got)
	}

	// A file of its own: the first engine's second screen still holds
	// b.txt's lock, which would open it read-only here.
	other = filepath.Join(t.TempDir(), "c.txt")
	if err := os.WriteFile(other, []byte("AAA BBB CCC\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, _, _ = newTestEngine(t, "AAA BBB CCC\n")
	drive(e, "dw:e! "+other+"\r.")
	if got := bufText(e); got != "BBB CCC" {
		t.Fatalf(":e! then .: %q", got)
	}
}

// D010: U puts back the text of the current line only, as nvi's log_setline
// does; lines inserted or deleted stay. The cursor goes to column 0.
func TestULineText(t *testing.T) {
	const ab = "abc def\nxyz uvw\n"
	cases := []struct {
		keys, want string
		cur        Pos
	}{
		{"ddU", "xyz uvw", Pos{1, 0}},
		{"oabc\x1bU", "abc def\n\nxyz uvw", Pos{2, 0}},
		{"JU", "abc def", Pos{1, 0}},
		{"yyjpU", "abc def\nxyz uvw\nabc def", Pos{3, 0}},
		{"yyPU", "abc def\nabc def\nxyz uvw", Pos{1, 0}},
		{"wxxxU", "abc def\nxyz uvw", Pos{1, 0}},
		{"wDU", "abc def\nxyz uvw", Pos{1, 0}},
		{"xxjkU", "abc def\nxyz uvw", Pos{1, 0}},
		{"xjxkU", "bc def\nyz uvw", Pos{1, 0}},
		{"xxxUu", "bc def\nxyz uvw", Pos{1, 0}},
		// nvi empties the line here (its cc deletes and re-inserts it);
		// that is an nvi bug, and govi restores the line.
		{"ccX\x1bU", "abc def\nxyz uvw", Pos{1, 0}},
		{"SX\x1bU", "abc def\nxyz uvw", Pos{1, 0}},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, ab)
		drive(e, c.keys)
		if got := bufText(e); got != c.want || e.scr.cursor != c.cur {
			t.Errorf("%q: buffer %q cursor %v, want %q %v", c.keys, got, e.scr.cursor, c.want, c.cur)
		}
	}
	// u after a U that left inserted or deleted lines does not replay those
	// changes a second time (nvi's ddUu deletes another line).
	for _, keys := range []string{"ddUu", "yyjpUu"} {
		e, _, _ := newTestEngine(t, ab)
		drive(e, keys)
		if got := bufText(e); got != "abc def\nxyz uvw" {
			t.Errorf("%q: buffer %q", keys, got)
		}
	}
}

// TestULineTypedD502: U on a line text input added for a <CR> (or a
// wrapmargin break) leaves it as it is. nvi's txt_resolve db_sets the first
// line of the input and db_appends the rest with their final text, so there
// is no earlier image of those lines for log_setline to put back (D502).
// The line o/O opened is still restored (TestULineText).
func TestULineTypedD502(t *testing.T) {
	const fix = "alpha beta gamma\none two three\n\tindented line\n    four spaces\nseven eight\n"
	cases := []struct {
		keys, want string
		cur        Pos
	}{
		{"2G4|ix\ry\x1bU", "alpha beta gamma\nonex\ny two three\n\tindented line\n    four spaces\nseven eight", Pos{3, 0}},
		{"2G4|3ix\ry\x1bU", "alpha beta gamma\nonex\nyx\nyx\ny two three\n\tindented line\n    four spaces\nseven eight", Pos{5, 0}},
		{"2GAx\ry\x1bU", "alpha beta gamma\none two threex\ny\n\tindented line\n    four spaces\nseven eight", Pos{3, 0}},
		{"2G3ox\x1bU", "alpha beta gamma\none two three\nx\nx\nx\n\tindented line\n    four spaces\nseven eight", Pos{5, 0}},
		{"2Gox\ry\x1bU", "alpha beta gamma\none two three\nx\ny\n\tindented line\n    four spaces\nseven eight", Pos{4, 0}},
		{"2G4|cwX\rY\x1bU", "alpha beta gamma\noneX\nYtwo three\n\tindented line\n    four spaces\nseven eight", Pos{3, 0}},
		{"2G4|RX\rY\x1bU", "alpha beta gamma\noneX\nYwo three\n\tindented line\n    four spaces\nseven eight", Pos{3, 0}},
		{"2GccX\rY\x1bU", "alpha beta gamma\nX\nY\n\tindented line\n    four spaces\nseven eight", Pos{3, 0}},
		{"2G4|c2jX\rY\x1bU", "alpha beta gamma\nX\nY\nseven eight", Pos{3, 0}},
		{"2G4|3ccX\rY\x1bU", "alpha beta gamma\nX\nY\nseven eight", Pos{3, 0}},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, fix)
		drive(e, c.keys)
		if got := bufText(e); got != c.want || e.scr.cursor != c.cur {
			t.Errorf("%q: buffer %q cursor %v, want %q %v", c.keys, got, e.scr.cursor, c.want, c.cur)
		}
	}
	// A wrapmargin break is a typed line too.
	e, _, _ := newTestEngine(t, "x\n")
	drive(e, ":set wraplen=10\rA aaaa bbbb cccc\x1bU")
	if got := bufText(e); got != "x aaaa\nbbbb cccc" {
		t.Errorf("wraplen U: buffer %q", got)
	}
}
