package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// D466: a :g/:v body command that changes the file or the screen has already
// run when nvi notices (ex/ex.c, SC_EXIT | SC_EXIT_FORCE | SC_FSWITCH |
// SC_SSWITCH). The effect stands, the rest of the :g is discarded, and the
// report is the global/v line plus "pending commands discarded". A command
// that fails before setting the flag keeps its own message.

func globalDiscard() string {
	return globalScreenMsg + "\n" + pendingDiscardedMsg
}

func exBatchErr(t *testing.T, e *Engine, cmd, want string) {
	t.Helper()
	e.EnterEx()
	if _, err := e.ExBatchLine(cmd); err == nil || err.Error() != want {
		t.Fatalf("%q: %v, want %q", cmd, err, want)
	}
}

func TestGlobalFileScreenQuit(t *testing.T) {
	// The command runs, then the check fires. :q of a clean buffer exits,
	// and the global is still reported as discarded.
	e, _, path := newTestEngine(t, "hello\nworld\n")
	exBatchErr(t, e, "g/h/q", globalDiscard())
	if !e.ShouldQuit() {
		t.Fatal(":g/h/q should still quit")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "hello\nworld\n" {
		t.Fatalf("file %q %v", got, err)
	}

	// :v uses the same text. A trailing command on the line does not run.
	e, _, _ = newTestEngine(t, "hello\nworld\n")
	e.EnterEx()
	out, err := e.ExBatchLine("v/w/q|1p")
	if err == nil || err.Error() != globalDiscard() || len(out) != 0 {
		t.Fatalf("v/w/q|1p: out %q err %v", out, err)
	}

	// A modified buffer refuses :q before SC_EXIT, so there is no global line.
	e, _, path = newTestEngine(t, "hello\nworld\n")
	exBatchErr(t, e, "g/h/s/h/j/|q", "No write since last change (use ! to override)\n"+pendingDiscardedMsg)
	if e.ShouldQuit() {
		t.Fatal("dirty :q must not quit")
	}
	if got := bufText(e); got != "jello\nworld" {
		t.Fatalf("buffer %q, want the substitute kept", got)
	}
	if got, _ := os.ReadFile(path); string(got) != "hello\nworld\n" {
		t.Fatalf("disk %q, want unchanged", got)
	}

	// :w does not set the flag. :x and :wq do, after the write.
	e, _, path = newTestEngine(t, "hello\nworld\n")
	e.EnterEx()
	if _, err := e.ExBatchLine("g/h/w"); err != nil {
		t.Fatal(err)
	}
	if e.ShouldQuit() {
		t.Fatal(":w must not quit")
	}

	e, _, path = newTestEngine(t, "hello\nworld\n")
	exBatchErr(t, e, "g/h/s/h/j/|w|q", globalDiscard())
	if !e.ShouldQuit() {
		t.Fatal("w|q should quit")
	}
	if got, _ := os.ReadFile(path); string(got) != "jello\nworld\n" {
		t.Fatalf("after w|q disk %q", got)
	}

	e, _, path = newTestEngine(t, "hello\nworld\n")
	exBatchErr(t, e, "g/h/s/h/j/|x", globalDiscard())
	if got, _ := os.ReadFile(path); string(got) != "jello\nworld\n" {
		t.Fatalf("after x disk %q", got)
	}

	// Two matches: the first line's quit discards the rest of the :g.
	e, _, _ = newTestEngine(t, "hello\nworld\n")
	exBatchErr(t, e, "g/l/s/l/L/|q!", globalDiscard())
	if got := bufText(e); got != "heLlo\nworld" {
		t.Fatalf("two matches: %q, want only the first line changed", got)
	}
}

func TestGlobalFileScreenSwitch(t *testing.T) {
	e, _, path := newTestEngine(t, "hello\nworld\n")
	other := filepath.Join(filepath.Dir(path), "other.txt")
	if err := os.WriteFile(other, []byte("zzz\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Same file and another file both set SC_FSWITCH. The switch stands.
	exBatchErr(t, e, "g/h/e", globalDiscard())
	if e.scr.name != path || e.ShouldQuit() {
		t.Fatalf("same-file :e name %q quit %v", e.scr.name, e.ShouldQuit())
	}

	e, _, path = newTestEngine(t, "hello\nworld\n")
	other = filepath.Join(filepath.Dir(path), "other.txt")
	if err := os.WriteFile(other, []byte("zzz\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.EnterEx()
	if _, err := e.ExBatchLine("g/h/e " + other); err == nil || err.Error() != globalDiscard() {
		t.Fatalf(":e other: %v", err)
	}
	if e.scr.name != other || bufText(e) != "zzz" {
		t.Fatalf("after :e: name %q buf %q", e.scr.name, bufText(e))
	}
	if got, _ := os.ReadFile(path); string(got) != "hello\nworld\n" {
		t.Fatalf("original disk %q", got)
	}

	// No next file fails before the switch.
	e, _, _ = newTestEngine(t, "hello\nworld\n")
	exBatchErr(t, e, "g/h/n", "No more files to edit\n"+pendingDiscardedMsg)

	e, _, path = newTestEngine(t, "hello\nworld\n")
	next := filepath.Join(filepath.Dir(path), "next.txt")
	if err := os.WriteFile(next, []byte("aaa\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.scr.argv, e.scr.argIdx = []string{path, next}, 0
	exBatchErr(t, e, "g/h/n", globalDiscard())
	if e.scr.name != next {
		t.Fatalf(":n left %q", e.scr.name)
	}

	e, _, path = newTestEngine(t, "hello\nworld\n")
	prev := filepath.Join(filepath.Dir(path), "prev.txt")
	if err := os.WriteFile(prev, []byte("aaa\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.scr.argv, e.scr.argIdx = []string{prev, path}, 1
	exBatchErr(t, e, "g/h/prev", globalDiscard())
	if e.scr.name != prev {
		t.Fatalf(":prev left %q", e.scr.name)
	}

	e, _, path = newTestEngine(t, "hello\nworld\n")
	first := filepath.Join(filepath.Dir(path), "first.txt")
	if err := os.WriteFile(first, []byte("aaa\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.scr.argv, e.scr.argIdx = []string{first, path}, 1
	exBatchErr(t, e, "g/h/rew", globalDiscard())
	if e.scr.name != first {
		t.Fatalf(":rew left %q", e.scr.name)
	}

	e, _, path = newTestEngine(t, "hello\nworld\n")
	nxt := filepath.Join(filepath.Dir(path), "wn.txt")
	if err := os.WriteFile(nxt, []byte("aaa\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.scr.argv, e.scr.argIdx = []string{path, nxt}, 0
	exBatchErr(t, e, "g/h/s/h/j/|wn", globalDiscard())
	if e.scr.name != nxt {
		t.Fatalf(":wn left %q", e.scr.name)
	}
	if got, _ := os.ReadFile(path); string(got) != "jello\nworld\n" {
		t.Fatalf(":wn disk %q", got)
	}
}

func TestGlobalFileScreenViAndEx(t *testing.T) {
	// Vi: the global line is shown (with its period) and the pending line
	// only rings, unless verbose, which joins both and does not ring.
	e, fe, _ := newTestEngine(t, "hello\nworld\n")
	e.Resize(24, 120) // the message has to fit, or it leaves the status row
	b := fe.bells
	drive(e, ":g/h/q\r")
	if !e.ShouldQuit() || fe.bells != b+1 || e.scr.msg != globalScreenMsg+"." {
		t.Fatalf("vi :g/h/q: quit %v bells %d msg %q", e.ShouldQuit(), fe.bells-b, e.scr.msg)
	}

	e, fe, _ = newTestEngine(t, "hello\nworld\n")
	e.Resize(24, 120)
	if err := e.exExecute("set verbose"); err != nil {
		t.Fatal(err)
	}
	b = fe.bells
	drive(e, ":g/h/q\r")
	want := globalScreenMsg + "; " + pendingDiscardedMsg + "."
	if !e.ShouldQuit() || fe.bells != b || e.scr.msg != want {
		t.Fatalf("verbose vi: quit %v bells %d msg %q, want %q", e.ShouldQuit(), fe.bells-b, e.scr.msg, want)
	}

	// Ex mode shows both lines without verbose.
	e, _, _ = newTestEngine(t, "hello\nworld\n")
	e.EnterEx()
	if _, err := e.ExBatchLine("g/h/q"); err == nil || err.Error() != globalDiscard() {
		t.Fatalf("ex: %v", err)
	}

	// :g/./p|q prints the first match, then quits; the second match does not run.
	e, _, _ = newTestEngine(t, "hello\nworld\n")
	e.EnterEx()
	out, err := e.ExBatchLine("g/./p|q")
	if err == nil || err.Error() != globalDiscard() {
		t.Fatalf("p|q: %v", err)
	}
	if len(out) != 1 || out[0] != "hello" {
		t.Fatalf("p|q output %q, want hello only", out)
	}
}

func TestGlobalScreenCommands(t *testing.T) {
	// :vi in vi mode is :edit (SC_FSWITCH), including a re-edit of this file.
	e, _, path := newTestEngine(t, "hello\nworld\n")
	other := filepath.Join(filepath.Dir(path), "vi.txt")
	if err := os.WriteFile(other, []byte("zzz\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.EnterEx()
	// In ex mode :vi with a file name is a usage error, before any switch.
	if _, err := e.ExBatchLine("g/h/vi " + other); err == nil || err.Error() == globalDiscard() {
		t.Fatalf("ex :vi file: %v, want a usage error", err)
	}
	if e.scr.name != path {
		t.Fatalf("ex :vi switched to %q", e.scr.name)
	}

	e, fe, path := newTestEngine(t, "hello\nworld\n")
	e.Resize(24, 120)
	other = filepath.Join(filepath.Dir(path), "vi.txt")
	if err := os.WriteFile(other, []byte("zzz\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b := fe.bells
	drive(e, ":g/h/vi "+other+"\r")
	// A file switch also leaves the new file's status line, so the global
	// text shares the message area; it is still the failure.
	if e.scr.name != other || !strings.Contains(e.scr.msg, globalScreenMsg) || e.ShouldQuit() || fe.bells != b+1 {
		t.Fatalf("vi :vi file: name %q msg %q quit %v bells %d", e.scr.name, e.scr.msg, e.ShouldQuit(), fe.bells-b)
	}

	// :vs and :E open a screen (SC_SSWITCH). The only screen's :bg does not.
	e, _, _ = newTestEngine(t, "hello\nworld\n")
	e.Resize(24, 120)
	drive(e, ":g/h/vs\r")
	if len(e.screens) != 2 || !strings.Contains(e.scr.msg, globalScreenMsg) {
		t.Fatalf(":vs: screens %d msg %q", len(e.screens), e.scr.msg)
	}

	e, _, _ = newTestEngine(t, "hello\nworld\n")
	exBatchErr(t, e, "g/h/bg", "You may not background your only displayed screen\n"+pendingDiscardedMsg)
	if len(e.screens) != 1 {
		t.Fatalf(":bg screens %d", len(e.screens))
	}

	// A same-file tag does not switch. A tag in another file does.
	e, _, path = newTestEngine(t, "hello\nworld\n")
	dir := filepath.Dir(path)
	there := filepath.Join(dir, "there.txt")
	if err := os.WriteFile(there, []byte("zzz\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tags := "here\t" + path + "\t/^hello/\nthere\t" + there + "\t/^zzz/\n"
	tagsPath := filepath.Join(dir, "tags")
	if err := os.WriteFile(tagsPath, []byte(tags), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("set tags=" + tagsPath); err != nil {
		t.Fatal(err)
	}
	e.EnterEx()
	if _, err := e.ExBatchLine("g/h/tag here"); err != nil {
		t.Fatalf("same-file tag: %v", err)
	}
	if e.scr.name != path {
		t.Fatalf("same-file tag left %q", e.scr.name)
	}
	if _, err := e.ExBatchLine("g/h/tag there"); err == nil || err.Error() != globalDiscard() {
		t.Fatalf("other-file tag: %v", err)
	}
	if e.scr.name != there {
		t.Fatalf("tag left %q", e.scr.name)
	}
}

func TestAddressedAtFileScreen(t *testing.T) {
	// An addressed :@ is on the queue (AGV_AT). An unaddressed :@ is not,
	// so its :q just quits.
	e, _, _ := newTestEngine(t, "q\nhello\n")
	e.EnterEx()
	if _, err := e.ExBatchLine("1y a"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ExBatchLine("@a"); err != nil || !e.ShouldQuit() {
		t.Fatalf("unaddressed @a: err %v quit %v", err, e.ShouldQuit())
	}

	e, _, _ = newTestEngine(t, "q\nhello\n")
	e.EnterEx()
	if _, err := e.ExBatchLine("1y a"); err != nil {
		t.Fatal(err)
	}
	want := atScreenMsg + "\n" + pendingDiscardedMsg
	if _, err := e.ExBatchLine("1,2@a"); err == nil || err.Error() != want || !e.ShouldQuit() {
		t.Fatalf("1,2@a: %v quit %v, want %q", err, e.ShouldQuit(), want)
	}

	// Inside :g the @ line is reported before the global line. The buffer
	// is written first so :q is not refused for a modified file.
	e, _, _ = newTestEngine(t, "hello\nworld\n")
	e.EnterEx()
	for _, cmd := range []string{"1s/hello/q!/", "1y a", "1s/q!/hello/", "w"} {
		if _, err := e.ExBatchLine(cmd); err != nil {
			t.Fatalf("%s: %v", cmd, err)
		}
	}
	want = atScreenMsg + "\n" + globalScreenMsg + "\n" + pendingDiscardedMsg
	if _, err := e.ExBatchLine("g/h/1,2@a"); err == nil || err.Error() != want {
		t.Fatalf("g/@: %v, want %q", err, want)
	}
}
