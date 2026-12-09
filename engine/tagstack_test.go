package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tagFixture is the exfile fixture of D124/D125: three files and a sorted
// tags file, in a fresh current directory. pp's line number is past the end
// of main.txt.
func tagFixture(t *testing.T) *Engine {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	writeTemp(t, dir, "main.txt", "one\ntwo\nthree\n")
	writeTemp(t, dir, "b.txt", "bee1\nbee2\nbee3\n")
	writeTemp(t, dir, "c.txt", "see1\nsee2\nsee3\n")
	writeTemp(t, dir, "tags", "bar\tb.txt\t2\nbaz\tc.txt\t/^see2$/\nfoo\tmain.txt\t/^two$/\npp\tmain.txt\t99\n")
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.OpenArgs([]string{"main.txt"}); err != nil {
		t.Fatal(err)
	}
	e.Resize(12, 60)
	mustEx(t, e, "set tags=tags")
	return e
}

func mustEx(t *testing.T, e *Engine, cmd string) {
	t.Helper()
	if err := e.exExecute(cmd); err != nil {
		t.Fatalf(":%s: %v", cmd, err)
	}
}

func wantAt(t *testing.T, e *Engine, what, file string, line int64, col int) {
	t.Helper()
	if e.scr.name != file || e.scr.cursor.Line != line || e.scr.cursor.Col != col {
		t.Fatalf("%s: at %s (%d,%d), want %s (%d,%d)", what, e.scr.name,
			e.scr.cursor.Line, e.scr.cursor.Col, file, line, col)
	}
}

// TestTagForceOverridesModified is D124: :tag! and :tagpop! leave a modified
// buffer (nvi ex_tag_nswitch / tag_pop pass the force flag to file_m1), and a
// tag jump that stays in the same file needs no permission at all.
func TestTagForceOverridesModified(t *testing.T) {
	e := tagFixture(t)
	drive(e, "x")
	if err := e.exExecute("ta bar"); err == nil || e.scr.name != "main.txt" {
		t.Fatalf(":ta bar on a modified buffer: err %v, file %s", err, e.scr.name)
	}
	mustEx(t, e, "ta! bar")
	wantAt(t, e, ":ta! bar", "b.txt", 2, 0)
	drive(e, "x")
	if err := e.exExecute("tagp"); err == nil {
		t.Fatal(":tagp on a modified buffer succeeded")
	}
	mustEx(t, e, "tagp!")
	wantAt(t, e, ":tagp!", "main.txt", 1, 0)

	// Same-file target: ^] on a modified buffer.
	dir := t.TempDir()
	t.Chdir(dir)
	writeTemp(t, dir, "c.c", "int x;\nint main() {\n  foo();\n}\nvoid foo() {\n}\n")
	writeTemp(t, dir, "tags", "foo\tc.c\t/^void foo/\nmain\tc.c\t/^int main/\n")
	e = New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.OpenArgs([]string{"c.c"}); err != nil {
		t.Fatal(err)
	}
	e.Resize(12, 60)
	mustEx(t, e, "set tags=tags")
	drive(e, "x/foo\r")
	ctrlKey(e, ']')
	if e.scr.msgKind == MsgError {
		t.Fatalf("^] in the same file: %q", e.scr.msg)
	}
	wantAt(t, e, "^] in the same file", "c.c", 5, 0)
}

// TestTagPopAutowrite is D237: with autowrite, ^T and :tagpop write the
// modified file and pop (nvi file_m1 -> file_aw).
func TestTagPopAutowrite(t *testing.T) {
	for _, pop := range []string{"^T", ":tagpop"} {
		e := tagFixture(t)
		mustEx(t, e, "set autowrite")
		mustEx(t, e, "ta bar")
		drive(e, "x")
		if pop == "^T" {
			ctrlKey(e, 't')
		} else {
			mustEx(t, e, "tagpop")
		}
		wantAt(t, e, pop, "main.txt", 1, 0)
		data, err := os.ReadFile("b.txt")
		if err != nil || string(data) != "bee1\nee2\nbee3\n" {
			t.Fatalf("%s: b.txt on disk %q, %v", pop, data, err)
		}
	}
}

