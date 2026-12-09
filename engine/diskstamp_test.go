package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"govi/engine/buffer"
)

// snapText is a file of n numbered lines, and its lines.
func snapText(n int) (string, []string) {
	var b strings.Builder
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %06d of the file as it was opened", i+1)
		b.WriteString(lines[i])
		b.WriteByte('\n')
	}
	return b.String(), lines
}

// rewriteInPlace replaces path's contents through the same inode (O_TRUNC),
// as a shell redirection does, and moves its modification time on, so the
// change is seen even on a filesystem with a coarse clock.
func rewriteInPlace(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(5 * time.Second)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
}

// bufferIs fails the test unless the buffer holds exactly want.
func bufferIs(t *testing.T, e *Engine, want []string) {
	t.Helper()
	if n := e.scr.store.Lines(); n != int64(len(want)) {
		t.Fatalf("buffer has %d lines, want %d", n, len(want))
	}
	for i, w := range want {
		if got := string(e.scr.lineRunes(int64(i + 1))); got != w {
			t.Fatalf("buffer line %d = %q, want %q", i+1, got, w)
		}
	}
}

func fileIs(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("file has %d bytes (%.40q...), want %d (%.40q...)", len(got), got, len(want), want)
	}
}

// D431: another program rewriting the open file in place (printf short >
// f.txt) does not change the buffer: every line is as it was read, before
// and after an edit, and a forced write saves the buffer, not the damage.
func TestD431RewriteUnderBuffer(t *testing.T) {
	text, lines := snapText(3000)
	e, _, path := newTestEngine(t, text)
	rewriteInPlace(t, path, "short\n")
	bufferIs(t, e, lines)
	keys(e, "2500Gx")
	lines[2499] = lines[2499][1:]
	bufferIs(t, e, lines)
	// The unforced write is refused (D432); the forced one writes the buffer.
	if err := e.exExecute("w"); err == nil {
		t.Fatal(":w over the rewritten file succeeded")
	}
	fileIs(t, path, "short\n")
	if err := e.exExecute("w!"); err != nil {
		t.Fatal(err)
	}
	fileIs(t, path, strings.Join(lines, "\n")+"\n")
}

// inPlaceDir makes a file in a directory that refuses new files, as an iOS
// security-scoped document directory does, so a write falls back to
// rewriting the file in place (SetInPlaceWriteFallback, set on iOS only).
func inPlaceDir(t *testing.T, text string) (e *Engine, path string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	dir := t.TempDir()
	path = filepath.Join(dir, "doc.txt")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	e = New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	e.Resize(10, 40)
	e.SetInPlaceWriteFallback(true)
	return e, path
}

// D431 (iOS): govi's own in-place write of part of the file leaves the
// buffer intact, so the next write of the whole buffer puts it all back.
func TestD431InPlacePartialWrite(t *testing.T) {
	text, lines := snapText(3000)
	e, path := inPlaceDir(t, text)
	if err := e.exExecute("1,5w!"); err != nil {
		t.Fatal(err)
	}
	fileIs(t, path, strings.Join(lines[:5], "\n")+"\n")
	bufferIs(t, e, lines)
	// The partial write was of the file's own name, so its new status is
	// known: an unforced write is not refused.
	if err := e.exExecute("w"); err != nil {
		t.Fatal(err)
	}
	fileIs(t, path, text)
}

// D431 (iOS): :1d then :w on a large file rewrites it in place shorter; the
// buffer does not shift, and a second write saves the same text.
func TestD431InPlaceDeleteThenWrite(t *testing.T) {
	n := 500_000 // more than the decoded-line cache holds
	if testing.Short() {
		n = 30_000
	}
	text, lines := snapText(n)
	e, path := inPlaceDir(t, text)
	if err := e.exExecute("1d"); err != nil {
		t.Fatal(err)
	}
	lines = lines[1:]
	want := strings.Join(lines, "\n") + "\n"
	if err := e.exExecute("w"); err != nil {
		t.Fatal(err)
	}
	fileIs(t, path, want)
	bufferIs(t, e, lines)
	if err := e.exExecute("w"); err != nil {
		t.Fatal(err)
	}
	fileIs(t, path, want)
}

