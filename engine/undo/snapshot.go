package undo

import "govi/engine/buffer"

// Session snapshots. A host that hands an edit session to another editor
// process (govi's :gui, which moves the terminal session into GoVi.app) has to
// carry the undo/redo stacks with the buffer text, or the user loses the
// ability to undo work done before the switch. Snapshot/Restore convert the
// log's private records to and from an exported, serializable form; the
// engine's session file (engine/session.go) is what actually encodes them.
//
// A snapshot holds only the committed stacks. An open (in-progress) change set
// is not part of it: snapshots are taken between commands, when no Begin is
// outstanding.

// Kind classifies a snapshot record's mutation. The values match the log's
// internal record kinds and are stable: they appear in session files.
type Kind int

const (
	KindSet    Kind = 0 // line replaced; Before and After both apply
	KindInsert Kind = 1 // line inserted; only After applies
	KindDelete Kind = 2 // line removed; only Before applies
	KindMark   Kind = 3 // mark Mark was at (Line, Col) before its line was removed
)

// Record is one line mutation in a change set. Before is the line's content
// prior to the mutation (set, delete); After is its content afterwards (set,
// insert). Text is carried as a string because a store line is a []rune whose
// runes are always valid (the loader decodes to runes on read), so the
// conversion is lossless.
type Record struct {
	Kind   Kind   `json:"kind"`
	Line   int64  `json:"line"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	Mark   string `json:"mark,omitempty"` // KindMark: the mark's name
	Col    int    `json:"col,omitempty"`  // KindMark: the mark's column
}

// ChangeSet is one undo unit: the records of a single command, plus the cursor
// positions an undo (Before) and a redo (After) restore.
type ChangeSet struct {
	Records []Record `json:"records"`
	Before  Pos      `json:"before"`
	After   Pos      `json:"after"`

	// Log.NoEOL before and after the change.
	NoEOLBefore bool `json:"noeolBefore,omitempty"`
	NoEOLAfter  bool `json:"noeolAfter,omitempty"`
}

// Snapshot is a serializable copy of a log's undo and redo stacks, oldest
// change set first in each.
type Snapshot struct {
	Undo []ChangeSet `json:"undo,omitempty"`
	Redo []ChangeSet `json:"redo,omitempty"`
}

// Snapshot returns a copy of the committed undo and redo stacks. It is empty
// when a line in them has to be read from the file and cannot be: undoing the
// changes around a missing one would put wrong text in the buffer.
func (l *Log) Snapshot() Snapshot {
	undo, err := l.exportSets(l.undo)
	if err != nil {
		return Snapshot{}
	}
	redo, err := l.exportSets(l.redo)
	if err != nil {
		return Snapshot{}
	}
	return Snapshot{Undo: undo, Redo: redo}
}

// Restore replaces the undo and redo stacks with the snapshot's. The log's
// store must already hold the buffer content the snapshot was taken against;
// Restore does not touch the store.
func (l *Log) Restore(s Snapshot) {
	l.undo = importSets(s.Undo)
	l.redo = importSets(s.Redo)
	l.cur, l.pend = recList{}, false
	l.open = 0
	// The store is untouched, but a restored history is a new log as far as
	// any generation-keyed cache can tell: make every consumer start over.
	l.resetJournal()
}

func (l *Log) exportSets(sets []changeset) ([]ChangeSet, error) {
	if len(sets) == 0 {
		return nil, nil
	}
	out := make([]ChangeSet, len(sets))
	for i, cs := range sets {
		recs := make([]Record, cs.recs.Len())
		j := -1
		for r := range cs.recs.All() {
			j++
			if r.kind() == recMark {
				name, col := r.markAt()
				recs[j] = Record{Kind: KindMark, Line: r.lno(), Mark: string(name), Col: col}
				continue
			}
			before, err := l.store.Runes(r.before)
			if err != nil {
				return nil, err
			}
			after, err := l.store.Runes(r.after)
			if err != nil {
				return nil, err
			}
			recs[j] = Record{
				Kind:   Kind(r.kind()),
				Line:   r.lno(),
				Before: string(before),
				After:  string(after),
			}
		}
		out[i] = ChangeSet{
			Records: recs, Before: cs.before, After: cs.after,
			NoEOLBefore: cs.noEOLBefore, NoEOLAfter: cs.noEOLAfter,
		}
	}
	return out, nil
}

func importSets(sets []ChangeSet) []changeset {
	if len(sets) == 0 {
		return nil
	}
	var pk buffer.Packer
	out := make([]changeset, len(sets))
	for i, cs := range sets {
		var recs recList
		for _, r := range cs.Records {
			if r.Kind < KindSet || r.Kind > KindMark {
				continue // not of govi's making
			}
			nr := newRec(recKind(r.Kind), r.Line)
			nr.before, nr.after = pk.Pack([]rune(r.Before)), pk.Pack([]rune(r.After))
			if r.Kind == KindMark {
				var name rune
				if m := []rune(r.Mark); len(m) > 0 {
					name = m[0]
				}
				nr = newMarkRec(name, r.Line, r.Col)
			}
			recs.Append(nr)
		}
		out[i] = changeset{
			recs: recs, before: cs.Before, after: cs.After,
			noEOLBefore: cs.NoEOLBefore, noEOLAfter: cs.NoEOLAfter,
		}
	}
	return out
}
