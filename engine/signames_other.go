//go:build !unix

package engine

import "syscall"

// sigNames is empty where there are no Unix signals: sigMsg falls back to
// "Unknown signal: N".
var sigNames = map[syscall.Signal]string{}
