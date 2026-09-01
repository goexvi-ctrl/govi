//go:build darwin

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"govi/engine"
)

type consoleFileInfo struct {
	uid uint32
}

func (f consoleFileInfo) Name() string       { return "console" }
func (f consoleFileInfo) Size() int64        { return 0 }
func (f consoleFileInfo) Mode() os.FileMode  { return 0 }
func (f consoleFileInfo) ModTime() time.Time { return time.Time{} }
func (f consoleFileInfo) IsDir() bool        { return false }
func (f consoleFileInfo) Sys() any           { return &syscall.Stat_t{Uid: f.uid} }

func saveGUIHooks(t *testing.T) {
	t.Helper()
	oldStat := osStat
	oldRun := runCommand
	oldFifo := makeWaitFifoFn
	oldWait := waitOnFifo
	t.Cleanup(func() {
		osStat = oldStat
		runCommand = oldRun
		makeWaitFifoFn = oldFifo
		waitOnFifo = oldWait
	})
}

func stubConsoleOwner(t *testing.T, uid uint32) {
	t.Helper()
	osStat = func(name string) (os.FileInfo, error) {
		if name == "/dev/console" {
			return consoleFileInfo{uid: uid}, nil
		}
		return os.Stat(name)
	}
}

func guiHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	return home
}

func launchDir(home string) string {
	return filepath.Join(home, "Library", "Application Support", "GoVi", "launch")
}

func TestRunGUI_waitRequiresFiles(t *testing.T) {
	code := runGUI(false, true, nil)
	if code != 2 {
		t.Fatalf("runGUI(-w, no files) = %d, want 2", code)
	}
}

func TestRunGUI_wrongConsoleUser(t *testing.T) {
	saveGUIHooks(t)
	guiHome(t)
	stubConsoleOwner(t, uint32(os.Getuid())+1)

	file := filepath.Join(t.TempDir(), "file.txt")
	code := runGUI(false, false, []string{file})
	if code != 1 {
		t.Fatalf("runGUI() = %d, want 1", code)
	}
}

func TestRunGUI_openCommandFails(t *testing.T) {
	saveGUIHooks(t)
	guiHome(t)
	stubConsoleOwner(t, uint32(os.Getuid()))
	runCommand = func(cmd string, args ...string) error {
		return errors.New("open failed")
	}

	file := filepath.Join(t.TempDir(), "file.txt")
	code := runGUI(false, false, []string{file})
	if code != 1 {
		t.Fatalf("runGUI() = %d, want 1", code)
	}
}

func TestRunGUI_success(t *testing.T) {
	saveGUIHooks(t)
	home := guiHome(t)
	stubConsoleOwner(t, uint32(os.Getuid()))

	dir := t.TempDir()
	file := filepath.Join(dir, "doc.txt")
	if err := os.WriteFile(file, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	var opened string
	runCommand = func(cmd string, args ...string) error {
		if cmd != "open" || len(args) != 1 {
			t.Fatalf("runCommand(%q, %v)", cmd, args)
		}
		opened = args[0]
		return nil
	}

	code := runGUI(true, false, []string{file})
	if code != 0 {
		t.Fatalf("runGUI() = %d, want 0", code)
	}
	if !strings.HasPrefix(opened, "govi://open?ctx=") {
		t.Fatalf("opened = %q", opened)
	}

	matches, err := filepath.Glob(filepath.Join(launchDir(home), "ctx-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("payload files = %v, want 1", matches)
	}
	body, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, "silent=1\n") {
		t.Fatalf("payload = %q, want silent=1", text)
	}
	if !strings.Contains(text, "file="+file+"\n") {
		t.Fatalf("payload = %q, want file=%s", text, file)
	}
	if !strings.Contains(text, "cwd=") {
		t.Fatalf("payload = %q, want cwd", text)
	}
}

func TestRunGUI_createsMissingFile(t *testing.T) {
	saveGUIHooks(t)
	guiHome(t)
	stubConsoleOwner(t, uint32(os.Getuid()))
	runCommand = func(string, ...string) error { return nil }

	dir := t.TempDir()
	missing := filepath.Join(dir, "new.txt")
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("precondition: %v", err)
	}

	code := runGUI(false, false, []string{missing})
	if code != 0 {
		t.Fatalf("runGUI() = %d, want 0", code)
	}
	if _, err := os.Stat(missing); err != nil {
		t.Fatalf("missing file not created: %v", err)
	}
}

