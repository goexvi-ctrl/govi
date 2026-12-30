package engine

import (
	"strings"
	"testing"
)

// TestMapListing is D158 and D295: :map and :map! with no argument list
// the maps as nvi's seq_dump does (common/seq.c), sorted by the left side,
// each character as KEY_NAME shows it, the right side at the next multiple
// of six columns. With none, nvi's M_INFO message (ex/ex_map.c). The
// expected lines are the nvi oracle's (goterm, batch and vi), less nvi's
// terminal cursor-key entries, which govi does not have as maps, and with a
// function-key map as it was typed (D551).
func TestMapListing(t *testing.T) {
	e, _, _ := newTestEngine(t, mapFixture)
	if err := e.exExecute("map"); err != nil {
		t.Fatal(err)
	}
	if e.scr.msg != "No command map entries" || e.scr.msgKind != MsgInfo || len(e.scr.pendingOutput) != 0 {
		t.Errorf(":map, none: msg %q kind %v output %q", e.scr.msg, e.scr.msgKind, e.scr.pendingOutput)
	}
	if err := e.exExecute("map!"); err != nil {
		t.Fatal(err)
	}
	if e.scr.msg != "No input map entries" || e.scr.msgKind != MsgInfo {
		t.Errorf(":map!, none: msg %q kind %v", e.scr.msg, e.scr.msgKind)
	}

	for _, m := range []string{
		"map x dd", "map \x16\x01 \x16\x1bAfoo", "map ab cd", "map a e",
		"map Z \x16\x7f", "map abcdef g", "map #1 foo", "map! q rs",
	} {
		if err := e.exExecute(m); err != nil {
			t.Fatalf("%s: %v", m, err)
		}
	}
	e.scr.pendingOutput = nil
	if err := e.exExecute("map"); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"^A    ^[Afoo",
		"#1    foo",
		"Z     ^?",
		"a     e",
		"ab    cd",
		"abcdef      g",
		"x     dd",
	}
	if got := e.scr.pendingOutput; strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf(":map listing:\n%q\nwant\n%q", got, want)
	}
	e.scr.pendingOutput = nil
	if err := e.exExecute("map!"); err != nil {
		t.Fatal(err)
	}
	if got := e.scr.pendingOutput; len(got) != 1 || got[0] != "q     rs" {
		t.Errorf(":map! listing: %q", got)
	}
}

// TestMapListingFuncKey is D551: a function-key map alone is listed, by :map or
// :map! as it was made, and goes from the list with :unmap.
func TestMapListingFuncKey(t *testing.T) {
	for _, bang := range []string{"", "!"} {
		e, _, _ := newTestEngine(t, mapFixture)
		if err := e.exExecute("map" + bang + " #1 dd"); err != nil {
			t.Fatal(err)
		}
		if err := e.exExecute("map" + bang); err != nil {
			t.Fatal(err)
		}
		if got := e.scr.pendingOutput; len(got) != 1 || got[0] != "#1    dd" {
			t.Errorf(":map%s listing: %q, msg %q", bang, got, e.scr.msg)
		}
		e.scr.pendingOutput, e.scr.msg = nil, ""
		if err := e.exExecute("unmap" + bang + " #1"); err != nil {
			t.Fatal(err)
		}
		if err := e.exExecute("map" + bang); err != nil {
			t.Fatal(err)
		}
		if len(e.scr.pendingOutput) != 0 || !strings.HasSuffix(e.scr.msg, "map entries") {
			t.Errorf(":map%s after :unmap: %q, msg %q", bang, e.scr.pendingOutput, e.scr.msg)
		}
	}
}

