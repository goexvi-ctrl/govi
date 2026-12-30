package engine

import (
	"errors"
	"fmt"
	"runtime/debug"
)

// Waiting for a key in the middle of a command (D552). nvi's vs_output stops
// a command at "Press any key to continue [q to quit]: " as soon as its
// output fills the screen (vi/vs_msg.c vs_scroll, vs_wait), and the command
// goes on when a key is typed; q or an interrupt sets G_INTERRUPTED, which
// ends the command where it stands: ":g/x/s/a/b/p" has then changed only the
// lines it printed.
//
// The engine gets its keys one Input call at a time, so a command that must
// wait cannot read the next one itself. Input runs the event on a goroutine
// of its own (inputRun) when the event may run an ex command. At a full
// screen the goroutine parks, and Input draws the page and returns; the next
// key wakes it, and that Input returns when the goroutine parks again or is
// done. Only one side ever runs: the other is blocked on a channel, so the
// engine stays single-threaded.
//
// Only a command run from vi waits like this. One run in ex, by a startup
// file or by the host (RunEx) prints straight through, as before.

// inputRun is one Input event being worked on by a goroutine of its own.
type inputRun struct {
	out  chan runNote  // from the goroutine to the Input call that waits
	wake chan pageWake // the way back
	// parked is set while the goroutine waits for a key at a prompt, with no
	// Input call in progress.
	parked bool
	// ending makes every further prompt answer itself with q: the command is
	// being ended by something other than a key (endPaused).
	ending bool
}

// pageWake is what a parked goroutine is woken with: the key, or q for an
// interrupt or a command being ended.
type pageWake struct {
	key  rune
	quit bool
}

// runNote is what the goroutine tells the waiting Input call.
type runNote struct {
	kind  runNoteKind
	panic any // runDone: what the goroutine panicked with, and where
	stack []byte
}

type runNoteKind uint8

const (
	runDone runNoteKind = iota // the event is finished
	runPark                    // a prompt is up: draw it and return
	runPoll                    // call the host's PollInterrupt, on its thread
)

// pagePlayer follows a colon command's output as it is made. The output is
// still collected in screen.pendingOutput; area is a copy of the message
// area with what has been collected written in it, and shows when a screen
// is full. Until then nothing changes on the screen, so a command with less
// than a screenful is resolved in one go (exResolve).
type pagePlayer struct {
	start *screen  // the screen the command line was typed in
	s     *screen  // the screen area stands for
	area  *msgArea // nil until there is output
	n0, n int      // how much of start's and s's output area has
	nm    int      // how many of the queued messages area has (placeMsgs)
	quit  bool     // a prompt was answered with q, or an interrupt
	// discarded: the quit threw commands away, which rings the bell.
	discarded bool
}

// Input feeds one event to the engine and repaints as needed. When a colon
// command fills the screen it returns with the command waiting at a prompt,
// and the next key goes there.
func (e *Engine) Input(ev Event) {
	r := e.run
	switch {
	case r != nil && !r.parked:
		// The event being worked on feeds another (setPaste).
		e.input(ev)
	case r != nil:
		e.inputPaused(ev)
	case e.mayRunColon(ev):
		r = &inputRun{out: make(chan runNote), wake: make(chan pageWake)}
		e.run = r
		go e.runInput(r, ev)
		e.awaitRun(r)
	default:
		e.input(ev)
	}
}

// mayRunColon reports whether ev may run an ex command that prints: anything
// but a key typed in text input with no maps, which is the one event whose
// cost matters. An event wrongly left out still works; its command only does
// not wait.
func (e *Engine) mayRunColon(ev Event) bool {
	switch ev.(type) {
	case KeyEvent:
		s := e.scr
		return s.mode != ModeInsert && s.mode != ModeReplace ||
			len(e.mapPending) > 0 || len(e.activeMapTable()) > 0
	case StringEvent, TimeoutEvent, InterruptEvent:
		return true
	}
	return false
}

