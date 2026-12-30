package engine

import (
	"errors"
	"fmt"
	"strings"

	"govi/engine/buffer"
	"govi/engine/mark"
	"govi/engine/register"
	"govi/engine/undo"
)

// screen is the per-view editor state: the buffer being edited plus everything
// about how this view onto it is positioned and presented. It corresponds to
// nvi's SCR (common/screen.h). One Engine drives one screen in Phase 2; split
// screens and multiple buffers arrive in later phases.
type screen struct {
	// exf is the file this screen shows: text, undo log, marks, name and
	// modified state, shared with any other screen on the same file (nvi
	// sp->ep). Its fields are promoted, so s.store, s.log, s.marks, s.name,
	// s.modified, s.file, ... refer to the shared file.
	*exf

	regs *register.Set

	// dlCache memoizes DisplayLines so a redraw need not recompute every
	// visible row on each input event (a cursor-only move changes no content).
	// It is keyed by 1-based line number and describes the buffer as of
	// generation dlGen of log dlLog, rendered with tabstop dlTab and list
	// dlList -- the inputs makeDisplayLine depends on. When the log has moved
	// on, displayLine replays the log's change journal to drop just the entries
	// the edits touched (falling back to a full clear when the journal does not
	// reach back far enough); a different log (a new buffer) or an option
	// change clears it. See displayLine.
	dlCache map[int64]*dlEntry
	dlLog   *undo.Log
	dlGen   uint64
	dlTab   int
	dlList  bool
	dlFold  rowFold
	dlReady bool

	// vis memoizes the visibility test scrollFull starts with; see
	// cursorVisibleFast.
	vis visMemo

	cursor     Pos   // 1-based line, 0-based rune column
	top        int64 // first buffer line shown (1-based; nvi HMAP->lno)
	topSub     int   // wrapped rows of line top above the screen (nvi HMAP->soff - 1)
	leftCol    int   // leftright: text columns scrolled off the left of every row (nvi HMAP->coff)
	colonLeft  int   // leftright: columns scrolled off the left of the colon line (the info line's coff)
	rows       int   // full text rows (nvi t_maxrows); the status row sits just below
	mapRows    int   // active scroll-map height (nvi t_rows)
	minMapRows int   // minimum map height after z[count] (nvi t_minrows)
	cols       int   // columns available
	defScroll  int   // ^D/^U half-page size (nvi defscroll); 0 = derive from rows
	winUserSet bool  // window option was set explicitly (survives resizes)

	// smLog, smTop, smTopText and smTopRows record the buffer, the top line,
	// its text (the store's immutable view, not a copy) and the rows it had
	// on the screen at the last scrollToCursor, so that an edit of a partly
	// shown top line can be seen at the next (smTopEdited). smSet is a line
	// that counts as edited then even with the same text; 0 for none.
	smLog     *undo.Log
	smTop     int64
	smTopText []rune
	smTopRows int
	smSet     int64

	// phOn is the runes from the cursor on that stand for a pending ^V in
	// text input, its '^' (vimode.phShow), when it is not typed over a
	// character: they are not text yet, so the cursor is at the end of the
	// text if nothing follows them (inputCell).
	phOn int

	// Split-screen placement in the display (nvi SCR roff/coff). A screen
	// occupies display rows [roff, roff+rows) for text and row roff+rows for its
	// own status/colon/message line; columns [coff, coff+cols). For a single
	// (unsplit) screen roff and coff are 0.
	roff int
	coff int

	// Per-screen file-list and navigation state (nvi keeps argv/cargv, the
	// alternate name, and the tag stack in each SCR). A new split screen starts
	// with an empty argument list and a copy of the alternate file name
	// (nvi screen_init); it gets a copy of the tag stack (ex_tag_copy).
	argv   []string // file argument list
	argIdx int      // index of the current file in argv
	// The next status line says "N files to edit" (nvi SC_STATUS_CNT; see
	// filecount.go): the argument list is new, the editor has just
	// started, and an entry line with the count has been shown.
	showFileCount, startFileCount, fileCountShown bool
	altFile                                       string   // alternate file (^^ / #), the previously edited file
	tagStack                                      []tagLoc // tag jump stack for ^T
	lastTag                                       string   // the last tag looked up, for a bare :tag (nvi tag_last)

	// ccnt counts the commands run in this screen and qCcnt records its value
	// at the last quit refused for "N more files to edit" (nvi sp->ccnt and
	// sp->q_ccnt, ex/ex_util.c ex_ncheck): a quit issued as the very next
	// command is allowed through. qArmed is false until a quit was refused.
	ccnt, qCcnt uint64
	qArmed      bool
	// uCcnt is ccnt as of the last vi u (nvi VIP(sp)->u_ccnt, vi/v_undo.c):
	// a '.' that is the very next command repeats the undo rather than the
	// last change (vi/vi.c v_cmd). 0 when there is none.
	uCcnt uint64

	// rpt counts the lines the current command added, changed, ... for the
	// report option, and rptLchange is the last line counted as changed (nvi
	// sp->rptlines, sp->rptlchange); see report.go.
	rpt        [rptKinds]int64
	rptLchange int64

	// dot is the vi command '.' repeats, and dotPutReg the register when it
	// is a numbered put ("1p..."9p), so '.' can walk the delete ring (nvi:
	// "1p then . puts "2, "3, ...); 0 otherwise. Both belong to the screen,
	// as in nvi (VIP(sp)->sdot): a new screen (:E, :N, :vs) starts with no
	// command to repeat (vi/v_init.c v_screen_copy), while editing another
	// file in the same screen keeps it.
	dot       []KeyEvent
	dotPutReg rune
	// rLast is the character of the last r command, which '.' of an r
	// cancelled with <escape> uses (nvi VIP(sp)->rlast); rLastSet says
	// there is one.
	rLast    rune
	rLastSet bool

	// readonlySet is on after a -R or :set readonly in this screen: every file
	// it opens is then readonly (nvi SC_READONLY). A new screen does not have
	// it (D617). readonlyFile is on when the file itself made the screen
	// readonly as it was opened (setOpenReadonly).
	readonlySet, readonlyFile bool

	// tagMatches holds the candidate locations of the most recent :tag or
	// :cscope find that produced one or more results (nvi's head TAGQ);
	// :tagnext/:tagprev step through them and tagMatchIdx is the current one.
	tagMatches  []tagMatch
	tagMatchIdx int

	// comedit marks a command-line edit window (nvi SC_COMEDIT): the screen
	// opened on a cedit history buffer, where <CR> executes the current line
	// in the originating screen and :q closes silently. ccl describes it.
	comedit bool
	ccl     ceditWindow

	mode          Mode
	showModeLabel string // showmode text: Command, Insert, Append, Change, Replace
	// insDirty is the modified flag showmode shows while text is being
	// entered: the file's state when the input began. nvi keeps the typed
	// text in its own buffer and writes it to the file only at the end
	// (vi/v_txt.c txt_resolve), so "*" appears during the input only if
	// the file was already modified, or the command changed it before the
	// input (o, O, cc, S, a change across lines).
	insDirty bool
	// ghost is the rest of an in-line change still shown while it is typed
	// over (see changeGhost).
	ghost changeGhost
	// statusText is the transient status line setStatusMsg put in msg;
	// statusHold and statusGen track when a change made through another
	// screen replaces it with the modeline (see refreshOtherStatus).
	statusText string
	statusHold bool
	statusGen  uint64
	// scrolledUp is set by sm1up (nvi vs_sm_1up). vs_deleteln opens a
	// blank row on LASTLINE, so the status text is gone. lineSwept is
	// the same for a line deleted inside the map (vs_sm_delete).
	// rcvSwept is rcv_init's busy message: BUSY_OFF clears LASTLINE
	// when no message owns it (vs_busy, totalcount == 0).
	scrolledUp bool
	lineSwept  bool
	rcvSwept   bool
	msg        string
	msgKind    MessageKind
	// msgInv are the runs of msg in inverse video when msg is a status row
	// the message area left (areaToStatusRow), which may join an error
	// message and others with "; ". They count only while msg is still
	// msgInvText; otherwise an error message is inverse as a whole.
	msgInv     []Span
	msgInvText string
	// linger is the message line as it was shown when the vi command being
	// typed began, kept on the screen while that command is incomplete
	// (see vimode.linger); lingerInv are its inverse runs.
	linger     string
	lingerKind MessageKind
	lingerInv  []Span

	// colon holds the in-progress command line while mode == ModeExColon;
	// cmdPrefix is the prompt character (':', '/', '?', or '!') that determines
	// how the line is executed on Enter.
	colon          []rune
	cmdPrefix      rune
	cmdLiteralNext bool // ^V: insert next character literally
	cmdBsQuote     bool // a '\\' was just typed: it quotes an erase or kill key
	cmdHexMode     bool // ^X: collecting a hexadecimal character code
	cmdHexBuf      []rune

	// cmdAbState is the prompt's abbreviation state (nvi abb, see abNext);
	// cmdAbOff is set while the line is an :ab or :unab command, which
	// expands no abbreviations (nvi ab_turnoff); cmdMapOff is set once the
	// line starts "unmap!", which turns input maps off (nvi txt_unmap).
	cmdAbState int8
	cmdAbOff   bool
	cmdMapOff  bool

	// filterL1/filterL2 hold the line range for a vi ! filter (v_filter in
	// vi/v_ex.c); the status line shows "!" while the command is typed.
	filterL1, filterL2 int64

	// centerNext asks the next scrollToCursor with a known screen size to put
	// the cursor line in the middle of the map (nvi v_init's SC_SCR_CENTER on
	// entering vi, and file_cinit's re-edit of a known file).
	centerNext bool
	// topNext asks the next scrollToCursor to put the cursor line at the
	// top of the screen: nvi's file_init sets SC_SCR_TOP for a file not
	// edited before, and vs_refresh applies it with the cursor where the
	// whole command line left it (":e f|%s/x/y/", D333). centerNext wins.
	topNext bool

	// exTranscript is the scrolling output shown while mode == ModeExText.
	exTranscript []string
	// exTranscriptInv marks the transcript lines that are error messages
	// (appendMarked).
	exTranscriptInv []bool

	// exInput, when non-nil, means the ex input commands (a/i/c) are collecting
	// lines until a sole "." is entered.
	exInput *exInputState

	// exCont is the start of the ex-mode command being typed, when that goes
	// on over several lines: the lines entered so far, each with its
	// <newline> (ExLineContinues).
	exCont string

	// pendingOutput is the output the current ex command printed in vi mode
	// (e.g. :p, :set all); when the command is done it goes through the
	// message area marea (msgarea.go), which is drawn over the bottom of the
	// screen while it waits at a continue prompt or under the colon line.
	pendingOutput []string
	marea         *msgArea
	// openMsgs are the messages the opening of this new split screen's
	// file queued (an unusable recovery directory, D471). nvi writes them
	// in the new screen before it is painted; exResolve shows them first,
	// then the screen's modeline over the last of them, then its status.
	openMsgs []queuedMsg
	// keepOpenMsgs: the modeline is not drawn over openMsgs.
	keepOpenMsgs bool
	// heldStatus are the screens whose status line waits until this
	// screen's open-time messages are dismissed (newScreenEditArgs).
	heldStatus []*screen
	// stale is the text the screen showed before a colon command switched
	// it to another file. nvi repaints only once the command's messages
	// are dismissed, so the message area is drawn over the old file's
	// text (D332); the view shows stale while marea is up.
	stale *staleText

	// search and substitute state
	lastPattern    string
	lastPatternERE string     // lastPattern when ^A compiled it as an ERE (nvi SEARCH_EXTEND)
	isrch          *incSearch // a searchincr search in progress (searchincr.go)
	isrchTarget    *Pos       // the match an entered incremental search ended on
	lastSearchDir  searchDir
	// searchDirUnset is nvi's searchdir NOTSET while a pattern is saved: a
	// tag search that failed saved its pattern but set no direction, so n
	// and N say "No previous search pattern" (v_search) until a search,
	// :s or :g, or a tag search that succeeds, sets one (D397).
	searchDirUnset bool
	lastSubstRepl  string
	lastSubstRE    string // the last substitute RE, used by & (nvi sp->subre)
	lastSubstFlags string // the remembered c and g suffixes (nvi c_suffix, g_suffix)

	opts options
	maps mapTable

	// Cursor column maintenance for vertical motions (nvi's RCM). desiredCol is
	// the display column j/k/^F/... try to keep; desiredEOL makes them stick to
	// the end of each line (set by $).
	desiredCol int
	desiredEOL bool

	// showmatch: when a close bracket is typed, matchActive briefly highlights
	// the matching open bracket at matchPos.
	matchActive bool
	matchPos    Pos

	// lastAtBuf is the buffer most recently run with @<buf>; @@ repeats it
	// (nvi sp->at_lbuf / SC_AT_SET).
	lastAtBuf rune

	// gMarks tracks the line numbers a running :g/:v still has to visit. The
	// line-edit primitives keep them in sync across inserts/deletes the same way
	// marks are, so a body command that adds or moves lines (t/copy/m) cannot
	// mistrack later matches (nvi flags each matched line in its recno record).
	// See gLines. nil when no global is running.
	gMarks *gLines

	// gLastEdit is the line number of the last line insert/delete a running
	// global's body commands performed (nvi ecp->range_lno, fed by the
	// ex_g_insdel callback); the global's final cursor lands there. 0 when no
	// insert/delete has happened yet.
	gLastEdit int64

	// subConfirm is the paused state of a :s///c substitution awaiting its
	// per-match y/n/q answers (see substConfirmKey). nil when none is pending.
	subConfirm *substConfirm
}

