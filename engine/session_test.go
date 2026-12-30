package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// newSessionEngine opens content as a file in an isolated temp dir, with recdir
// pointed somewhere throwaway so a modified buffer never touches the real
// recovery directory.
func newSessionEngine(t *testing.T, content string) (*Engine, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.Resize(10, 40)
	e.exExecute("set recdir=" + t.TempDir())
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	return e, path
}

// receive applies session buffer i to a fresh engine that has opened path the
// way a GUI host would, and returns it.
func receive(t *testing.T, s *Session, i int, path string) *Engine {
	t.Helper()
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.Resize(10, 40)
	e.exExecute("set recdir=" + t.TempDir())
	if path != "" {
		if err := e.Open(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.ApplySession(s, i); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestSessionCarriesUnwrittenChanges(t *testing.T) {
	e, path := newSessionEngine(t, "alpha\nbeta\ngamma\n")
	drive(e, "jcwBETA\x1b")
	if !e.scr.modified {
		t.Fatal("buffer not modified")
	}

	got := receive(t, e.Session(), 0, path)
	if want := "alpha\nBETA\ngamma"; bufText(got) != want {
		t.Fatalf("buffer = %q, want %q", bufText(got), want)
	}
	if !got.scr.modified {
		t.Error("restored buffer should still be modified")
	}
	// The whole point: the file on disk was never written.
	onDisk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(onDisk) != "alpha\nbeta\ngamma\n" {
		t.Errorf("file on disk = %q, want it untouched", onDisk)
	}
}

func TestSessionCarriesUndoHistory(t *testing.T) {
	e, path := newSessionEngine(t, "alpha\nbeta\ngamma\n")
	drive(e, "dd")   // delete alpha
	drive(e, "xx")   // beta -> ta, as two separate changes
	e.releaseLocks() // as :gui does before the handoff
	got := receive(t, e.Session(), 0, path)
	if want := "ta\ngamma"; bufText(got) != want {
		t.Fatalf("buffer = %q, want %q", bufText(got), want)
	}
	// u undoes a change made before the handoff, and a second u redoes it
	// (vi's undo toggle), so both stacks came across.
	drive(got, "u")
	if want := "eta\ngamma"; bufText(got) != want {
		t.Fatalf("after undo = %q, want %q", bufText(got), want)
	}
	drive(got, "u")
	if want := "ta\ngamma"; bufText(got) != want {
		t.Fatalf("after redo = %q, want %q", bufText(got), want)
	}
	// u then . walks the rest of the way back, to the file as it was opened.
	drive(got, "u..")
	if want := "alpha\nbeta\ngamma"; bufText(got) != want {
		t.Fatalf("after undoing every change = %q, want %q", bufText(got), want)
	}
}

func TestSessionCarriesCursorMarksAndRegisters(t *testing.T) {
	e, path := newSessionEngine(t, "alpha\nbeta\ngamma\n")
	drive(e, "jmaj")  // mark 'a on line 2, cursor to line 3
	drive(e, "\"byy") // yank line 3 into register b
	drive(e, "k")     // cursor back to line 2
	e.exExecute("set cedit=\x05")
	e.ceditLog("set number")

	s := e.Session()
	e.releaseLocks() // as :gui does before the handoff
	got := receive(t, s, 0, path)

	if got.scr.cursor.Line != 2 {
		t.Errorf("cursor line = %d, want 2", got.scr.cursor.Line)
	}
	if mk, ok := got.scr.marks.Get('a'); !ok || mk.Line != 2 {
		t.Errorf("mark 'a = %+v, %v; want line 2", mk, ok)
	}
	drive(got, "\"bp")
	if want := "alpha\nbeta\ngamma\ngamma"; bufText(got) != want {
		t.Fatalf("put of register b gave %q, want %q", bufText(got), want)
	}
	if len(s.ColonHistory) != 1 || s.ColonHistory[0] != ":set number" {
		t.Errorf("colon history = %q", s.ColonHistory)
	}
	if got.colonHist.store == nil || got.colonHist.store.Lines() != 1 {
		t.Fatalf("colon history not restored")
	}
	if line, _ := got.colonHist.store.Get(1); string(line) != ":set number" {
		t.Errorf("restored history line = %q", string(line))
	}
}

func TestSessionCarriesSearchAndFileList(t *testing.T) {
	dir := t.TempDir()
	var files []string
	for _, name := range []string{"one.txt", "two.txt"} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(name+"\ngamma\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, p)
	}
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.Resize(10, 40)
	e.exExecute("set recdir=" + t.TempDir())
	if err := e.OpenArgs(files); err != nil {
		t.Fatal(err)
	}
	drive(e, "/gamma\r")

	s := e.Session()
	if len(s.Buffers) != 1 {
		t.Fatalf("%d buffers, want 1", len(s.Buffers))
	}
	if b := s.Buffers[0]; b.LastPattern != "gamma" || len(b.Argv) != 2 || b.ArgIdx != 0 {
		t.Fatalf("buffer state = %+v", b)
	}
	got := receive(t, s, 0, files[0])
	got.exExecute("next")
	if got.scr.name != files[1] {
		t.Errorf(":next went to %q, want %q", got.scr.name, files[1])
	}
}

func TestSessionUnmodifiedBufferOmitsText(t *testing.T) {
	e, _ := newSessionEngine(t, "alpha\nbeta\n")
	b := e.Session().Buffers[0]
	if b.Modified {
		t.Fatal("buffer should be unmodified")
	}
	if b.Lines != nil {
		t.Errorf("unmodified buffer carried %d lines; the host reads them from disk", len(b.Lines))
	}
	if b.Path == "" {
		t.Error("buffer carries no path for the host to open")
	}
}

func TestSessionSplitsAndBackgroundBuffers(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "other.txt")
	if err := os.WriteFile(other, []byte("other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, _ := newSessionEngine(t, "alpha\n")
	e.exExecute("Edit " + other) // capitalized: open in a new split screen

	s := e.Session()
	if len(s.Buffers) != 2 {
		t.Fatalf("%d buffers, want 2 (one per split screen)", len(s.Buffers))
	}
	if s.Buffers[s.Active].Path != e.canonicalPath(e.scr.name) {
		t.Errorf("active buffer = %d (%q), want the focused screen %q",
			s.Active, s.Buffers[s.Active].Path, e.scr.name)
	}
	e.exExecute("bg")
	s = e.Session()
	var bg int
	for _, b := range s.Buffers {
		if b.Background {
			bg++
		}
	}
	if bg != 1 {
		t.Errorf("%d backgrounded buffers, want 1", bg)
	}
}

func TestSessionFileRoundTrip(t *testing.T) {
	e, path := newSessionEngine(t, "alpha\nbeta\n")
	drive(e, "x")
	file := filepath.Join(t.TempDir(), "session.json")
	if err := e.WriteSession(file); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Errorf("session file mode = %o, want 600 (it holds unsaved text)", perm)
	}
	s, err := ReadSession(file)
	if err != nil {
		t.Fatal(err)
	}
	got := receive(t, s, 0, path)
	if want := "lpha\nbeta"; bufText(got) != want {
		t.Fatalf("buffer = %q, want %q", bufText(got), want)
	}
}

func TestReadSessionRejectsJunk(t *testing.T) {
	file := filepath.Join(t.TempDir(), "junk")
	if err := os.WriteFile(file, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSession(file); err == nil {
		t.Error("ReadSession accepted a non-session file")
	}
	bad := filepath.Join(t.TempDir(), "v99.json")
	if err := os.WriteFile(bad, []byte(`{"version":99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSession(bad); err == nil {
		t.Error("ReadSession accepted an unknown version")
	}
}

func TestApplySessionIndexOutOfRange(t *testing.T) {
	e, _ := newSessionEngine(t, "alpha\n")
	if err := e.ApplySession(e.Session(), 3); err == nil {
		t.Error("ApplySession accepted an out-of-range buffer index")
	}
}

// A session handed to a host that has not shown its screen yet keeps the part
// of the file that was on the screen.
func TestSessionKeepsTopBeforeFirstScreen(t *testing.T) {
	path := writeTemp(t, t.TempDir(), "f", countedText("line ", 100))
	for _, edit := range []string{"", "x"} {
		e := optionEngine(t, path)
		e.Resize(20, 80)
		drive(e, "50Gz\r5j"+edit)
		s := e.Session()
		e.releaseLocks() // as :gui does before the handoff
		got := New(&captureFrontend{}, Options{})
		cleanupEngine(t, got)
		ex(t, got, "set recdir="+t.TempDir())
		if err := got.Open(path); err != nil {
			t.Fatal(err)
		}
		if err := got.ApplySession(s, 0); err != nil {
			t.Fatal(err)
		}
		got.Resize(20, 80)
		if got.scr.top != 50 || got.scr.cursor.Line != 55 {
			t.Errorf("%q: top %d, line %d; want 50, 55", edit, got.scr.top, got.scr.cursor.Line)
		}
		got.releaseLocks()
	}
}