// runInput is the goroutine of an inputRun.
func (e *Engine) runInput(r *inputRun, ev Event) {
	note := runNote{kind: runDone}
	defer func() {
		if v := recover(); v != nil {
			note.panic, note.stack = v, debug.Stack()
		}
		r.out <- note
	}()
	e.input(ev)
}

// awaitRun waits until the goroutine of r is done or parks at a prompt, and
// does for it what must happen on the thread the host called from.
func (e *Engine) awaitRun(r *inputRun) {
	for {
		switch note := <-r.out; note.kind {
		case runDone:
			e.run = nil
			if note.panic != nil {
				// The host's own handling of a panic (the terminal put
				// back, the recovery files kept) is on this goroutine.
				panic(fmt.Sprintf("%v\n\n%s", note.panic, note.stack))
			}
			return
		case runPark:
			r.parked = true
			e.fe.Render(e.curView(), ChangeSet{Full: true})
			return
		case runPoll:
			e.poller.PollInterrupt()
			r.wake <- pageWake{}
		}
	}
}

// pollHost calls the host's PollInterrupt. A single-threaded host pumps its
// run loop in it, so the call goes to the goroutine the host is waiting on.
func (e *Engine) pollHost() {
	if r := e.run; r != nil && !r.parked {
		r.out <- runNote{kind: runPoll}
		<-r.wake
		return
	}
	e.poller.PollInterrupt()
}

// Paused reports whether a command waits at a prompt with more to do.
func (e *Engine) Paused() bool { return e.run != nil && e.run.parked }

// inputPaused gives an event to the command that waits at a prompt.
func (e *Engine) inputPaused(ev Event) {
	switch v := ev.(type) {
	case PasteEvent:
		// The keys of the paste answer the prompt and go on from there.
		e.pasteCR, e.paste = false, pasteOff
		if v.Start {
			e.paste = pasteKeys
		}
		return
	case ResizeEvent:
		e.Resize(v.Rows, v.Cols)
		return
	}
	r, ok := overlayKey(ev)
	if !ok {
		return // a timeout: nothing is timed at a prompt
	}
	if k, isKey := ev.(KeyEvent); isKey && colonInterrupt(k) {
		r = 0x03
	}
	e.wakeRun(pageWake{key: r, quit: r == 'q' || r == 0x03})
}

// wakeRun wakes the parked goroutine.
func (e *Engine) wakeRun(w pageWake) {
	r := e.run
	r.parked = false
	r.wake <- w
	e.awaitRun(r)
}

// endPaused ends a command that waits at a prompt, as q does. The host's
// other ways into the engine (a menu's Save, a paste, a closing window)
// begin with it: they must not find a command half done.
func (e *Engine) endPaused() {
	if !e.Paused() {
		return
	}
	e.run.ending = true
	e.wakeRun(pageWake{quit: true})
}

// startPages begins following the output of a command line typed in start,
// and returns what ends it. Nothing is followed unless the event has a
// goroutine that can wait.
func (e *Engine) startPages(start *screen) (end func()) {
	outer := e.pages
	e.pages = nil
	if e.run != nil {
		e.pages = &pagePlayer{start: start}
	}
	return func() { e.pages = outer }
}

// pageQuit reports whether q or an interrupt at a prompt has ended the
// command line in progress.
func (e *Engine) pageQuit() bool { return e.pages != nil && e.pages.quit }

// pageOutput is called when a command has added to screen.pendingOutput: it
// waits for a key each time the output fills the screen, and drops the rest
// after q.
func (e *Engine) pageOutput() {
	p, s := e.pages, e.scr
	if p == nil || e.termOut || e.readHeld || len(s.openMsgs) > 0 {
		return
	}
	if p.quit {
		p.start.pendingOutput, s.pendingOutput = nil, nil
		return
	}
	if p.area == nil || p.s != s {
		if s.marea == nil && p.start.marea == nil && len(p.start.pendingOutput)+len(s.pendingOutput) < 2 {
			return // one line stays on the status row
		}
		p.reset(e)
	}
	// What the command printed before it switched screens comes first.
	if s != p.start && !e.pageLines(p.start, &p.n0) {
		return
	}
	e.pageLines(s, &p.n)
}