// lineCount returns the number of lines in the buffer, treating an empty buffer
// as a single empty line so the cursor always has somewhere to be (vi shows one
// blank line for an empty file).
func (s *screen) lineCount() int64 {
	if n := s.store.Lines(); n > 0 {
		return n
	}
	return 1
}

// statusCols is the width available for the status/message line, falling back to
// the columns option (then 80) before the first Resize.
func (s *screen) statusCols() int {
	if s.cols > 0 {
		return s.cols
	}
	if c := s.opts.Int("columns"); c > 0 {
		return c
	}
	return 80
}

// lineRunes returns the runes of buffer line lno, or an empty slice for the
// phantom line of an empty buffer / out-of-range request.
func (s *screen) lineRunes(lno int64) []rune {
	if lno < 1 || lno > s.store.Lines() {
		return nil
	}
	r, err := s.store.Get(lno)
	if err != nil {
		return nil
	}
	return r
}

// lineView is lineRunes without the copy: it returns the store's own
// immutable slice (buffer.LineStore.View). The caller may read it, and keep it
// read-only, but must never modify it or append to it in place; a caller that
// builds a new line from it must copy first (cloneR) or use lineRunes.
func (s *screen) lineView(lno int64) []rune {
	if lno < 1 || lno > s.store.Lines() {
		return nil
	}
	r, err := s.store.View(lno)
	if err != nil {
		return nil
	}
	return r
}

