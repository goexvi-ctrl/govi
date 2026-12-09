//go:build darwin || linux

package tcell

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// A fatal signal sent to govi while the screen is up puts the terminal back
// in cooked mode, prints the signal's name and exits 128+signal.
//
// Not on macOS for SIGSEGV, SIGBUS and SIGILL: there kill(2) delivers them
// with a fault's si_code, so the Go runtime takes them for a fault in
// non-Go code and crashes (exit 2) without passing them to os/signal.
// Catching them would mean replacing the runtime's handler again.
func TestEmergencyFatalSignalRestoresTTY(t *testing.T) {
	bin := emergencyTestBinary(t)
	sigs := []syscall.Signal{syscall.SIGFPE, syscall.SIGABRT, syscall.SIGSYS, syscall.SIGXCPU}
	if runtime.GOOS != "darwin" {
		sigs = append(sigs, syscall.SIGSEGV, syscall.SIGBUS, syscall.SIGILL)
	}
	for _, sig := range sigs {
		t.Run(sig.String(), func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "buf.txt")
			if err := os.WriteFile(file, []byte("hello\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			cmd := exec.Command(bin, file)
			cmd.Env = append(os.Environ(), "TERM=xterm", "EXINIT=", "NEXINIT=", "HOME="+dir,
				"LINES=24", "COLUMNS=80", "GOTERM_ORACLE_PRESERVE="+t.TempDir())
			ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 24, Cols: 80})
			if err != nil {
				t.Fatal(err)
			}
			defer ptmx.Close()
			out := &lockedBuffer{}
			go io.Copy(out, ptmx)
			if !waitFor(3*time.Second, func() bool { return strings.Contains(out.String(), "buf.txt") }) {
				t.Fatalf("no screen: %q", out.String())
			}

			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			var werr error
			select {
			case werr = <-done:
			case <-time.After(3 * time.Second):
				cmd.Process.Kill()
				t.Fatal("timeout waiting for the exit")
			}
			var ee *exec.ExitError
			if !errors.As(werr, &ee) || ee.ExitCode() != 128+int(sig) {
				t.Fatalf("exit: %v, want status %d", werr, 128+int(sig))
			}
			if !waitFor(time.Second, func() bool { return strings.Contains(out.String(), fatalSignals[sig]) }) {
				t.Fatalf("no %q in the output", fatalSignals[sig])
			}

			tio, err := unix.IoctlGetTermios(int(ptmx.Fd()), ioctlReadTermios)
			if err != nil {
				t.Fatal(err)
			}
			if tio.Lflag&unix.ICANON == 0 || tio.Lflag&unix.ECHO == 0 {
				t.Fatalf("pty left in raw mode after %v", sig)
			}
		})
	}
}

// A panic while the screen is up leaves the terminal cooked and the panic's
// message and stack trace on it: in the main goroutine through the deferred
// Close (as cmd/govi's run defers it), in another goroutine through
// restoreOnPanic. The child is this test binary on a pty, with a real
// screen (New).
func TestEmergencyPanicRestoresTTY(t *testing.T) {
	if mode := os.Getenv("GOVI_EMERGENCY_CHILD"); mode != "" {
		emergencyChild(mode)
		return
	}
	for _, mode := range []string{"main", "goroutine"} {
		t.Run(mode, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestEmergencyPanicRestoresTTY$")
			cmd.Env = append(os.Environ(), "GOVI_EMERGENCY_CHILD="+mode, "TERM=xterm")
			ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 24, Cols: 80})
			if err != nil {
				t.Fatal(err)
			}
			defer ptmx.Close()
			out := &lockedBuffer{}
			go io.Copy(out, ptmx)
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			var werr error
			select {
			case werr = <-done:
			case <-time.After(5 * time.Second):
				cmd.Process.Kill()
				t.Fatal("timeout waiting for the panic")
			}
			var ee *exec.ExitError
			if !errors.As(werr, &ee) || ee.ExitCode() != 2 {
				t.Fatalf("exit: %v, want status 2", werr)
			}
			if !waitFor(time.Second, func() bool { return strings.Contains(out.String(), "goroutine ") }) {
				t.Fatalf("no stack trace: %q", out.String())
			}
			o := out.String()
			if !strings.Contains(o, "\x1b[?1049h") || !strings.Contains(o, "panic: boom") ||
				strings.LastIndex(o, "\x1b[?1049l") > strings.Index(o, "panic: boom") {
				t.Fatalf("the screen was not left before the panic message: %q", o)
			}
			tio, err := unix.IoctlGetTermios(int(ptmx.Fd()), ioctlReadTermios)
			if err != nil {
				t.Fatal(err)
			}
			if tio.Lflag&unix.ICANON == 0 || tio.Lflag&unix.ECHO == 0 {
				t.Fatal("pty left in raw mode after the panic")
			}
		})
	}
}

func emergencyChild(mode string) {
	f, err := New()
	if err != nil {
		os.Exit(3)
	}
	defer f.Close()
	if err := f.ensureScreen(); err != nil {
		os.Exit(3)
	}
	if mode == "goroutine" {
		go func() {
			defer restoreOnPanic()
			panic("boom")
		}()
		select {}
	}
	panic("boom")
}

// The emergency restore does not take the Go runtime's synchronous signals
// away: a nil pointer and a divide by zero are still panics that recover
// sees. (The C handler it replaced ended the process with _exit(139).)
func TestEmergencyKeepsRuntimePanics(t *testing.T) {
	installEmergencyHandlers()
	defer disarmEmergency()

	var p *struct{ n int }
	zero := 0
	for name, fault := range map[string]func(){
		"nil":    func() { _ = p.n },
		"divide": func() { _ = 1 / zero },
	} {
		var got any
		func() {
			defer func() { got = recover() }()
			fault()
		}()
		if _, ok := got.(runtime.Error); !ok {
			t.Fatalf("%s: recovered %v, want a runtime.Error", name, got)
		}
	}
}

// restoreOnPanic, deferred in a goroutine, puts back the saved modes and
// leaves the alternate screen before the panic goes on.
func TestRestoreOnPanic(t *testing.T) {
	ptmx, tty, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer ptmx.Close()
	if !saveEmergencyTermiosFrom(tty) {
		t.Fatal("modes not saved")
	}
	defer disarmEmergency()
	if _, err := term.MakeRaw(int(tty.Fd())); err != nil {
		t.Fatal(err)
	}
	out := &lockedBuffer{}
	go io.Copy(out, ptmx)

	var got any
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { got = recover() }()
		defer restoreOnPanic()
		panic("boom")
	}()
	<-done
	if got != "boom" {
		t.Fatalf("panic value %v, want boom", got)
	}
	tio, err := unix.IoctlGetTermios(int(tty.Fd()), ioctlReadTermios)
	if err != nil {
		t.Fatal(err)
	}
	if tio.Lflag&unix.ICANON == 0 || tio.Lflag&unix.ECHO == 0 {
		t.Fatal("tty still raw after the panic")
	}
	if !waitFor(time.Second, func() bool { return strings.Contains(out.String(), "\x1b[?1049l") }) {
		t.Fatalf("no exit from the alternate screen: %q", out.String())
	}

	// After a normal close the restore does nothing.
	disarmEmergency()
	emergencyRestore()
}

func waitFor(d time.Duration, cond func() bool) bool {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if cond() {
			return true
		}
	}
	return cond()
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func emergencyTestBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "govi")
	modRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", bin, "./cmd/govi")
	build.Dir = modRoot
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build govi: %v\n%s", err, out)
	}
	return bin
}
