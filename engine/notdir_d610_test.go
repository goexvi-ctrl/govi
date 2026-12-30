package engine

import (
	"os"
	"strings"
	"testing"
)

// D610: a name below a regular file opens as a new file, as in nvi, with a
// warning that names the part that is not a directory; writing it fails with
// the same words.
func TestNameBelowRegularFile(t *testing.T) {
	const key = "\nPress any key to continue: "
	for _, c := range []struct{ keys, want, file string }{
		{":e a.txt/x\r", "Warning: a.txt is not a directory.\na.txt/x: new file: line 1" + key, "a.txt/x"},
		{":e ./a.txt/x/y\r", "Warning: ./a.txt is not a directory.\n./a.txt/x/y: new file: line 1" + key, "./a.txt/x/y"},
		{":n b.txt/x a.txt\r", "Warning: b.txt is not a directory.\nb.txt/x: 2 files to edit: new file: line 1" + key, "b.txt/x"},
		{":e b.txt/x\r :w\r", "Error: b.txt is not a directory.", "b.txt/x"},
		{":w b.txt/x\r", "Error: b.txt is not a directory.", "a.txt"},
		{":1w b.txt/x\r", "Error: b.txt is not a directory.", "a.txt"},
		{":w>>b.txt/x\r", "Error: b.txt is not a directory.", "a.txt"},
		{":e none/x\r", "none/x: new file: line 1", "none/x"}, // no warning, as in nvi
	} {
		e := argFixture(t, "a.txt")
		drive(e, c.keys)
		if got := d554Tail(e); !strings.HasSuffix(got, c.want) || e.scr.name != c.file {
			t.Errorf("%q: in %s, messages\n%s\nwant\n%s", c.keys, e.scr.name, got, c.want)
		}
	}

	// As a file argument it does not keep the others from being edited.
	e := argFixture(t, "a.txt/x", "b.txt")
	if e.scr.name != "a.txt/x" {
		t.Fatalf("started in %q", e.scr.name)
	}
	drive(e, " :n\r")
	if e.scr.name != "b.txt" {
		t.Errorf(":n went to %q", e.scr.name)
	}

	// In a new screen the warning is ahead of its status line, whole.
	for _, cmd := range []string{"E a.txt/x", "vsplit a.txt/x"} {
		e := argFixture(t, "a.txt")
		if err := e.exExecute(cmd); err != nil {
			t.Fatal(err)
		}
		if q := e.msgQueue; e.scr.name != "a.txt/x" || len(q) == 0 ||
			q[len(q)-1] != (queuedMsg{text: "Warning: a.txt is not a directory", kind: MsgError}) || !e.scr.keepOpenMsgs {
			t.Errorf("%s: in %s, messages %v", cmd, e.scr.name, q)
		}
	}

	// The text of a failed write can be written elsewhere.
	e = argFixture(t, "a.txt/x")
	drive(e, " ihi\x1b:w\r:w new.txt\r")
	if b, _ := os.ReadFile("new.txt"); string(b) != "hi\n" {
		t.Errorf("new.txt %q", b)
	}
}
