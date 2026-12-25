package engine

import (
	"fmt"
	"strings"
)

// exArgSyntax holds nvi's argument syntax and usage (ex/ex_cmd.c) for the
// address-taking commands whose arguments can fail on their own: a count, a
// buffer, a line or a word. nvi parses a command's arguments before it
// verifies its addresses (ex/ex.c ex_cmd: the syntax loop, then
// addr_verify), so an argument error is reported ahead of "Illegal address"
// (D381): ":ya 0" in an empty file says "Count may not be zero".
var exArgSyntax = map[string]struct{ syntax, usage string }{
	"#":      {"ca1", "[line [,line]] # [count] [l]"},
	"<":      {"ca1", "[line [,line]] <[<...] [count] [flags]"},
	"=":      {"1", "[line] = [flags]"},
	">":      {"ca1", "[line [,line]] >[>...] [count] [flags]"},
	"@":      {"b", "@ [buffer]"},
	"change": {"!ca", "[line [,line]] c[hange][!] [count]"},
	"copy":   {"l1", "[line [,line]] co[py] line [flags]"},
	"delete": {"bca1", "[line [,line]] d[elete][flags] [buffer] [count] [flags]"},
	"join":   {"!ca1", "[line [,line]] j[oin][!] [count] [flags]"},
	"k":      {"w1r", "[line] k key"},
	"list":   {"ca1", "[line [,line]] l[ist] [count] [#]"},
	"mark":   {"w1r", "[line] ma[rk] key"},
	"move":   {"l", "[line [,line]] m[ove] line"},
	"number": {"ca1", "[line [,line]] nu[mber] [count] [l]"},
	"print":  {"ca1", "[line [,line]] p[rint] [count] [#l]"},
	"put":    {"b", "[line] pu[t] [buffer]"},
	"t":      {"l1", "[line [,line]] t line [flags]"},
	"yank":   {"bca", "[line [,line]] ya[nk] [buffer] [count]"},
	"z":      {"3c01", zUsage},
}

// exArgErr runs nvi's argument parse for c (ex/ex.c ex_cmd, the loop over
// the command's syntax string) and returns the error it would report, or
// nil. It only checks: the command's handler parses the arguments again
// when it runs. The force flag was already taken off by the command parser.
func (e *Engine) exArgErr(c *exCmd) error {
	_, err := e.exArgParse(c)
	return err
}

// countReplacesAddr reports whether c's argument has a count that is an
// offset from the second address, which then stands for the first too.
func (e *Engine) countReplacesAddr(c *exCmd) bool {
	counted, err := e.exArgParse(c)
	return counted && err == nil
}

// exArgParse is exArgErr's parse; counted reports a count that replaces the
// addresses (nvi's syntax "ca": addr1 = addr2, addr2 = addr1 + count - 1).
func (e *Engine) exArgParse(c *exCmd) (counted bool, err error) {
	if c.def == nil {
		return counted, nil
	}
	syn, ok := exArgSyntax[c.def.full]
	if !ok {
		return counted, nil
	}
	np := syn.syntax
	if c.def.full == "delete" && c.leadFlags {
		np = "1bca1" // ":dl a 2" (nvi ex.c, flags right after "delete")
	}
	usage := fmt.Errorf("Usage: %s", syn.usage)
	a := []rune(c.arg)
	if name := c.def.full; name == "<" || name == ">" {
		// ":<<<": nvi takes the repeated name as the shift amount before
		// it reads the arguments; govi leaves it in the argument.
		for len(a) > 0 && string(a[0]) == name {
			a = a[1:]
		}
	}
	isBlank := func(r rune) bool { return r == ' ' || r == '\t' }
	isDigit := func(r rune) bool { return r >= '0' && r <= '9' }
	i := 0
	for ; i < len(np); i++ {
		if np[i] == '!' {
			continue
		}
		for len(a) > 0 && isBlank(a[0]) {
			a = a[1:]
		}
		if len(a) == 0 {
			break
		}
		switch np[i] {
		case '1': // + - ^ # l p
			for len(a) > 0 && strings.ContainsRune("+-^#lp", a[0]) {
				a = a[1:]
			}
		case '2', '3': // - . + ^, and = for "3"
			set := "-.+^"
			if np[i] == '3' {
				set += "="
			}
			for len(a) > 0 && strings.ContainsRune(set, a[0]) {
				a = a[1:]
			}
		case 'b': // buffer
			// "d #" is a delete with a flag; a digit is a count.
			if strings.ContainsRune("+-^#", a[0]) && strings.ContainsRune(np[i:], '1') {
				break
			}
			if !isDigit(a[0]) {
				a = a[1:]
			}
		case 'c': // count, with a modifier
			i++
			if !isDigit(a[0]) && (np[i] != '+' || a[0] != '+' && a[0] != '-') {
				break
			}
			j := 0
			if a[0] == '+' || a[0] == '-' {
				j++
			}
			var n int64
			for ; j < len(a) && isDigit(a[j]); j++ {
				var ok bool
				if n, ok = appendDigit(n, int64(a[j]-'0')); !ok {
					return counted, errAddrOverflow
				}
			}
			if n == 0 && np[i] != '0' {
				return counted, fmt.Errorf("Count may not be zero")
			}
			counted = np[i] == 'a'
			a = a[j:]
		case 'l': // line
			arg := string(a)
			p := &exParser{e: e, s: a, curCol: e.scr.cursor.Col}
			lno, isAddr := p.parseAddr(e.scr.cursor.Line)
			if p.err != nil {
				return counted, p.err
			}
			if !isAddr {
				return counted, fmt.Errorf("%s: bad line specification", arg)
			}
			if n := e.scr.store.Lines(); lno != 0 && lno > n {
				if n == 0 {
					return counted, fmt.Errorf("Illegal address: the file is empty")
				}
				return counted, fmt.Errorf("Illegal address: only %d lines in the file", n)
			}
			a = p.s[p.pos:]
		case 'w': // words; "w1r": exactly one
			if len(splitExBlanks(string(a))) != 1 {
				return counted, usage
			}
			return counted, nil
		}
	}
	for len(a) > 0 && isBlank(a[0]) {
		a = a[1:]
	}
	// Nothing may be left, and no required field ('l' or 'r') unread.
	if len(a) != 0 || strings.ContainsAny(np[min(i, len(np)):], "lr") {
		return counted, usage
	}
	return counted, nil
}
