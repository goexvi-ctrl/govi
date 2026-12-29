package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// linkTree makes real/sub, the link lnk to real/sub, and a file n with its
// directory's name in it in each of the top directory, real and real/sub.
func linkTree(t *testing.T) string {
	t.Helper()
	dir := realTempDir(t)
	mustDo(t, os.MkdirAll(filepath.Join(dir, "real/sub"), 0o755))
	mustDo(t, os.Symlink("real/sub", filepath.Join(dir, "lnk")))
	for name, text := range map[string]string{"n": "top", "real/n": "real", "real/sub/n": "sub"} {
		mustDo(t, os.WriteFile(filepath.Join(dir, name), []byte(text+"\n"), 0o644))
	}
	return dir
}

// D531: ".." after a symbolic link to a directory is the parent of the
// directory, as the system has it, not of the link.
func TestJoinPath(t *testing.T) {
	dir := linkTree(t)
	for _, c := range []struct{ path, want string }{
		{"n", "n"},
		{"./real//sub/./n", "real/sub/n"},
		{"lnk/n", "lnk/n"},
		{"lnk/../n", "real/n"},
		{"lnk/../../n", "n"},
		{"real/../n", "n"},
		{"real/sub/../../lnk/..", "real"},
		{"..x/n", "..x/n"},
		// No directory before the "..": left for the system to refuse.
		{"nosuch/../n", "nosuch/../n"},
		{"n/../n", "n/../n"},
	} {
		if got := JoinPath(dir, c.path); got != dir+"/"+c.want {
			t.Errorf("JoinPath(dir, %q) = %q, want dir/%s", c.path, got, c.want)
		}
		if got := JoinPath("/", dir+"/"+c.path); got != dir+"/"+c.want {
			t.Errorf("absolute %q = %q, want dir/%s", c.path, got, c.want)
		}
	}
	for path, want := range map[string]string{"/..": "/", "/../..": "/", "/": "/"} {
		if got := JoinPath(dir, path); got != want {
			t.Errorf("JoinPath(dir, %q) = %q, want %q", path, got, want)
		}
	}
}

// D531: :e, :r and :w reach the file nvi reaches, from a directory that is a
// link and after a :cd through one, and :cd keeps the directory's own path.
func TestLinkedDirectory(t *testing.T) {
	for _, start := range []string{"lnk", "."} {
		dir := linkTree(t)
		e, _, _ := newTestEngine(t, "x\n")
		e.SetCwd(filepath.Join(dir, start))
		if start == "." {
			mustDo(t, e.exExecute("cd lnk"))
			if want := filepath.Join(dir, "real/sub"); e.Cwd() != want {
				t.Errorf("after :cd lnk: %q, want %q", e.Cwd(), want)
			}
		}
		mustDo(t, e.exExecute("e ../n"))
		if got := string(e.scr.lineRunes(1)); got != "real" {
			t.Errorf("from %s: :e ../n shows %q, want real", start, got)
		}
		mustDo(t, e.exExecute("e n"))
		mustDo(t, e.exExecute("w! ../n"))
		if got := readOr(t, filepath.Join(dir, "real/n")); got != "sub\n" {
			t.Errorf("from %s: :w! ../n left real/n %q", start, got)
		}
		if got := readOr(t, filepath.Join(dir, "n")); got != "top\n" {
			t.Errorf("from %s: :w! ../n wrote the other n: %q", start, got)
		}
		mustDo(t, e.exExecute("cd .."))
		if want := filepath.Join(dir, "real"); e.Cwd() != want {
			t.Errorf("from %s: after :cd ..: %q, want %q", start, e.Cwd(), want)
		}
	}
}
