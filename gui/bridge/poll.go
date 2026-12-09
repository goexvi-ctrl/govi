package main

// The C helper lives here rather than in bridge.go: a file containing
// //export directives may not define functions in its cgo preamble.

/*
typedef void (*govi_poll_fn)(void);
static void goviCallPoll(void *f) { ((govi_poll_fn)f)(); }
*/
import "C"

import "unsafe"

// pollFn is the host's interrupt-poll callback (see GoviSetPollFunc), stored
// as a raw pointer so bridge.go can set it without sharing cgo types across
// files.
var pollFn unsafe.Pointer

// pollHook, when set (tests), stands in for the host's callback.
var pollHook func()

// PollInterrupt makes host an engine.InterruptPoller: during a long CPU-bound
// command the engine calls it periodically so a single-threaded host (the
// iPadOS app, whose input arrives on the thread driving Engine.Input) can pump
// its run loop and deliver a pending ^C via GoviInterrupt. A no-op until the
// host registers a callback. Whatever the host calls back into the bridge
// from inside it is re-entrant: the engine's gate turns it away (gate.go).
func (h *host) PollInterrupt() {
	h.polls.Add(1)
	defer h.polls.Add(-1)
	if pollHook != nil {
		pollHook()
		return
	}
	if pollFn != nil {
		C.goviCallPoll(pollFn)
	}
}
