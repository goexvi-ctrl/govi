package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"govi/engine"
)

// stubFrontend is a headless editor host for main package tests.
type stubFrontend struct {
	eng    *engine.Engine
	closed bool
}

func (s *stubFrontend) Render(engine.View, engine.ChangeSet) {}
func (s *stubFrontend) Bell()                                {}
func (s *stubFrontend) SetTitle(string)                      {}
func (s *stubFrontend) Close()                               { s.closed = true }
func (s *stubFrontend) Attach(e *engine.Engine)              { s.eng = e }
func (s *stubFrontend) Run()                                 {}

func useStubFrontend() {
	newEditorFrontend = func() (editorHost, error) {
		return &stubFrontend{}, nil
	}
}

// startEngineAs runs the editor to the run loop under progname with a stub
// frontend and returns the attached engine for state assertions.
func startEngineAs(t *testing.T, progname string, args []string) *engine.Engine {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir())
	var eng *engine.Engine
	code, _, stderr := captureRunAs(t, progname, args, func() {
		useStubFrontend()
		runEditor = func(fe editorHost) {
			if s, ok := fe.(*stubFrontend); ok {
				eng = s.eng
			}
		}
	})
	if code != 0 || eng == nil {
		t.Fatalf("runIO as %q = %d (stderr %q), engine %v", progname, code, stderr, eng)
	}
	return eng
}

// TestRun_goexStartsInExMode checks the nvi program-name convention: invoked
// as goex (or ex/nex), the session starts at the ex prompt, and -v forces vi
// mode back on.
func TestRun_goexStartsInExMode(t *testing.T) {
	for _, name := range []string{"goex", "ex", "nex"} {
		if eng := startEngineAs(t, name, []string{"-n"}); !eng.ExActive() {
			t.Errorf("as %q: not in ex mode", name)
		}
	}
	if eng := startEngineAs(t, "govi", []string{"-n"}); eng.ExActive() {
		t.Error("as govi: unexpectedly in ex mode")
	}
	if eng := startEngineAs(t, "goex", []string{"-v", "-n"}); eng.ExActive() {
		t.Error("goex -v: -v should force vi mode")
	}
}

// TestRun_lastModeFlagWins is D181: of -e and -v the last one given wins, as
// each clears the other in nvi's getopt loop (common/main.c).
func TestRun_lastModeFlagWins(t *testing.T) {
	for _, c := range []struct {
		prog string
		args []string
		ex   bool
	}{
		{"govi", []string{"-v", "-e", "-n"}, true},
		{"govi", []string{"-e", "-v", "-n"}, false},
		{"govi", []string{"-nve"}, true},
		{"goex", []string{"-e", "-v", "-n"}, false},
		{"goex", []string{"-v", "-e", "-n"}, true},
	} {
		if eng := startEngineAs(t, c.prog, c.args); eng.ExActive() != c.ex {
			t.Errorf("%s %v: ex mode %v, want %v", c.prog, c.args, eng.ExActive(), c.ex)
		}
	}
}

// TestRun_eFlagStartsInExMode checks -e (start in ex mode) under the normal
// program name.
func TestRun_eFlagStartsInExMode(t *testing.T) {
	if eng := startEngineAs(t, "govi", []string{"-e", "-n"}); !eng.ExActive() {
		t.Error("govi -e: not in ex mode")
	}
}