const newerMsg = ": file modified more recently than this copy"

// D432: an unforced :w of the file's own name is refused when the file
// changed on disk since it was read (nvi common/exf.c file_write), with
// "; use ! to override" where a ! form exists; :w! writes.
func TestD432WriteRefusedWhenFileNewer(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\n")
	keys(e, "x")
	rewriteInPlace(t, path, "theirs\n")
	for _, cmd := range []string{"w", "w " + path, "w %", "wq", "x"} {
		err := e.exExecute(cmd)
		if want := path + newerMsg + "; use ! to override"; err == nil || err.Error() != want {
			t.Fatalf(":%s = %v, want %q", cmd, err, want)
		}
		if e.quit {
			t.Fatalf(":%s quit", cmd)
		}
	}
	fileIs(t, path, "theirs\n")
	if !e.scr.modified {
		t.Fatal("a refused write cleared the modified flag")
	}
	// Appending, and writing another file, are not tested.
	other := filepath.Join(filepath.Dir(path), "other.txt")
	if err := e.exExecute("w " + other); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("w >> %"); err != nil {
		t.Fatal(err)
	}
	fileIs(t, path, "theirs\nne\ntwo\n")
	// :w >> % wrote the file's own name: its status is current again, and
	// an unforced write goes through.
	if err := e.exExecute("w"); err != nil {
		t.Fatalf(":w after the append: %v", err)
	}
	fileIs(t, path, "ne\ntwo\n")

	// After govi's own write the file is not "newer": :w again works.
	if err := e.exExecute("w"); err != nil {
		t.Fatal(err)
	}
	// :w! writes over a newer file.
	rewriteInPlace(t, path, "theirs\n")
	if err := e.exExecute("w!"); err != nil {
		t.Fatal(err)
	}
	fileIs(t, path, "ne\ntwo\n")
}

// D432: a partial write of the file's own name that passes the "Partial
// file" test (writeany) meets the same refusal; a forced one does not.
func TestD432PartialWriteRefusedWhenFileNewer(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\n")
	e.exExecute("set writeany")
	rewriteInPlace(t, path, "theirs\n")
	if err := e.exExecute("1w"); err == nil || err.Error() != path+newerMsg+"; use ! to override" {
		t.Fatalf(":1w = %v", err)
	}
	if err := e.exExecute("1w!"); err != nil {
		t.Fatal(err)
	}
	fileIs(t, path, "one\n")
}

// D432: ZZ and the autowrite of :stop have no ! form, so the refusal has no
// "; use ! to override" (nvi v_zexit, ex_stop: no FS_POSSIBLE); the
// autowrite of :n does (file_m1).
func TestD432NoBangForms(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\n")
	keys(e, "x")
	rewriteInPlace(t, path, "theirs\n")
	keys(e, "ZZ")
	if want := path + newerMsg; e.scr.msg != want || e.quit {
		t.Fatalf("ZZ: msg %q quit %v, want %q", e.scr.msg, e.quit, want)
	}
	e.exExecute("set autowrite")
	if err := e.exExecute("stop"); err == nil || err.Error() != path+newerMsg {
		t.Fatalf(":stop = %v", err)
	}
	fileIs(t, path, "theirs\n")
}

// D432: the autowrite of :n, and the write of :wn, are refused with the hint
// and the next file is not edited.
func TestD432AutowriteAndWn(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	os.WriteFile(a, []byte("a1\na2\n"), 0o644)
	os.WriteFile(b, []byte("b1\n"), 0o644)
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.Resize(10, 60)
	if err := e.OpenArgs([]string{a, b}); err != nil {
		t.Fatal(err)
	}
	keys(e, "x")
	rewriteInPlace(t, a, "theirs\n")
	want := a + newerMsg + "; use ! to override"
	if err := e.exExecute("wn"); err == nil || err.Error() != want {
		t.Fatalf(":wn = %v, want %q", err, want)
	}
	e.exExecute("set autowrite")
	if err := e.exExecute("n"); err == nil || err.Error() != want {
		t.Fatalf(":n with autowrite = %v, want %q", err, want)
	}
	if e.scr.name != a {
		t.Fatalf("now editing %q, want %q", e.scr.name, a)
	}
	fileIs(t, a, "theirs\n")
	if err := e.exExecute("wn!"); err != nil {
		t.Fatal(err)
	}
	fileIs(t, a, "1\na2\n")
	if e.scr.name != b {
		t.Fatalf("after :wn! editing %q, want %q", e.scr.name, b)
	}
}

