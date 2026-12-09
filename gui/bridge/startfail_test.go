package main

import (
	"os"
	"path/filepath"
	"testing"
)

func unsetEnv(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	os.Unsetenv(name)
}

// isolateStartup points HOME, TMPDIR and the recovery directory at throwaway
// dirs and turns NEXINIT/EXINIT off, so GoviStart reads only the .nexrc this
// test writes (an empty NEXINIT would suppress that file).
func isolateStartup(t *testing.T) (home, tmp string) {
	t.Helper()
	home = t.TempDir()
	tmp = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", tmp)
	t.Setenv("GOTERM_ORACLE_PRESERVE", t.TempDir())
	unsetEnv(t, "NEXINIT")
	unsetEnv(t, "EXINIT")
	return home, tmp
}

func TestGoviStartQuittingNexrcLeavesNoTemp(t *testing.T) {
	home, tmp := isolateStartup(t)
	rec := os.Getenv("GOTERM_ORACLE_PRESERVE")
	script := "set directory=" + tmp + "\nset recdir=" + rec + "\ne\nq\n"
	if err := os.WriteFile(filepath.Join(home, ".nexrc"), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	h := startForTest("", "", "", "", 0)
	if h != 0 {
		GoviClose(as(GoviTopLine(0), h))
		t.Fatalf("GoviStart = %d, want 0 when .nexrc quits", h)
	}
	left, err := filepath.Glob(filepath.Join(tmp, "vi.*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Fatalf("startup temp left behind: %v", left)
	}
}

func TestGoviStartOpenFailureLeavesNoTemp(t *testing.T) {
	_, tmp := isolateStartup(t)
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.Mkdir(blocked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(blocked, 0o700) })
	path := filepath.Join(blocked, "file.txt")
	h := startForTest(path, "", "", "", 0)
	if h != 0 {
		GoviClose(as(GoviTopLine(0), h))
		t.Fatalf("GoviStart = %d, want 0 when the file cannot be opened", h)
	}
	left, err := filepath.Glob(filepath.Join(tmp, "vi.*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Fatalf("temp left behind: %v", left)
	}
}

func TestGoviStartOpensFile(t *testing.T) {
	home, _ := isolateStartup(t)
	path := filepath.Join(home, "f.txt")
	if err := os.WriteFile(path, []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := startForTest(path, "", "", "", 0)
	if h == 0 {
		t.Fatal("GoviStart failed on a readable file")
	}
	GoviClose(as(GoviTopLine(0), h))
}
