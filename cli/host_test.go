package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	tc "github.com/gdamore/tcell/v2"

	tcellfe "govi/frontend/tcell"
)

// pane is a terminal of a program's own, with what the kernel's tty does in
// cooked mode: lines, echo, ^C and ^D.
type pane struct {
	t    *testing.T
	term *tcellfe.Terminal
	host *Host
	env  map[string]string
	done chan int

	mu      sync.Mutex
	more    *sync.Cond
	raw     bool
	drained bool
	gone    bool
	stops   int
	in      []byte // typed and not read: raw, or whole lines
	line    []byte // the line being typed
	out     strings.Builder
	w, h    int
	resized func()
	slow    time.Duration // before a Read in cooked mode begins
}

// paneIn is the pane in cooked mode, paneTty in raw mode.
type (
	paneIn  struct{ *pane }
	paneTty struct{ *pane }
)

func newPane(t *testing.T) *pane {
	t.Helper()
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	p := &pane{t: t, w: 80, h: 24, done: make(chan int, 1), env: map[string]string{
		"HOME": dir, "TMPDIR": t.TempDir(), "TERM": "xterm-256color"}}
	p.more = sync.NewCond(&p.mu)
	p.term = tcellfe.NewTerminal(paneTty{p}, paneIn{p}, p, func(name string) (string, bool) {
		v, ok := p.env[name]
		return v, ok
	})
	p.host = &Host{Terminal: p.term, Dir: dir, Recdir: filepath.Join(dir, "rec"), Runner: sorter{}}
	os.Mkdir(p.host.Recdir, 0o700)
	return p
}

// sorter is a CommandRunner whose every command is sort.
type sorter struct{}

func (sorter) Run(_, in, _ string, _, _ int, _ func() bool) (string, string, int, error) {
	lines := strings.SplitAfter(strings.TrimSuffix(in, "\n")+"\n", "\n")
	sort.Strings(lines)
	return strings.Join(lines, ""), "", 0, nil
}

func (p *pane) start(progname string, args ...string) {
	go func() { p.done <- Run(p.host, progname, args) }()
}

func (p *pane) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.out.Write(b)
	return len(b), nil
}

func (p *pane) typed(s string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	defer p.more.Broadcast()
	if p.raw {
		p.in = append(p.in, s...)
		return
	}
	for _, c := range []byte(s) {
		switch c {
		case 3:
			p.line, p.in = nil, nil
			p.stops++
			p.out.WriteString("^C\n")
			p.term.Signal(syscall.SIGINT)
		case '\r', '\n':
			p.in = append(append(p.in, p.line...), '\n')
			p.line = nil
			p.out.WriteByte('\n')
		default:
			p.line = append(p.line, c)
			p.out.WriteByte(c)
		}
	}
}

func (p paneIn) Read(b []byte) (int, error) {
	time.Sleep(p.slow)
	p.mu.Lock()
	defer p.mu.Unlock()
	for stops := p.stops; len(p.in) == 0 || p.raw; p.more.Wait() {
		if p.gone {
			return 0, io.ErrClosedPipe
		}
		if stops != p.stops {
			return 0, tcellfe.ErrInterrupted
		}
	}
	n := copy(b, p.in)
	if i := strings.IndexByte(string(b[:n]), '\n'); i >= 0 {
		n = i + 1
	}
	p.in = p.in[n:]
	return n, nil
}

func (p paneTty) Start() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.raw, p.drained = true, false
	return nil
}

func (p paneTty) Stop() error {
	p.mu.Lock()
	ahead := string(p.in)
	p.raw, p.in = false, nil
	p.mu.Unlock()
	p.typed(ahead)
	return nil
}

func (p paneTty) Drain() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.drained = true
	p.more.Broadcast()
	return nil
}

func (p paneTty) Read(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for ; !p.drained; p.more.Wait() {
		if p.gone {
			return 0, io.ErrClosedPipe
		}
		if len(p.in) > 0 {
			n := copy(b, p.in)
			p.in = p.in[n:]
			return n, nil
		}
	}
	return 0, io.EOF
}

func (p paneTty) Unread(b []byte) {
	p.mu.Lock()
	p.in = append(append([]byte(nil), b...), p.in...)
	raw := p.raw
	p.mu.Unlock()
	if !raw {
		p.Stop()
	}
}

func (p paneTty) Close() error           { return nil }
func (p paneTty) NotifyResize(cb func()) { p.mu.Lock(); p.resized = cb; p.mu.Unlock() }
func (p paneTty) WindowSize() (tc.WindowSize, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return tc.WindowSize{Width: p.w, Height: p.h}, nil
}

