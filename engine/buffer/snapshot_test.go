package buffer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// snapLines is a file of n numbered lines.
func snapLines(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %05d of the original file\n", i)
	}
	return b.String()
}

// snapModes runs f once per kind of snapshot: the clone (where the system has
// one), the copy in a directory, and the copy in memory.
func snapModes(t *testing.T, f func(t *testing.T, dirs []string)) {
	t.Run("clone", func(t *testing.T) { f(t, []string{t.TempDir()}) })
	t.Run("copy", func(t *testing.T) {
		noClone = true
		defer func() { noClone = false }()
		f(t, []string{t.TempDir()})
	})
	t.Run("memory", func(t *testing.T) {
		noClone = true
		defer func() { noClone = false }()
		f(t, []string{filepath.Join(t.TempDir(), "no-such-dir")})
	})
}

// emptyDir fails the test if dir holds anything: a snapshot leaves no file.
func emptyDir(t *testing.T, dir string) {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return
		}
		t.Fatal(err)
	}
	for _, e := range ents {
		t.Errorf("left behind in %s: %s", dir, e.Name())
	}
}

// D431: a file rewritten in place (O_TRUNC, same inode) after it was opened
// does not change the store: every line reads as it was at open, whether or
// not it was read before the rewrite, and whichever snapshot holds it.
func TestSnapshotImmuneToInPlaceRewrite(t *testing.T) {
	snapModes(t, func(t *testing.T, dirs []string) {
		fileDir := t.TempDir()
		path := filepath.Join(fileDir, "f.txt")
		text := snapLines(3000)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		p, c, fi, err := NewPagedFile(path, dirs...)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Size() != int64(len(text)) {
			t.Errorf("status size = %d, want %d", fi.Size(), len(text))
		}
		// Nothing is left on disk while the store is open: the snapshot
		// file was unlinked when it was made.
		for _, d := range append(dirs, fileDir) {
			if d != fileDir {
				emptyDir(t, d)
			}
		}
		if ents, _ := os.ReadDir(fileDir); len(ents) != 1 {
			t.Errorf("the file's directory holds %d entries, want 1", len(ents))
		}
		if got, _ := p.Get(1); string(got) != "line 00001 of the original file" {
			t.Fatalf("line 1 = %q", got)
		}
		// Rewrite in place, as a shell redirection does.
		if err := os.WriteFile(path, []byte("short\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		want := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		if p.Lines() != int64(len(want)) {
			t.Fatalf("Lines = %d, want %d", p.Lines(), len(want))
		}
		for i := len(want); i >= 1; i -= 7 {
			got, err := p.Get(int64(i))
			if err != nil || string(got) != want[i-1] {
				t.Fatalf("line %d = %q, %v; want %q", i, got, err, want[i-1])
			}
		}
		if re := p.TakeReadErr(); re != nil {
			t.Fatalf("read error: %v", re)
		}
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
		for _, d := range dirs {
			emptyDir(t, d)
		}
	})
}

// With no directory for a snapshot file and a file larger than the memory
// limit, the open fails with SnapshotError instead of reading the file
// itself.
func TestSnapshotNoRoom(t *testing.T) {
	noClone = true
	old := snapMemLimit
	snapMemLimit = 10
	defer func() { noClone = false; snapMemLimit = old }()
	path := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(path, []byte(snapLines(10)), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, _, err := NewPagedFile(path, filepath.Join(t.TempDir(), "missing"))
	var se *SnapshotError
	if !errors.As(err, &se) {
		t.Fatalf("err = %v, want a SnapshotError", err)
	}
}

// failAt is a source whose reads fail at and past byte offset from, once
// failing is set.
type failAt struct {
	bytesAt
	from    int64
	failing bool
}

var errIO = syscall.EIO

func (f *failAt) ReadAt(p []byte, off int64) (int, error) {
	if f.failing && off+int64(len(p)) > f.from {
		if off >= f.from {
			return 0, errIO
		}
		n, _ := f.bytesAt.ReadAt(p[:f.from-off], off)
		return n, errIO
	}
	return f.bytesAt.ReadAt(p, off)
}

// D431: a line that cannot be read is an error, not an empty line, and the
// store keeps it for TakeReadErr (the editor's "unable to retrieve line").
func TestReadErrorIsNotAnEmptyLine(t *testing.T) {
	// Long lines, so line 900 starts more than one block past line 1.
	var b strings.Builder
	for i := 1; i <= 1000; i++ {
		fmt.Fprintf(&b, "%04d %s\n", i, strings.Repeat("x", 200))
	}
	src := &failAt{bytesAt: bytesAt(b.String()), from: 100 << 10}
	p, err := newPaged(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := p.Get(1); err != nil || !strings.HasPrefix(string(got), "0001 ") {
		t.Fatalf("line 1 = %q, %v", got, err)
	}
	src.failing = true
	for _, get := range []func(int64) ([]rune, error){p.Get, p.View} {
		got, err := get(900)
		var re *ReadError
		if !errors.As(err, &re) || re.Line != 900 || !errors.Is(err, syscall.EIO) {
			t.Fatalf("line 900 = %q, %v; want a ReadError for line 900", got, err)
		}
		if re := p.TakeReadErr(); re == nil || re.Line != 900 {
			t.Fatalf("TakeReadErr = %v, want line 900", re)
		}
		if re := p.TakeReadErr(); re != nil {
			t.Fatalf("TakeReadErr did not clear: %v", re)
		}
	}
	// A line before the failing offset still reads.
	if got, err := p.Get(2); err != nil || !strings.HasPrefix(string(got), "0002 ") {
		t.Fatalf("line 2 = %q, %v", got, err)
	}
	// Extending an unreadable line does not make it from an empty one.
	p.Extend(900, []rune("!"))
	if !p.isOrig(900) {
		t.Fatal("Extend of an unreadable line replaced it")
	}
	// Nor does undoing a change to one: it is unreadable again, not empty.
	im := p.Image(900)
	p.Set(900, []rune("x"))
	p.SetImage(900, im)
	if got, err := p.View(900); err == nil {
		t.Fatalf("the restored line 900 = %q, want an error", string(got))
	}
	if _, err := p.Runes(im); err == nil {
		t.Fatal("Runes of an unreadable line did not fail")
	}
}

// A source that ends before the size the index was built from (it changed
// under the store) is an error, not the end of the file.
func TestShortSourceIsAnError(t *testing.T) {
	text := snapLines(5000)
	src := &bytesAt{}
	*src = bytesAt(text)
	p, err := newPaged(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	*src = (*src)[:100]
	if _, err := p.Get(4000); err == nil {
		t.Fatal("reading past the shortened source succeeded")
	}
}

// A read error while the index is built fails the open: the file is not
// edited as a shorter one.
func TestScanReadError(t *testing.T) {
	src := &failAt{bytesAt: bytesAt(snapLines(5000)), from: 70 << 10, failing: true}
	if _, err := newPaged(src, nil); !errors.Is(err, syscall.EIO) {
		t.Fatalf("err = %v, want EIO", err)
	}
}

type failWriter struct{}

func (failWriter) Write(p []byte) (int, error) { return 0, syscall.ENOSPC }

// A failure to write the copy made while scanning is a teeError, so the
// caller can try another directory.
func TestScanTeeError(t *testing.T) {
	_, err := newOriginal(bytesAt(snapLines(10)), failWriter{})
	var te teeError
	if !errors.As(err, &te) || !errors.Is(err, syscall.ENOSPC) {
		t.Fatalf("err = %v, want a teeError wrapping ENOSPC", err)
	}
}

// The copy made while scanning is exactly the bytes indexed.
func TestScanTeeCopies(t *testing.T) {
	text := snapLines(3000) + "no newline at the end"
	var w strings.Builder
	o, err := newOriginal(bytesAt(text), &w)
	if err != nil {
		t.Fatal(err)
	}
	if w.String() != text {
		t.Fatalf("copy differs: %d bytes, want %d", w.Len(), len(text))
	}
	if o.nlines != 3001 || o.lastHasNewline {
		t.Fatalf("nlines = %d, lastHasNewline = %v", o.nlines, o.lastHasNewline)
	}
}
