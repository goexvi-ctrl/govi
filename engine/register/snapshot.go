package register

import (
	"slices"

	"govi/engine/buffer"
)

// Session snapshots. Registers survive a session handed to another editor
// process (govi's :gui, which moves the terminal session into GoVi.app), so
// a yank made in the terminal can still be put in the GUI. Snapshot/Restore
// convert the set to and from an exported, serializable form; the engine's
// session file (engine/session.go) encodes it.

// SnapText is a register's contents in serializable form: the same text as
// Text, with each line as a string. A store line is a []rune whose runes are
// always valid, so the conversion is lossless.
type SnapText struct {
	Kind  Kind     `json:"kind"`
	Lines []string `json:"lines,omitempty"`
}

// Snapshot is a copy of every non-empty register. Named keys are single-rune
// strings ("a", "%", ..., "\x00" for NulName); Numbered is indexed from
// register "1".
type Snapshot struct {
	Unnamed  SnapText            `json:"unnamed,omitempty"`
	Named    map[string]SnapText `json:"named,omitempty"`
	Numbered []SnapText          `json:"numbered,omitempty"`
	// Order is the buffer list order (Set.Order), each name a single-rune
	// string as in Named.
	Order []string `json:"order,omitempty"`
}

// Snapshot returns a copy of the register set.
func (s *Set) Snapshot() Snapshot {
	out := Snapshot{Unnamed: exportText(s.unnamed)}
	for name, t := range s.named {
		if t.Empty() {
			continue
		}
		if out.Named == nil {
			out.Named = make(map[string]SnapText, len(s.named))
		}
		key := string(name)
		if name == NulName {
			key = "\x00"
		}
		out.Named[key] = exportText(t)
	}
	// Trim the trailing empty numbered registers: a session that only ever
	// deleted once carries one entry, not nine.
	last := -1
	for i, t := range s.numbered {
		if !t.Empty() {
			last = i
		}
	}
	for i := 0; i <= last; i++ {
		out.Numbered = append(out.Numbered, exportText(s.numbered[i]))
	}
	for _, name := range s.order {
		key := string(name)
		if name == NulName {
			key = "\x00"
		}
		out.Order = append(out.Order, key)
	}
	return out
}

// Restore replaces the set's contents with the snapshot's.
func (s *Set) Restore(snap Snapshot) {
	s.unnamed = importText(snap.Unnamed)
	s.named = make(map[rune]Text, len(snap.Named))
	for name, t := range snap.Named {
		r := []rune(name)
		if len(r) != 1 {
			continue
		}
		if r[0] == 0 {
			r[0] = NulName
		}
		s.named[r[0]] = importText(t)
	}
	s.numbered = [9]Text{}
	for i, t := range snap.Numbered {
		if i >= len(s.numbered) {
			break
		}
		s.numbered[i] = importText(t)
	}
	s.order = nil
	for _, name := range snap.Order {
		r := []rune(name)
		if len(r) != 1 {
			continue
		}
		if r[0] == 0 {
			r[0] = NulName
		}
		s.order = append(s.order, r[0])
	}
	// A snapshot without an order (from an older govi) lists its buffers
	// in name order, the numbered ones 1 to 9.
	if len(snap.Order) == 0 {
		var names []rune
		for name := range s.named {
			names = append(names, name)
		}
		slices.Sort(names)
		s.order = names
		for i, t := range s.numbered {
			if !t.Empty() {
				s.order = append(s.order, rune('1'+i))
			}
		}
	}
}

func exportText(t Text) SnapText {
	out := SnapText{Kind: t.Kind}
	for _, ln := range t.Lines {
		out.Lines = append(out.Lines, string(ln.Unpack()))
	}
	return out
}

func importText(t SnapText) Text {
	out := Text{Kind: t.Kind}
	for _, ln := range t.Lines {
		out.Lines = append(out.Lines, buffer.Pack([]rune(ln)))
	}
	return out
}
