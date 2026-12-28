// Package mark tracks named buffer positions (vi marks) and keeps them correct
// as lines are inserted and deleted. It corresponds to nvi's mark handling
// (common/mark.c): marks are named by a rune (a-z, plus the ' and ` context
// marks), a mark on a deleted line becomes invalid, and marks below an edit
// shift to follow their line.
//
// Phase 1 implements line-granular fixups -- the structural part shared with
// the buffer/undo layer. Intra-line column fixups (a mark moving when text is
// inserted or deleted within its own line) are applied by the editing
// operations in the vi phase.
package mark

// Mark is a named position. Line is 1-based; Col is a 0-based rune index. When
// Deleted is true the mark's line was removed and the mark no longer resolves
// to a position (vi reports "Mark ... not set" / nonexistent).
type Mark struct {
	Line    int64
	Col     int
	Deleted bool

	// byUndo marks a mark that an undo or redo put back (Restore) rather
	// than the user set: nvi's LMARK without MARK_USERSET.
	byUndo bool
}

// PrevContext is the previous-context mark name. nvi keeps a single "absolute"
// mark; common/mark.c (ABSMARK1 is the single quote, ABSMARK2 the backquote)
// translates a backquote reference to a single quote on every set and get, so
// all of these name the same position:
//
//	m'  m`  ''  ``
//
// normName replicates that translation.
const PrevContext = '\''

func normName(name rune) rune {
	if name == '`' {
		return PrevContext
	}
	return name
}

// Set holds the marks for one buffer.
type Set struct {
	m map[rune]Mark
}

// New returns an empty mark set.
func New() *Set { return &Set{m: make(map[rune]Mark)} }

// Get returns the mark named name and whether it is set and not deleted.
func (s *Set) Get(name rune) (Mark, bool) {
	mk, ok := s.m[normName(name)]
	if !ok || mk.Deleted {
		return Mark{}, false
	}
	return mk, true
}

// Deleted reports whether mark name was set but its line has since been deleted.
func (s *Set) Deleted(name rune) bool {
	mk, ok := s.m[normName(name)]
	return ok && mk.Deleted
}

// Set records mark name at the given position, clearing any deleted state.
func (s *Set) Set(name rune, mk Mark) {
	mk.Deleted = false
	mk.byUndo = false
	s.m[normName(name)] = mk
}

// Restore puts mark name back at mk, as an undo or redo replaying a logged
// mark does (nvi common/mark.c mark_set with userset 0): it happens only if
// the mark is not set, has been deleted, or was itself put back by an undo; a
// mark the user has set since is left alone.
func (s *Set) Restore(name rune, mk Mark) {
	name = normName(name)
	if cur, ok := s.m[name]; ok && !cur.Deleted && !cur.byUndo {
		return
	}
	mk.Deleted = false
	mk.byUndo = true
	s.m[name] = mk
}

// EachOn calls f for each valid mark on line lno.
func (s *Set) EachOn(lno int64, f func(name rune, mk Mark)) {
	for name, mk := range s.m {
		if !mk.Deleted && mk.Line == lno {
			f(name, mk)
		}
	}
}

// Move puts the valid mark name on line lno, keeping its column, as :move does
// with a line's marks. It is no longer one the user set, so that an undo can
// put it back (nvi ex/ex_move.c clears MARK_USERSET; see Restore).
func (s *Set) Move(name rune, lno int64) {
	name = normName(name)
	if mk, ok := s.m[name]; ok && !mk.Deleted {
		mk.Line = lno
		mk.byUndo = true
		s.m[name] = mk
	}
}

// Clear removes mark name entirely.
func (s *Set) Clear(name rune) { delete(s.m, normName(name)) }

// Names returns the names of all currently valid (non-deleted) marks.
func (s *Set) Names() []rune {
	out := make([]rune, 0, len(s.m))
	for name, mk := range s.m {
		if !mk.Deleted {
			out = append(out, name)
		}
	}
	return out
}

// LinesInserted updates marks after n lines are inserted so that the first new
// line is at `at`. Marks at or below `at` shift down by n.
func (s *Set) LinesInserted(at, n int64) {
	if n <= 0 {
		return
	}
	for name, mk := range s.m {
		if mk.Deleted {
			continue
		}
		if mk.Line >= at {
			mk.Line += n
			s.m[name] = mk
		}
	}
}

// LinesDeleted updates marks after the n lines [at, at+n) are removed. A mark
// on a deleted line is marked Deleted; a mark below the deleted range shifts up
// by n.
func (s *Set) LinesDeleted(at, n int64) {
	if n <= 0 {
		return
	}
	end := at + n // exclusive
	for name, mk := range s.m {
		if mk.Deleted {
			continue
		}
		switch {
		case mk.Line >= at && mk.Line < end:
			mk.Deleted = true
		case mk.Line >= end:
			mk.Line -= n
		}
		s.m[name] = mk
	}
}