// TestTagPopArguments is the :tagpop part of D125 (nvi ex_tag_pop): a file
// argument pops to the newest saved location whose file name starts with it,
// a number pops to that entry as :display tags numbers them.
func TestTagPopArguments(t *testing.T) {
	setup := func() *Engine {
		e := tagFixture(t)
		mustEx(t, e, "ta bar")
		mustEx(t, e, "ta baz")
		return e
	}
	for _, c := range []struct {
		arg, file string
		line      int64
		depth     int
	}{
		{"b.txt", "b.txt", 2, 1},
		{"b", "b.txt", 2, 1},
		{"main", "main.txt", 1, 0},
		{"1", "b.txt", 2, 1},
		{"2", "b.txt", 2, 1},
		{"3", "main.txt", 1, 0},
		{"0", "c.txt", 2, 2},
	} {
		e := setup()
		mustEx(t, e, "tagp "+c.arg)
		wantAt(t, e, ":tagp "+c.arg, c.file, c.line, 0)
		if len(e.scr.tagStack) != c.depth {
			t.Errorf(":tagp %s: %d entries left, want %d", c.arg, len(e.scr.tagStack), c.depth)
		}
	}
	for arg, want := range map[string]string{
		"zzz":   "No file zzz on the tags stack to return to; use :display t[ags]",
		"c.txt": "No file c.txt on the tags stack to return to; use :display t[ags]",
		"5":     "Less than 5 entries on the tags stack; use :display t[ags]",
		"a b":   "Usage: tagp[op][!] [number | file]",
	} {
		e := setup()
		err := e.exExecute("tagp " + arg)
		if err == nil || err.Error() != want {
			t.Errorf(":tagp %s: %v, want %q", arg, err, want)
		}
		wantAt(t, e, ":tagp "+arg, "c.txt", 2, 0)
	}
}

// TestTagStackKeepsGroups is the rest of D125's stack cases: a pop makes the
// popped-to group current again (so :tagnext reports the end of the group,
// not an empty stack), :Tag pushes onto the new screen's copy of the stack,
// and a bare :tag repeats the last tag.
func TestTagStackKeepsGroups(t *testing.T) {
	e := tagFixture(t)
	mustEx(t, e, "ta bar")
	mustEx(t, e, "ta baz")
	mustEx(t, e, "tagp")
	if err := e.exExecute("tagnext"); err == nil || err.Error() != "Already at the last tag of this group" {
		t.Fatalf(":tagnext after a pop: %v", err)
	}

	e = tagFixture(t)
	parent := e.scr
	mustEx(t, e, "Ta bar")
	if e.scr == parent || len(parent.tagStack) != 0 {
		t.Fatalf(":Ta: parent stack %d entries", len(parent.tagStack))
	}
	wantAt(t, e, ":Ta bar", "b.txt", 2, 0)
	mustEx(t, e, "tagp")
	wantAt(t, e, ":tagp in the :Ta screen", "main.txt", 1, 0)

	e = tagFixture(t)
	if err := e.exExecute("ta"); err == nil || err.Error() != "No previous tag entered" {
		t.Fatalf("bare :ta: %v", err)
	}
	if err := e.exExecute("ta foo bar"); err == nil || err.Error() != "Usage: [Tt]a[g][!] [string]" {
		t.Fatalf(":ta foo bar: %v", err)
	}
	if err := e.exExecute("ta zzz"); err == nil {
		t.Fatal(":ta zzz succeeded")
	}
	if err := e.exExecute("ta"); err == nil || err.Error() != "zzz: tag not found" {
		t.Fatalf("bare :ta after :ta zzz: %v", err)
	}
	mustEx(t, e, "ta bar")
	drive(e, "gg")
	mustEx(t, e, "ta")
	wantAt(t, e, "bare :ta after :ta bar", "b.txt", 2, 0)
}

