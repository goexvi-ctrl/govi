package engine

import (
	"fmt"
	"strings"
)

// zUsage is nvi's usage text for :z (ex/ex_cmd.c C_Z).
const zUsage = "[line] z [-|.|+|^|=] [count] [flags]"

// zDashes is the separator line :z= prints around the line (nvi ex_z.c).
const zDashes = "----------------------------------------"

// The window types of :z (nvi's E_C_DASH, E_C_DOT, E_C_PLUS, E_C_CARAT and
// E_C_EQUAL flags, set by the "3" syntax character).
const (
	zDash = 1 << iota
	zDot
	zPlus
	zCarat
	zEqual
)

// zArgs is the parsed argument of :z: nvi's syntax "3c01" (ex/ex.c ex_cmd),
// a run of type characters, an optional count (0 allowed) and the flags.
type zArgs struct {
	types    int
	count    int64
	hasCount bool
}

// parseZArgs parses the argument of :z into z and the flags of c. The
// pieces may be separated by blanks; anything left over is the usage error.
func parseZArgs(c *exCmd) (z zArgs, err error) {
	// The syntax has no "!": ":z!" is the usage error.
	if c.force {
		return z, fmt.Errorf("Usage: %s", zUsage)
	}
	a := strings.TrimLeft(c.arg, " \t")
	// "3": - . + ^ =, any number of them.
loop:
	for ; a != ""; a = a[1:] {
		switch a[0] {
		case '-':
			z.types |= zDash
		case '.':
			z.types |= zDot
		case '+':
			z.types |= zPlus
		case '^':
			z.types |= zCarat
		case '=':
			z.types |= zEqual
		default:
			break loop
		}
	}
	a = strings.TrimLeft(a, " \t")
	// "c0": a count, which may be zero; no sign.
	if a != "" && a[0] >= '0' && a[0] <= '9' {
		i := 0
		for ; i < len(a) && a[i] >= '0' && a[i] <= '9'; i++ {
			var ok bool
			if z.count, ok = appendDigit(z.count, int64(a[i]-'0')); !ok {
				return z, errAddrOverflow
			}
		}
		z.hasCount = true
		a = a[i:]
	}
	// "1": the flags, then nothing may be left.
	if !c.takeFlags(a) {
		return z, fmt.Errorf("Usage: %s", zUsage)
	}
	return z, nil
}

// exZ implements :[line] z [-|.|+|^|=] [count] [flags], nvi's ex_z
// (ex/ex_z.c): it prints a window of lines around the line, and the last
// line printed becomes the current line (:z= leaves it on the line). In vi
// the lines go to the overlay.
//
// Without a count the window is the window option less one, the room for
// the next prompt. With "+" the line is at the top of the window, as it is
// with no type, which also starts after the current line when no address
// was given. With "-" the line is at the bottom; with "." in the middle,
// (count-1)/2 lines either side, and the previous context mark is set;
// "^" shows the window two windows back; "=" is "." with a line of hyphens
// before and after the line. More than one type character is no type at
// all, as in nvi, whose switch over the flags then takes its default case.
func (e *Engine) exZ(c *exCmd) error {
	z, err := parseZArgs(c)
	if err != nil {
		return err
	}
	s := e.scr
	// nvi does this arithmetic in db_recno_t, an unsigned 32-bit number,
	// and so does govi: a zero count makes (cnt - 1) / 2 huge, and a count
	// past 2^32 wraps.
	cnt := uint32(s.opts.Int("window")) - 1
	if z.hasCount {
		cnt = uint32(z.count)
	}
	lno := uint32(c.addr2)
	if c.addrCount == 0 {
		lno = uint32(s.cursor.Line)
	}
	last := uint32(s.store.Lines())
	number := c.flags.hash || s.opts.Bool("number")
	list := c.flags.list
	var out []string
	// pr is nvi's ex_pr: it prints lines from..to (none when from > to)
	// and makes to the current line.
	cur := lno
	pr := func(from, to uint32) {
		for ln := from; ln <= to && ln != 0; ln++ {
			out = append(out, e.exLineText(int64(ln), number, list))
		}
		cur = to
	}
	var from, to uint32
	eofcheck, equals := false, uint32(0)
	switch z.types {
	case zCarat:
		eofcheck = true
		from = 1
		if lno > cnt*2 {
			from = lno - cnt*2 + 1
		}
		to = from + cnt - 1
	case zDash:
		from = 1
		if lno > cnt {
			from = lno - cnt + 1
		}
		to = lno
	case zDot:
		eofcheck = true
		cnt = (cnt - 1) / 2
		from = 1
		if lno > cnt {
			from = lno - cnt
		}
		to = lno + cnt
		// Historically z. set the absolute cursor mark (nvi ex_z.c).
		e.setPrevContext(s.cursor, Pos{}, absAlways)
	case zEqual:
		eofcheck = true
		cnt = (cnt - 1) / 2
		from = 1
		if lno > cnt {
			from = lno - cnt
		}
		pr(from, lno-1)
		out = append(out, e.zDashLine())
		equals = lno
		pr(lno, lno)
		out = append(out, e.zDashLine())
		from, to = lno+1, lno+cnt-1
	default:
		// With no address the window starts after the current line.
		if z.types != zPlus && c.addrCount == 0 {
			lno++
		}
		eofcheck = true
		from, to = lno, lno+cnt-1
	}
	if eofcheck && to > last {
		to = last
	}
	pr(from, to)
	if equals != 0 {
		cur = equals
	}
	// nvi leaves the current line where ex_pr put it, which is line 0 when
	// a zero count prints nothing at line 1; vi then puts the cursor on
	// line 1 (vi/v_ex.c v_ex_done).
	s.cursor = Pos{Line: int64(max(min(cur, last), 1)), Col: 0}
	// nvi's ex_cmd clears the print flags of a command that printed
	// already (E_CLRFLAG), but tests the bit in the parsed flags, where it
	// is E_C_EQUAL: after :z= the flags do not print the line again, after
	// the other forms they do.
	if z.types == zEqual {
		c.flags.hash, c.flags.list, c.flags.print = false, false, false
	}
	e.presentExLines(out)
	return nil
}

// zDashLine is the line of hyphens :z= prints, broken at the screen width
// as nvi's terminal would wrap it.
func (e *Engine) zDashLine() string {
	p := exPrinter{cols: e.exCols(), ts: 8}
	p.chars([]rune(zDashes), false)
	return p.b.String()
}
