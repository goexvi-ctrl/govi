package engine

import (
	"errors"
	"os/exec"
	"time"
)

// errInterrupted is returned by an interruptible operation (search, :g/:v, :s)
// when the user pressed ^C part-way through. It surfaces as nvi's "Interrupted"
// message; any partial results already applied (substitutions made, global
// commands run) are kept, matching nvi.
var errInterrupted = errors.New("Interrupted")

// Cooperative interrupt (^C / SIGINT) support.
//
// The engine runs single-threaded: a host feeds events through Engine.Input on
// one goroutine and the engine never mutates state concurrently. That makes an
// in-progress command uninterruptible through the normal event path -- the
// goroutine that would deliver the ^C is the very one blocked inside the command.
//
// Interrupt is the single, deliberate exception to the "a Frontend must never
// call back into the Engine concurrently" rule. A frontend detects ^C out of
// band (on its input goroutine, while Input is busy) and calls Interrupt; the
// engine then decides *when* to look:
//
//   - CPU-bound loops (search, :g/:v, :s) poll Interrupted() and abort.
//   - Blocking operations run the blocking work on a helper goroutine that
//     reports on a buffered channel, and select between that result and
//     InterruptChan(), so a ^C wakes them the instant it arrives.
//
// clearInterrupt resets the state when a command finishes (deferred at the top
// of Engine.Input, nvi's CLR_INTERRUPT), so a stale ^C cannot abort the next
// command. It is deliberately not cleared on entry: the frontend can set the
// flag out of band ahead of the Input that launches the command it aborts, and
// clearing on entry would swallow that ^C.

// Interrupt records that the user requested an interrupt. It is safe to call
// concurrently with the goroutine driving Input -- indeed that is the point.
// It sets an atomic flag (for pollers) and, without blocking, signals the
// buffered channel (for selectors).
func (e *Engine) Interrupt() {
	e.interrupted.Store(true)
	select {
	case e.interruptCh <- struct{}{}:
	default: // already signalled; the flag is enough
	}
}

// InterruptPoller is implemented by a Frontend whose host cannot deliver a ^C
// while a command runs because its input arrives on the very thread driving
// Engine.Input (a single-threaded GUI). Interrupted calls PollInterrupt
// periodically from inside CPU-bound loops so the host can look at its pending
// input -- e.g. pump its run loop -- and call Interrupt for a ^C it finds.
// PollInterrupt must not call back into the engine's normal entry points; the
// host queues any other input it discovers for after the command finishes.
//
// Frontends whose ^C already arrives out of band (the terminal's input
// goroutine, the macOS app's event pump) simply don't implement it, at no cost.
type InterruptPoller interface {
	PollInterrupt()
}

// Interrupted reports whether an interrupt has been requested since the last
// clearInterrupt. CPU-bound loops poll this between units of work. When the
// frontend is an InterruptPoller it is given a chance to deliver a pending ^C
// first, throttled (a cheap counter, then a clock check) so tight loops don't
// pay for it.
func (e *Engine) Interrupted() bool {
	if e.poller != nil {
		e.pollCount++
		if e.pollCount >= 256 {
			e.pollCount = 0
			if now := time.Now(); now.Sub(e.lastPoll) >= 25*time.Millisecond {
				e.lastPoll = now
				e.poller.PollInterrupt()
			}
		}
	}
	if e.interrupted.Load() {
		e.intrSeen = true
		return true
	}
	return false
}

// StartupInterrupted records a ^C typed at the startup "Press Enter to
// continue" prompt (D342). nvi's wait loop ends on it and leaves the
// interrupt flag set (common/main.c, common/key.c v_event_get
// G_INTERRUPTED): the first vi command runs with it set, so a search or
// :s in it stops at once, and when the command is done vi reports
// "Interrupted" (vi/vi.c gc_err_noflush) -- after the command's own message,
// if it made one. A command that sees the interrupt reports it itself.
// nvi's first screen then shows no file status line: the status message
// govi has for it goes.
func (e *Engine) StartupInterrupted() {
	e.startIntr = true
	if s := e.scr; s.msg != "" && s.msg == e.statusMsg {
		s.msg, s.msgKind = "", MsgNone
	}
	e.statusMsg = ""
}

