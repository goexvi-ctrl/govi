package engine

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// sourceWithin runs cmd on e, failing the test if it has not returned in a
// few seconds (a source read with no bound would not).
func sourceWithin(t *testing.T, e *Engine, cmd string) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- e.exExecute(cmd) }()
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatalf("%s did not return", cmd)
		return nil
	}
}

// D434: :source reads a file as nvi's ex_source does: open, fstat, refuse
// one over a megabyte with ENOMEM, then read st_size bytes and no more. A
// device such as /dev/zero (size 0) is an empty script; a directory's read
// fails and is EIO (D429, from the same code).
func TestSourceReadsStSizeD434(t *testing.T) {
	t.Run("devzero", func(t *testing.T) {
		if _, err := os.Stat("/dev/zero"); err != nil {
			t.Skip("no /dev/zero")
		}
		e := sourceEngine(t, "one\n", "")
		if err := sourceWithin(t, e, "so /dev/zero|set ts=3"); err != nil {
			t.Fatalf(":so /dev/zero: %v", err)
		}
		if ts := e.scr.opts.Int("tabstop"); ts != 3 {
			t.Fatalf("tabstop = %d: the rest of the line did not run", ts)
		}
	})
	t.Run("over-1mb", func(t *testing.T) {
		e := sourceEngine(t, "one\n", "")
		big := strings.Repeat("\" comment\n", (1<<20)/10+1)
		mustDo(t, os.WriteFile(filepath.Join(e.cwd, "big"), []byte(big), 0o644))
		err := sourceWithin(t, e, "so big")
		if want := "Error: big: Cannot allocate memory"; err == nil || err.Error() != want {
			t.Fatalf(":so big: %v, want %q", err, want)
		}
	})
	t.Run("exactly-1mb", func(t *testing.T) {
		e := sourceEngine(t, "one\n", "")
		body := "set ts=3\n" + strings.Repeat("\"", 1<<20-len("set ts=3\n"))
		mustDo(t, os.WriteFile(filepath.Join(e.cwd, "mb"), []byte(body), 0o644))
		if err := sourceWithin(t, e, "so mb"); err != nil {
			t.Fatalf(":so mb: %v", err)
		}
		if ts := e.scr.opts.Int("tabstop"); ts != 3 {
			t.Fatalf("tabstop = %d", ts)
		}
	})
	t.Run("directory", func(t *testing.T) {
		e := sourceEngine(t, "one\n", "")
		mustDo(t, os.Mkdir(filepath.Join(e.cwd, "d"), 0o755))
		err := sourceWithin(t, e, "so d")
		if want := "Error: d: Input/output error"; err == nil || err.Error() != want {
			t.Fatalf(":so d: %v, want %q", err, want)
		}
	})
	t.Run("fifo", func(t *testing.T) {
		// The open waits for a writer, as in nvi; the FIFO's size is 0,
		// so what the writer sends later is not read.
		e := sourceEngine(t, "one\n", "")
		fifo := filepath.Join(e.cwd, "fifo")
		mustDo(t, syscall.Mkfifo(fifo, 0o600))
		go func() {
			w, err := os.OpenFile(fifo, os.O_WRONLY, 0)
			if err != nil {
				return
			}
			time.Sleep(200 * time.Millisecond)
			w.Write([]byte("set ts=3\n"))
			w.Close()
		}()
		if err := sourceWithin(t, e, "so fifo"); err != nil {
			t.Fatalf(":so fifo: %v", err)
		}
		if ts := e.scr.opts.Int("tabstop"); ts != 8 {
			t.Fatalf("tabstop = %d: the FIFO's text was read", ts)
		}
	})
}

// D434: the startup sources read their files through the same code: a
// local .exrc over a megabyte is ENOMEM naming it as opened, and EXINIT's
// :so of /dev/zero is an empty script.
func TestStartupSourceBoundedD434(t *testing.T) {
	t.Run("exrc-over-1mb", func(t *testing.T) {
		dir, _ := startupDir(t)
		big := strings.Repeat("\" comment\n", (1<<20)/10+1)
		mustDo(t, os.WriteFile(filepath.Join(dir, ".exrc"), []byte(big), 0o600))
		t.Setenv("EXINIT", "set exrc")
		e := newBareEngine(t)
		t.Cleanup(func() { e.Close() })
		err := e.LoadStartup()
		if want := "Error: .exrc: Cannot allocate memory"; err == nil || err.Error() != want {
			t.Fatalf("LoadStartup: %v, want %q", err, want)
		}
	})
	t.Run("exinit-devzero", func(t *testing.T) {
		if _, err := os.Stat("/dev/zero"); err != nil {
			t.Skip("no /dev/zero")
		}
		startupDir(t)
		e := loadWith(t, "so /dev/zero|set ts=3")
		if ts := e.scr.opts.Int("tabstop"); ts != 3 {
			t.Fatalf("tabstop = %d", ts)
		}
	})
	t.Run("exinit-directory", func(t *testing.T) {
		startupDir(t)
		t.Setenv("EXINIT", "so /|set ts=3")
		e := newBareEngine(t)
		t.Cleanup(func() { e.Close() })
		if err := e.LoadStartup(); err != nil {
			t.Fatal(err)
		}
		out := strings.Join(e.TakeStartupOutput(), "\n")
		if !strings.Contains(out, "Error: EXINIT, 1: /: Input/output error") {
			t.Fatalf("startup output %q", out)
		}
	})
}
