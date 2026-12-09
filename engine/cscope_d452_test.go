//go:build unix

package engine

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// D452: :cs kill / :cs reset / quit must not hang when the cscope child is
// still writing. There is no cscope binary here; a perl script speaks the
// line-mode prompt and then, after stdin closes, writes 300KB. nvi closes
// the read pipe first so that write dies with EPIPE. The stuck mode ignores
// EPIPE and sleeps, so the wait has to be bounded by a kill.

const cscopeMockScript = `#!/usr/bin/perl
use strict;
use warnings;
$| = 1;
my $mode = $ENV{CSCOPE_MOCK} || "";
sub flood {
    my ($fh) = @_;
    my $buf = "x" x 8192;
    my $n = 0;
    while ($n < 300 * 1024) {
        my $w = syswrite($fh, $buf);
        last unless defined $w && $w > 0;
        $n += $w;
    }
}
flood(\*STDERR) if $mode eq "stderr-first";
print ">> ";
if ($mode eq "die") {
    my $line = <STDIN>;
    syswrite(STDOUT, "partial");
    exit 0;
}
if ($mode eq "query-stderr") {
    my $line = <STDIN>;
    flood(\*STDERR);
    print "cscope: 0 lines\n>> ";
    while (<STDIN>) {}
    exit 0;
}
if ($mode eq "write" || $mode eq "write-stderr" || $mode eq "stuck") {
    while (<STDIN>) {}
    if ($mode eq "stuck") {
        $SIG{PIPE} = "IGNORE";
        flood(\*STDOUT);
        while (1) { sleep 60; }
    }
    if ($mode eq "write-stderr") { flood(\*STDERR); }
    else { flood(\*STDOUT); }
    exit 0;
}
while (<STDIN>) { print "cscope: 0 lines\n>> "; }
`

var (
	cscopeMockOnce sync.Once
	cscopeMockBin  string
	cscopeMockErr  error
)

func cscopeMockDir(t *testing.T) string {
	t.Helper()
	cscopeMockOnce.Do(func() {
		dir, err := os.MkdirTemp("/tmp", "csmock")
		if err != nil {
			cscopeMockErr = err
			return
		}
		path := filepath.Join(dir, "cscope")
		if err := os.WriteFile(path, []byte(cscopeMockScript), 0o755); err != nil {
			cscopeMockErr = err
			return
		}
		cscopeMockBin = dir
	})
	if cscopeMockErr != nil {
		t.Fatal(cscopeMockErr)
	}
	return cscopeMockBin
}

// mockCscopeDB creates a database directory and points PATH at the mock
// cscope. It does not add the connection.
func mockCscopeDB(t *testing.T, mode string) (*Engine, string) {
	t.Helper()
	bin := cscopeMockDir(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "cscope.out"), []byte("db\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "foo.c"), []byte("int add;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CSCOPE_MOCK", mode)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	e := New(&captureFrontend{}, Options{})
	cleanupEngine(t, e)
	t.Cleanup(func() { e.Close() })
	if err := e.Open(filepath.Join(dir, "foo.c")); err != nil {
		t.Fatal(err)
	}
	e.Resize(23, 80)
	return e, dir
}

func addMockCscope(t *testing.T, e *Engine, dir string) {
	t.Helper()
	if err := e.RunEx("cscope add " + dir); err != nil {
		t.Fatalf("cscope add: %v", err)
	}
	if len(e.cscopes) == 0 {
		t.Fatal("no connection after add")
	}
}

func connPIDs(e *Engine) []int {
	var pids []int
	for _, c := range e.cscopes {
		if c.cmd != nil && c.cmd.Process != nil {
			pids = append(pids, c.cmd.Process.Pid)
		}
	}
	return pids
}

func childPIDs() []int {
	out, err := exec.Command("ps", "-ax", "-o", "pid=,ppid=").Output()
	if err != nil {
		return nil
	}
	me := os.Getpid()
	var pids []int
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil || ppid != me {
			continue
		}
		pids = append(pids, pid)
	}
	return pids
}

func killPIDs(pids []int) {
	for _, p := range pids {
		if p > 0 {
			_ = syscall.Kill(p, syscall.SIGKILL)
		}
	}
}

// callWithin runs fn and fails the test if it does not return in d. On a
// timeout it kills the cscope pids and any child started during the call,
// so a hang fails the test instead of sticking the suite.
func callWithin(t *testing.T, d time.Duration, pids []int, fn func() error) {
	t.Helper()
	before := map[int]bool{}
	for _, p := range childPIDs() {
		before[p] = true
	}
	errc := make(chan error, 1)
	go func() { errc <- fn() }()
	select {
	case err := <-errc:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(d):
		killPIDs(pids)
		var extra []int
		for _, p := range childPIDs() {
			if !before[p] {
				extra = append(extra, p)
			}
		}
		killPIDs(extra)
		<-errc
		t.Fatalf("timed out after %s", d)
	}
}

func withCscopeKillDelay(t *testing.T, d time.Duration) {
	t.Helper()
	old := cscopeKillDelay
	cscopeKillDelay = d
	t.Cleanup(func() { cscopeKillDelay = old })
}

func pidsDead(t *testing.T, pids []int) {
	t.Helper()
	for _, p := range pids {
		if syscall.Kill(p, 0) == nil {
			t.Errorf("pid %d still alive", p)
		}
	}
}

