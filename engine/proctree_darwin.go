//go:build darwin

package engine

import "golang.org/x/sys/unix"

// procParents maps each running process to its parent (kern.proc.all).
func procParents() (map[int]int, error) {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	m := make(map[int]int, len(procs))
	for i := range procs {
		m[int(procs[i].Proc.P_pid)] = int(procs[i].Eproc.Ppid)
	}
	return m, nil
}
