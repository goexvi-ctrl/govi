package shell

import (
	"fmt"
	"strconv"
	"strings"
)

// arith evaluates a shell arithmetic expression ($((...))).
type arithP struct {
	s   *Shell
	src string
	pos int
}

func (s *Shell) arith(expr string) (int64, error) {
	a := &arithP{s: s, src: expr}
	a.ws()
	if a.pos >= len(a.src) {
		return 0, nil // $(( )) is 0
	}
	v, err := a.comma()
	if err != nil {
		return 0, err
	}
	a.ws()
	if a.pos < len(a.src) {
		return 0, fmt.Errorf("unexpected %q", a.src[a.pos:])
	}
	return v, nil
}

func (a *arithP) ws() {
	for a.pos < len(a.src) && (a.src[a.pos] == ' ' || a.src[a.pos] == '\t' || a.src[a.pos] == '\n') {
		a.pos++
	}
}

func (a *arithP) peek() byte {
	a.ws()
	if a.pos >= len(a.src) {
		return 0
	}
	return a.src[a.pos]
}

// eat consumes tok if it appears next and is not followed by any byte in
// notNext (used to distinguish e.g. | from || and |=).
func (a *arithP) eat(tok string, notNext string) bool {
	a.ws()
	if !strings.HasPrefix(a.src[a.pos:], tok) {
		return false
	}
	if notNext != "" && a.pos+len(tok) < len(a.src) &&
		strings.IndexByte(notNext, a.src[a.pos+len(tok)]) >= 0 {
		return false
	}
	a.pos += len(tok)
	return true
}

func (a *arithP) name() string {
	a.ws()
	i := a.pos
	for i < len(a.src) && isNameChar(a.src[i], i-a.pos) {
		i++
	}
	if i == a.pos {
		return ""
	}
	n := a.src[a.pos:i]
	a.pos = i
	return n
}

func (a *arithP) varInt(name string) int64 {
	v, _ := a.s.getVar(name)
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if n, err := strconv.ParseInt(v, 0, 64); err == nil {
		return n
	}
	return 0
}

func (a *arithP) comma() (int64, error) {
	v, err := a.assign()
	if err != nil {
		return 0, err
	}
	for a.eat(",", "") {
		v, err = a.assign()
		if err != nil {
			return 0, err
		}
	}
	return v, nil
}

var assignOps = []string{"<<=", ">>=", "+=", "-=", "*=", "/=", "%=", "&=", "^=", "|=", "="}

func (a *arithP) assign() (int64, error) {
	save := a.pos
	if name := a.name(); name != "" {
		a.ws()
		for _, op := range assignOps {
			if op == "=" {
				if !a.eat("=", "=") {
					continue
				}
			} else if !a.eat(op, "") {
				continue
			}
			rhs, err := a.assign()
			if err != nil {
				return 0, err
			}
			var v int64
			cur := a.varInt(name)
			switch op {
			case "=":
				v = rhs
			case "+=":
				v = cur + rhs
			case "-=":
				v = cur - rhs
			case "*=":
				v = cur * rhs
			case "/=":
				if rhs == 0 {
					return 0, fmt.Errorf("division by zero")
				}
				v = cur / rhs
			case "%=":
				if rhs == 0 {
					return 0, fmt.Errorf("division by zero")
				}
				v = cur % rhs
			case "<<=":
				v = cur << uint(rhs)
			case ">>=":
				v = cur >> uint(rhs)
			case "&=":
				v = cur & rhs
			case "^=":
				v = cur ^ rhs
			case "|=":
				v = cur | rhs
			}
			a.s.setVar(name, strconv.FormatInt(v, 10))
			return v, nil
		}
		a.pos = save
	}
	return a.ternary()
}

func (a *arithP) ternary() (int64, error) {
	c, err := a.lor()
	if err != nil {
		return 0, err
	}
	if a.eat("?", "") {
		t, err := a.assign()
		if err != nil {
			return 0, err
		}
		if !a.eat(":", "") {
			return 0, fmt.Errorf("expected ':' in ?:")
		}
		f, err := a.assign()
		if err != nil {
			return 0, err
		}
		if c != 0 {
			return t, nil
		}
		return f, nil
	}
	return c, nil
}