// TestTagAddresses covers D125's line past the end of the file and the
// cursor column (nvi ctag_search: an error, the cursor stays; a found line
// puts the cursor on its first nonblank).
func TestTagAddresses(t *testing.T) {
	e := tagFixture(t)
	mustEx(t, e, "ta pp")
	if e.scr.msg != "pp: the tag's line number is past the end of the file" {
		t.Fatalf(":ta pp: message %q", e.scr.msg)
	}
	wantAt(t, e, ":ta pp", "main.txt", 1, 0)

	dir := t.TempDir()
	t.Chdir(dir)
	writeTemp(t, dir, "m.txt", "one\n   two\n  three\n")
	writeTemp(t, dir, "tags", "ind\tm.txt\t/^   two$/\nnope\tm.txt\t/^zzz$/\nnum\tm.txt\t3\n")
	e = New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.OpenArgs([]string{"m.txt"}); err != nil {
		t.Fatal(err)
	}
	e.Resize(12, 60)
	mustEx(t, e, "set tags=tags")
	mustEx(t, e, "ta ind")
	wantAt(t, e, ":ta ind", "m.txt", 2, 3)
	mustEx(t, e, "ta num")
	wantAt(t, e, ":ta num", "m.txt", 3, 2)
	mustEx(t, e, "ta nope")
	if e.scr.msg != "nope: search pattern not found" {
		t.Fatalf(":ta nope: message %q", e.scr.msg)
	}
}

// TestTagFileLookup covers D125's tags-file reading (nvi ctag_sfile): a file
// name relative to a tags file in another directory, and the binary search
// that misses entries of an unsorted file.
func TestTagFileLookup(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeTemp(t, dir, "main.txt", "one\ntwo\nthree\n")
	writeTemp(t, dir, "b.txt", "b1\nb2\nb3\n")
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTemp(t, dir, "sub/tags", "foo\t../main.txt\t2\nzap\tb.txt\t3\n")
	writeTemp(t, dir, "unsorted", "foo\tmain.txt\t1\nbar\tb.txt\t2\n")
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.OpenArgs([]string{"b.txt"}); err != nil {
		t.Fatal(err)
	}
	e.Resize(12, 60)
	mustEx(t, e, "set tags=sub/tags")
	mustEx(t, e, "ta foo")
	wantAt(t, e, ":ta foo", "sub/../main.txt", 2, 0)
	mustEx(t, e, "ta zap") // b.txt exists here, so it is used as is
	wantAt(t, e, ":ta zap", "b.txt", 3, 0)

	mustEx(t, e, "set tags=unsorted")
	for _, name := range []string{"bar", "foo"} {
		if err := e.exExecute("ta " + name); err == nil || err.Error() != name+": tag not found" {
			t.Errorf(":ta %s in an unsorted file: %v", name, err)
		}
	}
}

// TestCtagSearchFile pins the port of nvi's binary and linear search.
func TestCtagSearchFile(t *testing.T) {
	data := []byte("!_TAG_FILE_SORTED\t1\t/x/\naa\tf1\t1\nab\tf2\t2\nab\tf3 x\t/a b/\nabc\tf4\t4\nb x 5\n")
	for _, c := range []struct {
		name string
		tl   int
		want string
	}{
		{"ab", 0, "f2:2 f3:x\t/a b/"},
		{"abc", 0, "f4:4"},
		{"b", 0, "x:5"},
		{"a", 0, ""},
		{"ab", 2, "f2:2 f3:x\t/a b/ f4:4"}, // the name is cut to taglength first
		{"zz", 0, ""},
	} {
		var got []string
		for _, m := range ctagSearchFile(data, c.name, c.tl) {
			got = append(got, m[0]+":"+m[1])
		}
		if g := strings.Join(got, " "); g != c.want {
			t.Errorf("%s (tl %d): %q, want %q", c.name, c.tl, g, c.want)
		}
	}
}

