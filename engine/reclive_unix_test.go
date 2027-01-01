//go:build unix

package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// secondEngine is another editor with the same recovery directory.
func secondEngine(t *testing.T, recdir string) *Engine {
	t.Helper()
	e, _, _ := newScanEngine(t, 0)
	e.exExecute("set recdir=" + recdir)
	return e
}

func unlink(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

// D634: the recovery file of an editor that is running is not one to recover.
// The file edited is removed here, as its own lock would stop the second
// editor before it looks: a file never written has no lock.
func TestLiveRecoveryFilePassedOver(t *testing.T) {
	e, path, recdir := newRecEngine(t, "one\n")
	drive(e, "x")
	unlink(t, path)
	live := e.scr.recoverPath
	other := secondEngine(t, recdir)
	check := func(when string) {
		t.Helper()
		if !heldByOther(t, live) {
			t.Errorf("%s: not locked", when)
		}
		if rec, _ := other.scanRecovery(path, true); rec != nil {
			t.Errorf("%s: the look on open finds %s", when, rec.path)
		}
		if ents, err := other.ListRecoverable(); err != nil || len(ents) != 0 {
			t.Errorf("%s: -r lists %v, %v", when, ents, err)
		}
		if err := other.Recover(path); err == nil || !strings.Contains(err.Error(), "No files named") {
			t.Errorf("%s: :recover says %v", when, err)
		}
	}
	check("made")
	drive(e, "x")
	e.SyncRecovery() // the file is replaced
	check("synced")

	// Its changes in a snapshot can be recovered, and no more is counted.
	e.exExecute("preserve")
	if err := other.Recover(path); err != nil {
		t.Fatalf("with a snapshot: %v", err)
	}
	if other.scr.recoverPath == live {
		t.Error("recovered the live file, not the snapshot")
	}
	for _, m := range other.recoverMsgs {
		t.Errorf("notice %q", m.text)
	}

	// Renamed for a new name of the buffer.
	g := filepath.Join(filepath.Dir(path), "g.txt")
	e.exExecute("f " + g)
	drive(e, "ix\x1b")
	e.SyncRecovery()
	if e.scr.recoverPath == live {
		t.Fatal("the recovery file was not renamed")
	}
	path, live = g, e.scr.recoverPath
	other = secondEngine(t, recdir)
	if !heldByOther(t, live) {
		t.Error("renamed: not locked")
	}
	if rec, _ := other.scanRecovery(g, false); rec != nil {
		t.Errorf("renamed: found %s", rec.path)
	}

	// The editor ends without a clean exit, as on a hangup.
	e.Close()
	if err := other.Recover(g); err != nil {
		t.Fatalf("after the end of the editor: %v", err)
	}
	if other.scr.recoverPath != live || !heldByOther(t, live) {
		t.Errorf("recovered: path %q, locked %v; want %q, locked", other.scr.recoverPath, heldByOther(t, live), live)
	}
	// Now it is live again, in the editor that recovered it.
	if rec, _ := secondEngine(t, recdir).scanRecovery(g, false); rec != nil {
		t.Errorf("a third editor finds %s", rec.path)
	}
}

// A live recovery file named by its path (D353) is read, and neither :w nor
// :q! in the editor that read it removes it.
func TestLiveRecoveryFileByPath(t *testing.T) {
	for _, end := range []string{"q!", "w", "wq"} {
		e, _, recdir := newRecEngine(t, "one\n")
		drive(e, "x")
		live := e.scr.recoverPath
		other := secondEngine(t, recdir)
		if err := other.exExecute("recover " + live); err != nil {
			t.Fatal(err)
		}
		if got := bufText(other); got != "ne" {
			t.Errorf("recovered %q", got)
		}
		other.exExecute(end)
		if _, err := os.Stat(live); err != nil {
			t.Errorf(":%s removed the recovery file of a running editor: %v", end, err)
		}
	}
}

// The lock goes with the file: on a write, and when a screen leaves it.
func TestLiveRecoveryLockReleased(t *testing.T) {
	e, _, sb, a, _, _ := newSplitRecEngine(t)
	drive(e, "x")
	if sb.recoverF == nil {
		t.Fatal("no lock")
	}
	typeColon(e, "w")
	if sb.recoverF != nil {
		t.Error("a lock is left after :w")
	}
	drive(e, "x")
	x := sb.exf
	typeColon(e, "e! "+a)
	if x.recoverF != nil {
		t.Error("a lock is left after :e!")
	}
}
