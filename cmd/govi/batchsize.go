package main

import (
	"os"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2/terminfo"
	"github.com/gdamore/tcell/v2/terminfo/dynamic"
	"golang.org/x/term"
)

// batchSize is the screen size of an ex batch session, found the way nvi's
// cl_ssize does it with no screen to draw (cl/cl_term.c, called from
// cl_main.c before anything else): the window size of standard error when it
// is a terminal; otherwise the lines and cols capabilities of $TERM's
// terminfo entry; otherwise 24 by 80. Then, as POSIX requires, LINES and
// COLUMNS override whatever was found. ttySize, termSize and getenv are the
// three sources, passed in for testing.
//
// nvi reads LINES and COLUMNS with strtol and keeps whatever it gets, so 0,
// a negative number or text gives it a screen of 0 or less rows and
// nonsense window and scroll values; govi ignores such a value instead.
func batchSize(ttySize func() (rows, cols int, ok bool), termSize func(term string) (rows, cols int),
	getenv func(string) (string, bool)) (rows, cols int) {
	if r, c, ok := ttySize(); ok {
		rows, cols = r, c
	}
	if rows <= 0 || cols <= 0 {
		if t, ok := getenv("TERM"); ok {
			r, c := termSize(t)
			if rows <= 0 {
				rows = r
			}
			if cols <= 0 {
				cols = c
			}
		}
	}
	if rows <= 0 {
		rows = 24
	}
	if cols <= 0 {
		cols = 80
	}
	if v, ok := getenv("LINES"); ok {
		if n := strtol(v); n > 0 {
			rows = n
		}
	}
	if v, ok := getenv("COLUMNS"); ok {
		if n := strtol(v); n > 0 {
			cols = n
		}
	}
	return rows, cols
}

// strtol is C's strtol(s, NULL, 10) for the size variables: leading blanks,
// an optional sign and the digits that follow; 0 when there are none.
func strtol(s string) int {
	s = strings.TrimLeft(s, " \t\n\v\f\r")
	end := 0
	if end < len(s) && (s[end] == '+' || s[end] == '-') {
		end++
	}
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	n, err := strconv.Atoi(s[:end])
	if err != nil {
		return 0
	}
	return n
}

// stderrSize is the TIOCGWINSZ size of the editor's standard error, which
// nvi asks for (ioctl on STDERR_FILENO), when it is a terminal.
func stderrSize(stderr any) func() (int, int, bool) {
	return func() (int, int, bool) {
		f, ok := stderr.(*os.File)
		if !ok {
			return 0, 0, false
		}
		c, r, err := term.GetSize(int(f.Fd()))
		if err != nil {
			return 0, 0, false
		}
		return r, c, true
	}
}

// terminfoSize is the lines and cols capabilities of terminal type name
// (nvi tigetnum), 0 for one that is missing: from tcell's built-in entries,
// else from the system's terminfo database.
func terminfoSize(name string) (rows, cols int) {
	ti, err := terminfo.LookupTerminfo(name)
	if err != nil {
		ti, _, err = dynamic.LoadTerminfo(name)
	}
	if err != nil || ti == nil {
		return 0, 0
	}
	return ti.Lines, ti.Columns
}