// lineLen returns the rune length of buffer line lno.
func (s *screen) lineLen(lno int64) int { return len(s.lineView(lno)) }

// firstNonBlank returns the column of the first non-blank rune on line lno, or
// 0 if the line is empty or all blanks.
func (s *screen) firstNonBlank(lno int64) int {
	r := s.lineView(lno)
	for i, c := range r {
		if c != ' ' && c != '\t' {
			return i
		}
	}
	return 0
}

// dirty reports unsaved buffer changes. Every line-edit primitive sets
// modified immediately (matching nvi's db_set/db_append/db_insert/db_delete),
// including edits still inside an open beginChange/endChange bracket (e.g.
// text typed in insert mode before ESC), and a full-file :w clears it.
func (s *screen) dirty() bool { return s.modified }

// mustWrite reports whether the commands that will not leave a modified
// buffer without ! (:q, :e, :n, :rew, the tag commands, ^^, :recover) must
// refuse to leave this one: it is modified, or the last write of it failed
// (D523), so the file it was written to may have lost its text.
func (s *screen) mustWrite() bool { return s.modified || s.writeFailed != "" }

// leaveErr is the refusal to leave the buffer (see mustWrite): msg, the
// command's own "modified" refusal, unless a write failed, which it names.
func (s *screen) leaveErr(msg string) error {
	if s.writeFailed != "" {
		return fmt.Errorf("The last write of %s failed; write or use ! to override", s.writeFailed)
	}
	return errors.New(msg)
}

// showDirty is the modified flag the showmode "*" reports: during text input
// the file's state when the input began (insDirty), else dirty().
func (s *screen) showDirty() bool {
	if s.mode == ModeInsert || s.mode == ModeReplace {
		return s.insDirty
	}
	return s.dirty()
}

// noteLineChange marks the file modified and advances its mutation counter
// whenever a line-edit primitive writes to the buffer, matching nvi's
// db_set/db_append/db_insert/db_delete (common/vi_db.c) and log_line
// (common/log.c).
//
// The recovery file is behind from here on, not only once the change is done
// (noteRecovery): a long insert is one change, and what has been typed of it
// is what a dropped connection would lose.
func (s *screen) noteLineChange() {
	s.modified = true
	s.recoverDirty = true
	s.mutSeq++
}

// Line-edit primitives. All buffer mutations go through these so they are
// recorded for undo and so marks are kept consistent. Callers must bracket a
// logical change with Engine.beginChange/endChange.

func (s *screen) setLine(lno int64, runes []rune) {
	if lno < 1 {
		return
	}
	if s.store.Lines() == 0 {
		s.setFirstLine(runes)
		return
	}
	s.log.Set(lno, runes)
	s.noteLineChange()
}

