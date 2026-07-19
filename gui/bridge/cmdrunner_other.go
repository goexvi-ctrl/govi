//go:build !ios

package main

import "govi/engine"

// configureEngine is a near-no-op off iOS: macOS and any other host spawn a
// real shell for :! and filters (more capable than the in-process ish shell),
// and their file writes stay atomic (temp+rename) since they are not confined
// to a per-file security scope. Only iOS swaps in ishrun and the in-place write
// fallback (cmdrunner_ios.go).
func configureEngine(e *engine.Engine) {}
