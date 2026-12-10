package engine

// The vi loop paints the status row once per command (vi/vi.c, vi/vs_refresh.c
// vs_paint section 11, vi/vs_msg.c vs_resolve). A one-line message sets
// VIP_S_MODELINE. The next paint skips vs_modeline, so the message stays,
// and then clears the flag. While mapped keys wait, that paint does not
// redraw (no UPDATE_SCREEN) but still clears the flag, so the command after
// it does redraw and the message goes. A scroll that uses vs_deleteln, a
// line deleted on the screen, or the first change's recovery busy message
// blanks the row itself; skipping vs_modeline does not put the text back.

// noteViCommand records that a vi command has finished. The refresh that
// belongs to it runs at the next placeBetweenCommands, or at the end of
// Input when nothing is queued after it.
func (e *Engine) noteViCommand() {
	if e.scr.mode == ModeCommand && (e.vi == nil || e.vi.idle()) {
		e.modelineFresh = true
	}
}

// viLoopRefresh is one pass of the vi loop's message resolve and modeline
// update, after the screen map has been placed.
func (e *Engine) viLoopRefresh() {
	if e.vi == nil || !e.modelineFresh || e.scr.mode != ModeCommand || !e.vi.idle() {
		return
	}
	e.modelineFresh = false
	s := e.scr
	if s.marea != nil {
		e.consumeSweep()
		return
	}
	e.paintModeline(false, true)
}

// viPaintOnly is a vs_refresh from inside a command: r before its
// replacement character (v_replace, not forced), text input as it starts
// and after a character when the input is about to wait (v_txt), and #
// when it walks onto the number (v_increment). force is vs_refresh's
// forcepaint: keys waiting still redraw. Text input is not command mode
// by then; the paint still runs, and it does not from ex or a message area.
func (e *Engine) viPaintOnly(force bool) {
	mode := e.scr.mode
	if e.scr.marea != nil || (mode != ModeCommand && mode != ModeInsert && mode != ModeReplace) {
		e.consumeSweep()
		return
	}
	e.paintModeline(force, false)
}

// paintModeline applies vs_paint section 11 and, when resolve is set, the
// vs_resolve that the vi loop runs around that paint. With mapped keys
// waiting, resolve runs after the paint (vs_refresh step 4, SC_STATUS
// still set). Otherwise it runs first (the top of the vi loop).
func (e *Engine) paintModeline(force, resolve bool) {
	s := e.scr
	swept := e.consumeSweep()
	if swept {
		// The row was cleared before this paint. Only the text we
		// put back is discarded; a message this command just set,
		// even in the same words, is drawn afterwards by resolve.
		if e.rowEcho && s.msg == e.rowText {
			s.msg, s.msgKind = "", MsgNone
			e.rowEcho = false
		}
		e.rowText = ""
		e.rowResolved = ""
	}

	mappedWait := e.mappedKeysWaiting()
	if resolve && !mappedWait {
		e.resolveRow()
	}

	update := force || !e.keysWaiting()
	if update && !e.skipModeline {
		e.dropRow()
	}
	// vs_paint clears VIP_S_MODELINE whether or not it redrew.
	e.skipModeline = false

	if resolve && mappedWait {
		e.resolveRow()
	}
	e.publishRow()
}

// resolveRow is vs_resolve's one-line case: the message stays, and the
// next paint skips the modeline once. The row we republished is not a
// new message; the same text posted after commandKey cleared it is.
func (e *Engine) resolveRow() {
	s := e.scr
	msg := s.msg
	if msg == "" || !e.msgFits(msg) || (e.rowEcho && msg == e.rowText) {
		return
	}
	e.rowEcho = false
	e.skipModeline = true
	e.rowText = msg
	e.rowKind = s.msgKind
	e.rowResolved = msg
}

// dropRow is vs_modeline replacing the status row. With ruler and
// showmode off, the modeline is blank.
func (e *Engine) dropRow() {
	s := e.scr
	if e.rowText != "" && s.msg == e.rowText {
		s.msg, s.msgKind = "", MsgNone
	}
	e.rowText = ""
	e.rowResolved = ""
	e.rowEcho = false
}

// publishRow puts a message the modeline left in place back into s.msg.
// commandKey clears s.msg at the start of the next command so the
// command's own failure is not the previous message.
func (e *Engine) publishRow() {
	if e.rowText == "" {
		return
	}
	s := e.scr
	if s.msg == "" {
		s.msg, s.msgKind = e.rowText, e.rowKind
		e.rowEcho = true
	}
}

// consumeSweep reports whether LASTLINE was destroyed since the previous
// paint, and clears the marks. A vertical split does not scroll
// (vs_deleteln sets SC_SCR_REDRAW instead); the busy clear still runs.
func (e *Engine) consumeSweep() bool {
	s := e.scr
	up, del, rcv := s.scrolledUp, s.lineSwept, s.rcvSwept
	s.scrolledUp, s.lineSwept, s.rcvSwept = false, false, false
	if e.verticalSplit(s) {
		up, del = false, false
	}
	return up || del || rcv
}

// verticalSplit reports a screen that is not the full terminal width
// (nvi IS_VSPLIT). A horizontal split keeps the full width.
func (e *Engine) verticalSplit(s *screen) bool {
	return e.termCols > 0 && s.cols > 0 && s.cols < e.termCols
}
