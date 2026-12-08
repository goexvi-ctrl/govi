package engine

import "testing"

// TestIncrementNvi covers D026: # parses the number as nvi's v_increment
// (vi/v_increment.c) does: from the first non-blank at or after the cursor
// to the end of its digits, keeping hex / octal format, width and a sign,
// refusing results that do not fit in 64 bits, and leaving the cursor where
// it was. Expected results are nvi's.
func TestIncrementNvi(t *testing.T) {
	for _, c := range []struct {
		line, keys, want string
		col              int
		msg              string
	}{
		{"ab 41 cd", "#+", "ab 41 cd", 0, "Cursor not in a number"},
		{"ab 41 cd", "2l#+", "ab 42 cd", 2, ""},
		{"0099", "2l#+", "00100", 2, ""},
		{"0099", "#+", "100", 0, ""},
		{"0100", "#-", "0077", 0, ""},
		{"0009", "$#+", "00010", 3, ""},
		{"0x0f", "#+", "0x10", 0, ""},
		{"0xff", "#+", "0x100", 0, ""},
		{"0xFF", "#+", "0x100", 0, ""},
		{"x 0XAb y", "2l#+", "x 0XAC y", 2, ""},
		{"0x0f", "l#+", "0x0f", 1, "Cursor not in a number"},
		{"0x1f", "l#+", "0x1f", 1, "Cursor not in a number"},
		{"0xg", "#+", "1xg", 0, ""},
		{"007", "#+", "010", 0, ""},
		{"007", "$#+", "008", 2, ""},
		{"08", "#+", "9", 0, ""},
		{"000", "#-", "000", 0, "Resulting number too small"},
		{"0x0", "#-", "0x0", 0, "Resulting number too small"},
		{"0", "#-", "-1", 0, ""},
		{"99", "$#+", "910", 1, ""},
		{"10", "$#-", "1-1", 1, ""},
		{"z -7 w", "3l#+", "z -8 w", 3, ""},
		{"z -7 w", "2l8#+", "z +1 w", 2, ""},
		{"a-1", "$#+", "a-2", 2, ""},
		{"-5", "10#+", "+5", 0, ""},
		{"+5", "#+", "+6", 0, ""},
		{"-1", "#+", "0", 0, ""},
		{"- 5", "#+", "- 5", 0, "Cursor not in a number"},
		{"1.5", "##", "2.5", 0, ""},
		{"a   12 x", "l#+", "a   13 x", 1, ""},
		{"5 x", "3#+.", "11 x", 0, ""},
		{"9223372036854775807", "#+", "9223372036854775807", 0, "Resulting number too large"},
		{"-9223372036854775808", "#-", "-9223372036854775808", 0, "Resulting number too small"},
		{"99999999999999999999", "#+", "99999999999999999999", 0, "Resulting number too large"},
		{"-99999999999999999999", "#-", "-99999999999999999999", 0, "Resulting number too small"},
		{"0xfffffffffffffffe", "5#+", "0xfffffffffffffffe", 0, "Resulting number too large"},
	} {
		name := c.line + " " + c.keys
		e, _, _ := newTestEngine(t, c.line+"\n")
		drive(e, c.keys)
		if got := bufText(e); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
		curAt(t, e, 1, c.col, name)
		if e.scr.msg != c.msg {
			t.Errorf("%s: message %q, want %q", name, e.scr.msg, c.msg)
		}
	}
}
