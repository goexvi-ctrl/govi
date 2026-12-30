package engine

import (
	"strings"
)

// The vi message area: how ex output and messages are shown in vi mode. This
// is a port of nvi's vi/vs_msg.c (vs_msg, vs_output, vs_scroll, vs_wait,
// vs_ex_resolve, vs_resolve). nvi writes every line of output on the bottom
// row of the screen. The first line just replaces the status line. The
// second puts a "+=+=" divider above the first and scrolls it up; each later
// line deletes the screen row just above the output (so the text above stays
// where it is) and is written on the bottom row. Once the output reaches the
// top of the screen the divider is dropped and the whole screen scrolls, like
// a teletype, stopping every full screen at "Press any key to continue [q to
// quit]: ". When the command is done, one line stays on the status row with
// no wait; more than one ends with a continue prompt.
//
// msgArea keeps a virtual copy of the screen rows and records a page for every
// wait, which the frontends draw as the bottom rows of the screen (see
// view.PendingOutput). A colon command's output is collected and played
// through this model when the command is done; one whose output fills the
// screen waits there for a key before it goes on (pagewait.go).

// divideStr is nvi's divider between the screen and the output (vs_divider).
const divideStr = "+=+=+=+=+=+=+=+"

const (
	promptMorePages = "Press any key to continue [q to quit]: "
	promptLastPage  = "Press any key to continue [: to enter more ex commands]: "
	promptContinue  = "Press any key to continue: "
	promptOneLine   = " cont?"
)

// swType is nvi's sw_t: what a wait accepts.
type swType uint8

const (
	swQuit  swType = iota // SCROLL_W_QUIT: any key, or q to quit
	swEx                  // SCROLL_W_EX: any key, or : for another ex command
	swPlain               // SCROLL_W: any key
)

// msgRowKind says what a row of the virtual screen holds.
type msgRowKind uint8

const (
	mrScreen  msgRowKind = iota // the row still shows the editor screen
	mrText                      // output, a message, a prompt or the colon line
	mrDivider                   // the "+=+=" divider
)

type msgRow struct {
	text string
	kind msgRowKind
	// inv are the runs of the text written as error messages, which nvi
	// writes in inverse video (vs_output SA_INVERSE): a message's text, and
	// the ';' or '.' that ends it, but not the blank that joins the next.
	inv []Span
}

// msgPage is what is on the screen at one wait: the rows from the first one
// the output took (the divider, when divider is set, then lines) down to the
// row above the prompt, which is on the bottom row.
type msgPage struct {
	lines   []string
	inv     [][]Span // per line, the runs in inverse video (msgRow.inv)
	divider bool
	prompt  string
	wtype   swType
}

// msgArea is nvi's VI_PRIVATE message state (totalcount, linecount,
// lcontinue, mtype, VIP_DIVIDER) plus a virtual copy of the screen rows.
type msgArea struct {
	rows, cols int
	scr        []msgRow

	totalcount, linecount, lcontinue int
	divider                          bool
	mtype                            MessageKind

	// pages are the waits recorded so far; cur is the one being shown. With
	// cur == len(pages) nothing waits: the area is live under the colon line
	// (after ':' at the last prompt, or a filec listing).
	pages []msgPage
	cur   int

	// prompted: the bottom row still has the prompt of a wait that has been
	// answered. The next line goes over it, the area having scrolled already.
	prompted bool

	// afterMsg is a status line to show when the area is dismissed.
	afterMsg string
	// filec marks a file-name completion list, which goes away at the next
	// key (nvi v_txt filec_redraw).
	filec bool
}

func newMsgArea(rows, cols int) *msgArea {
	if rows < 1 {
		rows = 1
	}
	if cols < 2 {
		cols = 2
	}
	return &msgArea{rows: rows, cols: cols, scr: make([]msgRow, rows)}
}

// clone returns a copy of the area, to write in without changing a.
func (a *msgArea) clone() *msgArea {
	c := *a
	c.scr = append([]msgRow(nil), a.scr...)
	c.pages = a.pages[:len(a.pages):len(a.pages)]
	return &c
}

// resized returns the area with what fits of its bottom rows on a screen of
// another size.
func (a *msgArea) resized(rows, cols int) *msgArea {
	c := newMsgArea(rows, cols)
	n := min(len(a.scr), len(c.scr))
	copy(c.scr[len(c.scr)-n:], a.scr[len(a.scr)-n:])
	c.totalcount = min(a.totalcount, c.lastLine())
	c.linecount = min(a.linecount, c.lastLine())
	c.divider = a.divider && a.totalcount == c.totalcount
	c.mtype, c.afterMsg = a.mtype, a.afterMsg
	return c
}

