package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pathEngine is an engine in a directory of its own with files in the
// directories dd, ee and z and a tags file for ee/t.c, and the path option set
// to path.
func pathEngine(t *testing.T, path string) *Engine {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{"cur.txt", "dd/g.txt", "ee/g.txt", "ee/h.txt", "ee/sub/s.txt", "z/one.txt"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTemp(t, dir, f, f+"\n")
	}
	writeTemp(t, dir, "ee/t.c", "x\nint foo\nint bar\n")
	writeTemp(t, dir, "tags", "bar\tt.c\t/^int bar/\nfoo\tt.c\t/^int foo/\n")
	e, _, _ := newTestEngine(t, "")
	e.Resize(23, 80)
	e.SetCwd(dir)
	if err := e.exExecute("set path=" + path); err != nil {
		t.Fatal(err)
	}
	return e
}

// D241: a file to edit is looked for in the directories of path (nvi
// common/exf.c file_spath), and goes by the name it was found as.
func TestPathOption(t *testing.T) {
	for _, tc := range []struct{ path, cmd, name string }{
		{"dd:ee", "e g.txt", "dd/g.txt"},
		{"ee:dd", "e g.txt", "ee/g.txt"},
		{"xx::ee:", "e g.txt", "ee/g.txt"},
		{"dd:ee", "e h.txt", "ee/h.txt"},
		{"dd:ee", "e sub/s.txt", "ee/sub/s.txt"},
		{"dd:ee", "e cur.txt", "cur.txt"}, // here first
		{"./ee", "e h.txt", "./ee/h.txt"},
		{"z", "e one.txt", "z/one.txt"}, // nvi passes over a one-letter name
		{"dd:ee", "e ./h.txt", "./h.txt"},
		{"dd:ee", "e new.txt", "new.txt"},
		{"", "e h.txt", "h.txt"},
		{"dd:ee", "n h.txt", "ee/h.txt"},
		{"dd:ee", "E h.txt", "ee/h.txt"},
		{"dd:ee", "vs h.txt", "ee/h.txt"},
		{"dd:ee", "N h.txt", "ee/h.txt"},
		{"dd:ee", "ta foo", "ee/t.c"},
	} {
		e := pathEngine(t, tc.path)
		if err := e.exExecute(tc.cmd); err != nil {
			t.Errorf("path=%s :%s: %v", tc.path, tc.cmd, err)
			continue
		}
		if e.scr.name != tc.name {
			t.Errorf("path=%s :%s edits %q, want %q", tc.path, tc.cmd, e.scr.name, tc.name)
		}
		want := filepath.Base(tc.name)
		if !strings.HasSuffix(string(e.scr.lineView(1)), want) && want != "t.c" && e.fileExists(tc.name) {
			t.Errorf("path=%s :%s: text %q", tc.path, tc.cmd, string(e.scr.lineView(1)))
		}
	}
}

// The argument list keeps the names as they were given.
func TestPathOptionArgs(t *testing.T) {
	e := pathEngine(t, "dd:ee")
	if err := e.OpenArgs([]string{"g.txt", "h.txt", "new.txt"}); err != nil {
		t.Fatal(err)
	}
	names := []string{e.scr.name}
	for _, c := range []string{"n", "n", "prev", "rew"} {
		if err := e.exExecute(c); err != nil {
			t.Fatal(err)
		}
		names = append(names, e.scr.name)
	}
	if got := strings.Join(names, " "); got != "dd/g.txt ee/h.txt new.txt ee/h.txt dd/g.txt" {
		t.Errorf("files: %s", got)
	}
	if got := strings.Join(e.scr.argv, " "); got != "g.txt h.txt new.txt" {
		t.Errorf("argument list: %s", got)
	}
}

// :r and :w take a name as it is.
func TestPathOptionNotForReadWrite(t *testing.T) {
	e := pathEngine(t, "dd:ee")
	if err := e.exExecute("r h.txt"); err == nil {
		t.Error(":r h.txt read a file from path")
	}
	if err := e.exExecute("w h.txt"); err != nil {
		t.Fatal(err)
	}
	fileIs(t, e.resolvePath("ee/h.txt"), "ee/h.txt\n")
	if !e.fileExists("h.txt") {
		t.Error(":w h.txt did not write here")
	}
}

// A tag in the file being edited, found through path, is no switch of files:
// it needs no written buffer.
func TestPathOptionSameTagFile(t *testing.T) {
	e := pathEngine(t, "ee")
	if err := e.exExecute("ta foo"); err != nil {
		t.Fatal(err)
	}
	keys(e, "ggx")
	if err := e.exExecute("ta bar"); err != nil {
		t.Fatalf(":ta bar in the modified file: %v", err)
	}
	if e.scr.cursor.Line != 3 || !e.scr.modified {
		t.Errorf("line %d, modified %v", e.scr.cursor.Line, e.scr.modified)
	}
}
