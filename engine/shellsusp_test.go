package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// termSuspendStub is a terminal host that can also suspend: the stop is a
// "<stop>" marker in the transcript.
type termSuspendStub struct {
	termStub
	stops int
}

func (f *termSuspendStub) Suspend() error {
	f.stops++
	f.tr.WriteString("<stop>")
	return nil
}

func newTermSuspendEngine(t *testing.T, files ...string) (*Engine, *termSuspendStub, []string) {
	t.Helper()
	dir := t.TempDir()
	var paths []string
	for i, content := range files {
		p := filepath.Join(dir, string(rune('a'+i)))
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	fe := &termSuspendStub{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	if err := e.OpenArgs(paths); err != nil {
		t.Fatal(err)
	}
	e.Resize(9, 60)
	e.exExecute("set shell=/bin/sh")
	return e, fe, paths
}

func fileText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// D362: autowrite never writes a readonly file. nvi's file_aw says "File
// readonly, modifications not auto-written" (M_INFO) and the command it
// guards does not run: ^Z, :stop and :suspend do not stop, :!cmd does not
// run the command (and ex_bang returns at once, with no closing "!" and no
// error), :n does not switch. A forced :stop! skips the autowrite and stops
// without writing. Without readonly, autowrite still writes.
func TestAutowriteReadonlyRefused(t *testing.T) {
	const orig = "abc\n"
	setup := func(t *testing.T) (*Engine, *termSuspendStub, []string) {
		e, fe, paths := newTermSuspendEngine(t, orig, "two\n")
		e.exExecute("set aw ro")
		drive(e, "x")
		return e, fe, paths
	}
	checkRefused := func(t *testing.T, e *Engine, fe *termSuspendStub, path string) {
		t.Helper()
		// The status row ends a message with a period, as nvi's does.
		if strings.TrimSuffix(e.scr.msg, ".") != awReadonlyMsg || e.scr.msgKind != MsgInfo {
			t.Errorf("message %q (kind %v), want %q as M_INFO", e.scr.msg, e.scr.msgKind, awReadonlyMsg)
		}
		if fe.stops != 0 || len(fe.ran) != 0 || fe.leaves != 0 {
			t.Errorf("stops %d ran %q leaves %d: the command ran", fe.stops, fe.ran, fe.leaves)
		}
		if got := fileText(t, path); got != orig {
			t.Errorf("file on disk %q, want it untouched", got)
		}
	}

	t.Run("ctrl-z", func(t *testing.T) {
		e, fe, paths := setup(t)
		e.Input(KeyEvent{Rune: 'z', Mods: ModCtrl})
		checkRefused(t, e, fe, paths[0])
	})
	for _, cmd := range []string{"stop", "suspend", "!touch marker"} {
		t.Run(cmd, func(t *testing.T) {
			e, fe, paths := setup(t)
			drive(e, ":"+cmd+"\r")
			checkRefused(t, e, fe, paths[0])
			if _, err := os.Stat(filepath.Join(filepath.Dir(paths[0]), "marker")); err == nil {
				t.Error("the :! command ran")
			}
		})
	}
	t.Run("next", func(t *testing.T) {
		e, fe, paths := setup(t)
		drive(e, ":n\r")
		checkRefused(t, e, fe, paths[0])
		if e.scr.name != paths[0] {
			t.Errorf("now editing %q, want still %q", e.scr.name, paths[0])
		}
	})
	t.Run("alternate", func(t *testing.T) {
		e, fe, paths := setup(t)
		e.scr.altFile = paths[1]
		e.Input(KeyEvent{Rune: '^', Mods: ModCtrl})
		checkRefused(t, e, fe, paths[0])
	})
	t.Run("ex-bang-no-closing-bang", func(t *testing.T) {
		e, fe, paths := setup(t)
		e.EnterEx()
		out := e.ExFeedLine("!touch marker")
		if strings.Join(out, "|") != awReadonlyMsg {
			t.Errorf("ex output %q, want only %q (no closing !)", out, awReadonlyMsg)
		}
		if len(fe.ran) != 0 || fileText(t, paths[0]) != orig {
			t.Errorf("ran %q, file %q", fe.ran, fileText(t, paths[0]))
		}
	})
	t.Run("batch-bang-goes-on", func(t *testing.T) {
		e, fe, paths := setup(t)
		out, err := e.ExBatchLine("!touch marker")
		if err != nil || len(out) != 0 {
			t.Errorf("batch :! = %q, %v; want no output and no error", out, err)
		}
		if len(fe.ran) != 0 || fileText(t, paths[0]) != orig {
			t.Errorf("ran %q, file %q", fe.ran, fileText(t, paths[0]))
		}
	})
	t.Run("batch-stop-fails-silently", func(t *testing.T) {
		e, fe, paths := setup(t)
		_, err := e.ExBatchLine("stop")
		if err != errQuiet {
			t.Errorf("batch stop error %v, want the silent failure", err)
		}
		if fe.stops != 0 || fileText(t, paths[0]) != orig {
			t.Errorf("stops %d, file %q", fe.stops, fileText(t, paths[0]))
		}
	})
	t.Run("forced-stop", func(t *testing.T) {
		e, fe, paths := setup(t)
		drive(e, ":stop!\r")
		if fe.stops != 1 || fileText(t, paths[0]) != orig {
			t.Errorf("stops %d, file %q; want a stop and no write", fe.stops, fileText(t, paths[0]))
		}
	})
	t.Run("not-readonly-writes", func(t *testing.T) {
		e, fe, paths := newTermSuspendEngine(t, orig)
		e.exExecute("set aw")
		drive(e, "x:stop\r")
		if fe.stops != 1 || fileText(t, paths[0]) != "bc\n" {
			t.Errorf("stops %d, file %q; want the write, then the stop", fe.stops, fileText(t, paths[0]))
		}
	})
}

// D368: in ex mode the autowrite's message is written on the terminal before
// the job stops, as nvi's ex flushes its output before cl_suspend; in vi it
// waits for the return to the screen.
func TestExStopWriteMessageBeforeStop(t *testing.T) {
	e, fe, _ := newTermSuspendEngine(t, "abc\n")
	e.exExecute("set aw")
	drive(e, "x")
	e.EnterEx()
	out := e.ExFeedLine("stop")
	if len(out) != 0 {
		t.Errorf("lines left after the stop: %q", out)
	}
	if got := fe.tr.String(); !strings.HasSuffix(got, ": 1 lines, 3 characters\n<stop>") {
		t.Errorf("terminal %q, want the write message, then the stop", got)
	}

	e, fe, _ = newTermSuspendEngine(t, "abc\n")
	e.exExecute("set aw")
	drive(e, "x:stop\r")
	if got := fe.tr.String(); got != "<stop>" {
		t.Errorf("vi: terminal %q, want only the stop", got)
	}
	if !strings.Contains(e.scr.msg, "1 lines, 3 characters") {
		t.Errorf("vi: status row %q, want the write message", e.scr.msg)
	}
}

// D363, D367: :sh runs "<shell> -i" on the terminal after nvi's newline.
// A shell that fails is reported there with proc_wait's message, naming
// "<shell> -i"; in vi the editor then goes back with no message on the
// status row and no continue prompt. In ex mode the message is the line's
// error, after the same newline (a blank row after ":sh").
func TestShellOnTerminal(t *testing.T) {
	e, fe, _ := newTermStubEngine(t, "abc\n")
	drive(e, ":sh\r")
	// The shell's own output comes between: its prompt, and at the end of
	// its input "exit" (bash) or a newline (dash).
	if got := fe.tr.String(); !strings.HasPrefix(got, "<leave>\n") || !strings.HasSuffix(got, "\n<return>") {
		t.Errorf(":sh (exit 0) terminal %q, want the newline, the shell, the return", got)
	}
	if e.scr.msg != "" {
		t.Errorf(":sh (exit 0) status row %q", e.scr.msg)
	}
	if len(fe.ran) != 1 || fe.ran[0] != "/bin/sh -i" {
		t.Errorf("ran %q, want the shell with -i", fe.ran)
	}

	e, fe, _ = newTermStubEngine(t, "abc\n")
	e.exExecute("set shell=/usr/bin/false")
	drive(e, ":sh\r")
	want := "<leave>\n/usr/bin/false -i: exited with status 1\n<return>"
	if got := fe.tr.String(); got != want {
		t.Errorf(":sh (false) terminal %q, want %q", got, want)
	}
	if e.scr.msg != "" || e.scr.mode != ModeCommand {
		t.Errorf("status row %q, mode %v; want no message, back in vi", e.scr.msg, e.scr.mode)
	}

	e, fe, _ = newTermStubEngine(t, "abc\n")
	fe.stdin = "exit 3\n"
	e.EnterEx()
	out := e.ExFeedLine("sh")
	if strings.Join(out, "|") != "/bin/sh -i: exited with status 3" {
		t.Errorf("ex :sh lines %q", out)
	}
	if got := fe.tr.String(); !strings.HasPrefix(got, "\n") || fe.leaves != 0 {
		t.Errorf("ex :sh terminal %q (leaves %d), want the newline first", got, fe.leaves)
	}
}

// D364: a shell option naming a program that does not exist gives nvi's
// two lines, the child's "Error: execl: <shell>: <strerror>" and proc_wait's
// "<cmd>: exited with status 127", not Go's "fork/exec" text: for :sh (on
// the terminal, no message on the status row), :! (on the terminal, then
// the continue prompt), and in ex mode.
func TestShellMissingProgram(t *testing.T) {
	const sh = "/no/such/sh"
	execl := "Error: execl: " + sh + ": No such file or directory"

	e, fe, _ := newTermStubEngine(t, "abc\n")
	e.exExecute("set shell=" + sh)
	drive(e, ":sh\r")
	want := "<leave>\n" + execl + "\n" + sh + " -i: exited with status 127\n<return>"
	if got := fe.tr.String(); got != want {
		t.Errorf(":sh terminal %q, want %q", got, want)
	}
	if e.scr.msg != "" {
		t.Errorf(":sh status row %q", e.scr.msg)
	}

	fe.tr.Reset()
	fe.keys = []rune{' '}
	drive(e, ":!echo hi\r")
	want = "<leave>\n" + execl + "\necho hi: exited with status 127\n" + promptLastPage + "<return>"
	if got := fe.tr.String(); got != want {
		t.Errorf(":! terminal %q, want %q", got, want)
	}

	e.EnterEx()
	out := e.ExFeedLine("sh")
	if strings.Join(out, "|") != execl+"|"+sh+" -i: exited with status 127" {
		t.Errorf("ex :sh lines %q", out)
	}
	out = e.ExFeedLine("!echo hi")
	if strings.Join(out, "|") != execl+"|echo hi: exited with status 127|!" {
		t.Errorf("ex :! lines %q", out)
	}
}

// D413: a filter whose shell is missing leaves the buffer unchanged, and
// the two messages come in the filter's order: the status-127 line, then
// the execl line. :! keeps execl then status (TestShellMissingProgram).
func TestFilterMissingShellD413(t *testing.T) {
	e, _, _ := newTestEngine(t, "line one\nline two\n")
	e.EnterEx()
	e.SetBatchMode()
	e.SetScriptLine(1)
	if _, err := e.ExBatchLine("set shell=/no/such/sh"); err != nil {
		t.Fatal(err)
	}
	e.SetScriptLine(2)
	out, err := e.ExBatchLine("1!tr a-z A-Z")
	if err != nil {
		t.Fatalf("filter failed the command: %v", err)
	}
	want := "script, 2: tr a-z A-Z: exited with status 127\n" +
		"Error: script, 2: execl: /no/such/sh: No such file or directory"
	if strings.Join(out, "\n") != want {
		t.Fatalf("messages %q, want %q", out, want)
	}
	if got := bufText(e); got != "line one\nline two" {
		t.Fatalf("buffer %q, want both lines", got)
	}
	e.SetScriptLine(3)
	printed, err := e.ExBatchLine("%p")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(printed, "\n") != "line one\nline two" {
		t.Fatalf("%%p %q", printed)
	}

	// The same order on the vi screen.
	e, _, _ = newTestEngine(t, "line one\nline two\n")
	drive(e, ":set shell=/no/such/sh\r")
	drive(e, ":1!tr a-z A-Z\r")
	lines, _, _ := page(e)
	joined := strings.Join(lines, "\n")
	statusAt := strings.Index(joined, "exited with status 127")
	execlAt := strings.Index(joined, "execl:")
	if statusAt < 0 || execlAt < 0 || statusAt > execlAt {
		t.Fatalf("vi messages %q", lines)
	}
	if got := bufText(e); got != "line one\nline two" {
		t.Fatalf("vi buffer %q", got)
	}
}

// D365: with the shell option empty nvi has no shell: :sh, :!, the filters,
// :r ! and :w ! say "No shell edit option specified" and run nothing (:!
// and the filters report it without failing, as ex_bang ignores the
// failure; ex still ends them with "!"), and file names are not expanded
// through the shell (":e f*" edits a file named "f*").
func TestEmptyShellOption(t *testing.T) {
	e, fe, path := newTermStubEngine(t, "abc\n")
	e.exExecute("set shell=")
	for _, keys := range []string{":sh\r", ":!touch marker\r", "!!tr a-z A-Z\r", ":r !echo hi\r", ":w !cat\r"} {
		e.scr.msg = ""
		drive(e, keys)
		if strings.TrimSuffix(e.scr.msg, ".") != noShellMsg {
			t.Errorf("%q: status row %q, want %q", keys, e.scr.msg, noShellMsg)
		}
		drive(e, " ") // a continue prompt (:w !) or nothing
	}
	if len(fe.ran) != 0 || len(fe.reads) != 0 || fe.leaves != 0 {
		t.Errorf("ran %q reads %q leaves %d: something ran", fe.ran, fe.reads, fe.leaves)
	}
	if got := bufText(e); got != "abc" {
		t.Errorf("buffer %q, want it unchanged", got)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "marker")); err == nil {
		t.Error("the :! command ran")
	}

	names, err := e.expandFileArgs("f*")
	if err != nil || strings.Join(names, "|") != "f*" {
		t.Errorf("expandFileArgs(f*) = %q, %v; want the name as it is", names, err)
	}

	e.EnterEx()
	if out := e.ExFeedLine("!echo hi"); strings.Join(out, "|") != noShellMsg+"|!" {
		t.Errorf("ex :! lines %q", out)
	}
	// The filter's autoprint is set "historically, even if the command
	// fails" (nvi ex_bang).
	if out := e.ExFeedLine("1!tr a-z A-Z"); strings.Join(out, "|") != noShellMsg+"|!|abc" {
		t.Errorf("ex :1! lines %q", out)
	}
	if out := e.ExFeedLine("sh"); strings.Join(out, "|") != noShellMsg {
		t.Errorf("ex :sh lines %q", out)
	}
	if _, err := e.ExBatchLine("sh"); err == nil || err.Error() != noShellMsg {
		t.Errorf("batch sh error %v, want %q", err, noShellMsg)
	}
	if out, err := e.ExBatchLine("!echo hi"); err != nil || strings.Join(out, "|") != noShellMsg {
		t.Errorf("batch :! = %q, %v; want the message and no failure", out, err)
	}
	if len(fe.ran) != 0 {
		t.Errorf("ran %q", fe.ran)
	}
}