// extendLine appends suffix to line lno: setLine(lno, line+suffix) without
// building the new line, letting the store grow it in place (insert-mode
// typing at the end of a line).
func (s *screen) extendLine(lno int64, suffix []rune) {
	if lno < 1 {
		return
	}
	if s.store.Lines() == 0 {
		s.setFirstLine(suffix)
		return
	}
	s.log.Extend(lno, suffix)
	s.noteLineChange()
}

func (s *screen) setFirstLine(runes []rune) {
	s.log.SetFirst(runes)
	s.noteLineChange()
}

func (s *screen) touchLine(lno int64) {
	s.log.Touch(lno)
	s.noteLineChange()
}

func (s *screen) insertLine(lno int64, runes []rune) {
	s.insertLineAt(lno, runes, false)
}

// insertLineResolved is insertLine for a line nvi's text input will db_set
// (the line o/O opened, the line cc/S left). See undo.Log.InsertResolved.
func (s *screen) insertLineResolved(lno int64, runes []rune) {
	s.insertLineAt(lno, runes, true)
}

func (s *screen) insertLineAt(lno int64, runes []rune, resolved bool) {
	if resolved {
		s.log.InsertResolved(lno, runes)
	} else {
		s.log.Insert(lno, runes)
	}
	s.noteLineChange()
	s.marks.LinesInserted(lno, 1)
	s.gMarksInserted(lno)
	s.linesChanged(lno, 1)
}

func (s *screen) appendLine(lno int64, runes []rune) {
	s.appendLineAt(lno, runes, false)
}

// appendLines appends lines, which hold their own text or come from this
// buffer, after line at.
func (s *screen) appendLines(at int64, lines []buffer.Image) {
	for i, ln := range lines {
		s.log.InsertImage(at+int64(i)+1, ln)
		s.appendLineDone(at + int64(i))
	}
}

// appendLineResolved is appendLine for a line nvi's text input will db_set
// (see insertLineResolved).
func (s *screen) appendLineResolved(lno int64, runes []rune) {
	s.appendLineAt(lno, runes, true)
}

// appendLineTyped is appendLine for a line text input adds for a <CR> or a
// wrapmargin break, which nvi db_appends with its final text: U leaves it
// as it is (see undo.Log.AppendTyped).
func (s *screen) appendLineTyped(lno int64, runes []rune) {
	s.log.AppendTyped(lno, runes)
	s.appendLineDone(lno)
}

func (s *screen) appendLineAt(lno int64, runes []rune, resolved bool) {
	if resolved {
		s.log.AppendResolved(lno, runes)
	} else {
		s.log.Append(lno, runes)
	}
	s.appendLineDone(lno)
}

// appendLineDone keeps marks and screens in step after a line was appended
// after lno.
func (s *screen) appendLineDone(lno int64) {
	s.noteLineChange()
	s.marks.LinesInserted(lno+1, 1)
	s.gMarksInserted(lno + 1)
	s.linesChanged(lno+1, 1)
}

func (s *screen) deleteLine(lno int64) {
	// A line inside the map is removed with vs_deleteln, which discards
	// the status row (vs_sm_delete). A line above or below the map only
	// renumbers it. The map has at most one line per row, so a line further
	// down needs no look at the map, which costs a line's layout per row:
	// far more than the delete itself, for each line of a large one.
	if s.rows > 0 && !s.lineSwept && lno >= s.top && lno < s.top+int64(s.mapH()) && lno <= s.tmap().lno {
		s.lineSwept = true
	}
	// Log the marks the delete is about to invalidate, so an undo can put
	// them back (nvi mark_insdel: MARK_DELETED and log_mark).
	s.marks.EachOn(lno, func(name rune, mk mark.Mark) {
		s.log.Mark(name, mk.Line, mk.Col)
	})
	s.log.Delete(lno)
	s.noteLineChange()
	s.marks.LinesDeleted(lno, 1)
	s.gMarksDeleted(lno)
	s.linesChanged(lno, -1)
}

// logMarks logs where the marks on lines l1 to l2 are, before or after :move
// takes them to other lines, so that undo and redo put them back there (nvi
// ex/ex_move.c). The previous-context mark is not one that moves.
func (s *screen) logMarks(l1, l2 int64) {
	for _, name := range s.marks.Names() {
		if mk, _ := s.marks.Get(name); name != mark.PrevContext && mk.Line >= l1 && mk.Line <= l2 {
			s.log.Mark(name, mk.Line, mk.Col)
			s.marks.Move(name, mk.Line)
		}
	}
}

// moveMarks moves the marks on lines l1 to l2 to the copy of those lines that
// begins at line to.
func (s *screen) moveMarks(l1, l2, to int64) {
	for _, name := range s.marks.Names() {
		if mk, _ := s.marks.Get(name); name != mark.PrevContext && mk.Line >= l1 && mk.Line <= l2 {
			s.marks.Move(name, to+mk.Line-l1)
		}
	}
}

// undoHooks keeps line-numbered state in step while u, U or :undo replays
// the log. nvi's undo goes through db_insert/db_delete, so line_insdel moves
// the marks and the :g lines and scr_update the other screens on the file
// (common/vi_db.c), and it puts back the marks logged when their lines were
// deleted (common/log.c LOG_MARK). The returned func removes the hooks.
func (s *screen) undoHooks() func() {
	s.log.OnLine = s.undoLineChanged
	s.log.OnMark = func(name rune, lno int64, col int) {
		s.marks.Restore(name, mark.Mark{Line: lno, Col: col})
	}
	// The lines the step adds, deletes and changes are reported (nvi
	// log_backward / log_forward count them in sp->rptlines).
	s.log.OnSet = s.rptChange
	return func() { s.log.OnLine, s.log.OnMark, s.log.OnSet = nil, nil, nil }
}

