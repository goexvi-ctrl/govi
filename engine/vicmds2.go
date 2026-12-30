package engine

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// editIncrement implements the # command (nvi vi/v_increment.c
// v_increment): the number begins at the first non-blank at or after the
// cursor ("Cursor not in a number" when that is not a number) and runs to
// the end of its digits, so a cursor inside a number uses only the tail. A
// leading 0x / 0X means hex and a leading 0 octal (unsigned, keeping the
// width, leading zeros and the case of the x); a leading + or - (only when
// the cursor is on it) is kept, written as + when the result is positive.
// The result must fit in 64 bits ("Resulting number too large/small"). The
// cursor does not move.
func (e *Engine) editIncrement(delta int64, count int) error {
	s := e.scr
	line := s.lineRunes(s.cursor.Line)
	isDigit := func(i int) bool { return i < len(line) && line[i] >= '0' && line[i] <= '9' }
	isOctal := func(i int) bool { return isDigit(i) && line[i] != '8' && line[i] != '9' }
	isHex := func(i int) bool {
		return isDigit(i) || i < len(line) && strings.ContainsRune("abcdefABCDEF", line[i])
	}
	notNum := fmt.Errorf("Cursor not in a number")

	beg := s.cursor.Col
	for beg < len(line) && strings.ContainsRune(" \t\n\v\f\r", line[beg]) {
		beg++
	}
	if beg >= len(line) {
		return notNum
	}
	// v_increment refreshes when it had to walk to the number. The
	// cursor stays where it was (govi does not adopt nvi's move).
	if beg != s.cursor.Col {
		e.viPaintOnly(false)
	}
	const (
		dec = iota
		sdec
		hexUpper
		hexLower
		octal
	)
	wlen := len(line) - beg
	var base, end, ntype int
	switch {
	case line[beg] == '0' && wlen > 2 && (line[beg+1] == 'x' || line[beg+1] == 'X') && isHex(beg+2):
		base, end, ntype = 16, beg+2, hexLower
		if line[beg+1] == 'X' {
			ntype = hexUpper
		}
	case line[beg] == '0' && wlen > 1 && isOctal(beg+1):
		base, end, ntype = 8, beg+1, octal
	case line[beg] == '+' || line[beg] == '-':
		base, end, ntype = 10, beg+1, sdec
		if !isDigit(end) {
			return notNum
		}
	default:
		base, end, ntype = 10, beg, dec
		if !isDigit(end) {
			return notNum
		}
	}
	// Find the end of the number; an 8 or 9 turns octal into decimal.
	for end++; end < len(line); end++ {
		more := false
		switch base {
		case 8:
			more = isDigit(end)
			if more && !isOctal(end) {
				base, ntype = 10, dec
			}
		case 10:
			more = isDigit(end)
		case 16:
			more = isHex(end)
		}
		if !more {
			break
		}
	}
	text := string(line[beg:end])
	tooLarge := fmt.Errorf("Resulting number too large")
	tooSmall := fmt.Errorf("Resulting number too small")
	change := uint64(count)

	var newStr string
	if base == 10 {
		val, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			if val < 0 {
				return tooSmall
			}
			return tooLarge
		}
		if delta > 0 {
			if val > 0 && uint64(math.MaxInt64-val) < change {
				return tooLarge
			}
			val += int64(change)
		} else {
			if val < 0 && uint64(val-math.MinInt64) < change {
				return tooSmall
			}
			val -= int64(change)
		}
		if ntype == sdec && val != 0 {
			newStr = fmt.Sprintf("%+d", val)
		} else {
			newStr = strconv.FormatInt(val, 10)
		}
	} else {
		digits := text
		if base == 16 {
			digits = text[2:]
		}
		val, err := strconv.ParseUint(digits, base, 64)
		if err != nil {
			return tooLarge
		}
		if delta > 0 {
			if math.MaxUint64-val < change {
				return tooLarge
			}
			val += change
		} else {
			if val < change {
				return tooSmall
			}
			val -= change
		}
		// printf's "0x%0*lx", "0X%0*lX" and "%#0*lo" with the old width.
		width := len(text)
		newStr = strconv.FormatUint(val, base)
		switch ntype {
		case hexUpper:
			newStr = strings.ToUpper(newStr)
			width -= 2
		case hexLower:
			width -= 2
		case octal:
			if newStr[0] != '0' {
				newStr = "0" + newStr
			}
		}
		if n := width - len(newStr); n > 0 {
			newStr = strings.Repeat("0", n) + newStr
		}
		switch ntype {
		case hexUpper:
			newStr = "0X" + newStr
		case hexLower:
			newStr = "0x" + newStr
		}
	}

	e.beginChange()
	nl := append(append(cloneR(line[:beg]), []rune(newStr)...), line[end:]...)
	s.setLine(s.cursor.Line, nl)
	e.endChange()
	return nil
}

// editAlternate implements ^^: switch to the alternate (previously edited) file.
func (e *Engine) editAlternate() error {
	// Up to :edit itself, ^^ leaves the column j and k go back to alone.
	if e.scr.altFile == "" {
		e.vi.keepColumn()
		return fmt.Errorf("No previous file to edit") // vi/v_ex.c v_switch
	}
	if err := e.checkModified(false, "No write since last change"); err != nil {
		e.vi.keepColumn()
		return err
	}
	return e.Open(e.scr.altFile)
}
