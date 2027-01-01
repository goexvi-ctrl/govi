package engine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// eolEngine edits a file holding text, on a wide screen.
func eolEngine(t *testing.T, text string) (*Engine, string) {
	t.Helper()
	path := writeTemp(t, t.TempDir(), "f.txt", text)
	return optionEngine(t, path), path
}

func ex(t *testing.T, e *Engine, cmds ...string) {
	t.Helper()
	for _, c := range cmds {
		if err := e.exExecute(c); err != nil {
			t.Fatalf(":%s: %v", c, err)
		}
	}
}

// What :w makes of the last line (D599).
func TestFixeol(t *testing.T) {
	for _, tt := range []struct{ name, text, keys, cmds, want string }{
		{"default adds it", "a\nb", "x", "w", "\nb\n"},
		{"set after opening", "a\nb", "x", "set nofixeol|w", "\nb"},
		{"last line changed", "a\nbc", "Gx", "set nofixeol|w", "a\nc"},
		{"last line made empty", "a\nb", "Gx", "set nofixeol|w", "a\n\n"},
		{"last line longer", "a\nb", "GAcd\x1b", "set nofixeol|w", "a\nbcd"},
		{"lines added", "a\nb", "Goc\x1b", "set nofixeol|w", "a\nb\nc\n"},
		{"last line deleted", "a\nb", "Gdd", "set nofixeol|w", "a\n"},
		{"unchanged", "a\nb", "", "set nofixeol|w", "a\nb"},
		{"one line", "a", "", "set nofixeol|w", "a"},
		{"file with a newline", "a\nb\n", "x", "set nofixeol|w", "\nb\n"},
		{"empty file", "", "ia\x1b", "set nofixeol|w", "a\n"},
		{"emptied", "a", "dd", "set nofixeol|w", ""},
		{"empty last line kept", "a\nb", "Go\x1b", "set nofixeol|w", "a\nb\n\n"},
		{"added, then too late", "a\nb", "", "w|set nofixeol|w", "a\nb\n"},
		{"twice", "a\nb", "", "set nofixeol|w|w", "a\nb"},
		{"fixeol adds it later", "a\nb", "", "set nofixeol|w|set fixeol|w", "a\nb\n"},
		{"CR", "a\r\nb\r", "", "set nofixeol|w", "a\r\nb\r"},
		{"raw byte", "a\n\xff", "", "set nofixeol|w", "a\n\xff"},
	} {
		e, path := eolEngine(t, tt.text)
		drive(e, tt.keys)
		ex(t, e, tt.cmds)
		data, err := os.ReadFile(path)
		if err != nil || string(data) != tt.want {
			t.Errorf("%s: file = %q (%v), want %q", tt.name, data, err, tt.want)
		}
	}
}

// Writes to another file: a copy is the same; a part, an append and the input
// of a command end with a newline.
func TestFixeolOtherFile(t *testing.T) {
	for _, tt := range []struct{ cmd, want string }{
		{"w %s", "a\nb\nc"}, {"2,3w %s", "b\nc"}, {"1,2w %s", "a\nb\n"},
		{"w >> %s", "a\nb\nc\n"}, {"w !cat > %s", "a\nb\nc\n"},
	} {
		e, path := eolEngine(t, "a\nb\nc")
		other := filepath.Join(filepath.Dir(path), "o")
		ex(t, e, "set nofixeol", strings.Replace(tt.cmd, "%s", other, 1))
		fileIs(t, other, tt.want)
		if !e.scr.log.NoEOL {
			t.Errorf(":%s: the buffer lost its mark", tt.cmd)
		}
	}
}