func TestRunGUI_withWait(t *testing.T) {
	saveGUIHooks(t)
	home := guiHome(t)
	stubConsoleOwner(t, uint32(os.Getuid()))

	fifo := filepath.Join(t.TempDir(), "wait.fifo")
	makeWaitFifoFn = func() (string, error) { return fifo, nil }
	waited := false
	waitOnFifo = func(path string) {
		waited = true
		if path != fifo {
			t.Fatalf("waitOnFifo(%q), want %q", path, fifo)
		}
	}
	runCommand = func(string, ...string) error { return nil }

	file := filepath.Join(t.TempDir(), "doc.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	code := runGUI(false, true, []string{file})
	if code != 0 {
		t.Fatalf("runGUI(-w) = %d, want 0", code)
	}
	if !waited {
		t.Fatal("waitOnFifo was not called")
	}

	body, err := os.ReadFile(firstGlob(t, filepath.Join(launchDir(home), "ctx-*")))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "fifo="+fifo+"\n") {
		t.Fatalf("payload = %q, want fifo=%s", body, fifo)
	}
}

func TestRunGUI_noFilesUsesTempBuffer(t *testing.T) {
	saveGUIHooks(t)
	guiHome(t)
	stubConsoleOwner(t, uint32(os.Getuid()))
	runCommand = func(string, ...string) error { return nil }

	code := runGUI(false, false, nil)
	if code != 0 {
		t.Fatalf("runGUI() = %d, want 0", code)
	}
}

func firstGlob(t *testing.T, pattern string) string {
	t.Helper()
	matches, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("glob %q = %v, want 1 match", pattern, matches)
	}
	return matches[0]
}

// writeTestSession builds a session file the way :gui does: an engine with an
// unwritten change, written out to a temp file.
func writeTestSession(t *testing.T, files ...string) (string, *engine.Engine) {
	t.Helper()
	e := engine.New(nullHost{}, engine.Options{})
	e.Resize(10, 40)
	_ = e.RunEx("set recdir=" + t.TempDir())
	if err := e.OpenArgs(files); err != nil {
		t.Fatal(err)
	}
	if len(files) > 0 {
		if err := e.RunEx("s/^/edited /"); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "session.json")
	if err := e.WriteSession(path); err != nil {
		t.Fatal(err)
	}
	return path, e
}

