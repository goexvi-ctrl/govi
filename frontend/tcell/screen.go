// Package tcell is a terminal Frontend for the editor engine, built on
// github.com/gdamore/tcell/v2. It renders the engine's semantic View onto a
// character grid and translates terminal key events into engine events. It is
// one consumer of the engine boundary; the engine itself has no terminal
// dependency.
package tcell

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	tc "github.com/gdamore/tcell/v2"
	"golang.org/x/term"

	"govi/engine"
)

// Frontend renders the engine to a terminal via tcell.
type Frontend struct {
	term *Terminal // nil for that of the process

	scr tc.Screen
	eng *engine.Engine
	// title is the title showTitle gave the terminal's window, or "" while the
	// window has its own.
	title string

	// quote finds the bytes of a key typed after a ^V (rawtty.go); nil
	// for a caller's screen, whose input bytes are not seen.
	quote *quoteTracker

	// pasting is set between the start and the end of a paste, and
	// engPasting when the engine has been told of it (syncPaste).
	pasting, engPasting bool

	// colonRows is the most rows the colon line being typed has needed (see
	// wrapColonLine).
	colonRows int

	// inited is set once the tcell screen has been initialized -- raw mode and
	// the alternate screen buffer. It stays false for a session started in ex
	// mode (goex/-e) until the user enters vi mode: ex is a scrolling line
	// interface on the normal screen, and must not clear the terminal. closed
	// is set once the screen has been finalized; nothing may Resume or paint
	// after that (tcell's Fini is once-only, so a stray Resume would leave the
	// tty raw in the alternate screen with no way back).
	inited bool
	closed bool
	// realTTY is set for the terminal New opens, not a caller's screen: only
	// it has the emergency restore (emergency.go).
	realTTY bool

	// startOut is set while a session that starts in ex mode has shown its
	// startup messages: ex goes on below them.
	startOut bool
	// startWrote is set once StartupWrite has written on the terminal,
	// until the startup is over.
	startWrote bool

	// suspended is set while the tcell screen is Suspend()ed for the Q ex-mode
	// line REPL. Painting is forbidden: tcell's disengage resizes the cell
	// buffer to 0x0 while keeping the old w/h, and a draw against that spins
	// forever on zero-width cells.
	suspended bool
	// termLeft is set while a :! command has the terminal (TermLeave), or
	// a vi read filter has set the display aside (TermRead, with readHeld
	// set): the screen is suspended, and TermReturn resumes it.
	termLeft bool
	// termOpen reports that the last line on the normal screen is not ended
	// (a continue prompt): Close ends it, so that the shell's prompt gets a
	// line of its own (D629).
	termOpen bool
	readHeld bool
	// sigCh is the channel the editor's signals arrive on (installSignals),
	// set aside while a :! command runs on the terminal (TermRun).
	sigCh chan os.Signal
	// sigIn is where they are read: sigCh as passed on by relaySignals.
	sigIn <-chan os.Signal
	// batch is the burst of events being handled and batchPos the next one;
	// events is the channel more come on (processEvents). aheadDone is set
	// once a :! run on the terminal has taken every event read ahead of it
	// (readAheadBytes).
	batch     []tc.Event
	batchPos  int
	events    <-chan []tc.Event
	aheadDone bool
	// exAhead is the keys typed ahead of Q, already read by the raw
	// screen, replayed by the ex line reader (D482). \r separates lines.
	exAhead []byte
	// raw is the terminal under scr, nil for a screen the caller made.
	// cutLate is set while a cutMark captureExTypeahead stopped waiting for
	// may still come.
	raw     *rawTty
	cutLate bool

	startErr error // see StartError

	inEventBurst bool
	paintPending bool
	paintUrgent  bool // mode/message/overlay: paint immediately mid-burst
	forceSync    bool // ^L/^R: next paint calls Sync() to recover a corrupted tty
	lastPaintAt  time.Time
	paintTimer   *time.Timer // reused by processEvents while a paint is pending

	flash flasher // the flash option (Flash)

	// frame is the screen being composed by paintNow, frameW x frameH cells,
	// row-major. Every writer draws into it with setCell; present then hands
	// each cell to tcell exactly once. See flushFrame.
	frame          []frameCell
	frameW, frameH int

	// shown is the frame before it, which scrollShown compares it with. flushed
	// is set once frame has been handed to tcell and may take shown's place.
	shown          []frameCell
	shownW, shownH int
	flushed        bool
}

// New returns a Frontend over the terminal. Call Attach with the engine, then
// Run. The screen is initialized lazily, on first entry to vi mode: a session
// that starts and ends in ex mode never touches raw mode or the alternate
// screen buffer.
func New() (*Frontend, error) {
	raw := &rawTty{}
	raw.rec.lastV = -1
	if scr, err := tc.NewTerminfoScreenFromTty(raw); err == nil {
		return &Frontend{scr: scr, realTTY: true, raw: raw, quote: &quoteTracker{rec: &raw.rec}}, nil
	}
	scr, err := tc.NewScreen()
	if err != nil {
		return nil, err
	}
	return &Frontend{scr: scr, realTTY: true}, nil
}

// NewWithScreen builds a Frontend over a caller-provided tcell Screen. It is
// used by tests (with a SimulationScreen) and by hosts that manage their own
// screen. The screen is initialized here, eagerly.
func NewWithScreen(scr tc.Screen) (*Frontend, error) {
	f := &Frontend{scr: scr}
	if err := f.ensureScreen(); err != nil {
		return nil, err
	}
	return f, nil
}

// ensureScreen initializes the tcell screen (raw mode + alternate screen
// buffer) if it is not already running.
func (f *Frontend) ensureScreen() error {
	if f.inited {
		return nil
	}
	// Save the cooked modes and catch the fatal signals before tcell sets
	// the terminal raw, so that govi dying leaves it usable (emergency.go).
	if f.realTTY {
		saveEmergencyTermios()
		installEmergencyHandlers()
	}
	useUTF8()
	if err := f.scr.Init(); err != nil {
		return err
	}
	f.scr.SetStyle(tc.StyleDefault)
	f.scr.EnablePaste()
	f.inited = true
	return nil
}

// Attach binds the engine the frontend drives.
func (f *Frontend) Attach(e *engine.Engine) {
	f.eng = e
	e.SetTermKeys(termKeys())
	e.SetKeyStrings(keyStrings(f.term.getenv("TERM")))
}

// Close restores the terminal. It is a no-op if the screen was never
// initialized (a pure ex-mode session) or is already closed.
func (f *Frontend) Close() {
	if f.scr != nil && f.inited && !f.closed {
		f.closed = true
		f.flashing().end()
		f.scr.Fini()
		if f.termOpen {
			f.termOpen = false
			io.WriteString(f.term.out(), "\n")
		}
		disarmEmergency()
	}
}

