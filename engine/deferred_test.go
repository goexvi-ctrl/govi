package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIncrement(t *testing.T) {
	viCase(t, "increment", "x = 41;\n", "f4#+", "x = 42;")
	viCase(t, "decrement", "n = 100\n", "f1#-", "n = 99")
	viCase(t, "increment-count", "v 5\n", "f53#+", "v 8")
	// The number starts at the cursor: the - before it is not part of it.
	viCase(t, "increment-negative", "t -3\n", "f3#+", "t -4")
	viCase(t, "increment-negative-on-sign", "t -3\n", "f-#+", "t -2")
}

func TestTildeop(t *testing.T) {
	e, _, _ := newTestEngine(t, "hello world\n")
	e.exExecute("set tildeop")
	drive(e, "~w") // toggle-case to end of word
	if bufText(e) != "HELLO world" {
		t.Fatalf("~w with tildeop: got %q", bufText(e))
	}
	drive(e, "~~") // toggle whole line
	if bufText(e) != "hello WORLD" {
		t.Fatalf("~~ with tildeop: got %q", bufText(e))
	}
}

// D157: ~ with a motion leaves the cursor where y does: ~~ and ~j keep the
// column, ~b goes to the start of the word.
func TestTildeopCursor(t *testing.T) {
	const text = "one\ntwo words\n  three bits\nfour score\n   \n"
	for _, c := range []struct {
		at, mot string
		want    Pos
	}{
		{"2Gll", "~", Pos{2, 2}},
		{"2Gll", "j", Pos{2, 2}},
		{"3G$", "k", Pos{2, 8}},
		{"4Gll", "2k", Pos{2, 2}},
		{"2Gllma4Glll", "'a", Pos{2, 3}},
		{"2G$", "b", Pos{2, 4}},
		{"2G$", "0", Pos{2, 0}},
		{"2G$", "h", Pos{2, 7}},
		{"2G$", "Fo", Pos{2, 5}},
		{"2G", "w", Pos{2, 0}},
		{"4G", "?bi\r", Pos{3, 8}},
		{"3G$", "1G", Pos{1, 0}},
		{"G$", "w", Pos{5, 2}},
	} {
		ymot := c.mot
		if ymot == "~" {
			ymot = "y"
		}
		for _, keys := range []string{"~" + c.mot, "y" + ymot} {
			e, _, _ := newTestEngine(t, text)
			mustEx(t, e, "set tildeop")
			drive(e, c.at+keys)
			if e.scr.cursor != c.want {
				t.Errorf("%s%q: cursor %v, want %v", c.at, keys, e.scr.cursor, c.want)
			}
		}
	}
}

func TestInsertHex(t *testing.T) {
	e, _, _ := newTestEngine(t, "\n")
	drive(e, "i")
	e.Input(KeyEvent{Rune: 'x', Mods: ModCtrl}) // ^X
	drive(e, "41 ")                             // hex 41 = 'A', space terminates
	drive(e, "\x1b")
	if bufText(e) != "A " {
		t.Fatalf("^X hex insert: got %q", bufText(e))
	}
}

func TestInsertHexUnicode(t *testing.T) {
	// 4 hex digits: a BMP code point (U+00E9 é), ESC terminates.
	e, _, _ := newTestEngine(t, "\n")
	drive(e, "i")
	e.Input(KeyEvent{Rune: 'x', Mods: ModCtrl})
	drive(e, "00e9\x1b")
	if bufText(e) != "é" {
		t.Fatalf("4-digit ^X: got %q, want %q", bufText(e), "é")
	}
}

func TestInsertHexAstralAutoTerminates(t *testing.T) {
	// 6 hex digits auto-insert (no terminator); the next key is literal.
	e, _, _ := newTestEngine(t, "\n")
	drive(e, "i")
	e.Input(KeyEvent{Rune: 'x', Mods: ModCtrl})
	drive(e, "01f600") // U+1F600 😀
	drive(e, "Z\x1b")
	want := "\U0001F600Z"
	if bufText(e) != want {
		t.Fatalf("6-digit ^X auto-terminate: got %q, want %q", bufText(e), want)
	}
}

