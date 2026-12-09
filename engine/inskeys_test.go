package engine

import (
	"os"
	"strings"
	"testing"
)

// driveTerm is drive with each byte delivered as the terminal frontend
// delivers it (frontend/tcell translateKey): control bytes as Ctrl keys
// (^_ as Ctrl+'_', ^@ as Ctrl+'@'), \b as <Backspace>, \n as ^J, and 0x7f as
// the rune DEL, which is what the GUI hosts send for their Backspace key.
func driveTerm(e *Engine, keys string) {
	for _, r := range keys {
		switch {
		case r == 0x1b:
			e.Input(KeyEvent{Key: KeyEscape})
		case r == '\r':
			e.Input(KeyEvent{Key: KeyEnter})
		case r == '\b':
			e.Input(KeyEvent{Key: KeyBackspace})
		case r == '\t' || r == 0x7f:
			e.Input(KeyEvent{Rune: r})
		case r == 0:
			e.Input(KeyEvent{Rune: '@', Mods: ModCtrl})
		case r >= 1 && r <= 26:
			e.Input(KeyEvent{Rune: 'a' + r - 1, Mods: ModCtrl})
		case r >= 0x1c && r <= 0x1f:
			e.Input(KeyEvent{Rune: r + 0x40, Mods: ModCtrl})
		default:
			e.Input(KeyEvent{Rune: r})
		}
	}
}

type inskeyCase struct {
	name, initial, keys, want string
}

func runInskeyCases(t *testing.T, cases []inskeyCase) {
	t.Helper()
	for _, c := range cases {
		e, _, _ := newTestEngine(t, c.initial)
		driveTerm(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%s: keys %q\n got %q\nwant %q", c.name, c.keys, got, c.want)
		}
	}
}

// TestInsertBackslashQuotesErase covers D049: in text input a '\' followed by
// an erase or kill character is replaced by that character, taken literally
// (nvi vi/v_txt.c K_BACKSLASH, Q_BTHIS); ^W is not quoted. Expected results
// are nvi's.
func TestInsertBackslashQuotesErase(t *testing.T) {
	rest := "\n\tindented line\n  two spaces\nlast"
	runInskeyCases(t, []inskeyCase{
		{"\\ BS", insmapF, "Aab\\\bx\x1b", "alpha beta gammaab\bx" + rest},
		{"\\ ^U", insmapF, "Aab\\\x15x\x1b", "alpha beta gammaab\x15x" + rest},
		{"\\ DEL", insmapF, "Aab\\\x7fx\x1b", "alpha beta gammaab\x7fx" + rest},
		{"\\ ^H", insmapF, "Aab\\\x08x\x1b", "alpha beta gammaab\bx" + rest},
		{"\\\\ BS", insmapF, "Aab\\\\\bx\x1b", "alpha beta gammaab\\\bx" + rest},
		{"counted", insmapF, "3Aab\\\b\x1b", "alpha beta gammaab\bab\bab\b" + rest},
		{"R mode", insmapF, "Rab\\\bx\x1b", "ab\bxa beta gamma" + rest},
		{"\\ ^W", insmapF, "Aab\\\x17x\x1b", "alpha beta gammaabx" + rest},
		{"\\ c BS", insmapF, "Aab\\c\bx\x1b", "alpha beta gammaab\\x" + rest},
		{"dot", "ab\ncd\n", "A\\\b\x1bj.", "ab\b\ncd\b"},
		{":s", insmapF, ":s/a/\\\b/\r", "\blpha beta gamma" + rest},
		{":s ^U", insmapF, ":s/a/\\\x15/\r", "\x15lpha beta gamma" + rest},
	})
}

