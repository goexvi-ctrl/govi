package engine

import "testing"

// rxS is the modesearch fixture of D186 (s.txt).
const rxS = "the quick brown fox\njumps over the lazy dog\nfoo.bar foo-bar fooXbar\nTHE End of The line\nlast line has foo\n\nx*y x+y a|b (c) [d] {e}\nabc abc abc\n   leading space\ntab\there\nthe the the\n"

// D186: a vi search line is an ex address list (nvi v_exaddr -> ex_range /
// ex_line): offsets add up, blanks are allowed, ';' chains any address,
// out-of-range lines are errors, and anything else after the addresses must
// be a z command. Cursor positions are nvi's, from the goterm comparison.
func TestSearchLineAddresses(t *testing.T) {
	cases := []struct {
		pre, keys string
		want      Pos
		msg       string
	}{
		{"", "/lazy/0\r", Pos{2, 0}, ""},
		{"", "/quick/++\r", Pos{3, 0}, ""},
		{"", "/quick/ +1\r", Pos{2, 0}, ""},
		{"", "/lazy/- 1\r", Pos{2, 0}, ""}, // "-" then "1": -1+1
		{"", "/quick/2 2\r", Pos{5, 0}, ""},
		{"", "/lazy/^1\r", Pos{1, 0}, ""},
		{"", "/quick/3\r", Pos{4, 0}, ""},
		{"", "/quick/+99\r", Pos{1, 0}, "Illegal address: only 11 lines in the file"},
		{"", "/lazy/-99\r", Pos{1, 0}, "Reference to a line number less than 0"},
		{"", "/quick/e\r", Pos{1, 0}, "Characters after search string, line offset and/or z command"},
		{"", "/quick/e+1\r", Pos{1, 0}, "Characters after search string, line offset and/or z command"},
		{"", "/quick/b+1\r", Pos{1, 0}, "Characters after search string, line offset and/or z command"},
		{"", "/quick/,/lazy/\r", Pos{1, 0}, "Characters after search string, line offset and/or z command"},
		{"", "/quick/%\r", Pos{1, 0}, "Characters after search string, line offset and/or z command"},
		{"", "/quick//lazy/\r", Pos{1, 0}, "Illegal address combination"},
		{"", "/quick/$\r", Pos{1, 0}, "Illegal address combination"},
		{"", "/quick/;3\r", Pos{3, 0}, ""},
		{"", "/quick/;.+2\r", Pos{3, 0}, ""},
		{"", "/quick/; /lazy/\r", Pos{2, 15}, ""},
		{"", "/quick/;;\r", Pos{1, 4}, ""},
		{"jjma1G", "/quick/;'a\r", Pos{3, 0}, ""},
		{"", "/lazy/;?quick?\r", Pos{1, 4}, ""},
		// A failing ';' chain leaves the cursor alone (nvi moves it to the
		// first match: an nvi bug, D186).
		{"", "/quick/;/zzz\r", Pos{1, 0}, "Pattern not found"},
		{"", "/lazy/z.\r", Pos{2, 0}, ""},
		{"", "/lazy/zq\r", Pos{1, 0}, "Characters after search string, line offset and/or z command"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, rxS)
		drive(e, c.pre+c.keys)
		if e.scr.cursor != c.want || e.scr.msg != c.msg {
			t.Errorf("%q: cursor %+v msg %q, want %+v %q", c.pre+c.keys, e.scr.cursor, e.scr.msg, c.want, c.msg)
		}
	}
}

// D186: an address of 0, including after a wrapped search, and a search
// motion with one.
func TestSearchLineAddressZero(t *testing.T) {
	const d = "path a/b/c here\nsecond line\nfoo foobar foo\n  foo-bar baz_qux\n--- ### foo\nsix\nseven\n\nnine\n"
	cases := []struct {
		keys string
		want Pos
		msg  string
	}{
		{"G?path?-1\r", Pos{9, 0}, "The search command doesn't permit an address of 0"},
		{"G/path/-1\r", Pos{9, 0}, "Search wrapped; The search command doesn't permit an address of 0"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, d)
		drive(e, c.keys)
		if e.scr.cursor != c.want || e.scr.msg != c.msg {
			t.Errorf("%q: cursor %+v msg %q, want %+v %q", c.keys, e.scr.cursor, e.scr.msg, c.want, c.msg)
		}
	}
	e, _, _ := newTestEngine(t, rxS)
	drive(e, "d/quick/-1\r")
	if bufText(e)+"\n" != rxS || e.scr.msg != "The search command doesn't permit an address of 0" {
		t.Errorf("d/quick/-1: msg %q, buffer changed %v", e.scr.msg, bufText(e)+"\n" != rxS)
	}
}

