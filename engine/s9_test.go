package engine

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestSubstPercentReplacement covers D577: a replacement that is just % is the
// last replacement (nvi ex/ex_subst.c ex_s).
func TestSubstPercentReplacement(t *testing.T) {
	const text = "a a\nb b\nc c\n"
	viCase(t, "% is the last replacement", text, ":s/a/x&y/\rj:s/b/%/g\r", "xay a\nxby xby\nc c")
	viCase(t, "at the end of the command", text, ":s/a/x/\rj:s/b/%\r", "x a\nx b\nc c")
	viCase(t, "no last replacement", text, ":s/a/%/\r", " a\nb b\nc c")
	viCase(t, "it stays the last one", text, ":s/a/x/\rj:s/b/%/\rj:s/c/%/\r", "x a\nx b\nx c")
	viCase(t, "an escaped %", text, ":s/a/x/\rj:s/b/\\%/\r", "x a\n% b\nc c")
	viCase(t, "% and more", text, ":s/a/x/\rj:s/b/%%/\r", "x a\n%% b\nc c")
	viCase(t, "% as the delimiter", text, ":s/a/x/\rj:s%b%\\%%\r", "x a\n% b\nc c")
}

// TestShiftSentenceBack covers D576: > < and ! with ( from column 0 leave the
// cursor's own line out when the motion ends on a line boundary.
func TestShiftSentenceBack(t *testing.T) {
	const text = "One.\ntwo three.\n\nfour\nfive\n"
	viCase(t, "to the start of the file", text, "2G>2(", "\tOne.\ntwo three.\n\nfour\nfive")
	viCase(t, "to an empty line", text, "4G>(", "One.\ntwo three.\n\nfour\nfive")
	viCase(t, "over an empty line", text, "4G>3(", "\tOne.\n\ttwo three.\n\nfour\nfive")
	viCase(t, "from another column", text, "2Gw>2(", "\tOne.\n\ttwo three.\n\nfour\nfive")
}

// TestCommandInRemovedDirectory covers D578.
func TestCommandInRemovedDirectory(t *testing.T) {
	if os.Getenv("GOVI_REMOVED_DIR") == "" {
		dir := t.TempDir()
		c := exec.Command(os.Args[0], "-test.run=^TestCommandInRemovedDirectory$", "-test.v")
		c.Dir = dir
		c.Env = append(os.Environ(), "GOVI_REMOVED_DIR="+dir, "PWD="+dir)
		if out, err := c.CombinedOutput(); err != nil {
			t.Errorf("%v\n%s", err, out)
		}
		return
	}
	other := os.Getenv("GOVI_REMOVED_DIR") + "x"
	if err := os.Mkdir(other, 0o777); err != nil {
		t.Fatal(err)
	}
	e, _, _ := newTestEngine(t, "one\n")
	e.cwd = "" // as at the start of a session
	e.InitCwd()
	if err := os.Remove(processDir); err != nil {
		t.Fatal(err)
	}
	if out, err := e.runShellCmd("echo hi", "", 80, 24); err != nil || !strings.HasSuffix(out, "hi\n") {
		t.Errorf("in the removed start directory: %q, %v", out, err)
	}
	// Never moved there, so there is no safe place to run it.
	if err := e.exExecute("cd " + other); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	if out, err := e.runShellCmd("echo hi", "", 80, 24); err == nil {
		t.Errorf("in the removed :cd directory: ran, with output %q", out)
	}
}
