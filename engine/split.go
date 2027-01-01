package engine

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"govi/engine/buffer"
	"govi/engine/undo"
)

// Split-screen support. This mirrors nvi's multi-window subsystem (vi/vs_split.c,
// vi/v_screen.c). Screens are stacked in the display and kept sorted by their
// row/column offset; the active screen is e.screens[e.cur] (== e.scr). Registers
// and maps are shared across split screens (nvi keeps them in the WIN/GS); each
// screen has its own buffer, marks, cursor, viewport, and a copied set of
// options.

// setCur makes screen i the active one, keeping e.scr in step.
func (e *Engine) setCur(i int) {
	if i < 0 || i >= len(e.screens) {
		return
	}
	e.cur = i
	e.scr = e.screens[i]
}

// newSiblingScreen creates an empty screen that shares the active screen's
// registers and maps and copies its options and alternate file name (nvi
// copies the option array and alt_name to a new screen but shares cut buffers
// and the map sequences). Geometry is filled in later by splitHoriz; the
// buffer is filled in by the caller.
func (e *Engine) newSiblingScreen() *screen {
	parent := e.scr
	ns := &screen{
		regs:          parent.regs, // shared cut buffers (nvi WIN cutq)
		maps:          parent.maps, // shared maps (nvi GS seq); struct of maps
		opts:          parent.opts.clone(),
		cursor:        Pos{Line: 1, Col: 0},
		top:           1,
		mode:          ModeCommand,
		showModeLabel: "Command",
		// nvi screen_init copies the alternate file name, the tag stack,
		// the current tag group and the last tag (ex_tag_copy).
		altFile:     parent.altFile,
		tagStack:    append([]tagLoc(nil), parent.tagStack...),
		tagMatches:  parent.tagMatches,
		tagMatchIdx: parent.tagMatchIdx,
		lastTag:     parent.lastTag,
	}
	attachExf(ns, newExf(buffer.New(), ""))
	return ns
}

// splitHoriz divides the active screen in half and places ns (already loaded
// with its buffer and cursor) in the freed half, then makes ns the active
// screen. It follows vi/vs_split.c: half = total/2; if the cursor is in the
// bottom half of the current screen the new screen takes the top, otherwise the
// current screen keeps the top and the new screen takes the bottom. In govi a
// screen's display height is rows+1 (text rows plus its own status row).
func (e *Engine) splitHoriz(ns *screen) error { return e.vsSplit(ns, false) }

// splitHorizCcl is the colon command-line window form (nvi vs_split ccl=1):
// the new screen always opens below and its height is capped small.
func (e *Engine) splitHorizCcl(ns *screen) error { return e.vsSplit(ns, true) }

func (e *Engine) vsSplit(ns *screen, ccl bool) error {
	s := e.scr
	disp := s.rows + 1 // total display rows of the screen being split
	if disp < 4 {
		return fmt.Errorf("Screen must be larger than %d lines to split", 3)
	}
	half := disp / 2
	if ccl && half > 6 {
		half = 6 // nvi vs_split caps the ccl window at 6 rows
	}

	// 0-based screen row of the cursor within the current screen. A ccl
	// window never takes the top (nvi: splitup = !ccl && ...).
	curRow := -1 // nvi: a cursor off the map counts as row 0
	if i, ok := s.smCursor(s.smap()); ok {
		curRow = i
	}
	splitup := !ccl && curRow+1 >= half // cursor is in the bottom half

	ns.cols = s.cols
	ns.coff = s.coff
	if splitup {
		// New screen takes the top (disp-half rows); old becomes the bottom.
		ns.rows = (disp - half) - 1
		ns.roff = s.roff
		s.rows = half - 1
		s.roff += disp - half
		// The old screen keeps the lower part of what it showed: nvi
		// shifts its map down by the new screen's rows ("shift the map
		// down to match on-screen text"); the refresh then brings the
		// cursor back on the screen as for any move (D255).
		a, _ := s.advanceRows(s.hmap(), disp-half)
		s.setHmap(a)
	} else {
		// Old screen keeps the top (disp-half rows); new takes the bottom.
		s.rows = (disp - half) - 1
		ns.rows = half - 1
		ns.roff = s.roff + (disp - half)
	}

	for _, sc := range []*screen{s, ns} {
		sc.mapRows = sc.rows
		sc.minMapRows = sc.rows
		sc.defScroll = splitScroll(sc.rows)
		sc.clampCursor()
		sc.scrollToCursor()
	}

	e.insertScreen(ns) // sorts the screen list and focuses ns
	return nil
}

