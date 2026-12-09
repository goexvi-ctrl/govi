package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun_help(t *testing.T) {
	code, _, _ := captureRun(t, []string{"-h"}, nil)
	if code != 0 {
		t.Fatalf("run(-h) = %d, want 0", code)
	}
}

// TestRun_unknownFlag is D182: a bad option exits 1 with getopt's message
// and nvi's two-line usage (cl_usage), not the full help.
func TestRun_unknownFlag(t *testing.T) {
	code, _, stderr := captureRun(t, []string{"-Z", "a.txt"}, nil)
	if code != 1 {
		t.Fatalf("run(-Z) = %d, want 1", code)
	}
	want := "govi: illegal option -- Z\n" + usageText
	if stderr != want {
		t.Fatalf("stderr = %q, want %q", stderr, want)
	}
}

// TestRun_wFlagRemoved pins that the old boolean -w (GUI wait, renamed -G) is
// gone: nvi spells -w as "-w size" and the letter must stay free for that.
func TestRun_wFlagRemoved(t *testing.T) {
	for _, flag := range []string{"w", "c", "t"} {
		code, _, stderr := captureRun(t, []string{"-" + flag}, nil)
		if code != 1 {
			t.Fatalf("run(-%s) = %d, want 1", flag, code)
		}
		if want := "govi: option requires an argument -- " + flag + "\n" + usageText; stderr != want {
			t.Fatalf("stderr = %q, want %q", stderr, want)
		}
	}
}

// TestRun_guiDelegatesToLauncher checks that -G implies the GUI launch (no -g
// needed) with wait set.
func TestRun_guiDelegatesToLauncher(t *testing.T) {
	var gotSilent, gotWait bool
	var gotFiles []string
	code, _, _ := captureRun(t, []string{"-G", "-n", "a", "b"}, func() {
		launchGUI = func(silent, wait bool, files []string) int {
			gotSilent, gotWait = silent, wait
			gotFiles = append([]string(nil), files...)
			return 0
		}
	})
	if code != 0 {
		t.Fatalf("run(-G) = %d, want 0", code)
	}
	if !gotSilent || !gotWait || len(gotFiles) != 2 || gotFiles[0] != "a" || gotFiles[1] != "b" {
		t.Fatalf("launchGUI(silent=%v wait=%v files=%v)", gotSilent, gotWait, gotFiles)
	}
}

// TestRun_flagConflicts checks the nvi argument-consistency errors, which
// exit 1 (common/main.c), including a second -t (D179).
func TestRun_flagConflicts(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-c", "q", "-c", "wq"}, "govi: only one -c command may be specified.\n"},
		{[]string{"-r", "-t", "x"}, "govi: only one of -r and -t may be specified.\n"},
		{[]string{"-t", "x", "-r"}, "govi: only one of -r and -t may be specified.\n"},
		{[]string{"-t", "gam", "-t", "beeq"}, "govi: only one tag file may be specified.\n"},
		{[]string{"-tgam", "-tbeeq", "a.txt"}, "govi: only one tag file may be specified.\n"},
	} {
		code, _, stderr := captureRun(t, c.args, nil)
		if code != 1 || stderr != c.want {
			t.Errorf("%v: code %d stderr %q, want 1 %q", c.args, code, stderr, c.want)
		}
	}
}

// TestScanFlags pins the getopt walk that finds the last of -e / -v and
// counts -t options.
func TestScanFlags(t *testing.T) {
	for _, c := range []struct {
		args []string
		mode byte
		tags int
	}{
		{[]string{"-v", "-e", "a"}, 'e', 0},
		{[]string{"-e", "-v", "a"}, 'v', 0},
		{[]string{"-ve"}, 'e', 0},
		{[]string{"-c", "-e", "-v"}, 'v', 0}, // "-e" is -c's argument
		{[]string{"-ce", "-v"}, 'v', 0},
		{[]string{"-t", "x", "-tv", "-e"}, 'e', 2}, // -tv: v is the tag
		{[]string{"-v", "--", "-e"}, 'v', 0},
		{[]string{"-v", "f", "-e"}, 'v', 0}, // parsing stops at a file
	} {
		mode, tags := scanFlags(c.args)
		if mode != c.mode || tags != c.tags {
			t.Errorf("%v: mode %q tags %d, want %q %d", c.args, mode, tags, c.mode, c.tags)
		}
	}
}