// TestInsertCtrlZUnderscore covers D221: insert and replace mode enter ^Z
// and ^_ like any other control character (nvi has no text-input binding
// for them, and vi turns the tty's suspend character off); ^Z does not
// suspend from insert mode.
func TestInsertCtrlZUnderscore(t *testing.T) {
	runInskeyCases(t, []inskeyCase{
		{"i^Z", "x\n", "i\x1a\x1b", "\x1ax"},
		{"i^_", "x\n", "i\x1fabc\x1b", "\x1fabcx"},
		{"A^Z", "xyz\n", "A\x1a\x1b", "xyz\x1a"},
		{"A^_", "xyz\n", "A\x1f\x1b", "xyz\x1f"},
		{"R^Z", "xyz\n", "R\x1a\x1b", "\x1ayz"},
		{"R^_", "xyz\n", "R\x1f\x1b", "\x1fyz"},
		{":s ^_", "xyz\n", ":s/x/\x1f/\r", "\x1fyz"},
	})
}

// TestInsertLiteralNext covers D050: ^V <DEL> enters a DEL, and while ^V is
// pending the line shows a '^' under the cursor, which the quoted character
// replaces (overwriting in R mode, as nvi does).
func TestInsertLiteralNext(t *testing.T) {
	rest := "\n\tindented line\n  two spaces\nlast"
	runInskeyCases(t, []inskeyCase{
		{"^V DEL", insmapF, "A\x16\x7fx\x1b", "alpha beta gamma\x7fx" + rest},
		{"^V ^H", insmapF, "A\x16\bx\x1b", "alpha beta gamma\bx" + rest},
		{"R ^V z", insmapF, "R\x16z\x1b", "zlpha beta gamma" + rest},
		{"i ^V z", insmapF, "i\x16z\x1b", "zalpha beta gamma" + rest},
		{"3A ^V ^A", "x\n", "3A\x16\x01\x1b", "x\x01\x01\x01"},
	})

	e, _, _ := newTestEngine(t, insmapF)
	driveTerm(e, "A\x16")
	if got := string(e.scr.lineView(1)); got != "alpha beta gamma^" {
		t.Errorf("pending ^V: line %q, want %q", got, "alpha beta gamma^")
	}
	curAt(t, e, 1, 16, "pending ^V")
	driveTerm(e, "\x1b")
	if got := string(e.scr.lineView(1)); got != "alpha beta gamma\x1b" {
		t.Errorf("^V <Esc>: line %q", got)
	}

	e, _, _ = newTestEngine(t, insmapF)
	driveTerm(e, "R\x16")
	if got := string(e.scr.lineView(1)); got != "^lpha beta gamma" {
		t.Errorf("pending ^V in R mode: line %q, want %q", got, "^lpha beta gamma")
	}
	curAt(t, e, 1, 0, "pending ^V in R mode")
}

// TestInsertHexPending covers D051 (the parts not decided for govi's
// multi-digit ^X): ^X followed by a non-hex key enters a literal ^X, as does
// ^X<Esc>; while ^X is pending the line shows it and the digits typed; an
// erase key erases the ^X, or the character its digits make. The R-mode
// result keeps govi's (nvi shortens the line, an nvi bug).
func TestInsertHexPending(t *testing.T) {
	rest := "\n\tindented line\n  two spaces\nlast"
	runInskeyCases(t, []inskeyCase{
		{"^X g", insmapF, "A\x18g\x1b", "alpha beta gamma\x18g" + rest},
		{"^X <Esc> x", insmapF, "A\x18\x1bx", "alpha beta gamma" + rest},
		{"^X 41", insmapF, "A\x1841\x1b", "alpha beta gammaA" + rest},
		{"^X 4 BS g", insmapF, "A\x184\bg\x1b", "alpha beta gammag" + rest},
		{"^X BS 4 g", insmapF, "A\x18\b4g\x1b", "alpha beta gamma4g" + rest},
		{"3A ^X", "x\n", "3A\x18\x1b", "x\x18\x18\x18"},
		{"R ^X 41", insmapF, "R\x1841\x1b", "Alpha beta gamma" + rest},
		{"R ^X g", insmapF, "R\x18g\x1b", "\x18gpha beta gamma" + rest},
		{"^X ^A", "x\n", "A\x18\x01\x1b", "x\x18\x01"},
	})

	e, _, _ := newTestEngine(t, insmapF)
	driveTerm(e, "A\x18")
	if got := string(e.scr.lineView(1)); got != "alpha beta gamma\x18" {
		t.Errorf("pending ^X: line %q", got)
	}
	curAt(t, e, 1, 17, "pending ^X")
	driveTerm(e, "4")
	if got := string(e.scr.lineView(1)); got != "alpha beta gamma\x184" {
		t.Errorf("pending ^X4: line %q", got)
	}
	curAt(t, e, 1, 18, "pending ^X4")

	e, _, _ = newTestEngine(t, insmapF)
	driveTerm(e, "R\x184")
	if got := string(e.scr.lineView(1)); got != "\x184pha beta gamma" {
		t.Errorf("pending ^X4 in R mode: line %q", got)
	}
}