// vsplitVert divides the active screen vertically, placing ns (already loaded
// with its buffer) in a new screen to the right and making it active. It follows
// vi/vs_split.c vs_vsplit: the screen is split in half by columns with one column
// sacrificed as a divider, and the new screen always goes to the right.
func (e *Engine) vsplitVert(ns *screen) error {
	s := e.scr
	if s.cols/2 <= minScreenCols {
		return fmt.Errorf("Screen must be larger than %d columns to split", minScreenCols*2)
	}
	cols := s.cols / 2
	ns.cols = s.cols - cols - 1 // right part, less the divider column
	ns.coff = s.coff + cols + 1
	ns.roff = s.roff
	ns.rows = s.rows
	s.cols = cols // left part
	s.cursor.Col = 0

	// nvi vs_vsplit: the new screen takes the parent's ^D/^U size; the
	// parent keeps its own.
	ns.defScroll = s.defScroll
	for _, sc := range []*screen{s, ns} {
		sc.mapRows = sc.rows
		sc.minMapRows = sc.rows
		sc.clampCursor()
		sc.scrollToCursor()
	}
	e.insertScreen(ns)
	return nil
}

// splitScroll is the ^D/^U size nvi gives a screen whose height a split,
// join or swap set (vs_split, vs_join, vs_swap: defscroll = t_maxrows / 2,
// at least 1). An unsplit screen uses (window + 1) / 2 instead (halfPage).
func splitScroll(rows int) int {
	if rows/2 < 1 {
		return 1
	}
	return rows / 2
}

// minScreenCols mirrors nvi's MINIMUM_SCREEN_COLS: a vertical split needs each
// half to be wider than this.
const minScreenCols = 20

// insertScreen adds ns to the displayed-screen list, re-sorts the list into
// display order (top-to-bottom, then left-to-right), and makes ns active.
func (e *Engine) insertScreen(ns *screen) {
	e.screens = append(e.screens, ns)
	sort.SliceStable(e.screens, func(i, j int) bool {
		a, b := e.screens[i], e.screens[j]
		if a.roff != b.roff {
			return a.roff < b.roff
		}
		return a.coff < b.coff
	})
	for i, sc := range e.screens {
		if sc == ns {
			e.setCur(i)
			break
		}
	}
}

// removeScreen drops s from the displayed-screen list.
func (e *Engine) removeScreen(s *screen) {
	out := make([]*screen, 0, len(e.screens))
	for _, sc := range e.screens {
		if sc != s {
			out = append(out, sc)
		}
	}
	e.screens = out
}

// switchScreen implements vi-mode ^W: move to the next screen in display order,
// wrapping back to the first (vi/v_screen.c v_screen). Both the screen left and
// the screen entered get the transient status line (nvi sets SC_STATUS on both).
func (e *Engine) switchScreen() {
	if len(e.screens) <= 1 {
		e.scr.msg, e.scr.msgKind = "No other screen to switch to", MsgError
		return
	}
	old := e.scr
	e.setCur((e.cur + 1) % len(e.screens))
	e.setStatusMsg(old)
	e.setStatusMsg(e.scr)
}

// setStatusMsg sets a screen's transient status line (the long msgq_status form
// shown right after a split or switch). The next command on the active screen
// clears it (vi.go commandKey), reverting to the persistent modeline -- matching
// nvi's SC_STATUS -> vs_modeline flip.
func (e *Engine) setStatusMsg(s *screen) {
	s.msg = e.screenStatusMsg(s)
	s.msgKind = MsgInfo
	s.statusText, s.statusHold, s.statusGen = s.msg, true, s.log.Gen()
	if s == e.scr {
		// It is the file status line, which the message area cuts to fit
		// rather than waiting for a key (msgq_status MSTAT_TRUNCATE).
		e.statusMsg = s.msg
	}
}

