package engine

import (
	"strconv"
	"strings"
)

// view adapts one screen to the read-only View interface handed to
// Frontend.Render. It holds no state of its own; every method reads live screen
// fields, which are quiescent for the duration of a Render call. A lone screen
// renders through `view` directly; a split renders through renderView, which
// embeds the active screen's view and adds the full screen list.
type view struct{ s *screen }

func (v view) LineCount() int64 {
	if t := v.s.staleShown(); t != nil {
		return t.count
	}
	return v.s.lineCount()
}

func (v view) Line(lno int64) DisplayLine {
	if t := v.s.staleShown(); t != nil {
		return t.line(lno)
	}
	dl := v.s.displayLine(lno)
	dl.InputCell = v.s.inputCell(lno, dl)
	return dl
}

func (v view) Cursor() Pos { return v.s.cursor }

func (v view) Mode() Mode { return v.s.mode }

func (v view) Viewport() Viewport {
	if t := v.s.staleShown(); t != nil {
		return t.vp
	}
	vp := v.s.viewport()
	if v.s.marea != nil {
		a := v.s.heldTop()
		vp.Top, vp.TopSub = a.lno, a.sub
	}
	return vp
}

func (v view) Message() (string, MessageKind) {
	// While entering a command line, the message line shows the prompt prefix
	// (':', '/', or '?') followed by what has been typed.
	if v.s.mode == ModeExColon || v.s.mode == ModeExText {
		return v.colonDisplayMessage(), MsgNone
	}
	if sc := v.s.subConfirm; sc != nil && !sc.line {
		// The :s///c question, written on the bottom row (nvi vs_update).
		return fitStatus(confirmPrompt, v.s.statusCols()), MsgNone
	}
	if v.s.msg != "" {
		return fitStatus(msgKindText(v.s.msg, v.s.msgKind), v.s.statusCols()), v.s.msgKind
	}
	if v.s.lingerShown() {
		return v.s.linger, v.s.lingerKind
	}
	return v.statusLine(), MsgNone
}

// lingerShown reports whether the message line still shows the message of
// an earlier command while the current one is being typed.
func (s *screen) lingerShown() bool {
	return s.linger != "" && s.msg == "" && s.mode == ModeCommand && s.marea == nil
}

func (v view) Name() string { return v.s.name }

// WindowTitle is the name nvi gives scr_rename (sp->frp->name, in full), as
// the status line shows it. No control character is left in it: it is written
// inside an escape sequence.
func (v view) WindowTitle() string {
	if !v.s.opts.Bool("windowname") {
		return ""
	}
	return strings.ReplaceAll(MessageText(v.s.statusName()), "\n", "^J")
}

func (v view) Modified() bool { return v.s.dirty() }

func (v view) Number() bool {
	if t := v.s.staleShown(); t != nil {
		return t.number
	}
	return v.s.opts.Bool("number")
}

func (v view) List() bool { return v.s.opts.Bool("list") }

func (v view) ExTranscript() []string { return v.s.exTranscript }

func (v view) ExTranscriptInverse() []bool {
	if !v.s.opts.Bool("inverseerrors") {
		return nil
	}
	return v.s.exTranscriptInv
}

func (v view) PendingOutput() []string {
	if lines := v.s.exInputScreen(); lines != nil {
		return lines
	}
	return v.s.pendingPageLines()
}

func (v view) PendingOutputPrompt() string {
	if v.PendingOutputInput() {
		return v.colonDisplayMessage() // the a/i/c text line being typed
	}
	return v.s.pendingOutputPrompt()
}

func (v view) PendingOutputInverse() [][]Span {
	if v.PendingOutputInput() || !v.s.opts.Bool("inverseerrors") {
		return nil
	}
	_, inv, _, _ := v.s.areaPageInv()
	return inv
}

// MessageInverse is the runs of the status row message that are error
// messages, which nvi writes in inverse video (vi/vs_msg.c vs_output): the
// whole of a single error message, or for a row the message area left (a
// message joined to others with "; ") the runs it recorded. Nothing is
// inverse while a command line is shown, or with noinverseerrors.
func (v view) MessageInverse() []Span {
	s := v.s
	if s.lingerShown() && s.opts.Bool("inverseerrors") {
		return s.lingerInv
	}
	if s.msg == "" || s.mode == ModeExColon || s.mode == ModeExText || !s.opts.Bool("inverseerrors") {
		return nil
	}
	if s.msgInv != nil && s.msgInvText == s.msg {
		return s.msgInv
	}
	if s.msgKind != MsgError {
		return nil
	}
	return []Span{{Start: 0, End: len([]rune(MessageText(s.msg))), Style: StyleReverse}}
}

