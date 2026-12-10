package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// D498: ex -s -t reports a tag search miss and then runs the script. nvi
// also asks "Press Enter to continue" and reads the answer from the script;
// govi does not prompt there (D320).
func TestRun_exSilentTagSearchMissD498(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("alpha\nfoo\ngamma\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tags := "crin\tf.txt\t/^foo\r$/\n"
	if err := os.WriteFile(filepath.Join(dir, "tags"), []byte(tags), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	unsetEnv(t, "EXINIT")
	unsetEnv(t, "NEXINIT")

	code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", "-t", "crin", "f.txt"}, true, "p\nq!\n")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout %q", code, stderr, stdout)
	}
	if stdout != "crin: search pattern not found\ngamma\n" {
		t.Fatalf("stdout %q", stdout)
	}
	if strings.Contains(stdout, "Press Enter") || strings.Contains(stderr, "Press Enter") {
		t.Fatalf("prompted: stdout %q stderr %q", stdout, stderr)
	}
}
