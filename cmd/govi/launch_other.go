//go:build !darwin

package main

import (
	"fmt"
	"os"

	"govi/engine"
)

// runGUI is a stub on non-macOS platforms: GoVi.app and `govi -g` are macOS
// only. The terminal editor works everywhere.
func runGUI(silent, wait bool, files []string) int {
	fmt.Fprintln(os.Stderr, progName()+": -g (GUI mode) is only supported on macOS")
	return 1
}

// guiHandoff is unset off macOS: there is no GoVi.app to hand a session to, so
// :gui reports that rather than silently doing nothing.
var guiHandoff engine.GUIHandoffFunc