func TestHandoffToGUI_payloadNamesSessionAndFiles(t *testing.T) {
	saveGUIHooks(t)
	home := guiHome(t)
	stubConsoleOwner(t, uint32(os.Getuid()))

	file := filepath.Join(t.TempDir(), "doc.txt")
	if err := os.WriteFile(file, []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	session, _ := writeTestSession(t, file)

	var opened string
	runCommand = func(cmd string, args ...string) error {
		if cmd != "open" || len(args) != 1 {
			t.Fatalf("runCommand(%q, %v)", cmd, args)
		}
		opened = args[0]
		return nil
	}
	if err := handoffToGUI(session); err != nil {
		t.Fatalf("handoffToGUI: %v", err)
	}
	if !strings.HasPrefix(opened, "govi://open?ctx=") {
		t.Fatalf("opened = %q", opened)
	}
	// The session file moved into the app-owned launch dir, out of $TMPDIR.
	if _, err := os.Stat(session); !os.IsNotExist(err) {
		t.Errorf("session file %s left in the temp dir (err %v)", session, err)
	}
	states, _ := filepath.Glob(filepath.Join(launchDir(home), "state-*"))
	if len(states) != 1 {
		t.Fatalf("session files in launch dir = %v, want 1", states)
	}
	ctx, _ := filepath.Glob(filepath.Join(launchDir(home), "ctx-*"))
	if len(ctx) != 1 {
		t.Fatalf("payload files = %v, want 1", ctx)
	}
	body, err := os.ReadFile(ctx[0])
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, "state="+filepath.Base(states[0])+"\n") {
		t.Errorf("payload = %q, want state=%s", text, filepath.Base(states[0]))
	}
	if !strings.Contains(text, "file="+file+"\n") {
		t.Errorf("payload = %q, want file=%s", text, file)
	}
	// The tab to focus is the buffer the user was editing.
	if !strings.Contains(text, "active=0\n") {
		t.Errorf("payload = %q, want active=0", text)
	}
	// The handed-over buffer's unwritten change is in the session, not the file.
	if data, _ := os.ReadFile(file); string(data) != "hi\n" {
		t.Errorf("file on disk = %q, want it untouched", data)
	}
	s, err := engine.ReadSession(states[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Buffers) != 1 || !s.Buffers[0].Modified {
		t.Fatalf("session buffers = %+v", s.Buffers)
	}
}

func TestHandoffToGUI_unnamedBufferGetsTempFile(t *testing.T) {
	saveGUIHooks(t)
	home := guiHome(t)
	stubConsoleOwner(t, uint32(os.Getuid()))
	runCommand = func(string, ...string) error { return nil }

	session, _ := writeTestSession(t) // no file: one unnamed buffer
	if err := handoffToGUI(session); err != nil {
		t.Fatalf("handoffToGUI: %v", err)
	}
	ctx, _ := filepath.Glob(filepath.Join(launchDir(home), "ctx-*"))
	if len(ctx) != 1 {
		t.Fatalf("payload files = %v, want 1", ctx)
	}
	body, _ := os.ReadFile(ctx[0])
	var listed string
	for _, line := range strings.Split(string(body), "\n") {
		if strings.HasPrefix(line, "file=") {
			listed = strings.TrimPrefix(line, "file=")
		}
	}
	if listed == "" {
		t.Fatalf("payload = %q, want a file for the unnamed buffer", body)
	}
	defer os.Remove(listed)
	if base := filepath.Base(listed); !strings.HasPrefix(base, "vi.") {
		t.Errorf("unnamed buffer got %q, want a vi.XXXXXX temp file", listed)
	}
	if _, err := os.Stat(listed); err != nil {
		t.Errorf("temp file for the unnamed buffer not created: %v", err)
	}
}

func TestHandoffToGUI_wrongConsoleUser(t *testing.T) {
	saveGUIHooks(t)
	guiHome(t)
	stubConsoleOwner(t, uint32(os.Getuid())+1)
	runCommand = func(string, ...string) error {
		t.Fatal("must not launch the GUI for another user's session")
		return nil
	}
	session, _ := writeTestSession(t)
	if err := handoffToGUI(session); err == nil {
		t.Error("handoffToGUI accepted a session from another user")
	}
}

func TestHandoffToGUI_openFailureReportsAndCleansUp(t *testing.T) {
	saveGUIHooks(t)
	home := guiHome(t)
	stubConsoleOwner(t, uint32(os.Getuid()))
	runCommand = func(string, ...string) error { return errors.New("boom") }

	session, _ := writeTestSession(t)
	if err := handoffToGUI(session); err == nil {
		t.Fatal("handoffToGUI ignored an open(1) failure")
	}
	left, _ := filepath.Glob(filepath.Join(launchDir(home), "*"))
	if len(left) != 0 {
		t.Errorf("launch dir left holding %v after a failed handoff", left)
	}
}

func TestHandoffToGUI_rejectsJunkSessionFile(t *testing.T) {
	saveGUIHooks(t)
	guiHome(t)
	stubConsoleOwner(t, uint32(os.Getuid()))
	runCommand = func(string, ...string) error {
		t.Fatal("must not launch the GUI without a readable session")
		return nil
	}
	junk := filepath.Join(t.TempDir(), "junk.json")
	if err := os.WriteFile(junk, []byte("not a session"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := handoffToGUI(junk); err == nil {
		t.Error("handoffToGUI accepted a file that is not a session")
	}
}
