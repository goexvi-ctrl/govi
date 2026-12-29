package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// spaceDir is a directory with an engine in it, for names with blanks.
func spaceDir(t *testing.T) (*Engine, string) {
	t.Helper()
	dir := t.TempDir()
	for _, n := range []string{"a b.txt", "a b2.txt", "one", "My Files/in side.c", "My Files/two.c", "tab\there"} {
		p := filepath.Join(dir, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(n+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", dir)
	e, _, _ := newTestEngine(t, "x\n")
	e.SetCwd(dir)
	return e, dir
}

// A backslash quotes a blank in a file name (D607), alone and with the names
// the shell expands.
func TestFileArgBackslashBlank(t *testing.T) {
	e, dir := spaceDir(t)
	const lit = "\x16"
	run := func(t *testing.T) {
		for _, c := range []struct {
			in   string
			want []string
		}{
			{`a\ b.txt`, []string{"a b.txt"}},
			{`a\ b.txt one`, []string{"a b.txt", "one"}},
			{"tab\\\there", []string{"tab\there"}},
			{`new\ \ file`, []string{"new  file"}},
			{`~/a\ b.txt`, []string{dir + "/a b.txt"}},
			{`a\ b*.txt one`, []string{"a b.txt", "a b2.txt", "one"}},
			{`a\ b*`, []string{"a b.txt", "a b2.txt"}},
			{`My\ Files/*.c`, []string{"My Files/in side.c", "My Files/two.c"}},
			{`a\ ` + lit + " b", []string{"a  b"}},
			{`a\ ` + lit + " b*.no", []string{"a  b*.no"}},
			// As before: the shell takes one backslash, and the blank splits.
			{`a\\ b`, []string{`a\`, "b"}},
			{`"a b"`, []string{"a", "b"}},
			{"a" + lit + " b", []string{"a b"}},
		} {
			got, err := e.expandFileArgs(c.in)
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Errorf("%q = %q, %v; want %q", c.in, got, err, c.want)
			}
		}
	}
	for _, sh := range []string{"/bin/sh", "/bin/zsh", "/bin/csh"} {
		if _, err := os.Stat(sh); err != nil {
			continue
		}
		if err := e.exExecute("set shell=" + sh); err != nil {
			t.Fatal(err)
		}
		if sh == "/bin/sh" {
			t.Run(sh, run)
			continue
		}
		t.Run(sh, func(t *testing.T) { // an unmatched pattern is an error there
			got, err := e.expandFileArgs(`~/a\ b?.txt one`)
			if want := []string{dir + "/a b2.txt", "one"}; err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%q, %v; want %q", got, err, want)
			}
		})
	}
	// No shell is needed for the backslash alone.
	for _, set := range []string{"set shell=", "set shell=/bin/sh shellmeta=", "set secure"} {
		if err := e.exExecute(set); err != nil {
			t.Fatal(err)
		}
		if got, err := e.expandFileArgs(`a\ b.txt`); err != nil || !reflect.DeepEqual(got, []string{"a b.txt"}) {
			t.Errorf("%s: %q, %v", set, got, err)
		}
	}
}

func TestFileArgBackslashBlankCommands(t *testing.T) {
	e, dir := spaceDir(t)
	keys(e, ":e a\\ b.txt\r")
	if got := bufLine(e, 1); got != "a b.txt" {
		t.Fatalf(":e: line %q, message %q", got, e.scr.msg)
	}
	keys(e, ":r My\\ Files/two.c\r:w new\\ one\r")
	if b, err := os.ReadFile(filepath.Join(dir, "new one")); err != nil || string(b) != "a b.txt\nMy Files/two.c\n" {
		t.Errorf(":r and :w: %q, %v", b, err)
	}
	keys(e, ":cd My\\ Files\r")
	if filepath.Base(e.cwd) != "My Files" {
		t.Errorf(":cd: %q, message %q", e.cwd, e.scr.msg)
	}
}

// Completion puts the backslash in, and completes a word that has one.
func TestCompleteBlankName(t *testing.T) {
	e, _ := spaceDir(t)
	tab := func() { e.Input(KeyEvent{Key: KeyTab}) }
	for _, c := range []struct{ typed, want string }{
		{"e a", `e a\ b`},
		{`e a\ b.`, `e a\ b.txt`},
		{"e a\x16\x16 b.", `e a\ b.txt`},
		{"e My", `e My\ Files/`},
		{`e My\ Files/i`, `e My\ Files/in\ side.c`},
		{`n one a\ b.`, `n one a\ b.txt`},
		{"!cat a", `!cat a\ b`},
		{"e a b", "e a b"}, // two words: nothing starts with b
	} {
		keys(e, ":"+c.typed)
		tab()
		if got := string(e.scr.colon); got != c.want {
			t.Errorf("%q<Tab> = %q, want %q", c.typed, got, c.want)
		}
		keys(e, "\x1b\x1b")
	}
	keys(e, ":e My")
	tab() // the directory is listed after its name
	keys(e, "i")
	tab()
	keys(e, "\r")
	if got := strings.TrimSpace(bufLine(e, 1)); got != "My Files/in side.c" {
		t.Errorf("completed :e: line %q, message %q", got, e.scr.msg)
	}
}
