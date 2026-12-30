package engine

import (
	"strings"
	"testing"
)

// D540: "N files to edit" is in the first status line after the argument list
// changes, and only there (nvi SC_STATUS_CNT). Compared with nvi; the rest of
// a file-entry line is govi's (D193).
func TestFileCountD540(t *testing.T) {
	const ctrlG, ctrlW, ctrlCaret = "\x07", "\x17", "\x1e"
	status := func(e *Engine) string { return d554Tail(e) }
	steps := func(name string, e *Engine, start string, kv ...string) {
		t.Helper()
		if got := status(e); got != start {
			t.Errorf("%s: start %q, want %q", name, got, start)
		}
		for i := 0; i < len(kv); i += 2 {
			drive(e, kv[i])
			if got := status(e); got != kv[i+1] {
				t.Errorf("%s: after %q %q, want %q", name, kv[i], got, kv[i+1])
			}
		}
	}

	steps("list", argFixture(t, "a.txt", "b.txt", "c.txt"), "a.txt: 3 files to edit: 2 lines, 12 characters",
		ctrlG, "a.txt: unmodified: line 1 of 2 [50%]",
		":n\r", "b.txt: 3 lines, 20 characters",
		ctrlG, "b.txt: unmodified: line 1 of 3 [33%]",
		":rew\r", "a.txt: 3 files to edit: 2 lines, 12 characters",
		ctrlG, "a.txt: unmodified: line 1 of 2 [50%]",
		":n b.txt nofile\r", "b.txt: 2 files to edit: 3 lines, 20 characters",
		ctrlG, "b.txt: unmodified: line 1 of 3 [33%]",
		":n\r", "nofile: new file: line 1",
		":prev\r", "b.txt: 3 lines, 20 characters",
		":e c.txt\r", "c.txt: 2 lines, 12 characters",
		ctrlCaret, "b.txt: 3 lines, 20 characters",
		ctrlG, "b.txt: unmodified: line 1 of 3 [33%]")
	steps("one", argFixture(t, "a.txt"), "a.txt: 2 lines, 12 characters",
		ctrlG, "a.txt: unmodified: line 1 of 2 [50%]",
		":n nofile b.txt\r", "nofile: 2 files to edit: new file: line 1",
		ctrlG, "nofile: unmodified: empty file",
		// The status line follows the whole command line.
		":n a.txt b.txt|e c.txt\r", "c.txt: 2 files to edit: 2 lines, 12 characters",
		ctrlG, "c.txt: unmodified: line 1 of 2 [50%]")
	steps("newscreen", argFixture(t, "a.txt"), "a.txt: 2 lines, 12 characters",
		":N b.txt c.txt\r", "b.txt: 2 files to edit: unmodified: line 1",
		ctrlG, "b.txt: unmodified: line 1 of 3 [33%]",
		ctrlW+ctrlW, "b.txt: unmodified: line 1",
		":N nofile c.txt\r", "nofile: 2 files to edit: new file: line 1")

	// In a new screen the status line comes last too (no period), and a :f on
	// the same line leaves nothing for it to say.
	steps("newscreen file", argFixture(t, "a.txt"), "a.txt: 2 lines, 12 characters",
		":E nofile\r", "nofile: new file: line 1",
		ctrlG, "nofile: unmodified: empty file")

	// A :f on the same line is shown first and has the count.
	e := argFixture(t, "a.txt")
	drive(e, ":n b.txt c.txt|f\r")
	want := "b.txt: 2 files to edit: unmodified: line 1 of 3 [33%].\nb.txt: 3 lines, 20 characters\nPress any key to continue: "
	if got := status(e); got != want {
		t.Errorf(":n|f: %q, want %q", got, want)
	}

	// The list is set after a startup command or a tag entered a file.
	e = argFixture(t)
	if err := e.runStartupScript("EXINIT", "n a.txt b.txt"); err != nil {
		t.Fatal(err)
	}
	e.FollowStartupFile([]string{"b.txt", "c.txt"})
	steps("startup", e, "a.txt: 3 files to edit: 2 lines, 12 characters",
		ctrlG, "a.txt: unmodified: line 2 of 2 [100%]")
}

// A silent session shows no file-entry line, so its first :f has the count.
func TestFileCountSilentD540(t *testing.T) {
	e := argFixture(t, "a.txt", "b.txt")
	e.scr.startFileCount, e.scr.fileCountShown = true, false
	e.batch = true
	e.scr.mode = ModeExText
	var got []string
	for _, c := range []string{"f", "f", "n", "f", "rew", "f", "n c.txt a.txt|f", "f"} {
		out, err := e.ExBatchLine(c)
		if err != nil {
			t.Fatal(c, err)
		}
		for _, l := range out {
			got = append(got, l[:strings.Index(l, "unmod")])
		}
	}
	want := "a.txt: 2 files to edit: |a.txt: |b.txt: |a.txt: 2 files to edit: |c.txt: 2 files to edit: |c.txt: "
	if g := strings.Join(got, "|"); g != want {
		t.Errorf("got  %q\nwant %q", g, want)
	}
}
