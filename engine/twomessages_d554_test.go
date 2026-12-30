package engine

import (
	"os"
	"strings"
	"testing"
)

// d554Tail is what the message area ends with: its lines from the divider on,
// or the message row when nothing waits.
func d554Tail(e *Engine) string {
	lines, _, prompt := page(e)
	if lines == nil {
		return e.scr.msg
	}
	return strings.Join(lines, "\n") + "\n" + prompt
}

// D554: a command that writes the file and goes on (autowrite, :wn, :wq)
// shows the write's message and its own, on two rows with a prompt when they
// do not fit on one, as nvi's message queue does.
func TestTwoMessagesFromOneCommand(t *testing.T) {
	const (
		key  = "\nPress any key to continue: "
		more = "\nPress any key to continue [: to enter more ex commands]: "
	)
	long := "\nFile modified since last complete write; write or use ! to override." + more
	for _, c := range []struct {
		name, keys, want, file string
	}{
		{"next", ":set aw\rx:n\r", "a.txt: 2 lines, 11 characters.\nb.txt: 3 lines, 20 characters" + key, "b.txt"},
		{"prev", ":set aw\r:n\rx:prev\r", "b.txt: 3 lines, 19 characters.\na.txt: 2 lines, 12 characters" + key, "a.txt"},
		{"rewind", ":set aw\r:n\rx:rew\r", "b.txt: 3 lines, 19 characters.\na.txt: 2 files to edit: 2 lines, 12 characters" + key, "a.txt"},
		{"edit", ":set aw\rx:e b.txt\r", "No write since last change (use :e! to override).", "a.txt"},
		{"alternate", ":set aw\r:e b.txt\rx\x1e", "b.txt: 3 lines, 19 characters; a.txt: 2 lines, 12 characters", "a.txt"},
		{"tag", ":set aw\rx:tag foo\r", "a.txt: 2 lines, 11 characters.\nc.txt: 2 lines, 12 characters" + key, "c.txt"},
		{"tagpop", ":set aw\r:tag foo\rx\x14", "c.txt: 2 lines, 11 characters; a.txt: 2 lines, 12 characters", "a.txt"},
		{"force", ":set aw\rx:n!\r", "b.txt: 3 lines, 20 characters", "b.txt"},
		{"clean", ":set aw\r:n\r", "b.txt: 3 lines, 20 characters", "b.txt"},
		{"wn", "x:wn\r", "a.txt: 2 lines, 11 characters.\nb.txt: 3 lines, 20 characters" + key, "b.txt"},
		{"wn-append", "x:wn>> h\r", "h: new file: 2 lines, 11 characters." + long, "a.txt"},
		{"wn-range", "x:1,1wn h\r", "h: new file: 1 lines, 5 characters." + long, "a.txt"},
		{"wn-last", ":n\rx:wn\r", "b.txt: 3 lines, 19 characters; No more files to edit.", "b.txt"},
		{"directory", ":e d\r", "Warning: d is not a regular file.\nd: unmodified: line 1" + key, "d"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := argFixture(t, "a.txt", "b.txt")
			if err := os.Mkdir("d", 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile("tags", []byte("foo\tc.txt\t2\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			drive(e, c.keys)
			got := d554Tail(e)
			if e.scr.name != c.file || got != c.want {
				t.Errorf("in %s, messages\n%s\nwant %s and\n%s", e.scr.name, got, c.file, c.want)
			}
		})
	}
}

// D554: :wq, :x, ZZ and :wn in a temporary buffer write it, say so, and then
// warn that leaving loses it.
func TestTwoMessagesTemporaryBuffer(t *testing.T) {
	for _, keys := range []string{":wq\r", ":x\r", "ZZ", ":wn\r"} {
		e := argFixture(t)
		tmp, err := e.MakeTempFile()
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Open(tmp); err != nil {
			t.Fatal(err)
		}
		e.SetTemporary()
		drive(e, "ix\x1b"+keys)
		got := d554Tail(e)
		if !strings.Contains(got, ": 1 lines, 2 characters.") || !strings.Contains(got, "\nFile is a temporary; exit will discard modifications") ||
			!strings.Contains(got, "Press any key to continue") || e.ShouldQuit() {
			t.Errorf("%q: quit %v, messages\n%s", keys, e.ShouldQuit(), got)
		}
		if b, _ := os.ReadFile(tmp); string(b) != "x\n" {
			t.Errorf("%q: file %q", keys, b)
		}
	}
}

// D554: a new screen on a directory has the warning ahead of its status
// line. (As in nvi the new screen's modeline is then drawn over the warning,
// D471.)
func TestTwoMessagesNewScreen(t *testing.T) {
	for _, cmd := range []string{"E d", "vsplit d"} {
		e := argFixture(t, "a.txt")
		if err := os.Mkdir("d", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := e.exExecute(cmd); err != nil {
			t.Fatal(err)
		}
		q := e.msgQueue
		if e.scr.name != "d" || len(q) == 0 || q[len(q)-1] != (queuedMsg{text: "Warning: d is not a regular file", kind: MsgError}) ||
			e.scr.msg != "d: unmodified: line 1" {
			t.Errorf("%s: in %s, messages %v, %q", cmd, e.scr.name, q, e.scr.msg)
		}
	}
}

// D554: in ex mode both are printed, the write's message first.
func TestTwoMessagesInExMode(t *testing.T) {
	e := argFixture(t, "a.txt", "b.txt")
	e.EnterEx()
	e.TakeMessage()
	var got []string
	for _, cmd := range []string{"set aw", "1d", "n", "1d", "wn"} {
		got = append(got, e.ExFeedLine(cmd)...)
	}
	want := "a two|a.txt: 1 lines, 6 characters|b.txt: 3 lines, 20 characters|b two|b.txt: 2 lines, 14 characters|No more files to edit"
	if s := strings.Join(got, "|"); s != want {
		t.Errorf("got  %s\nwant %s", s, want)
	}
}
