package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Regression tests for the write/quit command family against nvi's rules
// (ex/ex_write.c, ex/ex_quit.c, ex/ex_util.c ex_ncheck, vi/v_zexit.c,
// common/exf.c file_init/file_write). NVI_OPERATIONS_DIVERGENCES.md
// D107-D112, D234.

// openArgsEngine starts an engine on an argument list of files in a fresh dir.
func openArgsEngine(t *testing.T, files ...[2]string) (*Engine, []string) {
	t.Helper()
	dir := t.TempDir()
	var paths []string
	for _, f := range files {
		paths = append(paths, writeTemp(t, dir, f[0], f[1]))
	}
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.OpenArgs(paths); err != nil {
		t.Fatal(err)
	}
	e.Resize(10, 200)
	return e, paths
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func msgOf(e *Engine) string { m, _ := (view{e.scr}).Message(); return m }

var abc = [][2]string{{"a.txt", "aaa\nbbb\n"}, {"b.txt", "B\n"}, {"c.txt", "C\n"}}

// D107: :q, :x, :wq and ZZ refuse while files remain in the argument list; the
// same quit issued as the very next command goes through.
func TestQuitWithMoreFilesToEdit(t *testing.T) {
	for _, quit := range []string{":q\r", ":x\r", ":wq\r", "ZZ"} {
		e, _ := openArgsEngine(t, abc...)
		drive(e, quit)
		if e.ShouldQuit() {
			t.Fatalf("%q with 2 files left quit at once", quit)
		}
		// A colon command's message ends in a period, ZZ's does not (D192).
		want := "2 more files to edit"
		if strings.HasPrefix(quit, ":") {
			want += "."
		}
		if got := msgOf(e); !strings.HasSuffix(got, want) {
			t.Fatalf("%q message = %q, want %q", quit, got, want)
		}
		drive(e, quit)
		if !e.ShouldQuit() {
			t.Fatalf("second %q in succession should quit", quit)
		}
	}

	// Any command in between re-arms the check (ex_ncheck's q_ccnt test).
	e, _ := openArgsEngine(t, abc...)
	drive(e, ":q\rj:q\r")
	if e.ShouldQuit() {
		t.Fatal(":q j :q should still refuse")
	}
	// ZZ counts as a quit for the succession rule.
	drive(e, "ZZ")
	if !e.ShouldQuit() {
		t.Fatal(":q then ZZ in succession should quit")
	}

	// A forced quit never checks; neither does the last file of the list.
	e, _ = openArgsEngine(t, abc...)
	drive(e, ":q!\r")
	if !e.ShouldQuit() {
		t.Fatal(":q! should quit")
	}
	e, _ = openArgsEngine(t, abc...)
	drive(e, ":n\r:n\r:q\r")
	if !e.ShouldQuit() {
		t.Fatal(":q on the last file should quit")
	}
}

// D107: a modified buffer is written first, then the quit is refused, and both
// messages show (nvi joins them on the message line).
func TestWriteQuitMoreFilesWritesFirst(t *testing.T) {
	for _, quit := range []string{":wq\r", ":x\r", "ZZ"} {
		e, paths := openArgsEngine(t, abc...)
		drive(e, "x"+quit)
		if e.ShouldQuit() {
			t.Fatalf("x%q quit with files left", quit)
		}
		if got := readFile(t, paths[0]); got != "aa\nbbb\n" {
			t.Fatalf("x%q wrote %q", quit, got)
		}
		want := ": 2 lines, 7 characters; 2 more files to edit"
		if strings.HasPrefix(quit, ":") {
			want += "." // a colon command's, not ZZ's (D192)
		}
		if got := msgOf(e); !strings.HasSuffix(got, want) {
			t.Fatalf("x%q message = %q", quit, got)
		}
	}
}

// D108: :wn on the last file writes the buffer, then reports there is no next
// file; on an earlier file it writes and advances.
func TestWriteNextOnLastFileWrites(t *testing.T) {
	e, paths := openArgsEngine(t, [2]string{"a.txt", "aaa\n"})
	drive(e, "x:wn\r")
	if got := readFile(t, paths[0]); got != "aa\n" {
		t.Fatalf(":wn on the last file wrote %q, want %q", got, "aa\n")
	}
	if got := msgOf(e); got != paths[0]+": 1 lines, 3 characters; No more files to edit." {
		t.Fatalf(":wn message = %q", got)
	}
	if e.scr.dirty() {
		t.Fatal(":wn should leave the buffer clean after writing")
	}

	e, paths = openArgsEngine(t, abc...)
	drive(e, "x:wn\r")
	if got := readFile(t, paths[0]); got != "aa\nbbb\n" {
		t.Fatalf(":wn wrote %q", got)
	}
	if e.scr.name != paths[1] {
		t.Fatalf(":wn moved to %q, want %q", e.scr.name, paths[1])
	}
}

// D109: a partial range is not written over the buffer's own file unless
// forced or writeany is set; :wq / :wn / :x with such a range stay put.
func TestPartialWriteOwnFileRefused(t *testing.T) {
	const body = "one\ntwo\nthree\n"
	for _, cmd := range []string{":1,2w\r", ":2,3w\r", ":1,2wq\r", ":1,2wn\r", ":1,2w %\r", "x:1,2x\r"} {
		e, paths := openArgsEngine(t, [2]string{"a.txt", body}, [2]string{"b.txt", "B\n"})
		drive(e, cmd)
		if got := msgOf(e); got != "Partial file, not written; use ! to override." {
			t.Fatalf("%q message = %q", cmd, got)
		}
		if got := readFile(t, paths[0]); got != body {
			t.Fatalf("%q changed the file to %q", cmd, got)
		}
		if e.ShouldQuit() || e.scr.name != paths[0] {
			t.Fatalf("%q left the file (quit=%v name=%q)", cmd, e.ShouldQuit(), e.scr.name)
		}
	}
	// Forced, writeany, the whole range, and an append all write.
	e, paths := openArgsEngine(t, [2]string{"a.txt", body})
	drive(e, ":1,2w!\r")
	if got := readFile(t, paths[0]); got != "one\ntwo\n" {
		t.Fatalf(":1,2w! wrote %q", got)
	}
	e, paths = openArgsEngine(t, [2]string{"a.txt", body})
	drive(e, ":set writeany\r:2,3w\r")
	if got := readFile(t, paths[0]); got != "two\nthree\n" {
		t.Fatalf("writeany :2,3w wrote %q", got)
	}
	e, paths = openArgsEngine(t, [2]string{"a.txt", body})
	drive(e, ":1,3w\r:1w >> %\r")
	if got := readFile(t, paths[0]); got != body+"one\n" {
		t.Fatalf(":1,3w then :1w >> %% gave %q", got)
	}
}

// D111 / D234: an address of 0 or past the end of the file is refused before
// any write command runs, and :q takes no address at all.
func TestWriteCommandAddressChecks(t *testing.T) {
	cases := []struct{ cmd, want string }{
		{"0w z.txt", "The write command doesn't permit an address of 0"},
		{"1,9w z.txt", "Illegal address: only 2 lines in the file"},
		{"9w z.txt", "Illegal address: only 2 lines in the file"},
		{"9w", "Illegal address: only 2 lines in the file"},
		{"5,9w", "Illegal address: only 2 lines in the file"},
		{"9w!", "Illegal address: only 2 lines in the file"},
		{"0w", "The write command doesn't permit an address of 0"},
		{"9w !cat", "Illegal address: only 2 lines in the file"},
		{"9wq", "Illegal address: only 2 lines in the file"},
		{"3x", "Illegal address: only 2 lines in the file"},
		{"0x", "The xit command doesn't permit an address of 0"},
		{"0wn", "The wn command doesn't permit an address of 0"},
		{"3wq", "Illegal address: only 2 lines in the file"},
		{"3q", "Usage: q[uit][!]"},
		{"1q", "Usage: q[uit][!]"},
	}
	for _, c := range cases {
		e, paths := openArgsEngine(t, [2]string{"t", "a\nb\n"})
		err := e.exExecute(c.cmd)
		if err == nil || err.Error() != c.want {
			t.Fatalf(":%s err = %v, want %q", c.cmd, err, c.want)
		}
		if e.ShouldQuit() {
			t.Fatalf(":%s quit", c.cmd)
		}
		if got := readFile(t, paths[0]); got != "a\nb\n" {
			t.Fatalf(":%s changed the file to %q", c.cmd, got)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(paths[0]), "z.txt")); err == nil {
			t.Fatalf(":%s created z.txt", c.cmd)
		}
	}
	// An empty file has no line 1 to address; the default range still writes.
	e, paths := openArgsEngine(t, [2]string{"e.txt", ""})
	if err := e.exExecute("1w z"); err == nil || err.Error() != "Illegal address: the file is empty" {
		t.Fatalf(":1w on an empty file err = %v", err)
	}
	if err := e.exExecute("w"); err != nil {
		t.Fatalf(":w on an empty file: %v", err)
	}
	if got := readFile(t, paths[0]); got != "" {
		t.Fatalf(":w on an empty file wrote %q", got)
	}
}

