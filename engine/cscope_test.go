package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// sampleC is a small C program with a couple of distinct symbols cscope can
// index: a definition (add), a global (g_count), and uses of both.
const sampleC = `int g_count;

int add(int a, int b) {
	return a + b;
}

int main(void) {
	g_count = add(1, 2);
	return g_count;
}
`

// buildCscopeDB writes sample.c into a fresh temp dir and builds a cscope
// database there, returning the directory. It skips the test when cscope is not
// installed.
func buildCscopeDB(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("cscope"); err != nil {
		t.Skip("cscope not installed")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "foo.c"), []byte(sampleC), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("cscope", "-b", "-k", "-f", "cscope.out", "foo.c")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("cscope build failed: %v\n%s", err, out)
	}
	return dir
}

// cscopeEngine builds a database, opens foo.c, and adds the cscope connection.
func cscopeEngine(t *testing.T) (*Engine, string) {
	t.Helper()
	dir := buildCscopeDB(t)
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	t.Cleanup(func() { e.Close() })
	if err := e.Open(filepath.Join(dir, "foo.c")); err != nil {
		t.Fatal(err)
	}
	e.Resize(23, 80)
	if err := e.RunEx("cscope add " + dir); err != nil {
		t.Fatalf("cscope add: %v", err)
	}
	if len(e.cscopes) != 1 {
		t.Fatalf("connections = %d, want 1", len(e.cscopes))
	}
	return e, dir
}

func TestCscopeConvMatches(t *testing.T) {
	// The converted pattern must match the exact source line, including with
	// extra interior whitespace standing in for the single blanks cscope stores.
	re, err := compileCscopePattern(cscopeConv("int add(int a, int b) {"))
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	for _, line := range []string{
		"int add(int a, int b) {",
		"int   add(int  a,  int  b) {", // flexible whitespace
		"\tint add(int a, int b) {",    // leading indent
	} {
		if _, ok := re.MatchAt([]rune(line), 0); !ok {
			t.Errorf("pattern did not match %q", line)
		}
	}
	if _, ok := re.MatchAt([]rune("int subtract(int a, int b) {"), 0); ok {
		t.Errorf("pattern wrongly matched a different line")
	}
}

func TestCscopeFindDefinition(t *testing.T) {
	e, _ := cscopeEngine(t)
	// Move away from the definition so the jump is observable.
	e.scr.cursor = Pos{Line: 8, Col: 0}
	if err := e.RunEx("cscope find g add"); err != nil {
		t.Fatalf("find: %v", err)
	}
	// add() is defined on line 3; the cursor lands on its first non-blank.
	if e.scr.cursor.Line != 3 {
		t.Fatalf("cursor line = %d, want 3", e.scr.cursor.Line)
	}
	// ^T returns to the saved location.
	if err := e.tagPop(); err != nil {
		t.Fatalf("tagpop: %v", err)
	}
	if e.scr.cursor.Line != 8 {
		t.Fatalf("after ^T cursor line = %d, want 8", e.scr.cursor.Line)
	}
}

func TestCscopeFindMultipleAndNav(t *testing.T) {
	e, _ := cscopeEngine(t)
	// g_count is used on several lines; "s" finds all of them.
	if err := e.RunEx("cscope find s g_count"); err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(e.scr.tagMatches) < 2 {
		t.Fatalf("matches = %d, want >= 2", len(e.scr.tagMatches))
	}
	first := e.scr.cursor.Line
	if err := e.RunEx("tagnext"); err != nil {
		t.Fatalf("tagnext: %v", err)
	}
	if e.scr.cursor.Line == first {
		t.Errorf("tagnext did not move from line %d", first)
	}
	if err := e.RunEx("tagprev"); err != nil {
		t.Fatalf("tagprev: %v", err)
	}
	if e.scr.cursor.Line != first {
		t.Errorf("tagprev did not return to line %d (got %d)", first, e.scr.cursor.Line)
	}
	// Stepping before the first match is an error.
	if err := e.RunEx("tagprev"); err == nil {
		t.Errorf("tagprev at first match should error")
	}
}