// TestReplaceCharControl covers D022: r takes the next key as typed, control
// characters included, and ^V quotes the key after it, so <Esc> and <CR>
// can be put in the line; r^C is interrupted. The cursor starts on the 'a'.
func TestReplaceCharControl(t *testing.T) {
	const fx = "  abc def\n"
	runInskeyCases(t, []inskeyCase{
		{"r^V^A", fx, "^r\x16\x01", "  \x01bc def"},
		{"r^V<CR>", fx, "^r\x16\r", "  \rbc def"},
		{"r^V<Esc>", fx, "^r\x16\x1b", "  \x1bbc def"},
		{"r^V^V", fx, "^r\x16\x16", "  \x16bc def"},
		{"3r^V^A", fx, "^3r\x16\x01", "  \x01\x01\x01 def"},
		{"r^A", fx, "^r\x01", "  \x01bc def"},
		{"r DEL", fx, "^r\x7f", "  \x7fbc def"},
		{"r BS", fx, "^r\b", "  \bbc def"},
		{"3r BS", fx, "^3r\b", "  \b\b\b def"},
		{"r^U", fx, "^r\x15", "  \x15bc def"},
		{"r^W", fx, "^r\x17", "  \x17bc def"},
		{"r^D", fx, "^r\x04", "  \x04bc def"},
		{"r^T", fx, "^r\x14", "  \x14bc def"},
		{"r^X", fx, "^r\x18", "  \x18bc def"},
		{"r^C", fx, "^r\x03", "  abc def"},
		{"r^V^A w .", fx, "^r\x16\x01w.", "  \x01\x01c def"},
		{"r<CR>", fx, "^r\r", "  \nbc def"},
		{"r^J", fx, "^r\n", "  \nbc def"},
		{"r^V^J", fx, "^r\x16\n", "  \nbc def"},
	})
	e, _, _ := newTestEngine(t, fx)
	driveTerm(e, "^r\x03")
	if e.scr.msg != "Interrupted" {
		t.Errorf("r^C: message %q, want Interrupted", e.scr.msg)
	}
}

// TestReplaceEscapeDot covers D281: r<Esc> becomes the dot command (nvi's
// v_replace returns success without reading a character), and '.' replaces
// with the last r character and the count r<Esc> had. Before any r had a
// character nvi's '.' writes a NUL; govi's fails with the bell.
func TestReplaceEscapeDot(t *testing.T) {
	rest := "\n\tindented line\n  two spaces\nlast"
	runInskeyCases(t, []inskeyCase{
		{"rxw3r<Esc>.", insmapF, "rxw3r\x1b.", "xlpha xxxa gamma" + rest},
		{"rxw3r^C.", insmapF, "rxw3r\x03.", "xlpha xxxa gamma" + rest},
		{"rxw3r<Esc>2.", insmapF, "rxw3r\x1b2.", "xlpha xxta gamma" + rest},
		{"3r<Esc>x", insmapF, "3r\x1bx", "lpha beta gamma" + rest},
		{"xr<Esc>.", insmapF, "xr\x1b.", "lpha beta gamma" + rest},
	})
	e, fe, _ := newTestEngine(t, insmapF)
	driveTerm(e, "r\x1b")
	bells := fe.bells
	driveTerm(e, ".")
	if got := bufText(e); strings.ContainsRune(got, 0) || got != strings.TrimSuffix(insmapF, "\n") {
		t.Errorf("r<Esc>. with no r character: got %q", got)
	}
	if fe.bells == bells {
		t.Errorf("r<Esc>. with no r character: no bell")
	}
}

