package engine

// The vi loop paints the status row once per command (vi/vi.c, vi/vs_refresh.c
// vs_paint section 11, vi/vs_msg.c vs_resolve). A one-line message sets
// VIP_S_MODELINE. The next paint skips vs_modeline, so the message stays,
// and then clears the flag. While mapped keys wait, that paint does not
// redraw (no UPDATE_SCREEN) but still clears the flag, so the command after
// it does redraw and the message goes. A scroll that uses vs_deleteln, a
// line deleted on the screen, or the first change's recovery busy message
// blanks the row itself; skipping vs_modeline does not put the text back.
// Within a map this is so for the status line of a file just entered; other
// messages stay until the map ends (carryMapMsgs).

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
	if len(e.mapMsgs) > 0 && e.mapMsgScr != s {
		e.leaveMapMsgs()
	}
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
		e.mapMsgs = nil
		if e.mapMsgsOnly {
			s.msg, s.msgKind = "", MsgNone
		}
	}
	e.mapMsgsOnly = false

	mappedWait := e.mappedKeysWaiting()
	if resolve && mappedWait {
		if e.fileStatusRow() {
			e.mapMsgs = nil // resolved, and drawn over by the new file
		} else {
			e.carryMapMsgs()
		}
	}
	if resolve && !mappedWait {
		e.endMapMsgs()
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
	e.mapMsgs = nil
}

// mapMsg is a message left in the middle of a map. final: a colon command
// left it, so its line is finished (vs_ex_resolve): it has its period, and
// a later message starts a new line.
type mapMsg struct {
	queuedMsg
	final bool
}

// fileStatusRow reports whether the message is the status line of a file
// just entered. nvi shows that one from vs_refresh (step 4, SC_STATUS), with
// a vs_resolve of its own, whether or not mapped keys wait.
func (e *Engine) fileStatusRow() bool {
	msg := e.scr.msg
	return msg != "" && (msg == e.statusMsg || msg == e.statusRow)
}

// carryMapMsgs sets aside the messages of a command in the middle of a map.
// nvi's vi loop resolves messages only when no mapped key waits (vi/vi.c
// MAPPED_KEYS_WAITING, vs_resolve), so they stay on the row, and those of
// later commands join them (vs_msg), until the map ends (endMapMsgs), a
// prompt or text input takes the row, or it is scrolled away (D621).
func (e *Engine) carryMapMsgs() {
	s := e.scr
	if e.rowEcho && s.msg == e.rowText {
		return // the file status put back, not a new message
	}
	if s.msg == "" && len(e.msgQueue) == 0 {
		return
	}
	e.mapMsgScr = s
	for _, m := range e.msgQueue {
		e.mapMsgs = append(e.mapMsgs, mapMsg{queuedMsg: m})
	}
	e.msgQueue = nil
	if s.msg != "" {
		final := s.msg == e.colonMsg || s.msg == e.exResolved
		e.mapMsgs = append(e.mapMsgs, mapMsg{queuedMsg{text: s.msg, kind: s.msgKind}, final})
		s.msg, s.msgKind = "", MsgNone
	}
	e.rowText, e.rowResolved = "", ""
}

// leaveMapMsgs puts the messages of a map that has gone to another screen on
// the status row of the screen they were for, ahead of its status line.
func (e *Engine) leaveMapMsgs() {
	t := e.mapMsgScr
	msgs := e.mapMsgs
	e.mapMsgs = nil
	if t.statusText == "" || t.msg != t.statusText || t.marea != nil {
		return
	}
	a := e.newScreenArea(t)
	for _, m := range msgs {
		if m.final {
			return // the status line takes a second line over it
		}
		a.message(m.kind, m.text)
	}
	a.message(t.msgKind, t.msg)
	if a.totalcount == 1 {
		t.msg = a.scr[a.lastLine()].text
		t.statusText = t.msg
	}
}

// endMapMsgs shows the messages a map's commands left, ahead of those of its
// last one: joined with "; " while they fit on the status row, else on
// several lines that wait for a key. While the last command still waits for
// keys they only stay on the row.
func (e *Engine) endMapMsgs() {
	s, msgs := e.scr, e.mapMsgs
	if len(msgs) == 0 {
		return
	}
	if s != e.mapMsgScr {
		e.leaveMapMsgs()
		return
	}
	if s.mode != ModeCommand || s.marea != nil {
		e.mapMsgs = nil
		return
	}
	a := e.newScreenArea(s)
	for _, m := range msgs {
		if m.final {
			a.output(m.kind, m.text)
			a.lcontinue = 0
		} else {
			a.message(m.kind, m.text)
		}
	}
	if m := e.vi; m != nil && !m.idle() {
		if a.totalcount == 1 {
			s.linger, s.lingerKind = a.scr[a.lastLine()].text, msgs[0].kind
			s.lingerInv = a.scr[a.lastLine()].inv
			m.lingerScr = s
		}
		return
	}
	e.mapMsgs = nil
	e.mapMsgsOnly = s.msg == "" && len(e.msgQueue) == 0
	for _, m := range e.msgQueue {
		a.show(m)
	}
	e.msgQueue = nil
	if s.msg != "" {
		if s.msg == e.statusMsg {
			s.msg, e.statusMsg = e.truncStatus(s.msg), ""
		}
		a.message(s.msgKind, s.msg)
		s.msg, s.msgKind = "", MsgNone
	}
	a.lcontinue = 0
	s.marea = a
	if a.totalcount < 2 {
		e.areaToStatusRow(s)
		e.exResolved = s.msg // it is final (viResolve)
		return
	}
	a.scroll(swPlain)
	e.showArea(s, 0)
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
