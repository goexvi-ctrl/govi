package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tempEngine is an engine started with no file, its text "one" typed in, and
// the directory its temporary files go to.
func tempEngine(t *testing.T) (*Engine, string) {
	t.Helper()
	e := argFixture(t)
	dir := t.TempDir()
	if err := e.exExecute("set directory=" + dir); err != nil {
		t.Fatal(err)
	}
	tmp, err := e.MakeTempFile()
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Open(tmp); err != nil {
		t.Fatal(err)
	}
	e.SetTemporary()
	drive(e, "ione\x1b")
	return e, dir
}

func tempFiles(t *testing.T, dir string) int {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "vi.*"))
	if err != nil {
		t.Fatal(err)
	}
	return len(names)
}

// D615: :E and :vsplit with no name, from a buffer with no file name, open a
// new empty buffer on a temporary file of its own.
func TestSplitTemporaryBuffer(t *testing.T) {
	for _, cmd := range []string{"E", "vsplit", "Vi"} {
		t.Run(cmd, func(t *testing.T) {
			e, dir := tempEngine(t)
			first := e.scr
			drive(e, ":"+cmd+"\r")
			s := e.scr
			if len(e.screens) != 2 || s == first || s.exf == first.exf || s.name == first.name {
				t.Fatalf("%d screens, names %q and %q", len(e.screens), first.name, s.name)
			}
			if s.store.Lines() != 0 || !s.tempFile || !strings.HasSuffix(s.msg, ": new file: line 1") || len(e.msgQueue) != 0 {
				t.Fatalf("%d lines, temporary %v, message %q, %v", s.store.Lines(), s.tempFile, s.msg, e.msgQueue)
			}
			if n := tempFiles(t, dir); n != 2 {
				t.Errorf("%d temporary files, want 2", n)
			}
			// The two are written apart, and each is guarded.
			drive(e, "itwo\x1b:w\r:q\r")
			if len(e.screens) != 2 || !strings.Contains(d554Tail(e), "File is a temporary") {
				t.Fatalf(":q after :w: %d screens, %q", len(e.screens), d554Tail(e))
			}
			if string(first.lineRunes(1)) != "one" || bufLine(e, 1) != "two" {
				t.Errorf("texts %q and %q", string(first.lineRunes(1)), bufLine(e, 1))
			}
			drive(e, " :q!\r")
			if len(e.screens) != 1 || e.scr != first || e.ShouldQuit() {
				t.Fatalf(":q!: %d screens", len(e.screens))
			}
			if n := tempFiles(t, dir); n != 1 {
				t.Errorf("%d temporary files after :q!, want the first one", n)
			}
		})
	}
}

// D615: the engine removes its temporary files when the buffer is left for
// another file, and when it closes.
func TestSplitTemporaryFilesRemoved(t *testing.T) {
	e, dir := tempEngine(t)
	drive(e, ":E\r:E\r")
	if n := tempFiles(t, dir); len(e.screens) != 3 || n != 3 {
		t.Fatalf("%d screens, %d temporary files", len(e.screens), n)
	}
	drive(e, ":e a.txt\r")
	if n := tempFiles(t, dir); e.scr.name != "a.txt" || n != 2 {
		t.Errorf("in %s, %d temporary files, want 2", e.scr.name, n)
	}
	e.Close()
	if n := tempFiles(t, dir); n != 1 {
		t.Errorf("%d temporary files after Close, want the host's one", n)
	}
}

// ":E %" shares the buffer (nvi file_init: the file is open), so one of the two
// screens closes without a warning, and :e! leaves it a temporary buffer.
func TestShareTemporaryBuffer(t *testing.T) {
	e, _ := tempEngine(t)
	first := e.scr
	drive(e, ":w\r:E %\r")
	if len(e.screens) != 2 || e.scr.exf != first.exf {
		t.Fatalf(":E %%: %d screens, shared %v", len(e.screens), e.scr.exf == first.exf)
	}
	drive(e, "x:w\r:q\r")
	if len(e.screens) != 1 || e.ShouldQuit() || bufLine(e, 1) != "ne" {
		t.Fatalf(":q: %d screens, %q", len(e.screens), d554Tail(e))
	}
	drive(e, "x:e!\r")
	if bufLine(e, 1) != "ne" || !e.scr.tempFile {
		t.Fatalf(":e!: %q, temporary %v", bufLine(e, 1), e.scr.tempFile)
	}
	drive(e, ":q\r")
	if e.ShouldQuit() {
		t.Error(":q after :e! quit without a warning")
	}
}

// With no directory for the temporary file there is no new screen.
func TestSplitTemporaryNoDirectory(t *testing.T) {
	e, dir := tempEngine(t)
	os.RemoveAll(dir)
	drive(e, ":E\r")
	if len(e.screens) != 1 || !strings.Contains(e.scr.msg, "Unable to create temporary file") {
		t.Errorf("%d screens, %q", len(e.screens), e.scr.msg)
	}
}

// The text of a written temporary buffer travels in the :gui session: its file
// is removed when the terminal session ends.
func TestSessionTemporaryText(t *testing.T) {
	e, _ := tempEngine(t)
	drive(e, ":w\r")
	b := e.Session().Buffers[0]
	if !b.Temporary || b.Modified || !b.HasText || strings.Join(b.Lines, "|") != "one" {
		t.Errorf("temporary %v, modified %v, text %v %q", b.Temporary, b.Modified, b.HasText, b.Lines)
	}
}
