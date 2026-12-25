package engine

import "strings"

// Incremental search: the searchincr option (nvi vi/v_txt.c txt_isrch). While
// a / or ? pattern is typed, each change searches for the text typed so far
// and moves the cursor to the match; the frontend shows the cursor there
// rather than on the prompt (View.SearchIncrCursor).

// incSearch is the state of one incremental search (nvi is_flags and the
// VICMD m_start / m_final marks).
type incSearch struct {
	start   Pos    // the cursor when the prompt opened (m_start)
	final   Pos    // the last incremental match, or start (m_final)
	running bool   // IS_RUNNING: cleared once the delimiter is typed
	restart bool   // IS_RESTART: search again from start, not from final
	shown   bool   // the last step moved the cursor to a match
	found   string // the pattern text the cursor is a match for ("" if none)
}

// startIncSearch begins an incremental search for a / or ? prompt when the
// searchincr option is set (nvi v_exaddr passes TXT_SEARCHINCR). A one-row
// screen does none (txt_isrch IS_ONELINE).
func (e *Engine) startIncSearch(prefix rune) {
	s := e.scr
	s.isrch = nil
	if (prefix != '/' && prefix != '?') || !s.opts.Bool("searchincr") || s.rows <= 1 {
		return
	}
	s.isrch = &incSearch{start: s.cursor, final: s.cursor, running: true, restart: true}
}

// incSearchStep runs after a key changed the search line from prev (nvi
// txt_isrch). The pattern is the text typed so far: an unquoted trailing
// backslash waits for the next character, an unquoted shell metacharacter
// moves the search base back to the start, and the delimiter ends the
// incremental search (what follows may be an offset or another address).
// A match moves the cursor; no match leaves it, and the next step searches
// from the start again. Erasing also searches from the start. There are no
// messages: an invalid or unmatched pattern is silent.
func (e *Engine) incSearchStep(prev string) {
	s := e.scr
	is := s.isrch
	text := string(s.colon)
	if is == nil || !is.running || text == prev {
		return
	}
	if len(text) < len(prev) {
		is.restart = true
	}
	lb := []rune(string(s.cmdPrefix) + text)
	cno := len(lb)
	is.shown, is.found = false, ""
	if cno <= 1 {
		is.final = is.start
		s.cursor = is.start
		return
	}
	last := lb[cno-1]
	quoted := cno > 2 && lb[cno-2] == '\\'
	if last == '\\' && !quoted {
		return
	}
	if strings.ContainsRune(s.opts.Str("shellmeta"), last) && !quoted {
		is.final = is.start
	}
	if last == lb[0] && !quoted {
		is.final = is.start
		is.running = false
		s.cursor = is.start
		return
	}
	dir := searchFwd
	if lb[0] == '?' {
		dir = searchBack
	}
	// From the start, a search begins after the cursor as usual. From the
	// last match it begins one column before it going forward, and at it
	// going backward, so a longer pattern can still match there (nvi
	// f_search / b_search with SEARCH_INCR).
	from := is.final
	if is.restart {
		from = is.start
	} else if dir == searchFwd {
		from.Col -= 2
	} else {
		from.Col++
	}
	re, err := e.compilePattern(text)
	if err != nil {
		is.restart = true
		return
	}
	s.setSearchDir(dir)
	pos, _, ok := e.searchFrom(re, from, dir)
	if !ok {
		is.restart = true
		return
	}
	pos = s.onLastChar(pos)
	is.final, is.restart, is.shown, is.found = pos, false, true, text
	s.cursor = pos
}

// endIncSearch ends an incremental search when its line is entered (by
// <CR> or <escape>). If the cursor is on a match for the whole line, nvi
// takes that match as the result (TERM_SEARCH) and ok is true. Otherwise the
// cursor goes back to where the search started and the line runs as an
// ordinary search. (nvi also takes the cursor position when the whole
// pattern was not found -- a partial match -- which its documentation does
// not describe; govi runs the ordinary search then, which reports the
// failure. See D144.)
func (e *Engine) endIncSearch(line string) (Pos, bool) {
	s := e.scr
	is := s.isrch
	s.isrch = nil
	if is == nil {
		return Pos{}, false
	}
	// The search command itself starts from the original cursor.
	s.cursor = is.start
	if is.running && line != "" && is.found == line {
		return is.final, true
	}
	return Pos{}, false
}

// cancelIncSearch abandons an incremental search: the cursor goes back.
func (e *Engine) cancelIncSearch() {
	s := e.scr
	if s.isrch != nil {
		s.cursor = s.isrch.start
		s.isrch = nil
	}
}
