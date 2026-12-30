package engine

import (
	"strings"
	"testing"
	"time"
)

// insmapG is the insmap fixture G of NVI_OPERATIONS_DIVERGENCES.md.
const insmapG = "start \n\tindented line\n  two spaces\nlast\n"

// abCase is a run of keys (driveCtl) on a fixture, checked against the
// buffer's first lines as nvi leaves them.
type abCase struct {
	name, initial, keys, want string
}

func runAbCases(t *testing.T, cases []abCase) {
	t.Helper()
	for _, c := range cases {
		e, _, _ := newTestEngine(t, c.initial)
		driveCtl(e, c.keys)
		if got := bufText(e); !strings.HasPrefix(got, c.want) {
			t.Errorf("%s: %q: got %q, want prefix %q", c.name, c.keys, got, c.want)
		}
	}
}

// TestAbbrevInsertStart covers D166: nvi looks for the abbreviation in the
// inserted text only (vi/v_txt.c txt_abbrev stops at tp->offset), so a word
// typed right after a word character of the old text still expands.
func TestAbbrevInsertStart(t *testing.T) {
	runAbCases(t, []abCase{
		{"space", insmapF, ":ab teh the\rAteh \x1b", "alpha beta gammathe \n"},
		{"esc", insmapF, ":ab teh the\rAteh\x1b", "alpha beta gammathe\n"},
		{"one char", insmapF, ":ab x y\rAx \x1b", "alpha beta gammay \n"},
		{"cr ai", insmapF, ":ab aa foo\r:set ai\rjAaa\rbb\x1b", "alpha beta gamma\n\tindented linefoo\n\tbb\n"},
		{"mid word", "abcd\n", ":ab x y\rlax \x1b", "aby cd"},
		{"cw", "foo bar\n", ":ab teh the\rcwteh\x1b", "the bar"},
	})
}

// TestAbbrevExpansionIsInput covers D167: the expansion is fed back as input
// (txt_abbrev pushes it, CH_ABBREVIATED), so abbreviations chain, a
// self-referencing one stops at nvi's limit, and the recorded keys hold the
// expansion: a count, '.' and '.' with a count insert the expanded text.
func TestAbbrevExpansionIsInput(t *testing.T) {
	runAbCases(t, []abCase{
		{"count", insmapG, ":ab teh the\r3Ateh \x1b", "start the the the \n"},
		{"count mid", insmapG, ":ab teh the\r3Ateh x\x1b", "start the xthe xthe x\n"},
		{"dot", insmapG, ":ab teh the\rAteh \x1bj.", "start the \n\tindented linethe \n"},
		{"dot count", insmapG, ":ab teh the\rAteh \x1bj3.", "start the \n\tindented linethe the the \n"},
		{"dot after redefine", insmapG, ":ab teh the\rAteh \x1b:ab teh XX\rj.", "start the \n\tindented linethe \n"},
		{"chain", insmapG, ":ab aa bb\r:ab bb cc\rAaa \x1b", "start cc \n"},
		{"chain3", insmapG, ":ab a b\r:ab b c\r:ab c d\rAa \x1b", "start d \n"},
		{"non-word first", insmapG, ":ab -a foo\rA-a \x1b", "start foo \n"},
		{"tab", insmapG, ":ab teh the\rAteh\tz\x1b", "start the\tz\n"},
		{"literal ^D", insmapG, ":ab teh the\rAteh\x04\x1b", "start the\x04\n"},
		{"^X", insmapG, ":ab teh the\rAteh\x1841\x1b", "start theA\n"},
		// nvi gives "txthe" for the dot here: it drops as many recorded
		// keys as the word is long, and the word was typed with an erase
		// (an nvi bug, not copied). govi's record erases the word again.
		{"edited word", insmapG, ":ab teh the\rAtx\beh \x1bj.", "start the \n\tindented linethe \n"},
		// The replacement is text as typed: no caret notation (nvi ex
		// "W" syntax); a ^V quotes.
		{"caret", insmapG, ":ab xx a^Ab\rAxx \x1b", "start a^Ab \n"},
		{"quoted", insmapG, ":ab xx a\x16\x01b\rAxx \x1b", "start a\x01b \n"},
	})

	// "ab aa aa aa" expands for ever: nvi stops after 256 keys and drops
	// the rest, leaving "start a".
	e, _, _ := newTestEngine(t, insmapG)
	driveCtl(e, ":ab aa aa aa\rAaa ")
	if !strings.Contains(e.scr.msg, "Abbreviation exceeded expansion limit") {
		t.Errorf("self abbreviation: message %q", e.scr.msg)
	}
	driveCtl(e, "\x1b")
	if got := firstLine(e); got != "start a" {
		t.Errorf("self abbreviation: got %q, want %q", got, "start a")
	}

	// An arrow key ends the word as nvi's <Esc><motion>a input map does.
	e, _, _ = newTestEngine(t, insmapG)
	driveCtl(e, ":ab teh the\rAteh")
	e.Input(KeyEvent{Key: KeyLeft})
	driveCtl(e, "\x1b")
	if got := firstLine(e); got != "start the" {
		t.Errorf("arrow: got %q", got)
	}

	// After u the cursor is where the insert began (nvi: 0,5).
	e, _, _ = newTestEngine(t, insmapG)
	driveCtl(e, ":ab teh the\rAteh \x1bu")
	if c := e.scr.cursor; c != (Pos{Line: 1, Col: 5}) {
		t.Errorf("u: cursor %+v", c)
	}
}