// The missing newline is that of one line: a line added after it, or taking
// its place, has one, and undo gives back the line without (D599).
func TestNoeolOfLine(t *testing.T) {
	for _, tt := range []struct{ name, keys, want string }{
		{"line above the last", "GOx\x1b", "a b\nx\nc d"},
		{"other line deleted", "dd", "c d"},
		{"put after", "yyGp", "a b\nc d\na b\n"},
		{"put before", "yyGP", "a b\na b\nc d"},
		{"lines swapped", "ddp", "c d\na b\n"},
		{"last line cut and put back", "Gddp", "a b\nc d\n"},
		{"copy", ":1t$\r", "a b\nc d\na b\n"},
		{"move to the end", ":1m$\r", "c d\na b\n"},
		{"move from the end", ":2m0\r", "c d\na b\n"},
		{"append", ":$a\rx\r.\r", "a b\nc d\nx\n"},
		{"filter", ":$!cat\r", "a b\nc d\n"},
		{"split by CR", "GA\rx\x1b", "a b\nc d\nx\n"},
		{"split by :s", ":$s/ /\x16\r/\r", "a b\nc\nd\n"},
		{"CR taken back", "GA\r\bx\x1b", "a b\nc dx"},
		{"substitute", ":%s/ /-/\r", "a-b\nc-d"},
		{"cc", "Gccx\x1b", "a b\nx"},
		{"cc on both", "2ccx\x1b", "x"},
		{"S with a CR", "GSx\ry\x1b", "a b\nx\ny\n"},
		{"C", "GCx\x1b", "a b\nx"},
		{"shift", "G>>", "a b\n\tc d"},
		{"J", "J", "a b c d"},
		{"join", ":1,2j\r", "a b c d"},
		{"delete into the last line", "wd/d\r", "a d"},
		{"change into the last line", "wc/d\rx\x1b", "a xd"},
		{"undo", "Gox\x1bu", "a b\nc d"},
		{"undo and redo", "Gox\x1buu", "a b\nc d\nx\n"},
		{"undo of a delete", "Gddu", "a b\nc d"},
		{"undo of a join", "Ju", "a b\nc d"},
		{"undo of a CR taken back", "GA\r\bx\x1bu", "a b\nc d"},
		{"redo of a CR taken back", "GA\r\bx\x1buu", "a b\nc dx"},
		{"undo after a write", "Gox\x1b:w\ru", "a b\nc d"},
		{"undo of the last line's text", "GD:w\ru", "a b\nc d"},
		{"U", "GxU", "a b\nc d"},
		{"global", ":g/a/t$\r", "a b\nc d\na b\n"},
		{"global undone", ":g/a/t$\ru", "a b\nc d"},
	} {
		e, path := eolEngine(t, "a b\nc d")
		ex(t, e, "set nofixeol")
		drive(e, tt.keys)
		if got, want := e.scr.noeolMark() != "", !strings.HasSuffix(tt.want, "\n"); got != want {
			t.Errorf("%s: [noeol] shown: %v, want %v", tt.name, got, want)
		}
		ex(t, e, "w")
		if data, _ := os.ReadFile(path); string(data) != tt.want {
			t.Errorf("%s: file = %q, want %q", tt.name, data, tt.want)
		}

		// A file that ends with a newline never loses it.
		e, path = eolEngine(t, "a b\nc d\n")
		ex(t, e, "set nofixeol")
		drive(e, tt.keys)
		ex(t, e, "w")
		if data, _ := os.ReadFile(path); string(data) != strings.TrimSuffix(tt.want, "\n")+"\n" {
			t.Errorf("%s: file with a newline = %q", tt.name, data)
		}
	}
}

