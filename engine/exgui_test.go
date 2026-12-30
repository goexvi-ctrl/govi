package engine

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestGuiWithoutHostReports(t *testing.T) {
	e, _ := newSessionEngine(t, "alpha\n")
	err := e.exExecute("gui")
	if err == nil || !strings.Contains(err.Error(), "No graphical editor") {
		t.Fatalf("err = %v, want a no-GUI report", err)
	}
	if e.quit {
		t.Error(":gui quit the session with nowhere to hand it to")
	}
}

func TestGuiHandsOffSessionAndQuits(t *testing.T) {
	e, path := newSessionEngine(t, "alpha\nbeta\n")
	drive(e, "x") // unwritten change; also starts a recovery file
	e.SyncRecovery()
	recPath := e.scr.recoverPath
	if recPath == "" {
		t.Fatal("expected a recovery file for the modified buffer")
	}

	var got string
	e.SetGUIHandoff(func(sessionPath, _ string) error {
		got = sessionPath
		if _, err := os.Stat(sessionPath); err != nil {
			t.Errorf("session file missing when the host was called: %v", err)
		}
		return nil
	})
	if err := e.exExecute("gui"); err != nil {
		t.Fatalf("gui: %v", err)
	}
	if got == "" {
		t.Fatal("host was never asked to launch the GUI")
	}
	if !e.quit {
		t.Error(":gui did not end the terminal session")
	}
	// The buffer is modified and was never written: the file must be untouched
	// and the changes must be in the session file instead.
	if data, err := os.ReadFile(path); err != nil || string(data) != "alpha\nbeta\n" {
		t.Errorf("file on disk = %q (err %v), want it untouched", data, err)
	}
	s, err := ReadSession(got)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Buffers) != 1 || !s.Buffers[0].Modified || s.Buffers[0].Lines[0] != "lpha" {
		t.Errorf("session buffers = %+v", s.Buffers)
	}
	// The recovery file goes with it: another editor holds these changes now.
	if _, err := os.Stat(recPath); !os.IsNotExist(err) {
		t.Errorf("recovery file %s survived the handoff (err %v)", recPath, err)
	}
	os.Remove(got)
}

func TestGuiHostFailureKeepsSession(t *testing.T) {
	e, _ := newSessionEngine(t, "alpha\n")
	drive(e, "x")
	var sessionPath string
	e.SetGUIHandoff(func(p, _ string) error {
		sessionPath = p
		return fmt.Errorf("GoVi.app not installed")
	})
	err := e.exExecute("gui")
	if err == nil || !strings.Contains(err.Error(), "GoVi.app not installed") {
		t.Fatalf("err = %v, want the host's failure", err)
	}
	if e.quit {
		t.Error("a failed handoff must leave the session running")
	}
	if _, err := os.Stat(sessionPath); !os.IsNotExist(err) {
		t.Errorf("session file %s left behind after a failed handoff", sessionPath)
	}
}

func TestGuiRejectsArguments(t *testing.T) {
	e, _ := newSessionEngine(t, "alpha\n")
	e.SetGUIHandoff(func(string, string) error { return nil })
	if err := e.exExecute("gui other.txt"); err == nil {
		t.Error(":gui accepted an argument")
	}
	if e.quit {
		t.Error(":gui quit on a usage error")
	}
}

func TestGuiWindowArgument(t *testing.T) {
	for _, tt := range []struct{ cmd, want string }{
		{"gui", ""}, {"gui new", "new"}, {"gui front", "front"}, {"gui  pick ", "pick"},
		{"gui n", "new"}, {"gui f", "front"},
	} {
		e, _ := newSessionEngine(t, "alpha\n")
		got := "not called"
		e.SetGUIHandoff(func(p, window string) error {
			got = window
			return os.Remove(p)
		})
		if err := e.exExecute(tt.cmd); err != nil || got != tt.want {
			t.Errorf(":%s went to window %q (err %v), want %q", tt.cmd, got, err, tt.want)
		}
	}
	for _, bad := range []string{"newer", "new front", "x"} {
		e, _ := newSessionEngine(t, "alpha\n")
		e.SetGUIHandoff(func(string, string) error { return nil })
		if err := e.exExecute("gui " + bad); err == nil || e.quit {
			t.Errorf(":gui %s: err %v, quit %v; want a usage error", bad, err, e.quit)
		}
	}
}

func TestGuiAbbreviationNeedsThreeLetters(t *testing.T) {
	// :g and :gl are :global; only the full :gui reaches the handoff.
	e, _ := newSessionEngine(t, "alpha\n")
	e.SetGUIHandoff(func(string, string) error { return nil })
	if err := e.exExecute("gu"); err == nil {
		t.Error(":gu should not resolve to :gui")
	}
	if e.quit {
		t.Error(":gu handed the session off")
	}
}

