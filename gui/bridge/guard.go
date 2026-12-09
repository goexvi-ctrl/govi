package main

import (
	"log"
	"runtime/debug"
	"sync/atomic"
)

// One GoVi.app process hosts every window's engine, so a Go panic in any
// exported call takes down every window at once (D440: copying a selection
// that started past the right margin). The query exports -- copying screen
// text, layout and hit-testing, tooltips -- defer recoverQuery: they only read
// the engine (and the bridge's cached grid), so a panic there leaves nothing
// half-changed, and the window carries on with an empty answer. The panic is
// logged with its stack so the bug can still be found.
//
// Calls that change the engine (keys, text, edits, resize, close) are not
// guarded: a panic part way through an edit can leave the buffer, the undo log
// or the recovery file inconsistent, and carrying on would let a later :w
// write that state over the user's file. A crash there keeps the recovery
// files, which is the safer failure.

// recoveredPanics counts the panics recoverQuery has swallowed (tests check
// that bad input is handled, not merely recovered from).
var recoveredPanics atomic.Int64

// recoverQuery is deferred directly by a query export: on a panic it logs the
// value and stack under the export's name and runs fallback, which sets the
// export's named results to their empty answer.
func recoverQuery(name string, fallback func()) {
	r := recover()
	if r == nil {
		return
	}
	recoveredPanics.Add(1)
	log.Printf("govi bridge: %s: recovered from panic: %v\n%s", name, r, debug.Stack())
	if fallback != nil {
		fallback()
	}
}