// reportStartupInterrupt reports the startup interrupt once the first vi
// command that ev was part of is done: in command mode, with no command,
// colon line, ex text input, :s confirmation or map in progress.
func (e *Engine) reportStartupInterrupt(ev Event) {
	switch ev.(type) {
	case KeyEvent, StringEvent:
	default:
		return
	}
	if e.ExActive() {
		// Q is a vi command too: vi reports the interrupt as it leaves,
		// and the line is printed ahead of ex's first prompt. Ex itself
		// clears the flag before reading a command (ex/ex.c ex).
		e.startIntr = false
		if !e.intrSeen && e.scr.msg == "" {
			e.scr.msg, e.scr.msgKind = "Interrupted", MsgError
		}
		return
	}
	s := e.scr
	if s.mode != ModeCommand || !e.vi.idle() || s.exInput != nil || s.subConfirm != nil ||
		e.MapPending() || e.mappedKeysWaiting() {
		return
	}
	e.startIntr = false
	if e.intrSeen {
		e.intrSeen = false
		return
	}
	if s.msg == "Interrupted" {
		return
	}
	if a := s.marea; a != nil && a.waiting() {
		a.afterMsg = joinMsg(a.afterMsg, "Interrupted")
		return
	}
	e.queueMsg()
	s.msg, s.msgKind = "Interrupted", MsgError
}

// InterruptChan returns the channel a blocking operation selects on to abort
// promptly when a ^C arrives. It never carries a value; a receive means
// "interrupt requested".
func (e *Engine) InterruptChan() <-chan struct{} { return e.interruptCh }

// awaitCmd waits for an already-started command c, collecting its result with
// finish (which blocks until the output is ready and returns it), unless the
// user presses ^C first. On interrupt it sends the command the SIGINT nvi's
// terminal sends (interruptCmd: the shell and every utility it started) and
// returns errInterrupted at once, without waiting for finish: govi does not
// wait on, as nvi's proc_wait does, for a utility that is slow to die. What
// the SIGINT has not ended within cmdKillDelay is killed, so nothing is left
// running, and the helper goroutine, whose result lands in the buffered(1)
// channel with no reader, ends with it. A command whose shell is done in time
// keeps what ignored the SIGINT and holds none of its pipes: a job it started
// with &, as in nvi.
//
// c must already be started (so c.Process is non-nil for the kill). finish is
// run on the helper goroutine, so it may read output buffers the command fills.
func (e *Engine) awaitCmd(c *exec.Cmd, finish func() (string, error)) (string, error) {
	type result struct {
		out string
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := finish()
		done <- result{out, err}
	}()
	select {
	case r := <-done:
		return r.out, r.err
	case <-e.interruptCh:
		kill := interruptCmd(c)
		go func() {
			select {
			case <-done:
			case <-time.After(cmdKillDelay):
				kill()
			}
		}()
		return "", errInterrupted
	}
}

// cmdKillDelay is how long an interrupted command has to end on its SIGINT
// before it is killed (awaitCmd).
var cmdKillDelay = time.Second

// ClearInterrupt drops an interrupt that nothing is left to see. A host calls
// it after running engine work outside Input, which clears the interrupt
// itself when a command ends: the files a terminal session opens at startup,
// and an ex mode command line (ExFeed). Without it a ^C typed then would stop
// the first search or :g that follows.
func (e *Engine) ClearInterrupt() { e.clearInterrupt() }

// clearInterrupt resets both interrupt representations. It is deferred at the
// top of Engine.Input so the reset happens when the command finishes: this
// command's interruptible loops observe a ^C set (possibly out of band, ahead of
// this Input) before it is dropped, and the drop keeps it from leaking into the
// next command.
func (e *Engine) clearInterrupt() {
	e.interrupted.Store(false)
	e.intrSeen = false
	select {
	case <-e.interruptCh:
	default:
	}
}