// TestAbbrevDotNoExpansion covers D272: '.' replays the recorded keys with
// abbreviations off (nvi TXT_REPLAY), so a word that was not expanded when
// typed is not expanded by the repeat.
func TestAbbrevDotNoExpansion(t *testing.T) {
	runAbCases(t, []abCase{
		{"defined later", insmapG, "Ax foo\x1b:ab foo foobar\rj0.", "start x foo\n\tindented linex foo\n"},
		{"quoted", insmapG, ":ab foo foobar\rAfoo\x16 x\x1bj.", "start foo x\n\tindented linefoo x\n"},
	})
}

// TestAbbrevPrompt covers D168: abbreviations expand on the : / ? prompt
// (v_tcmd text input), except after an :ab or :unab command name, and not
// in the text of an ex a / i / c (ex/ex_txt.c has no abbreviations).
func TestAbbrevPrompt(t *testing.T) {
	runAbCases(t, []abCase{
		{":s blank", insmapG, ":ab teh the\r:s/a/teh \r", "stthe rt"},
		{":s cr", insmapG, ":ab teh the\r:s/a/teh\r", "stthert"},
		{":ab line", insmapG, ":ab teh the\r:ab teh2 teh \rAteh2 \x1b", "start the  \n"},
		{":a text", insmapG, ":ab teh the\r:a\rteh \r.\r", "start \nteh \n"},
	})
	e, _, _ := newTestEngine(t, "the teh x\n")
	driveCtl(e, ":ab teh the\rw/teh \r")
	if c := e.scr.cursor; c != (Pos{Line: 1, Col: 0}) {
		t.Errorf("search: cursor %+v, want the expanded pattern found at 0", c)
	}
}

// TestAbbrevReplaceAndWrap covers D225: the expansion is entered like typed
// text, so R mode overwrites with it (the word's own overwritten characters
// come back first) and wrapmargin / wraplen count its width.
func TestAbbrevReplaceAndWrap(t *testing.T) {
	runAbCases(t, []abCase{
		{"R", "abcdefgh\n", ":ab xx hello\rRxx \x1b", "hello gh"},
		{"R mid", "abcdefgh\n", ":ab xx hello\rRq xx z\x1b", "q hello z"},
		{"R erase", "abcdefgh\n", ":ab xx hello\rRxx \b\b\b\x1b", "heldefgh"},
		// nvi drops the end of the line here ("h cdefghijklmno"): with a
		// shorter expansion txt_abbrev shortens the line without moving
		// the overwrite characters down (an nvi bug, not copied).
		{"R shorter", "abcdefghijklmnop\n", ":ab xx h\rRxx \x1b", "h cdefghijklmnop"},
		{"wraplen", "", ":ab xx hello_world_long\r:set wraplen=20\ria b c d xx z\x1b", "a b c d\nhello_world_long z"},
		{"wrapmargin", "", ":ab xx hello\r:set wm=30\rixx a b c d e f g h i j k l m n o p xx q\x1b",
			"hello a b\nc d e f g\nh i j k l\nm n o p\nhello q"},
	})
}

// TestMapRhsWithAbbrev covers D170: a map! rhs ending in a blank after an
// abbreviation keeps the blank.
func TestMapRhsWithAbbrev(t *testing.T) {
	runAbCases(t, []abCase{
		{"map! rhs", insmapG, ":ab aa foo\r:map! x aa \rAx\x1b", "start foo \n"},
		{"map! to abbrev", insmapG, ":ab teh the\r:map! Q teh\rAQ x\x1b", "start the x\n"},
		{"abbrev through map!", insmapG, ":ab teh tXe\r:map! X Y\rAteh \x1b", "start tYe \n"},
	})
}

