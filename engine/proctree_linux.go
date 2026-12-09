//go:build linux

package engine

import (
	"os"
	"strconv"
	"strings"
)

// procParents maps each running process to its parent (/proc/<pid>/stat).
func procParents() (map[int]int, error) {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	m := make(map[int]int, len(ents))
	for _, ent := range ents {
		pid, err := strconv.Atoi(ent.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile("/proc/" + ent.Name() + "/stat")
		if err != nil {
			continue // gone since the listing
		}
		if pp, ok := statParent(string(b)); ok {
			m[pid] = pp
		}
	}
	return m, nil
}

// statParent returns the parent pid from the text of /proc/<pid>/stat:
// "pid (comm) state ppid ...", where comm may hold blanks and parentheses.
func statParent(stat string) (int, bool) {
	i := strings.LastIndexByte(stat, ')')
	if i < 0 {
		return 0, false
	}
	f := strings.Fields(stat[i+1:])
	if len(f) < 2 {
		return 0, false
	}
	pp, err := strconv.Atoi(f[1])
	return pp, err == nil
}
