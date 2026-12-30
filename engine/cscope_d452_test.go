//go:build unix

package engine

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
    # A newline before the count, so fgets sees the count at the start of
    # a buffer. Without it the count is glued onto the flood and the next
    # read blocks on ">> " (D469).
    print "\ncscope: 0 lines\n>> ";
    while (<STDIN>) {}
    exit 0;
}
if ($mode eq "die-nl") {
    my $line = <STDIN>;
    print "partial\n";
    exit 0;
}
if ($mode eq "die-prompt") {
    # Count line, then exit before the ">> " prompt (D491).
    my $line = <STDIN>;
    print "cscope: 0 lines\n";
    exit 0;
}
if ($mode eq "noise") {
    my $line = <STDIN>;
    print "noise\ncscope: 0 lines\n>> ";
    while (<STDIN>) {}
    exit 0;
}
if ($mode eq "lines") {
    my $line = <STDIN>;
    print "noise $_\n" for 1 .. 12;
    print "cscope: 0 lines\n>> ";
    while (<STDIN>) {}
    exit 0;
}
if ($mode eq "long") {
    my $line = <STDIN>;
    print "x" x 3000, "\ncscope: 0 lines\n>> ";
    while (<STDIN>) {}
    exit 0;
}
if ($mode eq "blob") {
    my $line = <STDIN>;
    flood(\*STDOUT);
    print "cscope: 0 lines\n>> ";
    while (<STDIN>) {}
    exit 0;
}
if ($mode eq "forever") {
    my $line = <STDIN>;
    while (1) { print "noise\n"; }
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
	if findErr == nil || !strings.Contains(findErr.Error(), "Input/output error") {
		t.Fatalf("find err %v, want Input/output error", findErr)
	}
	if !strings.Contains(strings.Join(cscopeTexts(e), "\n"), `"partial"`) {
		t.Fatalf("messages %q, want the partial line", cscopeTexts(e))
	}
	// parse's io_err terminates the connection (D468). A later kill is not
	// how it is reaped.
	if len(e.cscopes) != 0 {
		t.Fatalf("connections = %d, want 0", len(e.cscopes))
	}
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
	if e.scr.msg != "No matches for query" {
		t.Fatalf("msg %q, want No matches for query", e.scr.msg)
	}
	if len(e.cscopes) != 1 {
		t.Fatalf("connections = %d, want 1", len(e.cscopes))
	}
	if !strings.Contains(strings.Join(cscopeTexts(e), ""), "xxxx") {
		t.Fatalf("preamble was discarded: %q", cscopeTexts(e))
	}
}

func cscopeTexts(e *Engine) []string {
	var out []string
	for _, m := range e.msgQueue {
		out = append(out, m.text)
	}
	if e.scr.msg != "" {
		out = append(out, e.scr.msg)
	}
	return out
}

// D468: a cscope that exits after a newline-terminated fragment reports the
// fragment, then "Input/output error", and the connection is gone.
func TestCscopeDieNewlineD468(t *testing.T) {
	e, dir := mockCscopeDB(t, "die-nl")
	addMockCscope(t, e, dir)
	pids := connPIDs(e)
	err := e.RunEx("cscope find g zz")
	if err == nil || !strings.Contains(err.Error(), "Error: "+dir+": Input/output error") {
		t.Fatalf("err %v", err)
	}
	if !strings.Contains(strings.Join(cscopeTexts(e), "\n"), dir+`: "partial"`) {
		t.Fatalf("messages %q", cscopeTexts(e))
	}
	if len(e.cscopes) != 0 {
		t.Fatalf("connections = %d, want 0", len(e.cscopes))
	}
	pidsDead(t, pids)
}

// D491: a cscope that prints the count and exits before ">> " is dropped
// with no message (nvi read_prompt). A later connection is not queried,
// and a command after '|' does not run.
func TestCscopeEOFBeforePromptD491(t *testing.T) {
	e, dir := mockCscopeDB(t, "die-prompt")
	addMockCscope(t, e, dir)
	addMockCscope(t, e, dir)
	pids := connPIDs(e)
	err := e.RunEx("cscope find g zz")
	if err != errQuiet {
		t.Fatalf("find err %v, want a quiet failure", err)
	}
	joined := strings.Join(cscopeTexts(e), "\n")
	if strings.Contains(joined, ": EOF") || strings.Contains(err.Error(), "EOF") {
		t.Fatalf("EOF was reported: err %v texts %q", err, joined)
	}
	if len(e.cscopes) != 1 {
		t.Fatalf("connections = %d, want the unqueried one left", len(e.cscopes))
	}
	if len(pids) > 0 {
		pidsDead(t, pids[:1])
	}

	e2, dir2 := mockCscopeDB(t, "die-prompt")
	addMockCscope(t, e2, dir2)
	err = e2.RunEx("cscope find g zz|display connections")
	if err == nil || err.Error() != pendingDiscardedMsg {
		t.Fatalf("piped find err %v, want %q", err, pendingDiscardedMsg)
	}
	if strings.Contains(strings.Join(e2.scr.pendingOutput, "\n"), "cscope") {
		t.Fatalf("display connections ran: %q", e2.scr.pendingOutput)
	}
	if len(e2.cscopes) != 0 {
		t.Fatalf("connections = %d, want 0", len(e2.cscopes))
	}
}

