//go:build !unix

package engine

import "os/exec"

// ownGroup: no process groups here; the command is killed alone.
func ownGroup(c *exec.Cmd) {}

// newGroup: no process groups here.
func newGroup(c *exec.Cmd) {}

// interruptCmd kills the started command c (there is no SIGINT to send).
func interruptCmd(c *exec.Cmd, sendSig bool) (kill func()) {
	if c.Process != nil {
		_ = c.Process.Kill()
	}
	return func() {}
}
