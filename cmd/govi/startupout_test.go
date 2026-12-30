package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// startupOutDir makes a directory with f.txt, big.txt ("line 1" to "line
// 30") and a tags file whose tag big15 is big.txt's line 15, makes it the
// current and the home directory, and clears the startup variables.
func startupOutDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	var big strings.Builder
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&big, "line %d\n", i)
	}
	for name, body := range map[string]string{
		"f.txt":   "one\ntwo\nthree\n",
		"big.txt": big.String(),
		"tags":    "big15\tbig.txt\t15\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	unsetEnv(t, "NEXINIT")
	unsetEnv(t, "EXINIT")
	return dir
}

// D427: what an EXINIT command writes is shown before the first screen, with
// "Press Enter to continue" (the frontend's startupPause): here the message
// of :args with no file list, with the source's place.
func TestRun_startupSourceOutputD427(t *testing.T) {
	startupOutDir(t)
	t.Setenv("EXINIT", "args")
	eng := startEngineAs(t, "govi", []string{"f.txt"})
	if out := eng.TakeStartupOutput(); !reflect.DeepEqual(out, []string{"EXINIT, 1: No file list to display"}) {
		t.Errorf("startup output %q", out)
	}
}

// D411: vi -c cmd -t tag runs the command as a vi colon command once vi
// starts: nothing is written before the first screen, and the command's
// output is on the status row. In ex the command still runs on the startup
// ex screen (govi keeps this; nvi drops the command).
func TestRun_commandAfterTagD411(t *testing.T) {
	startupOutDir(t)
	eng := startEngineAs(t, "govi", []string{"-n", "-c", "p", "-t", "big15"})
	if out := eng.TakeStartupOutput(); out != nil {
		t.Errorf("vi: startup output %q", out)
	}
	eng.Resize(23, 80)
	if msg, _ := eng.TakeMessage(); msg != "line 15" {
		t.Errorf("vi: message %q", msg)
	}

	eng = startEngineAs(t, "govi", []string{"-n", "-e", "-c", "p", "-t", "big15"})
	if out := eng.TakeStartupOutput(); !reflect.DeepEqual(out, []string{"line 15"}) {
		t.Errorf("ex: startup output %q", out)
	}
}

// D430: vi -t nosuch f.txt shows the tag error ahead of the status line of
// the file edited instead, on the first screen.
func TestRun_tagNotFoundStatusD430(t *testing.T) {
	startupOutDir(t)
	eng := startEngineAs(t, "govi", []string{"-n", "-t", "nosuch", "f.txt"})
	if out := eng.TakeStartupOutput(); out != nil {
		t.Errorf("startup output %q", out)
	}
	eng.Resize(23, 80)
	if msg, _ := eng.TakeMessage(); msg != "nosuch: tag not found; f.txt: 3 lines, 14 characters" {
		t.Errorf("message %q", msg)
	}
}

// D478: vi -c p -t nosuch prints the tag error on the startup ex screen,
// then the -c output, then waits for Enter. The error is not dropped.
func TestRun_tagNotFoundWithCommandD478(t *testing.T) {
	startupOutDir(t)
	eng := startEngineAs(t, "govi", []string{"-n", "-c", "p", "-t", "nosuch", "f.txt"})
	if out := eng.TakeStartupOutput(); !reflect.DeepEqual(out, []string{"nosuch: tag not found", "three"}) {
		t.Errorf("startup output %q", out)
	}
	if eng.ExActive() {
		t.Error("vi -c stayed in ex mode")
	}
}

// D479: ex -t nosuch prints the tag error before the first prompt and waits
// for Enter. It is startup output, not only the file's status line.
func TestRun_exTagNotFoundStartupD479(t *testing.T) {
	startupOutDir(t)
	eng := startEngineAs(t, "govi", []string{"-n", "-e", "-t", "nosuch", "f.txt"})
	if !eng.ExActive() {
		t.Fatal("not in ex mode")
	}
	if out := eng.TakeStartupOutput(); !reflect.DeepEqual(out, []string{"nosuch: tag not found"}) {
		t.Errorf("startup output %q", out)
	}
	if msg, _ := eng.TakeMessage(); msg != "f.txt: 3 lines, 14 characters" {
		t.Errorf("message %q, want the file status after the tag error", msg)
	}
}

// D427: what a startup source wrote before it quit the editor is printed.
func TestStartupSourceQuitOutput(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("EXINIT", "set ts?|q")
	code, stdout, stderr := captureRunAs(t, "govi", []string{writeFixture(t, "a\n")}, func() {
		useStubFrontend()
		runEditor = func(editorHost) { t.Error("the editor ran") }
	})
	if code != 0 || stdout != "tabstop=8\n" {
		t.Errorf("= %d, stdout %q (stderr %q)", code, stdout, stderr)
	}
}
