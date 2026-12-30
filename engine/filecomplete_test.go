//go:build unix

package engine

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestGlobFileNames(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "foo.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bar.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}

	matches, err := globFileNames("f", dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || matches[0] != "foo.txt" {
		t.Fatalf("f* = %v", matches)
	}

	matches, err = globFileNames("sub", dir)
	if err != nil || len(matches) != 1 || matches[0] != "sub" {
		t.Fatalf("sub = %v, %v", matches, err)
	}
}

func TestColonFileCompleteSingle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	e, _, _ := newTestEngine(t, "x\n")
	e.SetCwd(dir)
	e.Resize(10, 40)
	drive(e, ":")
	for _, r := range "e he" {
		e.Input(KeyEvent{Rune: r})
	}
	e.Input(KeyEvent{Key: KeyTab})

	got := string(e.scr.colon)
	if got != "e hello.txt" {
		t.Fatalf("colon = %q, want %q", got, "e hello.txt")
	}
}

// D156: several matches are listed above the colon line, in columns, and
// the word grows to the prefix they share; the list goes at the next key
// (nvi txt_fc, txt_fc_col).
func TestColonFileCompleteAmbiguous(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"aaa", "aab", "aac", "bbb"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	e, fe, _ := newTestEngine(t, "x\n")
	e.SetCwd(dir)
	e.Resize(10, 40)
	drive(e, ":")
	e.Input(KeyEvent{Rune: 'e'})
	e.Input(KeyEvent{Rune: ' '})
	e.Input(KeyEvent{Rune: 'a'})
	e.Input(KeyEvent{Key: KeyTab})

	if got := string(e.scr.colon); got != "e aa" {
		t.Fatalf("colon = %q, want %q", got, "e aa")
	}
	if fe.bells != 0 {
		t.Fatalf("bells = %d, want 0", fe.bells)
	}
	v := view{e.scr}
	if got := v.PendingOutput(); !slices.Equal(got, []string{"aaa   aab   aac"}) ||
		!v.PendingOutputFirst() || v.PendingOutputPrompt() != "" {
		t.Fatalf("list = %q divider %v prompt %q", got, v.PendingOutputFirst(), v.PendingOutputPrompt())
	}
	e.Input(KeyEvent{Rune: 'c'})
	if got := v.PendingOutput(); got != nil {
		t.Fatalf("list still shown after a key: %q", got)
	}
	if got := string(e.scr.colon); got != "e aac" {
		t.Fatalf("colon = %q, want %q", got, "e aac")
	}
}

func TestColonFileCompleteDirSlash(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "proj")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}

	e, _, _ := newTestEngine(t, "x\n")
	e.SetCwd(dir)
	e.Resize(10, 40)
	drive(e, ":")
	for _, r := range "e p" {
		e.Input(KeyEvent{Rune: r})
	}
	e.Input(KeyEvent{Key: KeyTab})

	if got := string(e.scr.colon); got != "e proj/" {
		t.Fatalf("colon = %q, want %q", got, "e proj/")
	}
}

func TestJoinDisplayPathRoot(t *testing.T) {
	if got := joinDisplayPath("/", "tmp"); got != "/tmp" {
		t.Fatalf("joinDisplayPath = %q, want %q", got, "/tmp")
	}
}

