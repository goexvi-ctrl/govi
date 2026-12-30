package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tests for the argument-list and file commands fixed on 2026-12-07: D114
// (:n file ...), D123 (new screens inherit an argument list), D117 (:f
// arguments), D115 (directories), D183 (startup errors), D128 (:mkexrc) and
// D260 (-c on a new file). Each was checked against nvi in goterm.

// argFixture makes main.txt, b.txt, c.txt and a.txt in a fresh directory,
// changes into it, and opens args there (relative names, as typed).
func argFixture(t *testing.T, args ...string) *Engine {
	t.Helper()
	dir := t.TempDir()
	writeTemp(t, dir, "main.txt", "main line 1\nmain line 2\n")
	writeTemp(t, dir, "b.txt", "b one\nb two\nb three\n")
	writeTemp(t, dir, "c.txt", "c one\nc two\n")
	writeTemp(t, dir, "a.txt", "a one\na two\n")
	t.Chdir(dir)
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.Resize(24, 80)
	if err := e.OpenArgs(args); err != nil {
		t.Fatal(err)
	}
	return e
}

func argsText(e *Engine) string {
	if err := e.exExecute("args"); err != nil {
		return "error: " + err.Error()
	}
	return e.scr.msg
}

// D114: file arguments replace the argument list (nvi ex/ex_args.c ex_next).
func TestNextFileArgsReplaceList(t *testing.T) {
	e := argFixture(t, "main.txt")
	if err := e.exExecute("n b.txt c.txt"); err != nil {
		t.Fatal(err)
	}
	if e.scr.name != "b.txt" || argsText(e) != "[b.txt] c.txt" {
		t.Fatalf("after :n b.txt c.txt: file %q, args %q", e.scr.name, argsText(e))
	}
	if err := e.exExecute("n"); err != nil || e.scr.name != "c.txt" {
		t.Fatalf(":n -> %v, file %q", err, e.scr.name)
	}

	e = argFixture(t, "main.txt")
	if err := e.exExecute("n *.txt"); err != nil {
		t.Fatal(err)
	}
	if got := argsText(e); got != "[a.txt] b.txt c.txt main.txt" {
		t.Fatalf(":n *.txt args = %q", got)
	}

	e = argFixture(t, "main.txt")
	if err := e.exExecute("n %"); err != nil {
		t.Fatal(err)
	}
	if got := argsText(e); got != "[main.txt]" {
		t.Fatalf(":n %% args = %q", got)
	}

	// A new file is fine, and so is a file argument at the end of the list.
	e = argFixture(t, "main.txt")
	if err := e.exExecute("n nonexist.txt"); err != nil || e.scr.name != "nonexist.txt" {
		t.Fatalf(":n nonexist.txt -> %v, file %q", err, e.scr.name)
	}
}

// D114: the modified check comes first; a refused :n leaves the list alone.
func TestNextFileArgsModified(t *testing.T) {
	e := argFixture(t, "main.txt")
	drive(e, "x")
	if err := e.exExecute("n b.txt c.txt"); err == nil {
		t.Fatal(":n b.txt c.txt on a modified buffer should fail")
	}
	if e.scr.name != "main.txt" || argsText(e) != "[main.txt]" {
		t.Fatalf("after refused :n: file %q, args %q", e.scr.name, argsText(e))
	}
	if err := e.exExecute("n! b.txt c.txt"); err != nil || e.scr.name != "b.txt" {
		t.Fatalf(":n! -> %v, file %q", err, e.scr.name)
	}
}

// D114: "+cmd" runs once the file is loaded, from the last line.
func TestNextPlusCmd(t *testing.T) {
	e := argFixture(t, "main.txt")
	if err := e.exExecute("n +2 b.txt"); err != nil {
		t.Fatal(err)
	}
	e.scr.scrollToCursor() // the refresh places the screen (D333)
	if e.scr.name != "b.txt" || e.scr.cursor.Line != 2 || e.scr.top != 2 {
		t.Fatalf(":n +2 b.txt: file %q cursor %v top %d", e.scr.name, e.scr.cursor, e.scr.top)
	}

	e = argFixture(t, "main.txt", "b.txt", "c.txt")
	if err := e.exExecute("n +2"); err != nil {
		t.Fatal(err)
	}
	if e.scr.name != "b.txt" || e.scr.cursor.Line != 2 {
		t.Fatalf(":n +2: file %q cursor %v", e.scr.name, e.scr.cursor)
	}
	if got := argsText(e); got != "main.txt [b.txt] c.txt" {
		t.Fatalf(":n +2 args = %q", got)
	}
}

