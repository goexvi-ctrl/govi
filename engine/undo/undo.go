// Package undo provides multi-level undo/redo over a buffer.LineStore. Edits
// are made through a Log, which records each line mutation with the data needed
// to invert and to replay it. Mutations are grouped into change sets delimited
// by Begin/End; one Undo reverses the most recent change set and one Redo
// replays it, mirroring nvi's cursor-bracketed log records (common/log.c) but
// with an explicit redo stack.
package undo

import (
	"slices"

	"govi/engine/buffer"
)

// Pos is a cursor position recorded with a change set so undo/redo can restore
// where the user was. Line is 1-based; Col is a 0-based rune index.
type Pos struct {
	Line int64
	Col  int
}

type recKind uint8

const (
	recSet recKind = iota
	recInsert
	recDelete
	recMark
)

// rec captures one line mutation. before holds the prior line (set, delete);
// after holds the new line (set, insert). A recMark rec changes no line: it
// records mark name at (lno, col) as it was just before the line it was on was
// deleted (nvi common/log.c LOG_MARK, logged by mark_insdel).
//
// A recInsert rec into which later Sets of the same line were folded (see
// coalescible) has reset set, and before holds the line as it was inserted:
// what nvi's first LOG_LINE_RESET_B for the new line would hold, for U.
//
// rpt is separate from reset. nvi's text input db_sets only the first TEXT
// line (vi/v_txt.c txt_resolve) and only appends the rest, so undo/redo count
// a change for that one line (common/log.c LOG_LINE_RESET_B / _F) and a
// delete or add for every line. reset is set for any insert that was later
// rewritten, which is also how U finds the inserted image; counting every
// such line as changed over-reports a counted o (D476). rpt is set only on
// the line o/O opened and the line cc/S left in its place: the lines nvi
// db_sets. It is not saved in a snapshot, same as reset.
//
// typed marks a line text input added for a <CR> (or a wrapmargin break):
// nvi keeps such a line in its TEXT chain and txt_resolve db_appends it with
// its final text, so nvi's log has no LOG_LINE_RESET_B for it and U
// (log_setline) leaves it as it is (D502). A Set folded into a typed insert
// does not make it reset, and LineUndo passes over it.
type rec struct {
	kind   recKind
	reset  bool
	rpt    bool
	typed  bool
	name   rune
	lno    int64
	col    int
	before []rune
	after  []rune
}

type changeset struct {
	recs   []rec
	before Pos // cursor before the change (undo lands here)
	after  Pos // cursor after the change (redo lands here); see Settle
}

// Log records edits to a LineStore and supports undo/redo.
type Log struct {
	store buffer.LineStore

	open    int   // nesting depth; Begin/End nest so a command made of sub-commands
	cur     []rec // (e.g. :g) records one undo group
	curFrom Pos

	undo []changeset
	redo []changeset

	// settle: the after cursor of the newest change set is provisional
	// until Settle fixes it (see Settle).
	settle bool

	// anchor is the cursor at the last Settle or Anchor (nvi's
	// ep->l_cursor); join marks the open change set as one begun by
	// BeginJoin.
	anchor   Pos
	anchored bool
	join     bool

	// gen counts content mutations. It increments once per store mutation
	// (including each line undo/redo restores) so callers can cheaply detect
	// "did the buffer content change since I last looked" -- e.g. to invalidate
	// a display cache.
	gen uint64

	// journal lists the most recent store mutations in the order they were
	// applied: journal[i] is the mutation that took the generation from
	// jbase+i to jbase+i+1, so gen == jbase+len(journal) always. ChangesSince
	// serves it to caches that want to invalidate only what changed. It is
	// bounded (see journalMax); a caller further behind than the journal
	// reaches must assume everything changed.
	journal []Change
	jbase   uint64

	// OnLine, when set, is called for each line Undo or Redo inserts (delta
	// +1) or deletes (delta -1) at lno, after the store changed, so a caller
	// can keep line-numbered state elsewhere in step (nvi's undo goes through
	// db_insert/db_delete, which update every screen on the file).
	OnLine func(lno, delta int64)

	// OnMark, when set, is called for each mark record Undo or Redo passes
	// (see Mark), so the caller can put the mark back where it was before its
	// line was deleted (nvi log_backward / log_forward LOG_MARK, mark_set with
	// userset 0).
	OnMark func(name rune, lno int64, col int)

	// OnSet, when set, is called for each line Undo or Redo changes in
	// place at lno: a set record, and an insert marked rpt (the line o/O
	// opened, or the line cc/S left, which nvi db_sets), for the report
	// counts (nvi common/log.c LOG_LINE_RESET_B / _F). A later line of the
	// same input is only appended, so it is not reported as changed.
	OnSet func(lno int64)
}

