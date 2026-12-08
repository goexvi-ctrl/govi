package engine

import "testing"

// TestOperatorCountSearchRepeat covers D187's leftover: a count on the
// operator before n / N ("3dn") is accepted but the search runs once, as in
// nvi (vi/vi.c v_motion hands the count to the motion; vi/v_search.c
// v_searchn / v_searchN ignore it). Expected results are nvi's.
func TestOperatorCountSearchRepeat(t *testing.T) {
	const s = "alpha a\nb c\nd a e\nf a\ng a\n"
	viCase(t, "3dn", s, "/a\r3dn", "alpha\nb c\nd a e\nf a\ng a")
	viCase(t, "3dN", s, "G/a\r3dN", "alpha a\nb c\nd a e\nf a")
	viCase(t, "3cn", s, "/a\r3cnX\x1b", "alphXa\nb c\nd a e\nf a\ng a")
	viCase(t, "3dn.", s, "/a\r3dn.", "alpha e\nf a\ng a")
}