// D112: only :write has the "!cmd" filter form; for :wq, :wn and :x the
// argument is a file name, so "!cat > out" is three names and is refused.
func TestWriteQuitBangIsAFileName(t *testing.T) {
	e, paths := openArgsEngine(t, [2]string{"a.txt", "aaa\n"})
	dir := filepath.Dir(paths[0])
	out := filepath.Join(dir, "out.txt")
	for _, c := range []struct{ cmd, want string }{
		{"wq !cat > " + out, "!cat > " + out + ": expanded into too many file names"},
		{"wn !cat > " + out, "!cat > " + out + ": expanded into too many file names"},
		{"x !cat > " + out, "Usage: [line [,line]] x[it][!] [file]"},
	} {
		err := e.exExecute(c.cmd)
		if err == nil || err.Error() != c.want {
			t.Fatalf(":%s err = %v, want %q", c.cmd, err, c.want)
		}
		if e.ShouldQuit() {
			t.Fatalf(":%s quit", c.cmd)
		}
		if _, err := os.Stat(out); err == nil {
			t.Fatalf(":%s ran the command", c.cmd)
		}
	}
	// A single "!name" word is written as a file of that name.
	if err := e.exExecute("cd " + dir); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("wq !bang"); err != nil {
		t.Fatalf(":wq !bang: %v", err)
	}
	if got := readFile(t, filepath.Join(dir, "!bang")); got != "aaa\n" {
		t.Fatalf(":wq !bang wrote %q", got)
	}
	if !e.ShouldQuit() {
		t.Fatal(":wq !bang should quit after writing")
	}
}

