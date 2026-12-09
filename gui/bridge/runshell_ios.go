//go:build ios

package main

// RunShell handles :shell on iOS. There is no external terminal to hand off to
// and no process to spawn, so instead of running anything here it latches a
// request the Swift host reads back (GoviTakeShell) after the input returns and
// presents its in-app shell view, which drives an in-process shell session
// (GoviShellOpen/Feed/Close) backed by the govi/shell REPL. The host opens
// that session in GoviCwd, the directory :cd last set (the cwd argument is
// the same value). Returning nil means the engine reports no error -- the
// shell "ran" as far as ex is concerned.
func (h *host) RunShell(_, _ string, _ bool) error {
	h.shellPending = true
	return nil
}
