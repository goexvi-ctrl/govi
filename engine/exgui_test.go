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
	e.SetGUIHandoff(func(sessionPath string) error {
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
	e.SetGUIHandoff(func(p string) error {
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
	e.SetGUIHandoff(func(string) error { return nil })
	if err := e.exExecute("gui other.txt"); err == nil {
		t.Error(":gui accepted an argument")
	}
	if e.quit {
		t.Error(":gui quit on a usage error")
	}
}

func TestGuiAbbreviationNeedsThreeLetters(t *testing.T) {
	// :g and :gl are :global; only the full :gui reaches the handoff.
	e, _ := newSessionEngine(t, "alpha\n")
	e.SetGUIHandoff(func(string) error { return nil })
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
	e.SetGUIHandoff(func(p string) error {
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
