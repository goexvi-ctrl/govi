//go:build unix && !darwin && !linux

package engine

import (
	"os/exec"
	"strconv"
	"strings"
)

// procParents maps each running process to its parent, as ps lists them.
func procParents() (map[int]int, error) {
	out, err := exec.Command("ps", "-A", "-o", "pid=", "-o", "ppid=").Output()
	if err != nil {
		return nil, err
	}
	m := make(map[int]int)
	for _, l := range strings.Split(string(out), "\n") {
		f := strings.Fields(l)
		if len(f) != 2 {
			continue
		}
		p, err1 := strconv.Atoi(f[0])
		pp, err2 := strconv.Atoi(f[1])
		if err1 == nil && err2 == nil {
			m[p] = pp
		}
	}
	return m, nil
}
