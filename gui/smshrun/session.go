package smshrun

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/goexvi-ctrl/smsh/shell"
)

// maxPending is how much output a command may be ahead of the host. More has
// to wait, as it would for a terminal: a loop that prints must not fill the
// memory faster than a view can show it.
const maxPending = 64 << 10

// closeWait is how long Close gives the command and the EXIT trap to end.
const closeWait = time.Second

// A Session is an interactive shell in a view of the host, the iPad's :shell:
// a smsh shell fed a line at a time. Variables, functions and the directory
// last as long as it does. A command runs in a goroutine while the host, on
// its main thread, collects the output and may interrupt it.
type Session struct {
	sh   *shell.Shell
	repl *shell.LineREPL
	kill context.CancelFunc // ends all that the shell runs

	mu     sync.Mutex
	room   *sync.Cond    // out has been taken, or wakes has changed
	out    []byte        // not collected yet
	wakes  int           // interrupts so far
	closed bool          // nobody collects the output any more
	done   chan struct{} // closed when the command is; nil if none runs
	exited bool
}

// OpenSession starts a shell in the directory cwd, for a view of cols by rows
// characters. It runs .smshrc as Feed would run a first command, waiting for it at
// most wait.
func OpenSession(cwd string, cols, rows int, wait time.Duration) *Session {
	s := &Session{sh: shell.New()}
	s.room = sync.NewCond(&s.mu)
	var ctx context.Context
	ctx, s.kill = context.WithCancel(context.WithValue(context.Background(), sessionKey{}, true))
	s.sh.SetContext(ctx)
	// New() seeds vars from the environment; an inherited PS1/PS2 may carry
	// terminal escape sequences meant for a real tty, so use the plain
	// built-in defaults ("smsh$ " / "> ").
	s.sh.Unset("PS1")
	s.sh.Unset("PS2")
	enter(s.sh, cwd)
	setSize(s.sh, cols, rows)
	s.sh.SetTerminal(screen{s, rows, cols})
	s.repl = s.sh.LineREPL()
	await(s.start(func(sio *shell.IO) bool {
		s.sh.RunStartup(sio)
		return false
	}), wait)
	return s
}

// Prompt returns the prompt for the next line: PS2 while a command is being
// continued, PS1 otherwise, and nothing while one is running.
func (s *Session) Prompt() string {
	if s.Running() {
		return ""
	}
	return s.repl.Prompt()
}

// Feed runs a line, unless a command is running. It waits for it to end, but
// at most wait, so that a short command is over when Feed returns.
func (s *Session) Feed(line string, wait time.Duration) {
	await(s.start(func(sio *shell.IO) bool {
		_, exited := s.repl.Feed(line, sio)
		if exited {
			s.sh.RunExitTrap(sio)
		}
		return exited
	}), wait)
}

// await waits for what start has started, but at most wait.
func await(done <-chan struct{}, wait time.Duration) {
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(wait):
	}
}

// start has the shell do run, which reports whether that ended the shell, in a
// goroutine. The channel is closed when it is done, and nil if the shell is
// busy or gone.
func (s *Session) start(run func(sio *shell.IO) (exited bool)) <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done != nil || s.exited || s.closed {
		return nil
	}
	done := make(chan struct{})
	s.done = done
	go func() {
		exited := run(shell.NewIO(nil, output{s}, output{s}))
		s.mu.Lock()
		defer s.mu.Unlock()
		s.exited = exited
		s.done = nil
		close(done)
	}()
	return done
}

// Running reports whether a command is running. Ask before Output, or the end
// of what it wrote may be missed.
func (s *Session) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.done != nil
}

// Exited reports whether the shell has run an exit.
func (s *Session) Exited() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exited
}

// Output returns what has been written since the last call. A character of
// which the rest has yet to come is left for the next one, and NULs are left
// out, as a terminal does.
func (s *Session) Output() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.out)
	if s.done != nil {
		for i := n - 1; i >= 0 && i >= n-utf8.UTFMax; i-- {
			if utf8.RuneStart(s.out[i]) {
				if !utf8.FullRune(s.out[i:]) {
					n = i
				}
				break
			}
		}
	}
	text := string(bytes.ReplaceAll(s.out[:n], []byte{0}, nil))
	s.out = append([]byte(nil), s.out[n:]...)
	s.room.Broadcast()
	return text
}

// Interrupt is ^C: it stops the running command, or drops an unfinished one.
func (s *Session) Interrupt() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done == nil {
		s.repl.Reset()
		return
	}
	s.wakes++
	s.room.Broadcast()
	go interruptUntil(s.sh, s.done)
}

// Close ends the shell and what it runs, once the EXIT trap has had a chance.
// It does not wait for that.
func (s *Session) Close() {
	s.Interrupt()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	s.out = nil
	s.room.Broadcast()
	time.AfterFunc(closeWait, s.kill)
	done, exited := s.done, s.exited
	go func() {
		if done != nil {
			select {
			case <-done:
				exited = s.Exited()
			case <-time.After(closeWait):
				return
			}
		}
		if !exited {
			defer func() { _ = recover() }()
			s.sh.RunExitTrap(shell.NewIO(nil, nil, nil))
		}
	}()
}

// output is what the shell of a Session writes to.
type output struct{ s *Session }

func (o output) Write(p []byte) (int, error) {
	s := o.s
	s.mu.Lock()
	defer s.mu.Unlock()
	for wakes := s.wakes; len(s.out) >= maxPending && !s.closed && wakes == s.wakes; {
		s.room.Wait()
	}
	if !s.closed {
		s.out = append(s.out, p...)
	}
	return len(p), nil
}

// screen is the view as the shell's terminal, for what only a reader should
// see: ls puts a cloud after a file that is not downloaded. A command cannot have
// the keys, which go to the input line.
type screen struct {
	s           *Session
	lines, cols int
}

func (t screen) Is(stream any) bool {
	o, ok := stream.(output)
	return ok && o.s == t.s
}

func (t screen) Size() (lines, columns int) { return t.lines, t.cols }

// CloudSign returns what stands for the icon of a file that is not downloaded.
// ShellViewController.swift draws that in its place.
func (t screen) CloudSign() string { return "\U0010FFFD" }

func (t screen) Keys() (io.Reader, func(), error) {
	return nil, nil, errors.New("no keys in this view")
}

// interruptUntil interrupts sh, which another goroutine has been told to run
// something in and may not have started. done is closed when it has ended.
func interruptUntil(sh *shell.Shell, done <-chan struct{}) {
	for !sh.Interrupt() {
		select {
		case <-done:
			return
		case <-time.After(5 * time.Millisecond):
		}
	}
}