// D114 with today's cursor memory (32cbf96): a file named again by :n comes
// back where it was left.
func TestNextFileArgsCursorMemory(t *testing.T) {
	e := argFixture(t, "main.txt", "b.txt")
	drive(e, "jl")
	if err := e.exExecute("n c.txt"); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("n main.txt"); err != nil {
		t.Fatal(err)
	}
	if e.scr.cursor != (Pos{Line: 2, Col: 1}) {
		t.Fatalf("cursor after returning to main.txt = %v, want 2,1", e.scr.cursor)
	}
}

// D123: a new screen from :Next / :Edit / :vs has an argument list of its own
// file (nvi ex_N_edit: ex_buildargv(sp, NULL, frp->name)).
func TestNewScreenInheritsArgList(t *testing.T) {
	e := argFixture(t, "main.txt", "b.txt", "c.txt")
	if err := e.exExecute("Next"); err != nil {
		t.Fatal(err)
	}
	if e.scr.name != "b.txt" || argsText(e) != "[b.txt]" {
		t.Fatalf(":Next: file %q args %q", e.scr.name, argsText(e))
	}

	e = argFixture(t, "main.txt", "b.txt", "c.txt")
	if err := e.exExecute("Edit b.txt"); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("rew"); err != nil {
		t.Fatalf(":rew in the :Edit screen: %v", err)
	}
	if e.scr.name != "b.txt" {
		t.Fatalf(":rew went to %q", e.scr.name)
	}

	e = argFixture(t, "main.txt", "b.txt", "c.txt")
	if err := e.exExecute("E"); err != nil {
		t.Fatal(err)
	}
	if got := argsText(e); got != "[main.txt]" {
		t.Fatalf(":E args = %q", got)
	}

	// The parent keeps its own list: back in it, :q still counts 2 more.
	e = argFixture(t, "main.txt", "b.txt", "c.txt")
	e.exExecute("Next")
	drive(e, "\x17")
	if e.scr.name != "main.txt" {
		t.Fatalf("^W went to %q", e.scr.name)
	}
	if err := e.exExecute("q"); err == nil || err.Error() != "2 more files to edit" {
		t.Fatalf(":q in the parent = %v", err)
	}
}

// D114/D123: ":N file ..." opens the first file in a new screen whose list is
// the files given. (nvi's ex_buildargv copies the first name into every slot,
// so nvi's list is "[a.txt] a.txt"; govi keeps the names as given.)
func TestNewScreenNextFileArgs(t *testing.T) {
	e := argFixture(t, "main.txt", "b.txt", "c.txt")
	if err := e.exExecute("N a.txt c.txt"); err != nil {
		t.Fatal(err)
	}
	if len(e.screens) != 2 || e.scr.name != "a.txt" || argsText(e) != "[a.txt] c.txt" {
		t.Fatalf(":N a.txt c.txt: %d screens, file %q, args %q", len(e.screens), e.scr.name, argsText(e))
	}
}

func TestArgsAndRewindWithoutList(t *testing.T) {
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.Resize(24, 80)
	e.exExecute("args")
	if e.scr.msg != "No file list to display" || e.scr.msgKind != MsgError {
		t.Fatalf(":args with no list: %q (%v)", e.scr.msg, e.scr.msgKind)
	}
	if err := e.exExecute("rew"); err == nil || err.Error() != "No previous files to rewind" {
		t.Fatalf(":rew with no list: %v", err)
	}
}

// D117: :f expands % and #, and takes no address, no ! and one name at most.
func TestFileCommandArguments(t *testing.T) {
	e := argFixture(t, "main.txt")
	if err := e.exExecute("e b.txt"); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("f #"); err != nil {
		t.Fatal(err)
	}
	if e.scr.name != "main.txt" || e.scr.altFile != "b.txt" || !e.scr.nameChanged {
		t.Fatalf(":f #: name %q alt %q changed %v", e.scr.name, e.scr.altFile, e.scr.nameChanged)
	}
	for _, cmd := range []string{"1f", "f a b", "f! zz"} {
		err := e.exExecute(cmd)
		if err == nil || err.Error() != "Usage: f[ile] [name]" {
			t.Errorf(":%s -> %v, want the usage error", cmd, err)
		}
	}
	if e.scr.name != "main.txt" {
		t.Fatalf("a failed :f renamed the buffer to %q", e.scr.name)
	}

	// Renaming to the same name still marks it changed (nvi FR_NAMECHANGE):
	// a later :w must not overwrite the existing file without !.
	e = argFixture(t, "main.txt")
	e.exExecute("f main.txt")
	if err := e.exExecute("w"); err == nil || !strings.Contains(err.Error(), "exists, not written") {
		t.Fatalf(":w after :f main.txt = %v", err)
	}
}

