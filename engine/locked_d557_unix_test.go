//go:build unix

package engine

import (
	"os"
	"reflect"
	"testing"
)

// lockElsewhere holds the edit lock of path as another editor would: a flock
// from a new descriptor fails even in the same process.
func lockElsewhere(t *testing.T, path string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	if tryFileLock(f) != lockSuccess {
		t.Skip("no advisory locks here")
	}
}

// D557: a file another editor holds has the warning and its status line, on
// one row when they fit, else on two with a prompt.
func TestLockedFileMessagesD557(t *testing.T) {
	const locked = "a.txt already locked, session is read-only"
	const status = "a.txt: 2 lines, 12 characters"
	two := func(status string) string { return locked + ".\n" + status + "\nPress any key to continue: " }

	// argFixture's engine has had its first screen, so these are new ones.
	open := func(cols int, args ...string) *Engine {
		argFixture(t)
		e := New(&captureFrontend{}, Options{})
		cleanupEngine(t, e)
		lockElsewhere(t, "a.txt")
		if err := e.OpenArgs(args); err != nil {
			t.Fatal(err)
		}
		e.Resize(24, cols) // the first screen
		return e
	}
	if got, want := d554Tail(open(80, "a.txt")), locked+"; "+status; got != want {
		t.Errorf("start: %q, want %q", got, want)
	}
	if got, want := d554Tail(open(80, "a.txt", "b.txt")), two("a.txt: 2 files to edit: 2 lines, 12 characters"); got != want {
		t.Errorf("start with two files: %q, want %q", got, want)
	}

	for _, c := range []struct{ keys, want string }{
		{":e a.txt\r", two(status)},
		// nvi draws the new screen's modeline over the warning.
		{":E a.txt\r", locked + "; a.txt: unmodified, readonly: line 1"},
	} {
		e := open(82, "b.txt")
		drive(e, c.keys)
		if got := d554Tail(e); got != c.want {
			t.Errorf("%q: %q, want %q", c.keys, got, c.want)
		}
		if !e.scr.opts.Bool("readonly") {
			t.Errorf("%q: not readonly", c.keys)
		}
	}

	// With -c, and in ex, it is on the terminal before the first screen.
	e := open(80)
	if err := e.OpenArgs([]string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	e.ShowOpenMessages()
	if got := e.TakeStartupOutput(); !reflect.DeepEqual(got, []string{locked}) {
		t.Errorf("-c: startup output %q", got)
	}
	if e.scr.msg != status {
		t.Errorf("-c: status %q, want %q", e.scr.msg, status)
	}

	// nvi's ex -s drops the message (M_INFO, SC_EX_SILENT).
	e = argFixture(t)
	lockElsewhere(t, "a.txt")
	e.batch = true
	if err := e.OpenArgs([]string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	if e.ShowOpenMessages(); len(e.TakeStartupOutput()) > 0 {
		t.Error("ex -s shows the lock warning")
	}
}