func (v view) PendingOutputFirst() bool {
	return !v.PendingOutputInput() && v.s.pendingOutputFirst()
}

func (v view) PendingOutputInput() bool { return v.s.exInputScreen() != nil }

func (v view) MatchHighlight() (Pos, bool) { return v.s.matchPos, v.s.matchActive }

// Split reports whether more than one screen is displayed. A lone `view` is
// never split; renderView overrides this.
func (v view) Split() bool { return false }

// Screens returns the single screen as one active pane. renderView overrides
// this to enumerate every split screen.
func (v view) Screens() []ScreenView {
	return []ScreenView{screenView{view: v, active: true, split: false}}
}

// renderView is the View over a full set of displayed (split) screens, with the
// active screen highlighted. It embeds the active screen's view so all the
// single-screen accessors report the active screen, and overrides Split/Screens
// to expose the whole layout.
type renderView struct {
	view
	all []*screen
	cur int
}

func (rv renderView) Split() bool { return len(rv.all) > 1 }

func (rv renderView) Screens() []ScreenView {
	if len(rv.all) <= 1 {
		return rv.view.Screens()
	}
	out := make([]ScreenView, len(rv.all))
	for i, s := range rv.all {
		out[i] = screenView{view: view{s: s}, active: i == rv.cur, split: true}
	}
	return out
}

// screenView is one pane within a split: a per-screen view plus its geometry,
// active flag, and whether the display is split (so its status line shows the
// reverse-video modeline divider rather than the single-screen status line).
type screenView struct {
	view
	active bool
	split  bool
}

func (sv screenView) Roff() int    { return sv.s.roff }
func (sv screenView) Coff() int    { return sv.s.coff }
func (sv screenView) Rows() int    { return sv.s.rows }
func (sv screenView) Cols() int    { return sv.s.cols }
func (sv screenView) Active() bool { return sv.active }

// Message for a split pane shows the screen's transient message or colon input,
// otherwise the modeline ("name: unmodified: line N", nvi msgq_status without
// MSTAT_SHOWLAST) that serves as the inter-screen divider.
func (sv screenView) Message() (string, MessageKind) {
	if !sv.split {
		return sv.view.Message()
	}
	if sv.s.mode == ModeExColon || sv.s.mode == ModeExText {
		return sv.colonDisplayMessage(), MsgNone
	}
	if sv.s.msg != "" {
		return fitStatus(msgKindText(sv.s.msg, sv.s.msgKind), sv.s.statusCols()), sv.s.msgKind
	}
	return fitStatus(MessageText(sv.modeline()), sv.s.statusCols()), MsgNone
}

// modeline builds nvi's persistent per-screen status divider (vi/vs_refresh.c
// vs_modeline): the file's base name (capped at cols/2 with a "... " ellipsis),
// plus the ruler (centered) and showmode/dirty flag (right) when those options
// are set. The transient "name: ...: line N" form (msgq_status) is shown only
// right after a split or screen switch -- see Engine.screenStatusMsg.
func (sv screenView) modeline() string {
	s := sv.s
	cols := s.cols
	if cols < 1 {
		cols = 80
	}
	left := splitModelineName(s.name, cols/2)
	o := &s.opts
	if !o.Bool("ruler") && !o.Bool("showmode") {
		return left
	}
	ruler := ""
	if o.Bool("ruler") {
		// The column the cursor is drawn in, as in statusLine (D419).
		dl := sv.Line(s.cursor.Line)
		col := CursorDisplayColumn(dl, s.cursor.Col, s.mode) + 1
		ruler = strconv.FormatInt(s.cursor.Line, 10) + "," + strconv.Itoa(col)
	}
	suffix := ""
	if o.Bool("showmode") {
		if s.showDirty() {
			suffix = "*"
		}
		suffix += s.showModeLabel
	}
	return layoutModeline(cols-1, left, ruler, suffix)
}

// splitModelineName returns the file's base name (the part after the last '/')
// capped to maxCols display columns, prefixed with "... " when it had to be
// shortened, mirroring vs_modeline's backward scan.
func splitModelineName(name string, maxCols int) string {
	if maxCols < 1 {
		maxCols = 1
	}
	r := []rune(MessageText(name))
	start := 0
	for i := len(r) - 1; i >= 0; i-- {
		if r[i] == '/' {
			start = i + 1
			break
		}
	}
	base := r[start:]
	col := msgColumns(base)
	if col[len(base)] <= maxCols {
		return string(base)
	}
	// Room for "... "; nvi counts each character's screen columns
	// (vs_modeline KEY_LEN).
	return "... " + string(base[msgTail(base, col, max(maxCols-4, 0)):])
}