func (l *Log) lineSet(lno int64) {
	if l.OnSet != nil {
		l.OnSet(lno)
	}
}

func (l *Log) markRestored(r rec) {
	if l.OnMark != nil {
		l.OnMark(r.name, r.lno, r.col)
	}
}

func (l *Log) lineChanged(lno, delta int64) {
	if l.OnLine != nil {
		l.OnLine(lno, delta)
	}
}

// ChangeKind classifies a journaled store mutation.
type ChangeKind uint8

const (
	LineChanged  ChangeKind = iota // line Line's content was replaced
	LineInserted                   // a line was inserted at Line; lines >= Line moved down one
	LineDeleted                    // line Line was removed; lines > Line moved up one
)

// Change is one store mutation, with Line numbered as the buffer was at the
// moment the mutation was applied.
type Change struct {
	Kind ChangeKind
	Line int64
}

// journalMax bounds the journal. A consumer that falls further behind (a large
// :%s, a big undo) gets ok=false from ChangesSince and starts over, which is
// what it would choose anyway for that many changes.
const journalMax = 1024

// New returns a Log that edits store.
func New(store buffer.LineStore) *Log { return &Log{store: store} }

// Gen returns the current edit generation. It changes whenever any line content
// is mutated through this log (edits, undo, or redo).
func (l *Log) Gen() uint64 { return l.gen }

// ChangesSince returns the store mutations applied after generation since, in
// order, so that a cache built at generation since can be brought up to date.
// ok is false when the journal no longer reaches back that far (or since is
// not a generation of this log); the caller must then treat every line as
// changed. The returned slice aliases the journal and is valid only until the
// next mutation.
func (l *Log) ChangesSince(since uint64) (changes []Change, ok bool) {
	if since < l.jbase || since > l.gen {
		return nil, false
	}
	return l.journal[since-l.jbase:], true
}

// note journals one store mutation and advances the generation. Every store
// mutation made through the log goes through here.
func (l *Log) note(kind ChangeKind, lno int64) {
	if len(l.journal) >= journalMax {
		// Drop the older half; consumers that far behind start over.
		half := len(l.journal) / 2
		n := copy(l.journal, l.journal[half:])
		l.journal = l.journal[:n]
		l.jbase += uint64(half)
	}
	l.journal = append(l.journal, Change{kind, lno})
	l.gen++
}

// resetJournal advances the generation without describing the change, so every
// consumer starts over. Used when the log's history is replaced wholesale.
func (l *Log) resetJournal() {
	l.gen++
	l.journal = l.journal[:0]
	l.jbase = l.gen
}

// Begin opens a change set; cursor is where the cursor was before the edits.
// Begin/End nest: a command implemented by running sub-commands (e.g. :g, which
// runs an ex command per matching line) wraps the whole run in an outer
// Begin/End so all the sub-edits collapse into a single undo group. Only the
// outermost Begin sets the starting cursor.
func (l *Log) Begin(cursor Pos) {
	if l.open == 0 {
		l.cur = nil
		l.curFrom = cursor
	}
	l.open++
}