// setTermOpen notes whether the last line on the normal screen is not ended
// (termOpen). What is written while the full-screen display is held for a
// read filter is not on the normal screen.
func (f *Frontend) setTermOpen(open bool) {
	if !f.readHeld {
		f.termOpen = open
	}
}

// recoverFlushDelay is how long after the user pauses to flush the recovery
// file with any changes the throttled sync has not yet captured.
const recoverFlushDelay = 2 * time.Second

// Run drives the editor until a quit command is issued. It alternates between
// the full-screen visual loop and, when in ex mode (started as goex/-e, or
// entered with Q), a line-oriented ex REPL on the normal screen buffer
// (matching nvi: ex is a scrolling line interface usable on a paper terminal).
// The tcell screen -- raw mode, alternate buffer -- starts on first entry to
// vi mode, so a pure ex session never disturbs the terminal.
func (f *Frontend) Run() {
	// The signals are caught from the start: a ^C at the startup prompt
	// ends the wait, it does not kill the editor (D342).
	f.sigCh = f.installSignals()
	defer signalStop(f.sigCh)
	sigCh, stopRelay := f.relaySignals(f.sigCh)
	f.sigIn = sigCh
	defer stopRelay()

	if f.startupPause(sigCh) {
		return
	}
	if f.eng.ExActive() {
		// Starting in ex mode: no screen yet, so size the engine (ex output
		// formatting, the window option) from the tty directly.
		w, h := f.term.Size()
		f.eng.Resize(textRows(h), w)
	}

	for !f.eng.ShouldQuit() {
		if f.eng.ExActive() {
			f.runExMode(sigCh)
			continue
		}
		if err := f.ensureScreen(); err != nil {
			f.startErr = err
			return
		}
		// Entering (or returning to) vi: repaint the full-screen display.
		f.scr.Sync()
		w, h := f.scr.Size()
		f.eng.Resize(textRows(h), w)
		if f.runVisual(sigCh) {
			return
		}
	}
}

// StartError is the reason the screen could not start, which ended Run, or nil.
func (f *Frontend) StartError() error { return f.startErr }

// relaySignals passes the signals of in on to the channel it returns, until
// stop is called. A fatal one is also reported to the engine at once
// (Engine.Terminate): the loop that handles it does not run while a command
// does, and a command that waits, or takes long, stops for it.
func (f *Frontend) relaySignals(in <-chan os.Signal) (out <-chan os.Signal, stop func()) {
	ch := make(chan os.Signal, cap(in))
	done := make(chan struct{})
	go func() {
		defer restoreOnPanic()
		for {
			select {
			case s := <-in:
				if engine.SignalInfoFor(s).Action == engine.SigActFatal {
					f.eng.Terminate()
				}
				select {
				case ch <- s:
				case <-done:
					return
				}
			case <-done:
				return
			}
		}
	}()
	return ch, func() { close(done) }
}

// startupPause shows what the -c/+cmd command printed and a command run in
// between has not already had written (StartupWrite), before any screen exists, and waits for a line, as nvi's main does when ex had to write to
// the terminal during startup (common/main.c, SC_SCR_EX): the output, from
// the bottom row of the terminal (writeStartupLines), then "Press Enter to
// continue: ", read in cooked mode up to a newline (startupWait).
//
// A ^C ends the wait as well. nvi's wait loop leaves the interrupt flag
// set (common/key.c v_event_get, G_INTERRUPTED), so vi reports
// "Interrupted" after its first command (vi/vi.c gc_err_noflush); ex clears
// it before reading a command (ex/ex.c ex). It returns true when a fatal
// signal has ended the editor.
//
// A ^C that stopped the -c command is reported by vi in the same way
// (Engine.TakeStartupInterrupt, D458). When the command failed without
// looking at it (a :r !cmd, :w !cmd, a shell expansion), nvi's wait loop
// takes it as its answer: the prompt is written and vi starts at once.
func (f *Frontend) startupPause(sigCh <-chan os.Signal) (exit bool) {
	out := f.eng.TakeStartupLines()
	cmdIntr, noWait := f.eng.TakeStartupInterrupt()
	intr := false
	if len(out) != 0 || f.startWrote {
		f.StartupWrite(out)
		f.startWrote = false
		f.startOut = f.eng.ExActive()
		fmt.Fprint(f.term.out(), "Press Enter to continue: ")
		if !noWait && f.term != nil {
			intr, exit = f.term.startupWait(sigCh, f.handleSignal)
		} else if !noWait {
			intr, exit = startupWait(os.Stdin, os.Stdout, sigCh, f.handleSignal)
		}
	}
	if (intr || cmdIntr) && !exit && !f.eng.ExActive() {
		f.eng.StartupInterrupted()
	}
	return exit
}

// runVisual is the full-screen event loop. It returns true when the host should
// exit immediately (fatal signal).
func (f *Frontend) runVisual(sigCh <-chan os.Signal) bool {
	f.aheadDone = false
	events := make(chan []tc.Event)
	quit := make(chan struct{})
	raw := make(chan tc.Event, rawEventBuffer)
	go func() {
		defer restoreOnPanic()
		f.scr.ChannelEvents(raw, quit)
	}()
	go f.forwardInterrupts(raw, events)
	defer func() {
		close(quit)
		// Unblock a PollEvent that may be waiting for a key so the goroutine sees
		// the closed quit channel and exits before we suspend the screen. The
		// goroutine may return without taking it: the event then stays in
		// tcell's queue for the next runVisual (Q, then vi), so it carries
		// wakeUp and is never taken for the user's ^C (D306).
		f.scr.PostEvent(tc.NewEventInterrupt(wakeUp{}))
		// Wait until both goroutines have ended, so that neither takes a
		// key meant for the next runVisual.
		for range events {
		}
		if f.eng.ShouldQuit() {
			f.term.unread(f.exAhead)
			f.exAhead = nil
		}
	}()

	for !f.eng.ShouldQuit() && !f.eng.ExActive() {
		var timer <-chan time.Time
		recoverFlush := false
		switch {
		case f.eng.MatchPending():
			if d := matchWait(f.eng); d > 0 {
				timer = time.After(d)
			}
		case f.eng.MapPending():
			// keytime / escapetime; with notimeout, wait for the next key.
			if d := mapWait(f.eng); d > 0 {
				timer = time.After(d)
			}
		case f.eng.NeedsRecoverySync():
			// Flush the recovery file shortly after the user pauses.
			timer = time.After(recoverFlushDelay)
			recoverFlush = true
		}
		// processEvents drains input bursts without selecting on sigCh; signals
		// wait until the burst ends (bursts are short in practice).
		select {
		case batch := <-events:
			if f.processEvents(events, batch) {
				return false // events channel closed
			}
		case sig := <-sigCh:
			if f.handleSignal(sig) {
				return true
			}
			// SIGQUIT enters ex without a key, so processEvents has not
			// taken what was typed after it (D515).
			if f.eng.ExActive() {
				f.captureExTypeahead(events)
				return false
			}
		case <-timer:
			if recoverFlush {
				f.eng.SyncRecovery()
			} else {
				f.eng.Input(engine.TimeoutEvent{})
			}
		}
	}
	return false
}

