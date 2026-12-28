package engine

import (
	"fmt"
	"strings"
	"testing"
)

// countedText returns lines "<prefix><n>" for n from 1 to count.
func countedText(prefix string, count int) string {
	var b strings.Builder
	for i := 1; i <= count; i++ {
		fmt.Fprintf(&b, "%s%d\n", prefix, i)
	}
	return b.String()
}

// The comment option starts vi after a leading comment (nvi file_comment,
// D240). The positions are nvi's.
func TestCommentOption(t *testing.T) {
	for _, tt := range []struct {
		name, text string
		line       int64
		col        int
	}{
		{"shell", "#c\n#d\n  x1\nx2\n", 3, 2},
		{"C++", "//c\n//d\nx1\n", 3, 0},
		{"C", "/*\n * c\n */\ncode\n", 3, 1},
		{"C on one line", "/* a */\ncode\n", 1, 0},
		{"C with text after it", "/* a\nb */ c\nd\n", 2, 0},
		{"C that shares its star", "/*/\nb\n", 1, 0},
		{"C with no end", "/* a\nb\nc\n", 1, 0},
		{"empty lines before", "\n\n# c\nx\n", 4, 0},
		{"blank line before", " \n#a\nx\n", 1, 0},
		{"indented", " # a\nb\n", 1, 1},
		{"empty line after", "#a\n\n#b\nx\n", 2, 0},
		{"one slash after", "//a\n/\nx\n", 2, 0},
		{"nothing else", "#a\n#b\n", 1, 0},
		{"no comment", "one\ntwo\n", 1, 0},
		{"empty lines", "\n\n", 1, 0},
		{"empty file", "", 1, 0},
	} {
		dir := t.TempDir()
		path := writeTemp(t, dir, "f", tt.text)
		e := optionEngine(t, path, "set comment")
		if want := (Pos{Line: tt.line, Col: tt.col}); e.scr.cursor != want {
			t.Errorf("%s: cursor %v, want %v", tt.name, e.scr.cursor, want)
		}
		if tt.text != "" {
			if mk, ok := e.scr.marks.Get('\''); !ok || mk.Line != tt.line {
				t.Errorf("%s: previous context %v, %v", tt.name, mk, ok)
			}
		}
		if e = optionEngine(t, path); e.scr.cursor.Line != 1 {
			t.Errorf("%s: option off: line %d", tt.name, e.scr.cursor.Line)
		}
	}
}

// Where the line is on the screen: in the middle when vi starts, at the top
// for a file edited later or in a split; and a file edited before returns to
// where it was left.
func TestCommentOptionScreen(t *testing.T) {
	dir := t.TempDir()
	long := writeTemp(t, dir, "long", countedText("# ", 30)+countedText("code ", 40))
	plain := writeTemp(t, dir, "plain", "one\ntwo\n")
	at := func(what string, e *Engine, line, top int64) {
		t.Helper()
		if e.scr.cursor.Line != line || e.scr.top != top {
			t.Errorf("%s: line %d, top %d; want %d, %d", what, e.scr.cursor.Line, e.scr.top, line, top)
		}
	}

	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	ex(t, e, "set comment recdir="+t.TempDir())
	first := writeTemp(t, dir, "first", countedText("# ", 30)+countedText("code ", 40)) // e keeps its lock
	if err := e.Open(first); err != nil {
		t.Fatal(err)
	}
	e.Resize(15, 400)
	at("start", e, 31, 24)

	e = optionEngine(t, plain, "set comment")
	e.Resize(15, 400)
	drive(e, ":e "+long+"\r")
	at(":e", e, 31, 31)
	drive(e, "jj:e "+plain+"\r:e "+long+"\r")
	at("edited before", e, 33, 26)

	e = optionEngine(t, plain, "set comment")
	e.Resize(20, 400)
	drive(e, ":E "+long+"\r")
	at(":E", e, 31, 31)

	// In ex mode a file starts on its last line.
	e = optionEngine(t, plain, "set comment")
	e.scr.mode = ModeExText
	ex(t, e, "e "+long)
	if e.scr.cursor.Line != 70 {
		t.Errorf("ex mode: line %d", e.scr.cursor.Line)
	}
}
