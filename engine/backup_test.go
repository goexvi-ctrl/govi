package engine

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// backupEngine opens f.txt ("hello\n") in a fresh directory, sets the backup
// option to pat and changes the buffer, ready for a :w.
func backupEngine(t *testing.T, pat string) (*Engine, string) {
	t.Helper()
	e, _, p := newTestEngine(t, "hello\n")
	if err := e.exExecute("set backup=" + pat); err != nil {
		t.Fatal(err)
	}
	drive(e, "x")
	return e, p
}

func readOr(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		return "<" + err.Error() + ">"
	}
	return string(b)
}

// D433: a backup name that does not exist is created with O_CREAT|O_EXCL
// (nvi common/exf.c file_backup), so a dangling symbolic link there fails
// with "File exists" and nothing is created at its target. The failed
// backup stops a :w; a :w! reports it and writes the file (FS_FORCE).
func TestBackupDanglingLinkD433(t *testing.T) {
	e, p := backupEngine(t, "%.bak")
	missing := filepath.Join(filepath.Dir(p), "missing")
	if err := os.Symlink(missing, p+".bak"); err != nil {
		t.Fatal(err)
	}
	err := e.exExecute("w")
	if want := "Error: %.bak: File exists"; err == nil || err.Error() != want {
		t.Fatalf(":w: %v, want %q", err, want)
	}
	if _, err := os.Lstat(missing); err == nil {
		t.Fatal(":w created the link's target")
	}
	if got := readOr(t, p); got != "hello\n" {
		t.Fatalf("file after the failed :w = %q", got)
	}

	if err := e.exExecute("w!"); err != nil {
		t.Fatalf(":w!: %v", err)
	}
	if _, err := os.Lstat(missing); err == nil {
		t.Fatal(":w! created the link's target")
	}
	if got := readOr(t, p); got != "ello\n" {
		t.Fatalf("file after :w! = %q, want the buffer", got)
	}
	if len(e.msgQueue) != 1 || e.msgQueue[0].text != "Error: %.bak: File exists" || e.msgQueue[0].kind != MsgError {
		t.Fatalf("queued messages %+v, want the backup error", e.msgQueue)
	}
	if !strings.HasSuffix(e.scr.msg, "f.txt: 1 lines, 5 characters") {
		t.Fatalf("message %q, want the write's", e.scr.msg)
	}
}

// D433: an existing backup must be a regular file (stat follows a link)
// owned by the user and not readable or writable by group or others; the
// execute bits do not count. A link to such a file of the user's own is
// followed and the file rewritten, as nvi does. Messages name the option's
// value, not the expanded name.
func TestBackupExistingD433(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, bak string)
		err   string // "" for a backup made
		check string // the file the backup lands in, relative to the dir
	}{
		{"dir", func(t *testing.T, bak string) { mustDo(t, os.Mkdir(bak, 0o700)) },
			"%.bak: not a regular file", ""},
		{"fifo", func(t *testing.T, bak string) { mustDo(t, syscall.Mkfifo(bak, 0o600)) },
			"%.bak: not a regular file", ""},
		{"group-readable", func(t *testing.T, bak string) { mustDo(t, os.WriteFile(bak, []byte("old\n"), 0o640)) },
			"%.bak: accessible by a user other than the owner", ""},
		{"exec-bits", func(t *testing.T, bak string) { mustDo(t, os.WriteFile(bak, []byte("old\n"), 0o711)) },
			"", "f.txt.bak"},
		{"private", func(t *testing.T, bak string) { mustDo(t, os.WriteFile(bak, []byte("old old old\n"), 0o600)) },
			"", "f.txt.bak"},
		{"link-to-own", func(t *testing.T, bak string) {
			own := filepath.Join(filepath.Dir(bak), "own")
			mustDo(t, os.WriteFile(own, []byte("own\n"), 0o600))
			mustDo(t, os.Symlink(own, bak))
		}, "", "own"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, p := backupEngine(t, "%.bak")
			c.setup(t, p+".bak")
			err := e.exExecute("w")
			if c.err != "" {
				if err == nil || err.Error() != c.err {
					t.Fatalf(":w: %v, want %q", err, c.err)
				}
				if got := readOr(t, p); got != "hello\n" {
					t.Fatalf("file written after a failed backup: %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf(":w: %v", err)
			}
			if got := readOr(t, filepath.Join(filepath.Dir(p), c.check)); got != "hello\n" {
				t.Fatalf("backup = %q, want the old text", got)
			}
		})
	}
}

