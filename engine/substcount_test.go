package engine

import "testing"

// TestExSubstCountFromZero covers G-10: the range of a :s count (nvi
// ex/ex_subst.c ex_s). addr1 becomes addr2, addr2 grows by count-1, and when
// that line does not exist (past the end, or 0) addr2 is the last line; the
// substitution then starts at line 1 when addr1 is 0. So from the address 0 a
// count of 1 runs to the end of the file and a count of 2 is line 1 alone,
// and a count of 0 from line 1 is also the whole file.
func TestExSubstCountFromZero(t *testing.T) {
	const text = "a1\na2\na3\na4\n"
	for _, c := range []struct {
		cmd, err, want string
		line           int64
	}{
		{"0s/a/Z/ 1", "", "Z1\nZ2\nZ3\nZ4", 4},
		{"0s/a/Z/ 2", "", "Z1\na2\na3\na4", 1},
		{"0s/a/Z/ 3", "", "Z1\nZ2\na3\na4", 2},
		{"0s/a/Z/ 9", "", "Z1\nZ2\nZ3\nZ4", 4},
		{"0s/a/Z/ 0", "", "Z1\nZ2\nZ3\nZ4", 4},
		{"1s/a/Z/ 0", "", "Z1\nZ2\nZ3\nZ4", 4},
		{"2s/a/Z/ 0", "No match found", "a1\na2\na3\na4", 1},
		{"3s/a/Z/ 1", "", "a1\na2\nZ3\na4", 3},
		{"4s/a/Z/ 2", "", "a1\na2\na3\nZ4", 4},
		{"2,3s/a/Z/ 2", "", "a1\na2\nZ3\nZ4", 4},
		{"0s/a/Z/ 18446744073709551615", "", "Z1\nZ2\nZ3\nZ4", 4},
		{"1s/a/Z/ 18446744073709551615", "", "Z1\nZ2\nZ3\nZ4", 4},
		{"0s/a/Z/ 18446744073709551616", "Count overflow", "a1\na2\na3\na4", 1},
		{"0s/a/Z/g 1", "", "Z1\nZ2\nZ3\nZ4", 4},
		{"s/a/Z/|0& 1", "", "Z1\nZ2\nZ3\nZ4", 3},
		{"s/a/Z/|0~ 1", "", "Z1\nZ2\nZ3\nZ4", 3},
		{"s/a/Z/|0s 2", "", "Z1\na2\na3\nZ4", 1},
	} {
		e, _, _ := newTestEngine(t, text)
		e.scr.cursor.Line = 4 // so the "s/a/Z/|" cases change line 4 first
		err := e.exExecute(c.cmd)
		if got := substCountErr(err); got != c.err {
			t.Errorf("%q: error %q, want %q", c.cmd, got, c.err)
		}
		if got := bufText(e); got != c.want {
			t.Errorf("%q: buffer %q, want %q", c.cmd, got, c.want)
		}
		if c.err == "" && e.cursor().Line != c.line {
			t.Errorf("%q: cursor line %d, want %d", c.cmd, e.cursor().Line, c.line)
		}
	}

	// In an empty file every count from 0 finds nothing.
	for _, cmd := range []string{"0s/^/x/ 0", "0s/^/x/ 1", "0s/^/x/ 2"} {
		e, _, _ := newTestEngine(t, "")
		if got := substCountErr(e.exExecute(cmd)); got != "No match found" {
			t.Errorf("empty file %q: error %q, want No match found", cmd, got)
		}
	}
}

func substCountErr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