// lastLine is nvi's LASTLINE(sp); maxRows is sp->t_maxrows.
func (a *msgArea) lastLine() int { return a.rows - 1 }
func (a *msgArea) maxRows() int  { return a.rows - 1 }
func (a *msgArea) oneLine() bool { return a.rows == 1 }

// waiting reports whether a continue prompt is on the screen.
func (a *msgArea) waiting() bool { return a.cur < len(a.pages) }

// deleteln deletes screen row r; the rows below move up and the bottom row is
// blank (curses deleteln).
func (a *msgArea) deleteln(r int) {
	copy(a.scr[r:], a.scr[r+1:])
	a.scr[a.lastLine()] = msgRow{kind: mrText}
}

// msgDisplayText is what vs_output puts on the screen for s: a <tab> is one
// space, other control characters are shown as ^X, and C1 control characters
// and raw file bytes as \xNN (KEY_NAME).
func msgDisplayText(s string) string {
	clean := true
	for _, r := range s {
		if (r < 0x20 && r != '\n') || r == 0x7f || isC1(r) || r >= rawByteRuneMin {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\t':
			b.WriteByte(' ')
		case r == '\n':
			b.WriteByte('\n')
		case r < 0x20:
			b.WriteByte('^')
			b.WriteRune(r + '@')
		case r == 0x7f:
			b.WriteString("^?")
		default:
			if nm, ok := hexName(r); ok {
				b.WriteString(string(nm[:]))
				continue
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// MessageText is a message (nvi msgq, msgq_str) as it is written, on the
// screen or on the terminal: nvi's msgq_str puts what the message quotes in
// it through KEY_NAME (common/msg.c msg_print), so a control character, a
// <tab> too, is shown as ^X and never reaches the terminal (D183). Lines of
// output are not messages: a <tab> in one is a blank on vi's screen
// (msgDisplayText), and ex prints them as they are. Text that has been
// through it stays the same.
func MessageText(s string) string {
	return msgDisplayText(strings.ReplaceAll(s, "\t", "^I"))
}

// msgKindText is what the screen shows for s, a message, or a line of
// output (MsgNone).
func msgKindText(s string, kind MessageKind) string {
	if kind == MsgNone {
		return msgDisplayText(s)
	}
	return MessageText(s)
}

// msgColumns returns the screen columns each leading run of rs takes when
// shown as a message (MessageText): col[i] for rs[:i], len(rs)+1 entries.
// A <tab> is the two columns of ^I.
func msgColumns(rs []rune) []int {
	col := make([]int, len(rs)+1)
	for i, r := range rs {
		w := 2
		if r != '\t' {
			w = runeWidth(r, col[i], 8, false)
		}
		col[i+1] = col[i] + w
	}
	return col
}

// msgTail returns the index of the first rune of the shortest tail of rs
// that takes at most w columns (col from msgColumns(rs)).
func msgTail(rs []rune, col []int, w int) int {
	i := len(rs)
	for i > 0 && col[len(rs)]-col[i-1] <= w {
		i--
	}
	return i
}

// msgWidth is the number of screen columns s takes.
func msgWidth(s string) int {
	n := 0
	for _, r := range s {
		n += runeWidth(r, n, 8, false)
	}
	return n
}

// msgFit splits s after as many leading runes as fit in cols columns. At
// least one rune is taken when cols > 0, so a wide character cannot stall.
func msgFit(s string, cols int) (head, rest string) {
	n := 0
	for i, r := range s {
		w := runeWidth(r, n, 8, false)
		if n+w > cols && i > 0 {
			return s[:i], s[i:]
		}
		n += w
	}
	return s, ""
}

// msgCut returns the leading runes of s that fit in cols columns.
func msgCut(s string, cols int) string {
	if cols <= 0 {
		return ""
	}
	h, _ := msgFit(s, cols)
	if msgWidth(h) > cols {
		return ""
	}
	return h
}

// output is nvi's vs_output: write text, which may hold <newline>s, on the
// bottom row, scrolling the area as each new line starts. A line wider than
// the screen continues on the next row (nvi's ex printing wraps its output at
// the screen width, ex_prchars).
func (a *msgArea) output(mtype MessageKind, text string) {
	text = msgKindText(text, mtype)
	openEnd := false
	for text != "" {
		if a.lcontinue >= a.cols {
			a.lcontinue = 0
		}
		seg := text
		nl := strings.IndexByte(text, '\n')
		if nl >= 0 {
			seg = text[:nl]
		}
		seg, _ = msgFit(seg, a.cols-a.lcontinue)

		// The first line is written on the status row. The second draws the
		// divider above the first. A full screen removes the divider. Each
		// new line moves the area up.
		if a.lcontinue == 0 {
			if !a.oneLine() {
				if a.totalcount == 1 {
					a.scr[a.lastLine()-1] = msgRow{text: divideStr, kind: mrDivider}
					a.divider = true
					a.totalcount++
					a.linecount++
				}
				if a.totalcount == a.maxRows() && a.divider {
					a.totalcount--
					a.linecount--
					a.divider = false
				}
			}
			if a.totalcount != 0 && !a.prompted {
				a.scroll(swQuit)
			}
			a.prompted = false
			a.scr[a.lastLine()] = msgRow{kind: mrText}
			a.totalcount++
			a.linecount++
		}
		row := &a.scr[a.lastLine()]
		head := msgCut(row.text, a.lcontinue)
		// The text is written over the row: what was on it past the
		// new text stays (a modeline drawn over a message, D471).
		tail := []rune(row.text)[len([]rune(head)):]
		for w := msgWidth(seg); w > 0 && len(tail) > 0; tail = tail[1:] {
			w -= msgWidth(string(tail[0]))
		}
		row.inv = clipSpans(row.inv, len([]rune(head)))
		row.text = head + seg + string(tail)
		row.kind = mrText
		if mtype == MsgError && seg != "" {
			row.inv = addSpan(row.inv, len([]rune(head)), len([]rune(row.text)))
		}
		a.lcontinue = 0

		text = text[len(seg):]
		openEnd = true
		if strings.HasPrefix(text, "\n") {
			text = text[1:]
			openEnd = false
		}
	}
	// The next message may continue this line.
	if openEnd {
		a.lcontinue = msgWidth(a.scr[a.lastLine()].text)
	}
}

// message is nvi's vs_msg for a vi message (M_INFO, M_ERR): a message that
// does not fit on one line is split at blanks; one that fits after the
// previous message joins it after "; ", otherwise it starts a new line (the
// previous one gets its period). A trailing period of the message itself is
// dropped (see finish for where nvi writes one).
func (a *msgArea) message(mtype MessageKind, line string) {
	line = strings.TrimSuffix(line, "\n")
	padding := 2
	if a.oneLine() {
		padding += len(promptOneLine)
	}
	maxcols := a.cols - 1
	rs := []rune(MessageText(line))
	// col[i] is the number of screen columns rs[:i] takes. nvi measures
	// the message in bytes; govi measures it in columns, so a line of wide
	// characters is split where the screen ends.
	col := msgColumns(rs)
	// fit returns the end of the longest run from s that takes at most w
	// columns, but at least one character.
	fit := func(s, w int) int {
		e := s + 1
		for e < len(rs) && col[e+1]-col[s] <= w {
			e++
		}
		return e
	}
	if a.lcontinue != 0 {
		if col[len(rs)]+a.lcontinue+padding > maxcols {
			a.output(a.mtype, ".\n")
		} else {
			a.output(a.mtype, ";")
			a.output(MsgNone, " ")
		}
	}
	a.mtype = mtype
	isBlank := func(r rune) bool { return r == ' ' || r == '\t' }
	s, n := 0, len(rs)
	for {
		for n > 0 && isBlank(rs[s]) {
			s++
			n--
		}
		if n == 0 {
			break
		}
		if maxcols-a.lcontinue <= 0 {
			a.output(MsgNone, "\n")
		}
		var e, t int
		if col[s+n]-col[s]+a.lcontinue > maxcols {
			e = fit(s, maxcols-a.lcontinue)
			for e > s && e < len(rs) && !isBlank(rs[e]) {
				e--
			}
			if e == s {
				e = fit(s, maxcols-a.lcontinue)
				t = e
			} else {
				t = e
				for isBlank(rs[e-1]) {
					e--
				}
			}
		} else {
			e = s + n
			t = e
		}
		n -= t - s
		// A final period is dropped so that messages can be joined; the line
		// gets one back only when a colon command ends with it unfinished
		// (vs_ex_resolve) or a later message needs a new line.
		if n == 0 && e-s > 1 && rs[e-1] == '.' {
			e--
		}
		a.output(mtype, string(rs[s:e]))
		if n != 0 {
			a.output(MsgNone, "\n")
		}
		s = t
	}
}

// modeline is nvi's vs_modeline written on the bottom row while a message
// is on it: the refresh of a new split screen whose file's opening wrote
// messages (D471). The line is cleared after the modeline text, and the
// message line it covers keeps its place, so the next message's separator
// lands where the covered text ended.
func (a *msgArea) modeline(text string) {
	if a.totalcount == 0 {
		return
	}
	text = MessageText(text)
	if w := msgWidth(text); w < a.lcontinue {
		text += strings.Repeat(" ", a.lcontinue-w)
	}
	a.scr[a.lastLine()] = msgRow{text: text, kind: mrText}
}

// show writes a queued message, or a line of output (MsgNone), which nvi
// writes as it is (vs_msg M_NONE).
func (a *msgArea) show(m queuedMsg) {
	if m.kind == MsgNone {
		a.output(MsgNone, m.text+"\n")
		return
	}
	a.message(m.kind, m.text)
}

// finish is the start of nvi's vs_ex_resolve: a message line a colon
// command left unfinished gets its period, and the next output starts a new
// line.
func (a *msgArea) finish() {
	if a.lcontinue != 0 {
		a.output(a.mtype, ".")
	}
	a.lcontinue = 0
	a.mtype = MsgNone
}

// The trailing period of a message (D192). nvi's message texts mostly have
// none; its vi screen adds one where a colon command's last message ends
// (vi/vs_msg.c vs_ex_resolve) and where a message line is followed by one
// that needs a new line (vs_msg), and drops one the text ends with when it
// writes a message (vs_msg), so that messages can be joined with "; ". Ex
// mode, batch scripts and the output printed before the screen starts
// (-c, the startup files) show the text as it is (vs_msg SC_EX).

// msgDropPeriod is a message as nvi's vs_msg writes it: without a final
// period, unless the text is the period alone.
func msgDropPeriod(m string) string {
	if len(m) > 1 && strings.HasSuffix(m, ".") {
		return m[:len(m)-1]
	}
	return m
}

// colonMsgText is a single message a colon command left, as it stays on the
// status row: its period dropped by vs_msg and written back by
// vs_ex_resolve.
func colonMsgText(m string) string {
	return msgDropPeriod(m) + "."
}

// scroll is nvi's vs_scroll: move the area up a row (deleting the screen row
// above the output, or the top row once the area fills the screen), then wait
// if the screen is full of new output or the caller asks to.
func (a *msgArea) scroll(wtype swType) {
	if !a.oneLine() {
		r := 0
		if a.totalcount < a.rows {
			r = a.lastLine() - a.totalcount
		}
		a.deleteln(r)
	}
	if wtype == swQuit && a.linecount < a.maxRows() {
		return
	}
	a.wait(wtype)
}

// wait is nvi's vs_wait: record the screen as a page with the continue prompt
// on the bottom row.
func (a *msgArea) wait(wtype swType) {
	prompt := promptContinue
	switch {
	case a.oneLine():
		prompt = promptOneLine
	case wtype == swQuit:
		prompt = promptMorePages
	case wtype == swEx:
		prompt = promptLastPage
	}
	pg := msgPage{prompt: prompt, wtype: wtype}
	pg.lines, pg.inv, pg.divider = a.block()
	a.pages = append(a.pages, pg)
	a.scr[a.lastLine()] = msgRow{text: prompt, kind: mrText}
	a.totalcount++
	a.linecount = 0
}

// block returns the rows the area covers above the bottom row: the divider
// (reported by the flag, not as a line) and the lines below it, with the runs
// of each that are error messages.
func (a *msgArea) block() (lines []string, inv [][]Span, divider bool) {
	k := 0
	for k < a.lastLine() && a.scr[k].kind == mrScreen {
		k++
	}
	if k < a.lastLine() && a.scr[k].kind == mrDivider {
		divider = true
		k++
	}
	lines = []string{}
	for ; k < a.lastLine(); k++ {
		lines = append(lines, a.scr[k].text)
		inv = append(inv, a.scr[k].inv)
	}
	return lines, inv, divider
}

// clipSpans returns the runs of spans that lie before rune n, cut at n.
func clipSpans(spans []Span, n int) []Span {
	var out []Span
	for _, sp := range spans {
		if sp.Start >= n {
			continue
		}
		if sp.End > n {
			sp.End = n
		}
		out = append(out, sp)
	}
	return out
}

// addSpan adds the inverse run [start, end) to spans, joining it to a run
// that ends where it starts.
func addSpan(spans []Span, start, end int) []Span {
	if start >= end {
		return spans
	}
	if n := len(spans); n > 0 && spans[n-1].End == start {
		spans = append(spans[:n-1:n-1], Span{Start: spans[n-1].Start, End: end, Style: StyleReverse})
		return spans
	}
	return append(spans[:len(spans):len(spans)], Span{Start: start, End: end, Style: StyleReverse})
}

// setColonRow puts the text of the colon command line on the bottom row of a
// live area: nvi reads the command there, and it scrolls up with the output.
func (a *msgArea) setColonRow(line string) {
	a.scr[a.lastLine()] = msgRow{text: msgDisplayText(line), kind: mrText}
	a.lcontinue = 0
}

// --- engine side ---

// msgAreaFor returns the screen's live message area, starting one when there
// is none. The area is the screen's own rows, its status row the bottom one:
// in a split screen nvi writes the output inside the screen that ran the
// command (vs_output and vs_scroll work in the screen's rows).
func (e *Engine) msgAreaFor(s *screen) *msgArea {
	if s.marea == nil {
		s.marea = e.newScreenArea(s)
	}
	return s.marea
}

// newScreenArea returns an empty message area for s.
func (e *Engine) newScreenArea(s *screen) *msgArea { return newMsgArea(e.screenAreaSize(s)) }

// screenAreaSize is the size of s's message area.
func (e *Engine) screenAreaSize(s *screen) (rows, cols int) {
	rows, cols = s.rows+1, s.cols
	if s.rows < 1 {
		rows = e.termH
	}
	if cols < 1 {
		cols = e.termCols
	}
	return max(rows, 1), max(cols, 2)
}

// msgCols is the width of the screen's message area (nvi sp->cols).
func (e *Engine) msgCols(s *screen) int {
	if s.cols > 0 {
		return s.cols
	}
	return e.termCols
}

// msgFits reports whether msg can stay on the status row by itself: nvi
// splits a message longer than the screen width less one (vs_msg maxcols).
func (e *Engine) msgFits(msg string) bool {
	cols := e.msgCols(e.scr)
	if cols < 1 {
		return true
	}
	return msgWidth(MessageText(msg)) <= cols-1
}

// exResolve is nvi's vs_ex_resolve, run when a command typed on the colon
// line is done: the command's output (pendingOutput) and messages go through
// the message area; one line stays on the status row, more end with a
// continue prompt. wtype is the prompt for the last wait: swPlain when the
// command switched files or screens (the user cannot go on with more ex
// commands), else swEx.
func (e *Engine) exResolve(start *screen, wtype swType) {
	s := e.scr
	e.exResolved = ""
	status := ""
	defer func() {
		if e.scr.marea == nil {
			e.exResolved = e.scr.msg
			if status != "" {
				e.statusRow = e.scr.msg
			}
		}
	}()
	out := start.pendingOutput
	var open []queuedMsg
	if s != start {
		out = append(append([]string(nil), out...), s.pendingOutput...)
		open, s.openMsgs = s.openMsgs, nil
	}
	msgs := e.msgQueue
	e.msgQueue = nil
	switch {
	case s.msg == "":
	case s.msg == e.statusMsg:
		status = s.msg
	case s.msgKind == MsgNone && len(msgs) == 0:
		// A line of output (printLine): no period.
		out = append(append([]string(nil), out...), s.msg)
	default:
		msgs = append(msgs, queuedMsg{text: s.msg, kind: s.msgKind})
	}
	// A file entered earlier on a '|' line keeps its status line when a
	// later command's message replaced it: nvi shows it last, whatever
	// came after (vs_resolve, SC_STATUS). After a switch to a new screen
	// nvi runs the rest of the line there, and the new screen shows its
	// status line only when the rest wrote nothing.
	switch {
	case s == start && status == "" && e.statusMsg != "":
		status = e.statusMsg
	case s != start && (len(out) > 0 || len(msgs) > 0):
		status = ""
	}
	e.statusMsg = ""
	waitYes := e.exWaitYes
	e.exWaitYes = false
	exWrote := e.exWrote
	e.exWrote = false
	after := e.outAfterMsgs
	e.outAfterMsgs = nil
	if len(after) > 0 && len(msgs) == 0 {
		out, after = append(out, after...), nil
	}

	items := placeMsgs(start, out, msgs)
	if s != start {
		start.pendingOutput = nil
	}
	if len(open) > 0 {
		e.resolveOpenMsgs(s, open, items, after, status)
		return
	}

	// The common cases need no area: nothing, a single message that fits,
	// or a single short line of output, which stays on the status row.
	if s.marea == nil && !waitYes && !exWrote && status == "" && len(after) == 0 {
		switch {
		case len(out) == 0 && len(msgs) == 0:
			return
		case len(out) == 0 && len(msgs) == 1 && msgs[0].kind != MsgNone && e.msgFits(msgDropPeriod(msgs[0].text)):
			s.msg, s.msgKind = colonMsgText(msgs[0].text), msgs[0].kind
			return
		case len(out) == 1 && len(msgs) == 0 && msgWidth(msgDisplayText(out[0])) <= e.msgCols(s):
			s.msg, s.msgKind = msgDisplayText(out[0]), MsgInfo
			s.pendingOutput = nil
			return
		}
	}
	a := e.msgAreaFor(s)
	first := len(a.pages)
	for _, m := range items {
		if exWrote {
			// Written on the ex screen: as it is (vs_msg SC_SCR_EXWROTE).
			a.output(m.kind, m.text+"\n")
			continue
		}
		a.show(m)
	}
	for _, l := range after {
		a.output(MsgNone, l+"\n")
	}
	// vs_ex_resolve: the partial line is finished; with fewer than two lines
	// and no wait asked for, nothing waits.
	a.finish()
	if !waitYes && a.totalcount < 2 {
		if status != "" {
			// The new file's status line (nvi vs_resolve, SC_STATUS).
			if a.totalcount == 0 {
				s.marea = nil
				s.msg = e.truncStatus(status)
				return
			}
			a.message(MsgInfo, e.truncStatus(status))
			a.lcontinue = 0
			if a.totalcount >= 2 {
				a.scroll(swPlain)
				e.showArea(s, first)
				return
			}
		}
		e.areaToStatusRow(s)
		return
	}
	a.scroll(wtype)
	// A new file's status line is shown once the output is dismissed.
	a.afterMsg = status
	e.showArea(s, first)
}

// resolveOpenMsgs is exResolve for a new split screen whose file's opening
// wrote messages (screen.openMsgs). nvi writes them in the new screen as
// the file is opened, before the screen is painted (its rows still show
// the old text, screen.stale). The refresh after the command then draws
// the screen's modeline over the last message line and shows the file's
// status line, and waits for a key when the messages took more than one
// line (vs_refresh, vs_resolve).
func (e *Engine) resolveOpenMsgs(s *screen, open, items []queuedMsg, after []string, status string) {
	ml := screenView{view: view{s: s}, split: true}.modeline()
	a := e.msgAreaFor(s)
	first := len(a.pages)
	for _, m := range open {
		// An error shows without inverse video here in nvi, and so does
		// the period after it (seen on its screen; the new screen's
		// curses subwindow, cl_split, loses the standout attribute).
		if m.kind == MsgError {
			m.kind = MsgInfo
		}
		a.show(m)
	}
	for _, m := range items {
		a.show(m)
	}
	for _, l := range after {
		a.output(MsgNone, l+"\n")
	}
	if !s.keepOpenMsgs {
		a.modeline(ml)
	}
	s.keepOpenMsgs = false
	if status != "" {
		a.message(MsgInfo, e.truncStatus(status))
	}
	a.lcontinue = 0
	if a.totalcount < 2 {
		e.areaToStatusRow(s)
		e.releaseHeldStatus(s)
		s.stale = nil
		return
	}
	a.scroll(swPlain)
	e.showArea(s, first)
}

// releaseHeldStatus shows the status lines held behind s's open-time
// messages (screen.heldStatus).
func (e *Engine) releaseHeldStatus(s *screen) {
	for _, p := range s.heldStatus {
		e.setStatusMsg(p)
	}
	s.heldStatus = nil
}

// viResolve is nvi's vs_resolve for a message a vi command left: one longer
// than the screen is split over several lines, which end with "Press any key
// to continue". The new-file status line is cut to fit instead (msgq_status
// MSTAT_TRUNCATE).
func (e *Engine) viResolve() {
	s := e.scr
	if len(e.msgQueue) > 0 && s.marea == nil && s.mode == ModeCommand {
		e.viResolveQueue()
		return
	}
	if s.marea != nil || s.msg == "" || s.mode != ModeCommand {
		return
	}
	if s.msg == e.statusMsg {
		e.statusMsg = ""
		s.msg = e.truncStatus(s.msg)
		return
	}
	// What a colon command left on the status row is final: a line of ex
	// output as wide as the screen stays there (nvi vs_output wraps at
	// sp->cols, only vi messages at cols-1), D394.
	if resolved := e.exResolved; resolved != "" {
		e.exResolved = ""
		if s.msg == resolved {
			return
		}
	}
	// A vi command's message is written without a final period (vs_msg);
	// the one a colon command left already has the period vs_ex_resolve
	// gives it.
	if s.msg != e.colonMsg && s.msgKind != MsgNone {
		s.msg = msgDropPeriod(s.msg)
	}
	if e.msgFits(s.msg) {
		return
	}
	a := e.msgAreaFor(s)
	a.message(s.msgKind, s.msg)
	if a.totalcount < 2 {
		e.areaToStatusRow(s)
		return
	}
	a.scroll(swPlain)
	e.showArea(s, 0)
}

// viResolveQueue shows the messages a vi command queued ahead of its last
// one (or ahead of the status line of a file it entered), the way nvi's
// vs_msg shows each queued message: joined with "; " while they fit on the
// status row, else as lines ending with "Press any key to continue".
func (e *Engine) viResolveQueue() {
	s := e.scr
	msgs := e.msgQueue
	e.msgQueue = nil
	status := ""
	switch {
	case s.msg != "" && s.msg == e.statusMsg:
		status = s.msg
	case s.msg != "":
		msgs = append(msgs, queuedMsg{text: s.msg, kind: s.msgKind})
	}
	e.statusMsg = ""
	a := e.msgAreaFor(s)
	for _, m := range msgs {
		a.show(m)
	}
	if status != "" {
		a.message(MsgInfo, e.truncStatus(status))
	}
	a.lcontinue = 0
	if a.totalcount < 2 {
		e.areaToStatusRow(s)
		return
	}
	a.scroll(swPlain)
	e.showArea(s, 0)
}

// areaToStatusRow ends an area that holds at most the status row: its line
// becomes the message.
func (e *Engine) areaToStatusRow(s *screen) {
	a := s.marea
	s.marea = nil
	s.pendingOutput = nil
	if a == nil || a.totalcount == 0 {
		return
	}
	r := a.scr[a.lastLine()]
	s.msg, s.msgKind = r.text, MsgInfo
	if len(r.inv) > 0 {
		s.msgKind = MsgError
	}
	s.msgInv, s.msgInvText = r.inv, r.text
}

// showArea starts showing the area's pages from page first on.
func (e *Engine) showArea(s *screen, first int) {
	a := s.marea
	a.cur = first
	if !a.waiting() {
		e.dismissArea(s)
	}
}

// dismissArea ends the message area: the screen is repainted.
func (e *Engine) dismissArea(s *screen) {
	after := ""
	if s.marea != nil {
		after = s.marea.afterMsg
	}
	s.marea = nil
	s.stale = nil
	s.pendingOutput = nil
	s.msg, s.msgKind = "", MsgNone
	if after != "" {
		s.msg, s.msgKind = e.truncStatus(after), MsgInfo
	}
	e.releaseHeldStatus(s)
	e.redrawRequested = true
}

// truncStatus cuts a file status line that is wider than the screen from the
// front, as nvi's msgq_status does with MSTAT_TRUNCATE: at a '/' in the file
// name when the rest then fits in cols-3, else keeping the last cols-6
// columns after "... ".
func (e *Engine) truncStatus(msg string) string {
	cols := e.termCols
	if cols < 1 {
		cols = e.scr.cols
	}
	rs := []rune(msg)
	// nvi counts the trailing <newline> in the length. It counts bytes;
	// govi counts screen columns, so wide characters fit the screen.
	col := msgColumns(rs)
	if cols < 8 || col[len(rs)]+1 <= cols {
		return msg
	}
	np := strings.Index(msg, ": ")
	if np < 0 {
		np = len(msg)
	}
	np = len([]rune(msg[:np]))
	end := col[len(rs)] + 1
	for i := 0; i < np; i++ {
		if rs[i] == '/' && end-col[i] <= cols-3 {
			return "..." + string(rs[i:])
		}
	}
	return "... " + string(rs[msgTail(rs, col, cols-6):])
}

// queuedMsg is a message kept while a later one is set (nvi queues every
// message; govi keeps one in screen.msg).
type queuedMsg struct {
	text string
	kind MessageKind
	// at, for a message kept by keepBarMsg, is where it goes in the
	// command line's output: before line after of what at printed. A
	// message without a place (at nil) follows all the output.
	at    *screen
	after int
}

// placeMsgs puts the output of a command line (out: what start printed,
// then what s did) and its messages in the order nvi writes them: a message
// with a place goes ahead of the output printed after it (":=|p", D127), the
// others follow the output.
func placeMsgs(start *screen, out []string, msgs []queuedMsg) []queuedMsg {
	items := make([]queuedMsg, 0, len(out)+len(msgs))
	n := 0
	lines := func(to int) {
		for ; n < min(to, len(out)); n++ {
			items = append(items, queuedMsg{text: out[n]})
		}
	}
	for _, m := range msgs {
		to := len(out)
		if m.at != nil {
			to = m.after
			if m.at != start {
				to += len(start.pendingOutput)
			}
		}
		lines(to)
		items = append(items, m)
	}
	lines(len(out))
	return items
}

// queueMsg keeps the current message so that a later one does not replace
// it: both are shown, as nvi shows every message.
func (e *Engine) queueMsg() {
	if s := e.scr; s.msg != "" {
		e.msgQueue = append(e.msgQueue, queuedMsg{text: s.msg, kind: s.msgKind})
		s.msg, s.msgKind = "", MsgNone
	}
}

// areaKey handles a key while the message area waits at a prompt (nvi
// vs_wait). It returns true when the key was taken.
func (e *Engine) areaKey(ev Event) bool {
	s := e.scr
	a := s.marea
	if a == nil || !a.waiting() {
		return false
	}
	r, ok := overlayKey(ev)
	if !ok {
		return false
	}
	if k, isKey := ev.(KeyEvent); isKey && colonInterrupt(k) {
		r = 0x03
	}
	e.answerArea(r)
	if e.scr.marea == nil {
		e.scr.scrollToCursor() // held back while the area was up
	}
	e.fe.Render(e.curView(), ChangeSet{Full: true})
	return true
}

// answerQueued answers the prompt a colon command ended with from the keys
// the editor already has queued, the rest of the map or @ buffer that typed
// the command, as nvi's vs_wait takes its key from the input queue: with
// "map X :1,30p^Mjj" the first j answers and the second moves. A command that
// failed has thrown those keys away.
func (e *Engine) answerQueued() {
	for a := e.scr.marea; a != nil && a.waiting() && !e.flushMapped; a = e.scr.marea {
		r, ok := e.takeQueuedKey()
		if !ok {
			return
		}
		if !e.keysWaiting() {
			e.mappedNext = false
		}
		e.answerArea(r)
	}
}

// answerArea acts on r, the key that answers the prompt on the screen.
func (e *Engine) answerArea(r rune) {
	s := e.scr
	a := s.marea
	pg := a.pages[a.cur]
	a.cur++
	quit := pg.wtype == swQuit && (r == 'q' || r == 0x03)
	if quit {
		// q (or an interrupt) ends the output (nvi vs_wait CH_QUIT). A
		// cscope find paused on this page drops its connection: nvi's
		// parse keeps reading after q, and a child that writes forever
		// never returns (D469).
		e.abortCscopeRead()
	}
	switch {
	case quit:
		e.interruptArea(s)
	case a.waiting():
		// The next screenful.
	case pg.wtype == swEx && r == ':':
		// Another ex command: the output stays, and the command line is
		// read on the bottom row (vs_ex_resolve continuep).
		s.pendingOutput = nil
		s.msg, s.msgKind = "", MsgNone
		e.enterCmdline(':')
	case pg.wtype == swEx && r == 0x03 && e.cscopeCont == nil:
		// An interrupt at the last prompt of an ex command: the vi loop
		// says so (vs_wait sets G_INTERRUPTED, vi.c gc_err_noflush).
		e.interruptArea(s)
	case e.cscopeCont != nil && pg.wtype == swQuit:
		// The key continues the find: another screenful, or the count
		// line and the rest of the query (D469).
		e.resumeCscope(s)
	default:
		e.dismissArea(s)
	}
}

// interruptArea ends the message area with "Interrupted", which a report
// that waited for the area joins.
func (e *Engine) interruptArea(s *screen) {
	e.dismissArea(s)
	rpt := s.msg
	s.msg, s.msgKind = "Interrupted", MsgError
	if rpt != "" {
		e.joinReport(rpt)
	}
}

// areaPage returns what the frontends draw for the area: the rows above the
// bottom row, whether the first is the divider, and the prompt ("" when the
// colon line is on the bottom row).
func (s *screen) areaPage() (lines []string, divider bool, prompt string) {
	lines, _, divider, prompt = s.areaPageInv()
	return lines, divider, prompt
}

// areaPageInv is areaPage with the runs of each line that are error
// messages.
func (s *screen) areaPageInv() (lines []string, inv [][]Span, divider bool, prompt string) {
	a := s.marea
	if a == nil {
		return nil, nil, false, ""
	}
	if a.waiting() {
		pg := a.pages[a.cur]
		return pg.lines, pg.inv, pg.divider, pg.prompt
	}
	lines, inv, divider = a.block()
	return lines, inv, divider, ""
}