// TestInsertCtrlTReplaceMode covers D224: in R mode the indent ^T adds
// overwrites characters like typed text (nvi txt_dent enters it with
// txt_insch), and <BS> gives them back.
func TestInsertCtrlTReplaceMode(t *testing.T) {
	runInskeyCases(t, []inskeyCase{
		{"R^Tz", "abcdef\nx\n", ":set sw=4\rR\x14z\x1b", "    zf\nx"},
		{"lRZ^Tz", "abcdef\nx\n", ":set sw=4\rlRZ\x14z\x1b", "aZ  zf\nx"},
		{"R^T BS", "abcdef\nx\n", ":set sw=4\rR\x14\b\b\x1b", "  cdef\nx"},
		{"R^T past end", "ab\n", ":set sw=4\rlR\x14z\x1b", "a   z"},
	})
}

// TestInsertCtrlTCtrlDAfterText covers D263: the autoindent ^T adds at the
// start of an insert counts from where the insert began (nvi tp->ai +
// tp->offset), so ^D takes it back instead of entering a literal ^D; ^T
// does not consume blanks from before the insert.
func TestInsertCtrlTCtrlDAfterText(t *testing.T) {
	runInskeyCases(t, []inskeyCase{
		{"A^T^Dx", "foo\n", ":set ai sw=4\rA\x14\x04x\x1b", "foox"},
		{"A^T^T^Dx", "foo\n", ":set ai sw=4\rA\x14\x14\x04x\x1b", "foo x"},
		{"A^Tx^D", "foo\n", ":set ai sw=4\rA\x14x\x04\x1b", "foo x\x04"},
		{"A^T after blanks", "foo  \n", ":set ai sw=4\rA\x14x\x1b", "foo  \tx"},
		{"no ai", "foo\n", ":set sw=4\rA\x14\x04x\x1b", "foo \x04x"},
	})
}

// TestShowmatchCountedInsert covers D054: the repeats of a counted insert
// do not flash the match, so the cursor ends on the last inserted character.
func TestShowmatchCountedInsert(t *testing.T) {
	for _, c := range []struct {
		keys string
		col  int
	}{
		{"3A(a)\x1b", 24},
		{"2A(a)\x1b", 21},
		{"A(a)\x1bj$.", 0},
	} {
		e, _, _ := newTestEngine(t, "alpha beta gamma\nxy\n")
		driveTerm(e, ":set sm\r")
		driveTerm(e, c.keys)
		if e.scr.matchActive {
			t.Errorf("%q: showmatch flash still active", c.keys)
		}
		if c.col > 0 {
			curAt(t, e, 1, c.col, c.keys)
		}
	}
}

