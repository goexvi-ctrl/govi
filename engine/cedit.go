package engine

import (
	"slices"

	"govi/engine/buffer"
	"govi/engine/undo"
)

// Command-line history (nvi's cedit option, vi/v_ex.c). While cedit is set,
// every command entered at the vi ':' prompt is appended to a hidden buffer;
// typing the cedit character at the prompt opens that buffer in a small vi
// window where <CR> executes the current line (v_ecl). govi does the same for
// the searches entered at the / and ? prompts, with a history of their own
// (D601). A history is engine-wide and survives window close, like nvi's
// per-window ccl_sp screen holding a permanent reference to its EXF.

// cmdHistory is the lines entered at a prompt, oldest first, each with its
// prompt character in front. store is nil until the first use. nvi backs it
// with an unnamed temp file with recovery turned off (F_RCV_ON cleared); govi
// uses a plain in-memory store, which the recovery code already ignores (no
// file name).
type cmdHistory struct {
	store buffer.LineStore
	log   *undo.Log
}

// init creates the history's buffer if need be (nvi v_ecl_init).
func (h *cmdHistory) init() {
	if h.store == nil {
		h.store = buffer.New()
		h.log = undo.New(h.store)
	}
}

// add appends entry (nvi v_ecl_log), unless the last line is the same.
func (h *cmdHistory) add(entry string) {
	h.init()
	last := h.store.Lines()
	if last > 0 {
		if prev, err := h.store.Get(last); err == nil && string(prev) == entry {
			return
		}
	}
	// Append through the undo log so the edit generation advances (the
	// comedit window's display cache keys on it) and the append is undoable
	// in the window, as nvi's logged db_append is.
	h.log.Append(last, []rune(entry))
}

// lines returns the history as text, for a session.
func (h *cmdHistory) lines() []string {
	if h.store == nil {
		return nil
	}
	var out []string
	for i := int64(1); i <= h.store.Lines(); i++ {
		line, err := h.store.Get(i)
		if err != nil {
			break
		}
		out = append(out, string(line))
	}
	return out
}

// restore appends a session's lines.
func (h *cmdHistory) restore(lines []string) {
	for _, line := range lines {
		h.init()
		h.log.Append(h.store.Lines(), []rune(line))
	}
}

// ceditWindow is the state of a comedit window.
type ceditWindow struct {
	parent *screen // the screen that opened it (nvi sp->ccl_parent)
	// prompt is the prompt it was opened at. At / and ?, op is the operator
	// that was waiting for the search.
	prompt rune
	op     searchOperator
}

// searchOperator is an operator whose motion is a search (d/pat), put aside
// while the search is chosen in the comedit window.
type searchOperator struct {
	op        rune // 0 = none
	reg       rune
	count     int
	start     Pos
	rec       []KeyEvent // the keys typed for it, which '.' repeats
	recMapped bool
}

// takeSearchOperator takes the operator waiting for the search line, if any.
func (m *vimode) takeSearchOperator() searchOperator {
	o := searchOperator{
		op: m.searchOp, reg: m.searchOpReg, count: m.searchOpCount, start: m.searchStart,
		rec: slices.Clone(m.rec), recMapped: m.recMapped,
	}
	m.searchOp = 0
	return o
}

// putSearchOperator makes o wait for the search line again.
func (m *vimode) putSearchOperator(o searchOperator) {
	m.searchOp, m.searchOpReg, m.searchOpCount, m.searchStart = o.op, o.reg, o.count, o.start
	if o.op != 0 {
		m.rec, m.recMapped = o.rec, o.recMapped
	}
}

// ceditLog appends one colon command to the history (nvi v_ecl_log). line is
// the command as typed, without the prompt; the stored line includes the
// leading ':' because nvi's v_tcmd keeps the prompt character at lb[0] and
// v_ecl_log appends the buffer whole (the ex parser strips it again on
// execution). Callers gate on the cedit option being set (as v_ex does);
// logging happens before execution, so failing commands are logged too.
func (e *Engine) ceditLog(line string) {
	// Don't log colon commands typed inside the comedit window itself (nvi
	// v_ecl_log returns early when sp->ep == ccl_sp->ep).
	if e.scr.comedit {
		return
	}
	e.colonHist.add(":" + line)
}

// ceditLogSearch is ceditLog for a search typed at the / or ? prompt. An empty
// one, which repeats the last search, is not kept, and neither is a search of
// the search history itself: it would add the line it then finds.
func (e *Engine) ceditLogSearch(prompt rune, line string) {
	if line == "" || e.searchHist.store != nil && e.scr.store == e.searchHist.store {
		return
	}
	e.searchHist.add(string(prompt) + line)
}

