package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// startScreen writes nexrc and a two-line file, starts an editor on the file
// and returns its handle and its rows at 10x60.
func startScreen(t *testing.T, nexrc string) (int64, func() string) {
	t.Helper()
	home, _ := isolateStartup(t)
	if err := os.WriteFile(filepath.Join(home, ".nexrc"), []byte(nexrc), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "f")
	if err := os.WriteFile(path, []byte("one\ntwo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := startForTest(path, "", "", home, 0)
	if h == 0 {
		t.Fatalf("GoviStart failed: %s", goStr(GoviStartError()))
	}
	hc := as(GoviTopLine(0), h)
	t.Cleanup(func() { GoviClose(hc) })
	GoviResize(hc, 10, 60)
	return h, func() string {
		GoviCompose(hc, 10, 60)
		return goStr(GoviScreenLinearRangeText(hc, 0, 0, 60, 9))
	}
}

// D183: an error in a startup file is shown in the window and waits for a
// key, as the terminal editor shows it before its first screen. After the key
// comes the file with its status line.
func TestStartupErrorIsShown(t *testing.T) {
	h, rows := startScreen(t, "set nu\nset zzz\nset list\n")
	hc := as(GoviTopLine(0), h)
	got := rows()
	for _, want := range []string{".nexrc, 2: set: no zzz option", "pending commands", "Press any key to continue"} {
		if !strings.Contains(strings.ReplaceAll(got, "\n", ""), want) {
			t.Errorf("first screen lacks %q:\n%s", want, got)
		}
	}
	// The window's size often changes a little just after it opens.
	GoviResize(hc, 9, 60)
	GoviResize(hc, 10, 60)
	if got := rows(); !strings.Contains(got, "Press any key to continue") {
		t.Errorf("after a resize the messages are gone:\n%s", got)
	}
	GoviKeyRune(hc, 'x', 0)
	got = rows()
	if strings.Contains(got, "zzz") || !strings.Contains(got, "1 one") || !strings.Contains(got, "2 lines") {
		t.Errorf("after the key:\n%s", got)
	}
}

// What a startup file prints is shown too, one line included, and a file that
// prints nothing gives the text at once.
func TestStartupOutputIsShown(t *testing.T) {
	_, rows := startScreen(t, "set ts?\n")
	if got := rows(); !strings.Contains(got, "tabstop=8") || !strings.Contains(got, "Press any key") {
		t.Errorf("first screen:\n%s", got)
	}
	_, rows = startScreen(t, "set ts=4\n")
	if got := rows(); strings.Contains(got, "Press any key") || !strings.Contains(got, "2 lines") {
		t.Errorf("a quiet startup file:\n%s", got)
	}
}

// GoviStartError says why no editor was started.
func TestStartError(t *testing.T) {
	home, _ := isolateStartup(t)
	rc := filepath.Join(home, ".nexrc")
	if err := os.WriteFile(rc, []byte("q\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if h := startForTest("", "", "", home, 0); h != 0 {
		t.Fatal("GoviStart did not fail for a startup file that quits")
	}
	if got := goStr(GoviStartError()); !strings.Contains(got, "quit the editor") {
		t.Errorf("quit: %q", got)
	}
	if err := os.Remove(rc); err != nil {
		t.Fatal(err)
	}
	h := startForTest("", "", "", home, 0)
	if h == 0 {
		t.Fatal("GoviStart failed with no startup file")
	}
	GoviClose(as(GoviTopLine(0), h))
	if got := goStr(GoviStartError()); got != "" {
		t.Errorf("after a start that worked: %q", got)
	}
}

// D624: on the iPad a startup file cannot keep every tab from opening. The
// quit is reported as an error and the file opens.
func TestStartupQuitIgnoredOnIPad(t *testing.T) {
	defer func(old bool) { ignoreStartupQuit = old }(ignoreStartupQuit)
	ignoreStartupQuit = true
	const want = "A startup file may not quit the editor"
	for _, tc := range []struct{ name, rc, line string }{
		{"q", "set nu\nq\nset list\n", ", 2: "},
		{"q!", "set nu\nq!\n", ", 2: "},
		{"after e", "set nu\ne\nq\n", ", 3: "},
		{"xit", "set nu\ne\nx\n", ", 3: "},
		{"bar", "set nu|q\n", ", 1: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, rows := startScreen(t, tc.rc)
			got := rows()
			if flat := strings.ReplaceAll(got, "\n", ""); !strings.Contains(flat, ".nexrc"+tc.line+want) ||
				!strings.Contains(flat, "Press any key") {
				t.Errorf("first screen:\n%s", got)
			}
			hc := as(GoviTopLine(0), h)
			GoviKeyRune(hc, 'x', 0)
			if in := get(hc); in == nil || in.eng.ShouldQuit() {
				t.Error("the editor is quitting")
			}
			if got := rows(); strings.Contains(got, want) || !strings.Contains(got, "     1 ") {
				t.Errorf("after the key:\n%s", got)
			}
			// Typed later, :q quits as ever.
			for _, r := range ":q!\r" {
				GoviKeyRune(hc, as(GoviRows(0), int64(r)), 0)
			}
			if in := get(hc); in != nil && !in.eng.ShouldQuit() {
				t.Error(":q! typed in the editor did not quit")
			}
		})
	}
}

// Nor can one that cannot be read, here because it is over a megabyte. Other
// hosts start no editor for it, as nvi does (D391).
func TestUnreadableStartupFileOnIPad(t *testing.T) {
	defer func(old bool) { ignoreStartupQuit = old }(ignoreStartupQuit)
	ignoreStartupQuit = true
	big := strings.Repeat("\" a comment\n", 100000)
	h, rows := startScreen(t, big)
	got := rows()
	flat := strings.ReplaceAll(got, "\n", "")
	if !strings.Contains(flat, ".nexrc: ") || !strings.Contains(flat, "Error: ") || !strings.Contains(flat, "Press any key") {
		t.Errorf("first screen:\n%s", got)
	}
	GoviKeyRune(as(GoviTopLine(0), h), 'x', 0)
	if got := rows(); !strings.Contains(got, "2 lines") {
		t.Errorf("after the key:\n%s", got)
	}

	ignoreStartupQuit = false
	home, _ := isolateStartup(t)
	if err := os.WriteFile(filepath.Join(home, ".nexrc"), []byte(big), 0o600); err != nil {
		t.Fatal(err)
	}
	if h := startForTest("", "", "", home, 0); h != 0 {
		GoviClose(as(GoviTopLine(0), h))
		t.Error("another host started an editor")
	}
	if got := goStr(GoviStartError()); !strings.Contains(got, ".nexrc") {
		t.Errorf("start error = %q", got)
	}
}

// D625: the window stays open while the output of a command line that quits
// waits for a key.
func TestQuitWaitsForOutput(t *testing.T) {
	h, rows := startScreen(t, "")
	hc := as(GoviTopLine(0), h)
	typeKeys(h, ":1,2p|q\r")
	if GoviShouldQuit(hc) != 0 {
		t.Fatal("quit before the output was read")
	}
	if got := rows(); !strings.Contains(got, "Press any key to continue") {
		t.Errorf("screen:\n%s", got)
	}
	typeKeys(h, "x")
	if GoviShouldQuit(hc) == 0 {
		t.Error("still open after the key")
	}
}