// TestWrapMarginIndentAndBlanks covers D055: a wrapmargin / wraplen break
// gives the new line the autoindent, deletes the <blank>s before the moved
// word, and a <blank> that caused the break makes a following <space> be
// discarded (nvi v_txt.c txt_margin, k_cr, wm_skip). The break looks for a
// blank only back to the start of the insert.
func TestWrapMarginIndentAndBlanks(t *testing.T) {
	the := "the quick brown fox jumps over the lazy dog again and again"
	runInskeyCases(t, []inskeyCase{
		{"wraplen ai", "\tfoo\n", ":set wraplen=40 ai\rA " + the + "\x1b",
			"\tfoo the quick brown fox jumps\n\tover the lazy dog again and\n\tagain"},
		{"wl=10 ai", "\n", ":set wl=10 ai\ri  abc def ghi jkl mno pqr stu vwx\x1b",
			"  abc def\n  ghi jkl\n  mno pqr\n  stu vwx"},
		{"blanks at break", "\n", ":set wraplen=40\riaaaa bbbb cccc dddd eeee ffff gggg hhhh    iiii jjjj\x1b",
			"aaaa bbbb cccc dddd eeee ffff gggg hhhh\n iiii jjjj"},
		{"^W joins back", "\n", ":set wraplen=40\ri" + the + "\x17\x17\x17\x17\x17x\x1b",
			"the quick brown fox jumps over the x"},
		{"no break before insert", "aaaa bbbb cccc dddd eeee ffff gggg hhhhhhhh\n", ":set wraplen=40\rAx\x1b",
			"aaaa bbbb cccc dddd eeee ffff gggg hhhhhhhhx"},
		{"counted", "\n", ":set wl=10 ai\r2i  abc def ghi\x1b",
			"  abc def\n  ghi  abc\n  def ghi"},
	})
	e, _, _ := newTestEngine(t, "\n")
	driveTerm(e, ":set wl=10 ai\ri  abc def ghi jkl mno pqr stu vwx")
	curAt(t, e, 4, 9, "wl=10 ai cursor while inserting")
}

// TestInsertHexByte covers the unicode option (D051, D243): with nounicode, ^X
// takes at most 2 hex digits, as nvi's does, and the third is an ordinary
// key; the value is a byte, and one of 0x80 or more is the raw byte, which
// :w writes as that single byte. With unicode (the default) ^X enters the
// Unicode code point of up to 6 digits. Expected bytes are nvi's for the
// nounicode cases.
func TestInsertHexByte(t *testing.T) {
	cases := []struct {
		name      string
		nounicode bool
		initial   string
		keys      string
		want      string // the file after :w
	}{
		{"^X ff", true, "x\n", "A\x18ff\x1b", "x\xff\n"},
		{"^X 414", true, "x\n", "A\x18414\x1b", "xA4\n"},
		{"^X 41424", true, "x\n", "A\x1841424\x1b", "xA424\n"},
		{"^X 41 g", true, "x\n", "A\x1841g\x1b", "xAg\n"},
		{"^X 7f", true, "x\n", "A\x187f\x1b", "x\x7f\n"},
		{"^X e <Esc>", true, "x\n", "A\x18e\x1b", "x\x0e\n"},
		{"^X c3 ^X a9", true, "x\n", "A\x18c3\x18a9\x1b", "x\xc3\xa9\n"},
		{"^X g", true, "x\n", "A\x18g\x1b", "x\x18g\n"},
		{"^X <Esc> x", true, "x\n", "A\x18\x1bx", "x\n"},
		{"^X 4 BS g", true, "x\n", "A\x184\bg\x1b", "xg\n"},
		{"^X BS 4 g", true, "x\n", "A\x18\b4g\x1b", "x4g\n"},
		{"^X 41 BS g", true, "x\n", "A\x1841\bg\x1b", "xg\n"},
		{"3A ^X ff", true, "x\n", "3A\x18ff\x1b", "x\xff\xff\xff\n"},
		{"R ^X ff", true, "abcd\n", "R\x18ff\x1b", "\xffbcd\n"},
		{"R ^X 414", true, "abcd\n", "R\x18414\x1b", "A4cd\n"},
		{"R ^X g", true, "abcd\n", "R\x18g\x1b", "\x18gcd\n"},
		{":s ^X ff", true, "x\n", ":s/x/\x18ff/\r", "\xff\n"},
		{":s ^X 414", true, "x\n", ":s/x/\x18414/\r", "A4\n"},
		{"/ ^X ff", true, "a\xffb\n", "/\x18ff\rx", "ab\n"},
		{"off ^X ff", false, "x\n", "A\x18ff\x1b", "x\u00ff\n"},
		{"off ^X 414", false, "x\n", "A\x18414\x1b", "x\u0414\n"},
		{"off R ^X 414", false, "abcd\n", "R\x18414\x1b", "\u0414bcd\n"},
		{"off :s ^X 414", false, "x\n", ":s/x/\x18414/\r", "\u0414\n"},
	}
	for _, c := range cases {
		e, _, path := newTestEngine(t, c.initial)
		if c.nounicode {
			driveTerm(e, ":set nounicode\r")
		}
		driveTerm(e, c.keys)
		if err := e.exExecute("w!"); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := readBytes(t, path); string(got) != c.want {
			t.Errorf("%s: keys %q\n got %q\nwant %q", c.name, c.keys, got, c.want)
		}
	}

	// The pending ^X and its digit show in the line; the byte entered shows
	// as \xNN, like any raw byte.
	e, _, _ := newTestEngine(t, "x\n")
	driveTerm(e, ":set nounicode\rA\x18f")
	if got := string(e.scr.lineView(1)); got != "x\x18f" {
		t.Errorf("pending ^Xf: line %q", got)
	}
	curAt(t, e, 1, 3, "pending ^Xf")
	driveTerm(e, "f")
	var cells []rune
	for _, c := range DisplayCells(e.scr.displayLine(1)) {
		cells = append(cells, c.Rune)
	}
	if string(cells) != `x\xff` {
		t.Errorf("^Xff displays as %q, want %q", string(cells), `x\xff`)
	}

	// The colon line: the second digit ends the entry.
	e, _, _ = newTestEngine(t, "x\n")
	driveTerm(e, ":set nounicode\r:ab\x18414")
	if got := string(e.scr.colon); got != "abA4" {
		t.Errorf("colon line after ^X414 = %q, want %q", got, "abA4")
	}

	// Ex mode reads its command line the same way.
	e, _, path := newTestEngine(t, "x\n")
	driveTerm(e, ":set nounicode\r")
	e.enterExMode()
	driveTerm(e, "s/x/\x18e9/\r")
	if err := e.exExecute("w!"); err != nil {
		t.Fatal(err)
	}
	if got := readBytes(t, path); string(got) != "\xe9\n" {
		t.Errorf("ex mode s/x/^Xe9/: got %q, want %q", got, "\xe9\n")
	}
}

