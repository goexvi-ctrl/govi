package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// busyFrontend records the busy messages the engine shows (BusyIndicator),
// and can press ^C when one appears.
type busyFrontend struct {
	captureFrontend
	e         *Engine
	busy      []string
	interrupt bool // call Interrupt when a busy message is shown
}

func (f *busyFrontend) ShowBusy(msg string) {
	f.busy = append(f.busy, msg)
	if msg != "" && f.interrupt {
		f.e.Interrupt()
	}
}

// writeRecFile writes a recovery file by hand into recdir under base, with
// orig in its File header.
func writeRecFile(t *testing.T, recdir, base, orig, text string) string {
	t.Helper()
	p := filepath.Join(recdir, base)
	body := fmt.Sprintf("%s\nFile: %s\nTime: 1\nLines: 1\n\n%s", recoverMagic, orig, text)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// newScanEngine makes an engine with the open-time check on, a private
// recdir, and a busyFrontend, with its clock stepping by step at each read.
func newScanEngine(t *testing.T, step time.Duration) (*Engine, *busyFrontend, string) {
	t.Helper()
	fe := &busyFrontend{}
	e := New(fe, Options{})
	cleanupEngine(t, e)
	fe.e = e
	e.SetRecoveryCheck(true)
	recdir := t.TempDir()
	e.exExecute("set recdir=" + recdir)
	clock := time.Unix(1000, 0)
	e.now = func() time.Time {
		clock = clock.Add(step)
		return clock
	}
	return e, fe, recdir
}

func openMsg(t *testing.T, e *Engine, path string) string {
	t.Helper()
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	msg, _ := (view{e.scr}).Message()
	return msg
}

// The slow-scan threshold is one second, and the message says how to stop.
func TestRecoveryScanDefaults(t *testing.T) {
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if recoveryScanWarnAfter != time.Second || e.recScanWarn != time.Second {
		t.Errorf("threshold = %v (engine %v), want 1s", recoveryScanWarnAfter, e.recScanWarn)
	}
	if !strings.Contains(recoveryScanMsg, "^C") {
		t.Errorf("busy message %q does not say ^C stops it", recoveryScanMsg)
	}
}

// A scan that finishes before the threshold shows no busy message; one that
// runs past it shows recoveryScanMsg once and takes it down at the end, and
// the open still finds the recovery file.
func TestRecoveryScanSlowMessage(t *testing.T) {
	dir := t.TempDir()
	path := writeTemp(t, dir, "f.txt", "data\n")

	e, fe, recdir := newScanEngine(t, 100*time.Millisecond)
	for i := range 5 {
		writeRecFile(t, recdir, fmt.Sprintf("recover.f.txt.%d", i), "other/f.txt", "x\n")
	}
	writeRecFile(t, recdir, "recover.f.txt.9", path, "x\n")
	if msg := openMsg(t, e, path); !strings.Contains(msg, "recovery file exists") {
		t.Fatalf("fast scan: open message = %q, want the recovery warning", msg)
	}
	if len(fe.busy) != 0 {
		t.Fatalf("fast scan showed busy messages %q", fe.busy)
	}

	e.releaseLocks() // a file locked by another editor is not looked up
	e, fe, recdir = newScanEngine(t, 400*time.Millisecond)
	for i := range 5 {
		writeRecFile(t, recdir, fmt.Sprintf("recover.f.txt.%d", i), "other/f.txt", "x\n")
	}
	writeRecFile(t, recdir, "recover.f.txt.9", path, "x\n")
	if msg := openMsg(t, e, path); !strings.Contains(msg, "recovery file exists") {
		t.Fatalf("slow scan: open message = %q, want the recovery warning", msg)
	}
	if want := []string{recoveryScanMsg, ""}; strings.Join(fe.busy, "|") != strings.Join(want, "|") {
		t.Fatalf("slow scan busy messages = %q, want %q", fe.busy, want)
	}
}

// A ^C while the slow scan runs stops it: the file opens, the message says
// the search was interrupted instead of warning, and the interrupt is
// consumed, so it cannot stop the next command.
func TestRecoveryScanInterrupt(t *testing.T) {
	dir := t.TempDir()
	path := writeTemp(t, dir, "f.txt", "data\n")
	e, fe, recdir := newScanEngine(t, 400*time.Millisecond)
	fe.interrupt = true
	for i := range 5 {
		writeRecFile(t, recdir, fmt.Sprintf("recover.f.txt.%d", i), path, "x\n")
	}
	msg := openMsg(t, e, path)
	if want := "f.txt: search for recovery files interrupted"; !strings.HasSuffix(msg, want) {
		t.Fatalf("open message = %q, want ...%q", msg, want)
	}
	if bufText(e) != "data" {
		t.Fatalf("buffer = %q, want the file", bufText(e))
	}
	if e.Interrupted() {
		t.Fatal("the scan left the interrupt set")
	}
	if got := strings.Join(fe.busy, "|"); got != recoveryScanMsg+"|" {
		t.Fatalf("busy messages = %q, want the message then its removal", fe.busy)
	}
	// The same, through Input (:e), as a frontend's out-of-band ^C does.
	e.releaseLocks() // a file locked by another editor is not looked up
	e2, fe2, recdir2 := newScanEngine(t, 400*time.Millisecond)
	fe2.interrupt = true
	for i := range 5 {
		writeRecFile(t, recdir2, fmt.Sprintf("recover.f.txt.%d", i), path, "x\n")
	}
	drive(e2, ":e "+path+"\r")
	if msg, _ := (view{e2.scr}).Message(); !strings.Contains(msg, "search for recovery files interrupted") {
		t.Fatalf(":e message = %q, want the interrupted note", msg)
	}
	if e2.scr.name != path {
		t.Fatalf(":e did not open the file: name %q", e2.scr.name)
	}
}

// Off (govi -N), in a batch script, and with the clock past the threshold,
// the open looks at nothing: no busy message and no warning.
func TestRecoveryCheckOffAndBatch(t *testing.T) {
	dir := t.TempDir()
	path := writeTemp(t, dir, "f.txt", "data\n")
	for _, batch := range []bool{false, true} {
		e, fe, recdir := newScanEngine(t, time.Hour)
		writeRecFile(t, recdir, "recover.f.txt.1", path, "x\n")
		if batch {
			e.SetBatchMode()
		} else {
			e.SetRecoveryCheck(false)
		}
		if msg := openMsg(t, e, path); strings.Contains(msg, "recover") {
			t.Errorf("batch=%v: open message = %q, want no recovery warning", batch, msg)
		}
		if len(fe.busy) != 0 {
			t.Errorf("batch=%v: busy messages %q, want none", batch, fe.busy)
		}
	}
}

// The scan reads only the files named for the file (recover.<base>.*). A
// file for f.txt under another name is not looked at -- syncRecovery makes
// sure govi never leaves one (TestRecoveryFileFollowsRename).
func TestRecoveryScanNarrowed(t *testing.T) {
	dir := t.TempDir()
	path := writeTemp(t, dir, "f.txt", "data\n")
	e, _, recdir := newScanEngine(t, 0)
	writeRecFile(t, recdir, "recover.g.txt.1", path, "x\n")
	if msg := openMsg(t, e, path); strings.Contains(msg, "recover") {
		t.Fatalf("open message = %q: a file not named for f.txt was read", msg)
	}
	// A FIFO is not opened: that would wait for a writer.
	if err := syscall.Mkfifo(filepath.Join(recdir, "recover.f.txt.0"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeRecFile(t, recdir, "recover.f.txt.2", path, "x\n")
	if msg := openMsg(t, e, path); !strings.Contains(msg, "recovery file exists") {
		t.Fatalf("open message = %q, want the recovery warning", msg)
	}
}

// Only the header is read when scanning: the text after it is left alone
// until a file is recovered, and a header that does not end within
// maxRecoveryHeader bytes is not a recovery file.
func TestRecoveryHeaderOnly(t *testing.T) {
	recdir := t.TempDir()
	p := writeRecFile(t, recdir, "recover.f.txt.1", "f.txt", "one\ntwo\n")
	rec, err := readRecoveryHeader(p)
	if err != nil {
		t.Fatal(err)
	}
	if rec.orig != "f.txt" || rec.mtime != 1 || rec.lines != nil {
		t.Fatalf("header = %+v", rec)
	}
	if err := readRecoveryBody(rec); err != nil {
		t.Fatal(err)
	}
	if len(rec.lines) != 2 || string(rec.lines[0]) != "one" || string(rec.lines[1]) != "two" {
		t.Fatalf("body = %q", rec.lines)
	}
	long := filepath.Join(recdir, "recover.long.1")
	data := recoverMagic + "\nFile: long\n" + strings.Repeat("x", maxRecoveryHeader) + "\n\nbody\n"
	if err := os.WriteFile(long, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readRecoveryHeader(long); err == nil {
		t.Fatal("an unbounded header was accepted")
	}
	// ListRecoverable reads headers only and still lists the file.
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.exExecute("set recdir=" + recdir)
	ents, err := e.ListRecoverable()
	if err != nil || len(ents) != 1 || ents[0].Orig != "f.txt" {
		t.Fatalf("ListRecoverable = %+v, %v", ents, err)
	}
}

// fullScan is the scan before it was narrowed: every recover.* file in recdir
// whose File header is name.
func fullScan(t *testing.T, recdir, name string) []string {
	t.Helper()
	all, _ := filepath.Glob(filepath.Join(recdir, "recover.*"))
	var out []string
	for _, p := range all {
		if rec, err := readRecoveryHeader(p); err == nil && rec.orig == name {
			out = append(out, p)
		}
	}
	return out
}

// checkRecNames checks that every recovery file in recdir is named for the
// name in its header, so the narrowed scan finds whatever a full scan finds.
func checkRecNames(t *testing.T, recdir string) {
	t.Helper()
	all, _ := filepath.Glob(filepath.Join(recdir, "recover.*"))
	for _, p := range all {
		rec, err := readRecoveryHeader(p)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		if !strings.HasPrefix(filepath.Base(p), recoveryFilePrefix(rec.orig)) {
			t.Errorf("%s holds File: %s, which a scan for it would not read", filepath.Base(p), rec.orig)
		}
	}
}

// When the buffer's name changes, the recovery file is renamed to match at
// its next write, so the narrowed scan never misses it: :f name, a temporary
// buffer written to a named file, and SaveAs.
func TestRecoveryFileFollowsRename(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeTemp(t, dir, "f.txt", "one\ntwo\n")
	e, _, recdir := newScanEngine(t, 0)
	if err := e.Open("f.txt"); err != nil {
		t.Fatal(err)
	}
	drive(e, "x")
	old := e.scr.recoverPath
	if !strings.HasPrefix(filepath.Base(old), "recover.f.txt.") {
		t.Fatalf("recovery file %q", old)
	}
	drive(e, ":f g.txt\r")
	// Until the next write the file still holds the old name: both scans
	// find it for f.txt.
	checkRecNames(t, recdir)
	drive(e, "x")
	e.SyncRecovery()
	if !strings.HasPrefix(filepath.Base(e.scr.recoverPath), "recover.g.txt.") {
		t.Fatalf("after :f g.txt and an edit, recovery file %q", e.scr.recoverPath)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old recovery file %s still there", old)
	}
	checkRecNames(t, recdir)
	for _, name := range []string{"f.txt", "g.txt"} {
		got, _ := e.scanRecovery(name, false)
		full := fullScan(t, recdir, name)
		if (got != nil) != (len(full) > 0) {
			t.Errorf("scan for %s found %v, full scan %v", name, got, full)
		}
	}
	if rec, _ := e.scanRecovery("g.txt", false); rec == nil || rec.path != e.scr.recoverPath {
		t.Fatalf("scan for g.txt = %+v, want %s", rec, e.scr.recoverPath)
	}
	// :preserve after a rename makes its snapshot under the new name; the
	// session's file, not written since, keeps the old name and header.
	drive(e, ":f h.txt\r")
	drive(e, ":preserve\r")
	checkRecNames(t, recdir)
	if n := len(fullScan(t, recdir, "h.txt")); n != 1 {
		t.Fatalf("after :preserve, %d files for h.txt, want 1", n)
	}

	// A temporary buffer (govi with no file) written to a named file.
	tmp := writeTemp(t, dir, "vi.tmp123", "")
	e2, _, recdir2 := newScanEngine(t, 0)
	if err := e2.Open(tmp); err != nil {
		t.Fatal(err)
	}
	e2.SetTemporary()
	drive(e2, "ihello\x1b")
	drive(e2, ":w named.txt\r")
	drive(e2, "x")
	e2.SyncRecovery()
	checkRecNames(t, recdir2)
	if rec, _ := e2.scanRecovery("named.txt", false); rec == nil {
		t.Fatal("no recovery file found for named.txt")
	}

	// A file name with a "*" in it.
	e3, _, recdir3 := newScanEngine(t, 0)
	writeTemp(t, dir, "a*b", "star\n")
	if err := e3.Open("a*b"); err != nil {
		t.Fatal(err)
	}
	drive(e3, "x")
	checkRecNames(t, recdir3)
	if rec, _ := e3.scanRecovery("a*b", false); rec == nil {
		t.Fatalf("no recovery file found for a*b: %v", fullScan(t, recdir3, "a*b"))
	}
}

// The newest recovery file for a name wins, as before; Recover reads its text.
func TestRecoveryScanNewest(t *testing.T) {
	e, _, recdir := newScanEngine(t, 0)
	a := writeRecFile(t, recdir, "recover.f.txt.a", "f.txt", "old\n")
	b := writeRecFile(t, recdir, "recover.f.txt.b", "f.txt", "new\n")
	os.WriteFile(b, []byte(recoverMagic+"\nFile: f.txt\nTime: 5\nLines: 1\n\nnew\n"), 0o600)
	if rec, _ := e.scanRecovery("f.txt", false); rec == nil || rec.path != b {
		t.Fatalf("scan = %+v, want %s", rec, b)
	}
	if err := e.Recover("f.txt"); err != nil {
		t.Fatal(err)
	}
	if bufText(e) != "new" {
		t.Fatalf("recovered %q", bufText(e))
	}
	e.removeRecovery() // the test owns the files
	_ = a
}
