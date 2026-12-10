//go:build unix

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// D522 in a script (the catalog's probe): "ex -s link" with s/x/y/, w, q
// writes into the file the link names, so the link stays a link and the
// file and its hard link both read y; ":w! /dev/null" works. nvi's
// file_write opens the name with O_TRUNC.
func TestRun_exBatchWriteInPlaceD522(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	link := filepath.Join(dir, "link")
	hard := filepath.Join(dir, "hard")
	if err := os.WriteFile(real, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", link); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(real, hard); err != nil {
		t.Fatal(err)
	}
	script := "set recdir=" + t.TempDir() + "\ns/x/y/\nw\nw! /dev/null\nq\n"
	code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", link}, true, script)
	if code != 0 || stdout != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("link is %v (%v), want a symbolic link", fi, err)
	}
	for _, p := range []string{real, hard, link} {
		if got, _ := os.ReadFile(p); string(got) != "y\n" {
			t.Errorf("%s reads %q, want %q", filepath.Base(p), got, "y\n")
		}
	}
}