// D117: naming a temporary buffer makes it an ordinary file, and the temp
// name does not become the alternate file.
func TestFileCommandNamesTemporary(t *testing.T) {
	e := argFixture(t)
	tmp := filepath.Join(t.TempDir(), "vi.tmp")
	if err := e.Open(tmp); err != nil {
		t.Fatal(err)
	}
	e.SetTemporary()
	e.exExecute("f real.txt")
	if e.scr.tempFile || e.scr.name != "real.txt" || e.scr.altFile != "" {
		t.Fatalf("temp %v name %q alt %q", e.scr.tempFile, e.scr.name, e.scr.altFile)
	}
}

// D115: a directory is edited as an empty buffer with nvi's warning, and
// cannot be written or read.
func TestDirectoryAsFile(t *testing.T) {
	e := argFixture(t, "main.txt")
	if err := os.Mkdir("sub", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := e.exExecute("e sub"); err != nil {
		t.Fatal(err)
	}
	if e.scr.name != "sub" || e.scr.store.Lines() != 0 {
		t.Fatalf(":e sub: name %q, %d lines", e.scr.name, e.scr.store.Lines())
	}
	if q := e.msgQueue; len(q) == 0 || q[len(q)-1] != (queuedMsg{text: "Warning: sub is not a regular file", kind: MsgError}) ||
		e.scr.msg != "sub: unmodified: line 1" {
		t.Fatalf(":e sub messages %v, %q", q, e.scr.msg)
	}
	if err := e.exExecute("w"); err == nil || err.Error() != "Error: sub: Is a directory" {
		t.Fatalf(":w of the directory = %v", err)
	}
	e.exExecute("e! main.txt")
	if err := e.exExecute("r sub"); err == nil || err.Error() != "Only regular files and named pipes may be read" {
		t.Fatalf(":r sub = %v", err)
	}
	if err := e.exExecute("w! sub"); err == nil || err.Error() != "Error: sub: Is a directory" {
		t.Fatalf(":w! sub = %v", err)
	}
	if err := e.exExecute("w >> sub"); err == nil || err.Error() != "Error: sub: Is a directory" {
		t.Fatalf(":w >> sub = %v", err)
	}

	// As the file argument, and in a new screen.
	e = argFixture(t)
	os.Mkdir("d", 0o755)
	if err := e.OpenArgs([]string{"d", "a.txt"}); err != nil {
		t.Fatal(err)
	}
	if e.scr.store.Lines() != 0 || len(e.msgQueue) != 1 || !strings.Contains(e.msgQueue[0].text, "not a regular file") {
		t.Fatalf("vi d a.txt: %d lines, messages %v", e.scr.store.Lines(), e.msgQueue)
	}
	e.exExecute("e! a.txt")
	if err := e.exExecute("E d"); err != nil {
		t.Fatal(err)
	}
	if e.scr.name != "d" || e.scr.store.Lines() != 0 {
		t.Fatalf(":E d: name %q, %d lines", e.scr.name, e.scr.store.Lines())
	}
}

// D183: the first failing startup command ends its source, and the error is
// kept for the host ("name, line: message"), with nvi's "pending commands
// discarded" when commands were left.
func TestStartupScriptStopsAtError(t *testing.T) {
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.runStartupScript("/h/.exrc", "set ts=4\nbogus\nset ai\n")
	if e.scr.opts.Int("tabstop") != 4 || e.scr.opts.Bool("autoindent") {
		t.Fatalf("ts=%d ai=%v: the line after the error must not run",
			e.scr.opts.Int("tabstop"), e.scr.opts.Bool("autoindent"))
	}
	want := []string{
		"/h/.exrc, 2: The bogus command is unknown",
		"/h/.exrc, 2: Ex command failed: pending commands discarded",
	}
	if got := e.TakeStartupOutput(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("startup output = %q, want %q", got, want)
	}

	// The last command failing discards nothing.
	e.runStartupScript("EXINIT", "set ai\nbogus\n")
	if got := e.TakeStartupOutput(); len(got) != 1 || got[0] != "EXINIT, 2: The bogus command is unknown" {
		t.Fatalf("startup output = %q", got)
	}
}

// D183: before a file is read in, a command that needs one, or an address,
// fails as in nvi.
func TestStartupScriptNoFileYet(t *testing.T) {
	cases := []struct{ script, want string }{
		{"1", "EXINIT, 1: Command failed, no file read in yet."},
		{"g/a/d", "EXINIT, 1: The global command requires that a file have already been read in"},
		{"s/a/Z/", "EXINIT, 1: The s command requires that a file have already been read in"},
		// Any address fails as "Command failed" (nvi ex_badaddr; D390).
		{"2d", "EXINIT, 1: Command failed, no file read in yet."},
		{"d", "EXINIT, 1: The delete command requires that a file have already been read in"},
	}
	for _, c := range cases {
		e := New(&captureFrontend{}, Options{})
		cleanupEngine(t, e)
		e.runStartupScript("EXINIT", c.script)
		if got := e.TakeStartupOutput(); len(got) != 1 || got[0] != c.want {
			t.Errorf("EXINIT=%q: output %q, want %q", c.script, got, c.want)
		}
	}
	// Setting options and maps needs no file, and after startup the check is off.
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	e.runStartupScript("EXINIT", "set ai\nmap X dd\nab teh the")
	if got := e.TakeStartupOutput(); len(got) != 0 {
		t.Fatalf("unexpected startup output %q", got)
	}
	if err := e.exExecute("1"); err != nil && strings.Contains(err.Error(), "no file read in") {
		t.Fatalf("no-file check still on after startup: %v", err)
	}
}

// D128: :mkexrc writes the abbreviations, maps, input maps and options as
// nvi's ex_mkexrc does.
func TestMkexrc(t *testing.T) {
	e := argFixture(t, "main.txt")
	for _, cmd := range []string{"map X dd", "map! qq foo bar", "ab teh the", "set ts=4 tags=ab sw=3 ai"} {
		if err := e.exExecute(cmd); err != nil {
			t.Fatal(cmd, err)
		}
	}
	if err := e.exExecute("mkexrc x.rc"); err != nil {
		t.Fatal(err)
	}
	if e.scr.msg != "New exrc file: x.rc" || e.scr.altFile != "x.rc" {
		t.Fatalf("message %q alt %q", e.scr.msg, e.scr.altFile)
	}
	data, err := os.ReadFile("x.rc")
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{
		"abbreviate teh the\nmap X dd\nmap! qq foo bar\nset noaltwerase\nset autoindent\n",
		"\nset escapetime=1  \nset noerrorbells\n",
		"\nset paragraphs=IPLPPPQPP\\ LIpplpipbp\n",
		"\nset shiftwidth=3  \n",
		"\nset tabstop=4  \nset taglength=0  \nset tags=ab\n",
		"\nset wrapscan\nset nowriteany\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("x.rc lacks %q:\n%s", want, got)
		}
	}
	for _, not := range []string{"columns", "lines=", "lisp", "term=", "refresh", "tooltip", "mode=", "foreground", "backup", "cedit", "filec"} {
		if strings.Contains(got, not) {
			t.Errorf("x.rc should not have %q", not)
		}
	}
	if fi, _ := os.Stat("x.rc"); fi.Mode().Perm()&^0o644 != 0 {
		t.Errorf("x.rc mode %v", fi.Mode())
	}

	// The whole file runs as a startup file: :set takes the backslash-blank
	// in "set paragraphs=IPLPPPQPP\ LIpplpipbp" (D137), and "set nosecure",
	// which nvi writes and then refuses, is left out.
	if strings.Contains(got, "nosecure") {
		t.Errorf("x.rc has \"set nosecure\", which :set refuses")
	}
	f := New(&captureFrontend{}, Options{})
	cleanupEngine(t, f)
	f.runStartupScript("x.rc", got)
	if out := f.TakeStartupOutput(); len(out) != 0 {
		t.Fatalf("sourcing the written file failed: %q", out)
	}
	if !f.scr.opts.Bool("autoindent") || f.scr.opts.Int("tabstop") != 4 || f.scr.maps.abbrev["teh"] != "the" || f.scr.maps.insert["qq"] != "foo bar" {
		t.Fatal("written settings did not round-trip")
	}

	if err := e.exExecute("mkexrc x.rc"); err == nil || err.Error() != "x.rc exists, not written; use ! to override" {
		t.Fatalf("second :mkexrc = %v", err)
	}
	if err := e.exExecute("mkexrc! x.rc"); err != nil {
		t.Fatalf(":mkexrc! = %v", err)
	}
	for _, cmd := range []string{"mkexrc", "mkexrc a b", "1mkexrc y.rc"} {
		if err := e.exExecute(cmd); err == nil || err.Error() != "Usage: mkexrc[!] file" {
			t.Errorf(":%s = %v", cmd, err)
		}
	}
}

