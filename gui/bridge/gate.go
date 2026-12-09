package main

import (
	"sync"
	"sync/atomic"
)

// The command gate (D441). An engine is single-threaded: nothing may call
// into it while it runs a command. GoVi.app could, though:
//
//   - macOS runs a long command on the window's serial queue and pumps the
//     main run loop meanwhile so a ^C can be delivered. Timers, notifications
//     and main-queue blocks fire in that pump: the tooltip timer called
//     GoviTooltipAt -> WithView while :g changed the buffer (a data race).
//   - iOS runs commands on the main thread, and the engine's interrupt poll
//     pumps the run loop inside them. A tab's close button called GoviClose
//     from inside a running :g, closing the file under it (the buffer read
//     back empty), and "Save and Close" could write a half-done buffer.
//
// The hosts now hold such actions back until the command is done (the
// views' afterCommand), which is what the user wants: a close asked for
// mid-command prompts and closes once the command ends. The gate is the
// safety net under that, for every export present and future: every export
// that touches the engine passes it.
//
//   - Commands (input, edits, saves, scrolling, resizing, ...) enter with
//     beginCommand. They wait for a query that another thread is running to
//     finish (macOS: the main thread composing as the queue starts the next
//     input), but are refused while a command holds the engine: such a call
//     comes from inside the command (the iOS poll) or alongside it (a macOS
//     timer), and running it would corrupt the engine. A refused command is
//     dropped, except that a GoviResize or GoviSetMode (the newest one) is
//     applied when the command ends, and a GoviClose closes the engine then.
//   - Queries (layout, hit-testing, tooltips, the state the title bar shows)
//     enter with beginQuery, which never waits. While the engine is busy a
//     query gives the answer it gave last (title, colors, modes, counts) or
//     its empty answer. GoviModified says "modified": the command may be
//     changing the buffer, and a host that closes an unmodified buffer
//     without asking must not take this one for unmodified.
//   - The bridge's own state -- the composed grid, the selection the host
//     sets, the remembered answers -- is guarded by instance.mu and stays
//     readable during a command, so a window repainted mid-command repaints
//     the last grid.
//   - GoviInterrupt and GoviBusyMessage touch only atomics and stay outside
//     the gate: they are how the host talks to a running command.

// gate is one engine's command gate.
type gate struct {
	mu      sync.Mutex
	cond    sync.Cond // signalled when the gate is released (L is &mu)
	held    bool      // an export is in the engine
	cmd     bool      // ...and it is a command
	closing bool      // GoviClose came while held: close when released
	closed  bool

	// Settings that arrived during a command, applied when it ends.
	resize *[2]int // GoviResize: text rows, cols
	mode   string  // GoviSetMode: mode name ("" none)
}

// refusedCalls counts the calls the gate has turned away (tests check that a
// test really overlapped a command).
var refusedCalls atomic.Int64

// closeHook, when set (tests), runs just before an engine is closed.
var closeHook func(*instance)

// beginQuery enters the engine for a read. It never waits: it reports false
// when the engine is busy or closed, and the caller gives its busy answer.
// A true return must be paired with end.
func (in *instance) beginQuery() bool {
	g := &in.gate
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.held || g.closing || g.closed {
		refusedCalls.Add(1)
		return false
	}
	g.held = true
	return true
}

// beginCommand enters the engine for a change. It waits for a query running
// on another thread, and reports false when the engine is closed or a
// command holds it; in that last case onBusy (if any) runs under the gate's
// lock, so what it records is seen by the command's end. A true return must
// be paired with end.
func (in *instance) beginCommand(onBusy func(*gate)) bool {
	g := &in.gate
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cond.L == nil {
		g.cond.L = &g.mu
	}
	for {
		if g.closing || g.closed {
			refusedCalls.Add(1)
			return false
		}
		// A call made from inside this engine's interrupt poll is
		// re-entrant whatever holds the gate: waiting would never end.
		if g.held && (g.cmd || in.fe.polls.Load() > 0) {
			refusedCalls.Add(1)
			if onBusy != nil {
				onBusy(g)
			}
			return false
		}
		if !g.held {
			break
		}
		g.cond.Wait()
	}
	g.held, g.cmd = true, true
	return true
}

// end leaves the engine: it applies the settings that arrived during a
// command, then closes the engine if GoviClose came meanwhile.
func (in *instance) end() {
	g := &in.gate
	for {
		g.mu.Lock()
		if g.closing {
			g.closing, g.closed = false, true
			g.held, g.cmd = false, false
			g.resize, g.mode = nil, ""
			if g.cond.L != nil {
				g.cond.Broadcast()
			}
			g.mu.Unlock()
			in.closeEngine()
			return
		}
		rs, md := g.resize, g.mode
		g.resize, g.mode = nil, ""
		if rs == nil && md == "" {
			g.held, g.cmd = false, false
			if g.cond.L != nil {
				g.cond.Broadcast()
			}
			g.mu.Unlock()
			return
		}
		g.mu.Unlock()
		// Still held: nothing else enters while these run.
		if rs != nil {
			in.eng.Resize(rs[0], rs[1])
		}
		if md != "" {
			_ = in.eng.SetStrOption("mode", md)
		}
	}
}

// close closes the engine now, or -- when an export is in it -- when that
// export ends.
func (in *instance) close() {
	g := &in.gate
	g.mu.Lock()
	if g.closing || g.closed {
		g.mu.Unlock()
		return
	}
	if g.held {
		g.closing = true
		g.mu.Unlock()
		return
	}
	g.closed = true
	g.mu.Unlock()
	in.closeEngine()
}

func (in *instance) closeEngine() {
	if closeHook != nil {
		closeHook(in)
	}
	in.eng.Close()
}

// command runs f in the engine as a command; false if it was refused.
func (in *instance) command(f func()) bool {
	if !in.beginCommand(nil) {
		return false
	}
	defer in.end()
	f()
	return true
}

// query runs get in the engine as a query, or answers busy when it is not
// free.
func query[T any](in *instance, busy T, get func() T) T {
	if !in.beginQuery() {
		return busy
	}
	defer in.end()
	return get()
}

// remembered is query for the state the host shows (title, colors, modes,
// counts): while the engine is busy it gives the answer it gave last (def
// before the first).
func remembered[T any](in *instance, key string, def T, get func() T) T {
	if !in.beginQuery() {
		in.mu.Lock()
		defer in.mu.Unlock()
		if v, ok := in.last[key].(T); ok {
			return v
		}
		return def
	}
	defer in.end()
	v := get()
	in.mu.Lock()
	if in.last == nil {
		in.last = map[string]any{}
	}
	in.last[key] = v
	in.mu.Unlock()
	return v
}