// TestMapErrors is D165: nvi's :map, :unmap and :unabbreviate errors
// (ex/ex_map.c, ex/ex_abbrev.c, and the "W" and "w1r" syntaxes of
// ex/ex.c). A single <colon>, <escape> or <newline> may not be mapped in
// command mode; :map! may map them, and a longer lhs may hold them.
func TestMapErrors(t *testing.T) {
	cases := []struct{ cmd, want string }{
		{"map x", "Usage: map[!] [keys replace]"},
		{"map x   ", "Usage: map[!] [keys replace]"},
		{"map #1", "Usage: map[!] [keys replace]"},
		{"map! x", "Usage: map[!] [keys replace]"},
		{"map \x16: dd", "The : character may not be remapped"},
		{"map : dd", "The : character may not be remapped"},
		{"map \x16\x1b dd", "The ^[ character may not be remapped"},
		{"map \x16\n dd", "The ^J character may not be remapped"},
		{"unmap", "Usage: unm[ap][!] word"},
		{"unmap x y", "Usage: unm[ap][!] word"},
		{"unmap! x", `"x" isn't currently mapped`},
		{"unab teh", `"teh" is not an abbreviation`},
		{"unab", "Usage: una[bbrev] word"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, mapFixture)
		err := e.exExecute(c.cmd)
		if err == nil || err.Error() != c.want {
			t.Errorf("%q: error %v, want %q", c.cmd, err, c.want)
		}
	}
	for _, cmd := range []string{"map! : dd", "map! \x16\x1b dd", "map :x dd", "map \x16\x1bx dd", "map \x16\r dd"} {
		e, _, _ := newTestEngine(t, mapFixture)
		if err := e.exExecute(cmd); err != nil {
			t.Errorf("%q: %v", cmd, err)
		}
	}
	// :unmap takes the one word, a ^V quoting a blank in it.
	e, _, _ := newTestEngine(t, mapFixture)
	for _, cmd := range []string{"map a\x16 b x", "unmap a\x16 b"} {
		if err := e.exExecute(cmd); err != nil {
			t.Fatalf("%q: %v", cmd, err)
		}
	}
	if len(e.scr.maps.command) != 0 {
		t.Errorf("unmap of a quoted blank: maps %q", e.scr.maps.command)
	}
}

// TestAbbrevListAndErrors is D169: :ab with no argument lists the
// abbreviations as :map does, or says there are none; nvi's checks on the
// word (ex/ex_abbrev.c ex_abbr); ":ab a b c d" makes a stand for "b c d".
// Messages and listings are the nvi oracle's.
func TestAbbrevListAndErrors(t *testing.T) {
	e, _, _ := newTestEngine(t, mapFixture)
	if err := e.exExecute("ab"); err != nil {
		t.Fatal(err)
	}
	if e.scr.msg != "No abbreviations to display" {
		t.Errorf(":ab, none: msg %q", e.scr.msg)
	}
	for _, cmd := range []string{"ab teh the", "ab abc d e f", "ab -a foo", "ab a b c d"} {
		if err := e.exExecute(cmd); err != nil {
			t.Fatalf("%q: %v", cmd, err)
		}
	}
	e.scr.pendingOutput = nil
	if err := e.exExecute("ab"); err != nil {
		t.Fatal(err)
	}
	want := []string{"-a    foo", "a     b c d", "abc   d e f", "teh   the"}
	if got := e.scr.pendingOutput; strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf(":ab listing:\n%q\nwant\n%q", got, want)
	}

	cases := []struct{ cmd, want string }{
		{"ab a- foo", `Abbreviations must end with a "word" character`},
		{"ab -- foo", `Abbreviations must end with a "word" character`},
		{"ab ab. foo", `Abbreviations must end with a "word" character`},
		{"ab $ foo", `Abbreviations must end with a "word" character`},
		{"ab a\x16\x01 foo", `Abbreviations must end with a "word" character`},
		{"ab! teh the", `Abbreviations must end with a "word" character`},
		{"ab a\x16 b foo", "Abbreviations may not contain tabs or spaces"},
		{"ab a-b foo", "Abbreviations may not mix word/non-word characters, except at the end"},
		{"ab a--b foo", "Abbreviations may not mix word/non-word characters, except at the end"},
		{"ab a.b foo", "Abbreviations may not mix word/non-word characters, except at the end"},
		{"ab .ab foo", "Abbreviations may not mix word/non-word characters, except at the end"},
		{"ab x", "Usage: ab[brev] [word replace]"},
	}
	for _, c := range cases {
		e, _, _ := newTestEngine(t, mapFixture)
		err := e.exExecute(c.cmd)
		if err == nil || err.Error() != c.want {
			t.Errorf("%q: error %v, want %q", c.cmd, err, c.want)
		}
		if len(e.scr.maps.abbrev) != 0 {
			t.Errorf("%q: defined %q", c.cmd, e.scr.maps.abbrev)
		}
	}
	// A word of non-word characters and a last word character is allowed.
	e, _, _ = newTestEngine(t, mapFixture)
	if err := e.exExecute("ab --a foo"); err != nil {
		t.Errorf("ab --a: %v", err)
	}
}