// With nofixeol, J and :join on the last line remove its newline (D600).
func TestJoinFinalNewline(t *testing.T) {
	const removed, refused = "Final newline removed", "No following lines to join"
	for _, tt := range []struct{ name, text, keys, msg, want string }{
		{"J", "a\nb\n", "GJ", removed, "a\nb"},
		{"J with a count", "a\nb\n", "G3J", removed, "a\nb"},
		{"one line", "ab\n", "J", removed, "ab"},
		{":join", "a\nb\n", ":$j\r", removed, "a\nb"},
		{":join!", "a\nb\n", ":$j!\r", removed, "a\nb"},
		{":join with a count", "a\nb\n", ":$j 3\r", removed, "a\nb"},
		{"last line by number", "a\nb\n", ":2j\r", refused, "a\nb\n"},
		{"last line by offset", "a\nb\n", ":$-0j\r", refused, "a\nb\n"},
		{"range", "a\nb\n", "G:$,$j\r", refused, "a\nb\n"},
		{":%join of one line", "ab\n", ":%j\r", refused, "ab\n"},
		{":g of pairs", "a\nb\nc\n", ":g/^/j\r", refused, "a b\nc\n"},
		{":g with $", "a\nb\n", ":g/b/$j\r", refused, "a\nb\n"},
		{":v", "a\nb\n", ":v/a/j\r", refused, "a\nb\n"},
		{":@ on each line", "j\nb\n", "\"ayyG:2,$@a\r", refused, "j\nb\n"},
		{":@", "j\nb\n", "\"ayyG:@a\r", removed, "j\nb"},
		{":join of the current line", "a\nb\n", "G:j\r", removed, "a\nb"},
		{"twice", "a\nb\n", "GJJ", refused, "a\nb"},
		{":join twice", "a\nb\n", ":$j\r:$j\r", refused, "a\nb"},
		{"missing already", "a\nb", "GJ", refused, "a\nb"},
		{"empty last line", "a\n\n", "GJ", refused, "a\n\n"},
		{"count past the end", "a\nb\n", "5J", "", "a b\n"},
		{":join past the end", "a\nb\n", ":1j 5\r", "", "a b\n"},
		{":%join", "a\nb\n", ":%j\r", "", "a b\n"},
		{"join, then J", "a\nb\n", "JJ", removed, "a b"},
		{"dot", "a\nb\n", "J.", removed, "a b"},
		{"undo", "a\nb\n", "GJu", "", "a\nb\n"},
		{"redo", "a\nb\n", "GJuu", "", "a\nb"},
		{"undo of :join", "a\nb\n", ":$j\ru", "", "a\nb\n"},
		{"line added later", "a\nb\n", "GJoc\x1b", "", "a\nb\nc\n"},
		{"new text", "", "iab\x1bJ", removed, "ab"},
		{"fixeol", "a\nb\n", ":set fixeol\rxGJ", refused, "\nb\n"},
		{":join with fixeol", "a\nb\n", ":set fixeol\rx:$j\r", refused, "\nb\n"},
		{"fixeol set afterwards", "a\nb\n", "GJ:set fixeol\r", "", "a\nb\n"},
	} {
		e, path := eolEngine(t, tt.text)
		ex(t, e, "set nofixeol")
		drive(e, tt.keys)
		if tt.msg != "" && strings.TrimSuffix(e.scr.msg, ".") != tt.msg {
			t.Errorf("%s: message %q, want %q", tt.name, e.scr.msg, tt.msg)
		}
		ex(t, e, "w")
		if data, _ := os.ReadFile(path); string(data) != tt.want {
			t.Errorf("%s: file = %q, want %q", tt.name, data, tt.want)
		}
	}

	// It is a change of the file, and J leaves the cursor where it is.
	e, _ := eolEngine(t, "a\nbcd\n")
	ex(t, e, "set nofixeol")
	drive(e, "G$J")
	if got := e.fileStatus(); !strings.Contains(got, "modified [noeol]: line 2") || !e.scr.modified {
		t.Errorf("status %q, modified %v", got, e.scr.modified)
	}
	if want := (Pos{Line: 2, Col: 2}); e.scr.cursor != want {
		t.Errorf("cursor %v, want %v", e.scr.cursor, want)
	}
}

func TestNoeolShown(t *testing.T) {
	e, path := eolEngine(t, "a\nb")
	want := func(what, msg string) {
		t.Helper()
		if e.scr.msg != path+": "+msg {
			t.Errorf("%s: %q, want %q", what, e.scr.msg, path+": "+msg)
		}
	}
	want("open", "2 lines, 3 characters [noeol]")
	drive(e, "\x07")
	want("^G", "unmodified [noeol]: line 1 of 2 [50%]")
}

