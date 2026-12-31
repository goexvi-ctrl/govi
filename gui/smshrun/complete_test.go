package smshrun

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
)

func TestSessionComplete(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir) // for .smshrc
	s := OpenSession(dir, 80, 24, time.Minute)
	defer s.Close()
	s.Feed("mkdir -p sub/deep; touch 'my notes' part1 part2 sub/x; myfunc() { :; }", time.Minute)
	for _, tc := range []struct {
		line, insert string
		names        []string
	}{
		{"cat my", `\ notes `, []string{"my notes"}},
		{`cat "my`, ` notes" `, []string{"my notes"}},
		{"cat pa", "rt", []string{"part1", "part2"}},
		{"cat part", "", []string{"part1", "part2"}},
		{"cat nope", "", nil},
		{"cd s", "ub/", []string{"sub/"}},
		{"myf", "unc ", []string{"myfunc"}},
		{"echo $COLU", "MNS", []string{"COLUMNS"}},
	} {
		if c := s.Complete(tc.line, time.Minute); c.Insert != tc.insert || !slices.Equal(c.Names, tc.names) {
			t.Errorf("%s: %q %q, want %q %q", tc.line, c.Insert, c.Names, tc.insert, tc.names)
		}
		if s.Running() {
			t.Errorf("%s: still running", tc.line)
		}
	}

	// The directory is that of the session, and an unfinished command counts.
	s.Feed("cd sub", time.Minute)
	s.Feed("for f in 1; do", time.Minute)
	if c := s.Complete("cd de", time.Minute); c.Insert != "ep/" {
		t.Errorf("in a for: %q", c.Insert)
	}
	s.Interrupt()

	// Not while a command runs, nor after the shell has ended.
	s.Feed("sleep 60", 0)
	if c := s.Complete("cat de", time.Minute); c.Insert != "" || c.Names != nil {
		t.Errorf("while running: %+v", c)
	}
	s.Interrupt()
	wait(t, s)
	s.Feed("exit", time.Minute)
	if c := s.Complete("cat de", time.Minute); c.Insert != "" || c.Names != nil {
		t.Errorf("after exit: %+v", c)
	}
}

// The host need not wait for a large directory, and can ask again.
func TestSessionCompleteSlow(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	s := OpenSession(dir, 80, 24, time.Minute)
	defer s.Close()
	for i := range 2000 {
		if err := os.WriteFile(filepath.Join(dir, "slow"+strconv.Itoa(i)), nil, 0o666); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now()
	s.Complete("slo", time.Nanosecond)
	if d := time.Since(start); d > 100*time.Millisecond {
		t.Errorf("took %v", d)
	}
	wait(t, s)
	if c := s.Complete("cat slo", time.Minute); c.Insert != "w" || len(c.Names) != 2000 {
		t.Errorf("then %q and %d names", c.Insert, len(c.Names))
	}
}

func TestColumns(t *testing.T) {
	for _, tc := range []struct {
		names []string
		width int
		want  string
	}{
		{[]string{"a", "bb", "c", "d", "e"}, 9, "a   d\nbb  e\nc\n"},
		{[]string{"a", "bb", "c", "d", "e"}, 18, "a   bb  c   d   e\n"},
		{[]string{"a", "bb"}, 6, "a   bb\n"},
		{[]string{"a", "bb"}, 5, "a\nbb\n"},
		{[]string{"a", "longer than that"}, 5, "a\nlonger than that\n"},
		{[]string{"日本", "é", "x\ny", "z"}, 11, "日本  x?y\né     z\n"},
		{nil, 80, ""},
	} {
		if got := Columns(tc.names, tc.width); got != tc.want {
			t.Errorf("%q in %d:\n%swant\n%s", tc.names, tc.width, got, tc.want)
		}
	}
}
