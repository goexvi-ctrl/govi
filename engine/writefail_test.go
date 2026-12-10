//go:build unix

package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// writeFailHelperEnv, when set, makes TestWriteFailHelper run: it lowers the
// process's file size limit, which a test must not do in the main test
// process, so TestWriteFailUnderFileSizeLimit runs it in a child.
const writeFailHelperEnv = "GOVI_WRITEFAIL_HELPER"

// TestWriteFailUnderFileSizeLimit covers a write that fails part way (G-1):
// under a 512-byte RLIMIT_FSIZE the write(2) of a 2000-byte file fails with
// EFBIG (the Go runtime ignores SIGXFSZ). nvi's ex_writefp (ex/ex_write.c)
// checks each write and reports "Error: name: File too large"; govi used to
// drop the error and rename a 512-byte temp file over the original, clear
// modified and delete the recovery file. Since writes go into the file
// (D522), the safety copy fails under the limit too, so an unforced write is
// refused and a forced one truncates the file. The checks run in a child
// process (TestWriteFailHelper), which can lower its own limit safely.
func TestWriteFailUnderFileSizeLimit(t *testing.T) {
	if os.Getenv(writeFailHelperEnv) != "" {
		t.Skip("in the helper process")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestWriteFailHelper$", "-test.v", "-test.count=1")
	cmd.Env = append(os.Environ(), writeFailHelperEnv+"=1", "GOTERM_ORACLE_PRESERVE="+t.TempDir())
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: TestWriteFailHelper") {
		t.Fatalf("helper failed (%v):\n%s", err, out)
	}
}