// ceditAtSearch reports whether the cedit character works at the / and ?
// prompts: not if it is a key that runs the search there.
func (e *Engine) ceditAtSearch() bool {
	ce := e.scr.opts.Str("cedit")
	return ce != "" && ce[0] != 0x1b && ce[0] != '\r' && ce[0] != '\n'
}

// ceditTriggerKey reports whether ev is the cedit trigger character.
func (e *Engine) ceditTriggerKey(ev KeyEvent) bool { return isOptKey(e.scr.opts.Str("cedit"), ev) }

// isOptKey reports whether ev is the character an option names, the first one
// of val: the value of cedit or filec. A control character comes as the
// character or as the letter with ModCtrl, and some as a key of their own: an
// <escape>, a <tab>, a <carriage-return> and a ^H.
func isOptKey(val string, ev KeyEvent) bool {
	if val == "" {
		return false
	}
	ch := rune(val[0])
	if r, ok := ctrlRune(ev); ok {
		return r == ch
	}
	switch ev.Key {
	case KeyNone:
		return ev.Rune == ch
	case KeyEscape:
		return ch == 0x1b
	case KeyTab:
		return ch == '\t'
	case KeyEnter:
		return ch == '\r'
	case KeyBackspace:
		return ch == '\b'
	}
	return false
}

// ceditOpen opens the command-line edit window (nvi v_ecl) for the history of
// prompt: a small split screen below the current one, attached to the shared
// history buffer, cursor on the last line.
func (e *Engine) ceditOpen(prompt rune) {
	h := &e.colonHist
	win := ceditWindow{parent: e.scr, prompt: prompt}
	if prompt != ':' {
		h = &e.searchHist
		win.op = e.vi.takeSearchOperator()
	}
	h.init()
	ns := e.newSiblingScreen()
	// The window shows the history buffer: its own file state over the
	// shared history store and log (the fresh sibling file is dropped).
	attachExf(ns, &exf{store: h.store, log: h.log, marks: ns.marks})
	ns.comedit, ns.ccl = true, win
	ns.cursor = Pos{Line: max(h.store.Lines(), 1), Col: 0}
	if err := e.splitHorizCcl(ns); err != nil {
		e.scr.msg, e.scr.msgKind = err.Error(), MsgError
		return
	}
	// Both screens get the transient status line, as after any split.
	e.setStatusMsg(win.parent)
	e.setStatusMsg(ns)
}

// ceditExec runs the history line under the cursor in the originating screen
// and closes the window (nvi v_ecl_exec, reached from v_cr).
func (e *Engine) ceditExec() {
	s := e.scr
	win := s.ccl
	if s.store.Lines() == 0 {
		// nvi v_emsg VIM_EMPTY (M_BERR).
		e.viBerr("The file is empty")
		return
	}
	line := string(s.lineRunes(s.cursor.Line))
	if len(line) == 0 {
		// nvi v_ecl_exec: M_BERR.
		if win.prompt == ':' {
			e.viBerr("No ex command to execute")
		} else {
			e.viBerr("No search to run")
		}
		return
	}
	e.ceditClose()
	if win.prompt != ':' {
		e.ceditSearch(win, line)
		return
	}
	// The command runs in the parent's context; the ex parser strips the
	// stored leading ':'. The execution itself is not re-logged (nvi pushes
	// via ex_run_str, which bypasses v_ex's logging).
	e.runColon(trimExBlanks(line))
}

// ceditSearch runs a line of the search history as if it had been typed at
// the prompt. Its first character is the prompt; if that was edited away, it
// is the one the window was opened at.
func (e *Engine) ceditSearch(win ceditWindow, line string) {
	prompt := win.prompt
	if line[0] == '/' || line[0] == '?' {
		prompt, line = rune(line[0]), line[1:]
	}
	dir := searchFwd
	if prompt == '?' {
		dir = searchBack
	}
	if e.scr == win.parent {
		e.vi.putSearchOperator(win.op)
	}
	if err := e.runSearchLine(line, dir); err != nil {
		e.scr.msg, e.scr.msgKind = err.Error(), MsgError
	}
}

// ceditClose closes the comedit window, folding its space back and focusing
// the originating screen (nvi returns to ccl_parent, not to a geometric
// neighbor). If the parent was itself closed while the window was open, the
// focus stays on the screen the discard chose.
func (e *Engine) ceditClose() {
	parent := e.scr.ccl.parent
	e.discardCurrentScreen(false)
	if i := slices.Index(e.screens, parent); i >= 0 {
		e.setCur(i)
	}
}