func TestCscopeFindNoConnections(t *testing.T) {
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	t.Cleanup(func() { e.Close() })
	e.Resize(23, 80)
	err := e.RunEx("cscope find g add")
	if err == nil || !strings.Contains(err.Error(), "No cscope connections") {
		t.Fatalf("err = %v, want no-connections", err)
	}
}

func TestCscopeUnknownSearchType(t *testing.T) {
	e, _ := cscopeEngine(t)
	err := e.RunEx("cscope find z add")
	if err == nil || !strings.Contains(err.Error(), "unknown search type") {
		t.Fatalf("err = %v, want unknown-search-type", err)
	}
}

func TestParseCscopeCountD469(t *testing.T) {
	n, ok := parseCscopeCount("cscope: 0 lines\n")
	if !ok || n != 0 {
		t.Fatalf("zero count: %d %v", n, ok)
	}
	n, ok = parseCscopeCount("cscope: 12 lines\n")
	if !ok || n != 12 {
		t.Fatalf("count: %d %v", n, ok)
	}
	if _, ok = parseCscopeCount("cscope: 0 lines"); ok {
		t.Fatal("a count without a newline matched")
	}
	glued := strings.Repeat("x", 10) + "cscope: 0 lines\n"
	if _, ok = parseCscopeCount(glued); ok {
		t.Fatal("a count not at the start of the buffer matched")
	}
	if _, ok = parseCscopeCount("cscope: lines\n"); ok {
		t.Fatal("a count with no number matched")
	}
}

func TestCscopeNoMatches(t *testing.T) {
	e, _ := cscopeEngine(t)
	if err := e.RunEx("cscope find g nonexistent_symbol_xyz"); err != nil {
		t.Fatalf("find: %v", err)
	}
	if e.scr.msg != "No matches for query" {
		t.Fatalf("msg = %q, want %q", e.scr.msg, "No matches for query")
	}
}

func TestCscopeDisplayAndKill(t *testing.T) {
	e, dir := cscopeEngine(t)
	if err := e.RunEx("display connections"); err != nil {
		t.Fatalf("display: %v", err)
	}
	joined := strings.Join(e.scr.pendingOutput, "\n")
	if !strings.Contains(joined, dir) {
		t.Fatalf("display connections = %q, want it to name %q", joined, dir)
	}
	if err := e.RunEx("cscope kill 1"); err != nil {
		t.Fatalf("kill: %v", err)
	}
	if len(e.cscopes) != 0 {
		t.Fatalf("connections after kill = %d, want 0", len(e.cscopes))
	}
	// Killing a nonexistent session errors.
	if err := e.RunEx("cscope kill 1"); err == nil {
		t.Errorf("kill of empty list should error")
	}
}

func TestCscopeHelp(t *testing.T) {
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	t.Cleanup(func() { e.Close() })
	e.Resize(23, 80)
	if err := e.RunEx("cscope help"); err != nil {
		t.Fatalf("help: %v", err)
	}
	joined := strings.Join(e.scr.pendingOutput, "\n")
	for _, want := range []string{"cscope commands:", "add", "find", "help", "kill", "reset"} {
		if !strings.Contains(joined, want) {
			t.Errorf("help output missing %q:\n%s", want, joined)
		}
	}
}