// undoLineChanged is the undo log's OnLine hook: delta is +1 for a line undo
// or redo inserted at lno, -1 for one it deleted.
func (s *screen) undoLineChanged(lno, delta int64) {
	if delta > 0 {
		s.rpt[rptAdded] += delta
	} else {
		s.rpt[rptDeleted] -= delta
	}
	if delta > 0 {
		// nvi mark_insdel: the first line added to an empty file replaces
		// the empty line and moves no mark.
		if lno != 1 || s.store.Lines() >= 2 {
			s.marks.LinesInserted(lno, delta)
		}
		s.gMarksInserted(lno)
	} else {
		s.marks.LinesDeleted(lno, -delta)
		s.gMarksDeleted(lno)
	}
	s.linesChanged(lno, delta)
}

// gMarksInserted/gMarksDeleted mirror mark.Set's line fixups for the transient
// :g match list (see gMarks). They are no-ops when no global is running.
func (s *screen) gMarksInserted(at int64) {
	if s.gMarks == nil {
		return
	}
	s.gLastEdit = at
	s.gMarks.inserted(at)
}

func (s *screen) gMarksDeleted(at int64) {
	if s.gMarks == nil {
		return
	}
	s.gLastEdit = at
	s.gMarks.deleted(at)
}

// clampCursor keeps the cursor within the buffer and within its line. maxCol is
// the largest legal column: in command mode the cursor rests on the last rune
// (len-1), not past it.
func (s *screen) clampCursor() {
	n := s.lineCount()
	if s.cursor.Line < 1 {
		s.cursor.Line = 1
	}
	if s.cursor.Line > n {
		s.cursor.Line = n
	}
	llen := s.lineLen(s.cursor.Line)
	max := llen - 1
	if s.mode == ModeInsert || s.mode == ModeReplace {
		max = llen // insert mode may sit just past the end
	}
	if max < 0 {
		max = 0
	}
	if s.cursor.Col < 0 {
		s.cursor.Col = 0
	}
	if s.cursor.Col > max {
		s.cursor.Col = max
	}
	// Command mode does not rest on a combining mark: it draws on the
	// preceding character and has no column. Insert and replace may sit
	// before one.
	if s.mode != ModeInsert && s.mode != ModeReplace {
		s.cursor.Col = snapCommandCol(s.lineView(s.cursor.Line), s.cursor.Col)
	}
}

// textCols returns the number of columns available for buffer text after the
// line-number gutter.
func (s *screen) textCols() int {
	w := s.cols - GutterWidth(s.lineCount(), s.opts.Bool("number"))
	if w < 1 {
		w = 1
	}
	return w
}

// dlCacheMin is the smallest bound on the display memo; see dlCacheLimit.
const dlCacheMin = 512

// dlCacheLimit bounds the memo so navigating a large file (which never edits,
// so never invalidates anything) cannot grow it without limit. On overflow
// the cache is cleared; the next paint simply refills the visible rows. The
// bound is a few screens' worth of lines, which covers a repaint plus the
// scroll math around it: an inserted or deleted line costs one pass over the
// cache (see dlApplyChanges), so the cache must stay small for that to be
// cheap.
func (s *screen) dlCacheLimit() int {
	if n := 4 * s.rows; n > dlCacheMin {
		return n
	}
	return dlCacheMin
}

// dlEntry is one display memo entry: the DisplayLine handed out, the full
// widths slice behind it, and the line's total display width.
//
// widths may have spare capacity; dl.Widths is the same slice clipped to its
// length, so nothing outside the memo can write past it. A stale entry is one
// whose line was Set since it was built; it is kept only as a starting point
// for extendEntry and is never returned as is.
type dlEntry struct {
	dl     DisplayLine
	widths []int32
	width  int // DisplayLineWidth(dl)
	stale  bool
}

// displayLine returns the DisplayLine for line lno, memoized across input events.
// DisplayLine is a pure function of the line's runes, the tabstop, and the list
// option. The memo is brought up to date with the buffer on every call (see
// dlSync), so a returned DisplayLine is always current.
func (s *screen) displayLine(lno int64) DisplayLine { return s.dlLookup(lno).dl }

// displayWidth returns the total display width (columns) of line lno, with tabs
// and control characters expanded per the tabstop and list option. It is
// memoized with the DisplayLine, so the scroll math can ask for it per line on
// every keystroke without rescanning long lines.
func (s *screen) displayWidth(lno int64) int { return s.dlLookup(lno).width }

func (s *screen) dlLookup(lno int64) *dlEntry {
	tab := s.opts.Int("tabstop")
	list := s.opts.Bool("list")
	fold := s.rowFold()
	if text, ok := s.ghost.shown(s, lno); ok {
		// The line with the change still to be typed over is built fresh
		// and not memoized: the buffer line does not hold that text.
		dl := makeDisplayLineF(text, tab, list, s.printSet(), fold)
		ent := &dlEntry{dl: dl, widths: dl.Widths, width: DisplayLineWidth(dl)}
		ent.dl.Widths = clipWidths(ent.widths)
		return ent
	}
	if s.dlSync(tab, list, fold) {
		if ent, ok := s.dlCache[lno]; ok {
			if !ent.stale {
				return ent
			}
			// The line was edited since ent was built. ent still describes the
			// old content exactly; if the line merely grew at its end
			// (insert-mode typing), extend ent instead of rebuilding it.
			if cur := s.lineView(lno); extendsLine(cur, ent.dl.Text) {
				extendEntry(ent, cur, tab, list, s.printSet(), fold)
				return ent
			}
			delete(s.dlCache, lno)
		}
	}
	if len(s.dlCache) >= s.dlCacheLimit() {
		clear(s.dlCache)
	}
	// The line is the store's immutable slice: makeDisplayLine keeps it as
	// Text, and neither the memo nor any frontend writes to Text.
	dl := makeDisplayLineF(s.lineView(lno), tab, list, s.printSet(), fold)
	ent := &dlEntry{dl: dl, widths: dl.Widths, width: DisplayLineWidth(dl)}
	ent.dl.Widths = clipWidths(ent.widths)
	s.dlCache[lno] = ent
	return ent
}