// D260: a -c command given with a first file that does not exist waits for
// the next existing file that is loaded (nvi common/exf.c file_cinit).
func TestStartupCmdWaitsForExistingFile(t *testing.T) {
	e := argFixture(t, "missing.txt", "a.txt")
	if !e.RunStartupCmd("s/two/TWO/", false) {
		t.Fatal("deferred -c reported a failure")
	}
	if out := e.TakeStartupOutput(); len(out) != 0 {
		t.Fatalf("-c ran on the new file: %q", out)
	}
	if err := e.exExecute("n"); err != nil {
		t.Fatal(err)
	}
	if got := bufText(e); got != "a one\na TWO" {
		t.Fatalf("a.txt after :n = %q", got)
	}
	e.scr.scrollToCursor() // the refresh places the screen (D333)
	if e.scr.cursor.Line != 2 || e.scr.top != 2 {
		t.Fatalf("cursor %v top %d", e.scr.cursor, e.scr.top)
	}
	// It runs once.
	e.exExecute("e! b.txt")
	e.exExecute("e! a.txt")
	if got := bufText(e); got != "a one\na two" {
		t.Fatalf("-c ran again: %q", got)
	}

	// With no file at all (the temporary) it waits too.
	e = argFixture(t)
	tmp := filepath.Join(t.TempDir(), "vi.tmp")
	os.WriteFile(tmp, nil, 0o600)
	e.Open(tmp)
	e.SetTemporary()
	e.RunStartupCmd("set ts=3", false)
	if e.scr.opts.Int("tabstop") != 8 {
		t.Fatal("-c ran on the temporary file")
	}
	e.exExecute("e a.txt")
	if e.scr.opts.Int("tabstop") != 3 {
		t.Fatal("-c did not run on the next file")
	}
}