// runExMode runs ex as a cooked-mode line REPL: print the prompt, read a line
// (echoed and line-edited by the terminal), feed it to the engine, and print
// the output, scrolling like a terminal. It returns when the user types
// visual/vi or quits. When entered from vi (Q), the full-screen display is
// suspended around it; when the session started in ex mode there is no screen
// to leave.
//
// Like nvi (cl/cl_screen.c cl_screen), ex starts on the last line of the
// terminal, so the prompt and the output scroll up from the bottom row.
func (f *Frontend) runExMode(sigCh <-chan os.Signal) {
	f.termOpen = false // ex ends its lines itself
	if f.inited {
		f.flashing().end()
		if err := f.scr.Suspend(); err != nil {
			return
		}
		f.suspended = true
		// Keys that reached the terminal after the screen's reader
		// stopped but before cooked mode was back: on Linux they keep
		// their raw CR, so they are taken as typed-ahead lines (D515).
		if f.term == nil {
			f.exAhead = append(f.exAhead, rawLeftover(os.Stdin)...)
		}
	}
	// Resume the full-screen display only when going back to vi mode. On quit
	// (or a fatal signal) the screen has been finalized -- Fini is once-only,
	// so a Resume here would put the tty back into raw mode and the alternate
	// screen with nothing left to restore it.
	defer func() {
		if f.inited && !f.closed {
			f.scr.Resume()
			f.suspended = false
		}
	}()

	out := f.term.out()
	tty := f.term.isTTY()
	if !f.startOut {
		// After startup messages the ex screen is there already.
		io.WriteString(out, exScreenStart(f.term.exScreenRows(f.eng.IntOption("lines"))))
	}
	f.startOut = false
	if f.inited {
		// Q (or ^\) from vi: nvi's v_exmode writes a newline "to move
		// out of the vi screen", so the last row of what the normal
		// screen showed scrolls up, and a blank row comes before the
		// first ":" (D367).
		io.WriteString(out, "\n") // cooked mode: the tty adds the CR
	}

	// A message queued before the REPL starts (the file-load line at an
	// ex-mode startup) prints ahead of the first prompt, as nvi's ex does.
	// A silent session shows no informational line (SC_EX_SILENT).
	if !f.eng.SilentSession() {
		if m, k := f.eng.TakeMessage(); m != "" {
			f.term.printMsgLine(out, m, k == engine.MsgError && f.eng.InverseErrors())
		}
	} else {
		f.eng.TakeMessage()
	}

	// The terminal is read by a goroutine, one read at a time, so that a
	// signal can be taken while the read waits. A read is only started when
	// what the previous one returned has been used, so nothing is read from
	// the terminal after ex mode is left.
	type readResult struct {
		b   []byte
		err error
	}
	readCh := make(chan readResult, 1)
	reading := false
	eofs := 0
	reprompt := true
	// What is read and not used yet. It starts with the keys the raw screen
	// already took, ahead of Q (D482). Each line of those is echoed on its
	// own: the tty did not echo them, and a whole buffer echoed at once
	// would show the next line before this one runs.
	pend, ahead := f.exAhead, true
	f.exAhead = nil
	typed := "" // the line so far, when a ^D came in the middle of it
	scriptLine := 0
	cont := "" // the lines read so far of a command that goes on
	for f.eng.ExActive() && !f.eng.ShouldQuit() {
		prompt := f.eng.ExPrompt()
		if cont != "" {
			prompt = ""
		}
		if reprompt {
			fmt.Fprint(out, prompt)
		}
		reprompt = true
		if len(pend) == 0 {
			ahead = false
			if !reading {
				reading = true
				go func() {
					defer restoreOnPanic()
					b := make([]byte, 64<<10)
					n, err := f.term.in().Read(b)
					readCh <- readResult{b[:n], err}
				}()
			}
			var res readResult
			interrupted := false
			interrupt := func() {
				if f.eng.ExConfirming() {
					// The message goes below the [ynq] prompt.
					fmt.Fprintln(out)
				}
				m := f.eng.ExInterrupt()
				if m != "" || f.term == nil { // a Terminal has gone to a new line
					f.term.printMsgLine(out, m, m != "" && f.eng.InverseErrors())
				}
				interrupted = true
			}
		wait:
			for {
				select {
				case res = <-readCh:
					reading = false
					if errors.Is(res.err, ErrInterrupted) {
						f.term.dropInterrupt(sigCh)
						interrupt()
					}
					break wait
				case sig := <-sigCh:
					// An interrupt while a line is read: the terminal has
					// dropped what was typed of it. At the ":" prompt ex starts
					// a new line and prompts again (nvi ex.c: "if
					// (INTERRUPTED(sp)) { ex_puts("\n") ..."); an a/i/c text
					// line ends the text input with "Interrupted".
					if engine.SignalInfoFor(sig).Action == engine.SigActInterrupt {
						if f.term != nil {
							// The Read ends too, unless it had not begun;
							// then it goes on, for the next line.
							select {
							case res = <-readCh:
								reading = false
								pend = res.b
							case <-time.After(pairWait):
							}
						}
						interrupt()
						break wait
					}
					// Another signal handled: go on waiting for the line.
					if f.handleSignal(sig) {
						return
					}
				}
			}
			switch {
			case interrupted:
				typed, cont = "", ""
				continue
			case len(res.b) > 0:
				eofs = 0
				pend = res.b
				if tty && pend[len(pend)-1] != '\n' {
					// The tty hands over an unfinished line when ^D is
					// typed, without the ^D (nvi cl_read puts it back).
					pend = append(pend, ctrlD)
				}
				reprompt = false
				continue
			case tty && eofs < 50 && (f.term == nil || res.err == io.EOF):
				// A ^D with nothing before it reaches us as an end of file;
				// only fifty in a row are one (nvi cl_read).
				eofs++
				pend = []byte{ctrlD}
				reprompt = false
				continue
			}
			// End of file or a read error: return to visual mode.
			fmt.Fprintln(out)
			// A :s///c question left unanswered fails (nvi ex_txt).
			lines, cerr := f.eng.ExConfirmEOF()
			for _, o := range lines {
				fmt.Fprintln(out, o)
			}
			if cerr != nil {
				for _, m := range strings.Split(engine.MessageText(cerr.Error()), "\n") {
					if m != "" {
						f.term.printMsgLine(out, m, f.eng.InverseErrors())
					}
				}
			}
			f.eng.RunEx("visual")
			return
		}
		var text string
		var end byte
		text, end, pend = cutTyped(pend, ahead)
		if ahead {
			fmt.Fprint(out, text)
			if end == '\n' {
				fmt.Fprintln(out)
			}
		}
		typed += text
		switch end {
		case 0: // the rest is still to come
			reprompt = false
			continue
		case ctrlD:
			// nvi ex_txt: on a ":" line with nothing but blanks before it, ^D
			// is the command that scrolls. In a/i/c text it works on the
			// autoindent. Anywhere else it is dropped: after other
			// characters, in an answer to :s///c and on a line a command
			// goes on in.
			switch {
			case f.eng.ExCollecting():
				if typed, reprompt = f.eng.ExInputCtrlD(typed); reprompt {
					fmt.Fprint(out, "\r\x1b[K")
				}
			case cont == "" && !f.eng.ExConfirming() && strings.Trim(typed, " \t") == "":
				typed = ""
				f.exScroll(out)
			default:
				reprompt = false
			}
			continue
		}
		line := strings.TrimRight(typed, "\r")
		typed = ""
		if f.eng.Scripted() {
			scriptLine++
		}
		if f.eng.ExLineContinues(line) {
			cont += line + "\n"
			continue
		}
		first := scriptLine - strings.Count(cont, "\n")
		line, cont = cont+line, ""

		// A bare <enter> at the ":" prompt, shown or not (noprompt), steps to
		// the next line. nvi replaces the prompt with that line, so the
		// terminal (which already echoed the newline after ":") is moved back
		// up to overwrite the prompt line; a failed step leaves the ":" and
		// prints the message below it. A line of only a Unicode space is a
		// command, not a blank line: nvi's ex prompt skips space and tab only.
		if !f.eng.ExCollecting() && !f.eng.ExConfirming() && strings.Trim(line, " \t") == "" {
			if text, ok := f.eng.ExStep(); ok {
				fmt.Fprintf(out, "\x1b[A\r\x1b[K%s\r\n", text)
			} else {
				f.term.printMsgLine(out, text, f.eng.InverseErrors())
			}
			continue
		}

		if f.eng.Scripted() {
			f.eng.SetScriptLine(first)
		}
		lines, held := f.exFeedInterruptible(sigCh, line)
		for _, o := range lines {
			f.term.printMsgLine(out, o.Text, o.Inverse)
		}
		if f.eng.ShouldQuit() {
			f.term.unread(pend)
			f.shutdown(f.eng.ExitMessage())
			return
		}
		for _, sig := range held {
			if f.handleSignal(sig) {
				return
			}
		}
	}
}