// D186: a line offset makes a search motion linewise, even an offset of 0;
// a motion ignores what follows its addresses.
func TestSearchLineOffsetMotion(t *testing.T) {
	e, _, _ := newTestEngine(t, rxS)
	drive(e, "d/lazy/0\r")
	if got := e.scr.lineView(1); string(got) != "foo.bar foo-bar fooXbar" {
		t.Errorf("d/lazy/0: line 1 is %q, want the old line 3", string(got))
	}
	e, _, _ = newTestEngine(t, rxS)
	drive(e, "d/lazy/z\r")
	if got := e.scr.lineView(1); string(got) != "lazy dog" || e.scr.msg != "" {
		t.Errorf("d/lazy/z: line 1 is %q msg %q, want \"lazy dog\"", string(got), e.scr.msg)
	}
}

// D185: <escape> on a vi prompt line runs it, as <CR> does (nvi v_tcmd sets
// TXT_ESCAPE). On an empty line it runs only the search prompts (the bare
// prompt repeats the last pattern); : and ! do nothing.
func TestPromptEscapeRunsLine(t *testing.T) {
	cases := []struct {
		keys string
		want Pos
		msg  string
		text string // line 1 afterwards, "" for unchanged
	}{
		{"/foo\x1b", Pos{3, 0}, "", ""},
		{"G?foo\x1b", Pos{5, 14}, "", ""},
		{"d/foo\x1b", Pos{1, 0}, "", "foo.bar foo-bar fooXbar"},
		{":2\x1b", Pos{2, 0}, "", ""},
		{":2\x1bx", Pos{2, 0}, "", ""},
		{"/\x1b", Pos{1, 0}, "No previous search pattern", ""},
		{"/a\x7f\x1b", Pos{1, 0}, "No previous search pattern", ""},
		{"/quick\rG/\x1b", Pos{1, 4}, "Search wrapped", ""},
		{":\x1b", Pos{1, 0}, "", ""},
		{"!!tr a-z A-Z\x1b", Pos{1, 0}, "", "THE QUICK BROWN FOX"},
		{"!!\x1b", Pos{1, 0}, "", ""},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, rxS)
		drive(e, c.keys)
		if e.scr.cursor != c.want || e.scr.msg != c.msg || e.scr.mode != ModeCommand {
			t.Errorf("%q: cursor %+v msg %q mode %v, want %+v %q", c.keys, e.scr.cursor, e.scr.msg, e.scr.mode, c.want, c.msg)
		}
		if c.text != "" && string(e.scr.lineView(1)) != c.text {
			t.Errorf("%q: line 1 %q, want %q", c.keys, string(e.scr.lineView(1)), c.text)
		}
	}
}

// D185: with filec set to <escape>, <escape> on the : line completes a file
// name and never runs the line (nvi v_txt.c txt_fc); cedit=<escape> still
// opens the history window on an empty line.
func TestPromptEscapeFilec(t *testing.T) {
	e, _, _ := newTestEngine(t, rxS)
	drive(e, ":set filec=\x16\x1b\r:2\x1b")
	if e.scr.mode != ModeExColon || string(e.scr.colon) != "2" || e.scr.cursor.Line != 1 {
		t.Errorf(":2<Esc> with filec=<Esc>: mode %v colon %q line %d, want the prompt kept", e.scr.mode, string(e.scr.colon), e.scr.cursor.Line)
	}
	e, _, _ = newTestEngine(t, rxS)
	drive(e, ":set filec=\x16\x1b\r:e zzqq\x1b")
	if e.scr.mode != ModeExColon || string(e.scr.colon) != "e zzqq" {
		t.Errorf(":e zzqq<Esc> with filec=<Esc>: mode %v colon %q, want the prompt kept", e.scr.mode, string(e.scr.colon))
	}
}