// D433: a backup that resolves to a file owned by someone else is refused
// with nvi's "not owned by you", even when it is private.
func TestBackupNotOwnedD433(t *testing.T) {
	var other string
	for _, p := range []string{"/etc/hosts", "/etc/passwd", "/bin/sh"} {
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() && !backupOwned(info) {
			other = p
			break
		}
	}
	if other == "" {
		t.Skip("no regular file owned by another user found")
	}
	e, p := backupEngine(t, "%.bak")
	mustDo(t, os.Symlink(other, p+".bak"))
	if err := e.exExecute("w"); err == nil || err.Error() != "%.bak: not owned by you" {
		t.Fatalf(":w: %v, want %q", err, "%.bak: not owned by you")
	}
	// :w! writes the file and keeps the message.
	if err := e.exExecute("w!"); err != nil {
		t.Fatalf(":w!: %v", err)
	}
	if len(e.msgQueue) != 1 || e.msgQueue[0].text != "%.bak: not owned by you" {
		t.Fatalf("queued messages %+v", e.msgQueue)
	}
}

// D433: the other failures are M_SYSERR messages: the file being written
// cannot be read (named as given), the backup's directory cannot be read for
// a versioned name (the expanded name without its number), or the backup
// cannot be created (the option's value).
func TestBackupSysErrorsD433(t *testing.T) {
	t.Run("unreadable", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads a mode 0200 file")
		}
		e, p := backupEngine(t, "%.bak")
		mustDo(t, os.Chmod(p, 0o200))
		if err := e.exExecute("w"); err == nil || err.Error() != "Error: "+p+": Permission denied" {
			t.Fatalf(":w: %v", err)
		}
	})
	t.Run("versioned-nodir", func(t *testing.T) {
		e, p := backupEngine(t, "N%.d/x.bak")
		want := "Error: " + p + ".d/x.bak: No such file or directory"
		if err := e.exExecute("w"); err == nil || err.Error() != want {
			t.Fatalf(":w: %v, want %q", err, want)
		}
	})
	t.Run("nodir", func(t *testing.T) {
		e, _ := backupEngine(t, "%.d/x.bak")
		want := "Error: %.d/x.bak: No such file or directory"
		if err := e.exExecute("w"); err == nil || err.Error() != want {
			t.Fatalf(":w: %v, want %q", err, want)
		}
	})
}

// D433: the versioned name's number is read as sscanf's %d reads it, so
// trailing text after the digits does not hide a number.
func TestBackupVersionScanD433(t *testing.T) {
	e, p := backupEngine(t, "N%.bak")
	mustDo(t, os.WriteFile(p+".bak7~", []byte("x"), 0o600))
	if err := e.exExecute("w"); err != nil {
		t.Fatal(err)
	}
	if got := readOr(t, p+".bak8"); got != "hello\n" {
		t.Fatalf("f.txt.bak8 = %q", got)
	}
	for in, want := range map[string]int{"3": 3, " 4x": 4, "-2": -2, "+5": 5} {
		if v, ok := scanDecimal(in); !ok || v != want {
			t.Errorf("scanDecimal(%q) = %d, %v", in, v, ok)
		}
	}
	for _, in := range []string{"", "x1", "-", " "} {
		if _, ok := scanDecimal(in); ok {
			t.Errorf("scanDecimal(%q) matched", in)
		}
	}
}