// TestUnicodeOption covers setting, querying, listing and saving unicode.
func TestUnicodeOption(t *testing.T) {
	e := argFixture(t, "main.txt")
	if got := setShown(t, e, "set unicode?"); got != "unicode" {
		t.Errorf("default: %q", got)
	}
	if got := setShown(t, e, "set nounicode unicode?"); got != "nounicode" {
		t.Errorf("after set nounicode: %q", got)
	}
	if got := setShown(t, e, "set all"); !strings.Contains(got, "nounicode") {
		t.Errorf("set all lacks nounicode:\n%s", got)
	}
	if got := setShown(t, e, "set"); !strings.Contains(got, "nounicode") {
		t.Errorf("set (changed options) lacks nounicode: %q", got)
	}
	if err := e.exExecute("mkexrc off.rc"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("off.rc")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\nset nounicode\n") {
		t.Errorf("off.rc lacks set nounicode:\n%s", data)
	}
	f := New(&captureFrontend{}, Options{})
	cleanupEngine(t, f)
	f.runStartupScript("off.rc", string(data))
	if out := f.TakeStartupOutput(); len(out) != 0 || f.scr.opts.Bool("unicode") {
		t.Errorf("sourcing off.rc: output %q, unicode %v", out, f.scr.opts.Bool("unicode"))
	}

	if got := setShown(t, e, "set unicode unicode?"); got != "unicode" {
		t.Errorf("after set unicode: %q", got)
	}
	if err := e.exExecute("mkexrc on.rc"); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile("on.rc")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "unicode") {
		t.Errorf("on.rc has unicode, which nvi does not know:\n%s", data)
	}
}