// exFeedInterruptible runs one ex command line with the interrupt key
// working: a SIGINT that arrives while it runs is passed to the engine
// (Engine.Interrupt), as nvi's handler sets G_INTERRUPTED for the command to
// see, so a slow look for recovery files (:e file) or a long :g stops. The
// loop that would read sigCh is blocked in the command, so a goroutine reads
// it meanwhile; other signals are held and returned, for the caller to handle
// in order once the command is done. ExFeed is not Input, which drops a ^C
// left when a command ends, so it is dropped here.
func (f *Frontend) exFeedInterruptible(sigCh <-chan os.Signal, line string) ([]engine.ExLine, []os.Signal) {
	done := make(chan struct{})
	var held []os.Signal
	fwd := make(chan struct{})
	take := func(sig os.Signal) {
		if engine.SignalInfoFor(sig).Action == engine.SigActInterrupt {
			// The terminal's ^C: a command sharing it has had it too.
			f.eng.InterruptSignal()
		} else {
			held = append(held, sig)
		}
	}
	go func() {
		defer restoreOnPanic()
		defer close(fwd)
		for {
			select {
			case <-done:
				// Whatever came while the command ran is taken too: an
				// interrupt is for the command, which has ended.
				for {
					select {
					case sig := <-sigCh:
						take(sig)
					default:
						return
					}
				}
			case sig := <-sigCh:
				take(sig)
			}
		}
	}()
	lines, err := f.eng.ExFeedResult(line)
	close(done)
	<-fwd
	f.eng.ClearInterrupt()
	// A script stops at the first command that fails (nvi ex.c, G_SCRIPTED).
	if err != nil && f.eng.Scripted() {
		f.eng.EndScript()
	}
	return lines, held
}

// exScroll runs the ex ^D command typed at the start of the ":" line. The
// terminal echoed no newline: when the command prints, its output replaces
// the prompt line, as on nvi's screen; an error goes on the line below the
// prompt.
func (f *Frontend) exScroll(out io.Writer) {
	lines, err := f.eng.ExScroll()
	if err != nil {
		fmt.Fprintln(out)
		f.term.printMsgLine(out, engine.MessageText(err.Error()), f.eng.InverseErrors())
		return
	}
	// nvi goes to a new line and back up over the prompt, which shows at the
	// foot of the screen when nothing is printed (scroll=0).
	fmt.Fprint(out, "\n\x1b[A\r\x1b[K")
	for _, o := range lines {
		fmt.Fprintln(out, o)
	}
}

// rawEventBuffer is the capacity of the channel tcell's ChannelEvents fills, so
// a burst of input (a paste) can queue without a goroutine handoff per key.
const rawEventBuffer = 1024