// TestRun_noSnapshotWarns checks -F prints nvi's not-supported warning but
// still starts the editor.
func TestRun_noSnapshotWarns(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	code, _, stderr := captureRun(t, []string{"-F", "-n"}, func() { useStubFrontend() })
	if code != 0 || !strings.Contains(stderr, "-F option no longer supported") {
		t.Errorf("-F: code %d stderr %q", code, stderr)
	}
}

// TestRun_commandCanQuit checks a -c command that exits (nvi c_option) ends
// the session before the run loop starts. The file must exist: on a new file
// (or with no file) nvi holds the command back for the next file (D260).
func TestRun_commandCanQuit(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	file := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(file, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ran := false
	code, _, _ := captureRun(t, []string{"-n", "-c", "q!", file}, func() {
		useStubFrontend()
		runEditor = func(fe editorHost) { ran = true }
	})
	if code != 0 || ran {
		t.Errorf("-c q!: code %d, run loop started %v; want 0, false", code, ran)
	}
}

// TestRun_guiNoWait checks plain -g still launches without waiting.
func TestRun_guiNoWait(t *testing.T) {
	var gotWait bool
	code, _, _ := captureRun(t, []string{"-g", "a"}, func() {
		launchGUI = func(silent, wait bool, files []string) int {
			gotWait = wait
			return 0
		}
	})
	if code != 0 || gotWait {
		t.Fatalf("run(-g) = %d, wait = %v; want 0, false", code, gotWait)
	}
}

func TestRun_terminalInitFailure(t *testing.T) {
	code, _, stderr := captureRun(t, []string{"-n"}, func() {
		newEditorFrontend = func() (editorHost, error) {
			return nil, errors.New("no tty")
		}
	})
	if code != 1 {
		t.Fatalf("run() = %d, want 1", code)
	}
	if !strings.Contains(stderr, "cannot initialize terminal") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestRun_openUnreadableFile(t *testing.T) {
	// Missing paths open as a new file (vi behavior).
	dir := t.TempDir()
	path := filepath.Join(dir, "secret.txt")
	if err := os.WriteFile(path, []byte("x"), 0o000); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := captureRun(t, []string{"-n", path}, useStubFrontend)
	if code != 1 {
		t.Fatalf("run() = %d, want 1", code)
	}
	if stderr == "" {
		t.Fatal("expected open error on stderr")
	}
}

func TestRun_editorWithoutRunLoop(t *testing.T) {
	var ran bool
	code, _, _ := captureRun(t, []string{"-n"}, func() {
		useStubFrontend()
		runEditor = func(editorHost) { ran = true }
	})
	if code != 0 {
		t.Fatalf("run() = %d, want 0", code)
	}
	if !ran {
		t.Fatal("runEditor was not called")
	}
}

func TestRun_openFileStartsEditor(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.txt")
	if err := os.WriteFile(path, []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var ran bool
	code, _, _ := captureRun(t, []string{"-n", path}, func() {
		useStubFrontend()
		runEditor = func(editorHost) { ran = true }
	})
	if code != 0 {
		t.Fatalf("run() = %d, want 0", code)
	}
	if !ran {
		t.Fatal("runEditor was not called")
	}
}

func TestRun_recoverListEmpty(t *testing.T) {
	recdir := t.TempDir()
	t.Setenv("EXINIT", "set recdir="+recdir)
	unsetEnv(t, "NEXINIT")
	t.Setenv("HOME", t.TempDir())

	code, stdout, _ := captureRun(t, []string{"-r"}, useStubFrontend)
	if code != 0 {
		t.Fatalf("run(-r) = %d, want 0", code)
	}
	if !strings.Contains(stdout, "No files to recover") {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestRun_recoverList(t *testing.T) {
	recdir := t.TempDir()
	orig := filepath.Join(t.TempDir(), "edited.txt")
	body := fmt.Sprintf("govi recovery\nFile: %s\nTime: 1\nLines: 1\n\nhello\n", orig)
	if err := os.WriteFile(filepath.Join(recdir, "recover.edited.txt"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EXINIT", "set recdir="+recdir)
	unsetEnv(t, "NEXINIT")
	t.Setenv("HOME", t.TempDir())

	code, stdout, _ := captureRun(t, []string{"-r"}, useStubFrontend)
	if code != 0 {
		t.Fatalf("run(-r) = %d, want 0", code)
	}
	if !strings.Contains(stdout, orig) {
		t.Fatalf("stdout = %q, want path %q", stdout, orig)
	}
}

func TestRun_recoverNamedFile(t *testing.T) {
	dir := t.TempDir()
	orig := filepath.Join(dir, "doc.txt")
	if err := os.WriteFile(orig, []byte("on disk\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	recdir := t.TempDir()
	body := fmt.Sprintf("govi recovery\nFile: %s\nTime: 1\nLines: 1\n\nrecovered\n", orig)
	if err := os.WriteFile(filepath.Join(recdir, "recover.doc.txt"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EXINIT", "set recdir="+recdir)
	unsetEnv(t, "NEXINIT")
	t.Setenv("HOME", t.TempDir())

	var ran bool
	code, _, stderr := captureRun(t, []string{"-r", orig}, func() {
		useStubFrontend()
		runEditor = func(editorHost) { ran = true }
	})
	if code != 0 {
		t.Fatalf("run(-r file) = %d, want 0; stderr=%q", code, stderr)
	}
	if !ran {
		t.Fatal("runEditor was not called after recover")
	}
}

// TestRun_recoverRecordedName checks that -r lists and finds a recovery file
// by the name the file was edited by, as nvi's rcv_list prints and rcv_read
// compares the X-vi-recover-file header (common/recover.c): -r lists
// "edited.txt", -r edited.txt recovers it, and -r ./edited.txt does not
// (D339).
func TestRun_recoverRecordedName(t *testing.T) {
	recdir := t.TempDir()
	body := "govi recovery\nFile: edited.txt\nTime: 1\nLines: 1\n\nhello\n"
	if err := os.WriteFile(filepath.Join(recdir, "recover.edited.txt.1"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EXINIT", "set recdir="+recdir)
	unsetEnv(t, "NEXINIT")
	t.Setenv("HOME", t.TempDir())

	code, stdout, _ := captureRun(t, []string{"-r"}, useStubFrontend)
	if code != 0 || !strings.HasSuffix(stdout, ": edited.txt\n") {
		t.Fatalf("run(-r) = %d, stdout %q", code, stdout)
	}
	var ran bool
	code, _, stderr := captureRun(t, []string{"-r", "edited.txt"}, func() {
		useStubFrontend()
		runEditor = func(editorHost) { ran = true }
	})
	if code != 0 || !ran {
		t.Fatalf("run(-r edited.txt) = %d, ran %v; stderr=%q", code, ran, stderr)
	}
	code, _, stderr = captureRun(t, []string{"-r", "./edited.txt"}, useStubFrontend)
	if code != 1 || stderr != "No files named ./edited.txt, readable by you, to recover\n" {
		t.Fatalf("run(-r ./edited.txt) = %d, stderr %q", code, stderr)
	}
}

// TestRun_recoverMissingFile checks -r with a file that has no recovery
// data: nvi rcv_read's message, with no program prefix, and exit 1 (D182).
func TestRun_recoverMissingFile(t *testing.T) {
	t.Setenv("EXINIT", "set recdir="+t.TempDir())
	unsetEnv(t, "NEXINIT")
	t.Setenv("HOME", t.TempDir())
	code, _, stderr := captureRun(t, []string{"-r", "a.txt"}, useStubFrontend)
	if code != 1 || stderr != "No files named a.txt, readable by you, to recover\n" {
		t.Fatalf("run(-r a.txt) = %d, stderr %q", code, stderr)
	}
}

func TestRun_startupFailure(t *testing.T) {
	home := t.TempDir()
	exrc := filepath.Join(home, ".exrc")
	if err := os.WriteFile(exrc, []byte("set number\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(exrc, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	unsetEnv(t, "EXINIT")
	unsetEnv(t, "NEXINIT")

	code, stdout, stderr := captureRun(t, []string{}, useStubFrontend)
	if code != 1 {
		t.Fatalf("run() = %d, want 1", code)
	}
	// D391: nvi's M_SYSERR text, naming the file as opened, on the ex
	// screen (standard output, in standout) with no program name.
	if want := "Error: " + exrc + ": Permission denied"; !strings.Contains(stdout, want) || stderr != "" {
		t.Fatalf("stdout %q, stderr %q; want %q on stdout", stdout, stderr, want)
	}
	if strings.Contains(stdout, "govi:") || strings.Contains(stdout, "open ") {
		t.Fatalf("stdout %q has a program name or Go error text", stdout)
	}
}

// captureRun calls runIO with hooked I/O as the default program name "govi".
// setup runs after hooks are saved and before runIO; use it to replace
// newEditorFrontend, runEditor, or launchGUI.
func captureRun(t *testing.T, args []string, setup func()) (int, string, string) {
	t.Helper()
	return captureRunAs(t, "govi", args, setup)
}

// captureRunAs is captureRun with an explicit program name (argv[0] base),
// for the ex/goex invocation tests.
func captureRunAs(t *testing.T, progname string, args []string, setup func()) (int, string, string) {
	t.Helper()

	oldNew := newEditorFrontend
	oldRun := runEditor
	oldGUI := launchGUI
	t.Cleanup(func() {
		newEditorFrontend = oldNew
		runEditor = oldRun
		launchGUI = oldGUI
	})

	if setup != nil {
		setup()
	}

	var stdout, stderr bytes.Buffer
	code := runIO(progname, args, false, strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// D192: messages start with argv[0]'s base name, as nvi's do (gs_init sets
// gp->progname): "ex: No files to recover" through an ex link.
func TestRun_prognamePrefix(t *testing.T) {
	recdir := t.TempDir()
	t.Setenv("EXINIT", "set recdir="+recdir)
	unsetEnv(t, "NEXINIT")
	t.Setenv("HOME", t.TempDir())
	for _, name := range []string{"ex", "vi", "foo"} {
		code, stdout, _ := captureRunAs(t, name, []string{"-r"}, useStubFrontend)
		if want := name + ": No files to recover\n"; code != 0 || stdout != want {
			t.Errorf("%s -r: %d %q, want %q", name, code, stdout, want)
		}
	}
	code, _, stderr := captureRunAs(t, "vi", []string{"-c", "a", "-c", "b"}, nil)
	if want := "vi: only one -c command may be specified.\n"; code != 1 || stderr != want {
		t.Errorf("vi -c a -c b: %d %q", code, stderr)
	}
}

// D192: a getopt error names the program by argv[0] as given, as the C
// library's getopt does ("./ex: illegal option -- Z").
func TestRun_getoptName(t *testing.T) {
	old := getoptName
	t.Cleanup(func() { getoptName = old })
	getoptName = "./ex"
	code, _, stderr := captureRunAs(t, "ex", []string{"-Z"}, nil)
	if want := "./ex: illegal option -- Z\n" + usageText; code != 1 || stderr != want {
		t.Fatalf("./ex -Z: %d %q, want %q", code, stderr, want)
	}
}

// D211, D323: what a quitting -c command prints (-c wq) goes to standard
// output through the ex screen (tcellfe.WriteStartupLines, which starts on
// the terminal's last row when there is one).
func TestRun_cWqMessage(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(f, []byte("ab\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EXINIT", "set recdir="+t.TempDir())
	t.Setenv("COLUMNS", "500")
	code, out, stderr := captureRun(t, []string{"-c", "wq", f}, useStubFrontend)
	if code != 0 || stderr != "" {
		t.Fatalf("code %d stderr %q", code, stderr)
	}
	if want := f + ": 1 lines, 3 characters\n"; out != want {
		t.Errorf("stdout %q, want %q", out, want)
	}
}

// D344: the message of a -c command that writes is cut to the terminal's
// width as nvi's file_write does (common/exf.c): from the first '/' in the
// file name after which the rest is shorter than columns - 3, with "..."
// in front. The width is the terminal's at startup (cl_ssize, here
// COLUMNS); a :set columns in a startup file does not change it, as nvi
// sets sp->cols before reading them. A message with no such '/' is kept.
func TestRun_cWqMessageShortened(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a-long-directory-name", "dir")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "f.txt")
	cases := []struct{ cols, exinit, want string }{
		{"40", "", ".../dir/f.txt: 1 lines, 3 characters\n"},
		{"40", "|set columns=200", ".../dir/f.txt: 1 lines, 3 characters\n"},
		{"60", "", ".../a-long-directory-name/dir/f.txt: 1 lines, 3 characters\n"},
		{"30", "", f + ": 1 lines, 3 characters\n"},
	}
	for _, c := range cases {
		if err := os.WriteFile(f, []byte("ab\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("EXINIT", "set recdir="+t.TempDir()+c.exinit)
		t.Setenv("COLUMNS", c.cols)
		code, out, stderr := captureRun(t, []string{"-c", "wq", f}, useStubFrontend)
		if code != 0 || stderr != "" {
			t.Fatalf("COLUMNS=%s: code %d stderr %q", c.cols, code, stderr)
		}
		if out != c.want {
			t.Errorf("COLUMNS=%s%s: stdout %q, want %q", c.cols, c.exinit, out, c.want)
		}
	}
}
