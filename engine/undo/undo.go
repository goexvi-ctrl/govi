// Package undo provides multi-level undo/redo over a buffer.LineStore. Edits
// are made through a Log, which records each line mutation with the data needed
// to invert and to replay it. Mutations are grouped into change sets delimited
// by Begin/End; one Undo reverses the most recent change set and one Redo
// replays it, mirroring nvi's cursor-bracketed log records (common/log.c) but
// with an explicit redo stack.
package undo

import "govi/engine/buffer"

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
type rec struct {
	kind   recKind
	name   rune
	lno    int64
	col    int
	before []rune
	after  []rune
}

type changeset struct {
	recs   []rec
	before Pos // cursor before the change (undo lands here)
	after  Pos // cursor after the change (redo lands here)
}

// Log records edits to a LineStore and supports undo/redo.
type Log struct {
	store buffer.LineStore

	open    int   // nesting depth; Begin/End nest so a command made of sub-commands
	cur     []rec // (e.g. :g) records one undo group
	curFrom Pos

	undo []changeset
	redo []changeset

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
	if len(l.cur) > 0 {
		l.undo = append(l.undo, changeset{recs: l.cur, before: l.curFrom, after: cursor})
		l.redo = l.redo[:0]
	}
	l.cur = nil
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
// Every record keeps its line number, so UndoLineOnly (U) sees the same set of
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

// Insert inserts line before lno, recording the change. The after-image aliases
// the store's own immutable copy (Insert's return).
func (l *Log) Insert(lno int64, line []rune) {
	// The store clamps an out-of-range lno (e.g. Append(1) on an empty
	// buffer); clamp here too so the undo record and the change journal name
	// the line the store actually wrote.
	if n := l.store.Lines(); lno > n+1 {
		lno = n + 1
	} else if lno < 1 {
		lno = 1
	}
	stored := l.store.Insert(lno, line)
	l.record(rec{kind: recInsert, lno: lno, after: stored})
	l.note(LineInserted, lno)
}

// Append inserts line after lno, recording the change.
func (l *Log) Append(lno int64, line []rune) { l.Insert(lno+1, line) }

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

func (l *Log) record(r rec) {
	if l.open == 0 {
		// Defensive: an unbracketed edit becomes its own change set so it can
		// still be undone.
		l.cur = []rec{r}
		l.undo = append(l.undo, changeset{recs: l.cur})
		l.redo = l.redo[:0]
		l.cur = nil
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
	cs := l.undo[len(l.undo)-1]
	l.undo = l.undo[:len(l.undo)-1]
	for i := len(cs.recs) - 1; i >= 0; i-- {
		r := cs.recs[i]
		switch r.kind {
		case recSet:
			l.store.Set(r.lno, r.before)
			l.note(LineChanged, r.lno)
		case recInsert:
			l.store.Delete(r.lno)
			l.note(LineDeleted, r.lno)
			l.lineChanged(r.lno, -1)
		case recDelete:
			l.store.Insert(r.lno, r.before)
			l.note(LineInserted, r.lno)
			l.lineChanged(r.lno, 1)
		case recMark:
			l.markRestored(r)
		}
	}
	l.redo = append(l.redo, cs)
	return cs.before, true
}

// UndoLineOnly undoes the most recent change set, but only if every record in
// it is on line lno. It returns the restore cursor and whether it undid
// anything. This backs vi's U command, which restores the current line by
// rolling back the changes confined to it.
func (l *Log) UndoLineOnly(lno int64) (cursor Pos, ok bool) {
	if len(l.undo) == 0 {
		return Pos{}, false
	}
	cs := l.undo[len(l.undo)-1]
	for _, r := range cs.recs {
		if r.lno != lno {
			return Pos{}, false
		}
	}
	return l.Undo()
}

// Redo replays the most recently undone change set and returns the cursor
// position to restore. ok is false if there is nothing to redo.
func (l *Log) Redo() (cursor Pos, ok bool) {
	if len(l.redo) == 0 {
		return Pos{}, false
	}
	cs := l.redo[len(l.redo)-1]
	l.redo = l.redo[:len(l.redo)-1]
	for _, r := range cs.recs {
		switch r.kind {
		case recSet:
			l.store.Set(r.lno, r.after)
			l.note(LineChanged, r.lno)
		case recInsert:
			l.store.Insert(r.lno, r.after)
			l.note(LineInserted, r.lno)
			l.lineChanged(r.lno, 1)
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