// D110: a file without write permission opens with readonly set, so the
// unforced writes refuse. A forced write replaces the file (decided 2026-12-07;
// nvi says "Permission denied") and the file keeps its mode.
func TestReadonlyAtOpenForUnwritableFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write a mode-0444 file")
	}
	dir := t.TempDir()
	ro := writeTemp(t, dir, "ro.txt", "alpha\nbeta\n")
	other := writeTemp(t, dir, "other.txt", "other\n")
	rw := writeTemp(t, dir, "rw.txt", "rw\n")
	for _, p := range []string{ro, other} {
		if err := os.Chmod(p, 0o444); err != nil {
			t.Fatal(err)
		}
	}
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if err := e.OpenArgs([]string{ro}); err != nil {
		t.Fatal(err)
	}
	e.Resize(10, 200)
	if !e.scr.opts.Bool("readonly") {
		t.Fatal("a mode-0444 file should open with readonly set")
	}
	if got := e.fileStatus(); !strings.Contains(got, "readonly") {
		t.Fatalf("^G = %q, want readonly", got)
	}
	for _, c := range []struct{ keys, want string }{
		{"x:w\r", "Read-only file, not written; use ! to override."},
		{":wq\r", "Read-only file, not written; use ! to override."},
		{":x\r", "Read-only file, not written; use ! to override."},
		{"ZZ", "Read-only file, not written"},
	} {
		drive(e, c.keys)
		if got := msgOf(e); got != c.want {
			t.Fatalf("%q message = %q, want %q", c.keys, got, c.want)
		}
		if e.ShouldQuit() {
			t.Fatalf("%q quit", c.keys)
		}
	}
	if got := readFile(t, ro); got != "alpha\nbeta\n" {
		t.Fatalf("an unforced write changed the 0444 file to %q", got)
	}

	mode := func(p string) os.FileMode {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		return fi.Mode().Perm()
	}
	drive(e, ":w!\r")
	if got := readFile(t, ro); got != "lpha\nbeta\n" {
		t.Fatalf(":w! left the 0444 file as %q (msg %q)", got, msgOf(e))
	}
	if m := mode(ro); m != 0o444 {
		t.Fatalf(":w! changed the file mode to %o", m)
	}
	if e.scr.modified {
		t.Fatal(":w! left the buffer modified")
	}
	drive(e, ":w! "+other+"\r")
	if got := readFile(t, other); got != "lpha\nbeta\n" {
		t.Fatalf(":w! other left the 0444 target as %q (msg %q)", got, msgOf(e))
	}
	if m := mode(other); m != 0o444 {
		t.Fatalf(":w! other changed the target's mode to %o", m)
	}

	// Editing a writable file drops the readonly that the permissions set.
	drive(e, ":e! "+rw+"\r")
	if e.scr.opts.Bool("readonly") {
		t.Fatal(":e of a writable file should clear readonly")
	}
	// ...but not a readonly the user asked for (-R / :set readonly).
	drive(e, ":set readonly\r:e! "+ro+"\r:e! "+rw+"\r")
	if !e.scr.opts.Bool("readonly") {
		t.Fatal(":set readonly should survive editing files")
	}
}