func TestGlobFileNamesAbsolute(t *testing.T) {
	matches, err := globFileNames("/tm", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range matches {
		if m == "/tmp" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("/tm* should include /tmp, got %v", matches)
	}
}

func TestColonTabDisplayExpanded(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	drive(e, ":")
	for _, r := range "set tab" {
		e.Input(KeyEvent{Rune: r})
	}
	e.Input(KeyEvent{Rune: '\t'})
	msg, _ := (view{e.scr}).Message()
	want := ":set tab        "
	if msg != want {
		t.Fatalf("msg = %q, want %q", msg, want)
	}
}

func TestColonTabInsertsOutsidePathContext(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(10, 40)
	drive(e, ":")
	for _, r := range "set tab" {
		e.Input(KeyEvent{Rune: r})
	}
	// macOS GUI sends Tab as a rune (GoviKeyRune), not KeyTab.
	e.Input(KeyEvent{Rune: '\t'})

	if got := string(e.scr.colon); got != "set tab\t" {
		t.Fatalf("colon = %q, want %q", got, "set tab\t")
	}
}

func TestColonTabInsertsBeforePathArg(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(10, 40)
	drive(e, ":")
	e.Input(KeyEvent{Rune: 'e'})
	e.Input(KeyEvent{Rune: '\t'})

	if got := string(e.scr.colon); got != "e\t" {
		t.Fatalf("colon = %q, want %q", got, "e\t")
	}
}

func TestColonFileCompleteRuneTab(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	e, _, _ := newTestEngine(t, "x\n")
	e.SetCwd(dir)
	e.Resize(10, 40)
	drive(e, ":")
	for _, r := range "e he" {
		e.Input(KeyEvent{Rune: r})
	}
	e.Input(KeyEvent{Rune: '\t'})

	if got := string(e.scr.colon); got != "e hello.txt" {
		t.Fatalf("colon = %q, want %q", got, "e hello.txt")
	}
}

func TestColonFileCompleteAbsolute(t *testing.T) {
	e, _, _ := newTestEngine(t, "x\n")
	e.Resize(10, 40)
	drive(e, ":")
	for _, r := range "r /tm" {
		e.Input(KeyEvent{Rune: r})
	}
	e.Input(KeyEvent{Key: KeyTab})

	if got := string(e.scr.colon); got != "r /tmp/" {
		t.Fatalf("colon = %q, want %q", got, "r /tmp/")
	}
}

// TestColonFileCompleteAfterAddress: an address before the command used to
// panic govi on Tab (the completion check parsed it with no editor attached).
// Addresses are now skipped by syntax only, so completion works after them and
// a search address does not set the last search pattern.
func TestColonFileCompleteAfterAddress(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ typed, want string }{
		{"$r he", "$r hello.txt"},
		{".w he", ".w hello.txt"},
		{"'ar he", "'ar hello.txt"},
		{"1,$w he", "1,$w hello.txt"},
		{".;+1w he", ".;+1w hello.txt"},
		{"/x\\/y/r he", "/x\\/y/r hello.txt"},
		{"?x?r he", "?x?r hello.txt"},
		{"%w he", "%w hello.txt"},
	} {
		e, _, _ := newTestEngine(t, "x\n")
		e.SetCwd(dir)
		e.Resize(10, 40)
		drive(e, ":")
		for _, r := range tc.typed {
			e.Input(KeyEvent{Rune: r})
		}
		e.Input(KeyEvent{Key: KeyTab})
		if got := string(e.scr.colon); got != tc.want {
			t.Fatalf("%q<Tab>: colon = %q, want %q", tc.typed, got, tc.want)
		}
		if e.scr.lastPattern != "" {
			t.Fatalf("%q<Tab> set the last search pattern to %q", tc.typed, e.scr.lastPattern)
		}
	}
}

// G-4: names whose column width (rounded up to 6) is exactly the screen
// width gave 0 columns and a divide by zero.  nvi's txt_fc_col has the same
// arithmetic (with filec set: a SIGFPE on x86, an empty list on arm64); govi
// lists one name per row.
func TestColonFileCompleteColwidthEqualsCols(t *testing.T) {
	dir := t.TempDir()
	names := []string{"aaaaaaaaaaaaaaaaaaa1", "aaaaaaaaaaaaaaaaaaa2"}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, cols := range []int{24, 50} {
		e, _, _ := newTestEngine(t, "x\n")
		e.SetCwd(dir)
		e.Resize(10, cols)
		drive(e, ":")
		for _, r := range "e a" {
			e.Input(KeyEvent{Rune: r})
		}
		e.Input(KeyEvent{Key: KeyTab})
		e.Input(KeyEvent{Key: KeyTab})
		want := names
		if cols == 50 {
			want = []string{names[0] + strings.Repeat(" ", 4) + names[1]}
		}
		v := view{e.scr}
		if got := v.PendingOutput(); !slices.Equal(got, want) {
			t.Fatalf("cols %d: list = %q, want %q", cols, got, want)
		}
		if got := string(e.scr.colon); got != "e aaaaaaaaaaaaaaaaaaa" {
			t.Fatalf("cols %d: colon = %q", cols, got)
		}
	}
}

