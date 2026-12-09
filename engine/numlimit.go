package engine

import (
	"errors"
	"fmt"
	"math"
)

// A count, line number or offset too large to hold is an error everywhere
// one is read: the command is refused with a message, never run with a
// wrapped or clamped value (D030, decided 2026-12-09). nvi has the same rule
// but its checks miss some wraps (vi/vi.c v_count assumes an overflow gives
// a smaller number); govi checks every digit and every sum.

// errAddrOverflow is nvi's message for an ex address, offset or count that
// does not fit (ex/ex.c ex_badaddr, NUM_OVER).
var errAddrOverflow = errors.New("Address value overflow")

// viCountOverflowMsg is nvi's message for a vi count that does not fit
// (vi/vi.c v_count, "Number larger than %lu"). nvi names its own limit,
// ULONG_MAX; govi names its own, the largest int.
var viCountOverflowMsg = fmt.Sprintf("Number larger than %d", math.MaxInt)

// appendDigit returns n*10+d and whether that fits in an int64, for n >= 0
// and a digit d.
func appendDigit(n, d int64) (int64, bool) {
	if n > (math.MaxInt64-d)/10 {
		return n, false
	}
	return n*10 + d, true
}

// appendCountDigit is appendDigit for a vi count, an int.
func appendCountDigit(n, d int) (int, bool) {
	if n > (math.MaxInt-d)/10 {
		return n, false
	}
	return n*10 + d, true
}

// addInt64 returns a+b and whether the sum fits in an int64.
func addInt64(a, b int64) (int64, bool) {
	if b > 0 && a > math.MaxInt64-b || b < 0 && a < math.MinInt64-b {
		return 0, false
	}
	return a + b, true
}

// mulCount returns a*b and whether the product fits in an int, for a and b
// >= 1: the count before an operator times the count of its motion (nvi
// vi/vi.c v_motion, motion.count *= vp->count).
func mulCount(a, b int) (int, bool) {
	if a > math.MaxInt/b {
		return 0, false
	}
	return a * b, true
}