// screenStatusMsg builds the transient per-screen status nvi shows right after a
// split or screen switch (common/msg.c msgq_status without MSTAT_SHOWLAST),
// truncated to the screen width the nvi way.
func (e *Engine) screenStatusMsg(s *screen) string {
	name := s.statusName()
	var b strings.Builder
	b.WriteString(name)
	nameEnd := len([]rune(b.String())) // index of the ':' after the name (nvi np)
	b.WriteString(": ")
	b.WriteString(e.fileCountText(s))
	needSep := false
	if s.newFile {
		s.newFile = false
		b.WriteString("new file")
		needSep = true
	} else {
		if s.nameChanged {
			b.WriteString("name changed")
			needSep = true
		}
		if needSep {
			b.WriteString(", ")
		}
		if s.dirty() {
			b.WriteString("modified")
		} else {
			b.WriteString("unmodified")
		}
		needSep = true
	}
	if s.opts.Bool("readonly") {
		if needSep {
			b.WriteString(", ")
		}
		b.WriteString("readonly")
		needSep = true
	}
	b.WriteString(s.noeolMark())
	if needSep {
		b.WriteString(": ")
	}
	// Without MSTAT_SHOWLAST nvi prints "line N" even for an empty file
	// (D256).
	b.WriteString("line ")
	b.WriteString(strconv.FormatInt(max(s.cursor.Line, 1), 10))
	return nviTruncateStatus([]rune(b.String()), nameEnd, s.cols)
}

// nviTruncateStatus shortens an over-long status line the way common/msg.c does
// for a split modeline (MSTAT_TRUNCATE): keep a path tail starting at a '/' that
// fits cols-3 columns, prefixed with "...".  nvi's lengths count the message's
// trailing newline, so n is one more than the visible length.
func nviTruncateStatus(r []rune, nameEnd, cols int) string {
	n := len(r) + 1
	if cols <= 0 || n <= cols {
		return string(r)
	}
	s := 0
	for s < nameEnd && (r[s] != '/' || (n-s) > cols-3) {
		s++
	}
	if s >= nameEnd {
		keep := cols - 6 // cols-5 bytes, the last being the newline
		if keep < 0 {
			keep = 0
		}
		if keep > len(r) {
			keep = len(r)
		}
		return "... " + string(r[len(r)-keep:])
	}
	return "..." + string(r[s:])
}

// horizNeighbors returns the screens whose full bottom/top border touches s's
// top/bottom border (sharing the same column span). For a horizontal stack these
// are the screens directly above and below s.
func (e *Engine) horizNeighbors(s *screen) (above, below *screen) {
	for _, t := range e.screens {
		if t == s || t.coff != s.coff || t.cols != s.cols {
			continue
		}
		if t.roff+t.rows+1 == s.roff {
			above = t
		}
		if t.roff == s.roff+s.rows+1 {
			below = t
		}
	}
	return
}

// vertNeighbors returns the screens whose full right/left border touches s's
// left/right border (sharing the same row span). For a vertical split these are
// the screens directly to the left and right of s.
func (e *Engine) vertNeighbors(s *screen) (left, right *screen) {
	for _, t := range e.screens {
		if t == s || t.roff != s.roff || t.rows != s.rows {
			continue
		}
		if t.coff+t.cols+1 == s.coff {
			left = t
		}
		if t.coff == s.coff+s.cols+1 {
			right = t
		}
	}
	return
}

// closeCurrentScreen discards the active screen and folds its display space into
// a neighbor, then makes that neighbor active (vi/vs_split.c vs_discard).
func (e *Engine) closeCurrentScreen() { e.discardCurrentScreen(false) }

