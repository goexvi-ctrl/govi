package engine

import "strconv"

// sessionSkipOpts are the options :gui does not hand over: they describe the
// terminal, or the size of its screen, and the receiving host has its own.
var sessionSkipOpts = map[string]bool{
	"columns": true, "lines": true, "scroll": true, "term": true, "window": true,
}

// noteStartOpts records the options at the end of the startup files. The host
// that receives a session reads the same files, so only what differs from them
// has to travel.
func (e *Engine) noteStartOpts() { e.startOpts = e.scr.opts.clone() }

// sessionOptions returns the options of sc to hand over: those that do not have
// their default value (set by a startup file, a flag, EXINIT or :set), and
// those changed since the startup files ran, back to the default included.
// A default itself is not sent, as the receiving host may have another one: its
// colors, or a value taken from its environment.
//
// readonly is sent when it is on, however it came on: -R, :set, a file that
// cannot be written, or another editor's lock. It is sent when it is off only
// if the file would turn it on, so that :set noreadonly is kept.
func (e *Engine) sessionOptions(sc *screen) map[string]string {
	m := map[string]string{}
	for i := range optDefs {
		d := &optDefs[i]
		if sessionSkipOpts[d.name] {
			continue
		}
		v := sc.opts.text(d)
		if d.name == "readonly" {
			if sc.opts.b["readonly"] || sc.readonlyFile {
				m[d.name] = v
			}
			continue
		}
		changed := e.startOpts.b != nil && v != e.startOpts.text(d)
		if changed || !sc.opts.isDefault(d) {
			m[d.name] = v
		}
	}
	return m
}

// text is the value of option d as a session file has it.
func (o options) text(d *optDef) string {
	switch d.typ {
	case optBool:
		return strconv.FormatBool(o.b[d.name])
	case optNum:
		return strconv.Itoa(o.i[d.name])
	default:
		return o.s[d.name]
	}
}

// applySessionOptions sets the options a session brought. A name or a value
// this govi does not take, from another version's session, is passed over: the
// buffer matters more. A read-only session stays so where the host found the
// file locked by another editor.
func (e *Engine) applySessionOptions(m map[string]string) {
	s := e.scr
	for i := range optDefs {
		d := &optDefs[i]
		v, ok := m[d.name]
		if !ok || sessionSkipOpts[d.name] {
			continue
		}
		switch d.typ {
		case optBool:
			on, err := strconv.ParseBool(v)
			if err != nil || !on && (d.noUnset ||
				d.name == "bangcapture" && e.bangCaptureForced() ||
				d.name == "readonly" && s.exf.lockedOut) {
				continue
			}
			if d.name == "readonly" && on == s.opts.b[d.name] {
				continue // the file did it, not -R or :set
			}
			s.opts.b[d.name] = on
		case optNum:
			n, msg := parseOptNum(d.name, v)
			if msg != "" || d.noZero && n == 0 || checkOptNum(d.name, n) != "" {
				continue
			}
			s.opts.i[d.name] = n
		case optStr:
			c, err := canonOptStr(d.name, v)
			if err != nil {
				continue
			}
			s.opts.s[d.name] = c
		}
		e.afterOptSet(d)
	}
}