func TestGuiSessionFileIsPrivate(t *testing.T) {
	e, _ := newSessionEngine(t, "secret\n")
	drive(e, "x")
	var mode os.FileMode
	e.SetGUIHandoff(func(p, _ string) error {
		fi, err := os.Stat(p)
		if err != nil {
			return err
		}
		mode = fi.Mode().Perm()
		os.Remove(p)
		return nil
	})
	if err := e.exExecute("gui"); err != nil {
		t.Fatal(err)
	}
	if mode != 0o600 {
		t.Errorf("session file mode = %o, want 600", mode)
	}
}

func advisoryLocksWork(t *testing.T) bool {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "lock")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	defer os.Remove(f.Name())
	return tryFileLock(f) == lockSuccess
}

func openGuiPeer(t *testing.T, path string) *Engine {
	t.Helper()
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.Resize(10, 40)
	e.exExecute("set recdir=" + t.TempDir())
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestGuiReleasesLockBeforeHandoff(t *testing.T) {
	if !advisoryLocksWork(t) {
		t.Skip("advisory locks are not available")
	}
	e, path := newSessionEngine(t, "alpha\n")
	drive(e, "x") // "lpha", unwritten
	e.SyncRecovery()
	recPath := e.scr.recoverPath
	if recPath == "" || !e.scr.modified {
		t.Fatal("expected a modified buffer with a recovery file")
	}
	if e.scr.lockF == nil {
		t.Fatal("expected the session to hold the advisory lock")
	}

	var sessionPath string
	e.SetGUIHandoff(func(p, _ string) error {
		sessionPath = p
		if _, err := os.Stat(recPath); err != nil {
			t.Errorf("recovery file gone during the handoff: %v", err)
		}
		peer := openGuiPeer(t, path)
		if peer.scr.opts.Bool("readonly") {
			t.Fatalf("file opened read-only during :gui: %s", peer.scr.msg)
		}
		peer.Close()
		return nil
	})
	if err := e.exExecute("gui"); err != nil {
		t.Fatal(err)
	}
	if !e.quit {
		t.Error(":gui did not end the session")
	}
	if e.scr.lockF != nil {
		t.Error("successful :gui kept the advisory lock")
	}
	if !e.scr.modified {
		t.Error(":gui cleared the modified flag")
	}
	if _, err := os.Stat(recPath); !os.IsNotExist(err) {
		t.Errorf("recovery file %s survived the handoff (err %v)", recPath, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "alpha\n" {
		t.Errorf("file on disk = %q (err %v), want it untouched", data, err)
	}
	s, err := ReadSession(sessionPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Buffers) != 1 || !s.Buffers[0].Modified || s.Buffers[0].Lines[0] != "lpha" {
		t.Errorf("session buffers = %+v", s.Buffers)
	}
	os.Remove(sessionPath)
}

func TestGuiHandoffFailureRestoresLock(t *testing.T) {
	if !advisoryLocksWork(t) {
		t.Skip("advisory locks are not available")
	}
	e, path := newSessionEngine(t, "alpha\n")
	drive(e, "x")
	e.SyncRecovery()
	recPath := e.scr.recoverPath

	e.SetGUIHandoff(func(string, string) error {
		peer := openGuiPeer(t, path)
		if peer.scr.opts.Bool("readonly") {
			t.Fatalf("file opened read-only during :gui: %s", peer.scr.msg)
		}
		// Drop the peer's lock before the handoff returns, so the session
		// that stays can take its own lock back.
		peer.Close()
		return fmt.Errorf("open failed")
	})
	err := e.exExecute("gui")
	if err == nil || !strings.Contains(err.Error(), "open failed") {
		t.Fatalf("err = %v, want the handoff failure", err)
	}
	if e.quit {
		t.Error("a failed handoff quit the session")
	}
	if !e.scr.modified {
		t.Error("a failed handoff cleared the modified flag")
	}
	if e.scr.lockF == nil {
		t.Fatal("a failed handoff did not take the advisory lock back")
	}
	if got := recText(t, recPath); got != "lpha" {
		t.Fatalf("recovery text = %q, want %q", got, "lpha")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "alpha\n" {
		t.Errorf("file on disk = %q (err %v), want it untouched", data, err)
	}
	again := openGuiPeer(t, path)
	if !again.scr.opts.Bool("readonly") {
		t.Fatal("the lock was not taken back: a second editor opened the file writable")
	}
	if want := path + " already locked, session is read-only"; len(again.msgQueue) != 1 || again.msgQueue[0].text != want {
		t.Fatalf("messages = %q, want %q", again.msgQueue, want)
	}
}