func TestInsertHexOutOfRange(t *testing.T) {
	// A value past U+10FFFF is inserted as U+FFFD.
	e, _, _ := newTestEngine(t, "\n")
	drive(e, "i")
	e.Input(KeyEvent{Rune: 'x', Mods: ModCtrl})
	drive(e, "ffffff\x1b")
	if bufText(e) != "�" {
		t.Fatalf("out-of-range ^X: got %q, want U+FFFD", bufText(e))
	}
}

func TestNulReplay(t *testing.T) {
	e, _, _ := newTestEngine(t, "\n")
	drive(e, "ifoo\x1b")                        // insert "foo"
	drive(e, "o")                               // open a new line, insert mode
	e.Input(KeyEvent{Rune: '@', Mods: ModCtrl}) // NUL: replay "foo"
	drive(e, "\x1b")
	if bufText(e) != "foo\nfoo" {
		t.Fatalf("NUL replay: got %q", bufText(e))
	}
}

func TestAlternateFile(t *testing.T) {
	dir := t.TempDir()
	a := writeTemp(t, dir, "a.txt", "AAA\n")
	b := writeTemp(t, dir, "b.txt", "BBB\n")
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.OpenArgs([]string{a})
	e.Resize(10, 40)
	e.exExecute("edit " + b)
	if bufText(e) != "BBB" {
		t.Fatalf("after edit b: %q", bufText(e))
	}
	e.Input(KeyEvent{Rune: '^', Mods: ModCtrl}) // ^^ back to a
	if bufText(e) != "AAA" {
		t.Fatalf("after ^^: %q", bufText(e))
	}
	e.Input(KeyEvent{Rune: '^', Mods: ModCtrl}) // ^^ back to b
	if bufText(e) != "BBB" {
		t.Fatalf("after ^^ again: %q", bufText(e))
	}
}

func TestShellFilter(t *testing.T) {
	exCase(t, "sort", "banana\napple\ncherry\n", []string{"%!sort"}, "apple\nbanana\ncherry")
	exCase(t, "filter-range", "3\n1\n2\nx\n", []string{"1,3!sort"}, "1\n2\n3\nx")
	// The "\%" escapes the % so it is not expanded to the current file name
	// (nvi argv_fexp does %/# filename substitution on filter commands).
	exCase(t, "filter-error-output", "package main\n\nnot go\n", []string{"%!sh -c 'printf \"\\%s\\n\" \"1:3: expected declaration, found not\" >&2; exit 2'"}, "1:3: expected declaration, found not")
}

func TestViFilterOperator(t *testing.T) {
	e, _, _ := newTestEngine(t, "c\nb\na\n")
	drive(e, "!G") // filter to end of file: nvi prompts with "!"
	if msg, _ := (view{e.scr}).Message(); msg != "!" {
		t.Fatalf("filter prompt = %q, want !", msg)
	}
	drive(e, "sort\r") // type the command
	if bufText(e) != "a\nb\nc" {
		t.Fatalf("!G sort: got %q", bufText(e))
	}
}

