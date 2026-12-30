package engine

// The output overlay is the message area's view (msgarea.go): the frontends
// draw its rows over the bottom of the screen.

// OutputBox is where the frontends draw the output overlay of view v on a
// w x h terminal: columns [x, x+width), from row top down to the bottom row,
// which holds the continue prompt or the colon line. It is the current
// screen's band of the terminal -- in a split screen nvi writes ex output
// inside the screen that ran the command -- and split reports that the
// screen is one of several, whose bottom row nvi writes in inverse video.
func OutputBox(v View, w, h int) (x, top, width, bottom int, split bool) {
	x, top, width, bottom = 0, 0, w, h-1
	if !v.Split() {
		return x, top, width, bottom, false
	}
	for _, sv := range v.Screens() {
		if sv.Active() {
			x, top, width, bottom = sv.Coff(), sv.Roff(), sv.Cols(), sv.Roff()+sv.Rows()
			break
		}
	}
	width = min(width, w-x)
	bottom = min(bottom, h-1)
	return x, top, width, bottom, true
}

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
	return a != nil && a.waiting() && a.pages[a.cur].wtype == swQuit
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