func TestNoeolShownByWrite(t *testing.T) {
	e, path := eolEngine(t, "a\nb")
	ex(t, e, "set nofixeol")
	drive(e, ":w\r")
	if want := "f.txt: 2 lines, 3 characters [noeol]"; !strings.Contains(e.scr.msg, want) {
		t.Errorf(":w: %q, want %q", e.scr.msg, want)
	}
	ex(t, e, "set fixeol")
	drive(e, ":w\r")
	if want := "f.txt: 2 lines, 4 characters"; !strings.Contains(e.scr.msg, want) || strings.Contains(e.scr.msg, "noeol") {
		t.Errorf(":w with fixeol: %q, want %q", e.scr.msg, want)
	}
	if got := e.fileStatus(); strings.Contains(got, "noeol") {
		t.Errorf("status after that: %q", got)
	}
	// Two screens show one file, and one opened in a split is known too.
	e, path = eolEngine(t, "a\n")
	other := writeTemp(t, filepath.Dir(path), "o.txt", "b")
	ex(t, e, "set nofixeol", "E "+other)
	if got := e.fileStatus(); !strings.Contains(got, "unmodified [noeol]: ") {
		t.Errorf("split: %q", got)
	}
	ex(t, e, "w")
	fileIs(t, other, "b")
}

// The missing newline outlives a crash, a failed write and :gui.
func TestNoeolRecovered(t *testing.T) {
	for _, text := range []string{"a\nb", "a\nb\n"} {
		e, path := eolEngine(t, text)
		drive(e, "x")
		e.SyncRecovery()
		crash(e)
		r := optionEngine(t, writeTemp(t, t.TempDir(), "other", ""))
		ex(t, r, "set nofixeol recdir="+e.scr.opts.Str("recdir"))
		if err := r.Recover(path); err != nil {
			t.Fatal(err)
		}
		ex(t, r, "w!")
		fileIs(t, path, text[1:])
	}
}

func TestNoeolSafetyCopy(t *testing.T) {
	e, path := eolEngine(t, "a\nb")
	ex(t, e, "set nofixeol")
	testWriteFault = func(string) error { return errors.New("disk full") }
	err := e.exExecute("w")
	testWriteFault = nil
	if err == nil || !strings.Contains(err.Error(), "FILE TRUNCATED") {
		t.Fatalf("w: %v", err)
	}
	if err := e.Recover(path); err != nil {
		t.Fatal(err)
	}
	ex(t, e, "w!")
	fileIs(t, path, "a\nb")
}

func TestNoeolAcrossGui(t *testing.T) {
	for _, edit := range []string{"", "x"} {
		e, path := eolEngine(t, "ab\nc")
		ex(t, e, "set nofixeol")
		drive(e, edit)
		got := guiHandOver(t, e, path)
		ex(t, got, "w")
		fileIs(t, path, "ab"[len(edit):]+"\nc")
	}
	// So does what undo and redo do to it.
	e, path := eolEngine(t, "a\nb")
	ex(t, e, "set nofixeol")
	drive(e, "Goc\x1b")
	got := guiHandOver(t, e, path)
	for _, want := range []string{"a\nb", "a\nb\nc\n"} {
		drive(got, "u")
		ex(t, got, "w")
		fileIs(t, path, want)
	}
}

func TestMkexrcFixeol(t *testing.T) {
	e, path := eolEngine(t, "a\n")
	rc := filepath.Join(filepath.Dir(path), "rc")
	ex(t, e, "mkexrc "+rc)
	if data, _ := os.ReadFile(rc); strings.Contains(string(data), "fixeol") {
		t.Errorf("the default was written: %s", data)
	}
	ex(t, e, "set nofixeol", "mkexrc! "+rc)
	if data, _ := os.ReadFile(rc); !strings.Contains(string(data), "set nofixeol\n") {
		t.Errorf("nofixeol was not written: %s", data)
	}
}
