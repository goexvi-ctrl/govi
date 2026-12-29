package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// d447Host is both a terminal and a ShellRunner, as the tcell frontend is.
// Startup :sh must take RunShell (shellTerminal refuses while e.startup) and
// hand it the directory :cd set. -c and an interactive :sh take TermRun, whose
// command already has that directory as Dir.
type d447Host struct {
	termStub
	via, cwd, marker string
}

func (h *d447Host) TermRun(c *exec.Cmd) (bool, error) {
	h.via = "term"
	return false, h.catMarker(c.Dir)
}
func (h *d447Host) RunShell(_, cwd string, _ bool) error {
	h.via = "shell"
	return h.catMarker(cwd)
}

func (h *d447Host) catMarker(dir string) error {
	h.cwd = dir
	c := exec.Command("/bin/sh", "-c", "cat marker")
	c.Dir = dir
	b, err := c.Output()
	h.marker = string(b)
	return err
}

func d447Tree(t *testing.T) (dir, sub string) {
	t.Helper()
	dir = realTempDir(t)
	sub = filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "marker"), []byte("here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, sub
}

// D447: an EXINIT ":cd|:sh" starts in the directory :cd set, and so do -c
// and an interactive :sh. The marker file exists only in that directory.
func TestD447StartupShellCwd(t *testing.T) {
	dir, sub := d447Tree(t)
	fe := &d447Host{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	e.SetCwd(dir)
	e.Resize(10, 40)
	if err := e.runStartupScript("EXINIT", "cd sub|sh"); err != nil {
		t.Fatal(err)
	}
	if fe.via != "shell" || fe.cwd != sub || fe.marker != "here\n" {
		t.Fatalf("startup :sh via=%s cwd=%q marker=%q, want shell %q here", fe.via, fe.cwd, fe.marker, sub)
	}

	path := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(path, []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	fe.via, fe.marker = "", ""
	if ok := e.RunStartupCmd("sh", false); !ok {
		t.Fatalf("-c sh failed, marker %q", fe.marker)
	}
	if fe.via != "term" || fe.cwd != sub || fe.marker != "here\n" {
		t.Fatalf("-c :sh via=%s cwd=%q marker=%q", fe.via, fe.cwd, fe.marker)
	}

	fe.via, fe.marker = "", ""
	if err := e.exExecute("sh"); err != nil {
		t.Fatal(err)
	}
	if fe.via != "term" || fe.cwd != sub || fe.marker != "here\n" {
		t.Fatalf("interactive :sh via=%s cwd=%q marker=%q", fe.via, fe.cwd, fe.marker)
	}
}

// Every shell child -- :!, a filter, :r !, :w !, and a backtick expansion --
// runs in the directory :cd set, not the process directory. A tags file and
// a cscope database are found there too.
func TestD447ChildrenUseCd(t *testing.T) {
	dir, sub := d447Tree(t)
	e, _, _ := newTestEngine(t, "a\nb\n")
	e.SetCwd(dir)
	if err := e.exExecute("cd sub"); err != nil {
		t.Fatal(err)
	}

	// A tags file only in sub/. One in the directory :cd left must not win.
	// Done before the shell commands, which modify the buffer: :ta then
	// refuses with "No write since last change".
	tags := "foo\tt.txt\t1\n"
	if err := os.WriteFile(filepath.Join(sub, "tags"), []byte(tags), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "t.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tags"), []byte("foo\tnope.txt\t1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("set tags=tags"); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("ta foo"); err != nil {
		t.Fatal(err)
	}
	if e.scr.name != "t.txt" {
		t.Fatalf("tag file %q, want t.txt", e.scr.name)
	}
	// Back to the original file, still unmodified, for the shell commands.
	if err := e.exExecute("e #"); err != nil {
		t.Fatal(err)
	}

	if err := e.exExecute("!cat marker"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(e.scr.pendingOutput, "\n"); got != "here" {
		t.Fatalf(":! output %q, want here", got)
	}
	e.scr.pendingOutput = nil

	if err := e.exExecute("1!cat marker"); err != nil {
		t.Fatal(err)
	}
	if got := string(e.scr.lineRunes(1)); got != "here" {
		t.Fatalf("filter line %q, want here", got)
	}

	if err := e.exExecute("r !cat marker"); err != nil {
		t.Fatal(err)
	}
	if got := string(e.scr.lineRunes(2)); got != "here" {
		t.Fatalf(":r ! line %q, want here", got)
	}

	e.scr.pendingOutput = nil
	if err := e.exExecute("w !cat marker"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(e.scr.pendingOutput, "\n"); got != "here" {
		t.Fatalf(":w ! output %q, want here", got)
	}

	names, err := e.expandFileArgs("`cat marker`")
	if err != nil || len(names) != 1 || names[0] != "here" {
		t.Fatalf("backtick = %q, %v", names, err)
	}

	// cscope's child is started in the database directory, which nvi reaches
	// with "cd <dir> && exec cscope" from the editor's directory.
	bin := t.TempDir()
	out := filepath.Join(dir, "cs.out")
	script := "#!/bin/sh\nif [ -f marker ]; then echo ok > '" + out + "'; fi\n"
	if err := os.WriteFile(filepath.Join(bin, "cscope"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(sub, "cscope.out"), []byte("db\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The fake cscope exits without a prompt; the directory it saw is the check.
	_ = e.exExecute("cscope add .")
	b, err := os.ReadFile(out)
	if err != nil || string(b) != "ok\n" {
		t.Fatalf("cscope child wrote %q, %v", b, err)
	}
}

// A :! in a startup file runs in the directory an earlier :cd set.
func TestD447StartupBangCwd(t *testing.T) {
	dir, sub := d447Tree(t)
	out := filepath.Join(dir, "bang.out")
	e, _, _ := newTestEngine(t, "a\n")
	e.SetCwd(dir)
	// The redirection target is absolute. cat finds marker only in sub/.
	script := "cd sub|!cat marker > " + out
	if err := e.runStartupScript("EXINIT", script); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil || string(b) != "here\n" {
		t.Fatalf("startup :! wrote %q, %v (cwd %q)", b, err, sub)
	}
}
