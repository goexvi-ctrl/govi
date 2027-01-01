package tcell

import (
	"time"

	tc "github.com/gdamore/tcell/v2"

	"govi/engine"
)

// minRenderPeriod returns the refresh option: the minimum interval between
// paints during a burst. During fast input (paste or autorepeat)
// processEvents coalesces repaints on the main goroutine; semantic handling
// stays per-key. refresh=0 repaints after every event.
func (f *Frontend) minRenderPeriod() time.Duration {
	if f.eng == nil {
		return engine.DefaultRefresh()
	}
	return f.eng.RefreshInterval()
}

func renderUrgent(v engine.View, cs engine.ChangeSet) bool {
	if cs.Full || cs.Sync || cs.ModeChanged || cs.MessageChanged {
		return true
	}
	if v.PendingOutput() != nil {
		return true
	}
	return false
}

func (f *Frontend) paintDue(period time.Duration) bool {
	if period <= 0 {
		return true
	}
	return time.Since(f.lastPaintAt) >= period
}

func (f *Frontend) paintWait(period time.Duration) time.Duration {
	if period <= 0 {
		return 0
	}
	wait := period - time.Since(f.lastPaintAt)
	if wait < 0 {
		return 0
	}
	return wait
}

func (f *Frontend) markPainted() {
	f.lastPaintAt = time.Now()
	f.paintPending = false
	f.paintUrgent = false
	f.forceSync = false
}

func (f *Frontend) ensurePainted() {
	f.eng.WithView(func(v engine.View) {
		f.paintNow(v)
	})
	f.markPainted()
}

// processEvents handles a burst of input. first is a batch of events taken
// from events; further batches already queued, or arriving while a paint is
// pending, are handled in the same burst. Repaints are driven here (not from
// background timers) so tcell stays on one goroutine. closed is true when the
// events channel has shut down.
//
// Throttling: the first event after a pause paints at once. After that a paint
// is due when refresh has elapsed since the last one; until then the screen is
// only marked pending, and processEvents waits for the next batch or the rest
// of the interval, whichever comes first. The due check runs between the
// events of a batch, so a long paste delivered as one batch still repaints at
// the refresh rate. Urgent changes (mode, message, ex output; see
// renderUrgent) paint at once. refresh=0 paints after every event. The burst
// ends when no paint is pending and no batch is queued, so nothing is left
// unpainted.
func (f *Frontend) processEvents(events <-chan []tc.Event, first []tc.Event) (closed bool) {
	if first == nil {
		return true
	}

	f.inEventBurst = true
	defer func() {
		f.inEventBurst = false
		if f.paintPending {
			f.ensurePainted()
		}
	}()

	period := f.minRenderPeriod()

	// The batch being handled and the next event of it are kept on the
	// frontend, with the channel, so the prompt of a :! run on the terminal
	// can take the keys already read (readAheadBytes).
	f.events = events
	defer func() { f.events = nil }()
	// stop is set when Q (or anything else) entered ex mode: the rest of
	// the burst is typeahead for the ex line reader, not vi keys (D482).
	handle := func(batch []tc.Event) (stop bool) {
		f.batch, f.batchPos = batch, 0
		for f.batchPos < len(f.batch) {
			ev := f.batch[f.batchPos]
			f.batchPos++
			f.handleEvent(ev)
			// What is typed behind the command that ends the editor is for
			// whoever reads a Terminal next (Terminal.unread).
			if f.eng != nil && (f.eng.ExActive() || f.term != nil && f.eng.ShouldQuit()) {
				f.captureExTypeahead(events)
				return true
			}
			f.paintPending = true
			if f.paintUrgent || f.paintDue(period) {
				f.ensurePainted()
			}
		}
		f.batch, f.batchPos = nil, 0
		return false
	}

	if handle(first) {
		return false
	}
	for {
		if !f.paintPending {
			// Screen is current: continue with a batch that is already
			// queued, otherwise the burst is over.
			select {
			case b := <-events:
				if b == nil {
					return true
				}
				if handle(b) {
					return false
				}
				continue
			default:
				return false
			}
		}
		wait := f.paintWait(period)
		if wait <= 0 {
			f.ensurePainted()
			continue
		}
		t := f.burstTimer(wait)
		select {
		case b := <-events:
			t.Stop()
			if b == nil {
				return true
			}
			if handle(b) {
				return false
			}
		case <-t.C:
			f.ensurePainted()
		}
	}
}

// burstTimer returns the frontend's reusable paint timer, reset to fire after
// d. Since Go 1.23 Reset and Stop leave no stale tick in the channel, so a
// timer stopped early (an event arrived first) is safe to reuse.
func (f *Frontend) burstTimer(d time.Duration) *time.Timer {
	if f.paintTimer == nil {
		f.paintTimer = time.NewTimer(d)
	} else {
		f.paintTimer.Reset(d)
	}
	return f.paintTimer
}