// D450: the prefix several matches share is cut between whole characters
// (nvi txt_fc compares characters, not bytes), and never between a letter
// and a combining mark that follows it.
func TestCommonNamePrefix(t *testing.T) {
	cases := []struct {
		names []string
		want  string
	}{
		{[]string{"aaa", "aab", "aac"}, "aa"},
		{[]string{"café", "cafè"}, "caf"},          // share the byte 0xc3
		{[]string{"あ.txt", "い.txt"}, ""},           // share 0xe3 0x81
		{[]string{"caféx", "cafèx"}, "caf"},      // NFD: share 0xcc too
		{[]string{"caféx1", "caféx2"}, "caféx"}, // a shared mark stays
		{[]string{"cafe", "café"}, "caf"},         // "e" is not "e"+mark
		{[]string{"d/日本1", "d/日本2"}, "d/日本"},       // whole wide characters
		{[]string{"a\xe9x", "a\xe8x"}, "a"},        // bytes that are not UTF-8
	}
	for _, c := range cases {
		if got := commonNamePrefix(c.names); got != c.want {
			t.Errorf("commonNamePrefix(%q) = %q, want %q", c.names, got, c.want)
		}
	}
}

// D450: completing names that differ in a multibyte character leaves the
// word as it was, with no U+FFFD on the colon line.
func TestColonFileCompleteMultibyte(t *testing.T) {
	cases := []struct {
		names []string
		typed string
		want  string
	}{
		{[]string{"café", "cafè"}, "e caf", "e caf"},
		{[]string{"あ.txt", "い.txt"}, "e ", "e "},
		{[]string{"caféx", "cafèx"}, "e caf", "e caf"},
		{[]string{"日本1", "日本2"}, "e 日", "e 日本"},
	}
	for _, c := range cases {
		dir := t.TempDir()
		for _, n := range c.names {
			if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		e, _, _ := newTestEngine(t, "x\n")
		e.SetCwd(dir)
		e.Resize(10, 40)
		drive(e, ":")
		for _, r := range c.typed {
			e.Input(KeyEvent{Rune: r})
		}
		e.Input(KeyEvent{Key: KeyTab})
		if got := string(e.scr.colon); got != c.want {
			t.Errorf("%q + Tab with %q: colon = %q, want %q", c.typed, c.names, got, c.want)
		}
	}
}

// D462: completing decomposed names leaves those names on the colon line
// (not an NFC rewrite), and a second completion still matches them. An NFC
// word matches the same NFD directory entries.
func TestColonFileCompleteNFD(t *testing.T) {
	const (
		nfd1 = "cafe\u0301x1"
		nfd2 = "cafe\u0301x2"
		nfc  = "caf\u00e9x" // NFC of the shared prefix
	)
	dir := t.TempDir()
	for _, n := range []string{nfd1, nfd2} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e, fe, _ := newTestEngine(t, "x\n")
	e.SetCwd(dir)
	e.Resize(10, 40)
	drive(e, ":set filec=@\r:e caf")
	e.Input(KeyEvent{Rune: '@'})
	if got := string(e.scr.colon); got != "e "+nfd1[:len(nfd1)-1] {
		t.Fatalf("first @: colon = %q, want the NFD prefix %q", got, "e "+nfd1[:len(nfd1)-1])
	}
	if got := string(e.scr.colon); got == "e "+nfc {
		t.Fatal("first @ rewrote the name to NFC")
	}
	bells := fe.bells
	e.Input(KeyEvent{Rune: '@'})
	if fe.bells != bells {
		t.Fatalf("second @ rang the bell (%d times)", fe.bells-bells)
	}
	v := view{e.scr}
	got := strings.Join(v.PendingOutput(), "\n")
	if !strings.Contains(got, nfd1) || !strings.Contains(got, nfd2) {
		t.Fatalf("second @ list = %q, want both NFD names", got)
	}

	// A composed word matches the decomposed directory entries, and the
	// completion is the stored name.
	e, _, _ = newTestEngine(t, "x\n")
	e.SetCwd(dir)
	e.Resize(10, 40)
	drive(e, ":e caf")
	e.Input(KeyEvent{Rune: '\u00e9'})
	e.Input(KeyEvent{Key: KeyTab})
	if got := string(e.scr.colon); got != "e "+nfd1[:len(nfd1)-1] {
		t.Fatalf("NFC word + Tab: colon = %q, want NFD prefix", got)
	}
}

// D462: a single match is completed to the directory entry, not its NFC form.
func TestColonFileCompleteNFDSingle(t *testing.T) {
	const stored = "cafe\u0301.txt"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, stored), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, _, _ := newTestEngine(t, "x\n")
	e.SetCwd(dir)
	e.Resize(10, 40)
	drive(e, ":e ")
	for _, r := range "caf\u00e9" {
		e.Input(KeyEvent{Rune: r})
	}
	e.Input(KeyEvent{Key: KeyTab})
	if got := string(e.scr.colon); got != "e "+stored {
		t.Fatalf("colon = %q, want the stored name %q", got, "e "+stored)
	}
}

