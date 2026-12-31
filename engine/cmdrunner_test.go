package engine

import (
	"strings"
	"testing"
)

// fakeRunner is a CommandRunner that records its inputs and returns canned
// output, so the routing (not a real shell) is what these tests exercise.
type fakeRunner struct {
	gotCmd, gotStdin, gotCwd string
	stdout, stderr           string
	status                   int
	calls                    int
	running                  func(i int) // the command runs until ^C, calling this
}

func (r *fakeRunner) Run(cmd, stdin, cwd string, cols, rows int, interrupted func() bool) (string, string, int, error) {
	r.calls++
	r.gotCmd, r.gotStdin, r.gotCwd = cmd, stdin, cwd
	if r.running != nil {
		for i := 0; !interrupted(); i++ {
			r.running(i)
		}
		return r.stdout, r.stderr, 130, nil
	}
	return r.stdout, r.stderr, r.status, nil
}

func bufferLines(e *Engine) []string {
	var got []string
	for i := int64(1); i <= e.scr.lineCount(); i++ {
		got = append(got, string(e.scr.lineRunes(i)))
	}
	return got
}

func TestCommandRunnerFiltersRange(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
	e.Resize(10, 40)
	r := &fakeRunner{stdout: "X\nY\n"}
	e.SetCommandRunner(r)

	if err := e.exExecute("1,2!sort"); err != nil {
		t.Fatal(err)
	}
	if r.calls != 1 || r.gotCmd != "sort" {
		t.Fatalf("runner not used: calls=%d cmd=%q", r.calls, r.gotCmd)
	}
	if r.gotStdin != "one\ntwo\n" {
		t.Fatalf("filter stdin = %q, want the addressed lines", r.gotStdin)
	}
	if got := strings.Join(bufferLines(e), " "); got != "X Y three" {
		t.Fatalf("buffer = %q, want the runner output replacing lines 1-2", got)
	}
}

func TestCommandRunnerBangNoRange(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(10, 40)
	r := &fakeRunner{stdout: "a\nb\nc\n"}
	e.SetCommandRunner(r)

	if err := e.exExecute("!echo hi"); err != nil {
		t.Fatal(err)
	}
	if r.calls != 1 || r.gotCmd != "echo hi" {
		t.Fatalf("runner not used for :!cmd: calls=%d cmd=%q", r.calls, r.gotCmd)
	}
	if got := len(e.scr.pendingOutput); got != 3 {
		t.Fatalf("pendingOutput = %v, want 3 lines", e.scr.pendingOutput)
	}
}

func TestCommandRunnerReadFromCommand(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\n")
	e.Resize(10, 40)
	r := &fakeRunner{stdout: "A\nB\n"}
	e.SetCommandRunner(r)

	if err := e.exExecute("1r !seq 2"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(bufferLines(e), " "); got != "one A B two" {
		t.Fatalf("buffer = %q, want the runner output inserted after line 1", got)
	}
}

// A nonzero exit still replaces the filtered lines with the utility's output
// and reports the failure as a message, not a command error (nvi behavior).
func TestCommandRunnerNonzeroExitStillFilters(t *testing.T) {
	e, _, _ := newTestEngine(t, "keep\ngo\n")
	e.Resize(10, 40)
	r := &fakeRunner{stdout: "replaced\n", status: 2}
	e.SetCommandRunner(r)

	if err := e.exExecute("2!false"); err != nil {
		t.Fatalf("nonzero exit should not be a command error: %v", err)
	}
	if got := strings.Join(bufferLines(e), " "); got != "keep replaced" {
		t.Fatalf("buffer = %q, want line 2 replaced despite nonzero exit", got)
	}
	if e.scr.msgKind != MsgError {
		t.Fatalf("expected an error message for the nonzero exit, got kind %v", e.scr.msgKind)
	}
}

// Shell filename expansion (:e */etc., argv_sexp) goes through the runner too.
func TestCommandRunnerShellExpand(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(10, 40)
	r := &fakeRunner{stdout: "a.go b.go\n"}
	e.SetCommandRunner(r)

	got, err := e.shellExpand("echo *.go", e.shellArgv)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "a.go,b.go" {
		t.Fatalf("shellExpand = %v, want [a.go b.go]", got)
	}
	if !strings.Contains(r.gotCmd, "*.go") {
		t.Fatalf("runner cmd = %q, want the echo of the pattern", r.gotCmd)
	}
}

// ^C stops a command in the runner, and leaves the buffer as it was.
func TestCommandRunnerInterrupt(t *testing.T) {
	for _, cmd := range []string{"%!sort", "1r !sort", "!sort", "w !sort", "e *.go", "r `sort`"} {
		e, _, _ := newTestEngine(t, "one\ntwo\n")
		e.Resize(10, 40)
		r := &fakeRunner{stdout: "partial\n"}
		r.running = func(i int) {
			switch i {
			case 3:
				e.Interrupt()
			case 4:
				t.Fatalf("%s: not told of the interrupt", cmd)
			}
		}
		e.SetCommandRunner(r)
		drive(e, ":"+cmd+"\r")
		if r.calls != 1 {
			t.Fatalf("%s: %d calls", cmd, r.calls)
		}
		if got := strings.Join(bufferLines(e), " "); got != "one two" {
			t.Errorf("%s: buffer = %q", cmd, got)
		}
		if e.scr.msg != "Interrupted" {
			t.Errorf("%s: message %q", cmd, e.scr.msg)
		}
		if e.Interrupted() {
			t.Errorf("%s: the interrupt is left for the next command", cmd)
		}
	}
}