// discardCurrentScreen removes the active screen from the display and folds its
// space into a covering neighbor (vs_join: vertical axis before horizontal),
// then makes that neighbor active. When toBackground is true the screen is moved
// to the background queue (kept editable) instead of having its file closed
// (:bg); otherwise its file handle is released (:q). Must only be called when
// more than one screen is displayed.
func (e *Engine) discardCurrentScreen(toBackground bool) {
	if len(e.screens) <= 1 {
		return
	}
	s := e.scr
	// nvi vs_join checks the vertical axis (left/right neighbors) before the
	// horizontal axis (above/below).
	left, right := e.vertNeighbors(s)
	above, below := e.horizNeighbors(s)

	var target *screen
	switch {
	case left != nil: // VERT_PRECEDE: the screen on the left grows rightward
		left.cols += s.cols + 1
		target = left
	case right != nil: // VERT_FOLLOW: the screen on the right moves left and grows
		right.coff = s.coff
		right.cols += s.cols + 1
		target = right
	case above != nil: // HORIZ_PRECEDE: the screen above grows downward
		above.rows += s.rows + 1
		target = above
	case below != nil: // HORIZ_FOLLOW: the screen below moves up and grows
		below.roff = s.roff
		below.rows += s.rows + 1
		target = below
	}

	if toBackground {
		e.bg = append(e.bg, s)
	} else {
		e.releaseExf(s) // closes the file unless another screen shows it
	}
	e.removeScreen(s)

	if target == nil {
		// No full-border neighbor (only reachable with vertical splits, handled
		// later); redistribute to avoid leaving a gap.
		e.relayout()
		if e.cur >= len(e.screens) {
			e.setCur(len(e.screens) - 1)
		} else {
			e.setCur(e.cur)
		}
		return
	}

	target.mapRows = target.rows
	target.minMapRows = target.rows
	target.defScroll = splitScroll(target.rows)
	target.clampCursor()
	target.scrollToCursor()
	// The joined screen gets a fresh status line (nvi vs_join sets SC_STATUS),
	// so it reports the current state -- e.g. a file left modified through a
	// screen that shared it. It is set once the screen is the current one,
	// so the colon command that closed the split shows it as the file
	// status, with no period (D511).
	for i, sc := range e.screens {
		if sc == target {
			e.setCur(i)
			break
		}
	}
	e.setStatusMsg(target)
}

// finishQuit ends an edit of the active screen: when other screens are
// displayed it closes just this one (folding its space into a neighbor), as nvi
// does for :q in a split; when it is the only displayed screen but screens are
// in the background, the first background screen takes its place; otherwise it
// marks the whole editor to exit. Callers must have already done any write and
// dirty/force checks.
func (e *Engine) finishQuit() {
	if len(e.screens) > 1 {
		e.closeCurrentScreen()
		return
	}
	// nvi vi/vi.c vi(): on SC_EXIT, vs_discard finds no screen to join, so
	// vs_swap(sp, &next, NULL) brings back the first hidden screen (vs_getbg:
	// the head of gp->hq, i.e. the one backgrounded longest ago); only when
	// there is none does the editor exit.
	if nsp := e.takeBg(""); nsp != nil {
		s := e.scr
		e.replaceScreen(s, nsp)
		e.releaseExf(s) // closes the file unless another screen shows it
		return
	}
	if !e.startup || !e.noStartupQuit { // runStartupScript takes the quit back
		e.removeRecovery()
	}
	e.quit = true
}

// editNewScreen opens name in a new horizontally split screen (the E_NEWSCREEN
// path of nvi's :edit/:Edit). An empty name edits the current screen's file in
// the new screen, or a new empty buffer when that has no file name.
func (e *Engine) editNewScreen(name string) error {
	return e.newScreenEdit(name, (*Engine).splitHoriz)
}

// vsplitNewScreen opens name in a new vertically split screen (nvi :vsplit).
func (e *Engine) vsplitNewScreen(name string) error {
	return e.newScreenEdit(name, (*Engine).vsplitVert)
}

// newScreenEdit loads name into a new sibling screen and places it with the
// given split function, then sets both screens' transient status line. The
// new screen's argument list is the file it edits (nvi ex_N_edit:
// ex_buildargv(sp, NULL, frp->name)).
func (e *Engine) newScreenEdit(name string, split func(*Engine, *screen) error) error {
	return e.newScreenEditArgs(name, nil, split)
}

