package undo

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
}

// Snapshot is a serializable copy of a log's undo and redo stacks, oldest
// change set first in each.
type Snapshot struct {
	Undo []ChangeSet `json:"undo,omitempty"`
	Redo []ChangeSet `json:"redo,omitempty"`
}

// Snapshot returns a copy of the committed undo and redo stacks.
func (l *Log) Snapshot() Snapshot {
	return Snapshot{Undo: exportSets(l.undo), Redo: exportSets(l.redo)}
}

// Restore replaces the undo and redo stacks with the snapshot's. The log's
// store must already hold the buffer content the snapshot was taken against;
// Restore does not touch the store.
func (l *Log) Restore(s Snapshot) {
	l.undo = importSets(s.Undo)
	l.redo = importSets(s.Redo)
	l.cur = nil
	l.open = 0
	// The store is untouched, but a restored history is a new log as far as
	// any generation-keyed cache can tell: make every consumer start over.
	l.resetJournal()
}

func exportSets(sets []changeset) []ChangeSet {
	if len(sets) == 0 {
		return nil
	}
	out := make([]ChangeSet, len(sets))
	for i, cs := range sets {
		recs := make([]Record, len(cs.recs))
		for j, r := range cs.recs {
			recs[j] = Record{
				Kind:   Kind(r.kind),
				Line:   r.lno,
				Before: string(r.before),
				After:  string(r.after),
			}
			if r.kind == recMark {
				recs[j].Mark, recs[j].Col = string(r.name), r.col
			}
		}
		out[i] = ChangeSet{Records: recs, Before: cs.before, After: cs.after}
	}
	return out
}

func importSets(sets []ChangeSet) []changeset {
	if len(sets) == 0 {
		return nil
	}
	out := make([]changeset, len(sets))
	for i, cs := range sets {
		recs := make([]rec, len(cs.Records))
		for j, r := range cs.Records {
			recs[j] = rec{
				kind:   recKind(r.Kind),
				lno:    r.Line,
				before: []rune(r.Before),
				after:  []rune(r.After),
			}
			if r.Kind == KindMark {
				if name := []rune(r.Mark); len(name) > 0 {
					recs[j].name = name[0]
				}
				recs[j].col = r.Col
			}
		}
		out[i] = changeset{recs: recs, before: cs.Before, after: cs.After}
	}
	return out
}