// D107 in ex mode: each ex command counts, so "q" twice in a row quits.
func TestExModeQuitWithMoreFilesToEdit(t *testing.T) {
	e, _ := openArgsEngine(t, abc...)
	drive(e, "Q")
	drive(e, "q\r")
	if e.ShouldQuit() {
		t.Fatal("ex-mode q with 2 files left quit at once")
	}
	drive(e, "q\r")
	if !e.ShouldQuit() {
		t.Fatal("a second q in succession should quit")
	}
}

// D113: only a complete write (the whole buffer, not appended) clears the
// modified flag (nvi common/exf.c file_write: FS_ALL && !FS_APPEND), so :wn
// after an append or a partial-range write to another file refuses to leave
// the still-modified buffer (ex_next's file_m1) unless forced. The write
// itself has already happened.
func TestWriteNextIncompleteWriteStays(t *testing.T) {
	const want = "File modified since last complete write; write or use ! to override"
	for _, tc := range []struct{ keys, target, wrote string }{
		{"x:wn>> b.txt\r", "b.txt", "B\naa\nbbb\n"},
		{"x:wn >> b.txt\r", "b.txt", "B\naa\nbbb\n"},
		{"x:1wn d.txt\r", "d.txt", "aa\n"},
	} {
		e, paths := openArgsEngine(t, abc...)
		dir := filepath.Dir(paths[0])
		t.Chdir(dir)
		drive(e, tc.keys)
		if got := readFile(t, filepath.Join(dir, tc.target)); got != tc.wrote {
			t.Fatalf("%q wrote %q to %s, want %q", tc.keys, got, tc.target, tc.wrote)
		}
		if e.scr.name != paths[0] {
			t.Fatalf("%q moved to %q, want to stay on %q", tc.keys, e.scr.name, paths[0])
		}
		if !e.scr.dirty() {
			t.Fatalf("%q left the buffer unmodified", tc.keys)
		}
		if got := msgOf(e); !strings.HasSuffix(got, "; "+want+".") {
			t.Fatalf("%q message = %q", tc.keys, got)
		}
		if got := readFile(t, paths[0]); got != "aaa\nbbb\n" {
			t.Fatalf("%q wrote the buffer's own file: %q", tc.keys, got)
		}
	}

	// Forced: the append happens and the edits are dropped for the next file.
	e, paths := openArgsEngine(t, abc...)
	t.Chdir(filepath.Dir(paths[0]))
	drive(e, "x:wn! >> b.txt\r")
	if e.scr.name != paths[1] {
		t.Fatalf(":wn! >> moved to %q, want %q", e.scr.name, paths[1])
	}
	if got := readFile(t, paths[0]); got != "aaa\nbbb\n" {
		t.Fatalf(":wn! >> wrote the buffer's own file: %q", got)
	}

	// autowrite: file_m1 writes the buffer's own file, then switches.
	e, paths = openArgsEngine(t, abc...)
	t.Chdir(filepath.Dir(paths[0]))
	drive(e, ":set aw\rx:wn >> b.txt\r")
	if e.scr.name != paths[1] {
		t.Fatalf("aw :wn >> moved to %q, want %q", e.scr.name, paths[1])
	}
	if got := readFile(t, paths[0]); got != "aa\nbbb\n" {
		t.Fatalf("aw :wn >> left the own file as %q", got)
	}

	// A whole-buffer write to another name counts as complete in nvi (the
	// modified flag is cleared), so :wn d.txt and :1,$wn d.txt still switch.
	for _, keys := range []string{"x:wn d.txt\r", "x:1,$wn d.txt\r"} {
		e, paths = openArgsEngine(t, abc...)
		dir := filepath.Dir(paths[0])
		t.Chdir(dir)
		drive(e, keys)
		if got := readFile(t, filepath.Join(dir, "d.txt")); got != "aa\nbbb\n" {
			t.Fatalf("%q wrote %q", keys, got)
		}
		if e.scr.name != paths[1] {
			t.Fatalf("%q moved to %q, want %q", keys, e.scr.name, paths[1])
		}
	}
}