// forwardInterrupts relays polled tcell events from raw to the main loop's
// channel, but first records the user's ^C out of band via eng.Interrupt(). It
// runs on its own goroutine and, once anything is queued, never blocks solely on
// the outgoing channel: it keeps draining raw via select even while the main
// goroutine is stuck inside a long Engine.Input. That way a ^C is seen -- and
// the interrupt flag set -- immediately, even if typed-ahead events sit in front
// of it. Everything queued is handed over as one batch per send (never empty;
// the receiver owns the slice), so a paste costs one handoff per batch rather
// than one per key. It closes out when raw closes so the main loop still
// detects shutdown.
func (f *Frontend) forwardInterrupts(raw <-chan tc.Event, out chan<- []tc.Event) {
	defer restoreOnPanic()
	var queue []tc.Event
	note := func(ev tc.Event) {
		if isWakeUp(ev) {
			return // runVisual's wake-up, left over from an earlier loop
		}
		f.quote.note(ev)
		if isInterruptEvent(ev) {
			f.eng.Interrupt()
			// A typed ^C flushes the input the editor has not read yet,
			// as the tty does for nvi on SIGINT (D038): keys typed ahead
			// of it in the same burst are dropped. (A ^C in a paste
			// is text, and is not a KeyCtrlC: pasteFilter.)
			if k, ok := ev.(*tc.EventKey); ok && k.Key() == tc.KeyCtrlC {
				queue = append(queue[:0], lostPasteEnd(queue)...)
			}
		}
		queue = append(queue, ev)
	}
	for {
		if len(queue) == 0 {
			ev, ok := <-raw
			if !ok {
				close(out)
				return
			}
			note(ev)
		}
		// Take whatever else is already buffered before offering the batch.
	drain:
		for {
			select {
			case ev, ok := <-raw:
				if !ok {
					close(out) // shutdown: drop any tail, the main loop is exiting
					return
				}
				note(ev)
			default:
				break drain
			}
		}
		if len(queue) == 0 {
			// Only a wake-up came. An empty batch must not be sent: the
			// receiver takes it for the channel's close.
			continue
		}
		select {
		case out <- queue:
			queue = nil // the receiver owns the sent slice
		case ev, ok := <-raw:
			if !ok {
				close(out) // shutdown: drop any tail, the main loop is exiting
				return
			}
			note(ev)
		}
	}
}

// isInterruptEvent reports whether ev is the user's interrupt: a typed ^C (raw
// mode delivers it as KeyCtrlC, not a signal) or tcell's own interrupt event,
// but not runVisual's wake-up.
func isInterruptEvent(ev tc.Event) bool {
	switch ev := ev.(type) {
	case *tc.EventKey:
		return ev.Key() == tc.KeyCtrlC
	case *tc.EventInterrupt:
		return !isWakeUp(ev)
	}
	return false
}

// wakeUp is the data of the interrupt event runVisual posts to wake its
// event goroutine when it leaves the screen loop. nvi has no such event: it
// is not input, and is dropped wherever it is read.
type wakeUp struct{}

// isWakeUp reports whether ev is runVisual's wake-up event.
func isWakeUp(ev tc.Event) bool {
	ie, ok := ev.(*tc.EventInterrupt)
	if !ok {
		return false
	}
	_, ok = ie.Data().(wakeUp)
	return ok
}

func (f *Frontend) handleEvent(ev tc.Event) {
	switch ev := ev.(type) {
	case *tc.EventResize:
		f.scr.Sync()
		w, h := ev.Size()
		f.eng.Resize(textRows(h), w)
	case *tc.EventPaste:
		f.pasting = ev.Start()
		f.syncPaste()
	case *tc.EventKey:
		if f.cutLate && isCutMark(ev) {
			f.cutLate = false
			return
		}
		f.syncPaste()
		if r := ev.Rune(); f.pasting && ev.Key() == tc.KeyRune && pasteChar(r) != r {
			k := engine.KeyEvent{Rune: pasteChar(r)}
			if k.Rune == 0 {
				k = engine.KeyEvent{Rune: '@', Mods: engine.ModCtrl}
			}
			f.eng.Input(k)
			return
		}
		if seq := f.quote.quotedSeq(ev); seq != nil && f.eng.QuotingNext() {
			// The key came after a ^V: nvi's ^V quotes the <escape>
			// it starts with, and the rest is text (D516).
			for _, k := range quotedKeys(seq) {
				f.eng.Input(k)
			}
			return
		}
		f.inputKey(translateKey(ev))
	case *tc.EventInterrupt:
		if !isWakeUp(ev) {
			f.eng.Input(engine.InterruptEvent{})
		}
	}
}

// inputKey feeds a translated key event to the engine, splitting the Alt-merged
// event tcell synthesizes for a lone ESC that is immediately followed by another
// byte in the same read. tcell's input parser turns "ESC x" into Alt+x (and
// "ESC ^W" into Ctrl-Alt+w); see input.go inpStateEsc. vi has no Meta bindings,
// so nvi resolves such a buffered ESC -- one that does not begin a recognized
// key sequence -- to a plain Escape followed by the next key. Without this, an
// <Esc> arriving in the same read as trailing bytes (scripted or pasted input)
// would never exit insert mode and the trailing byte would be inserted as text.
func (f *Frontend) inputKey(ev engine.Event) {
	if k, ok := ev.(engine.KeyEvent); ok && k.Key == engine.KeyNone && k.Mods&engine.ModAlt != 0 {
		f.eng.Input(engine.KeyEvent{Key: engine.KeyEscape})
		rest := engine.KeyEvent{Rune: k.Rune, Mods: k.Mods &^ engine.ModAlt}
		// tcell's merge turned a control byte into letter+Ctrl (input.go
		// inpStateEsc: r += 0x60, ModCtrl). Deliver the remainder as the event
		// the byte would have produced on its own, matching translateKey's
		// aliases (Enter=^M, Tab=^I, Backspace=^H); otherwise "<esc><cr>" in
		// one read leaves a literal ^M on the colon line instead of entering it.
		if rest.Mods&engine.ModCtrl != 0 {
			switch rest.Rune {
			case 'm':
				rest = engine.KeyEvent{Key: engine.KeyEnter, Mods: rest.Mods &^ engine.ModCtrl}
			case 'i':
				rest = engine.KeyEvent{Rune: '\t', Mods: rest.Mods &^ engine.ModCtrl}
			case 'h':
				rest = engine.KeyEvent{Key: engine.KeyBackspace, Mods: rest.Mods &^ engine.ModCtrl}
			case '`', '|', '}', '~', 0x7f:
				// ^@ ^\ ^] ^^ ^_ : r += 0x60 names them by the wrong
				// letter, so <esc>^^ did not switch files.
				rest.Rune -= 0x20
			}
		}
		f.eng.Input(rest)
		return
	}
	f.eng.Input(ev)
}

// textRows is the number of buffer rows, reserving the bottom row for the
// status/message line.
func textRows(h int) int {
	if h <= 1 {
		return 1
	}
	return h - 1
}

// termSize returns the tty's size for a session running in ex line mode,
// where no tcell screen exists to ask; falls back to 80x24.
func termSize() (w, h int) {
	if w, h, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 0 && h > 0 {
		return w, h
	}
	return 80, 24
}

// Bell rings the terminal bell. In ex line mode (no screen) it writes BEL to
// the terminal directly.
func (f *Frontend) Bell() {
	if !f.inited || f.closed || f.suspended {
		io.WriteString(f.term.out(), "\a")
		return
	}
	f.scr.Beep()
}

// SetTitle does nothing: the terminal's title changes only with the windowname
// option, which paintNow follows (showTitle).
func (f *Frontend) SetTitle(string) {}