// extendsLine reports whether cur is old with zero or more runes appended,
// sharing old's storage. Both are store slices (buffer.LineStore.View), and the
// store never writes into a slice it has handed out: it only appends past the
// end of everything it has handed out (Extend) or installs a new slice. So if
// cur starts at the same address as old and is at least as long, cur[:len(old)]
// holds exactly old's runes, and only the tail needs examining. The memo entry
// holding old keeps old's array alive, so the address cannot have been
// recycled for unrelated content.
func extendsLine(cur, old []rune) bool {
	return len(old) > 0 && len(cur) >= len(old) && &cur[0] == &old[0]
}

// extendEntry updates ent, built for a prefix of cur, to describe cur: it
// computes widths only for the appended runes, starting at the display column
// where the old text ended. ent.widths is extended with append; its spare
// capacity has never been handed out (dl.Widths is always clipped) and the
// memo is the only holder of the full slice, so the write cannot disturb a
// DisplayLine returned earlier.
func extendEntry(ent *dlEntry, cur []rune, tab int, list bool, ps *PrintSet, fold rowFold) {
	col := ent.width
	if list {
		col-- // the trailing $ is not part of the text
	}
	n := len(ent.widths)
	w := appendFoldWidths(ent.widths, cur[len(ent.dl.Text):], col, tab, list, ps, fold)
	for _, rw := range w[n:] {
		col += int(rw)
	}
	if list {
		col++
	}
	ent.widths = w
	ent.dl.Text = cur
	ent.dl.Widths = clipWidths(w)
	ent.width = col
	ent.stale = false
}

func clipWidths(w []int32) []int32 { return w[:len(w):len(w)] }

// printSet returns the noprint and octal options for the display, or nil when
// noprint is empty and octal is off (the usual case). A character in print
// too is shown as it is: nvi looks there first (common/key.c v_key_name).
// Control characters stay ^X, print or not; nvi writes them to the terminal
// (D140).
func (s *screen) printSet() *PrintSet {
	np, octal := s.opts.Str("noprint"), s.opts.Bool("octal")
	if pr := s.opts.Str("print"); np != "" && pr != "" {
		np = strings.Map(func(r rune) rune {
			if strings.ContainsRune(pr, r) {
				return -1
			}
			return r
		}, np)
	}
	if np == "" && !octal {
		return nil
	}
	return &PrintSet{NoPrint: []rune(np), Octal: octal}
}

// dlSync makes dlCache describe the current buffer, log, and options, and
// reports whether it may still hold entries (false after a full reset). It
// replays the log's change journal since dlGen; a change of log (a new or
// swapped buffer), a log that cannot account for every change since dlGen,
// or a tabstop/list/row-fold change clears the cache instead.
func (s *screen) dlSync(tab int, list bool, fold rowFold) bool {
	gen := s.log.Gen()
	if s.dlReady && s.dlLog == s.log && s.dlTab == tab && s.dlList == list && s.dlFold == fold {
		if s.dlGen == gen {
			return true
		}
		if changes, ok := s.log.ChangesSince(s.dlGen); ok {
			s.dlApplyChanges(changes)
			s.dlGen = gen
			return true
		}
	}
	if s.dlCache == nil {
		s.dlCache = make(map[int64]*dlEntry)
	} else {
		clear(s.dlCache)
	}
	s.dlLog = s.log
	s.dlGen = gen
	s.dlTab = tab
	s.dlList = list
	s.dlFold = fold
	s.dlReady = true
	return false
}

// dlApplyChanges invalidates the memo entries that a run of store mutations
// affected. Each change's line is numbered as the buffer was when that change
// was applied. Let m be the lowest line any insert or delete in the run named.
// Every line numbered m or higher may have been renumbered, so those entries
// are dropped. A line k below m is never renumbered (an insert or delete only
// renumbers the lines at or after its own position, which is at least m), so
// every change that names k means the same line throughout the run: entry k
// is out of date exactly when some Set in the run names it. Such an entry is
// marked stale rather than dropped, so dlLookup can extend it if the line only
// grew (see extendsLine).
func (s *screen) dlApplyChanges(changes []undo.Change) {
	if len(s.dlCache) == 0 {
		return
	}
	m := int64(-1)
	for _, c := range changes {
		if c.Kind != undo.LineChanged && (m < 0 || c.Line < m) {
			m = c.Line
		}
	}
	for _, c := range changes {
		if c.Kind == undo.LineChanged && (m < 0 || c.Line < m) {
			if ent, ok := s.dlCache[c.Line]; ok {
				ent.stale = true
			}
		}
	}
	if m >= 0 {
		for k := range s.dlCache {
			if k >= m {
				delete(s.dlCache, k)
			}
		}
	}
}

// displayColOf returns the display column at which rune index col begins on line
// lno.
func (s *screen) displayColOf(lno int64, col int) int {
	return DisplayColumn(s.displayLine(lno), col)
}

// displayCursorColOf returns the display column where the cursor should appear
// for rune index col on line lno (see CursorDisplayColumn).
func (s *screen) displayCursorColOf(lno int64, col int) int {
	return CursorDisplayColumn(s.displayLine(lno), col, s.mode)
}

// colAtDisplay returns the rune index whose cell span contains display column
// dcol on line lno (clamped to the last rune when dcol is past the line end).
func (s *screen) colAtDisplay(lno int64, dcol int) int {
	dl := s.displayLine(lno)
	runes := dl.Text
	c := 0
	for i := range runes {
		w := int(dl.Widths[i])
		if w == 0 {
			continue // a combining mark belongs to the previous character
		}
		if c+w > dcol {
			return i
		}
		c += w
	}
	return baseColLeft(runes, len(runes)-1)
}

// maintainedCol returns the rune column on line lno that vertical motions should
// land on, honoring the sticky-EOL flag.
func (s *screen) maintainedCol(lno int64) int {
	if s.desiredEOL {
		return baseColLeft(s.lineView(lno), s.lineLen(lno)-1)
	}
	return s.colAtDisplay(lno, s.desiredCol)
}

