//go:build unix

package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// foreignRecovery makes the files whose name has "planted" in it count as
// another user's for the test: a test cannot give a file away.
func foreignRecovery(t *testing.T) {
	t.Helper()
	old := recoveryOwned
	t.Cleanup(func() { recoveryOwned = old })
	recoveryOwned = func(info os.FileInfo) bool {
		return old(info) && !strings.Contains(info.Name(), "planted")
	}
}

// writePlanted writes a recovery file for orig, newer than any other by its
// Time header, that foreignRecovery takes for another user's.
func writePlanted(t *testing.T, recdir, orig string) string {
	t.Helper()
	p := filepath.Join(recdir, "recover."+orig+".planted")
	body := recoverMagic + "\nFile: " + orig + "\nTime: 9999999999\nLines: 1\n\nplanted\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// D603: a recovery file somebody else put in the shared recovery directory
// does not win over the user's own, however new it claims to be, and is not
// counted for the notices.
func TestRecoverSkipsForeignFileD603(t *testing.T) {
	foreignRecovery(t)
	e, _, recdir := newScanEngine(t, 0)
	planted := writePlanted(t, recdir, "f.txt")
	writeRecFile(t, recdir, "recover.f.txt.mine", "f.txt", "mine\n")
	if found, requested := e.countRecovery("f.txt"); found != 1 || requested != 1 {
		t.Errorf("countRecovery = %d, %d, want 1, 1", found, requested)
	}
	if err := e.Recover("f.txt"); err != nil {
		t.Fatal(err)
	}
	if got := bufText(e); got != "mine" {
		t.Errorf("recovered %q, want the user's own text", got)
	}
	if _, err := os.Stat(planted); err != nil {
		t.Errorf("the other user's file: %v", err)
	}
}

// D603: with only somebody else's file there is nothing to recover, to list,
// or to say when the file is opened. Its path still recovers it (D353).
func TestForeignRecoveryOnlyD603(t *testing.T) {
	foreignRecovery(t)
	e, _, recdir := newScanEngine(t, 0)
	planted := writePlanted(t, recdir, "f.txt")
	dir := t.TempDir()
	t.Chdir(dir)
	writeTemp(t, dir, "f.txt", "text\n")
	if msg := openMsg(t, e, "f.txt"); strings.Contains(msg, "recovery file") {
		t.Errorf("open says %q", msg)
	}
	if ents, err := e.ListRecoverable(); err != nil || len(ents) != 0 {
		t.Errorf("ListRecoverable = %+v, %v, want none", ents, err)
	}
	if err := e.Recover("f.txt"); err == nil || !strings.HasPrefix(err.Error(), "No files named f.txt") {
		t.Errorf("Recover: %v, want nothing to recover", err)
	}
	if err := e.Recover(planted); err != nil {
		t.Fatalf("Recover by path: %v", err)
	}
	if got := bufText(e); got != "planted" {
		t.Errorf("recovered by path %q", got)
	}
}

// The owner test itself: a file made here is the user's, a system file is not.
// A symbolic link in the recovery directory counts by its own owner.
func TestRecoveryOwned(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(p); err != nil || !recoveryOwned(info) {
		t.Errorf("a new file is not the user's (%v)", err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root owns the system files")
	}
	if info, err := os.Lstat("/etc/hosts"); err == nil && recoveryOwned(info) {
		t.Errorf("/etc/hosts counts as the user's")
	}
}