func TestWriteFailHelper(t *testing.T) {
	if os.Getenv(writeFailHelperEnv) == "" {
		t.Skip("run by TestWriteFailUnderFileSizeLimit")
	}
	big := strings.Repeat(strings.Repeat("A", 99)+"\n", 20) // 2000 bytes
	e, _, path := newTestEngine(t, big)
	dir := filepath.Dir(path)
	if err := e.exExecute("1s/A/B/"); err != nil {
		t.Fatal(err)
	}
	// The recovery file is written before the limit is lowered.
	e.syncRecovery(e.scr.exf, true)
	rec := e.scr.recoverPath
	if rec == "" {
		t.Fatal("no recovery file after a change")
	}

	// A second engine, for the in-place write from the vi ':' prompt; it
	// is made now, as the fixture is larger than the limit.
	e2, _, path2 := newTestEngine(t, big)
	dir2 := filepath.Dir(path2)
	e2.Resize(23, 40) // the two messages do not fit on one row
	e2.SetCwd(dir2)
	if err := e2.exExecute("1s/A/B/"); err != nil {
		t.Fatal(err)
	}

	var old syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
		t.Fatal(err)
	}
	lim := old
	lim.Cur = 512
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &lim); err != nil {
		t.Fatal(err)
	}
	restored := false
	restore := func() {
		if !restored {
			syscall.Setrlimit(syscall.RLIMIT_FSIZE, &old)
			restored = true
		}
	}
	defer restore()

	noTemps := func(what string) {
		t.Helper()
		if m, _ := filepath.Glob(filepath.Join(dir, ".govi-*")); len(m) > 0 {
			t.Errorf("%s: temp files left: %v", what, m)
		}
	}
	unchanged := func(what string) {
		t.Helper()
		if got, _ := os.ReadFile(path); string(got) != big {
			t.Errorf("%s: file changed to %d bytes, want the original %d", what, len(got), len(big))
		}
	}
	wantErr := "Error: " + path + ": File too large"
	// Under the limit the safety copy of the 2000-byte text cannot be
	// written either (D522): an unforced write is refused, and the file and
	// the old recovery file are left as they were.
	refusal := path + ": no safety copy (" + rec + ": File too large), not written; use ! to override"

	// :w -- the whole-file save.
	err := e.exExecute("w")
	if err == nil || err.Error() != refusal {
		t.Errorf(":w error = %v, want %q", err, refusal)
	}
	unchanged(":w")
	noTemps(":w")
	if !e.scr.modified {
		t.Error(":w: a refused write cleared modified")
	}
	if e.scr.writeFailed != "" {
		t.Errorf(":w: a refused write counts as failed (%q)", e.scr.writeFailed)
	}
	if e.scr.recoverPath != rec {
		t.Errorf(":w: recovery path %q, want %q kept", e.scr.recoverPath, rec)
	}
	if _, err := os.Stat(rec); err != nil {
		t.Errorf(":w: recovery file gone: %v", err)
	}

	// :wq -- the write is refused, so the editor does not quit.
	if err := e.exExecute("wq"); err == nil || err.Error() != refusal {
		t.Errorf(":wq error = %v, want %q", err, refusal)
	}
	if e.ShouldQuit() {
		t.Error(":wq quit after a refused write")
	}
	unchanged(":wq")

	// :1,10w other -- a range write to a new file: nothing is lost, so
	// no copy is made, and the write fails at the limit, with nvi's
	// warning (it gives it for every failed write that is not an append).
	other := filepath.Join(dir, "other")
	wantOther := "Error: " + other + ": File too large\n" + other + ": WARNING: FILE TRUNCATED"
	if err := e.exExecute("1,10w " + other); err == nil || err.Error() != wantOther {
		t.Errorf(":1,10w error = %v, want %q", err, wantOther)
	}
	if fi, err := os.Stat(other); err != nil || fi.Size() != 512 {
		t.Errorf(":1,10w: %s is %v (%v), want 512 bytes", other, fi, err)
	}
	noTemps(":1,10w")
	if e.scr.writeFailed != other {
		t.Errorf(":1,10w: failed write %q, want %q", e.scr.writeFailed, other)
	}

	// :w >> app -- an append writes in place; the error is reported, with
	// no truncation warning (nvi gives none for an append).
	app := filepath.Join(dir, "app")
	if err := os.WriteFile(app, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("w >> " + app); err == nil || err.Error() != "Error: "+app+": File too large" {
		t.Errorf(":w >> error = %v", err)
	}

	// The vi ':' prompt shows the refusal on the status line.
	keys(e, ":w\r")
	if e.scr.msg != refusal || e.scr.msgKind != MsgError {
		t.Errorf("vi :w message %q (kind %v), want %q", e.scr.msg, e.scr.msgKind, refusal)
	}
	unchanged("vi :w")
	if !e.scr.modified {
		t.Error("vi :w: a failed write cleared modified")
	}

	// :w! goes on without the copy: the file is truncated and the write
	// fails, so its old text is lost, as nvi's is, and the message says so
	// as nvi's file_write does.
	err = e.exExecute("w!")
	want := wantErr + "\n" + path + ": WARNING: FILE TRUNCATED"
	if err == nil || err.Error() != want {
		t.Errorf(":w! error = %v, want %q", err, want)
	}
	if !e.scr.modified {
		t.Error(":w!: a failed write cleared modified")
	}
	if fi, _ := os.Stat(path); fi == nil || fi.Size() != 512 {
		t.Errorf(":w!: file size %v, want 512 (truncated at the limit)", fi)
	}

	// In vi the messages are shown, the warning last, as nvi shows them;
	// the first, naming the recovery file, wraps at 40 columns.
	keys(e2, ":w! f.txt\r")
	lines, _, _ := page(e2)
	all := strings.Join(lines, " ")
	if !strings.HasPrefix(all, "f.txt: no safety copy (") ||
		!strings.HasSuffix(all, " File too large). Error: f.txt: File too large. f.txt: WARNING: FILE TRUNCATED.") {
		t.Errorf("vi :w!: lines %q", lines)
	}
	keys(e2, "\r")
	if !e2.scr.modified {
		t.Error("vi :w!: a failed write cleared modified")
	}

	// With the limit back, the same write succeeds and clears modified.
	restore()
	if err := e.exExecute("w"); err != nil {
		t.Fatalf(":w after the limit is raised: %v", err)
	}
	if e.scr.modified {
		t.Error(":w did not clear modified")
	}
	if got, _ := os.ReadFile(path); string(got) != "B"+big[1:] {
		t.Errorf("file after :w = %q...", got[:min(len(got), 10)])
	}
	noTemps("final :w")
}

// A write to something that is not a regular file is not fsync'ed (nvi
// ex_writefp syncs only S_ISREG), so appending to /dev/null succeeds.
func TestWriteAppendDevNull(t *testing.T) {
	e, _, _ := newTestEngine(t, "a\nb\n")
	if err := e.exExecute("w >> /dev/null"); err != nil {
		t.Fatalf(":w >> /dev/null: %v", err)
	}
	if !strings.Contains(e.scr.msg, "2 lines, 4 characters") {
		t.Errorf("message %q", e.scr.msg)
	}
}

// writeLinesTo goes through a 64 KiB buffer: a large buffer is written in a
// handful of write(2)s, not two per line (G-34), and the bytes are exact.
func TestWriteLargeBufferExact(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 50000; i++ {
		sb.WriteString(strings.Repeat("x", i%37))
		sb.WriteByte('\n')
	}
	want := sb.String()
	e, _, path := newTestEngine(t, want)
	if err := e.exExecute("w!"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != want {
		t.Fatalf("file differs after :w (%d bytes, want %d)", len(got), len(want))
	}
	out := filepath.Join(filepath.Dir(path), "part")
	if err := e.exExecute("2,40000w " + out); err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(want, "\n")
	if got, _ := os.ReadFile(out); string(got) != strings.Join(lines[1:40000], "") {
		t.Fatalf("range write differs (%d bytes)", len(got))
	}
}