// Render paints the current View. During a burst, processEvents schedules
// repaints; urgent changes (mode, message, overlay) paint on the next loop pass.
func (f *Frontend) Render(v engine.View, cs engine.ChangeSet) {
	if cs.Sync {
		// Sticky until the next paint actually happens, so a ^L coalesced into a
		// burst still forces the Sync() when the burst's paint fires.
		f.forceSync = true
	}
	if f.inEventBurst {
		f.paintPending = true
		if renderUrgent(v, cs) {
			f.paintUrgent = true
		}
		return
	}
	f.ensurePainted()
}

// paintNow performs a full-screen repaint. It composes the whole screen into
// the frame buffer (blank, then every pane, overlay and status line) and present
// hands each cell to tcell once, so tcell's diff against what is on the
// terminal sends only the cells that changed; ChangeSet incremental composing
// is a later phase. With split screens it draws each pane in its own row/column
// band, every pane carrying its own status line (reverse video as a divider
// when split); the cursor goes in the active pane.
func (f *Frontend) paintNow(v engine.View) {
	if !f.inited || f.closed || f.suspended {
		return // ex line mode (screen never started or suspended) or shut down
	}
	f.showTitle(v.WindowTitle())
	w, h := f.scr.Size()
	f.beginFrame(w, h)

	if v.Mode() == engine.ModeExText {
		f.renderExMode(v, w, h)
		f.present()
		return
	}

	split := v.Split()
	// The screens' right and bottom edges: inside the terminal after
	// ":set columns=N" or "lines=N" (nvi then lays the screen out at that
	// size, and the rest of the terminal stays blank).
	layoutW, layoutH := 1, 1
	for _, sv := range v.Screens() {
		layoutW = max(layoutW, sv.Coff()+sv.Cols())
		layoutH = max(layoutH, sv.Roff()+sv.Rows()+1)
	}
	layoutW, layoutH = min(w, layoutW), min(h, layoutH)
	for _, sv := range v.Screens() {
		f.paintScreen(sv, split, layoutW)
	}

	// An ex-output overlay (e.g. :p, :set all) is drawn over the bottom of the
	// buffer: a "+=+=" divider, the output lines, and a continue prompt on the
	// last row -- the buffer stays visible above (nvi vs_msg).
	if out := v.PendingOutput(); out != nil {
		f.renderOutput(v, out, layoutW, layoutH)
	}
	f.wrapColonLine(v, w, h)
	f.present()
}

// wrapColonLine draws a colon line too long for the bottom row over several
// rows, scrolling the screen up to make room, as nvi does: the command line
// is a text line on the bottom row, and when the cursor goes past the last
// column the screen scrolls and the line goes on below. The rows stay while
// the line is typed, even when it gets shorter again. A line taller than the
// screen keeps scrolling, so its start goes off the top and the cursor stays
// on the screen (D467); when the line gets shorter and the cursor's row would
// be above the top, that row comes back as the top row.
func (f *Frontend) wrapColonLine(v engine.View, w, h int) {
	if v.Mode() != engine.ModeExColon || v.Split() || w < 1 || h < 2 {
		f.colonRows = 0
		return
	}
	msg, _ := v.Message()
	// Lay the line out first: a wide character that does not fit in the
	// last column goes on the next row, so the rows it needs and where the
	// cursor ends are not simply its width over w. The cursor is at the
	// end, or on the '^' of a pending ^V, which then needs no row of its
	// own (D487).
	cx, endY := engine.ColonLayout(engine.ColonCursorText(v, msg), w, nil)
	if need := endY + 1; need > f.colonRows {
		f.colonRows = need
	}
	if f.colonRows > h+endY {
		f.colonRows = h + endY
	}
	k := f.colonRows - 1
	if k <= 0 {
		return
	}
	// Scroll the screen up k rows: the line's first row goes on row top,
	// above the screen when the line is taller than it.
	sc := min(k, h-1)
	copy(f.frame, f.frame[sc*w:])
	for i := (h - 1 - sc) * w; i < h*w; i++ {
		f.frame[i] = blankFrameCell
	}
	top := h - 1 - k
	engine.ColonLayout(msg, w, func(x, y int, r rune, cw int) {
		if cw == 0 {
			f.addComb(x, top+y, r)
			return
		}
		f.setCell(x, top+y, r, engine.StyleNormal)
		if cw == 2 {
			f.setContinuation(x+1, top+y)
		}
	})
	cy := top + endY
	if cy > h-1 {
		cy = h - 1
	}
	if !v.SearchIncrCursor() {
		f.scr.ShowCursor(cx, cy)
	}
}

// present copies the composed frame into tcell's back buffer and flushes it to
// the terminal. Normally Show() emits only the cells that changed; after ^L/^R
// (forceSync) Sync() redraws every cell from scratch, discarding tcell's model
// of the on-screen contents so output another program wrote to the tty is
// overwritten.
func (f *Frontend) present() {
	f.flushFrame()
	if f.forceSync {
		f.scr.Sync()
	} else {
		f.scr.Show()
	}
}

