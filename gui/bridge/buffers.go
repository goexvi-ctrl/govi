package main

import "C"

import (
	"sync"
	"unsafe"

	"govi/engine/register"
)

// The cut buffers belong to the window, as nvi's belong to the WIN: its tabs
// share one set, as split screens do.
//
//   - A tab that joins a window, new or moved there, uses that window's
//     buffers and drops its own. That goes for the tabs of a :gui session too.
//   - A tab that gets a window of its own takes a copy of the buffers along.
//     So does a :gui session that opens a window: its buffers are in the tab
//     already (GoviLoadSession).
//
// macOS moves tabs between windows by itself and does not say so. The host
// therefore reports where every tab is before anything that could use a
// buffer (GoviArrangeTabs), and what moved is worked out here.

// tabWindow is a window holding tabs.
type tabWindow struct {
	regs *register.Set
}

// tabPlace is a tab and the host's number for the window it is in.
type tabPlace struct {
	in  *instance
	key int64
}

var (
	windowsMu sync.Mutex               // guards windows, appBuffers and instance.win
	windows   = map[int64]*tabWindow{} // by the host's number
	// appBuffers is the one set of a host that has a single window
	// (GoviShareAppBuffers).
	appBuffers *register.Set
)

// arrangeTabs gives each tab the buffers of the window it is in. tabs is every
// open tab. It only touches the register sets, which may be switched while
// their engine runs a command, so it does not pass the gate.
func arrangeTabs(tabs []tabPlace) {
	windowsMu.Lock()
	defer windowsMu.Unlock()

	var keys []int64 // in the order given
	members := map[int64][]*instance{}
	for _, t := range tabs {
		if members[t.key] == nil {
			keys = append(keys, t.key)
		}
		members[t.key] = append(members[t.key], t.in)
	}

	// A window that still has one of its tabs is the window it was. (The
	// number alone does not tell: the host may use one again.)
	now := make(map[int64]*tabWindow, len(keys))
	taken := map[*tabWindow]bool{}
	for _, k := range keys {
		w := windows[k]
		if w == nil {
			continue
		}
		for _, in := range members[k] {
			if in.win == w {
				now[k], taken[w] = w, true
				break
			}
		}
	}
	for _, k := range keys {
		if now[k] != nil {
			continue
		}
		// A new window. It starts with the buffers its first tab brings:
		// a copy, when that tab came out of a window that is still there.
		first := members[k][0]
		for _, in := range members[k] {
			if in.win != nil {
				first = in
				break
			}
		}
		if w := first.win; w != nil && !taken[w] {
			now[k], taken[w] = w, true // the same window, numbered anew
			continue
		}
		w := &tabWindow{regs: first.eng.Registers().Clone()}
		now[k], taken[w] = w, true
	}

	for _, k := range keys {
		for _, in := range members[k] {
			if in.win != now[k] {
				in.win = now[k]
				in.eng.Registers().Share(in.win.regs)
			}
		}
	}
	windows = now
}

// GoviArrangeTabs tells the bridge which window each tab is in: tab handles[i]
// is in the window numbered keys[i]. It must list every open tab. A tab uses
// the cut buffers of its window; one that has moved changes buffers here. The
// host calls it before input and when a window or tab opens, closes or becomes
// key. It is cheap when nothing has moved, and safe while a command runs.
//
//export GoviArrangeTabs
func GoviArrangeTabs(handles, keys *C.longlong, n C.int) {
	var tabs []tabPlace
	if n > 0 {
		hs := unsafe.Slice(handles, int(n))
		ks := unsafe.Slice(keys, int(n))
		for i, h := range hs {
			if in := get(h); in != nil {
				tabs = append(tabs, tabPlace{in, int64(ks[i])})
			}
		}
	}
	arrangeTabs(tabs)
}

// GoviShareAppBuffers makes tab h use the cut buffers that all the app's tabs
// share, for a host with one window (iPadOS). They last as long as the app:
// closing the last tab does not empty them.
//
//export GoviShareAppBuffers
func GoviShareAppBuffers(h C.longlong) {
	in := get(h)
	if in == nil {
		return
	}
	windowsMu.Lock()
	defer windowsMu.Unlock()
	if appBuffers == nil {
		appBuffers = in.eng.Registers().Clone()
	}
	in.eng.Registers().Share(appBuffers)
}