// TestBareAddressPastEOF is D173: a bare address past the end of the file is
// an error, in vi (":99") and as the -c command; the cursor does not move.
func TestBareAddressPastEOF(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\nb\nc\n")
	err := e.exExecute("99")
	if err == nil || err.Error() != "Illegal address: only 3 lines in the file" {
		t.Fatalf(":99: %v", err)
	}
	if e.scr.cursor.Line != 1 {
		t.Fatalf(":99 moved the cursor to line %d", e.scr.cursor.Line)
	}
	if e.RunStartupCmd("99", false) {
		t.Fatal("-c 99 succeeded")
	}
	if out := e.TakeStartupOutput(); len(out) != 1 || out[0] != "-c option, 1: Illegal address: only 3 lines in the file" {
		t.Fatalf("-c 99 output %q", out)
	}
	mustEx(t, e, "2")
	if e.scr.cursor.Line != 2 {
		t.Fatalf(":2 -> line %d", e.scr.cursor.Line)
	}
}

// TestCtrlBracketKeyword is the ^] part of D189: ^] takes the keyword as ^A
// does (nvi vi/vi.c v_curword: skip blanks and move the cursor to the
// keyword, then its first character, whatever it is, and the word characters
// after it, from the cursor on), and off a keyword it only rings the bell
// (M_BERR; the message only with verbose). Positions are nvi's.
func TestCtrlBracketKeyword(t *testing.T) {
	cases := []struct {
		keys, file string
		line       int64
		col        int
		msg        string
		bell       bool
	}{
		{"2l\x1d", "t1.txt", 1, 0, "", false},   // on '-' of "-foo"
		{"l\x1d", "t1.txt", 1, 0, "", false},    // blank before "-foo"
		{"3l\x1d", "t1.txt", 3, 0, "", false},   // on 'f' of "-foo": "foo"
		{"4G3l\x1d", "t1.txt", 2, 0, "", false}, // on 'b' of "foobar": "bar"
		{"5G\x1d", "t1.txt", 1, 0, "", false},   // leading blanks, then "-foo"
		{"6G0\x1d", "main.txt", 6, 2, "qq: tag not found", false},
		{"2G\x1d", "main.txt", 2, 1, "", true},
		{"3G\x1d", "main.txt", 3, 0, "", true},
		{":set verbose\r3G\x1d", "main.txt", 3, 0, "Cursor not in a word", false},
	}
	for _, c := range cases {
		dir := t.TempDir()
		t.Chdir(dir)
		writeTemp(t, dir, "main.txt", "x -foo y\n  \n\nfoobar baz\n  -foo\n  qq\n")
		writeTemp(t, dir, "t1.txt", "one\ntwo\nthree\nfour\n")
		writeTemp(t, dir, "tags", "-foo\tt1.txt\t1\nbar\tt1.txt\t2\nfoo\tt1.txt\t3\nfoobar\tt1.txt\t4\n")
		fe := &captureFrontend{}
		e := New(fe, Options{})
		cleanupEngine(t, e)
		if err := e.OpenArgs([]string{"main.txt"}); err != nil {
			t.Fatal(err)
		}
		e.Resize(12, 60)
		mustEx(t, e, "set tags=tags")
		driveTerm(e, c.keys)
		s := e.scr
		if s.name != c.file || s.cursor.Line != c.line || s.cursor.Col != c.col {
			t.Errorf("%q: at %s (%d,%d), want %s (%d,%d)", c.keys, s.name,
				s.cursor.Line, s.cursor.Col, c.file, c.line, c.col)
		}
		if c.msg != "" && s.msg != c.msg || c.msg == "" && s.msgKind == MsgError && s.msg != "" {
			t.Errorf("%q: message %q, want %q", c.keys, s.msg, c.msg)
		}
		if (fe.bells > 0) != c.bell {
			t.Errorf("%q: %d bells, want bell %v", c.keys, fe.bells, c.bell)
		}
	}
}