func TestTags(t *testing.T) {
	dir := t.TempDir()
	src := writeTemp(t, dir, "src.txt", "package x\n\nfunc Foo() {}\n\nfunc Bar() {}\n")
	// ctags-style tags file: name<TAB>file<TAB>/pattern/
	tags := "Bar\t" + src + "\t/^func Bar/\nFoo\t" + src + "\t/^func Foo/\n"
	tagsPath := filepath.Join(dir, "tags")
	if err := os.WriteFile(tagsPath, []byte(tags), 0o644); err != nil {
		t.Fatal(err)
	}

	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.OpenArgs([]string{src})
	e.Resize(10, 40)
	e.exExecute("set tags=" + tagsPath)

	if err := e.exExecute("tag Bar"); err != nil {
		t.Fatal(err)
	}
	if e.scr.cursor.Line != 5 {
		t.Fatalf("tag Bar -> line %d, want 5", e.scr.cursor.Line)
	}
	if err := e.exExecute("tag Foo"); err != nil {
		t.Fatal(err)
	}
	if e.scr.cursor.Line != 3 {
		t.Fatalf("tag Foo -> line %d, want 3", e.scr.cursor.Line)
	}
	e.Input(KeyEvent{Rune: 't', Mods: ModCtrl}) // ^T pop -> back to Bar location (line 5)
	if e.scr.cursor.Line != 5 {
		t.Fatalf("^T -> line %d, want 5", e.scr.cursor.Line)
	}
}

// TestTagsCtagsPatterns pins nvi's re_tag_conv handling of real ctags search
// patterns: regex metacharacters in the pattern are literal text (a Go tag
// line is full of them), the user's RE/case options do not apply, and when
// the exact pattern misses, the search retries truncated at the last '('
// (nvi's fallback for a C function whose arguments changed).
func TestTagsCtagsPatterns(t *testing.T) {
	dir := t.TempDir()
	src := writeTemp(t, dir, "src.go",
		"package x\n\n"+
			"func (e *Engine) writeFile(path string) (lines, bytes int64, err error) {\n"+
			"}\n\n"+
			"func Reader(count int) {\n"+
			"}\n")
	// Universal-ctags entries: metacharacter-laden pattern with ;" extension
	// fields, and a pattern whose argument list is stale (fallback case).
	tags := "Reader\t" + src + "\t/^func Reader(old string) {$/;\"\tf\n" +
		"writeFile\t" + src + "\t/^func (e *Engine) writeFile(path string) (lines, bytes int64, err error) {$/;\"\tf\tstruct:engine.Engine\n"
	if err := os.WriteFile(filepath.Join(dir, "tags"), []byte(tags), 0o644); err != nil {
		t.Fatal(err)
	}

	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.OpenArgs([]string{src})
	e.Resize(10, 60)
	e.exExecute("set tags=" + filepath.Join(dir, "tags"))
	e.exExecute("set ignorecase") // must not affect tag searches (nvi SEARCH_TAG)

	if err := e.exExecute("tag writeFile"); err != nil {
		t.Fatal(err)
	}
	if e.scr.cursor.Line != 3 || e.scr.cursor.Col != 0 {
		t.Fatalf("tag writeFile -> (%d,%d), want (3,0)", e.scr.cursor.Line, e.scr.cursor.Col)
	}
	if err := e.exExecute("tag Reader"); err != nil {
		t.Fatal(err)
	}
	if e.scr.cursor.Line != 6 {
		t.Fatalf("tag Reader (stale args, '(' fallback) -> line %d, want 6", e.scr.cursor.Line)
	}
}

func TestExModeQ(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
	drive(e, "Q") // enter ex mode
	if (view{e.scr}).Mode() != ModeExText {
		t.Fatal("Q should enter ex mode")
	}
	// Run a substitute in ex mode.
	drive(e, "%s/o/0/g\r")
	if bufText(e) != "0ne\ntw0\nthree" {
		t.Fatalf("ex-mode substitute: got %q", bufText(e))
	}
	// Print a line; it should appear in the transcript.
	drive(e, "2p\r")
	tr := (view{e.scr}).ExTranscript()
	if len(tr) == 0 || tr[len(tr)-1] != "tw0" {
		t.Fatalf("ex-mode print transcript = %v", tr)
	}
	// Return to vi mode.
	drive(e, "visual\r")
	if (view{e.scr}).Mode() != ModeCommand {
		t.Fatal(":visual should return to vi mode")
	}
}