// BeginJoin opens a change set for a command run from a map with no log
// point before it (nvi vi/vi.c: the vi loop calls log_cursor only when no
// mapped keys are waiting). nvi has one undo event per log_cursor, so such
// a change starts at the cursor of the last Settle or Anchor, not at cursor,
// and is added to the newest change set if no Settle, Undo or Redo came
// since that one was committed: 'u' after a map undoes everything the map
// did and returns to where it was typed (D283).
func (l *Log) BeginJoin(cursor Pos) {
	if l.open == 0 {
		if l.anchored {
			cursor = l.anchor
		}
		l.Begin(cursor)
		l.join = true
		return
	}
	l.Begin(cursor)
}

// Anchor records cursor as where the next change set begun by BeginJoin
// starts, without settling the newest change set (nvi log_cursor when no
// change was made since the last one).
func (l *Log) Anchor(cursor Pos) { l.anchor, l.anchored = cursor, true }

// Pending reports whether a change set is open and has recorded mutations.
// The buffer may differ from the last saved copy even before End runs (e.g.
// while still in insert mode).
func (l *Log) Pending() bool { return l.open > 0 && len(l.cur) > 0 }

// End closes the current change set; cursor is where the cursor ended up. An
// empty change set (no mutations) is discarded. Any non-empty change set clears
// the redo stack. Inner (nested) Ends only decrement the depth; the outermost
// End commits the accumulated group.
func (l *Log) End(cursor Pos) {
	if l.open == 0 {
		return
	}
	l.open--
	if l.open > 0 {
		return
	}
	join := l.join
	l.join = false
	if len(l.cur) > 0 {
		if n := len(l.undo); join && l.settle && n > 0 {
			l.undo[n-1].recs = append(l.undo[n-1].recs, l.cur...)
			l.undo[n-1].after = cursor
		} else {
			l.undo = append(l.undo, changeset{recs: l.cur, before: l.curFrom, after: cursor})
		}
		l.redo = l.redo[:0]
		l.settle = true
	}
	l.cur = nil
}

// Settle records cursor as the after cursor (where a redo lands, and the line
// U checks) of the newest change set, if no Settle has done so since it was
// committed. nvi writes this record (LOG_CURSOR_END) not when a change ends but
// when the next command starts (common/log.c log_cursor, called from the vi
// loop after each command and from the ex parser before each command), so it
// holds the cursor as the whole command left it: ":2,3d" then two ":u" put
// the cursor on line 2, where :d left it. Without a Settle the cursor given to
// End stands.
func (l *Log) Settle(cursor Pos) {
	if l.settle && l.open == 0 && len(l.undo) > 0 {
		l.undo[len(l.undo)-1].after = cursor
	}
	l.settle = false
	l.Anchor(cursor)
}

// beforeImage returns the current content of line lno for an undo record.
// It is the store's own slice (buffer.LineStore.View), not a copy: stored
// lines are immutable -- Set and Insert replace a line with a new slice and
// Extend only writes past the length of anything handed out -- so the slice
// keeps the line's content as of now for as long as the record holds it. The
// log never modifies a record's images; undo and redo hand them to the
// store's Set/Insert, which copy.
func (l *Log) beforeImage(lno int64) []rune {
	before, _ := l.store.View(lno)
	return before
}

// Set replaces line lno, recording the change. Both images alias store-owned
// immutable slices (beforeImage, and Set's return for the after-image), so
// recording costs no copy of the line.
func (l *Log) Set(lno int64, line []rune) {
	if l.coalesceSet(lno, line) {
		return
	}
	before := l.beforeImage(lno)
	stored := l.store.Set(lno, line)
	l.record(rec{kind: recSet, lno: lno, before: before, after: stored})
	l.note(LineChanged, lno)
}

// Touch records line lno as set to what it already holds: a change that
// changes nothing, but is a change set of its own for undo, redo and U.
// nvi's text input writes its line back when it ends whether or not
// anything was typed (vi/v_txt.c txt_resolve, db_set), so after "A<Esc>"
// u undoes that and rings no bell (D316). The store is not written. It
// does nothing outside a Begin/End bracket.
func (l *Log) Touch(lno int64) {
	if l.open == 0 {
		return
	}
	cur := l.beforeImage(lno)
	l.record(rec{kind: recSet, lno: lno, before: cur, after: cur})
}

