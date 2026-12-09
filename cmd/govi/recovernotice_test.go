package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// D351 at the host: with two recovery files for r.txt and one for another
// file, ex -r and vi -c -r print nvi's rcv_read notices before the screen
// (ex shows them at "Press Enter to continue"). A batch script shows no
// informational messages (nvi SC_EX_SILENT).

const (
	olderNotice = "There are older versions of this file for you to recover"
	otherNotice = "There are other files for you to recover"
)

func d351Rec(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	f := filepath.Join(dir, "r.txt")
	if err := os.WriteFile(f, []byte("orig\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	recdir := t.TempDir()
	for name, orig := range map[string]string{
		"recover.r.txt.1":     f,
		"recover.r.txt.2":     f,
		"recover.other.txt.1": filepath.Join(dir, "other.txt"),
	} {
		body := "govi recovery\nFile: " + orig + "\nTime: 1\nLines: 1\n\nsaved\n"
		if err := os.WriteFile(filepath.Join(recdir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A batch script reads no startup files: the recdir default does it.
	t.Setenv("GOTERM_ORACLE_PRESERVE", recdir)
	t.Setenv("EXINIT", "set recdir="+recdir)
	unsetEnv(t, "NEXINIT")
	t.Setenv("HOME", t.TempDir())
	return f
}

func TestRun_recoverNoticesD351(t *testing.T) {
	f := d351Rec(t)
	for _, args := range [][]string{{"-e", "-r", f}, {"-c", "set", "-r", f}} {
		eng := startEngineAs(t, "govi", args)
		got := eng.TakeStartupOutput()
		if len(got) < 2 || got[0] != olderNotice || got[1] != otherNotice {
			t.Errorf("%v: startup output = %q", args, got)
		}
	}

	code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", "-r", f}, false, "1p\nq!\n")
	if code != 0 {
		t.Fatalf("goex -s -r = %d, stderr %q", code, stderr)
	}
	if strings.Contains(stdout, "recover") {
		t.Fatalf("batch printed a notice:\n%s", stdout)
	}
	if stdout != "saved\n" {
		t.Fatalf("batch stdout = %q", stdout)
	}
}
