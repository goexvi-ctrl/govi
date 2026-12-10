package engine

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// exStatusDir is a directory with f.txt, g.txt and a tags file, made current.
func exStatusDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{
		"f.txt": "one\ntwo\n",
		"g.txt": "gg1\ngg2\n",
		"tags":  "foo\tg.txt\t/^gg2$/\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
}

func openEx(t *testing.T, name string) *Engine {
	t.Helper()
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.Open(name); err != nil {
		t.Fatal(err)
	}
	e.EnterEx()
	e.TakeMessage()
	return e
}

// D480: file_init queues the file-entry line (SC_STATUS). Ex prints it after
// the rest of the command line, for :e, :n and :tag alike. The words stay
// govi's file-entry line (D193), not nvi's "unmodified: line N".
func TestExFileStatusAfterOutputD480(t *testing.T) {
	const status = "g.txt: 2 lines, 8 characters"
	for _, c := range []struct {
		line string
		want []string
	}{
		{"e g.txt|p", []string{"gg2", status}},
		{"e g.txt|1p", []string{"gg1", status}},
		{"e g.txt|zzz", []string{"The zzz command is unknown", status}},
		{"n g.txt|p", []string{"gg2", status}},
		{"tag foo|p", []string{"gg2", status}},
	} {
		t.Run(c.line, func(t *testing.T) {
			exStatusDir(t)
			e := openEx(t, "f.txt")
			if got := e.ExFeedLine(c.line); !slices.Equal(got, c.want) {
				t.Fatalf("%q: %q, want %q", c.line, got, c.want)
			}
		})
	}
}

// A silent session drops the queued line (SC_EX_SILENT) and keeps "new file"
// for the first :f (D335). A -c command still leaves the status off the
// startup output (D357), covered by TestStartupCmdFileStatusD357.
func TestExFileStatusSilentD480(t *testing.T) {
	exStatusDir(t)
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.Open("f.txt"); err != nil {
		t.Fatal(err)
	}
	e.SetExSilent()
	e.EnterEx()
	e.TakeMessage()
	if got := e.ExFeedLine("e g.txt|p"); !slices.Equal(got, []string{"gg2"}) {
		t.Fatalf("silent e|p: %q, want only the print", got)
	}
	e.SetBatchMode()
	if got := e.ExFeedLine("e f.txt|p"); len(got) != 1 || got[0] != "two" {
		t.Fatalf("batch e|p: %q", got)
	}

	e = openEx(t, "f.txt")
	e.SetExSilent()
	if got := e.ExFeedLine("e nofile|f"); len(got) != 1 || !strings.Contains(got[0], "new file") {
		t.Fatalf("silent :e nofile|f: %q, want the :f line to say new file", got)
	}
}

// D178: keys typed ahead of Q are commands, including a leading colon that
// does not have to succeed. :vi still returns to vi.
func TestExTypeaheadViReturnsD178(t *testing.T) {
	e, _, _ := newTestEngine(t, "one\ntwo\nthree\n")
	e.EnterEx()
	e.TakeMessage()
	_ = e.ExFeedLine(":1,2p")
	if !e.ExActive() {
		t.Fatal("the typed-ahead command left ex mode")
	}
	e.ExFeedLine("vi")
	if e.ExActive() {
		t.Fatal("vi did not return to vi mode")
	}
}