// rowFold returns how this screen folds a line onto its rows (see rowFold):
// the text columns of a line's first row, after the number gutter, and the
// full width for the rows after it.
func (s *screen) rowFold() rowFold {
	if s.cols < 1 || s.leftright() {
		return rowFold{}
	}
	g := min(max(s.gutterW(), 0), s.cols-1)
	return rowFold{first: s.cols - g, rest: s.cols}
}

// gutterW is the active line-number gutter width (0 unless :set number).
func (s *screen) gutterW() int {
	return GutterWidth(s.lineCount(), s.opts.Bool("number"))
}

// screenLines returns the number of physical screen rows line lno occupies
// (at least 1). With :set number the gutter is drawn once, on the first row,
// and continuation rows wrap at the full screen width (nvi vs_screens).
func (s *screen) screenLines(lno int64) int {
	if s.leftright() {
		return 1 // nvi vs_screens: left-right screens are always 1
	}
	ent := s.dlLookup(lno)
	w := ent.width
	if s.inputCell(lno, ent.dl) {
		w++
	}
	return WrapRowCount(w, s.cols, s.gutterW())
}

// inputCell reports whether line lno, shown as dl, has a blank cell for the
// cursor after its text (DisplayLine.InputCell): while text is typed at the
// end of the line, as nvi's v_txt.c keeps a CH_CURSOR character there
// (TXT_APPENDEOL). On a leftright screen it matters only with list, whose $
// comes after it.
func (s *screen) inputCell(lno int64, dl DisplayLine) bool {
	return lno == s.cursor.Line && (s.mode == ModeInsert || s.mode == ModeReplace) &&
		s.cursor.Col+s.phOn >= len(dl.Text) && (dl.List || !s.leftright())
}

// rowAddr addresses one physical screen row: a buffer line and which of its
// wrapped sub-rows (0-based). It is the counterpart of nvi's SMAP entry
// (lno, soff), which the scrolling and screen-positioning commands (^F ^B ^D
// ^U, H M L) move over -- those commands work in screen rows, not lines.
type rowAddr struct {
	lno int64
	sub int
}

// rowAfter reports whether row a lies below row b.
func rowAfter(a, b rowAddr) bool {
	return a.lno > b.lno || a.lno == b.lno && a.sub > b.sub
}

// cursorRowAddr returns the screen row holding the cursor (nvi vs_sm_cursor).
func (s *screen) cursorRowAddr() rowAddr {
	sub, _ := WrapCellPos(s.displayColOf(s.cursor.Line, s.cursor.Col), s.cols, s.gutterW())
	if max := s.screenLines(s.cursor.Line) - 1; sub > max {
		sub = max
	}
	return rowAddr{s.cursor.Line, sub}
}

// advanceRows walks a forward by up to n screen rows, stopping at the last
// row of the last buffer line, and returns the new address and the rows
// actually moved.
func (s *screen) advanceRows(a rowAddr, n int) (rowAddr, int) {
	last := s.lineCount()
	moved := 0
	for moved < n {
		switch {
		case a.sub+1 < s.screenLines(a.lno):
			a.sub++
		case a.lno < last:
			a.lno++
			a.sub = 0
		default:
			return a, moved
		}
		moved++
	}
	return a, moved
}

// retreatRows walks a backward by up to n screen rows, stopping at the first
// row of line 1.
func (s *screen) retreatRows(a rowAddr, n int) (rowAddr, int) {
	moved := 0
	for moved < n {
		switch {
		case a.sub > 0:
			a.sub--
		case a.lno > 1:
			a.lno--
			a.sub = s.screenLines(a.lno) - 1
		default:
			return a, moved
		}
		moved++
	}
	return a, moved
}

// rowStartCol returns the rune column of the first character shown on screen
// row a (nvi SMAP c_sboff).
func (s *screen) rowStartCol(a rowAddr) int {
	if s.leftright() {
		c, _ := s.lrRowStart(a.lno)
		return c
	}
	if a.sub == 0 {
		return 0
	}
	return s.colAtDisplay(a.lno, WrapRowStart(a.sub, s.cols, s.gutterW()))
}

// nnbFrom returns the column of the first non-blank rune at or after off on
// line lno, or the last character when the rest of the line is blank (nvi
// nonblank with a starting offset; H/M/L land on the next nonblank of their
// screen row). An off past the end of the line gives column 0, as in nvi:
// on a leftright screen a line that ends left of the shift starts its row
// there.
func (s *screen) nnbFrom(lno int64, off int) int {
	r := s.lineView(lno)
	if len(r) == 0 {
		return 0
	}
	if off >= len(r) {
		return 0
	}
	for i := off; i < len(r); i++ {
		if r[i] != ' ' && r[i] != '\t' {
			return i
		}
	}
	return len(r) - 1
}

// applyWindowOption re-derives the window option and the vi map after a
// geometry change (nvi f_lines): a default or no-longer-fitting window tracks
// the new text-row count; an explicitly set smaller value survives.
func (s *screen) applyWindowOption() {
	if w := s.opts.Int("window"); !s.winUserSet || w <= 0 || w > s.rows {
		s.opts.setGeomDefault("window", s.rows)
		s.winUserSet = false
	}
	s.mapRows = s.windowVal()
	s.minMapRows = s.mapRows
	// nvi f_lines: a geometry change also re-derives the related scroll
	// value (displayed by :set all; vi's ^D/^U use defscroll, not this).
	s.opts.setGeomDefault("scroll", s.windowVal()/2)
}

// windowVal is the effective window option value (nvi O_WINDOW after
// f_window's clamp): at most the text rows, at least 1. The vi map default
// and the ^F/^B paging distance derive from it.
func (s *screen) windowVal() int {
	w := s.opts.Int("window")
	if w <= 0 || w > s.rows {
		return s.rows
	}
	return w
}

// effectiveMapRows returns the active map height, defaulting to the full screen.
func (s *screen) effectiveMapRows() int {
	if s.mapRows <= 0 || s.mapRows > s.rows {
		return s.rows
	}
	return s.mapRows
}

