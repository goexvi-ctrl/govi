package smshrun

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/goexvi-ctrl/smsh/shell"
)

// A host's own shell keeps what the host gave it, and runs in the editor's
// directory.
func TestRunNewShell(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	if err := os.WriteFile(filepath.Join(home, ".smshrc"), []byte("x=startup\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := Runner{NewShell: func() *shell.Shell {
		sh := shell.New()
		sh.Export("HOME", home)
		sh.Export("PATH", "/none")
		return sh
	}}
	out, errOut, status, err := r.Run(`echo "$HOME $PATH $x $COLUMNS"; pwd; cat`, "in\n", dir, 70, 20, never)
	if want := home + " /none startup 70\n" + dir + "\nin\n"; out != want || errOut != "" || status != 0 || err != nil {
		t.Errorf("%q %q %d %v, want %q", out, errOut, status, err, want)
	}
}
