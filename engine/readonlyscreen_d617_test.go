package engine

import (
	"os"
	"strings"
	"testing"
)

// D617: -R and :set readonly hold for the files one screen opens (nvi
// SC_READONLY). A new screen is readonly only when its own file is.
func TestReadonlyBelongsToScreen(t *testing.T) {
	const w = "\x17"
	for _, c := range []struct {
		name, keys string
		want       bool
	}{
		{"same-screen", ":set ro\r:e b.txt\r", true},
		{"same-screen-next", ":set ro\r:n\r", true},
		{"new-screen", ":set ro\r:E b.txt\r", false},
		{"vsplit", ":set ro\r:vsplit b.txt\r", false},
		{"next", ":set ro\r:N\r", false},
		{"tag", ":set ro\r:Tag foo\r", false},
		{"new-file", ":set ro\r:E new\r", false},
		{"directory", ":set ro\r:E d\r", false},
		{"first-screen", ":set ro\r:E b.txt\r" + w, true},
		{"same-file", ":set ro\r:E\r", true},
		{"same-file-then-other", ":set ro\r:E\r:e b.txt\r", false},
		{"same-file-set-again", ":set ro\r:E\r:set ro\r:e b.txt\r", true},
		{"unwritable", ":E ro.txt\r", true},
		{"unwritable-then-other", ":E ro.txt\r:e b.txt\r", false},
		{"unwritable-set", ":e ro.txt\r:set ro\r:e b.txt\r", true},
		{"unwritable-unset", ":e ro.txt\r:set noro\r:e b.txt\r:e ro.txt\r", true},
		{"unwritable-shared", ":E ro.txt\r" + w + ":e ro.txt\r", true},
		{"shared", ":set ro\r:E b.txt\r:e a.txt\r", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := argFixture(t, "a.txt", "b.txt")
			os.Mkdir("d", 0o755)
			writeTemp(t, ".", "tags", "foo\tc.txt\t2\n")
			writeTemp(t, ".", "ro.txt", "x\n")
			if err := os.Chmod("ro.txt", 0o444); err != nil {
				t.Fatal(err)
			}
			drive(e, c.keys)
			if got := e.scr.opts.Bool("readonly"); got != c.want {
				t.Errorf("in %s: readonly %v, want %v (%q)", e.scr.name, got, c.want, e.scr.msg)
			}
		})
	}
}

// A file that another editor has locked is readonly in every screen here, and
// the next file is not.
func TestReadonlyLockedFile(t *testing.T) {
	if !advisoryLocksWork(t) {
		t.Skip("advisory locks are not available")
	}
	e := argFixture(t, "b.txt")
	peer := New(&captureFrontend{}, Options{})
	cleanupEngine(t, peer)
	if err := peer.Open("a.txt"); err != nil {
		t.Fatal(err)
	}
	drive(e, ":E a.txt\r")
	if !e.scr.opts.Bool("readonly") {
		t.Fatalf(":E of a locked file is not readonly (%q)", e.scr.msg)
	}
	drive(e, "\x17:e a.txt\r")
	if e.scr.name != "a.txt" || !e.scr.opts.Bool("readonly") {
		t.Fatalf("sharing the locked file: in %s, readonly %v", e.scr.name, e.scr.opts.Bool("readonly"))
	}
	drive(e, ":w\r")
	if !strings.Contains(e.scr.msg, "Read-only file, not written") {
		t.Errorf(":w = %q", e.scr.msg)
	}
	drive(e, ":e c.txt\r")
	if e.scr.name != "c.txt" || e.scr.opts.Bool("readonly") {
		t.Errorf("after the locked file: in %s, readonly %v", e.scr.name, e.scr.opts.Bool("readonly"))
	}
}

// A session that is readonly for its file alone stays so for that file only;
// one that -R or :set made readonly stays readonly.
func TestReadonlySession(t *testing.T) {
	dir := t.TempDir()
	ro, a, b := writeTemp(t, dir, "ro.txt", "x\n"), writeTemp(t, dir, "a.txt", "a\n"), writeTemp(t, dir, "b.txt", "b\n")
	if err := os.Chmod(ro, 0o444); err != nil {
		t.Fatal(err)
	}
	got := guiHandOver(t, optionEngine(t, ro), ro)
	if !got.scr.opts.Bool("readonly") {
		t.Error("the session on an unwritable file is not readonly")
	}
	got.exExecute("e " + b)
	if got.scr.opts.Bool("readonly") {
		t.Error("the file after an unwritable one is readonly")
	}
	e := optionEngine(t, a)
	e.exExecute("set readonly")
	got = guiHandOver(t, e, a)
	got.exExecute("e " + b)
	if !got.scr.opts.Bool("readonly") {
		t.Error("readonly set in the terminal session does not hold for the next file")
	}
}