// scrollToCursor moves the screen map so the cursor is on the screen (nvi
// vs_paint section 6, see paintPosition). centerNext asks for the cursor line
// in the middle of the map instead (SC_SCR_CENTER on a reformat).
func (s *screen) scrollToCursor() {
	if s.rows <= 0 {
		return
	}
	if s.top < 1 {
		s.setTop(1)
	}
	defer s.smRecord()
	// nvi vs_paint 7e: after the map is placed, shift a leftright screen
	// sideways to the cursor.
	defer s.lrAdjust()
	if s.topSub > 0 && s.smTopEdited() {
		s.topSub = 0
	}
	// The top line may have lost the row the screen started on (vs_sm_fill
	// OOBLNO P_TOP on a reformat).
	s.smFillTopOOB()
	if s.centerNext {
		s.centerNext, s.topNext = false, false
		s.smFillMiddle(s.cursor.Line)
		s.paintAdjust()
		return
	}
	if s.topNext {
		s.topNext = false
		s.setTop(clampLine(s, s.cursor.Line))
		s.paintAdjust()
		return
	}
	// The common keystroke leaves the cursor on a line that is wholly on a
	// full-height screen, where nvi does nothing.
	if s.topSub == 0 && !s.isSmall() && s.cursorVisibleFast() &&
		(s.cursor.Line != s.top || s.screenLines(s.top) <= s.mapH()) {
		return
	}
	s.paintPosition()
}

// visMemo records, for the viewport top and cursor line of the last
// scrollFull, the screen rows taken by lines top..line, so that the common
// keystroke -- one that leaves top and the cursor line alone and edits at most
// the cursor line -- can repeat the visibility test without walking every
// visible line. Every input the row count depends on is recorded with it.
type visMemo struct {
	ok         bool
	log        *undo.Log
	gen        uint64
	top, line  int64
	used       int // screen rows of lines top..line, at most mapH
	lineRows   int // screen rows of line itself
	mapH, cols int
	gutter     int
	tab        int
	list       bool
	leftright  bool
	input      bool // line has the cursor's own cell (inputCell)
}

// cursorVisibleFast reports whether the cursor line is certainly visible from
// the current top, that is, whether scrollFull would find top <= cursor line
// <= bottomLine(top). A false result means "not known to be visible": the
// caller runs the full test. bottomLine includes line c (c > top) exactly when
// lines top..c fit in the map, so the test is rows(top..c) <= mapH. The sum is
// memoized and reused while top, the cursor line, the geometry, the tabstop,
// list, number and leftright options and the log are unchanged and the only
// edits since were Sets of the cursor line itself, whose new row count is
// substituted.
// Anything else recomputes the sum.
func (s *screen) cursorVisibleFast() bool {
	v := &s.vis
	c := s.cursor.Line
	mapH := s.effectiveMapRows()
	g := s.gutterW()
	tab := s.opts.Int("tabstop")
	list := s.opts.Bool("list")
	lr := s.leftright()
	in := !lr && s.inputCell(c, s.displayLine(c))
	if c < s.top || c > s.lineCount() || mapH <= 0 {
		v.ok = false
		return false
	}
	gen := s.log.Gen()
	if v.ok && v.log == s.log && v.top == s.top && v.line == c && v.mapH == mapH &&
		v.cols == s.cols && v.gutter == g && v.tab == tab && v.list == list && v.leftright == lr && v.input == in {
		if v.gen == gen {
			return true
		}
		if changes, ok := s.log.ChangesSince(v.gen); ok && onlySetsOf(changes, c) {
			r := s.screenLines(c)
			v.used += r - v.lineRows
			v.lineRows = r
			v.gen = gen
			if v.used <= mapH {
				return true
			}
			v.ok = false
			return c == s.top
		}
	}
	// Recompute. rowsBetween saturates at its cap, so a sum above mapH (the
	// cursor line is off the bottom) is never memoized.
	used := s.rowsBetween(s.top, c+1, mapH+1)
	if used > mapH {
		v.ok = false
		return c == s.top
	}
	*v = visMemo{ok: true, log: s.log, gen: gen, top: s.top, line: c, used: used,
		lineRows: s.screenLines(c), mapH: mapH, cols: s.cols, gutter: g, tab: tab, list: list, leftright: lr, input: in}
	return true
}

// onlySetsOf reports whether every change is a Set of line lno.
func onlySetsOf(changes []undo.Change, lno int64) bool {
	for _, ch := range changes {
		if ch.Kind != undo.LineChanged || ch.Line != lno {
			return false
		}
	}
	return true
}

// rowsBetween returns the number of screen rows spanned by buffer lines [a, b)
// (a <= b), saturating at cap (nvi vs_sm_nlines with a capped count). Used to
// measure how far the cursor sits from a viewport edge or a file boundary.
func (s *screen) rowsBetween(a, b int64, cap int) int {
	n := 0
	for ln := a; ln < b; ln++ {
		n += s.screenLines(ln)
		if n >= cap {
			return cap
		}
	}
	return n
}

// bottomLine returns the last buffer line visible when the viewport starts at
// top, accounting for line wrapping within the active map.
func (s *screen) bottomLine(top int64) int64 {
	mapH := s.effectiveMapRows()
	if mapH <= 0 {
		return top
	}
	used := 0
	last := top
	for ln := top; ln <= s.lineCount(); ln++ {
		r := s.screenLines(ln)
		if used > 0 && used+r > mapH {
			break
		}
		used += r
		last = ln
		if used >= mapH {
			break
		}
	}
	return last
}

// halfPage is the ^D/^U scroll size (nvi defscroll): an explicit count sticks in
// defScroll, otherwise it is half the window rounded up, matching nvi's
// (O_WINDOW+1)/2 default.
func (s *screen) halfPage() int {
	if s.defScroll > 0 {
		return s.defScroll
	}
	if s.rows <= 0 {
		return 1
	}
	return (s.rows + 1) / 2
}