// newScreenEditArgs is newScreenEdit with an explicit argument list for the
// new screen (nvi ex_N_next, ":N file ..."); a nil argv means the file edited.
func (e *Engine) newScreenEditArgs(name string, argv []string, split func(*Engine, *screen) error) error {
	name = trimExBlanks(name)
	parent := e.scr
	ns := e.newSiblingScreen()
	// What the parent shows before the split, and the messages opening the
	// file queues (see screen.openMsgs).
	before := struct {
		hmap             rowAddr
		roff, coff, cols int
	}{parent.hmap(), parent.roff, parent.coff, parent.cols}
	nq := len(e.msgQueue)
	attached, loaded := false, false
	if name == "" && (parent.tempFile || parent.comedit || parent.name == "") {
		// A buffer with no file name is not shared: the new screen gets a new
		// empty one, with a temporary file of its own ("special exit processing
		// of them, and reuse is tricky", nvi ex_edit; D615).
		tmp, err := e.MakeTempFile()
		if err != nil {
			return err
		}
		e.loadScreenFile(ns, tmp)
		ns.tempFile, ns.newFile, ns.tmpPath = true, true, tmp
	} else if name == "" {
		attached = true
		// No name: the new screen shares the current file, cursor and all
		// (nvi ex_edit attach -> ex_N_edit copies sp->ep, lno and cno).
		attachExf(ns, parent.exf)
		ns.cursor = parent.cursor
		ns.top = parent.cursor.Line // nvi vs_split: _HMAP(new)->lno = sp->lno
	} else {
		loaded = e.loadScreenFile(ns, name) || ns.newFile
	}
	ns.showFileCount = argv != nil
	if argv == nil && ns.name != "" {
		argv = []string{ns.name}
	}
	ns.argv, ns.argIdx = argv, 0
	var open []queuedMsg
	if e.inColon && len(e.msgQueue) > nq {
		open = append(open, e.msgQueue[nq:]...)
		e.msgQueue = e.msgQueue[:nq]
	}
	if err := split(e, ns); err != nil {
		// Splitting failed (screen too small): drop the new screen and report.
		e.msgQueue = append(e.msgQueue, open...)
		e.releaseExf(ns)
		return err
	}
	if attached && ns.cursor.Col != parent.cursor.Col {
		// nvi ex_N_edit copies the cursor after the split, and vs_vsplit
		// has put the parent at column 0 by then: :vs with no file opens
		// at column 0, with no leftright shift (D507).
		ns.cursor.Col = parent.cursor.Col
		ns.clampCursor()
		ns.scrollToCursor()
	}
	if len(open) > 0 {
		ns.openMsgs = open
		// nvi shows the messages before it paints the new screen: its rows
		// still show what the parent showed there (a horizontal split).
		if ns.coff == before.coff && ns.cols == before.cols {
			off := ns.roff - before.roff
			a, moved := parent.advanceRows(before.hmap, off)
			ns.stale = parent.snapshotRowsAt(a, moved < off, ns.rows)
		}
	}
	// Both screens show the transient status line after the split (nvi sets
	// SC_STATUS); it reverts to the modeline on the next command.
	e.setStatusMsg(parent)
	if ns.msg == "" { // keep a load error if loadScreenFile reported one
		e.setStatusMsg(ns)
		if loaded {
			e.checkRecoveryOnOpen() // as in Open (D352)
		}
	}
	// A new screen above the parent waits for a key over its open-time
	// messages before nvi's refresh reaches the parent's status line
	// (vs_refresh resolves the screens top to bottom): the parent shows
	// its modeline until the messages are dismissed.
	if len(open) > 0 && ns.roff < parent.roff {
		parent.msg, parent.msgKind = "", MsgNone
		ns.heldStatus = append(ns.heldStatus, parent)
	}
	return nil
}

