package engine

// The output overlay is the message area's view (msgarea.go): the frontends
// draw its rows over the bottom of the screen.

// pendingPageLines returns the lines the frontends draw for the message area,
// nil when it is not on the screen.
func (s *screen) pendingPageLines() []string {
	lines, _, _ := s.areaPage()
	return lines
}

// pendingOutputFirst reports whether the area's first row is the "+=+="
// divider (nvi vs_divider).
func (s *screen) pendingOutputFirst() bool {
	_, divider, _ := s.areaPage()
	return divider
}

// exInputRows is how many rows of an ex input screen fit above the bottom
// row, where the line being typed is.
func (s *screen) exInputRows() int { return max(s.rows-1, 1) }

// exInputScreen returns the visible tail of the ex input screen of an a/i/c
// typed from vi, or nil when there is none.
func (s *screen) exInputScreen() []string {
	st := s.exInput
	if st == nil || st.screen == nil {
		return nil
	}
	lines := st.screen
	if n := s.exInputRows(); len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

// pendingOutputPrompt is the continue prompt on the bottom row, or "" when the
// colon line is there (the area is live under it).
func (s *screen) pendingOutputPrompt() string {
	_, _, prompt := s.areaPage()
	return prompt
}

// pendingHasMorePages reports whether the prompt on the screen is a "[q to
// quit]" one, with more output to come.
func (s *screen) pendingHasMorePages() bool {
	a := s.marea
	return a != nil && a.waiting() && a.cur < len(a.pages)-1
}

// clearPendingOutput drops any command output and the message area.
func (e *Engine) clearPendingOutput() {
	e.scr.pendingOutput = nil
	e.scr.marea = nil
}

// overlayKey extracts the rune to act on for pagination (first key of an event).
func overlayKey(ev Event) (rune, bool) {
	switch v := ev.(type) {
	case KeyEvent:
		if v.Rune != 0 {
			return v.Rune, true
		}
		switch v.Key {
		case KeyEnter:
			return '\n', true
		case KeyEscape:
			return 0x1b, true
		case KeyTab:
			return '\t', true
		case KeyBackspace:
			return 0x7f, true
		}
		return 0, true // any other key: advance/dismiss
	case StringEvent:
		for _, r := range v.Text {
			return r, true
		}
		return 0, false
	case InterruptEvent:
		return 0x03, true
	default:
		return 0, false
	}
}

// handlePendingOutput processes a key while the message area waits at a
// continue prompt. It returns true if the event was consumed.
func (e *Engine) handlePendingOutput(ev Event) bool {
	return e.areaKey(ev)
}
