package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// D495: a quit that succeeds (q, quit, q!, wq, wq!, x, xit) does not run the
// rest of a '|' line (nvi ex/ex.c SC_EXIT / SC_EXIT_FORCE, rsuccess). A
// refused quit still discards the rest. :w and :e do not quit, so they run
// the rest (D319). :g/:v is D466 and is not retested here.

const quitFileBody = "alpha\nbeta\ngamma\ndelta\n"

func quitExFile(t *testing.T) (*Engine, string) {
	t.Helper()
	e, _, path := newTestEngine(t, quitFileBody)
	e.EnterEx()
	e.SetBatchMode() // autoprint off, as in an ex -s script
	return e, path
}

func diskIs(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("disk %q (%v), want %q", got, err, want)
	}
}

func TestQuitStopsBar(t *testing.T) {
	for _, cmd := range []string{"q|p", "q!|p", "quit|p", "wq|p", "wq!|d|w", "x|s/delta/Z/|w", "xit|p"} {
		t.Run(cmd, func(t *testing.T) {
			e, path := quitExFile(t)
			out, err := e.ExBatchLine(cmd)
			if err != nil || len(out) != 0 || !e.ShouldQuit() {
				t.Fatalf("out %q err %v quit %v", out, err, e.ShouldQuit())
			}
			diskIs(t, path, quitFileBody)
		})
	}

	// The write of a quit stands; the commands after it do not.
	e, path := quitExFile(t)
	out, err := e.ExBatchLine("1s/alpha/ALPHA/|wq!|d|w")
	if err != nil || len(out) != 0 || !e.ShouldQuit() {
		t.Fatalf("wq!: out %q err %v quit %v", out, err, e.ShouldQuit())
	}
	diskIs(t, path, "ALPHA\nbeta\ngamma\ndelta\n")

	e, path = quitExFile(t)
	out, err = e.ExBatchLine("1s/alpha/ALPHA/|x|s/delta/Z/|w")
	if err != nil || len(out) != 0 || !e.ShouldQuit() {
		t.Fatalf("x: out %q err %v quit %v", out, err, e.ShouldQuit())
	}
	diskIs(t, path, "ALPHA\nbeta\ngamma\ndelta\n")
}

func TestQuitBarBoundaries(t *testing.T) {
	e, path := quitExFile(t)
	out, err := e.ExBatchLine("w|p")
	if err != nil || strings.Join(out, "\n") != "delta" || e.ShouldQuit() {
		t.Fatalf("w|p: out %q err %v quit %v", out, err, e.ShouldQuit())
	}
	diskIs(t, path, quitFileBody)

	other := filepath.Join(filepath.Dir(path), "g.txt")
	if err := os.WriteFile(other, []byte("other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = e.ExBatchLine("e " + other + "|p")
	if err != nil || strings.Join(out, "\n") != "other" || e.ShouldQuit() {
		t.Fatalf("e|p: out %q err %v quit %v", out, err, e.ShouldQuit())
	}

	// A modified buffer refuses :q before SC_EXIT. The substitute stands,
	// the rest is discarded, and the wording stays govi's (D194).
	e, path = quitExFile(t)
	out, err = e.ExBatchLine("1s/alpha/ALPHA/|q|p")
	want := "No write since last change (use ! to override)\n" + pendingDiscardedMsg
	if len(out) != 0 || err == nil || err.Error() != want || e.ShouldQuit() {
		t.Fatalf("dirty q: out %q err %v quit %v", out, err, e.ShouldQuit())
	}
	diskIs(t, path, quitFileBody)
	if got := bufText(e); got != "ALPHA\nbeta\ngamma\ndelta" {
		t.Fatalf("buffer %q, want the substitute kept", got)
	}
}

func TestQuitStopsBarInViAndQ(t *testing.T) {
	e, _, path := newTestEngine(t, quitFileBody)
	if err := e.exExecute("wq|s/delta/Z/"); err != nil || !e.ShouldQuit() {
		t.Fatalf("vi exExecute: err %v quit %v", err, e.ShouldQuit())
	}
	diskIs(t, path, quitFileBody)

	e, _, path = newTestEngine(t, quitFileBody)
	typeColon(e, "wq|s/delta/Z/")
	if !e.ShouldQuit() {
		t.Fatal("vi colon :wq|s did not quit")
	}
	diskIs(t, path, quitFileBody)
	if strings.Contains(bufText(e), "Z") {
		t.Fatalf("vi colon ran the substitute: %q", bufText(e))
	}

	// Q mode goes through the same ex line. The file-load line was already
	// shown, so it is not part of this command's output.
	e, _, path = newTestEngine(t, quitFileBody)
	e.EnterEx()
	e.TakeMessage()
	if lines := e.ExFeed("q|p"); len(lines) != 0 || !e.ShouldQuit() {
		t.Fatalf("Q q|p: %+v quit %v", lines, e.ShouldQuit())
	}
	diskIs(t, path, quitFileBody)

	// :q of one split screen does not quit the editor, and still drops
	// the rest of the line. The original buffer is not substituted.
	e, _, path = newTestEngine(t, "one\ntwo\nthree\n")
	g := filepath.Join(filepath.Dir(path), "g.txt")
	if err := os.WriteFile(g, []byte("other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("Edit " + g); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("q|s/one/ZZ/"); err != nil || e.ShouldQuit() {
		t.Fatalf("split q: err %v quit %v", err, e.ShouldQuit())
	}
	if e.scr.name != path || bufText(e) != "one\ntwo\nthree" {
		t.Fatalf("after split q: name %q buf %q", e.scr.name, bufText(e))
	}
	diskIs(t, path, "one\ntwo\nthree\n")
	diskIs(t, g, "other\n")
}