// TestWriteOtherClearsModified: a write of the whole buffer to another file
// clears the modified flag, as nvi's file_write does (FS_ALL without
// FS_APPEND, common/exf.c), so :n and :q are allowed afterwards (D258). An
// append or a partial range leaves the buffer modified.
func TestWriteOtherClearsModified(t *testing.T) {
	for _, tc := range []struct {
		keys  string
		dirty bool
	}{
		{"x:w d.txt\r", false},
		{"x:w! d.txt\r", false},
		{"x:1,$w d.txt\r", false},
		{"x:w >> d.txt\r", true},
		{"x:1w d.txt\r", true},
	} {
		e, paths := openArgsEngine(t, abc...)
		t.Chdir(filepath.Dir(paths[0]))
		drive(e, tc.keys)
		if got := e.scr.dirty(); got != tc.dirty {
			t.Fatalf("%q: modified = %v, want %v", tc.keys, got, tc.dirty)
		}
		if got := readFile(t, paths[0]); got != "aaa\nbbb\n" {
			t.Fatalf("%q wrote the buffer's own file: %q", tc.keys, got)
		}
	}

	// :n after :w other switches without a complaint.
	e, paths := openArgsEngine(t, abc...)
	t.Chdir(filepath.Dir(paths[0]))
	drive(e, "x:w d.txt\r:n\r")
	if e.scr.name != paths[1] {
		t.Fatalf(":w d.txt then :n stayed on %q (msg %q), want %q", e.scr.name, msgOf(e), paths[1])
	}
}