// loadScreenFile loads name into screen s, paging from disk when possible; a
// missing file starts an empty "new file" buffer. A file read in gets its own
// advisory lock, as in Open (nvi file_init); its recovery file is made at its
// first change, like any file's. It reports whether a file was read in, not
// one that is new, failed to open or is shared with another screen.
func (e *Engine) loadScreenFile(s *screen, name string) bool {
	name = e.pathSearch(s, trimExBlanks(name))
	s.name = name
	if name == "" {
		return false // keep the empty buffer from newSiblingScreen
	}
	resolved := e.canonicalPath(name)
	// A file already open in another screen is shared, not read again
	// (common/exf.c file_init: same device and inode).
	if x := e.findExf(s, resolved); x != nil {
		attachExf(s, x)
		setOpenReadonly(s, resolved, true)
		e.homeCursor(s)
		e.restoreFilePos(s)
		e.initPrevContext(s)
		return false
	}
	// A file this screen does not share is checked once, as nvi's
	// file_init calls rcv_tmp. The closure reads s.exf after a later
	// attachExf has replaced the empty buffer.
	defer func() { e.armRecovery(s.exf) }()
	setOpenReadonly(s, resolved, false) // until the file has been read
	// A directory is edited as an empty buffer, with nvi's warning (see
	// openFile). The warning goes ahead of the new screen's status line.
	if fi, err := os.Stat(resolved); err == nil && !fi.Mode().IsRegular() {
		e.msgQueue = append(e.msgQueue, queuedMsg{text: fmt.Sprintf("Warning: %s is not a regular file", name), kind: MsgError})
		if fi.IsDir() {
			return false
		}
	}
	store, fh, fi, err := buffer.NewPagedFile(resolved, e.snapshotDirs(s)...)
	if err != nil {
		if isNoFile(err) {
			s.newFile = true // the status line after the split says so
			if m := e.notDirMsg(name, err); m != "" {
				e.msgQueue = append(e.msgQueue, queuedMsg{text: "Warning: " + m, kind: MsgError})
				s.keepOpenMsgs = true // the whole of it, as for the lock (D557)
			}
		} else {
			s.msg = fileSysErr(name, err).Error()
			s.msgKind = MsgError
		}
		return false
	}
	attachExf(s, newExf(store, name))
	s.file = fh
	s.disk = stampOf(fi)
	s.log.NoEOL = store.NoEOL()
	setOpenReadonly(s, resolved, true)
	if m := e.lockFile(s, resolved); m != "" {
		// Ahead of the new screen's status line, as for a directory. nvi's
		// modeline hides all of it but the file name; the user has to see
		// that the file cannot be written, so govi keeps it (D557).
		e.msgQueue = append(e.msgQueue, queuedMsg{text: m, kind: MsgInfo})
		s.keepOpenMsgs = true
	}
	// The cursor starts at line 1's first nonblank, as in Open (nvi
	// file_cinit), unless the file was edited before (restoreFilePos).
	e.homeCursor(s)
	e.restoreFilePos(s)
	e.initPrevContext(s)
	return true
}

// refreshOtherStatus replaces the transient status line of the other screens
// with their modeline the way nvi's repainting does (D256). nvi repaints
// another screen once per refresh in which a change touched the lines it
// shows (vi/vs_refresh.c step 2, vs_change setting VIP_N_REFRESH; a change
// above the screen only renumbers it, which repaints it with number set).
// The repaint redraws the modeline over the status line, except the first
// one after the status was shown (vs_resolve sets VIP_S_MODELINE). So one
// change through the other screen leaves the status line, a second replaces
// it.
//
// nvi writes text input to the file only at its end (txt_resolve), so an
// input counts once at <Esc>, whatever was typed, plus once at its start
// when the command changed lines first (o, O, cc, S); an in-line change
// (cw, s) changes nothing until the end.
func (e *Engine) refreshOtherStatus() {
	cur := e.scr
	inserting := cur.mode == ModeInsert || cur.mode == ModeReplace
	ended := false
	switch {
	case inserting && e.statusIns:
		return
	case inserting:
		e.statusIns = true
		if cur.ghost.text != nil {
			return // an in-line change: nothing written yet
		}
	case e.statusIns:
		e.statusIns, ended = false, true
	}
	for _, t := range e.screens {
		if t == cur || t.statusText == "" {
			continue
		}
		if t.msg != t.statusText {
			t.statusText = ""
			continue
		}
		gen := t.log.Gen()
		if gen == t.statusGen && !ended {
			continue
		}
		top, bot := t.top, t.tmap().lno
		touched := ended && t.exf == cur.exf && cur.cursor.Line >= top && cur.cursor.Line <= bot
		if changes, ok := t.log.ChangesSince(t.statusGen); !ok {
			touched = true
		} else {
			for _, c := range changes {
				if c.Line >= top && c.Line <= bot ||
					c.Line < top && c.Kind != undo.LineChanged && cur.opts.Bool("number") {
					touched = true
					break
				}
			}
		}
		t.statusGen = gen
		if !touched {
			continue
		}
		if t.statusHold {
			t.statusHold = false
		} else {
			t.msg, t.msgKind, t.statusText = "", MsgNone, ""
		}
	}
}