func TestCscopeKillWhileWritingD452(t *testing.T) {
	// Longer than the success bound: if the read pipe stayed open the
	// child would block in the write and only the kill timer would end it.
	withCscopeKillDelay(t, 8*time.Second)
	e, dir := mockCscopeDB(t, "write")
	addMockCscope(t, e, dir)
	pids := connPIDs(e)
	start := time.Now()
	callWithin(t, 2*time.Second, pids, func() error {
		if err := e.RunEx("cscope kill 1"); err != nil {
			return err
		}
		if len(e.cscopes) != 0 {
			return fmt.Errorf("connections = %d, want 0", len(e.cscopes))
		}
		return nil
	})
	t.Logf("kill took %s", time.Since(start))
	pidsDead(t, pids)
}

func TestCscopeResetWhileWritingD452(t *testing.T) {
	withCscopeKillDelay(t, 8*time.Second)
	e, dir := mockCscopeDB(t, "write")
	addMockCscope(t, e, dir)
	addMockCscope(t, e, dir)
	pids := connPIDs(e)
	if len(pids) != 2 {
		t.Fatalf("pids = %v, want 2", pids)
	}
	start := time.Now()
	callWithin(t, 2*time.Second, pids, func() error {
		if err := e.RunEx("cscope reset"); err != nil {
			return err
		}
		if len(e.cscopes) != 0 {
			return fmt.Errorf("connections = %d, want 0", len(e.cscopes))
		}
		return nil
	})
	t.Logf("reset took %s", time.Since(start))
	pidsDead(t, pids)
}

func TestCscopeQuitWhileWritingD452(t *testing.T) {
	withCscopeKillDelay(t, 8*time.Second)
	e, dir := mockCscopeDB(t, "write")
	addMockCscope(t, e, dir)
	pids := connPIDs(e)
	start := time.Now()
	callWithin(t, 2*time.Second, pids, func() error {
		return e.Close()
	})
	t.Logf("quit took %s", time.Since(start))
	pidsDead(t, pids)
}

func TestCscopeKillStuckChildD452(t *testing.T) {
	withCscopeKillDelay(t, 250*time.Millisecond)
	e, dir := mockCscopeDB(t, "stuck")
	addMockCscope(t, e, dir)
	pids := connPIDs(e)
	start := time.Now()
	callWithin(t, 3*time.Second, pids, func() error {
		return e.RunEx("cscope kill 1")
	})
	elapsed := time.Since(start)
	t.Logf("stuck kill took %s", elapsed)
	if elapsed < 150*time.Millisecond {
		t.Fatalf("kill returned in %s; the child ignores EPIPE and should have been killed after the delay", elapsed)
	}
	pidsDead(t, pids)
}

func TestCscopeQuitStuckChildD452(t *testing.T) {
	withCscopeKillDelay(t, 250*time.Millisecond)
	e, dir := mockCscopeDB(t, "stuck")
	addMockCscope(t, e, dir)
	pids := connPIDs(e)
	start := time.Now()
	callWithin(t, 3*time.Second, pids, func() error {
		return e.Close()
	})
	elapsed := time.Since(start)
	t.Logf("stuck quit took %s", elapsed)
	if elapsed < 150*time.Millisecond {
		t.Fatalf("quit returned in %s; the child ignores EPIPE and should have been killed after the delay", elapsed)
	}
	pidsDead(t, pids)
}

func TestCscopeKillWhileStderrWritingD452(t *testing.T) {
	withCscopeKillDelay(t, 8*time.Second)
	e, dir := mockCscopeDB(t, "write-stderr")
	addMockCscope(t, e, dir)
	pids := connPIDs(e)
	start := time.Now()
	callWithin(t, 2*time.Second, pids, func() error {
		return e.RunEx("cscope kill 1")
	})
	t.Logf("stderr kill took %s", time.Since(start))
	pidsDead(t, pids)
}

func TestCscopeStderrFloodBeforePromptD452(t *testing.T) {
	e, dir := mockCscopeDB(t, "stderr-first")
	start := time.Now()
	callWithin(t, 2*time.Second, nil, func() error {
		return e.RunEx("cscope add " + dir)
	})
	t.Logf("add after stderr flood took %s", time.Since(start))
	if len(e.cscopes) != 1 {
		t.Fatalf("connections = %d, want 1", len(e.cscopes))
	}
}

func TestCscopeDiesMidQueryD452(t *testing.T) {
	e, dir := mockCscopeDB(t, "die")
	addMockCscope(t, e, dir)
	pids := connPIDs(e)
	var findErr error
	start := time.Now()
	callWithin(t, 2*time.Second, pids, func() error {
		findErr = e.RunEx("cscope find g zz")
		return nil
	})
	t.Logf("find after death took %s, err=%v, connections=%d", time.Since(start), findErr, len(e.cscopes))
	if findErr == nil {
		t.Fatal("find returned nil, want an error from the dead cscope")
	}
	// A later kill must reap the child and return. The dead process is a
	// zombie until then; waiting on it is immediate.
	callWithin(t, 2*time.Second, pids, func() error {
		return e.RunEx("cscope kill 1")
	})
	pidsDead(t, pids)
}

func TestCscopeQueryStderrFloodD452(t *testing.T) {
	e, dir := mockCscopeDB(t, "query-stderr")
	addMockCscope(t, e, dir)
	pids := connPIDs(e)
	start := time.Now()
	callWithin(t, 2*time.Second, pids, func() error {
		return e.RunEx("cscope find g zz")
	})
	t.Logf("find with stderr flood took %s, msg=%q", time.Since(start), e.scr.msg)
}