// TestColonFileCompleteCommands: <Tab> completes wherever a command takes a
// file name, and is a tab everywhere else.
func TestColonFileCompleteCommands(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "in.c"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	const he = "hello.txt"
	for _, c := range []struct{ typed, want string }{
		// The screen commands, and their new-screen forms.
		{":e he", he}, {":edit he", he}, {":E he", he}, {":Edit! he", he},
		{":ex he", he}, {":Ex he", he}, {":vi he", he}, {":Vi he", he}, {":visual! he", he},
		{":vs he", he}, {":vsplit he", he},
		{":n he", he}, {":N he", he}, {":n! he", he}, {":n one he", he}, {":Next +5 he", he},
		// The writes.
		{":w he", he}, {":wn he", he}, {":wq he", he}, {":wq! he", he}, {":x he", he}, {":xit he", he},
		{":1,1w >> he", he}, {":w >>he", he}, {":wq >>he", he}, {":wn>>he", he},
		{":f he", he}, {":so he", he}, {":recover he", he}, {":mk he", he}, {":mkexrc! he", he},
		{":cd su", "sub/in.c"},
		// Shell commands, the command word too.
		{":!he", he}, {":!cat he", he}, {":!./su", "./sub/in.c"}, {":1!he", he}, {":%!sort he", he},
		{":r he", he}, {":r !he", he}, {":r!he", he}, {":r !cat he", he}, {":r!cat he", he},
		{":w !he", he}, {":w !cat he", he}, {":w! !cat he", he},
		{"!!he", he}, {"!!sort he", he},
		// cscope add.
		{":cs add he", he}, {":cscope a he", he}, {":cs! add he", he},

		// No file name here.
		{":cs find g he", ""}, {":cs kill he", ""}, {":cs he", ""}, {":cs add", ""},
		{":s/x/he", ""}, {":g/x/he", ""}, {":s he", ""}, {":set he", ""}, {":map x he", ""},
		{":ta he", ""}, {":ab he", ""}, {":p he", ""}, {":k he", ""}, {":prev he", ""}, {":rew he", ""},
		{":he", ""}, {":e", ""}, {":n", ""}, {":E", ""}, {":w!", ""}, {":vs", ""}, {":W he", ""}, {":zz he", ""},
		{":fg he", "bell"},
		{"/e he", ""}, {"/!he", ""}, {"?r he", ""},
	} {
		e, fe, _ := newTestEngine(t, "x\n")
		e.SetCwd(dir)
		e.Resize(10, 60)
		drive(e, c.typed)
		if e.scr.mode != ModeExColon {
			t.Fatalf("%q: mode %v", c.typed, e.scr.mode)
		}
		typed, bells := string(e.scr.colon), fe.bells
		e.Input(KeyEvent{Rune: '\t'})
		word := "he"
		if strings.HasSuffix(typed, "./su") {
			word = "./su"
		} else if strings.HasSuffix(typed, "su") {
			word = "su"
		}
		want, wantBells := strings.TrimSuffix(typed, word)+c.want, bells
		switch c.want {
		case "":
			want = typed + "\t"
		case "bell":
			want, wantBells = typed, bells+1
		}
		if got := string(e.scr.colon); got != want || fe.bells != wantBells {
			t.Errorf("%q<Tab>: colon %q, want %q (%d bells, want %d)", c.typed, got, want, fe.bells-bells, wantBells-bells)
		}
	}
}

