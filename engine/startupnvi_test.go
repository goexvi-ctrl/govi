//go:build unix

package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// startupDir makes a directory with f.txt, g.txt and a tags file, a home
// directory under it, and makes it the current directory. The startup
// variables are cleared; the caller sets the one it tests.
func startupDir(t *testing.T) (dir, home string) {
	t.Helper()
	dir = t.TempDir()
	home = filepath.Join(dir, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"f.txt":  "one\ntwo\n",
		"g.txt":  "gg1\ngg2\n",
		"tags":   "foo\tg.txt\t/^gg2$/\n",
		"s.exrc": "e g.txt\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	t.Setenv("HOME", home)
	unsetEnv(t, "NEXINIT")
	unsetEnv(t, "EXINIT")
	return dir, home
}

// loadWith runs the startup with EXINIT set to exinit.
func loadWith(t *testing.T, exinit string) *Engine {
	t.Helper()
	t.Setenv("EXINIT", exinit)
	e := newBareEngine(t)
	t.Cleanup(func() { e.Close() })
	if err := e.LoadStartup(); err != nil {
		t.Fatal(err)
	}
	return e
}

// D387: started in $HOME with "set exrc", the home .exrc is also ./.exrc;
// nvi reads it once (ex/ex_init.c: the local file is skipped when it has the
// home file's device and inode). A hard link is the same file; a copy is not.
// Each reading of the file below sets lisp, so it counts the readings in the
// lisp messages: one reading gives one (lisp goes on), two give three (the
// second reading turns it off and on again).
func TestStartupHomeExrcReadOnceD387(t *testing.T) {
	const body = "set exrc\nset nolisp\nset lisp\n"
	count := func(e *Engine) int {
		n := 0
		for _, l := range e.TakeStartupOutput() {
			if strings.HasSuffix(l, lispMsg) {
				n++
			}
		}
		return n
	}
	for _, name := range []string{".exrc", ".nexrc"} {
		t.Run("cwd is home "+name, func(t *testing.T) {
			_, home := startupDir(t)
			if err := os.WriteFile(filepath.Join(home, name), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Chdir(home)
			e := newBareEngine(t)
			if err := e.LoadStartup(); err != nil {
				t.Fatal(err)
			}
			if n := count(e); n != 1 {
				t.Fatalf("%s read %d times (lisp messages), want once", name, (n+1)/2)
			}
		})
	}
	t.Run("hard link", func(t *testing.T) {
		dir, home := startupDir(t)
		if err := os.WriteFile(filepath.Join(home, ".exrc"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(filepath.Join(home, ".exrc"), filepath.Join(dir, ".exrc")); err != nil {
			t.Skip(err)
		}
		e := newBareEngine(t)
		if err := e.LoadStartup(); err != nil {
			t.Fatal(err)
		}
		if n := count(e); n != 1 {
			t.Fatalf("linked .exrc gave %d lisp messages, want 1", n)
		}
	})
	t.Run("copy", func(t *testing.T) {
		dir, home := startupDir(t)
		for _, p := range []string{filepath.Join(home, ".exrc"), filepath.Join(dir, ".exrc")} {
			if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		e := newBareEngine(t)
		if err := e.LoadStartup(); err != nil {
			t.Fatal(err)
		}
		if n := count(e); n != 3 {
			t.Fatalf("copied .exrc gave %d lisp messages, want 3 (read twice)", n)
		}
	})
}

// D388: a startup command that edits a file makes it the first file; the
// command-line files follow it in the argument list (nvi common/main.c).
// The startup runs in ex, so the file starts on its last line, and the
// commands after the edit run on it.
func TestStartupEditsFirstFileD388(t *testing.T) {
	cases := []struct {
		exinit string
		name   string
		line   int64
		ai     bool
	}{
		{"e g.txt", "g.txt", 2, false},
		{"e! g.txt", "g.txt", 2, false},
		{"edit g.txt", "g.txt", 2, false},
		{"ex g.txt", "g.txt", 2, false},
		{"n g.txt", "g.txt", 2, false},
		{"tag foo", "g.txt", 2, false},
		{"so s.exrc", "g.txt", 2, false},
		{"e +1 g.txt", "g.txt", 1, false},
		{"e g.txt|set ai", "g.txt", 2, true},
		{"e g.txt\nset ai", "g.txt", 2, true},
		{"e nofile.txt\nset ai", "nofile.txt", 1, true},
	}
	for _, c := range cases {
		t.Run(c.exinit, func(t *testing.T) {
			startupDir(t)
			e := loadWith(t, c.exinit)
			if out := e.TakeStartupOutput(); len(out) != 0 {
				t.Fatalf("startup output %q", out)
			}
			if !e.StartupFile() || e.scr.name != c.name {
				t.Fatalf("StartupFile %v, file %q; want %q", e.StartupFile(), e.scr.name, c.name)
			}
			if e.scr.cursor.Line != c.line {
				t.Errorf("cursor line %d, want %d", e.scr.cursor.Line, c.line)
			}
			if got := e.scr.opts.Bool("autoindent"); got != c.ai {
				t.Errorf("autoindent %v, want %v", got, c.ai)
			}
			e.FollowStartupFile([]string{"f.txt"})
			if want := []string{c.name, "f.txt"}; !reflect.DeepEqual(e.scr.argv, want) || e.scr.argIdx != 0 {
				t.Errorf("argv %q (index %d), want %q", e.scr.argv, e.scr.argIdx, want)
			}
		})
	}
}

// D388: with no command-line files the argument list is the one the startup
// commands left: none after :e, the :n list after :n.
func TestStartupEditsNoFileArgsD388(t *testing.T) {
	startupDir(t)
	e := loadWith(t, "e g.txt")
	e.FollowStartupFile(nil)
	if e.scr.argv != nil {
		t.Errorf(":e: argv %q, want none", e.scr.argv)
	}
	startupDir(t)
	e = loadWith(t, "n g.txt f.txt")
	e.FollowStartupFile(nil)
	if want := []string{"g.txt", "f.txt"}; !reflect.DeepEqual(e.scr.argv, want) {
		t.Errorf(":n: argv %q, want %q", e.scr.argv, want)
	}
	// :n f.txt g.txt with f.txt on the command line: the list is the
	// edited file, then the argument (nvi: "[f.txt] f.txt").
	startupDir(t)
	e = loadWith(t, "n f.txt g.txt")
	e.FollowStartupFile([]string{"f.txt"})
	if want := []string{"f.txt", "f.txt"}; !reflect.DeepEqual(e.scr.argv, want) {
		t.Errorf(":n f.txt g.txt: argv %q, want %q", e.scr.argv, want)
	}
}

// D388: :e with no name and no file edits a new temporary file, as vi does
// when started with no file; Close removes it.
func TestStartupEditNoNameD388(t *testing.T) {
	startupDir(t)
	t.Setenv("EXINIT", "e\nset ai")
	e := newBareEngine(t)
	if err := e.LoadStartup(); err != nil {
		t.Fatal(err)
	}
	tmp := e.scr.name
	if !e.StartupFile() || !e.IsTemporary() || !strings.Contains(filepath.Base(tmp), "vi.") {
		t.Fatalf("file %q temporary %v", tmp, e.IsTemporary())
	}
	if !e.scr.opts.Bool("autoindent") {
		t.Error("the command after :e did not run")
	}
	if _, err := os.Stat(tmp); err != nil {
		t.Fatalf("temporary file: %v", err)
	}
	e.Close()
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Errorf("temporary file left after Close: %v", err)
	}
}

// D388: once a startup source has edited a file, the later sources run on
// it: the local .exrc here deletes a line of the file the home one edited.
// The :d autoprints the new current line on nvi's ex screen (D427).
func TestStartupLaterSourceHasFileD388(t *testing.T) {
	dir, home := startupDir(t)
	if err := os.WriteFile(filepath.Join(home, ".exrc"), []byte("set exrc\ne g.txt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".exrc"), []byte("1d\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := newBareEngine(t)
	t.Cleanup(func() { e.removeRecovery(); e.Close() })
	if err := e.LoadStartup(); err != nil {
		t.Fatal(err)
	}
	if out := e.TakeStartupOutput(); !reflect.DeepEqual(out, []string{"gg2"}) {
		t.Fatalf("startup output %q", out)
	}
	if got := e.scr.store.Lines(); e.scr.name != "g.txt" || got != 1 {
		t.Fatalf("file %q has %d lines, want g.txt with 1", e.scr.name, got)
	}
}

// D388, D390: before a file is read in, nvi fails any address, and a command
// whose default address is looked up in the file (:r, :a, :pu, :=, :co ...),
// with "Command failed, no file read in yet."; the commands that work on the
// text otherwise say which command needs a file. :& and :~ look for the
// previous RE first; an M_INFO message has no place in front.
func TestStartupNoFileMessagesD390(t *testing.T) {
	const failed = "Command failed, no file read in yet."
	cases := []struct{ exinit, want string }{
		{"r g.txt", "EXINIT, 1: " + failed},
		{"r !echo x", "EXINIT, 1: " + failed},
		{"vi g.txt", "EXINIT, 1: " + failed},
		{"1,2d", "EXINIT, 1: " + failed},
		{"0d", "EXINIT, 1: " + failed},
		{"%p", "EXINIT, 1: " + failed},
		{"'a", "EXINIT, 1: " + failed},
		{"/x/", "EXINIT, 1: " + failed},
		{"2", "EXINIT, 1: " + failed},
		{"a", "EXINIT, 1: " + failed},
		{"pu", "EXINIT, 1: " + failed},
		{"=", "EXINIT, 1: " + failed},
		{"co0", "EXINIT, 1: " + failed},
		{"m0", "EXINIT, 1: " + failed},
		{"d", "EXINIT, 1: The delete command requires that a file have already been read in"},
		{"w", "EXINIT, 1: The write command requires that a file have already been read in"},
		{"c", "EXINIT, 1: The change command requires that a file have already been read in"},
		{"@a", "EXINIT, 1: The @ command requires that a file have already been read in"},
		{"&", "EXINIT, 1: No previous regular expression"},
		{"~", "EXINIT, 1: No previous regular expression"},
		{"tagp", "The tags stack is empty"},
		{"so nonexist", "Error: EXINIT, 1: nonexist: No such file or directory"},
	}
	for _, c := range cases {
		t.Run(c.exinit, func(t *testing.T) {
			startupDir(t)
			e := loadWith(t, c.exinit)
			out := e.TakeStartupOutput()
			if len(out) == 0 || out[0] != c.want {
				t.Fatalf("startup output %q, want %q first", out, c.want)
			}
		})
	}
}

// D390: nvi's msgq writes a system error's "Error: " before the place it
// adds, in every source: EXINIT, a :source'd file, -c.
func TestStartupSysErrPrefixD390(t *testing.T) {
	startupDir(t)
	e := loadWith(t, "map x dd\nso nonexist\nmap y yy")
	want := []string{
		"Error: EXINIT, 2: nonexist: No such file or directory",
		"EXINIT, 2: Ex command failed: pending commands discarded",
	}
	if out := e.TakeStartupOutput(); !reflect.DeepEqual(out, want) {
		t.Errorf("EXINIT: %q, want %q", out, want)
	}

	dir, _ := startupDir(t)
	if err := os.WriteFile(filepath.Join(dir, "b.ex"), []byte("so nonexist\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e = loadWith(t, "")
	err := e.exExecute("so b.ex")
	if want := "Error: b.ex, 1: nonexist: No such file or directory"; err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf(":so: %v, want %q", err, want)
	}

	if err := e.Open("f.txt"); err != nil {
		t.Fatal(err)
	}
	e.RunStartupCmd("so nonexist", false)
	if out := e.TakeStartupOutput(); len(out) == 0 || out[0] != "Error: -c option, 1: nonexist: No such file or directory" {
		t.Errorf("-c: %q", out)
	}
}

// D389: a :! in a startup source runs on the terminal and leaves ex's
// closing "!" with the startup messages, so the host asks for Enter before
// the first screen; a failing utility is reported first, with its place.
// The rest of the source still runs.
func TestStartupBangD389(t *testing.T) {
	startupDir(t)
	t.Setenv("EXINIT", "!true\n!false\nset ai")
	fe := &termStub{}
	e := New(fe, Options{})
	t.Cleanup(func() { e.Close() })
	if err := e.LoadStartup(); err != nil {
		t.Fatal(err)
	}
	if want := []string{"true", "false"}; !reflect.DeepEqual(fe.ran, want) {
		t.Errorf("ran on the terminal %q, want %q", fe.ran, want)
	}
	want := []string{"!", "EXINIT, 2: false: exited with status 1", "!"}
	if out := e.TakeStartupOutput(); !reflect.DeepEqual(out, want) {
		t.Errorf("startup output %q, want %q", out, want)
	}
	if !e.scr.opts.Bool("autoindent") {
		t.Error("the rest of EXINIT did not run")
	}

	// A host with no terminal to give (GoVi.app) runs it in the capture
	// path; the "!" is still queued (the GUI does not show it).
	startupDir(t)
	e = loadWith(t, "!true")
	if out := e.TakeStartupOutput(); !reflect.DeepEqual(out, []string{"!"}) {
		t.Errorf("capture host: startup output %q", out)
	}
}

// D391: a startup file that is there but cannot be read fails the startup
// with nvi's M_SYSERR text, naming the file as it was opened.
func TestStartupUnreadableExrcD391(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a mode 000 file")
	}
	for _, name := range []string{".exrc", ".nexrc"} {
		t.Run(name, func(t *testing.T) {
			dir, _ := startupDir(t)
			p := filepath.Join(dir, name)
			if err := os.WriteFile(p, []byte("set ai\n"), 0o000); err != nil {
				t.Fatal(err)
			}
			t.Setenv("EXINIT", "set exrc")
			e := newBareEngine(t)
			err := e.LoadStartup()
			if want := "Error: " + name + ": Permission denied"; err == nil || err.Error() != want {
				t.Fatalf("LoadStartup: %v, want %q", err, want)
			}
		})
	}
	t.Run("home", func(t *testing.T) {
		_, home := startupDir(t)
		p := filepath.Join(home, ".exrc")
		if err := os.WriteFile(p, []byte("set ai\n"), 0o000); err != nil {
			t.Fatal(err)
		}
		e := newBareEngine(t)
		err := e.LoadStartup()
		if want := "Error: " + p + ": Permission denied"; err == nil || err.Error() != want {
			t.Fatalf("LoadStartup: %v, want %q", err, want)
		}
	})
	// A local file stat(2) cannot reach is taken as not there.
	t.Run("unreachable", func(t *testing.T) {
		dir, _ := startupDir(t)
		if err := os.WriteFile(filepath.Join(dir, ".nexrc"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("EXINIT", "set exrc")
		e := newBareEngine(t)
		e.SetLaunchContext(LaunchContext{Cwd: filepath.Join(dir, ".nexrc")})
		if err := e.LoadStartup(); err != nil {
			t.Fatalf("LoadStartup: %v", err)
		}
	})
}

// D398: nvi's f_lisp says "The lisp option is not implemented" whenever the
// lisp option changes, without failing the command: the other words of the
// :set are processed, and a startup source goes on.
func TestLispMessageD398(t *testing.T) {
	startupDir(t)
	e := loadWith(t, "set ai lisp sw=2\nset ts=4")
	if out := e.TakeStartupOutput(); !reflect.DeepEqual(out, []string{"EXINIT, 1: " + lispMsg}) {
		t.Errorf("EXINIT: %q", out)
	}
	o := e.scr.opts
	if !o.Bool("autoindent") || !o.Bool("lisp") || o.Int("shiftwidth") != 2 || o.Int("tabstop") != 4 {
		t.Errorf("EXINIT options not all set")
	}

	if err := e.Open("f.txt"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		cmd, msg string
	}{
		{"set nolisp", lispMsg},
		{"set nolisp", ""}, // unchanged: no message
		{"set lisp ai", lispMsg},
		{"set lisp?", "lisp"},
	} {
		e.scr.msg = ""
		if err := e.exExecute(c.cmd); err != nil {
			t.Fatalf("%s: %v", c.cmd, err)
		}
		if e.scr.msg != c.msg {
			t.Errorf("%s: message %q, want %q", c.cmd, e.scr.msg, c.msg)
		}
	}
	// With an error the command fails, and both messages are given, in
	// the order of the words.
	err := e.exExecute("set nolisp bogus")
	want := lispMsg + "\nset: no bogus option: 'set all' gives all option values"
	if err == nil || err.Error() != want {
		t.Errorf("set nolisp bogus: %v, want %q", err, want)
	}

	// -c: the message has the -c place.
	e.RunStartupCmd("set lisp", false)
	if out := e.TakeStartupOutput(); !reflect.DeepEqual(out, []string{"-c option, 1: " + lispMsg}) {
		t.Errorf("-c: %q", out)
	}
}

// D398: -l sets lisp and showmatch before the startup; its message is
// printed by ex before the first prompt, and never shown by vi.
func TestLispArgD398(t *testing.T) {
	e := newBareEngine(t)
	e.SetLispArg(false)
	if !e.scr.opts.Bool("lisp") || !e.scr.opts.Bool("showmatch") {
		t.Fatal("-l did not set lisp and showmatch")
	}
	if m := e.TakeExStartMessages(); m != nil {
		t.Errorf("vi: messages %q", m)
	}
	e = newBareEngine(t)
	e.SetLispArg(true)
	if m := e.TakeExStartMessages(); !reflect.DeepEqual(m, []string{lispMsg}) {
		t.Errorf("ex: messages %q", m)
	}
	if m := e.TakeExStartMessages(); m != nil {
		t.Errorf("taken twice: %q", m)
	}
}

// D399: a NEXINIT or EXINIT that is set counts even when it is empty (nvi
// ex/ex_init.c: getenv() != NULL): it keeps EXINIT and the home startup
// files from being read.
func TestStartupEmptyInitVarD399(t *testing.T) {
	setup := func(t *testing.T) {
		_, home := startupDir(t)
		if err := os.WriteFile(filepath.Join(home, ".nexrc"), []byte("set sw=2\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	load := func(t *testing.T) *Engine {
		e := newBareEngine(t)
		if err := e.LoadStartup(); err != nil {
			t.Fatal(err)
		}
		return e
	}
	t.Run("EXINIT empty", func(t *testing.T) {
		setup(t)
		t.Setenv("EXINIT", "")
		if e := load(t); e.scr.opts.Int("shiftwidth") != 8 {
			t.Error("the home .nexrc was read")
		}
	})
	t.Run("NEXINIT empty", func(t *testing.T) {
		setup(t)
		t.Setenv("NEXINIT", "")
		t.Setenv("EXINIT", "set ai")
		e := load(t)
		if e.scr.opts.Int("shiftwidth") != 8 || e.scr.opts.Bool("autoindent") {
			t.Error("EXINIT or the home .nexrc was read")
		}
	})
	t.Run("unset", func(t *testing.T) {
		setup(t)
		if e := load(t); e.scr.opts.Int("shiftwidth") != 2 {
			t.Error("the home .nexrc was not read")
		}
	})
}