func mustDo(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// D454: nvi's file_write backs up every write (common/exf.c file_backup),
// not only a whole-file :w: an appended write and a write of part of the
// file make the backup too, of whatever file they write ('%' in the option
// is still the current file's name). A new file has nothing to back up.
func TestBackupAppendAndRangeD454(t *testing.T) {
	cases := []struct {
		cmd, bak       string // bak "" for no backup
		file, fileText string
	}{
		{"w >> %", "hello\nworld\n", "f.txt", "hello\nworld\nello\nworld\n"},
		{"w! >> %", "hello\nworld\n", "f.txt", "hello\nworld\nello\nworld\n"},
		{"1w!", "hello\nworld\n", "f.txt", "ello\n"},
		{"w >> o.txt", "other\n", "o.txt", "other\nello\nworld\n"},
		{"1w! o.txt", "other\n", "o.txt", "ello\n"},
		{"w >> n.txt", "", "n.txt", "ello\nworld\n"},
		{"1w n.txt", "", "n.txt", "ello\n"},
	}
	for _, c := range cases {
		// No % in the test name: it would be in the temporary directory's
		// name, where :cd expands it.
		t.Run(strings.ReplaceAll(c.cmd, "%", "cur"), func(t *testing.T) {
			e, _, p := newTestEngine(t, "hello\nworld\n")
			dir := filepath.Dir(p)
			os.WriteFile(filepath.Join(dir, "o.txt"), []byte("other\n"), 0o644)
			for _, cmd := range []string{"cd " + dir, "set backup=%.bak"} {
				if err := e.exExecute(cmd); err != nil {
					t.Fatal(err)
				}
			}
			drive(e, "x")
			if err := e.exExecute(c.cmd); err != nil {
				t.Fatalf(":%s: %v", c.cmd, err)
			}
			got := readOr(t, p+".bak")
			if c.bak == "" && !strings.HasPrefix(got, "<") || c.bak != "" && got != c.bak {
				t.Fatalf(":%s: backup %q, want %q", c.cmd, got, c.bak)
			}
			if got := readOr(t, filepath.Join(dir, c.file)); got != c.fileText {
				t.Fatalf(":%s: %s = %q, want %q", c.cmd, c.file, got, c.fileText)
			}
		})
	}
}

// D454: a failed backup stops an appended or partial write, as it stops
// :w (D433); forced, the write reports it and goes on.
func TestBackupAppendFailsD454(t *testing.T) {
	for _, c := range []struct{ cmd, fileText string }{
		{"w >> %", ""},
		{"w! >> %", "hello\nworld\nello\nworld\n"},
		{"1w!", "ello\n"},
	} {
		// No % in the test name: it would be in the temporary directory's
		// name, where :cd expands it.
		t.Run(strings.ReplaceAll(c.cmd, "%", "cur"), func(t *testing.T) {
			e, _, p := newTestEngine(t, "hello\nworld\n")
			if err := e.exExecute("set backup=%.bak"); err != nil {
				t.Fatal(err)
			}
			missing := filepath.Join(filepath.Dir(p), "missing")
			if err := os.Symlink(missing, p+".bak"); err != nil {
				t.Fatal(err)
			}
			drive(e, "x")
			e.Resize(10, 200)
			typeColon(e, c.cmd)
			const want = "Error: %.bak: File exists"
			if got := shownMsgs(e) + strings.Join(e.scr.pendingOutput, "\n"); !strings.Contains(got, want) {
				t.Fatalf(":%s: message %q, want %q", c.cmd, got, want)
			}
			if _, err := os.Lstat(missing); err == nil {
				t.Fatalf(":%s created the link's target", c.cmd)
			}
			text := c.fileText
			if text == "" {
				text = "hello\nworld\n"
			}
			if got := readOr(t, p); got != text {
				t.Fatalf(":%s: file %q, want %q", c.cmd, got, text)
			}
		})
	}
}