// A file switch in ex mode stays in ex mode, with the cursor on the last line
// (nvi file_cinit: SC_EX).
func TestExModeFileSwitchStaysInEx(t *testing.T) {
	e := argFixture(t, "main.txt", "b.txt")
	e.enterExMode()
	if err := e.exExecute("n"); err != nil {
		t.Fatal(err)
	}
	if e.scr.mode != ModeExText || e.scr.cursor.Line != 3 {
		t.Fatalf("after ex :n: mode %v cursor %v", e.scr.mode, e.scr.cursor)
	}
	// In ex mode :vi takes no file name (nvi C_VISUAL_EX, D177): a usage
	// error, and ex mode continues on the same file.
	if err := e.exExecute("vi c.txt"); err == nil || !strings.HasPrefix(err.Error(), "Usage: [line] vi[sual]") {
		t.Fatalf(":vi c.txt from ex: err = %v, want the usage message", err)
	}
	if e.scr.mode != ModeExText || e.scr.name != "b.txt" {
		t.Fatalf(":vi c.txt from ex: mode %v file %q", e.scr.mode, e.scr.name)
	}
}

// :args shows the names as given, directories included (nvi ex_args).
func TestArgsShowsNamesAsGiven(t *testing.T) {
	e := argFixture(t)
	os.Mkdir("sub", 0o755)
	writeTemp(t, "sub", "x.txt", "x\n")
	if err := e.OpenArgs([]string{"sub/x.txt", "./a.txt"}); err != nil {
		t.Fatal(err)
	}
	if got := argsText(e); got != "[sub/x.txt] ./a.txt" {
		t.Fatalf(":args = %q", got)
	}
}