// SetKnown is Set for callers that already hold the current content of lno
// (e.g. the substitute loop, which just read the line to compute the
// replacement). before must equal the line being replaced. The record takes
// its before-image from the store, as Set does, not from before, so the
// caller may keep using (and even modify) before.
func (l *Log) SetKnown(lno int64, before, line []rune) {
	l.Set(lno, line)
}

// Extend appends suffix to line lno, recording the change exactly as
// Set(lno, line+suffix) would. The store may grow the line in place (see
// buffer.LineStore.Extend), so with coalescing (below) typing at the end of a
// line costs amortized O(1) per rune in both copying and retained memory.
func (l *Log) Extend(lno int64, suffix []rune) {
	if last := l.coalescible(lno); last != nil {
		last.fold()
		last.after = l.store.Extend(lno, suffix)
		l.note(LineChanged, lno)
		return
	}
	before := l.beforeImage(lno)
	stored := l.store.Extend(lno, suffix)
	l.record(rec{kind: recSet, lno: lno, before: before, after: stored})
	l.note(LineChanged, lno)
}

// coalesceSet folds a Set of lno into the open change set's last record when
// coalescible allows it, and reports whether it did.
func (l *Log) coalesceSet(lno int64, line []rune) bool {
	last := l.coalescible(lno)
	if last == nil {
		return false
	}
	last.fold()
	last.after = l.store.Set(lno, line)
	l.note(LineChanged, lno)
	return true
}

// coalescible returns the open change set's last record if a new Set of lno
// may be folded into it, else nil. That is the case when the record already
// set or inserted the same line. Insert mode sets the current line once per
// typed character; recording each one would keep a before-image per keystroke
// for the life of the session (O(L^2) memory for a line of length L). The
// fold is exact: the last record is the most recent mutation, so nothing has
// renumbered or touched lno since, and replaying the merged record forward
// (redo) or backward (undo) gives the same buffer as replaying the two. Undo
// of a Set restores the first record's before-image; undo of an Insert deletes
// the line whatever it holds; redo writes the latest after-image either way.
// Every record keeps its line number, so LineUndo (U) sees the same set of
// lines. Only an open change set is folded: an unbracketed edit is committed
// as its own change set at once, so there is no "last record" to extend.
func (l *Log) coalescible(lno int64) *rec {
	if l.open == 0 || len(l.cur) == 0 {
		return nil
	}
	last := &l.cur[len(l.cur)-1]
	if last.lno != lno || (last.kind != recSet && last.kind != recInsert) {
		return nil
	}
	return last
}

// fold notes that a Set of the record's line is about to be folded into it:
// an insert record keeps the line as inserted (see rec).
func (r *rec) fold() {
	if r.kind == recInsert && !r.reset && !r.typed {
		r.reset, r.before = true, r.after
	}
}

// Insert inserts line before lno, recording the change. The after-image aliases
// the store's own immutable copy (Insert's return).
func (l *Log) Insert(lno int64, line []rune) { l.insert(lno, line, false) }

// InsertShared is Insert of a line that is never modified, such as a line of
// the store or of a register, which the store then keeps without a copy.
func (l *Log) InsertShared(lno int64, line []rune) {
	l.insertStored(lno, line, false, l.store.InsertShared)
}

// InsertResolved is Insert for a line nvi's text input will db_set: the line
// o/O opened, and the replacement line cc/S leaves. Undo and redo count it
// as changed as well as deleted or added (see rec.rpt).
func (l *Log) InsertResolved(lno int64, line []rune) { l.insert(lno, line, true) }

// AppendTyped is Append for a line text input adds after line lno for a
// <CR> (see rec.typed): U does not restore it.
func (l *Log) AppendTyped(lno int64, line []rune) {
	l.Insert(lno+1, line)
	if n := len(l.cur); l.open > 0 && n > 0 {
		l.cur[n-1].typed = true
	}
}

