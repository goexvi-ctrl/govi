package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// The home directory that a host has set takes the place of $HOME.
func TestSetHomeDir(t *testing.T) {
	env, home := realTempDir(t), realTempDir(t)
	t.Setenv("HOME", env)
	unsetEnv(t, "NEXINIT")
	unsetEnv(t, "EXINIT")
	SetHomeDir(home)
	defer SetHomeDir("")
	for dir, text := range map[string]string{env: "set list\n", home: "set number\n"} {
		if err := os.WriteFile(filepath.Join(dir, ".exrc"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e := newBareEngine(t)
	if err := e.LoadStartup(); err != nil {
		t.Fatal(err)
	}
	if e.scr.opts.Bool("list") || !e.scr.opts.Bool("number") {
		t.Error("read the .exrc in $HOME")
	}
	e.SetCwd("/tmp")
	if err := e.exExecute("cd"); err != nil || e.Cwd() != home {
		t.Errorf("cd went to %s: %v", e.Cwd(), err)
	}
	if got := expandPathTilde("~/x", "/"); got != filepath.Join(home, "x") {
		t.Errorf("~/x is %s", got)
	}
}
