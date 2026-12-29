package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Save is :w: it refuses a read-only file, as Cmd-S in GoVi.app must.
func TestSaveRefusesReadonly(t *testing.T) {
	e, _, path := newTestEngine(t, "hello\n")
	drive(e, "x")
	if err := e.exExecute("set readonly"); err != nil {
		t.Fatal(err)
	}
	err := e.Save("")
	if err == nil || !strings.HasPrefix(err.Error(), "Read-only file, not written") {
		t.Fatalf("Save of a read-only file: %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != "hello\n" {
		t.Fatalf("the refused Save wrote %q", data)
	}
	if !e.scr.modified {
		t.Fatal("the refused Save cleared the modified flag")
	}
}

// Save is :w: after :f gave the buffer the name of a file that exists, it
// does not write over that file.
func TestSaveRefusesRenamedOverExisting(t *testing.T) {
	e, _, path := newTestEngine(t, "hello\n")
	other := filepath.Join(filepath.Dir(path), "other.txt")
	if err := os.WriteFile(other, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("file " + other); err != nil {
		t.Fatal(err)
	}
	err := e.Save("")
	if err == nil || !strings.Contains(err.Error(), "exists, not written") {
		t.Fatalf("Save over an existing file after :f: %v", err)
	}
	if data, _ := os.ReadFile(other); string(data) != "keep\n" {
		t.Fatalf("the refused Save wrote %q", data)
	}
	// A name with no file behind it is written, as :w writes it.
	fresh := filepath.Join(filepath.Dir(path), "fresh.txt")
	if err := e.exExecute("file " + fresh); err != nil {
		t.Fatal(err)
	}
	if err := e.Save(""); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(fresh); string(data) != "hello\n" {
		t.Fatalf("fresh.txt = %q", data)
	}
}

// closeFiles walks the close check, saving the files named in save.
func closeFiles(t *testing.T, e *Engine, save map[string]bool) []UnsavedFile {
	t.Helper()
	var got []UnsavedFile
	e.CloseCheckBegin()
	for {
		f, ok := e.CloseCheckNext()
		if !ok {
			return got
		}
		got = append(got, f)
		if save[filepath.Base(f.Name)] {
			if err := e.CloseCheckSave(""); err != nil {
				t.Fatalf("CloseCheckSave %s: %v", f.Name, err)
			}
		}
	}
}

// The close check covers every screen, not the active one alone: a modified
// buffer in another split or in the background is asked about too.
func TestCloseCheckCoversEveryScreen(t *testing.T) {
	e, _, path := newTestEngine(t, "one\n")
	e.Resize(24, 80)
	dir := filepath.Dir(path)
	two, three := filepath.Join(dir, "two.txt"), filepath.Join(dir, "three.txt")
	for _, p := range []string{two, three} {
		if err := os.WriteFile(p, []byte("text\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if e.Unsaved() {
		t.Fatal("Unsaved with nothing changed")
	}
	// three.txt: changed, then put in the background.
	if err := e.exExecute("Edit " + three); err != nil {
		t.Fatal(err)
	}
	drive(e, "x")
	if err := e.exExecute("bg"); err != nil {
		t.Fatal(err)
	}
	// two.txt: changed in a split, which is then left for f.txt.
	if err := e.exExecute("Edit " + two); err != nil {
		t.Fatal(err)
	}
	drive(e, "x")
	drive(e, "\x17") // ^W: to the other screen
	if got := filepath.Base(e.scr.name); got != "f.txt" {
		t.Fatalf("active screen is %s, want f.txt", got)
	}
	if e.scr.modified {
		t.Fatal("f.txt is modified")
	}
	if !e.Unsaved() {
		t.Fatal("Unsaved misses the changes in the other screens")
	}

	got := closeFiles(t, e, map[string]bool{"three.txt": true})
	if len(got) != 2 {
		t.Fatalf("asked about %d files, want 2: %+v", len(got), got)
	}
	if filepath.Base(got[0].Name) != "two.txt" || got[0].Background {
		t.Fatalf("first file = %+v, want two.txt, displayed", got[0])
	}
	if filepath.Base(got[1].Name) != "three.txt" || !got[1].Background {
		t.Fatalf("second file = %+v, want three.txt, background", got[1])
	}
	// The displayed file was made the active screen; the background one was
	// written where it is.
	if filepath.Base(e.scr.name) != "two.txt" {
		t.Fatalf("active screen is %s, want two.txt", e.scr.name)
	}
	if len(e.bg) != 1 || len(e.screens) != 2 {
		t.Fatalf("screens moved: %d displayed, %d background", len(e.screens), len(e.bg))
	}
	if data, _ := os.ReadFile(three); string(data) != "ext\n" {
		t.Fatalf("three.txt = %q, want it written", data)
	}
	if data, _ := os.ReadFile(two); string(data) != "text\n" {
		t.Fatalf("two.txt = %q, want it left alone", data)
	}
	// two.txt is still unsaved; a second walk asks about it alone.
	if got := closeFiles(t, e, nil); len(got) != 1 || filepath.Base(got[0].Name) != "two.txt" {
		t.Fatalf("second walk = %+v", got)
	}
}

// Two screens on one file are one file to ask about.
func TestCloseCheckSharedFileOnce(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\n")
	e.Resize(24, 80)
	if err := e.exExecute("Edit"); err != nil {
		t.Fatal(err)
	}
	drive(e, "x")
	if got := closeFiles(t, e, nil); len(got) != 1 {
		t.Fatalf("asked %d times about one file: %+v", len(got), got)
	}
}

func TestFilePathFollowsEdit(t *testing.T) {
	e, _, path := newTestEngine(t, "one\n")
	other := filepath.Join(filepath.Dir(path), "other.txt")
	if err := os.WriteFile(other, []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := e.FilePath(); got != path {
		t.Fatalf("FilePath = %q, want %q", got, path)
	}
	if err := e.exExecute("edit " + other); err != nil {
		t.Fatal(err)
	}
	if got := e.FilePath(); got != other {
		t.Fatalf("FilePath after :e = %q, want %q", got, other)
	}
	if e.HasFile(path, false) {
		t.Fatal("HasFile still reports the file :e left")
	}
	if !e.HasFile(other, false) {
		t.Fatal("HasFile misses the file being edited")
	}
	// A file in another displayed screen is open, and ShowFile goes to it.
	e.Resize(24, 80)
	if err := e.exExecute("Edit " + path); err != nil {
		t.Fatal(err)
	}
	e.ShowFile(other)
	if got := e.FilePath(); got != other {
		t.Fatalf("FilePath after ShowFile = %q, want %q", got, other)
	}
	// A file in a background screen is still open.
	e.ShowFile(path)
	if err := e.exExecute("bg"); err != nil {
		t.Fatal(err)
	}
	if got := e.FilePath(); got != other {
		t.Fatalf("FilePath after :bg = %q, want %q", got, other)
	}
	if !e.HasFile(path, false) || !e.HasFile(other, false) {
		t.Fatalf("HasFile: %v %v, want both", e.HasFile(path, false), e.HasFile(other, false))
	}
}

// A file waiting in the argument list is not being edited, but :n will reach
// it: a `govi -G` on it still waits (HasFile with pending).
func TestHasFilePending(t *testing.T) {
	e, _, path := newTestEngine(t, "one\n")
	next := filepath.Join(filepath.Dir(path), "next.txt")
	if err := os.WriteFile(next, []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.FollowStartupFile([]string{next})
	if e.HasFile(next, false) {
		t.Fatal("HasFile takes a file in the argument list for one being edited")
	}
	if !e.HasFile(next, true) {
		t.Fatal("HasFile with pending misses the argument list")
	}
	if err := e.exExecute("next"); err != nil {
		t.Fatal(err)
	}
	if !e.HasFile(next, false) || e.HasFile(path, true) {
		t.Fatalf("after :n: next %v, first %v", e.HasFile(next, false), e.HasFile(path, true))
	}
}