func (l *Log) insert(lno int64, line []rune, resolved bool) {
	l.insertStored(lno, line, resolved, l.store.Insert)
}

func (l *Log) insertStored(lno int64, line []rune, resolved bool, insert func(int64, []rune) []rune) {
	// The store clamps an out-of-range lno (e.g. Append(1) on an empty
	// buffer); clamp here too so the undo record and the change journal name
	// the line the store actually wrote.
	if n := l.store.Lines(); lno > n+1 {
		lno = n + 1
	} else if lno < 1 {
		lno = 1
	}
	stored := insert(lno, line)
	l.record(rec{kind: recInsert, lno: lno, after: stored, rpt: resolved})
	l.note(LineInserted, lno)
}

// SetFirst writes line 1 of an empty file as nvi's db_set does: log_line
// takes an empty line for the before-image when the file is empty
// (common/log.c), so undoing the change leaves line 1 in the file, empty,
// rather than taking it away (D324). In a file that a change emptied, undo
// does take it away: nvi leaves it there too, and undoing the rest then puts
// the old lines before an empty one that was never in the file (D579).
func (l *Log) SetFirst(line []rune) {
	if len(l.undo) > 0 || slices.ContainsFunc(l.cur, func(r rec) bool { return r.kind == recDelete }) {
		l.InsertResolved(1, line)
		return
	}
	stored := l.store.Insert(1, line)
	l.record(rec{kind: recSet, lno: 1, before: []rune{}, after: stored})
	l.note(LineInserted, 1)
}

// Append inserts line after lno, recording the change.
func (l *Log) Append(lno int64, line []rune) { l.Insert(lno+1, line) }

// AppendResolved is Append for a line nvi's text input will db_set (see
// InsertResolved).
func (l *Log) AppendResolved(lno int64, line []rune) { l.InsertResolved(lno+1, line) }

// Delete removes line lno, recording the change. The before-image aliases
// the store's immutable slice (beforeImage); the store drops its own
// reference on delete, so the record ends up the line's only holder.
func (l *Log) Delete(lno int64) {
	l.record(rec{kind: recDelete, lno: lno, before: l.beforeImage(lno)})
	l.store.Delete(lno)
	l.note(LineDeleted, lno)
}

// Mark records that mark name was at (lno, col) when the line it is on is about
// to be deleted: the caller logs it just before the Delete, as nvi's
// mark_insdel logs the mark before db_delete logs the line (common/mark.c,
// common/vi_db.c). Undo then reinserts the line and hands the mark to OnMark,
// which can restore it. It changes no line, so it is not journaled, and it is
// dropped outside a change set (an unbracketed Delete is its own change set).
func (l *Log) Mark(name rune, lno int64, col int) {
	if l.open == 0 {
		return
	}
	l.cur = append(l.cur, rec{kind: recMark, name: name, lno: lno, col: col})
}

// Grow makes room for n more records in the open change set, for a command
// that knows how many lines it changes.
func (l *Log) Grow(n int) {
	if l.open > 0 && n > 0 {
		l.cur = slices.Grow(l.cur, n)
	}
}

func (l *Log) record(r rec) {
	if l.open == 0 {
		// Defensive: an unbracketed edit becomes its own change set so it can
		// still be undone.
		l.cur = []rec{r}
		l.undo = append(l.undo, changeset{recs: l.cur})
		l.redo = l.redo[:0]
		l.cur = nil
		l.settle = false
		return
	}
	l.cur = append(l.cur, r)
}

// CanUndo reports whether there is a change set to undo.
func (l *Log) CanUndo() bool { return len(l.undo) > 0 }

// CanRedo reports whether there is a change set to redo.
func (l *Log) CanRedo() bool { return len(l.redo) > 0 }

