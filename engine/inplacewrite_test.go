package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// A directory with no write permission refuses the atomic temp file
// (os.CreateTemp), the way an iOS security-scoped document directory does, but
// still allows truncating and writing an existing file within it. With the
// in-place fallback enabled the save succeeds; without it, it fails.
func TestInPlaceWriteFallback(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.txt")
	if err := os.WriteFile(path, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil { // read+execute, no write
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755) // let t.TempDir's cleanup remove it afterward

	// Without the fallback, the write fails because the temp cannot be created.
	e, _, _ := newTestEngine(t, "new\n")
	e.Resize(10, 40)
	if err := e.exExecute("w! " + path); err == nil {
		t.Fatal("expected the atomic write to fail in an unwritable directory")
	}
	if got, _ := os.ReadFile(path); string(got) != "old\n" {
		t.Fatalf("file changed on a failed write: %q", got)
	}

	// With it, the write falls back to overwriting the file in place.
	e.SetInPlaceWriteFallback(true)
	if err := e.exExecute("w! " + path); err != nil {
		t.Fatalf("in-place fallback should succeed: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "new\n" {
		t.Fatalf("file = %q, want the new contents written in place", got)
	}
}

// The fallback only triggers on a permission error: a genuinely bad path (a
// nonexistent directory) still reports its real error, not a masked one.
func TestInPlaceWriteFallbackOnlyOnPermission(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(10, 40)
	e.SetInPlaceWriteFallback(true)
	missing := filepath.Join(t.TempDir(), "no-such-dir", "f.txt")
	if err := e.exExecute("w! " + missing); err == nil {
		t.Fatal("expected an error writing into a nonexistent directory")
	}
}