// paintScreen draws one screen (split pane): its text band [roff, roff+rows),
// its status/colon/message line at roff+rows, and the cursor when it is the
// active pane. split selects the reverse-video status divider. termW is the
// right edge of the screen layout; a pane ending before it gets a divider.
func (f *Frontend) paintScreen(sv engine.ScreenView, split bool, termW int) {
	roff := sv.Roff()
	coff := sv.Coff()
	rows := sv.Rows()
	cols := sv.Cols()
	statusRow := roff + rows

	gutter := engine.GutterWidth(sv.LineCount(), sv.Number())
	textW := cols - gutter
	if textW < 1 {
		textW = 1
	}
	vp := sv.Viewport()
	top := vp.Top
	mapRows := vp.MapRows
	if mapRows <= 0 || mapRows > rows {
		mapRows = rows
	}

	// Draw logical lines from `top` into the active map (nvi t_rows); rows below
	// the map stay blank until j expands the map. The first vp.TopSub rows of
	// the top line are above the screen (nvi HMAP->soff).
	row := 0
	lno := top
	skip := vp.TopSub
	for vp.LeftRight && row < mapRows && lno <= sv.LineCount() {
		// leftright: one row per line, shifted vp.LeftCol columns; a
		// shifted row has no line number (engine.LeftRightLayout).
		x0, w := coff, cols
		if engine.LeftRightGutter(vp.LeftCol) {
			if gutter > 0 {
				f.drawGutter(lno, coff, roff+row, gutter)
			}
			x0, w = coff+gutter, textW
		}
		for _, g := range engine.LeftRightLayout(sv.Line(lno), vp.LeftCol, vp.Tabstop, w, true) {
			for k, c := range g.Cells {
				x := x0 + g.X + k
				if c.Rune == 0 {
					f.setContinuation(x, roff+row)
					continue
				}
				f.setCell(x, roff+row, c.Rune, c.Style)
				for _, r := range c.Comb {
					f.addComb(x, roff+row, r)
				}
			}
		}
		row++
		lno++
	}
	for row < mapRows && lno <= sv.LineCount() {
		cells, base := engine.VisibleCells(sv.Line(lno), skip, mapRows-row, textW, cols)
		// Emit at least one row even for an empty line. The gutter occupies
		// the first row only; continuation rows start at column 0 and span
		// the full width (nvi vs_line: the number is drawn once per line).
		i, first := 0, true
		for (i < base+len(cells) || first) && row < mapRows {
			w, x := textW, coff+gutter
			if !first {
				w, x = cols, coff
			}
			if skip > 0 {
				skip--
				i += w
				first = false
				continue
			}
			if gutter > 0 && first {
				f.drawGutter(lno, coff, roff+row, gutter)
			}
			for j := i; j < i+w && j < base+len(cells); j++ {
				c := &cells[j-base]
				// Continuation cells (Rune == 0) belong to a preceding wide
				// glyph; tcell draws the wide rune spanning both columns.
				// Mark them so flushFrame leaves the glyph intact.
				if c.Rune == 0 {
					f.setContinuation(x, roff+row)
				} else {
					f.setCell(x, roff+row, c.Rune, c.Style)
					for _, r := range c.Comb {
						f.addComb(x, roff+row, r)
					}
				}
				x++
			}
			i += w
			row++
			first = false
		}
		lno++
	}
	// Tildes for map rows past the end of the buffer (none on a shifted
	// leftright screen: nvi vs_line draws them only when no column is
	// skipped).
	for ; row < mapRows; row++ {
		if !vp.LeftRight || vp.LeftCol == 0 {
			f.setCell(coff, roff+row, '~', engine.StyleNormal)
		}
	}
	// Blank filler below a reduced z[count] map.
	for ; row < rows; row++ {
		for x := 0; x < cols; x++ {
			f.setCell(coff+x, roff+row, ' ', engine.StyleNormal)
		}
	}

	f.drawStatus(sv, coff, statusRow, cols, split)

	// Vertical-split divider: a '|' in the sacrificed column to the right of this
	// pane, on the text rows only (nvi vs_vsplit). A full-width screen ends at the
	// terminal edge and gets none.
	if coff+cols < termW {
		for r := roff; r < statusRow; r++ {
			f.setCell(coff+cols, r, '|', engine.StyleNormal)
		}
	}

	if sv.Active() {
		f.placeCursor(sv, coff, roff, statusRow, gutter, cols, mapRows)
	}
}

// renderExMode draws the ex-mode scrolling transcript with the current prompt
// on the bottom line. A prompt wider than the screen occupies the last rows
// it needs, and the transcript window shrinks by that many. A one-row prompt
// stays on the last row, as before.
func (f *Frontend) renderExMode(v engine.View, w, h int) {
	prompt, _ := v.Message() // ":" + current input
	transcript := v.ExTranscript()
	if h < 1 {
		return
	}
	_, py := engine.WalkDisplayString(prompt, w, nil)
	promptRows := py + 1
	if promptRows < 1 {
		promptRows = 1
	}
	show := promptRows
	if show > h {
		show = h
	}
	avail := h - show
	start := 0
	if len(transcript) > avail {
		start = len(transcript) - avail
	}
	row := 0
	for _, line := range transcript[start:] {
		if row >= avail {
			break
		}
		f.drawText(line, row, w)
		row++
	}
	top := h - show
	skip := promptRows - show
	cx, cy := engine.WalkDisplayString(prompt, w, func(x, y int, r rune, cw int) {
		if y < skip {
			return
		}
		if cw == 0 {
			f.addComb(x, top+y-skip, r)
			return
		}
		f.setCell(x, top+y-skip, r, engine.StyleNormal)
		if cw == 2 {
			f.setContinuation(x+1, top+y-skip)
		}
	})
	if cur := engine.ColonCursorText(v, prompt); cur != prompt {
		// On the '^' of a pending ^V, as a tty shows it.
		cx, cy = engine.WalkDisplayString(cur, w, nil)
	}
	cy = top + cy - skip
	if cy > h-1 {
		cy = h - 1
	}
	if cy < 0 {
		cy = 0
	}
	f.scr.ShowCursor(cx, cy)
}

// divideStr is nvi's ex-output divider (vs_divider DIVIDESTR), truncated to the
// screen width.
const divideStr = "+=+=+=+=+=+=+=+"

// renderOutput overlays one page of command output on the current screen (the
// whole terminal unless it is split; see engine.OutputBox): a divider line in
// inverse video (only where the output begins), the lines, and a continue
// prompt on the screen's bottom row (nvi vs_msg / vs_divider). The buffer
// drawn above stays visible; the block is anchored to the bottom. Error
// messages are in inverse video, and so is the bottom row of a split screen
// (nvi cl_addstr).
//
// The ex input screen of an a/i/c typed from vi (PendingOutputInput) has the
// text line being typed on the last row, with the cursor at its end.
func (f *Frontend) renderOutput(v engine.View, lines []string, w, h int) {
	prompt, first, input := v.PendingOutputPrompt(), v.PendingOutputFirst(), v.PendingOutputInput()
	inv := v.PendingOutputInverse()
	x0, top0, bw, last, split := engine.OutputBox(v, w, h)
	// The block ends above the bottom row, which holds the continue prompt,
	// or the colon line when prompt == "".
	bottom := last - 1
	n := len(lines)
	sep := 0
	if first {
		sep = 1
	}
	top := bottom - (n + sep) + 1
	if top < top0 {
		top = top0
	}
	// Clear the block rows, then draw divider / lines / prompt.
	for r := top; r <= bottom; r++ {
		for x := 0; x < bw; x++ {
			f.setCell(x0+x, r, ' ', engine.StyleNormal)
		}
	}
	inverse := engine.StyleReverse
	row := top
	if first && row <= bottom {
		f.drawTextAt(divideStr, x0, row, bw, inverse)
		row++
	}
	skip := n - (bottom - row + 1)
	if skip < 0 {
		skip = 0
	}
	for i := skip; i < n && row <= bottom; i++ {
		var spans []engine.Span
		if i < len(inv) {
			spans = inv[i]
		}
		f.drawSpansAt(lines[i], x0, row, bw, spans)
		row++
	}
	if !input && prompt == "" {
		return // the colon line and its cursor are drawn as usual
	}
	for x := 0; x < bw; x++ {
		f.setCell(x0+x, last, ' ', engine.StyleNormal)
	}
	st := engine.StyleNormal
	if split && !input {
		st = inverse
	}
	f.drawTextAt(prompt, x0, last, bw, st)
	// The cursor waits just after the prompt (nvi vs_wait), or at the end
	// of the text line being typed (on the '^' of a pending ^V).
	cur := prompt
	if input {
		cur = engine.ColonCursorText(v, prompt)
	}
	x := engine.DisplayStringColumns(cur, 8)
	if !input && x > bw-1 {
		x = bw - 1
	}
	f.scr.ShowCursor(x0+x, last)
}