// D468: a failed parse does not query later connections, and does not keep
// the one that died.
func TestCscopeDieStopsLaterConnectionsD468(t *testing.T) {
	e, dir := mockCscopeDB(t, "die")
	addMockCscope(t, e, dir)
	addMockCscope(t, e, dir)
	if err := e.RunEx("cscope find g zz"); err == nil {
		t.Fatal("find returned nil, want the I/O error")
	}
	if len(e.cscopes) != 1 {
		t.Fatalf("connections = %d, want the unqueried one left", len(e.cscopes))
	}
}

// D469: a line before the count is shown, the find succeeds, and the
// connection stays.
func TestCscopeNoiseBeforeCountD469(t *testing.T) {
	e, dir := mockCscopeDB(t, "noise")
	addMockCscope(t, e, dir)
	if err := e.RunEx("cscope find g zz"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(cscopeTexts(e), "\n"), dir+`: "noise"`) {
		t.Fatalf("messages %q", cscopeTexts(e))
	}
	if e.scr.msg != "No matches for query" {
		t.Fatalf("msg %q", e.scr.msg)
	}
	if len(e.cscopes) != 1 {
		t.Fatalf("connections = %d, want 1", len(e.cscopes))
	}
}

// D469: fgets is 2047 data bytes. 3000 x's and a newline are two chunks,
// 2047 and 953, and the count line after them is recognized.
func TestCscopePreambleChunksD469(t *testing.T) {
	e, dir := mockCscopeDB(t, "long")
	addMockCscope(t, e, dir)
	if err := e.RunEx("cscope find g zz"); err != nil {
		t.Fatal(err)
	}
	var lens []int
	for _, m := range e.msgQueue {
		i := strings.LastIndex(m.text, `: "`)
		if i < 0 {
			continue
		}
		body := strings.TrimSuffix(m.text[i+3:], `"`)
		if strings.Trim(body, "x") != "" {
			t.Fatalf("chunk is not all x: %q", body[:min(20, len(body))])
		}
		lens = append(lens, len(body))
	}
	if len(lens) != 2 || lens[0] != 2047 || lens[1] != 953 {
		t.Fatalf("chunk lengths %v, want 2047, 953", lens)
	}
	if e.scr.msg != "No matches for query" || len(e.cscopes) != 1 {
		t.Fatalf("msg %q connections %d", e.scr.msg, len(e.cscopes))
	}
}

// D469: endless preamble lines stop at the [q to quit] prompt instead of
// hanging, and q drops the connection.
func TestCscopeEndlessNoisePagesD469(t *testing.T) {
	e, dir := mockCscopeDB(t, "forever")
	addMockCscope(t, e, dir)
	pids := connPIDs(e)
	callWithin(t, 3*time.Second, pids, func() error {
		drive(e, ":cs find g zz\r")
		return nil
	})
	lines, _, prompt := page(e)
	if prompt != promptMorePages {
		t.Fatalf("prompt %q, lines %q", prompt, lines)
	}
	if !strings.Contains(strings.Join(lines, "\n"), "noise") {
		t.Fatalf("page %q, want the noise lines", lines)
	}
	drive(e, "q")
	if len(e.cscopes) != 0 {
		t.Fatalf("connections = %d after q, want 0", len(e.cscopes))
	}
	if e.scr.msg != "Interrupted" {
		t.Fatalf("msg %q, want Interrupted", e.scr.msg)
	}
	pidsDead(t, pids)
}

// D469: a key other than q reads another screenful and leaves the connection.
func TestCscopePageSpaceThenQuitD469(t *testing.T) {
	e, dir := mockCscopeDB(t, "forever")
	addMockCscope(t, e, dir)
	pids := connPIDs(e)
	callWithin(t, 3*time.Second, pids, func() error {
		drive(e, ":cs find g zz\r ")
		return nil
	})
	_, _, prompt := page(e)
	if prompt != promptMorePages {
		t.Fatalf("prompt after space %q", prompt)
	}
	if len(e.cscopes) != 1 {
		t.Fatalf("connections = %d after space, want 1", len(e.cscopes))
	}
	drive(e, "q")
	if len(e.cscopes) != 0 {
		t.Fatalf("connections = %d after q, want 0", len(e.cscopes))
	}
	pidsDead(t, pids)
}

