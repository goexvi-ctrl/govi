package engine

import (
	"strings"
	"testing"
)

// paraMacroCase is one { } [[ ]] case: the buffer and cursor afterwards are
// nvi's (D060).
type paraMacroCase struct {
	text, keys, want string // want "" means the buffer is unchanged
	cur              Pos
}

func runParaMacroCases(t *testing.T, cases []paraMacroCase) {
	t.Helper()
	for _, c := range cases {
		e, _, _ := newTestEngine(t, c.text)
		drive(e, c.keys)
		want := c.want
		if want == "" {
			want = strings.TrimSuffix(c.text, "\n")
		}
		if got := bufText(e); got != want || e.scr.cursor != c.cur {
			t.Errorf("%q on %q: buffer %q cursor %v; want %q %v",
				c.keys, c.text, got, e.scr.cursor, want, c.cur)
		}
	}
}

const (
	paraF1 = "a b\n.PP\nc d\n\ne f\n.SH x\ng h\n"
	paraM2 = "a\n.PP xx\nb\n.SH yy\nc\n\fzz\nd\n"
	paraMX = "text one\ntext two\n.PP\n\n.PP\nmore\n\fff line\n\n  \n.LP\nx\n.SH a\ny\n"
	// Which lines name a macro: ".H" and ".H 1 t" match "H ", ".HU u" and
	// ".SHx" match HU and SH; ". SH", ".S" and ".Hx" match nothing.
	paraHF = ".TH x\nA\n.H\nB\n.H 1 t\nC\n.HU u\nD\n.SHx\nE\n. SH\nF\n.S\nG\n.Hx\nH\n"
)

// TestParagraphMacros: { and } stop at the nroff macros of the paragraphs
// and sections options (nvi vi/v_paragraph.c INTEXT_CHECK). A macro line
// counts once per matching group and leaves the scan in text, so 2} can go
// further than }} (D060).
func TestParagraphMacros(t *testing.T) {
	runParaMacroCases(t, []paraMacroCase{
		{paraF1, "}", "", Pos{2, 0}},
		{paraF1, "}}", "", Pos{4, 0}},
		{paraF1, "2}", "", Pos{5, 0}},
		{paraF1, "G{", "", Pos{6, 0}},
		{paraF1, "G2{", "", Pos{3, 0}},
		{paraF1, "d}", ".PP\nc d\n\ne f\n.SH x\ng h", Pos{1, 0}},
		{paraF1, "3Gd{", "a b\nc d\n\ne f\n.SH x\ng h", Pos{2, 0}},
		{paraMX, "}", "", Pos{3, 0}},
		{paraMX, "2}", "", Pos{5, 0}},
		{paraMX, "3}", "", Pos{8, 0}},
		{paraMX, "G{", "", Pos{12, 0}},
		{paraMX, "G2{", "", Pos{9, 0}},
		{paraHF, "}", "", Pos{3, 0}},
		{paraHF, "2}", "", Pos{7, 0}},
		{paraHF, "3}", "", Pos{16, 0}},
		{paraHF, "G{", "", Pos{9, 0}},
		// Past column 0 in text, { checks the cursor line itself; an
		// operator tests the column after moving the start one left.
		{paraMX, "3Gl{", "", Pos{3, 0}},
		{paraMX, "3Glld{", "text one\ntext two\nP\n\n.PP\nmore\n\fff line\n\n  \n.LP\nx\n.SH a\ny", Pos{3, 0}},
		{paraMX, "3Gld{", "PP\n\n.PP\nmore\n\fff line\n\n  \n.LP\nx\n.SH a\ny", Pos{1, 0}},
		{paraM2, "2Gl{", "", Pos{2, 0}},
		{paraM2, "2Gld{", "PP xx\nb\n.SH yy\nc\n\fzz\nd", Pos{1, 0}},
		{paraM2, "6Gl{", "", Pos{6, 0}},
	})
}

// TestSectionMacros: [[ and ]] stop at the nroff macros of the sections
// option (nvi vi/v_section.c), as well as at { and ^L (D060).
func TestSectionMacros(t *testing.T) {
	runParaMacroCases(t, []paraMacroCase{
		{paraF1, "]]", "", Pos{6, 0}},
		{paraF1, "G[[", "", Pos{6, 0}},
		{paraF1, "G3[[", "", Pos{1, 0}},
		{paraF1, "5]]", "", Pos{7, 2}},
		{paraF1, "d]]", ".SH x\ng h", Pos{1, 0}},
		{paraF1, "Gd[[", "a b\n.PP\nc d\n\ne f\ng h", Pos{6, 0}},
		{paraMX, "]]", "", Pos{7, 0}},
		{paraMX, "2]]", "", Pos{12, 0}},
		{paraMX, "G[[", "", Pos{12, 0}},
		{paraHF, "]]", "", Pos{3, 0}},
		{paraHF, "4]]", "", Pos{9, 0}},
		{paraHF, "5]]", "", Pos{16, 0}},
		{paraHF, "G[[", "", Pos{9, 0}},
	})
}

// TestParagraphSectionOptions: :set paragraphs= and sections= change the
// lists. { and } use both; [[ and ]] only sections. A line named by two
// groups counts twice (D060).
func TestParagraphSectionOptions(t *testing.T) {
	runParaMacroCases(t, []paraMacroCase{
		{paraF1, ":set para=QQ\r}", "", Pos{4, 0}},
		{paraF1, ":set para=QQ\rG{", "", Pos{6, 0}},
		{paraF1, ":set sect=QQ\r}", "", Pos{2, 0}},
		{paraF1, ":set sect=QQ\r]]", "", Pos{7, 2}},
		{paraF1, ":set sect=QQ\rG[[", "", Pos{1, 0}},
		{paraF1, ":set sections=SH paragraphs=PP\r]]", "", Pos{6, 0}},
		{paraMX, ":set para=QQ\r}", "", Pos{4, 0}},
		{paraMX, ":set para=PPPP\r3}", "", Pos{7, 0}},
		{paraMX, ":set sect=SHSH\r2]]", "", Pos{12, 0}},
		{paraM2, ":set para=PPPP\r2Gll}", "", Pos{4, 0}},
		{paraM2, ":set sect=SHSH\r2]]", "", Pos{4, 0}},
		{paraM2, ":set sect=SHSH\rG2[[", "", Pos{4, 0}},
		// A one-letter name with a space matches ".H" and ".H text".
		{paraHF, ":set sect=QQ\r]]", "", Pos{16, 0}},
		{paraHF, ":set sect=H\\ \r]]", "", Pos{3, 0}},
		{paraHF, ":set sect=H\\ \r2]]", "", Pos{5, 0}},
		{paraHF, ":set sect=H\\ \r3]]", "", Pos{16, 0}},
	})
}

func TestMacroHits(t *testing.T) {
	for _, c := range []struct {
		list, line string
		want       int
	}{
		{"PP", ".PP", 1},
		{"PP", ".PPx", 1},
		{"PP", ".P", 0},
		{"P ", ".P", 1},
		{"P ", ".P x", 1},
		{"P ", ".Px", 0},
		{"PPPP", ".PP", 2},
		{"SH", ". SH", 0},
		{"SH", "SH", 0},
		{"", ".PP", 0},
		{"IPLPPPQPP LIpplpipbp", ".bp", 1},
		{"\xc3\xa9", ".\u00c3\u00a9", 0},
	} {
		if got := macroHits(c.list, []rune(c.line)); got != c.want {
			t.Errorf("macroHits(%q, %q) = %d, want %d", c.list, c.line, got, c.want)
		}
	}
}
