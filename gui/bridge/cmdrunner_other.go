//go:build !ios

package main

import "govi/engine"

// configureEngine is a near-no-op off iOS: macOS and any other host spawn a
// real shell for :! and filters (more capable than the in-process smsh shell).
// Only iOS swaps in smshrun (cmdrunner_ios.go).
func configureEngine(e *engine.Engine) {}