// layoutModeline places left (file name) at the start, ruler near the middle,
// and suffix (showmode) at the end of a max-wide modeline (vs_modeline layout).
// Positions are screen columns, so a name of wide characters takes two per
// character.
func layoutModeline(max int, left, ruler, suffix string) string {
	if max < 1 {
		return ""
	}
	lr := []rune(left)
	lcol := msgColumns(lr)
	n := len(lr)
	for n > 0 && lcol[n] > max {
		n--
	}
	var b strings.Builder
	b.WriteString(string(lr[:n]))
	leftLen := lcol[n]
	padTo := func(c int) {
		for ; leftLen < c; leftLen++ {
			b.WriteByte(' ')
		}
	}
	if ruler != "" {
		rr := msgWidth(ruler)
		midpoint := (max - (rr+1)/2) / 2
		pos := -1
		if leftLen < midpoint && midpoint+rr <= max {
			pos = midpoint
		} else if leftLen+2+rr <= max {
			pos = leftLen + 2
		}
		if pos >= 0 {
			padTo(pos)
			b.WriteString(ruler)
			leftLen += rr
		}
	}
	if suffix != "" {
		endpoint := max - msgWidth(suffix)
		if endpoint >= leftLen+2 {
			padTo(endpoint)
			b.WriteString(suffix)
		}
	}
	return strings.TrimRight(b.String(), " ")
}

// SearchIncrCursor reports that an incremental search (searchincr) has moved
// the cursor to a match while its pattern is typed: the frontend shows the
// cursor there, not on the prompt (nvi txt_isrch refreshes the screen with
// the cursor on the match).
func (v view) SearchIncrCursor() bool {
	return v.s.mode == ModeExColon && v.s.isrch != nil && v.s.isrch.shown
}

// ColonLiteralNext reports a pending ^V on the line being typed: nvi's
// v_txt.c shows a '^' for it with the cursor on the '^' (D487), as insert
// mode does (D050).
func (v view) ColonLiteralNext() bool { return v.s.cmdLiteralNext }

// ColonCursorText is the part of a line being typed that the cursor comes
// after: msg (Message, or PendingOutputPrompt on the ex input screen), less
// the '^' a pending ^V shows, which the cursor is on (D487).
func ColonCursorText(v View, msg string) string {
	if v.ColonLiteralNext() && strings.HasSuffix(msg, "^") {
		return msg[:len(msg)-1]
	}
	return msg
}

// staleText is a copy of the text rows a screen showed (see screen.stale).
type staleText struct {
	vp     Viewport
	count  int64
	number bool
	top    int64
	lines  []DisplayLine // lines top, top+1, ...
}

// snapshotText copies the lines on the screen, enough to fill its map.
func (s *screen) snapshotText() *staleText {
	t := &staleText{
		vp:     s.viewport(),
		count:  s.lineCount(),
		number: s.opts.Bool("number"),
		top:    s.top,
	}
	for lno := s.top; lno <= t.count && lno < s.top+int64(max(s.rows, 1)); lno++ {
		t.lines = append(t.lines, s.displayLine(lno))
	}
	return t
}

// snapshotRowsAt copies the text rows a screen shows from row a on, rows
// rows of them, with the screen's own width and number option. Rows past
// the end of the file are shown as empty ones ('~'). It is the text a new
// split screen covers before it is painted (D471).
func (s *screen) snapshotRowsAt(a rowAddr, skipped bool, rows int) *staleText {
	vp := s.viewport()
	vp.Top, vp.TopSub, vp.Rows, vp.MapRows = a.lno, a.sub, rows, rows
	t := &staleText{
		vp:     vp,
		count:  s.lineCount(),
		number: s.opts.Bool("number"),
		top:    a.lno,
	}
	if skipped {
		// Every row is past the end of the file.
		t.vp.Top, t.vp.TopSub, t.top = t.count+1, 0, t.count+1
		return t
	}
	for lno := a.lno; lno <= t.count && lno < a.lno+int64(max(rows, 1)); lno++ {
		t.lines = append(t.lines, s.displayLine(lno))
	}
	return t
}

// staleShown is the old text to show in place of the screen's own: while a
// message area is up after a colon command switched files.
func (s *screen) staleShown() *staleText {
	if s.stale == nil || s.marea == nil {
		return nil
	}
	return s.stale
}

func (t *staleText) line(lno int64) DisplayLine {
	if i := lno - t.top; i >= 0 && i < int64(len(t.lines)) {
		return t.lines[i]
	}
	return DisplayLine{}
}
