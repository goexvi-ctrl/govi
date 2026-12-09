package tcell

import (
	"os"
	"path/filepath"
	"testing"
)

// D447: the startup :sh path (RunShell, the screen not up yet) starts in the
// directory it is given, which is the one :cd set.
func TestRunShellUsesCwd(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "marker"), []byte("here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	wrap := filepath.Join(dir, "wrap")
	body := "#!/bin/sh\ncat marker > '" + out + "'\n"
	if err := os.WriteFile(wrap, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	// inExMode: no screen to suspend. A wrong directory makes cat fail.
	f := &Frontend{}
	if err := f.RunShell(wrap, sub, true); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil || string(b) != "here\n" {
		t.Fatalf("shell wrote %q, %v", b, err)
	}
}
