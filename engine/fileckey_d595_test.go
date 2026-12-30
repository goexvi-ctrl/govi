package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// D595: filec can be any character, a control character too, which then
// completes a name before it does anything else on the line (nvi v_txt.c).
// After a '\' it is an ordinary character, and elsewhere than at a name it
// keeps its meaning.
func TestFilecControlCharacterD595(t *testing.T) {
	ctrl := func(r rune) KeyEvent { return KeyEvent{Rune: r, Mods: ModCtrl} }
	for _, tc := range []struct {
		filec string
		key   KeyEvent
		typed string
		want  string
	}{
		{"\x05", ctrl('e'), "e he", "e hello"},
		{"\x05", KeyEvent{Rune: 0x05}, "e he", "e hello"},
		{"\x18", ctrl('x'), "w he", "w hello"},
		{"\x17", ctrl('w'), "r he", "r hello"},
		{"\x15", ctrl('u'), "e he", "e hello"},
		{"\x16", ctrl('v'), "e he", "e hello"},
		{"\x08", KeyEvent{Key: KeyBackspace}, "e he", "e hello"},
		{"\x08", ctrl('h'), "e he", "e hello"},
		{"\x08", KeyEvent{Rune: 0x7f}, "e he", "e h"},
		{"\x1c", ctrl('\\'), "e he", "e hello"},
		{"\x1f", ctrl('_'), "e he", "e hello"},
		{"\r", KeyEvent{Key: KeyEnter}, "e he", "e hello"},
		{"\x1b", KeyEvent{Key: KeyEscape}, "e he", "e hello"},
		{"\t", KeyEvent{Key: KeyTab}, "e he", "e hello"},
		{"\x17", ctrl('w'), "s/a/b c", "s/a/b "},
		{"\x15", ctrl('u'), "set nu", ""},
		{"\x05", ctrl('e'), "s/a/", "s/a/\x05"},
		{"\x05", ctrl('e'), "e he\\", "e he\\\x05"},
		{"\t", KeyEvent{Rune: '\t'}, "e he\\", "e he\\\t"},
		{"\x05", ctrl('x'), "e he", "e he"}, // hex entry, as ever
		{"e", ctrl('e'), "w x", "w x\x05"},  // the letter is not the control character
	} {
		e, _, path := newTestEngine(t, "x\n")
		dir := filepath.Dir(path)
		if err := os.WriteFile(filepath.Join(dir, "hello"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		e.SetCwd(dir)
		e.scr.opts.s["filec"] = tc.filec
		drive(e, ":")
		for _, r := range tc.typed {
			e.Input(KeyEvent{Rune: r})
		}
		e.Input(tc.key)
		if got := string(e.scr.colon); got != tc.want {
			t.Errorf("filec %q, %q then %+v: %q, want %q", tc.filec, tc.typed, tc.key, got, tc.want)
		}
	}
}

// After a ^V the filec and cedit characters are not looked at, so a quoted
// <newline> ends the line also when it is the filec character (nvi v_txt.c).
func TestFilecQuotedNewlineD595(t *testing.T) {
	for _, opt := range []string{"filec", "cedit"} {
		e, _, path := newTestEngine(t, "x\n")
		dir := filepath.Dir(path)
		if err := os.WriteFile(filepath.Join(dir, "hello"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		e.SetCwd(dir)
		e.scr.opts.s[opt] = "\n"
		drive(e, ":e he")
		e.Input(KeyEvent{Rune: 0x16})
		e.Input(KeyEvent{Rune: 'j', Mods: ModCtrl})
		if got := filepath.Base(e.scr.name); got != "he" || len(e.scr.colon) != 0 {
			t.Errorf("%s: file %q, line %q, want the file he", opt, got, string(e.scr.colon))
		}
	}
}