// TestInputMapPrompt covers D162: map! applies on the : / ? prompt (nvi
// v_tcmd reads it with TXT_MAPINPUT), except on a line that starts
// "unmap!", so the map can be removed (v_txt.c txt_unmap).
func TestInputMapPrompt(t *testing.T) {
	runAbCases(t, []abCase{
		{":s", insmapF, ":map! x y\r:s/a/x\r", "ylpha beta gamma\n"},
		{":s a", insmapF, ":map! a X\r:s/p/a\r", "alXha beta gamma\n"},
		{"unmap!", insmapF, ":map! x y\r:unmap! x\rAx\x1b", "alpha beta gammax\n"},
		{"unm!", insmapF, ":map! x y\r:s/a/x/\r:unm! x\r:s/l/x/\r", "yxpha beta gamma\n"},
		{"search", "xa ya\n", ":map! x y\r/x\rix\x1b", "xa yya"},
	})
}

// TestFuncKeyMap covers D163: ":map #N" binds function key N (nvi
// SEQ_FUNCMAP, cl_term.c cl_pfmap), not the characters "#N".
func TestFuncKeyMap(t *testing.T) {
	e, _, _ := newTestEngine(t, "alpha\nbeta\n")
	driveCtl(e, ":map #1 dd\r#1")
	if got := bufText(e); got != "alpha\nbeta" {
		t.Errorf("typed #1: got %q", got)
	}
	driveCtl(e, "\x1b")
	e.Input(KeyEvent{Key: KeyFunc, FuncN: 1})
	if got := bufText(e); got != "beta" {
		t.Errorf("F1: got %q", got)
	}
	e, _, _ = newTestEngine(t, "alpha\n")
	driveCtl(e, ":map! #2 foo\rA")
	e.Input(KeyEvent{Key: KeyFunc, FuncN: 2})
	driveCtl(e, "\x1b")
	if got := bufText(e); got != "alphafoo" {
		t.Errorf("map! F2: got %q", got)
	}
}

// TestMapTimeoutOptions covers D151: the host waits keytime tenths of a
// second for the rest of a map (escapetime when the keys begin with
// <escape>), and for ever with notimeout; and a map that is a prefix of
// another runs at once, as nvi's seq_find finds the shorter one first.
func TestMapTimeoutOptions(t *testing.T) {
	e, _, _ := newTestEngine(t, insmapF)
	if d := e.MapTimeout(); d != 0 {
		t.Errorf("nothing pending: %v", d)
	}
	driveCtl(e, ":map ab x\ra")
	if d := e.MapTimeout(); d != 600*time.Millisecond {
		t.Errorf("default keytime: %v", d)
	}
	driveCtl(e, "\x1b")
	for _, c := range []struct {
		set  string
		want time.Duration
	}{
		{"keytime=1", 100 * time.Millisecond},
		{"keytime=0", 0},
		{"notimeout", 0},
	} {
		e, _, _ := newTestEngine(t, insmapF)
		driveCtl(e, ":set "+c.set+"\r:map ab x\ra")
		if d := e.MapTimeout(); d != c.want || !e.MapPending() {
			t.Errorf("%s: %v pending %v, want %v", c.set, d, e.MapPending(), c.want)
		}
	}
	e, _, _ = newTestEngine(t, insmapF)
	driveCtl(e, ":set escapetime=20\r:map \x16\x1bx dd\r")
	e.Input(KeyEvent{Key: KeyEscape})
	if d := e.MapTimeout(); d != 2*time.Second {
		t.Errorf("escapetime: %v pending %v", d, e.MapPending())
	}

	// ab and abc mapped: "ab" runs dd with no wait.
	e, _, _ = newTestEngine(t, insmapF)
	driveCtl(e, ":map ab dd\r:map abc yyP\rab")
	if got := firstLine(e); got != "\tindented line" || e.MapPending() {
		t.Errorf("ab/abc: line %q pending %v", got, e.MapPending())
	}
}

// TestAbbrevQuotedNewline: a ^V-quoted <newline> ends the line and checks
// for an abbreviation as an unquoted one does; '.' repeats the expansion.
// (nvi's '.' gives "tthe" here: it drops the recorded ^V instead of the
// word's first key, an nvi bug not copied.)
func TestAbbrevQuotedNewline(t *testing.T) {
	runAbCases(t, []abCase{
		{"^V^J", insmapG, ":ab teh the\rAteh\x16\nx\x1bj.", "start the\nx\n\tindented linethe\nx\n"},
	})
}