// writeFixture creates a small numbered-line file for flag tests.
func writeFixture(t *testing.T, lines string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture")
	if err := os.WriteFile(path, []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestRun_readonlyFlagAndViewNames checks -R and the view/nview/goview
// program names set the readonly option (nvi progname handling).
func TestRun_readonlyFlagAndViewNames(t *testing.T) {
	file := writeFixture(t, "one\n")
	for _, c := range []struct {
		prog string
		args []string
	}{
		{"govi", []string{"-R", "-n", file}},
		{"view", []string{"-n", file}},
		{"nview", []string{"-n", file}},
		{"goview", []string{"-n", file}},
	} {
		eng := startEngineAs(t, c.prog, c.args)
		if err := eng.RunEx("w"); err == nil {
			t.Errorf("%s %v: :w succeeded, want readonly refusal", c.prog, c.args)
		}
	}
	eng := startEngineAs(t, "govi", []string{"-n", file})
	if err := eng.RunEx("w"); err != nil {
		t.Errorf("no -R: :w failed: %v", err)
	}
}

// TestRun_secureFlag checks -S disables shell access.
func TestRun_secureFlag(t *testing.T) {
	eng := startEngineAs(t, "govi", []string{"-S", "-n"})
	if err := eng.RunEx("!echo hi"); err == nil {
		t.Error("-S: shell escape was allowed")
	}
}

// TestRun_commandFlag checks -c and the historic +command form run an ex
// command after the file loads.
func TestRun_commandFlag(t *testing.T) {
	file := writeFixture(t, "one\ntwo\nthree\n")
	for _, args := range [][]string{
		{"-n", "-c", "$", file},
		{"-n", "+$", file},
	} {
		eng := startEngineAs(t, "govi", args)
		eng.WithView(func(v engine.View) {
			if v.Cursor().Line != 3 {
				t.Errorf("%v: cursor line %d, want 3 (last line)", args, v.Cursor().Line)
			}
		})
	}
}

// TestRun_windowFlag checks -w records the window size and the first Resize
// applies it to the vi map.
func TestRun_windowFlag(t *testing.T) {
	file := writeFixture(t, "one\ntwo\nthree\n")
	eng := startEngineAs(t, "govi", []string{"-n", "-w", "5", file})
	eng.Resize(24, 80)
	eng.WithView(func(v engine.View) {
		if got := v.Viewport().MapRows; got != 5 {
			t.Errorf("-w 5 after Resize: MapRows = %d, want 5", got)
		}
	})
}

// TestRun_windowFlagNotNumber is D180: a -w size that is not a number does
// not stop the editor; nvi's opts_set message is shown before the first
// screen.
func TestRun_windowFlagNotNumber(t *testing.T) {
	file := writeFixture(t, "one\ntwo\nthree\n")
	for _, size := range []string{"abc", "-3", "3x"} {
		eng := startEngineAs(t, "govi", []string{"-n", "-w", size, file})
		out := eng.TakeStartupOutput()
		want := "set: window option: " + size + " is an illegal number"
		if len(out) != 1 || out[0] != want {
			t.Errorf("-w %s: startup output %q, want %q", size, out, want)
		}
	}
}

// TestRun_tagFlagWithFiles is D179: the -t tag's file is edited first and the
// file arguments follow it in the argument list; :tagpop right after -t is a
// quiet no-op (nvi tagq_push: no file to return to, istmp).
func TestRun_tagFlagWithFiles(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"a.txt": "alpha\nbeta\ngamma\ndelta\nepsilon\n",
		"b.txt": "b1\nb2\nb3\n",
		"tags":  "beeq\tb.txt\t2\ngam\ta.txt\t/^gamma/\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	t.Setenv("EXINIT", "set nolock")
	unsetEnv(t, "NEXINIT")
	t.Setenv("HOME", dir)

	eng := startEngineAs(t, "govi", []string{"-t", "gam", "b.txt"})
	if err := eng.RunEx("n"); err != nil {
		t.Fatalf("-t gam b.txt, :n: %v", err)
	}
	eng.WithView(func(v engine.View) {
		if v.Name() != "b.txt" {
			t.Errorf("-t gam b.txt, :n: in %s, want b.txt", v.Name())
		}
	})

	eng = startEngineAs(t, "govi", []string{"-t", "gam"})
	if err := eng.RunEx("tagpop"); err != nil {
		t.Fatalf("-t gam, :tagpop: %v", err)
	}
	eng.WithView(func(v engine.View) {
		if v.Name() != "a.txt" || v.Cursor().Line != 3 {
			t.Errorf("-t gam, :tagpop: at %s line %d, want a.txt line 3", v.Name(), v.Cursor().Line)
		}
	})
	eng.TakeMessage()
	if err := eng.RunEx("args"); err != nil {
		t.Fatal(err)
	}
	if msg, _ := eng.TakeMessage(); msg != "No file list to display" {
		t.Errorf("-t gam, :args: %q", msg)
	}

	// A tag that is not found leaves the files to be edited as usual, with
	// the error on the first screen's message line, ahead of the file's
	// status line (D430).
	eng = startEngineAs(t, "govi", []string{"-t", "zzz", "b.txt"})
	eng.Resize(23, 80)
	if msg, _ := eng.TakeMessage(); msg != "zzz: tag not found; b.txt: 3 lines, 9 characters" {
		t.Errorf("-t zzz b.txt: message %q", msg)
	}
	eng.WithView(func(v engine.View) {
		if v.Name() != "b.txt" {
			t.Errorf("-t zzz b.txt: in %s", v.Name())
		}
	})
}

// TestRun_commandPastEOF is D173: -c N past the end of the file reports
// nvi's error before the first screen, and the address is not clamped. In
// batch mode the error is a parsing one, so the script runs after it (D320).
func TestRun_commandPastEOF(t *testing.T) {
	file := writeFixture(t, "one\ntwo\nthree\n")
	eng := startEngineAs(t, "govi", []string{"-n", "-c", "99", file})
	if out := eng.TakeStartupOutput(); len(out) != 1 || out[0] != "-c option, 1: Illegal address: only 3 lines in the file" {
		t.Errorf("-c 99: startup output %q", out)
	}
	code, stdout, _ := runBatchIO(t, "ex", []string{"-s", "+99", file}, true, "p\n")
	if code != 0 || stdout != "-c option, 1: Illegal address: only 3 lines in the file\nthree\n" {
		t.Errorf("ex -s +99: code %d stdout %q", code, stdout)
	}
}

// TestRun_tagFlag checks -t starts at the named tag.
func TestRun_tagFlag(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(target, []byte("alpha\nthe tag line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tags := "sym\ttarget.txt\t/^the tag line$/\n"
	if err := os.WriteFile(filepath.Join(dir, "tags"), []byte(tags), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	eng := startEngineAs(t, "govi", []string{"-n", "-t", "sym"})
	eng.WithView(func(v engine.View) {
		if v.Name() != "target.txt" || v.Cursor().Line != 2 {
			t.Errorf("-t sym: at %s line %d, want target.txt line 2", v.Name(), v.Cursor().Line)
		}
	})
}

// runBatchIO runs a batch invocation (no frontend hooks needed: batch mode
// builds its own nullHost) and returns exit code, stdout, stderr.
func runBatchIO(t *testing.T, progname string, args []string, scripted bool, script string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := runIO(progname, args, scripted, strings.NewReader(script), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// TestRun_exBatchMode checks -s: the ex script on stdin runs headlessly (nvi
// ex batch mode) and edits the file.
func TestRun_exBatchMode(t *testing.T) {
	file := writeFixture(t, "one\ntwo\n")
	code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, true,
		"%s/one/ONE/\n1p\nwq\n")
	if code != 0 {
		t.Fatalf("goex -s = %d, stderr %q", code, stderr)
	}
	// Only :1p's output appears: load/write messages are suppressed (nvi
	// SC_EX_SILENT).
	if stdout != "ONE\n" {
		t.Errorf("batch stdout = %q, want only the :1p line", stdout)
	}
	got, err := os.ReadFile(file)
	if err != nil || string(got) != "ONE\ntwo\n" {
		t.Errorf("file after batch = %q, %v; want substituted content", got, err)
	}
}

// TestRun_exBatchAbortsOnError checks nvi's script semantics: the first
// failing command reports "script, N:" and aborts with exit 1, without
// running the rest of the script.
func TestRun_exBatchAbortsOnError(t *testing.T) {
	file := writeFixture(t, "a\n")
	code, stdout, _ := runBatchIO(t, "goex", []string{"-s", file}, true,
		"notacommand\ns/a/X/\nwq\n")
	if code != 1 {
		t.Fatalf("bad script exit = %d, want 1", code)
	}
	if !strings.Contains(stdout, "script, 1:") {
		t.Errorf("stdout = %q, want a script, 1: error", stdout)
	}
	if got, _ := os.ReadFile(file); string(got) != "a\n" {
		t.Errorf("file = %q; the script should have aborted before s/// and wq", got)
	}
}

// TestRun_exBatchBangNoRange covers D103: a :! with no range in batch mode
// gives the utility the editor's stdin (nvi ex_exec_proc), so !! repeating a
// filter command (tr, which reads its input) completes instead of waiting on
// a pty nobody types on. Its stdout joins the script output.
func TestRun_exBatchBangNoRange(t *testing.T) {
	file := writeFixture(t, "one\ntwo\nthree\nfour\n")
	type result struct {
		code           int
		stdout, stderr string
	}
	done := make(chan result, 1)
	go func() {
		code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, true,
			"2,3!tr a-z A-Z\n!!\n!echo hi\n%p\n")
		done <- result{code, stdout, stderr}
	}()
	select {
	case r := <-done:
		if r.code != 0 {
			t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
		}
		if want := "hi\none\nTWO\nTHREE\nfour\n"; r.stdout != want {
			t.Errorf("stdout = %q, want %q", r.stdout, want)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("batch !! did not complete")
	}
}

// TestRun_exBatchBangStatusPrefix covers D198: a :! utility that exits
// nonzero is reported as an error message, which nvi's msgq starts with the
// script position ("script, N: " or the :source'd file's "name, N: "), and
// the script goes on (ex_bang does not fail).
func TestRun_exBatchBangStatusPrefix(t *testing.T) {
	file := writeFixture(t, "a\nb\n")
	src := filepath.Join(filepath.Dir(file), "s.ex")
	if err := os.WriteFile(src, []byte("1p\n!false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, true,
		"1\n!false\nso "+src+"\n!false\n")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	want := "a\n" +
		"script, 2: false: exited with status 1\n" +
		"a\n" +
		src + ", 2: false: exited with status 1\n" +
		"script, 4: false: exited with status 1\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

// TestRun_exBatchSourceError: a failure inside a :source'd file is reported
// at that file's line ("s.ex, 2: ..."), not as "script, N:", and aborts.
func TestRun_exBatchSourceError(t *testing.T) {
	file := writeFixture(t, "a\nb\nc\n")
	src := filepath.Join(filepath.Dir(file), "s.ex")
	if err := os.WriteFile(src, []byte("1d\nbogus\n1d\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ := runBatchIO(t, "goex", []string{"-s", file}, true,
		"so "+src+"\n%p\n")
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	// nvi: the rest of the file is discarded, and that is reported too.
	if want := src + ", 2: The bogus command is unknown\n" +
		src + ", 2: Ex command failed: pending commands discarded\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

// TestRun_scriptedStdinImpliesBatch checks nvi's G_SCRIPTED rule: in ex mode a
// redirected stdin batches even without -s.
func TestRun_scriptedStdinImpliesBatch(t *testing.T) {
	file := writeFixture(t, "alpha\n")
	code, _, stderr := runBatchIO(t, "goex", []string{file}, true, "s/alpha/beta/\nwq\n")
	if code != 0 {
		t.Fatalf("scripted goex = %d, stderr %q", code, stderr)
	}
	if got, _ := os.ReadFile(file); string(got) != "beta\n" {
		t.Errorf("file after scripted batch = %q, want beta", got)
	}
}

// TestRun_batchOnlyForEx checks nvi's rule that -s is only applicable to ex.
func TestRun_batchOnlyForEx(t *testing.T) {
	code, _, stderr := runBatchIO(t, "govi", []string{"-s"}, false, "q\n")
	if code != 1 || !strings.Contains(stderr, "only applicable to ex") {
		t.Errorf("govi -s: code %d stderr %q", code, stderr)
	}
}

// TestRun_noFileOpensTempBuffer checks that govi with no file edits a throwaway
// temp buffer (like nvi), not an empty unnamed one.
func TestRun_noFileOpensTempBuffer(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	var eng *engine.Engine
	code, _, _ := captureRun(t, []string{"-n"}, func() {
		useStubFrontend()
		runEditor = func(fe editorHost) {
			if s, ok := fe.(*stubFrontend); ok {
				eng = s.eng
			}
		}
	})
	if code != 0 {
		t.Fatalf("run() = %d, want 0", code)
	}
	if eng == nil || !eng.IsTemporary() {
		t.Fatal("no-file invocation should open a temporary buffer")
	}
}

// TestRun_exBatchStartsOnLastLine covers D174: a batch script starts on the
// last line of the file (nvi common/exf.c file_cinit), so a command with no
// address acts there, not on line 1.
func TestRun_exBatchStartsOnLastLine(t *testing.T) {
	file := writeFixture(t, "one\ntwo\nthree\n")
	code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, true,
		".=\np\ns/three/3/\nwq\n")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if stdout != "3\nthree\n" {
		t.Errorf("stdout = %q, want the last line's number and text", stdout)
	}
	if got, _ := os.ReadFile(file); string(got) != "one\ntwo\n3\n" {
		t.Errorf("file = %q, want the last line substituted", got)
	}
	// A bare <enter> past the end is an error that stops the script.
	file = writeFixture(t, "one\n")
	code, stdout, _ = runBatchIO(t, "goex", []string{"-s", file}, true, "\n1d\nwq\n")
	if code != 1 || stdout != "script, 1: Illegal address: only 1 lines in the file\n" {
		t.Errorf("enter at EOF: code %d stdout %q", code, stdout)
	}
	if got, _ := os.ReadFile(file); string(got) != "one\n" {
		t.Errorf("file = %q; the script should have stopped", got)
	}
}

// TestRun_commandFlagRunsOnLastLine covers D172: -c runs with the current
// line at the last line, so s/one/ONE/ (line 1 only) fails instead of editing
// line 1; in batch mode the failure is printed and ends the session before
// the script, as in nvi (D320), with status 1 where nvi's is 0 (kept, user
// 2026-12-07).
func TestRun_commandFlagRunsOnLastLine(t *testing.T) {
	file := writeFixture(t, "one\ntwo\nthree\n")
	code, stdout, _ := runBatchIO(t, "goex", []string{"-s", "-c", "s/one/ONE/", file}, true, "wq\n")
	if code != 1 || !strings.HasPrefix(stdout, "-c option, 1: ") {
		t.Errorf("-c s/one/ONE/: code %d stdout %q; want a -c option, 1: error", code, stdout)
	}
	if got, _ := os.ReadFile(file); string(got) != "one\ntwo\nthree\n" {
		t.Errorf("file = %q; want it untouched", got)
	}
	code, stdout, _ = runBatchIO(t, "goex", []string{"-s", "-c", "2d", file}, true, ".=\n1d\nwq\n")
	if code != 0 || stdout != "2\n" {
		t.Errorf("-c 2d: code %d stdout %q", code, stdout)
	}
	if got, _ := os.ReadFile(file); string(got) != "three\n" {
		t.Errorf("file = %q, want three", got)
	}

	// In vi mode the command also starts on the last line.
	file = writeFixture(t, "one\ntwo\nthree\n")
	eng := startEngineAs(t, "govi", []string{"-n", "-c", "s/one/ONE/", file})
	eng.WithView(func(v engine.View) {
		if v.Cursor().Line != 3 || string(v.Line(1).Text) != "one" {
			t.Errorf("vi -c s/one/ONE/: line %d, line 1 %q", v.Cursor().Line, v.Line(1).Text)
		}
	})
	if out := eng.TakeStartupOutput(); len(out) != 1 || !strings.HasPrefix(out[0], "-c option, 1: ") {
		t.Errorf("startup output = %q, want the -c error for the Press Enter pause", out)
	}

	// -e: ex mode starts on the last line too.
	eng = startEngineAs(t, "govi", []string{"-n", "-e", file})
	eng.WithView(func(v engine.View) {
		if v.Cursor().Line != 3 {
			t.Errorf("-e: start line %d, want 3", v.Cursor().Line)
		}
	})
}

// TestRun_exBatchKeepsCR covers D096 in batch mode: a CR before the newline
// is part of the script line, as in nvi, so an unclosed :s replacement that
// ends in one splits the line (bufio.ScanLines would drop it).
func TestRun_exBatchKeepsCR(t *testing.T) {
	file := writeFixture(t, "beta two\nzeta six\n")
	code, stdout, stderr := runBatchIO(t, "goex", []string{"-s", file}, true,
		"g/e/s/e/\r\n.=\nwq\n")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if stdout != "3\n" {
		t.Errorf("stdout = %q, want 3", stdout)
	}
	if got, _ := os.ReadFile(file); string(got) != "b\nta two\nz\nta six\n" {
		t.Errorf("file = %q, want each line split at its first e", got)
	}
}

// A system error in a batch script keeps its "Error: " ahead of the script
// position, as nvi's M_SYSERR does: "Error: script, 1: f: Not a directory".
func TestRun_exBatchSysErrPrefix(t *testing.T) {
	file := writeFixture(t, "a\n")
	code, stdout, _ := runBatchIO(t, "goex", []string{"-s", file}, true, "cd %\n")
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if want := "Error: script, 1: " + file + ": Not a directory\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

// TestRun_startupEditsFirstFile is D388: a startup command that edits a file
// (EXINIT 'e g.txt', 'n g.txt', 'tag foo') makes it the first file, and the
// file arguments come after it, as in nvi's main; the -c command runs on it.
func TestRun_startupEditsFirstFile(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"f.txt": "one\ntwo\n",
		"g.txt": "gg1\ngg2\n",
		"tags":  "foo\tg.txt\t/^gg2$/\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	unsetEnv(t, "NEXINIT")
	t.Setenv("HOME", dir)
	for _, c := range []struct {
		exinit string
		args   []string
		want   string // :args
	}{
		{"e g.txt", []string{"f.txt"}, "[g.txt] f.txt"},
		{"n g.txt", []string{"f.txt"}, "[g.txt] f.txt"},
		{"tag foo", []string{"f.txt"}, "[g.txt] f.txt"},
		{"e g.txt", nil, "No file list to display"},
		{"n g.txt f.txt", nil, "[g.txt] f.txt"},
	} {
		t.Setenv("EXINIT", "set nolock|"+c.exinit)
		eng := startEngineAs(t, "govi", c.args)
		eng.WithView(func(v engine.View) {
			if v.Name() != "g.txt" || v.Cursor().Line != 2 {
				t.Errorf("%q %q: at %s line %d, want g.txt line 2", c.exinit, c.args, v.Name(), v.Cursor().Line)
			}
		})
		eng.TakeMessage()
		if err := eng.RunEx("args"); err != nil {
			t.Fatal(err)
		}
		if msg, _ := eng.TakeMessage(); msg != c.want {
			t.Errorf("%q %q: :args %q, want %q", c.exinit, c.args, msg, c.want)
		}
	}
	// The -c command runs on the file the startup edited.
	t.Setenv("EXINIT", "set nolock|e g.txt")
	eng := startEngineAs(t, "govi", []string{"-c", "1", "f.txt"})
	eng.WithView(func(v engine.View) {
		if v.Name() != "g.txt" || v.Cursor().Line != 1 {
			t.Errorf("-c 1: at %s line %d, want g.txt line 1", v.Name(), v.Cursor().Line)
		}
	})
}

// TestRun_lispFlagMessage is D247 and D398: -l sets lisp, whose "not
// implemented" message is written at once, ahead of all other startup output,
// in ex and in vi, and also when a startup command quits.
func TestRun_lispFlagMessage(t *testing.T) {
	const msg = "The lisp option is not implemented\n"
	f := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(f, []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		prog string
		args []string
		want string
	}{
		{"goex", []string{"-l", "-n"}, msg},
		{"govi", []string{"-l", "-n"}, msg},
		{"govi", []string{"-l", "-n", "-c", "set ts?|q", f}, msg + "tabstop=8\n"},
		{"govi", []string{"-n"}, ""},
	} {
		t.Setenv("TMPDIR", t.TempDir())
		code, stdout, stderr := captureRunAs(t, c.prog, c.args, func() {
			useStubFrontend()
			runEditor = func(editorHost) {}
		})
		if code != 0 || stdout != c.want {
			t.Errorf("%s %q = %d, stdout %q, want %q (stderr %q)", c.prog, c.args, code, stdout, c.want, stderr)
		}
	}
}