// D189: ^A takes the keyword at the cursor as nvi's v_curword does (skip
// blanks, then any character and the word characters after it) and builds
// an ERE (v_searchw), so keywords starting with a non-word character, or
// made of one, are found, also under extended. Positions are nvi's.
func TestCtrlAKeyword(t *testing.T) {
	const d = "path a/b/c here\nsecond line\nfoo foobar foo\n  foo-bar baz_qux\n--- ### foo\nsix\nseven\n\nnine\n"
	const nw = "^foo bar\nx ^foo y\nfoo\n#include a\n#include b\n-foo -foo\n.foo .foo\n+foo +foo\n(foo (foo\n?foo ?foo\n|foo |foo\n$foo $foo\n\\foo \\foo\n@foo @foo\n~foo ~foo\n[foo [foo\n"
	cases := []struct {
		file, keys string
		want       Pos
		msg        string
	}{
		{d, "5G\x01", Pos{5, 1}, ""},
		{d, "5G4l\x01", Pos{5, 5}, ""},
		{d, "4Gw\x01", Pos{4, 5}, "Search wrapped"},
		{d, "4G0\x01", Pos{5, 8}, ""},
		{d, "8G\x01", Pos{8, 0}, ""},
		{d, ":set verbose\r8G\x01", Pos{8, 0}, "Cursor not in a word"},
		{d, "5G\x01n", Pos{5, 2}, ""},
		{nw, "\x01", Pos{2, 2}, ""},
		{nw, "\x01n", Pos{1, 0}, "Search wrapped"},
		{nw, "3G\x01", Pos{6, 1}, ""}, // line 3 is "foo": a word
		{nw, "4G\x01", Pos{5, 0}, ""},
		{nw, "7G\x01", Pos{7, 5}, ""},
		{nw, "8G\x01", Pos{8, 5}, ""},
		{nw, "9G\x01", Pos{9, 5}, ""},
		{nw, "11G\x01", Pos{11, 5}, ""},
		{nw, "13G\x01", Pos{13, 5}, ""},
		{nw, "15G\x01", Pos{15, 5}, ""},
		{nw, "16G\x01", Pos{16, 5}, ""},
		{nw, ":set extended\r8G\x01", Pos{8, 5}, ""},
		{nw, ":set extended\r10G\x01", Pos{10, 5}, ""},
		{nw, ":set extended\r11G\x01", Pos{11, 5}, ""},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, c.file)
		drive(e, c.keys)
		if e.scr.cursor != c.want || e.scr.msg != c.msg {
			t.Errorf("%q: cursor %+v msg %q, want %+v %q", c.keys, e.scr.cursor, e.scr.msg, c.want, c.msg)
		}
	}
	// :s// after ^A uses the ^A pattern, still an ERE.
	e, _, _ := newTestEngine(t, d)
	drive(e, "5G\x01:s//X/\r")
	if got := string(e.scr.lineView(5)); got != "X- ### foo" {
		t.Errorf("^A then :s//X/: line 5 %q, want \"X- ### foo\"", got)
	}
}

// D097: :g with an empty pattern after a :g that ran an :s uses the last RE,
// the :s pattern (nvi ex_global uses sp->re). Already so at 251bfbb.
func TestGlobalEmptyPatternAfterSubst(t *testing.T) {
	e, _, _ := newTestEngine(t, "alpha one\nbeta two\ngamma three\ndelta four\nepsilon five\nzeta six\neta seven\ntheta eight\n")
	if err := e.exExecute("g/a/s/e/Y/"); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("g//s/a/Z/"); err != nil {
		t.Fatal(err)
	}
	want := "alpha onY\nbYta two\ngZmma thrYe\ndYlta four\nepsilon five\nzYta six\nYtZ seven\nthYtZ eight"
	if got := bufText(e); got != want {
		t.Errorf("buffer:\n%s\nwant:\n%s", got, want)
	}
}