// Undo reverses the most recent change set and returns the cursor position to
// restore. ok is false if there is nothing to undo.
func (l *Log) Undo() (cursor Pos, ok bool) {
	if len(l.undo) == 0 {
		return Pos{}, false
	}
	l.settle = false
	cs := l.undo[len(l.undo)-1]
	l.undo = l.undo[:len(l.undo)-1]
	for i := len(cs.recs) - 1; i >= 0; i-- {
		r := cs.recs[i]
		switch r.kind {
		case recSet:
			l.store.Set(r.lno, r.before)
			l.note(LineChanged, r.lno)
			l.lineSet(r.lno)
		case recInsert:
			// nvi counts the db_set of this line (rpt) even when the
			// undo then deletes it (LOG_LINE_RESET_B, then the append).
			if r.rpt {
				l.lineSet(r.lno)
			}
			l.store.Delete(r.lno)
			l.note(LineDeleted, r.lno)
			l.lineChanged(r.lno, -1)
		case recDelete:
			l.store.InsertShared(r.lno, r.before)
			l.note(LineInserted, r.lno)
			l.lineChanged(r.lno, 1)
		case recMark:
			l.markRestored(r)
		}
	}
	l.redo = append(l.redo, cs)
	return cs.before, true
}

// LineUndo is the walk of nvi's U (vi/v_undo.c v_Undo, common/log.c
// log_setline). It goes back over the newest change sets as long as one ended
// with the cursor on line lno, and stops after one that began on another line.
// n is the number of change sets it went over (none if the newest one ended
// on another line). line is how lno looked before them: the oldest
// before-image of lno in their records, or for a line they inserted and then
// changed, the line as inserted; found is false when none of their records
// changed lno. Lines they inserted or deleted, and changes to other lines, are
// not part of it. pure reports that they changed nothing but lno, so that n
// Undo calls restore exactly line.
//
// One case goes further than nvi: a change set that deleted line lno and
// inserted a new line in its place (cc, S) replaced the line, so the deleted
// text is the earlier image. nvi logs cc the same way and its U ignores the
// delete, so it empties the line; catalog D010 judges that an nvi bug.
func (l *Log) LineUndo(lno int64) (n int, line []rune, found, pure bool) {
	pure = true
	for i := len(l.undo) - 1; i >= 0; i-- {
		cs := l.undo[i]
		if cs.after.Line != lno {
			break
		}
		n++
		inserted := false // passed (backward) an insert of lno in this set
		for j := len(cs.recs) - 1; j >= 0; j-- {
			r := cs.recs[j]
			switch {
			case r.kind == recSet && r.lno == lno:
				line, found = r.before, true
			case r.kind == recInsert && r.lno == lno && r.typed:
				// nvi logs only the append of the line (rec.typed).
				pure = false
			case r.kind == recInsert && r.lno == lno:
				if r.reset {
					line, found = r.before, true
				}
				inserted, pure = true, false
			case r.kind == recDelete && r.lno == lno && inserted:
				line, found, inserted = r.before, true, false
			case r.kind != recMark:
				pure = false
			}
		}
		if cs.before.Line != lno {
			break
		}
	}
	return n, line, found, pure
}

// Redo replays the most recently undone change set and returns the cursor
// position to restore. ok is false if there is nothing to redo.
func (l *Log) Redo() (cursor Pos, ok bool) {
	if len(l.redo) == 0 {
		return Pos{}, false
	}
	l.settle = false
	cs := l.redo[len(l.redo)-1]
	l.redo = l.redo[:len(l.redo)-1]
	for _, r := range cs.recs {
		switch r.kind {
		case recSet:
			l.store.Set(r.lno, r.after)
			l.note(LineChanged, r.lno)
			l.lineSet(r.lno)
		case recInsert:
			l.store.InsertShared(r.lno, r.after)
			l.note(LineInserted, r.lno)
			l.lineChanged(r.lno, 1)
			if r.rpt {
				l.lineSet(r.lno)
			}
		case recDelete:
			l.store.Delete(r.lno)
			l.note(LineDeleted, r.lno)
			l.lineChanged(r.lno, -1)
		case recMark:
			l.markRestored(r)
		}
	}
	l.undo = append(l.undo, cs)
	return cs.after, true
}