// D469: the output after a page's prompt goes on over that prompt: the next page
// begins with the end of the one before.
func TestCscopeNextPageD469(t *testing.T) {
	e, dir := mockCscopeDB(t, "lines")
	addMockCscope(t, e, dir)
	e.Resize(10, len(dir)+20) // one message on a row
	pids := connPIDs(e)
	callWithin(t, 3*time.Second, pids, func() error {
		drive(e, ":cs find g zz\r")
		return nil
	})
	noise := func(from, to int) (out []string) {
		for i := from; i <= to; i++ {
			out = append(out, fmt.Sprintf("%s: \"noise %d\".", dir, i))
		}
		return out
	}
	lines, divider, prompt := page(e)
	if !slices.Equal(lines, noise(1, 9)) || !divider || prompt != promptMorePages {
		t.Errorf("page 1: %q %v\n%s", prompt, divider, strings.Join(lines, "\n"))
	}
	drive(e, " ")
	lines, divider, prompt = page(e)
	want := append(noise(4, 12), "No matches for query.")
	if !slices.Equal(lines, want) || divider || prompt != promptLastPage {
		t.Errorf("page 2: %q %v\n%s", prompt, divider, strings.Join(lines, "\n"))
	}
	drive(e, " ")
	if e.scr.marea != nil {
		t.Error("still waiting after the last page")
	}
}

// D469: 300KB of 'x' with the count glued onto the same line is not a count
// line. The first screen of x's appears, and q returns before the read that
// would block on the prompt.
func TestCscopeGluedCountPagesD469(t *testing.T) {
	e, dir := mockCscopeDB(t, "blob")
	addMockCscope(t, e, dir)
	pids := connPIDs(e)
	callWithin(t, 3*time.Second, pids, func() error {
		drive(e, ":cs find g zz\r")
		return nil
	})
	lines, _, prompt := page(e)
	if prompt != promptMorePages || !strings.Contains(strings.Join(lines, ""), "xxxx") {
		t.Fatalf("prompt %q, page starts %q", prompt, strings.Join(lines, "")[:min(40, len(strings.Join(lines, "")))])
	}
	drive(e, "q")
	if len(e.cscopes) != 0 {
		t.Fatalf("connections = %d after q, want 0", len(e.cscopes))
	}
	pidsDead(t, pids)
}

// D468: the newest connection comes first, as nvi's list has it: it is number
// 1 for :display and :cs kill, and :cs find asks it first.
func TestCscopeNewestFirstD468(t *testing.T) {
	e, dir := mockCscopeDB(t, "die")
	var dirs []string
	for _, n := range []string{"d1", "d2", "d3"} {
		d := filepath.Join(dir, n)
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, cscopeDBFile), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		addMockCscope(t, e, d)
		dirs = append(dirs, d)
	}
	order := func(want ...string) {
		t.Helper()
		var got []string
		for _, c := range e.cscopes {
			got = append(got, c.dir)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("connections %q, want %q", got, want)
		}
	}
	order(dirs[2], dirs[1], dirs[0])
	if err := e.RunEx("cscope kill 1"); err != nil {
		t.Fatal(err)
	}
	order(dirs[1], dirs[0])
	// The first one asked dies, which ends the find and drops it.
	if err := e.RunEx("cscope find g zz"); err == nil || !strings.Contains(err.Error(), dirs[1]) {
		t.Fatalf("find: %v, want the error of %s", err, dirs[1])
	}
	order(dirs[0])
}

// D628: all screens share the connections, so a find works in a new screen
// too (in nvi each screen has its own); a deliberate difference.
func TestCscopeSharedByScreensD628(t *testing.T) {
	e, dir := mockCscopeDB(t, "noise")
	addMockCscope(t, e, dir)
	if err := e.RunEx("Edit " + filepath.Join(dir, "foo.c")); err != nil {
		t.Fatal(err)
	}
	if len(e.screens) != 2 {
		t.Fatalf("%d screens, want 2", len(e.screens))
	}
	if err := e.RunEx("cscope find g zz"); err != nil {
		t.Fatalf("find in the new screen: %v", err)
	}
	if err := e.RunEx("cscope kill 1"); err != nil || len(e.cscopes) != 0 {
		t.Fatalf("kill in the new screen: %v, %d connections", err, len(e.cscopes))
	}
}
