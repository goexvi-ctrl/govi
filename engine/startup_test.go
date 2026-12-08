//go:build unix

package engine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newBareEngine(t *testing.T) *Engine {
	t.Helper()
	return New(&captureFrontend{}, Options{})
}

func TestLoadStartupHomeNexrc(t *testing.T) {
	home := t.TempDir()
	exrc := filepath.Join(home, ".nexrc")
	if err := os.WriteFile(exrc, []byte("set number\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("NEXINIT", "")
	t.Setenv("EXINIT", "")

	e := newBareEngine(t)
	if err := e.LoadStartup(); err != nil {
		t.Fatal(err)
	}
	if !e.scr.opts.Bool("number") {
		t.Fatal("expected number from $HOME/.nexrc")
	}
}

func TestLoadStartupEXINITSkipsHome(t *testing.T) {
	home := t.TempDir()
	exrc := filepath.Join(home, ".nexrc")
	if err := os.WriteFile(exrc, []byte("set number\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("EXINIT", "set ai")

	e := newBareEngine(t)
	if err := e.LoadStartup(); err != nil {
		t.Fatal(err)
	}
	if e.scr.opts.Bool("number") {
		t.Fatal("HOME .nexrc should be skipped when EXINIT is set")
	}
	if !e.scr.opts.Bool("autoindent") {
		t.Fatal("expected autoindent from EXINIT")
	}
}

func TestLoadStartupLocalExrcRequiresOption(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatal(err)
	}
	wd := filepath.Join(dir, "proj")
	if err := os.Mkdir(wd, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wd, ".exrc"), []byte("set number\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("NEXINIT", "")
	t.Setenv("EXINIT", "")
	t.Chdir(wd)

	e := newBareEngine(t)
	if err := e.LoadStartup(); err != nil {
		t.Fatal(err)
	}
	if e.scr.opts.Bool("number") {
		t.Fatal("local .exrc should not load without exrc option")
	}

	if err := e.exExecute("set exrc"); err != nil {
		t.Fatal(err)
	}
	if err := e.LoadStartup(); err != nil {
		t.Fatal(err)
	}
	if !e.scr.opts.Bool("number") {
		t.Fatal("local .exrc should load when exrc is set")
	}
}

func TestLoadStartupExrcColors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	exrc := filepath.Join(home, ".nexrc")
	if err := os.WriteFile(exrc, []byte("set foreground=wheat background=#001122\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := newBareEngine(t)
	if err := e.LoadStartup(); err != nil {
		t.Fatal(err)
	}
	if got := e.scr.opts.Str("foreground"); got != "wheat" {
		t.Fatalf("foreground = %q, want wheat", got)
	}
	if got := e.scr.opts.Str("background"); got != "#001122" {
		t.Fatalf("background = %q, want #001122", got)
	}
}

func TestLoadStartupIgnoresComments(t *testing.T) {
	home := t.TempDir()
	exrc := filepath.Join(home, ".nexrc")
	content := "\" comment\nset number\n"
	if err := os.WriteFile(exrc, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("NEXINIT", "")
	t.Setenv("EXINIT", "")

	e := newBareEngine(t)
	if err := e.LoadStartup(); err != nil {
		t.Fatal(err)
	}
	if !e.scr.opts.Bool("number") {
		t.Fatal("expected number option")
	}
}

func TestExSource(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cmds")
	if err := os.WriteFile(path, []byte("set ai\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := newBareEngine(t)
	if err := e.exExecute("source " + path); err != nil {
		t.Fatal(err)
	}
	if !e.scr.opts.Bool("autoindent") {
		t.Fatal("source should run set ai")
	}
}

// sourceEngine opens main.txt (text) in a fresh dir that is also the engine's
// cwd and $HOME, and writes s.ex there holding src.
func sourceEngine(t *testing.T, text, src string) *Engine {
	t.Helper()
	e, _, path := newTestEngine(t, text)
	dir := filepath.Dir(path)
	if err := os.WriteFile(filepath.Join(dir, "s.ex"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", dir)
	e.cwd = dir
	return e
}

// TestExSourceStopsAtError covers D127: the first failing line of a sourced
// file ends it (nvi ex_run_str + ex.c:1596 discarding pending commands), the
// error names the file and line, and the rest of the command line after the
// :so is discarded too.
func TestExSourceStopsAtError(t *testing.T) {
	const text = "one\ntwo\nthree\nfour\n"
	e := sourceEngine(t, text, "set nu\nbogus\n3d\n")
	err := e.exExecute("so s.ex|1d")
	if err == nil || err.Error() != "s.ex, 2: The bogus command is unknown\ns.ex, 2: "+pendingDiscardedMsg {
		t.Fatalf("err = %v", err)
	}
	var se *SourceError
	if !errors.As(err, &se) {
		t.Errorf("err %T is not a *SourceError", err)
	}
	if !e.scr.opts.Bool("number") {
		t.Error("line 1 (set nu) should have run")
	}
	if got := bufText(e); got != "one\ntwo\nthree\nfour" {
		t.Errorf("buffer = %q; neither 3d nor the |1d should have run", got)
	}

	// Success runs the rest of the command line.
	e = sourceEngine(t, text, "3d\n")
	if err := e.exExecute("so s.ex|1d"); err != nil {
		t.Fatal(err)
	}
	if got := bufText(e); got != "two\nfour" {
		t.Errorf("buffer = %q, want two/four", got)
	}
}

// TestExSourceRecursion covers D126: a file that sources itself ends at the
// first error instead of hanging, and an endless self-source stops at the
// nesting bound instead of overflowing the stack. The error is reported at the
// innermost file and line, once.
func TestExSourceRecursion(t *testing.T) {
	e := sourceEngine(t, "one\ntwo\n", "2d\nso s.ex\n")
	err := e.exExecute("so s.ex")
	// One error and nvi's "pending commands discarded" (D251), both at the
	// innermost place.
	if err == nil || !strings.HasPrefix(err.Error(), "s.ex, 1: ") || strings.Count(err.Error(), "s.ex,") != 2 ||
		!strings.HasSuffix(err.Error(), "\ns.ex, 1: "+pendingDiscardedMsg) {
		t.Fatalf("err = %v, want one s.ex, 1: error", err)
	}
	if got := bufText(e); got != "one" {
		t.Errorf("buffer = %q, want one", got)
	}
	if e.sourcing != 0 {
		t.Errorf("sourcing depth %d after return", e.sourcing)
	}

	e = sourceEngine(t, "one\n", "so s.ex\n")
	err = e.exExecute("so s.ex")
	if err == nil || err.Error() != "s.ex, 1: s.ex: too many nested source commands\ns.ex, 1: "+pendingDiscardedMsg {
		t.Fatalf("endless self-source: err = %v", err)
	}
}

// TestExSourceArgs covers D127's argument handling (nvi ex_cmd.c:331 "f1r"):
// no address, one file name, and %/~ expansion.
func TestExSourceArgs(t *testing.T) {
	const text = "one\ntwo\nthree\n"
	const usage = "Usage: so[urce] file"
	e := sourceEngine(t, text, "3d\n")
	for _, cmd := range []string{"1so s.ex", "so", "%so s.ex"} {
		if err := e.exExecute(cmd); err == nil || err.Error() != usage {
			t.Errorf("%s: err = %v, want %q", cmd, err, usage)
		}
	}
	if err := e.exExecute("so nofile"); err == nil || err.Error() != "Error: nofile: No such file or directory" {
		t.Errorf("so nofile: err = %v", err)
	}
	if got := bufText(e); got != "one\ntwo\nthree" {
		t.Fatalf("buffer changed to %q", got)
	}
	if err := e.exExecute("so ~/s.ex"); err != nil {
		t.Fatalf("so ~/s.ex: %v", err)
	}
	if got := bufText(e); got != "one\ntwo" {
		t.Errorf("so ~/s.ex: buffer = %q", got)
	}
	// % is the current file: main.txt's first line is not a command.
	err := e.exExecute("so %")
	if err == nil || !strings.HasSuffix(err.Error(), ", 1: The one command is unknown\n"+e.scr.name+", 1: "+pendingDiscardedMsg) {
		t.Errorf("so %%: err = %v", err)
	}
}

// TestExSourceOutput: :p output of a sourced file is shown (it is no longer
// swallowed like startup-file output), and in ex mode a bare address line only
// moves the cursor (nvi E_NOPRDEF, ex_init.c:284 / ex.c:1301).
func TestExSourceOutput(t *testing.T) {
	e := sourceEngine(t, "one\ntwo\nthree\n", "p\n2p\n")
	if err := e.exExecute("so s.ex"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(e.scr.pendingOutput, "|"); got != "one|two" {
		t.Errorf("vi overlay = %q, want one|two", got)
	}

	e = sourceEngine(t, "one\ntwo\nthree\n", "3\n1p\n")
	e.EnterEx()
	e.TakeMessage() // drain the file-load message
	out := e.ExFeedLine("so s.ex")
	if got := strings.Join(out, "|"); got != "one" {
		t.Errorf("ex output = %q, want only one", got)
	}
}

func TestExrcRejectsGroupWritable(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".exrc")
	if err := os.WriteFile(path, []byte("set number\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o664); err != nil {
		t.Fatal(err)
	}
	v, _, err := exrcAllowed(path, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if v != exrcNoPerm {
		t.Fatalf("group-writable .exrc should be rejected, got %v", v)
	}
}

// D192: a startup file that is not read is reported like any message, with
// the path nvi names it by (the current directory and the name for a local
// file) and no program-name prefix, before the first screen.
func TestExrcDenialIsStartupMessage(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	if err := os.Mkdir(home, 0o755); err != nil {
		t.Fatal(err)
	}
	local := filepath.Join(dir, ".nexrc")
	if err := os.WriteFile(local, []byte("set number\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(local, 0o666); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("NEXINIT", "")
	t.Setenv("EXINIT", "set exrc")
	t.Chdir(dir)
	e := newBareEngine(t)
	if err := e.LoadStartup(); err != nil {
		t.Fatal(err)
	}
	cwd, _ := os.Getwd()
	want := []string{filepath.Join(cwd, ".nexrc") + ": not sourced: writeable by a user other than the owner"}
	if got := e.TakeStartupOutput(); len(got) != 1 || got[0] != want[0] {
		t.Fatalf("startup output %q, want %q", got, want)
	}
	if e.scr.opts.Bool("number") {
		t.Fatal("the refused file was read")
	}
}