// drawSpansAt draws s on row from column x0, at most w columns, the runes in
// spans in inverse video (an error message, nvi vs_output SA_INVERSE).
func (f *Frontend) drawSpansAt(s string, x0, row, w int, spans []engine.Span) {
	f.drawRow(s, x0, row, w, func(i int) engine.Style {
		if engine.InSpans(spans, i) {
			return engine.StyleReverse
		}
		return engine.StyleNormal
	})
}

// drawTextAt draws s on row from column x0, at most w columns, in style st.
func (f *Frontend) drawTextAt(s string, x0, row, w int, st engine.Style) {
	f.drawRow(s, x0, row, w, func(int) engine.Style { return st })
}

func (f *Frontend) drawText(s string, row, w int) {
	f.drawTextAt(s, 0, row, w, engine.StyleNormal)
}

// drawRow draws s, text in display form (the colon line, a message, ex
// output), on row from column x0 in at most w columns, rune i in style
// style(i), and returns the column after the last rune drawn. A wide
// character takes two columns, the second marked as its continuation, as
// in the text rows; one that would cross the right edge is not drawn.
func (f *Frontend) drawRow(s string, x0, row, w int, style func(i int) engine.Style) int {
	x, i := 0, 0
	base := -1
	for _, r := range s {
		cw := engine.GlyphWidth(r)
		if cw == 0 {
			// A combining mark draws on the preceding glyph.
			if base >= 0 {
				f.addComb(x0+base, row, r)
			}
			i++
			continue
		}
		if x+cw > w {
			break
		}
		f.setCell(x0+x, row, r, style(i))
		if cw == 2 {
			f.setContinuation(x0+x+1, row)
		}
		base = x
		x += cw
		i++
	}
	return x
}

// gutterWidth returns the width of the line-number gutter (0 when :set number
// is off), shared with the engine's wrap math.
func gutterWidth(v engine.View) int {
	return engine.GutterWidth(v.LineCount(), v.Number())
}

func (f *Frontend) drawGutter(lno int64, coff, row, gutter int) {
	label := strconv.FormatInt(lno, 10)
	pad := gutter - 1 - len(label)
	x := coff
	for i := 0; i < pad; i++ {
		f.setCell(x, row, ' ', engine.StyleNormal)
		x++
	}
	for _, r := range label {
		f.setCell(x, row, r, engine.StyleNormal)
		x++
	}
	f.setCell(x, row, ' ', engine.StyleNormal)
}

// drawStatus draws a screen's status/colon/message line at (coff, row), cols
// wide. In a split the line is the inter-screen divider: its text is drawn in
// reverse video (standout) while the trailing pad stays normal, matching nvi's
// vs_modeline (standout text + clrtoeol). The blank divider column between
// vertically split screens is left untouched. An error message is in reverse
// video too, and the rest of the row normal (nvi vs_output).
func (f *Frontend) drawStatus(sv engine.ScreenView, coff, row, cols int, split bool) {
	msg, _ := sv.Message()
	inv := sv.MessageInverse()
	end := f.drawRow(msg, coff, row, cols, func(i int) engine.Style {
		if split || engine.InSpans(inv, i) {
			return engine.StyleReverse
		}
		return engine.StyleNormal
	})
	for x := end; x < cols; x++ {
		f.setCell(coff+x, row, ' ', engine.StyleNormal)
	}
}

func (f *Frontend) placeCursor(sv engine.ScreenView, coff, roff, statusRow, gutter, cols, mapRows int) {
	if sv.Mode() == engine.ModeExColon && !sv.SearchIncrCursor() {
		msg, _ := sv.Message()
		// The end of the colon line, or on the '^' of a pending ^V.
		f.scr.ShowCursor(coff+engine.DisplayStringColumns(engine.ColonCursorText(sv, msg), 8), statusRow)
		return
	}
	cur := sv.Cursor()
	if mp, ok := sv.MatchHighlight(); ok {
		cur = mp // showmatch: flash the cursor at the matching bracket
	}
	vp := sv.Viewport()
	top := vp.Top
	if cur.Line < top {
		f.scr.HideCursor()
		return
	}

	if vp.LeftRight {
		y := int(cur.Line - top)
		if y >= mapRows {
			f.scr.HideCursor()
			return
		}
		x0, w := coff, cols
		if engine.LeftRightGutter(vp.LeftCol) {
			x0, w = coff+gutter, max(cols-gutter, 1)
		}
		gl := engine.LeftRightLayout(sv.Line(cur.Line), vp.LeftCol, vp.Tabstop, w, true)
		insert := sv.Mode() == engine.ModeInsert || sv.Mode() == engine.ModeReplace
		x := min(engine.LeftRightCursorX(gl, cur.Col, insert), w-1)
		f.scr.ShowCursor(x0+x, roff+y)
		return
	}

	// Screen row within the pane: sum the wrapped row counts of lines
	// [top, cur.Line) then add the cursor's wrapped row within its own line,
	// less the rows of the top line above the screen.
	y := -vp.TopSub
	for ln := top; ln < cur.Line; ln++ {
		y += wrapRowsOf(sv.Line(ln), cols, gutter)
	}
	dx := engine.CursorDisplayColumn(sv.Line(cur.Line), cur.Col, sv.Mode())
	sub, sx := engine.WrapCellPos(dx, cols, gutter)
	y += sub
	x := coff + sx

	if y < 0 || y >= mapRows {
		f.scr.HideCursor()
		return
	}
	f.scr.ShowCursor(x, roff+y)
}

// wrapRowsOf returns how many screen rows a display line occupies at screen
// width cols with a number gutter of g columns (drawn on the first row only).
func wrapRowsOf(dl engine.DisplayLine, cols, g int) int {
	return engine.WrapRowCount(engine.DisplayLineWidth(dl), cols, g)
}

func styleFor(s engine.Style) tc.Style {
	st := tc.StyleDefault
	if s&engine.StyleReverse != 0 {
		st = st.Reverse(true)
	}
	if s&engine.StyleBold != 0 {
		st = st.Bold(true)
	}
	if s&engine.StyleUnderline != 0 {
		st = st.Underline(true)
	}
	return st
}