var escapes = regexp.MustCompile(`\x1b(\[[0-9;?<>=]*[ -/]*[@-~]|\][^\x07\x1b]*(\x07|\x1b\\)|[()].|[=>78])`)

func (p *pane) shown() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return escapes.ReplaceAllString(p.out.String(), "")
}

func (p *pane) until(what string, ok func() bool) {
	p.t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			p.t.Fatalf("%s: not in time; shown:\n%q", what, p.shown())
		}
	}
}

// sees waits for text in what is shown from now on, and types next.
func (p *pane) sees(text, next string) {
	p.t.Helper()
	p.until("to see "+text, func() bool { return strings.Contains(p.shown(), text) })
	p.mu.Lock()
	p.out.Reset()
	p.mu.Unlock()
	p.typed(next)
}

func (p *pane) exits(want int) {
	p.t.Helper()
	select {
	case got := <-p.done:
		if got != want {
			p.t.Errorf("exit code %d, want %d; shown %q", got, want, p.shown())
		}
	case <-time.After(10 * time.Second):
		p.t.Fatalf("still running; shown %q", p.shown())
	}
}

func (p *pane) path(name string) string { return filepath.Join(p.host.Dir, name) }

func (p *pane) write(name, text string) {
	p.t.Helper()
	if err := os.WriteFile(p.path(name), []byte(text), 0o600); err != nil {
		p.t.Fatal(err)
	}
}

func (p *pane) holds(name, want string) {
	p.t.Helper()
	p.until(fmt.Sprintf("%s to hold %q", name, want), func() bool {
		b, _ := os.ReadFile(p.path(name))
		return string(b) == want
	})
}

// quiet fails the test if it writes on the standard streams of the process.
func quiet(t *testing.T) {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	out, errOut := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = f, f
	t.Cleanup(func() {
		os.Stdout, os.Stderr = out, errOut
		if b, _ := os.ReadFile(f.Name()); len(b) > 0 {
			t.Errorf("on the process's streams: %q", b)
		}
		f.Close()
	})
}

// Several editors in one process, and keys typed behind the last command are
// for what reads the terminal next.
func TestHostEdit(t *testing.T) {
	quiet(t)
	var all sync.WaitGroup
	for i := range 4 {
		p := newPane(t)
		all.Add(1)
		go func() {
			defer all.Done()
			p.write("x", "c\nb\na\n")
			p.start("vi", "x")
			p.sees("~", fmt.Sprintf("x:1,$!sort\ri%d\x1b:w\r", i))
			p.holds("x", fmt.Sprintf("%d\na\nb\n", i))
			p.mu.Lock()
			p.w, p.h = 60, 10
			cb := p.resized
			p.mu.Unlock()
			cb()
			p.typed("\x1b[B\x1b[Bx:wq\recho ahead\rand more")
			p.exits(0)
			p.holds("x", fmt.Sprintf("%d\na\n\n", i))
			b := make([]byte, 100)
			n, err := paneIn{p}.Read(b)
			if string(b[:n]) != "echo ahead\n" || err != nil {
				t.Errorf("typed ahead: %q, %v", b[:n], err)
			}
			if string(p.line) != "and more" {
				t.Errorf("then %q", p.line)
			}
		}()
	}
	all.Wait()
}

// Q is ex on the pane's own lines.
func TestHostExMode(t *testing.T) {
	quiet(t)
	p := newPane(t)
	p.write("x", "one\ntwo\n")
	p.start("vi", "x")
	p.sees("~", "Q")
	p.sees(":", "1p\r")
	p.sees("one\n:", "s/o/\x03") // the line is dropped
	p.sees("^C\n:", "2s/two/2/\r")
	p.sees("2\n:", "nonsense\r")
	p.sees("The nonsense command is unknown\n:", "vi\r")
	p.sees("~", "ofrom vi\x1bQw\rq\rls\r") // all typed at once
	p.exits(0)
	p.holds("x", "one\n2\nfrom vi\n")
	b := make([]byte, 100)
	if n, _ := (paneIn{p}).Read(b); string(b[:n]) != "ls\n" {
		t.Errorf("typed ahead: %q", b[:n])
	}
}

