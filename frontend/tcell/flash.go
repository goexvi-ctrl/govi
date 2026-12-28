package tcell

import (
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The flash option: a bell flashes the screen, with the terminal's own
// sequence for it, as nvi does through curses' flash(): the flash_screen
// string of terminfo, which tcell does not read. curses sends that string
// with a pause in it ("\E[?5h$<100/>\E[?5l" is reverse video for 100 ms); here
// the end of it is sent by a timer, so that typing does not wait.

// flashGap is the least time from one flash to the next. A key held down at
// the end of the file rings many bells; their flashes merge, and stay below
// the three per second that are taken to be safe to look at.
const flashGap = 350 * time.Millisecond

// flasher sends the flash of one terminal.
type flasher struct {
	loaded  bool // on and off are known
	on, off string
	wait    time.Duration
	last    time.Time // the last flash
}

// flashEnd is the end of a flash that is on the screen.
type flashEnd struct {
	mu  sync.Mutex
	tty io.Writer
	off string // "" when no flash is on
}

// currentFlash is the flash the timer, the emergency restore and a frontend
// giving up the terminal end.
var currentFlash flashEnd

func (p *flashEnd) start(tty io.Writer, on, off string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, _ = io.WriteString(tty, on)
	p.tty, p.off = tty, off
}

// end sends the end of the flash, once.
func (p *flashEnd) end() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.off != "" {
		_, _ = io.WriteString(p.tty, p.off)
	}
	p.tty, p.off = nil, ""
}

// Flash makes Frontend an engine.Flasher. A terminal with no flash rings its
// bell instead, as in curses.
func (f *Frontend) Flash() {
	if !f.inited || f.closed || f.suspended {
		f.Bell()
		return
	}
	if !f.flash.loaded {
		f.flash.loaded = true
		f.flash.on, f.flash.wait, f.flash.off = splitFlash(terminalFlash())
	}
	tty, ok := f.scr.Tty()
	if !ok || f.flash.on == "" {
		f.Bell()
		return
	}
	if now := time.Now(); now.Sub(f.flash.last) >= flashGap {
		f.flash.last = now
		currentFlash.start(tty, f.flash.on, f.flash.off)
		if f.flash.off != "" {
			time.AfterFunc(f.flash.wait, func() {
				defer restoreOnPanic()
				currentFlash.end()
			})
		}
	}
}

// terminalFlash is the flash sequence of the terminal, "" if it has none.
// tmux drops the sequences for it, also the one its own terminfo entries
// have, so there the bell is rung, which tmux shows as its options say.
func terminalFlash() string {
	name := os.Getenv("TERM")
	if os.Getenv("TMUX") != "" || strings.HasPrefix(name, "tmux") {
		return ""
	}
	return terminfoFlash(name)
}

var paddingRE = regexp.MustCompile(`\$<([0-9]+)(?:\.[0-9]*)?[*/]*>`)

// splitFlash splits a flash sequence at its pause. Other pauses are dropped.
func splitFlash(s string) (on string, wait time.Duration, off string) {
	m := paddingRE.FindStringSubmatchIndex(s)
	if m == nil {
		return s, 0, ""
	}
	ms, _ := strconv.Atoi(s[m[2]:m[3]])
	return s[:m[0]], time.Duration(min(ms, 1000)) * time.Millisecond, paddingRE.ReplaceAllString(s[m[1]:], "")
}

// terminfoFlash finds the entry for terminal type name where ncurses looks for
// it, and returns its flash_screen string.
func terminfoFlash(name string) string {
	if name == "" || strings.ContainsAny(name, "/\x00") {
		return ""
	}
	dirs := []string{os.Getenv("TERMINFO")}
	if home := os.Getenv("HOME"); home != "" {
		dirs = append(dirs, filepath.Join(home, ".terminfo"))
	}
	dirs = append(dirs, filepath.SplitList(os.Getenv("TERMINFO_DIRS"))...)
	dirs = append(dirs, "/etc/terminfo", "/lib/terminfo", "/usr/share/terminfo", "/usr/lib/terminfo",
		"/usr/local/share/terminfo", "/opt/homebrew/share/terminfo")
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		// The directory is the name's first letter, or that in hex (macOS).
		for _, sub := range []string{name[:1], strconv.FormatInt(int64(name[0]), 16)} {
			if data, err := os.ReadFile(filepath.Join(dir, sub, name)); err == nil {
				return terminfoString(data, flashScreen)
			}
		}
	}
	return ""
}

// flashScreen is the index of flash_screen among terminfo's strings (term.h).
const flashScreen = 45

// terminfoString returns string capability n of a compiled terminfo entry
// (term(5)): a header of six 16-bit numbers, the names, the booleans, the
// numbers on an even offset, the offsets of the strings, and the strings.
func terminfoString(data []byte, n int) string {
	word := func(off int) int {
		if off < 0 || off+2 > len(data) {
			return -1
		}
		return int(int16(binary.LittleEndian.Uint16(data[off:])))
	}
	numSize := 2
	switch word(0) {
	case 0o432:
	case 0o1036: // 32-bit numbers
		numSize = 4
	default:
		return ""
	}
	names, bools, nums, strs := word(2), word(4), word(6), word(8)
	if names < 0 || bools < 0 || nums < 0 || n >= strs {
		return ""
	}
	off := 12 + names + bools
	off += off%2 + nums*numSize
	at := word(off + 2*n)
	table := off + 2*strs
	if at < 0 || table+at >= len(data) {
		return "" // absent
	}
	s, _, _ := strings.Cut(string(data[table+at:]), "\x00")
	return s
}
