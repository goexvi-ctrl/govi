package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// D530: the backup option's value is expanded as a file name argument is
// (nvi common/exf.c file_backup, argv_exp2): quotes, "~" and "$VAR" are the
// shell's, '%' and '#' are file names, and the result must be one word. All
// but the cases marked govi were checked against nvi.
func TestBackupNameExpansionD530(t *testing.T) {
	const tooMany = " expanded into too many file names"
	cases := []struct {
		file, pat string
		want      string // the backup's name in the directory
		err       string
	}{
		{"f", "%.bak", "f.bak", ""},
		{"f", "'%.bak'", "f.bak", ""},
		{"f", "\"%.bak\"", "f.bak", ""},
		{"f", "N'%.bak'", "f.bak1", ""},
		{"f", "$BK.bak", "envname.bak", ""},
		{"f", "~/x.bak", "home/x.bak", ""},
		{"f", "%%.bak", "ff.bak", ""},
		{"f", `\%.bak`, "%.bak", ""},
		{"f", "!.bak", "!.bak", ""},
		{"f", "`basename %`.b", "f.b", ""},
		{"f", "$(basename %).b", "f.b", ""},
		{"f", "{a,b}.bak", "", "{a,b}.bak" + tooMany},
		{"f", "a b.bak", "", "a b.bak" + tooMany},
		{"f", "$NOSUCH", "", "Shell expansion failed"},
		{"f", "*.old", "*.old", ""}, // what /bin/sh makes of it
		{"f", "#.bak", "", "No filename to substitute for #"},

		// govi: the file's name stands for itself, whatever is in it, and
		// a quoted blank is part of the name.
		{"my file", "%.bak", "my file.bak", ""},
		{"my file", "'%.bak'", "my file.bak", ""},
		{"my file", "$BK.%", "envname.my file", ""},
		{"my file", "\"$(basename %)\".b", "my file.b", ""},
		{"it's", "%.bak", "it's.bak", ""},
		{"it's", "'%.bak'", "it's.bak", ""},
		{"it's $BK", "\"%.bak\"", "it's $BK.bak", ""},
		{"`x` $(y) \\", "'%'.\"%\".$BK", "`x` $(y) \\.`x` $(y) \\.envname", ""},
		{"a`b'$c\\ d", "\"`basename %`.b\"", "a`b'$c\\ d.b", ""},
		{"f", "'old copy'", "old copy", ""},
	}
	for _, c := range cases {
		t.Run(c.file+" "+c.pat, func(t *testing.T) {
			if out, _ := exec.Command("/bin/sh", "-c", "echo {a,b}").Output(); string(out) != "a b\n" && strings.Contains(c.pat, "{") {
				t.Skip("this /bin/sh does not expand braces")
			}
			d := t.TempDir()
			mustDo(t, os.Mkdir(filepath.Join(d, "home"), 0o700))
			t.Setenv("HOME", filepath.Join(d, "home"))
			t.Setenv("BK", "envname")
			t.Setenv("NOSUCH", "")
			e := backupDirEngine(t, d, c.file)
			e.scr.opts.s["shell"] = "/bin/sh"
			e.scr.opts.s["backup"] = c.pat
			drive(e, "x")
			err := e.exExecute("w")
			if c.err != "" {
				if err == nil || err.Error() != c.err {
					t.Fatalf(":w: %v, want %q", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := readOr(t, filepath.Join(d, c.want)); got != "hello\n" {
				t.Fatalf("backup %q = %q; directory has %q", c.want, got, dirNames(d))
			}
			if got := readOr(t, filepath.Join(d, c.file)); got != "ello\n" {
				t.Fatalf("file = %q", got)
			}
		})
	}
}

// D530: with the secure option the shell is not run and an unforced write
// stops; a value without a shellmeta character needs no shell.
func TestBackupNameSecureD530(t *testing.T) {
	d := t.TempDir()
	e := backupDirEngine(t, d, "my file")
	e.scr.opts.b["secure"] = true
	e.scr.opts.s["backup"] = "'%.bak'"
	drive(e, "x")
	if err := e.exExecute("w"); err == nil || !strings.HasPrefix(err.Error(), "Shell expansions not supported") {
		t.Fatalf(":w: %v", err)
	}
	e.scr.opts.s["backup"] = "%.bak"
	mustDo(t, e.exExecute("w"))
	if got := readOr(t, filepath.Join(d, "my file.bak")); got != "hello\n" {
		t.Fatalf("backup = %q", got)
	}
}

// D530: '%' of a buffer that has no name is the name it is written to.
func TestBackupNameUnnamedD530(t *testing.T) {
	for _, temp := range []bool{false, true} { // true as in "govi" with no file
		d := t.TempDir()
		mustDo(t, os.WriteFile(filepath.Join(d, "g"), []byte("old\n"), 0o600))
		name := ""
		if temp {
			name = "vi.tmp"
		}
		e := backupDirEngine(t, d, name)
		e.scr.tempFile = temp
		e.scr.opts.s["backup"] = "%.bak"
		drive(e, "inew\x1b")
		mustDo(t, e.exExecute("w! g"))
		if got := readOr(t, filepath.Join(d, "g.bak")); got != "old\n" {
			t.Fatalf("temp %v: backup = %q; directory has %q", temp, got, dirNames(d))
		}
	}
}

func dirNames(d string) []string {
	ents, _ := os.ReadDir(d)
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

// backupDirEngine works in the directory d on the file name ("hello\n"), or on
// an unnamed buffer.
func backupDirEngine(t *testing.T, d, name string) *Engine {
	t.Helper()
	t.Chdir(d)
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	if name != "" {
		mustDo(t, os.WriteFile(filepath.Join(d, name), []byte("hello\n"), 0o600))
	}
	mustDo(t, e.Open(name))
	e.Resize(10, 40)
	return e
}
