//go:build ios

package main

import (
	"govi/engine"
	"govi/gui/ishrun"
)

// configureEngine applies the iOS-specific engine behavior to each new editor.
func configureEngine(e *engine.Engine) {
	// Route GoVi's shell escapes through the in-process ish shell: on iOS
	// fork/exec is forbidden and spawning /bin/sh fails, so :!cmd, the ! filter
	// operator (e.g. "!Gsh"), :r !cmd, :w !cmd, and shell filename expansion run
	// inside the app instead of erroring.
	e.SetCommandRunner(ishrun.New())
	// Documents opened in place from iCloud Drive or a Files provider carry a
	// per-file security scope: the app may write the opened file but not create
	// the sibling temp file the atomic temp+rename save needs (that fails with
	// "operation not permitted"). Fall back to an in-place write there.
	e.SetInPlaceWriteFallback(true)
}
