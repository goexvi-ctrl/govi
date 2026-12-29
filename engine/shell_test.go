package engine

import (
	"os"
	"strings"
	"testing"
)

type shellStubFrontend struct {
	captureFrontend
	shell  string
	inEx   bool
	called bool
	retErr error
}

func (f *shellStubFrontend) RunShell(shell, _ string, inExMode bool) error {
	f.called = true
	f.shell = shell
	f.inEx = inExMode
	return f.retErr
}

func TestExShell(t *testing.T) {
	fe := &shellStubFrontend{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	e.OpenArgs(nil)
	e.Resize(10, 40)
	e.exExecute("set shell=/bin/ksh")

	if err := e.exExecute("shell"); err != nil {
		t.Fatal(err)
	}
	if !fe.called || fe.shell != "/bin/ksh" {
		t.Fatalf("RunShell: called=%v shell=%q", fe.called, fe.shell)
	}
	if fe.inEx {
		t.Fatal("RunShell from vi should not set inExMode")
	}
}

func TestExShellAbbrev(t *testing.T) {
	fe := &shellStubFrontend{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	e.OpenArgs(nil)
	e.Resize(10, 40)

	if err := e.exExecute("sh"); err != nil {
		t.Fatal(err)
	}
	if !fe.called {
		t.Fatal("sh did not invoke RunShell")
	}
}

func TestExShellSecure(t *testing.T) {
	fe := &shellStubFrontend{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	e.OpenArgs(nil)
	e.Resize(10, 40)
	e.exExecute("set secure")

	err := e.exExecute("shell")
	if err == nil {
		t.Fatal("expected secure error")
	}
	if fe.called {
		t.Fatal("RunShell should not run in secure mode")
	}
}

func TestExShellNoRunner(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	if err := e.exExecute("shell"); err == nil {
		t.Fatal("expected error without ShellRunner")
	}
}

type bangStubFrontend struct {
	captureFrontend
	wrote []string // what ExWrite got, and "!" and the command for RunBang
}

func (f *bangStubFrontend) RunBang(shell, cmd, cwd string) error {
	f.wrote = append(f.wrote, "!"+cmd)
	return nil
}

func (f *bangStubFrontend) ExWrite(lines []string) { f.wrote = append(f.wrote, lines...) }

// D526: a host that gives the command its own output gets what the command
// line has printed first, and nothing is left for afterwards.
func TestExBangWritesOwnOutput(t *testing.T) {
	fe := &bangStubFrontend{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	e.OpenArgs(nil)
	e.Resize(10, 40)

	e.EnterEx()
	out, err := e.ExBatchLine("set sw?|set ts?|!echo test")
	if err != nil || len(out) != 0 {
		t.Fatalf("left %q, %v", out, err)
	}
	if got := strings.Join(fe.wrote, "|"); got != "shiftwidth=8|tabstop=8|!echo test" {
		t.Fatalf("wrote %q", got)
	}
}

func TestExBangPipeFallback(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(10, 40)
	if err := e.exExecute("!printf 'a\\nb\\n'"); err != nil {
		t.Fatal(err)
	}
	if got := len(e.scr.pendingOutput); got != 2 {
		t.Fatalf("pendingOutput = %v, want 2 lines", e.scr.pendingOutput)
	}
}

func TestExWriteToCommandPipesBuffer(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
	e.Resize(10, 40)
	out := t.TempDir() + "/piped"

	// :w !cat > FILE sends the whole buffer to the command's stdin.
	if err := e.exExecute("w !cat > " + out); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "one\ntwo\nthree\n" {
		t.Fatalf("piped stdin = %q, want the whole buffer", got)
	}
	// The buffer must be unchanged and not marked saved-to-file.
	if e.scr.lineCount() != 3 {
		t.Fatalf("buffer changed: %d lines", e.scr.lineCount())
	}
}

func TestExWriteToCommandRange(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\nb\nc\nd\n")
	e.Resize(10, 40)
	out := t.TempDir() + "/piped"

	// :2,3w !cmd pipes only the addressed lines.
	if err := e.exExecute("2,3w !cat > " + out); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "b\nc\n" {
		t.Fatalf("piped range = %q, want \"b\\nc\\n\"", got)
	}
}

func TestExWriteToCommandSecure(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(10, 40)
	e.exExecute("set secure")
	if err := e.exExecute("w !cat"); err == nil {
		t.Fatal("expected secure error for :w !cmd")
	}
}

func TestExReadFromCommand(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\n")
	e.Resize(10, 40)

	// :1r !cmd inserts the command's output after line 1.
	if err := e.exExecute("1r !printf 'A\\nB\\n'"); err != nil {
		t.Fatal(err)
	}
	var got []string
	for i := int64(1); i <= e.scr.lineCount(); i++ {
		got = append(got, string(e.scr.lineRunes(i)))
	}
	if strings.Join(got, " ") != "one A B two" {
		t.Fatalf("buffer = %q, want \"one A B two\"", strings.Join(got, " "))
	}
}

func TestExReadReportsLineCount(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(10, 40)
	e.scr.msg = ""
	// report defaults to 5: reading more than that reports a count (nvi
	// ex_filter.c counts the lines a filter reads; vs_resolve reports them).
	e.runColon(":r !printf 'a\\nb\\nc\\nd\\ne\\nf\\n'")
	if e.scr.msg != "6 lines added" {
		t.Fatalf("msg = %q, want \"6 lines added\"", e.scr.msg)
	}
	// A small read (<= report) stays silent, like :r !date.
	e.scr.msg = ""
	e.runColon(":r !printf 'y\\nz\\n'")
	if e.scr.msg != "" {
		t.Fatalf("small read should not report; msg = %q", e.scr.msg)
	}
}

func TestExReadFromCommandSecure(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(10, 40)
	e.exExecute("set secure")
	if err := e.exExecute("r !echo nope"); err == nil {
		t.Fatal("expected secure error for :r !cmd")
	}
	if e.scr.lineCount() != 1 {
		t.Fatalf("buffer modified despite secure: %d lines", e.scr.lineCount())
	}
}

func TestShellEnvSetsColumns(t *testing.T) {
	env := shellEnv(120, 30)
	var cols, lines string
	for _, e := range env {
		if len(e) > 8 && e[:8] == "COLUMNS=" {
			cols = e[8:]
		}
		if len(e) > 6 && e[:6] == "LINES=" {
			lines = e[6:]
		}
	}
	if cols != "120" || lines != "30" {
		t.Fatalf("env COLUMNS=%q LINES=%q", cols, lines)
	}
}