// D432: the device and inode are part of the test: a file replaced by
// another (a rename over it, as most editors save) is newer even when its
// modification time is the same. A file removed since is simply written; a
// file that did not exist when the edit began and was created since is
// newer (nvi stamps a new file with the time it was opened).
func TestD432ReplacedRemovedCreated(t *testing.T) {
	e, _, path := newTestEngine(t, "one\n")
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	repl := path + ".new"
	os.WriteFile(repl, []byte("theirs\n"), 0o644)
	os.Chtimes(repl, fi.ModTime(), fi.ModTime())
	if err := os.Rename(repl, path); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("w"); err == nil || !strings.Contains(err.Error(), newerMsg) {
		t.Fatalf(":w over a replaced file = %v", err)
	}

	os.Remove(path)
	if err := e.exExecute("w"); err != nil {
		t.Fatalf(":w of a removed file: %v", err)
	}
	fileIs(t, path, "one\n")

	newPath := filepath.Join(filepath.Dir(path), "new.txt")
	if err := e.exExecute("e! " + newPath); err != nil {
		t.Fatal(err)
	}
	keys(e, "ihello\x1b")
	rewriteInPlace(t, newPath, "theirs\n")
	if err := e.exExecute("w"); err == nil || !strings.Contains(err.Error(), newerMsg) {
		t.Fatalf(":w over a file created since = %v", err)
	}
}

// D432: the host's Save is :w; SaveAs has had the host's save panel ask
// first, so it is not refused.
func TestD432HostSave(t *testing.T) {
	e, _, path := newTestEngine(t, "one\n")
	rewriteInPlace(t, path, "theirs\n")
	if err := e.Save(""); err == nil || err.Error() != path+newerMsg+"; use ! to override" {
		t.Fatalf("Save = %v", err)
	}
	if err := e.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	fileIs(t, path, "one\n")
}

// failingStore is a store whose line bad cannot be read, as a paged store
// whose snapshot fails a read.
type failingStore struct {
	buffer.LineStore
	bad  int64
	rerr *buffer.ReadError
}

func (s *failingStore) fail(lno int64) ([]rune, error) {
	re := &buffer.ReadError{Line: lno, Err: os.ErrInvalid}
	if s.rerr == nil {
		s.rerr = re
	}
	return nil, re
}

func (s *failingStore) Get(lno int64) ([]rune, error) {
	if lno == s.bad {
		return s.fail(lno)
	}
	return s.LineStore.Get(lno)
}

func (s *failingStore) View(lno int64) ([]rune, error) {
	if lno == s.bad {
		return s.fail(lno)
	}
	return s.LineStore.View(lno)
}

func (s *failingStore) TakeReadErr() *buffer.ReadError {
	re := s.rerr
	s.rerr = nil
	return re
}

// D431: a line that cannot be read is reported (nvi db_err: "Error: unable
// to retrieve line N"), and a write that needs it fails without touching the
// file.
func TestD431ReadErrorReported(t *testing.T) {
	e, _, path := newTestEngine(t, "one\ntwo\nthree\n")
	fs := &failingStore{LineStore: e.scr.store, bad: 2}
	e.scr.store = fs
	keys(e, "j")
	if want := "Error: unable to retrieve line 2"; e.scr.msg != want {
		t.Fatalf("msg = %q, want %q", e.scr.msg, want)
	}
	if err := e.exExecute("w!"); err == nil || err.Error() != "Error: unable to retrieve line 2" {
		t.Fatalf(":w! = %v", err)
	}
	fileIs(t, path, "one\ntwo\nthree\n")
}
