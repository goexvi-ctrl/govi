//go:build !ios

package main

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// RunShell opens an interactive shell outside the GUI window. On macOS this
// launches Terminal.app in cwd, the directory :cd last set; elsewhere :shell
// is not available from the GUI host. iOS handles :shell in-app instead
// (runshell_ios.go). Terminal.app does not inherit this process's directory,
// so the script cds itself.
func (h *host) RunShell(shell, cwd string, _ bool) error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("Shell not available in GUI mode")
	}
	if err := exec.Command("osascript", "-e", terminalDoScript(shell, cwd)).Run(); err != nil {
		return fmt.Errorf("Shell not available in GUI mode")
	}
	return nil
}

// terminalDoScript is the AppleScript that opens an interactive shell.
// With a cwd it cds there first: `quoted form of` quotes the path for the
// shell, and the Go string is an AppleScript string (backslash and quote
// escaped). An empty cwd keeps the old "shell -i" with no cd.
func terminalDoScript(shell, cwd string) string {
	as := func(s string) string {
		s = strings.ReplaceAll(s, `\`, `\\`)
		s = strings.ReplaceAll(s, `"`, `\"`)
		return `"` + s + `"`
	}
	if cwd == "" {
		return fmt.Sprintf(`tell application "Terminal" to do script %s`, as(shell+" -i"))
	}
	return fmt.Sprintf(
		`tell application "Terminal" to do script "cd " & quoted form of %s & " && exec " & quoted form of %s & " -i"`,
		as(cwd), as(shell))
}