// D315: a cscope result is named the way nvi's parse/csc_file names it: the
// database directory as cscope_add stored it ("." for a bare database file
// name, the part before the last '/' of a path, a directory argument as
// typed), a '/', and the name cscope reported, with no cleaning. So the
// status line reads "./foo.c: ..." and not an absolute path, and
// ":display connections" shows the same directory name.
func TestCscopeResultNames(t *testing.T) {
	if _, err := exec.LookPath("cscope"); err != nil {
		t.Skip("cscope not installed")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	build := func(dir string) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "foo.c"), []byte(sampleC), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("cscope", "-b", "-k", "foo.c")
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("cscope build failed: %v\n%s", err, out)
		}
	}
	build(root)
	build(filepath.Join(root, "sub"))
	build(filepath.Join(root, "tp"))
	// A cscope.tpath names the search paths as written, relative to the
	// current directory and not to the database directory.
	if err := os.WriteFile(filepath.Join(root, "tp", cscopePaths), []byte("nowhere:sub\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(root, "other.txt")
	if err := os.WriteFile(other, []byte("other\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct{ add, file, conn string }{
		{"cscope.out", "./foo.c", "."},
		{"sub/cscope.out", "sub/foo.c", "sub"},
		{"sub", "sub/foo.c", "sub"},
		{"sub/", "sub//foo.c", "sub/"},
		{"./sub", "./sub/foo.c", "./sub"},
		{root + "/sub", root + "/sub/foo.c", root + "/sub"},
		{"tp", "sub/foo.c", "tp"},
	}
	for _, c := range cases {
		e := New(&captureFrontend{}, Options{})
		cleanupEngine(t, e)
		e.cwd = root
		if err := e.Open("other.txt"); err != nil {
			t.Fatal(err)
		}
		e.Resize(23, 80)
		if err := e.RunEx("cscope add " + c.add); err != nil {
			t.Fatalf("cs add %s: %v", c.add, err)
		}
		if err := e.RunEx("cscope find g add"); err != nil {
			t.Fatalf("cs add %s: find: %v", c.add, err)
		}
		if e.scr.name != c.file {
			t.Errorf("cs add %s: buffer %q, want %q", c.add, e.scr.name, c.file)
		}
		if e.scr.cursor.Line != 3 {
			t.Errorf("cs add %s: cursor line %d, want 3", c.add, e.scr.cursor.Line)
		}
		if e.scr.altFile != "other.txt" {
			t.Errorf("cs add %s: alternate %q, want other.txt", c.add, e.scr.altFile)
		}
		if err := e.RunEx("display connections"); err != nil {
			t.Fatalf("display: %v", err)
		}
		want := " 1 " + c.conn + " (process "
		if got := strings.Join(e.scr.pendingOutput, "\n"); !strings.HasPrefix(got, want) {
			t.Errorf("cs add %s: display connections %q, want prefix %q", c.add, got, want)
		}
		e.Close()
	}
}

// TestCscopeOlderWholeSeconds checks that the "file older than the database"
// test compares whole seconds, as nvi's csc_file does (sb.st_mtime <
// csc->mtime): a file changed in the same second as the database is not older,
// so the jump searches for the pattern; one a second earlier is older, so the
// jump goes by line number (D341).
func TestCscopeOlderWholeSeconds(t *testing.T) {
	base := time.Unix(1700000000, 0)
	cases := []struct {
		name    string
		file    time.Time
		want    int64
		isOlder bool
	}{
		// Same second, earlier sub-second time: not older, so the pattern
		// is searched for and finds add() on its new line 5.
		{"same-second", base.Add(200 * time.Millisecond), 5, false},
		// An earlier second: older, so the recorded line 3 is used.
		{"earlier-second", base.Add(-500 * time.Millisecond), 3, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := buildCscopeDB(t)
			src := filepath.Join(dir, "foo.c")
			// Two new lines at the top move add() from line 3 to line 5.
			if err := os.WriteFile(src, []byte("\n\n"+sampleC), 0o644); err != nil {
				t.Fatal(err)
			}
			db := base.Add(900 * time.Millisecond)
			if err := os.Chtimes(filepath.Join(dir, "cscope.out"), db, db); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(src, c.file, c.file); err != nil {
				t.Fatal(err)
			}
			e := New(&captureFrontend{}, Options{})
			cleanupEngine(t, e)
			defer e.Close()
			if err := e.Open(src); err != nil {
				t.Fatal(err)
			}
			e.Resize(23, 80)
			if err := e.RunEx("cscope add " + dir); err != nil {
				t.Fatalf("cscope add: %v", err)
			}
			if _, older := e.cscopes[0].resolveFile("foo.c"); older != c.isOlder {
				t.Errorf("resolveFile older = %v, want %v", older, c.isOlder)
			}
			if err := e.RunEx("cscope find g add"); err != nil {
				t.Fatalf("find: %v", err)
			}
			if e.scr.cursor.Line != c.want {
				t.Errorf("cursor line = %d, want %d", e.scr.cursor.Line, c.want)
			}
		})
	}
}