func b2i(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func (a *arithP) lor() (int64, error) {
	v, err := a.land()
	if err != nil {
		return 0, err
	}
	for a.eat("||", "") {
		r, err := a.land()
		if err != nil {
			return 0, err
		}
		v = b2i(v != 0 || r != 0)
	}
	return v, nil
}

func (a *arithP) land() (int64, error) {
	v, err := a.bitor()
	if err != nil {
		return 0, err
	}
	for a.eat("&&", "") {
		r, err := a.bitor()
		if err != nil {
			return 0, err
		}
		v = b2i(v != 0 && r != 0)
	}
	return v, nil
}

func (a *arithP) bitor() (int64, error) {
	v, err := a.bitxor()
	if err != nil {
		return 0, err
	}
	for a.eat("|", "|=") {
		r, err := a.bitxor()
		if err != nil {
			return 0, err
		}
		v |= r
	}
	return v, nil
}

func (a *arithP) bitxor() (int64, error) {
	v, err := a.bitand()
	if err != nil {
		return 0, err
	}
	for a.eat("^", "=") {
		r, err := a.bitand()
		if err != nil {
			return 0, err
		}
		v ^= r
	}
	return v, nil
}

func (a *arithP) bitand() (int64, error) {
	v, err := a.equality()
	if err != nil {
		return 0, err
	}
	for a.eat("&", "&=") {
		r, err := a.equality()
		if err != nil {
			return 0, err
		}
		v &= r
	}
	return v, nil
}

func (a *arithP) equality() (int64, error) {
	v, err := a.relational()
	if err != nil {
		return 0, err
	}
	for {
		if a.eat("==", "") {
			r, err := a.relational()
			if err != nil {
				return 0, err
			}
			v = b2i(v == r)
		} else if a.eat("!=", "") {
			r, err := a.relational()
			if err != nil {
				return 0, err
			}
			v = b2i(v != r)
		} else {
			return v, nil
		}
	}
}

func (a *arithP) relational() (int64, error) {
	v, err := a.shift()
	if err != nil {
		return 0, err
	}
	for {
		switch {
		case a.eat("<=", ""):
			r, err := a.shift()
			if err != nil {
				return 0, err
			}
			v = b2i(v <= r)
		case a.eat(">=", ""):
			r, err := a.shift()
			if err != nil {
				return 0, err
			}
			v = b2i(v >= r)
		case a.eat("<", "<="):
			r, err := a.shift()
			if err != nil {
				return 0, err
			}
			v = b2i(v < r)
		case a.eat(">", ">="):
			r, err := a.shift()
			if err != nil {
				return 0, err
			}
			v = b2i(v > r)
		default:
			return v, nil
		}
	}
}

func (a *arithP) shift() (int64, error) {
	v, err := a.additive()
	if err != nil {
		return 0, err
	}
	for {
		if a.eat("<<", "=") {
			r, err := a.additive()
			if err != nil {
				return 0, err
			}
			v <<= uint(r)
		} else if a.eat(">>", "=") {
			r, err := a.additive()
			if err != nil {
				return 0, err
			}
			v >>= uint(r)
		} else {
			return v, nil
		}
	}
}

func (a *arithP) additive() (int64, error) {
	v, err := a.multiplicative()
	if err != nil {
		return 0, err
	}
	for {
		if a.eat("+", "=+") {
			r, err := a.multiplicative()
			if err != nil {
				return 0, err
			}
			v += r
		} else if a.eat("-", "=-") {
			r, err := a.multiplicative()
			if err != nil {
				return 0, err
			}
			v -= r
		} else {
			return v, nil
		}
	}
}

func (a *arithP) multiplicative() (int64, error) {
	v, err := a.unary()
	if err != nil {
		return 0, err
	}
	for {
		if a.eat("*", "=") {
			r, err := a.unary()
			if err != nil {
				return 0, err
			}
			v *= r
		} else if a.eat("/", "=") {
			r, err := a.unary()
			if err != nil {
				return 0, err
			}
			if r == 0 {
				return 0, fmt.Errorf("division by zero")
			}
			v /= r
		} else if a.eat("%", "=") {
			r, err := a.unary()
			if err != nil {
				return 0, err
			}
			if r == 0 {
				return 0, fmt.Errorf("division by zero")
			}
			v %= r
		} else {
			return v, nil
		}
	}
}

func (a *arithP) unary() (int64, error) {
	switch {
	case a.eat("++", ""):
		name := a.name()
		if name == "" {
			return 0, fmt.Errorf("expected variable after ++")
		}
		v := a.varInt(name) + 1
		a.s.setVar(name, strconv.FormatInt(v, 10))
		return v, nil
	case a.eat("--", ""):
		name := a.name()
		if name == "" {
			return 0, fmt.Errorf("expected variable after --")
		}
		v := a.varInt(name) - 1
		a.s.setVar(name, strconv.FormatInt(v, 10))
		return v, nil
	case a.eat("!", "="):
		v, err := a.unary()
		if err != nil {
			return 0, err
		}
		return b2i(v == 0), nil
	case a.eat("~", ""):
		v, err := a.unary()
		if err != nil {
			return 0, err
		}
		return ^v, nil
	case a.eat("-", ""):
		v, err := a.unary()
		if err != nil {
			return 0, err
		}
		return -v, nil
	case a.eat("+", ""):
		return a.unary()
	}
	return a.primary()
}

func (a *arithP) primary() (int64, error) {
	a.ws()
	if a.pos >= len(a.src) {
		return 0, fmt.Errorf("unexpected end of expression")
	}
	c := a.src[a.pos]
	if c == '(' {
		a.pos++
		v, err := a.comma()
		if err != nil {
			return 0, err
		}
		if !a.eat(")", "") {
			return 0, fmt.Errorf("expected ')'")
		}
		return v, nil
	}
	if c >= '0' && c <= '9' {
		i := a.pos
		for i < len(a.src) && (isNameChar(a.src[i], 1) || a.src[i] == 'x' || a.src[i] == 'X') {
			i++
		}
		tok := a.src[a.pos:i]
		n, err := strconv.ParseInt(tok, 0, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid number %q", tok)
		}
		a.pos = i
		return n, nil
	}
	if name := a.name(); name != "" {
		// postfix ++/--
		if a.eat("++", "") {
			v := a.varInt(name)
			a.s.setVar(name, strconv.FormatInt(v+1, 10))
			return v, nil
		}
		if a.eat("--", "") {
			v := a.varInt(name)
			a.s.setVar(name, strconv.FormatInt(v-1, 10))
			return v, nil
		}
		return a.varInt(name), nil
	}
	return 0, fmt.Errorf("unexpected %q", string(c))
}
