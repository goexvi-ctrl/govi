package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const recoveryNotice = "recovery file exists; use :recover % to restore it"

// D352: a file that was never written has a recovery file too when its editor
// is lost, and the next open of that name says so, as for one that exists.
func TestOpenNewFileRecoveryCheck(t *testing.T) {
	e, _, recdir := newScanEngine(t, 0)
	path := filepath.Join(t.TempDir(), "new.txt")
	if msg := openMsg(t, e, path); !strings.Contains(msg, "new file") {
		t.Fatalf("with nothing to recover: %q", msg)
	}
	drive(e, "ilost\x1b")
	e.SyncRecovery()
	if left, _ := filepath.Glob(filepath.Join(recdir, "recover.new.txt.*")); len(left) != 1 {
		t.Fatalf("recovery files %q", left)
	}

	// As after a crash: another editor, and no file.
	crash(e)
	e2, _, _ := newScanEngine(t, 0)
	e2.exExecute("set recdir=" + recdir)
	if msg := openMsg(t, e2, path); !strings.Contains(msg, recoveryNotice) {
		t.Errorf("message %q, want the recovery notice", msg)
	}
	typeColon(e2, "recover %")
	if got := screenText(e2.scr); got != "lost" {
		t.Errorf("recovered %q", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the look made the file: %v", err)
	}

	e3, _, _ := newScanEngine(t, 0)
	e3.exExecute("set recdir=" + recdir)
	e3.SetRecoveryCheck(false)
	if msg := openMsg(t, e3, path); !strings.Contains(msg, "new file") {
		t.Errorf("with the check off: %q", msg)
	}
}

// The same in a new screen, but not for the recovery file of a new file that
// another screen shows.
func TestSplitNewFileRecoveryCheck(t *testing.T) {
	for _, cmd := range []string{"E ", "vs ", "N "} {
		e, _, recdir := newScanEngine(t, 0)
		dir := t.TempDir()
		openMsg(t, e, writeTemp(t, dir, "f.txt", "aaa\n"))
		e.Resize(24, 200)
		b := filepath.Join(dir, "new.txt")
		writeRecFile(t, recdir, "recover.new.txt.1", b, "x\n")
		typeColon(e, cmd+b)
		if !strings.Contains(e.scr.msg, recoveryNotice) {
			t.Errorf(":%s message %q, want the recovery notice", cmd, e.scr.msg)
		}

		e, _, _ = newScanEngine(t, 0)
		openMsg(t, e, b)
		e.Resize(24, 200)
		drive(e, "ix\x1b")
		e.SyncRecovery()
		typeColon(e, cmd+b)
		if strings.Contains(e.scr.msg, recoveryNotice) {
			t.Errorf(":%s warned of the open file's own recovery file: %q", cmd, e.scr.msg)
		}
	}
}
