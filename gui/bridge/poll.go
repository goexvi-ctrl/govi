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

// PollInterrupt makes host an engine.InterruptPoller: during a long CPU-bound
// command the engine calls it periodically so a single-threaded host (the
// iPadOS app, whose input arrives on the thread driving Engine.Input) can pump
// its run loop and deliver a pending ^C via GoviInterrupt. A no-op until the
// host registers a callback.
func (h *host) PollInterrupt() {
	if pollFn != nil {
		C.goviCallPoll(pollFn)
	}
}