// A ^C right after the prompt, before the Read has begun, is one all the same.
func TestHostExInterruptEarly(t *testing.T) {
	quiet(t)
	p := newPane(t)
	p.slow = 300 * time.Millisecond
	p.write("x", "one\n")
	p.start("vi", "x")
	p.sees("~", "Q")
	p.sees("\n:", "s/o/\x03")
	p.sees("^C\n:", "s/one/two/\r")
	p.sees("two\n:", "wq\r")
	p.exits(0)
	p.holds("x", "two\n")
}

// A pane that goes away leaves its changes to be recovered.
func TestHostHangup(t *testing.T) {
	quiet(t)
	for _, mode := range []string{"vi", "ex"} {
		p := newPane(t)
		p.write("x", "one\n")
		p.start("vi", "x")
		p.sees("~", "onot saved\x1b")
		p.until("the change", func() bool { return strings.Contains(p.shown(), "saved") })
		if mode == "ex" {
			p.typed("Q")
			p.sees("\n:", "")
		}
		p.mu.Lock()
		p.gone = true
		p.term.Signal(syscall.SIGHUP)
		p.more.Broadcast()
		p.mu.Unlock()
		p.exits(0)
		p.holds("x", "one\n")

		next := newPane(t)
		next.host.Dir, next.host.Recdir = p.host.Dir, p.host.Recdir
		next.start("vi", "-r", "x")
		next.sees("not saved", ":w!\r:q\r")
		next.exits(0)
		next.holds("x", "one\nnot saved\n")
	}
}

// The environment and the directory are those of the host.
func TestHostEnvironment(t *testing.T) {
	quiet(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("EXINIT", "set number")
	p := newPane(t)
	p.write(".exrc", "set shiftwidth=3\n")
	p.write("x", "a\n")
	os.Mkdir(p.path("sub"), 0o700)
	p.start("vi", "x")
	p.sees("~", ">>:set number?\r")
	p.sees("nonumber", ":cd sub\r:cd\r:w y\r:e ~/x\r:q!\r")
	p.exits(0)
	p.holds("y", "   a\n")
}

// What needs a process of its own is refused; :sh is the host's.
func TestHostShell(t *testing.T) {
	quiet(t)
	p := newPane(t)
	p.start("vi", "x")
	p.sees("~", "\x1a")
	p.sees("Suspend not supported", ":sh\r")
	p.sees("Shell not available", ":q\r")
	p.exits(0)

	p = newPane(t)
	p.term.Shell = func(dir string) error {
		if dir != p.host.Dir {
			t.Errorf("in %q", dir)
		}
		b := make([]byte, 100)
		n, _ := p.term.In.Read(b)
		if string(b[:n]) != "hello\n" {
			t.Errorf("read %q", b[:n])
		}
		return errors.New("it failed")
	}
	p.start("vi", "x")
	p.sees("~", ":sh\r")
	p.until("cooked mode", func() bool { p.mu.Lock(); defer p.mu.Unlock(); return !p.raw })
	p.typed("hello\r")
	p.sees("it failed", "iback\x1b:wq\r")
	p.exits(0)
	p.holds("x", "back\n")

	p = newPane(t)
	p.host.Runner = nil
	p.start("vi", "x")
	p.sees("~", ":!ls\r")
	p.sees("not available here", ":q\r ") // and a key, as in nvi
	p.exits(0)
}

// Ex reads a script, and writes where the host says.
func TestHostScript(t *testing.T) {
	quiet(t)
	p := newPane(t)
	p.write("x", "one\ntwo\n")
	var out strings.Builder
	p.host.Script, p.host.Out = strings.NewReader("1p\n$d\nw\n"), &out
	p.start("ex", "-s", "x")
	p.exits(0)
	p.holds("x", "one\n")
	if out.String() != "one\n" {
		t.Errorf("out: %q", out.String())
	}
	p.host.Script = strings.NewReader("stop\n")
	p.start("ex", "-s", "x")
	p.exits(1)
}

// What a command at the start prints is read before the screen.
func TestHostStartup(t *testing.T) {
	quiet(t)
	p := newPane(t)
	p.write("x", "one\ntwo\n")
	p.start("vi", "-c", "1p", "x")
	p.sees("Press Enter to continue: ", "\r")
	p.sees("~", ":q\r")
	p.exits(0)

	p.start("vi", "-c", "1p", "x")
	p.sees("Press Enter to continue: ", "\x03")
	p.sees("~", ":q\r")
	p.exits(0)

	p.start("vi", "-Z")
	p.exits(1)
	p.start("vi", "-g", "x")
	p.exits(1)
	p.sees("-g and -G are not supported here", "")
}