// reset starts the copy of the message area again from what is on the screen.
func (p *pagePlayer) reset(e *Engine) {
	s := e.scr
	if s != p.start && p.start.marea != nil {
		s.marea, p.start.marea = p.start.marea, nil
	}
	p.s, p.n0, p.n, p.nm = s, 0, 0, 0
	if s.marea != nil {
		p.area = s.marea.clone()
		return
	}
	p.area = e.newScreenArea(s)
}

// pageLines writes from's output from the *n'th line on, waiting at each full
// screen. It returns false when the command was ended there.
func (e *Engine) pageLines(from *screen, n *int) bool {
	p := e.pages
	for *n < len(from.pendingOutput) {
		if q := e.msgQueue; p.nm < len(q) && q[p.nm].at == from && q[p.nm].after <= *n {
			p.area.show(q[p.nm]) // made before the line
			p.nm++
		} else {
			p.area.output(MsgNone, from.pendingOutput[*n]+"\n")
			*n++
		}
		if !p.area.waiting() {
			continue
		}
		// The page goes on the screen; the lines on it are no longer
		// pending.
		s := e.scr
		a := p.area
		s.marea = a
		from.pendingOutput = append([]string(nil), from.pendingOutput[*n:]...)
		e.msgQueue = append([]queuedMsg(nil), e.msgQueue[p.nm:]...)
		for i := range e.msgQueue {
			if m := &e.msgQueue[i]; m.at == from {
				m.after = max(m.after-*n, 0)
			}
		}
		*n, p.nm = 0, 0
		for a.waiting() {
			quit := e.waitPage()
			a.cur++
			if quit {
				p.quit = true
				p.area = nil
				p.start.pendingOutput, s.pendingOutput = nil, nil
				e.dismissArea(s)
				return false
			}
		}
		// The host may have been resized meanwhile.
		if rows, cols := e.screenAreaSize(s); rows != a.rows || cols != a.cols {
			a = a.resized(rows, cols)
			s.marea = a
		}
		p.area = a.clone()
	}
	return true
}

// waitPage waits for the key that answers a "[q to quit]" prompt and reports
// whether it ends the command (nvi vs_wait). As there, a key already queued
// -- the rest of a map, an @ buffer or a paste -- answers before the
// terminal does. The interrupt stays set for the command to see.
func (e *Engine) waitPage() (quit bool) {
	w := e.waitKey()
	if w.quit {
		e.interrupted.Store(true)
	}
	return w.quit
}

// waitKey waits for the key that answers a prompt.
func (e *Engine) waitKey() pageWake {
	r := e.run
	var w pageWake
	if r.ending || e.interrupted.Load() || e.terminating.Load() {
		w.quit = true
	} else if k, ok := e.takeQueuedKey(); ok {
		w.quit = k == 'q' || k == 0x03
		if !e.keysWaiting() {
			e.mappedNext = false
		}
	} else {
		r.out <- runNote{kind: runPark}
		w = <-r.wake
		// An interrupt the host noted on its own answers as its key does.
		w.quit = w.quit || e.interrupted.Load()
	}
	return w
}

// waitQuit waits, when a command line that ends the editor has printed more
// than one line, for the key that ends "Press any key to continue": nvi
// resolves the output before it looks at SC_EXIT (vi/v_ex.c v_ex, D466).
// The editor is not leaving for the host until then (ShouldQuit).
func (e *Engine) waitQuit() {
	s := e.scr
	for a := s.marea; a != nil && a.waiting(); a.cur++ {
		w := e.waitKey()
		if w.quit && (a.pages[a.cur].wtype == swQuit || w.key != 'q') {
			break
		}
	}
	s.marea = nil
}

// pageQuitErr is the error a command that ran to its end returns after q at
// a prompt: nvi's ex_cmd takes an interrupt for a failure of the command
// (ex/ex.c, "Interrupts behave like errors, for now").
func (e *Engine) pageQuitErr(err error) error {
	if e.pageQuit() && !errors.Is(err, errInterrupted) {
		return errInterrupted
	}
	return err
}
