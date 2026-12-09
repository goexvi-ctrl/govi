//go:build unix

package main

import "syscall"

// batchStop stops the editor's process group, as nvi's cl_suspend does in ex
// mode: kill(0, SIGTSTP). A variable, so that tests can see the stop without
// stopping the test binary's process group.
var batchStop = func() { _ = syscall.Kill(0, syscall.SIGTSTP) }