// TestColonFileCompleteExText: the text of an ex :a, and the answer to an
// ex-mode :s///c, are not command lines. ":visual" takes no file on the ex
// screen.
func TestColonFileCompleteExText(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ typed, want string }{
		{":a\re he", "e he\t"},
		{"Qe he", "e hello.txt"},
		{"Qvi he", "vi he\t"},
	} {
		e, _, _ := newTestEngine(t, "x\n")
		e.SetCwd(dir)
		drive(e, c.typed)
		e.Input(KeyEvent{Rune: '\t'})
		if got := string(e.scr.colon); got != c.want {
			t.Errorf("%q<Tab>: %q, want %q", c.typed, got, c.want)
		}
	}
}

// TestColonScreenComplete: :fg and :Fg complete the names of the background
// screens, never file names, and what they give is a name :fg takes.
func TestColonScreenComplete(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"d1", "d2"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	names := []string{"alpha", "d1/beta one", "d1/same", "d2/same"}
	for _, n := range append(names, "alps") {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	setup := func(t *testing.T) (*Engine, *captureFrontend) {
		e, fe, _ := newTestEngine(t, "x\n")
		e.SetCwd(dir)
		e.Resize(40, 60)
		ex(t, e, "set nolock") // the engine of the test before has the files
		for _, n := range names {
			drive(e, ":E "+strings.ReplaceAll(n, " ", "_")+"\r")
			drive(e, ":bg\r")
		}
		if len(e.bg) != len(names) {
			t.Fatalf("%d background screens", len(e.bg))
		}
		e.bg[1].name = names[1] // :E would split it at the blank
		return e, fe
	}
	for _, c := range []struct {
		typed, want string
		list        string
		bells       int
	}{
		{"fg al", "fg alpha", "", 0}, // not alps, a file
		{"Fg al", "Fg alpha", "", 0},
		{"fg be", "fg beta one", "", 0},
		{"fg beta o", "fg beta one", "", 0},
		{"fg d1/b", "fg d1/beta one", "", 0},
		{"fg sa", "fg sa", "d1/same     d2/same", 0},
		{"fg d", "fg d", "d1/beta one d1/same     d2/same", 0},
		{"fg ", "fg ", "alpha       d1/beta one d1/same     d2/same", 0},
		{"fg alpha", "fg alpha", "", 1},
		{"fg no", "fg no", "", 1},
		{"fg", "fg\t", "", 0},
	} {
		e, fe := setup(t)
		drive(e, ":"+c.typed)
		bells := fe.bells
		e.Input(KeyEvent{Rune: '\t'})
		list := strings.TrimSpace(strings.Join(view{e.scr}.PendingOutput(), "\n"))
		if got := string(e.scr.colon); got != c.want || list != c.list || fe.bells-bells != c.bells {
			t.Errorf("%q<Tab>: colon %q, want %q; list %q, want %q; %d bells", c.typed, got, c.want, list, c.list, fe.bells-bells)
		}
		if c.list == "" && c.bells == 0 && c.typed != "fg" {
			drive(e, "\r")
			if b := filepath.Base(e.scr.name); b != filepath.Base(c.want[3:]) {
				t.Errorf("%q: the screen is %q (%s)", c.want, e.scr.name, e.scr.msg)
			}
		}
	}
}
