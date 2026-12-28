package engine

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"govi/engine/buffer"
	"govi/internal/lsp"
)

// fakeGoplsEnv makes the test binary act as gopls (fakeGopls). Its value is a
// directory: the fake logs the messages it gets to the file log there, and
// answers a query with what the file answer says: "null", "error", "hang",
// "die", or lines of "path line column", as in the protocol.
const fakeGoplsEnv = "GOVI_FAKE_GOPLS"

type fakeMsg struct {
	ID     json.RawMessage
	Method string
	Params struct {
		TextDocument struct {
			URI     string
			Version int
			Text    string
		}
		ContentChanges []struct{ Text string }
		Position       struct{ Line, Character int }
		Context        struct{ IncludeDeclaration *bool }
		Item           json.RawMessage
	}
	Result json.RawMessage
}

func fakeGopls(dir string) {
	log, err := os.OpenFile(filepath.Join(dir, "log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o666)
	if err != nil {
		panic(err)
	}
	send := func(id json.RawMessage, rest string) {
		body := fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,%s}`, id, rest)
		fmt.Printf("Content-Length: %d\r\n\r\n%s", len(body), body)
	}
	configured := false
	var held []fakeMsg // queries that came before the configuration
	answer := func(id json.RawMessage, method string) {
		data, _ := os.ReadFile(filepath.Join(dir, "answer"))
		switch ans := strings.TrimSpace(string(data)); ans {
		case "null":
			send(id, `"result":null`)
		case "error":
			send(id, `"error":{"code":0,"message":"no can do\nmore"}`)
		case "hang":
		case "die":
			fmt.Fprintln(os.Stderr, "first line")
			fmt.Fprintln(os.Stderr, "out of luck")
			os.Exit(2)
		default:
			if method == "textDocument/prepareCallHierarchy" {
				send(id, `"result":[{"name":"f","data":[7]}]`)
				return
			}
			var locs []string
			for _, l := range strings.Split(ans, "\n") {
				f := strings.Fields(l)
				uri := lsp.FileURI(f[0])
				rng := fmt.Sprintf(`{"start":{"line":%s,"character":%s},"end":{"line":0,"character":0}}`, f[1], f[2])
				if method == "callHierarchy/incomingCalls" {
					locs = append(locs, fmt.Sprintf(`{"from":{"uri":%q},"fromRanges":[%s,%[2]s]}`, uri, rng))
				} else {
					locs = append(locs, fmt.Sprintf(`{"uri":%q,"range":%s}`, uri, rng))
				}
			}
			send(id, `"result":[`+strings.Join(locs, ",")+`]`)
		}
	}
	in := bufio.NewReader(os.Stdin)
	for {
		size := 0
		for {
			line, err := in.ReadString('\n')
			if err != nil {
				return
			}
			if line = strings.TrimSpace(line); line == "" {
				break
			}
			if v, ok := strings.CutPrefix(line, "Content-Length: "); ok {
				size, _ = strconv.Atoi(v)
			}
		}
		b := make([]byte, size)
		if _, err := io.ReadFull(in, b); err != nil {
			return
		}
		fmt.Fprintf(log, "%s\n", b)
		var m fakeMsg
		if err := json.Unmarshal(b, &m); err != nil {
			panic(err)
		}
		switch m.Method {
		case "initialize", "shutdown":
			send(m.ID, `"result":{}`)
		case "initialized":
			// As gopls does, and like it, wait for the reply.
			send(json.RawMessage(`"cfg"`), `"method":"workspace/configuration","params":{"items":[{}]}`)
		case "exit":
			return
		case "textDocument/definition", "textDocument/references", "textDocument/implementation",
			"textDocument/prepareCallHierarchy", "callHierarchy/incomingCalls":
			if !configured {
				held = append(held, m)
				break
			}
			answer(m.ID, m.Method)
		case "":
			configured = string(m.ID) == `"cfg"` && string(m.Result) == "[null]"
			for _, q := range held {
				answer(q.ID, q.Method)
			}
			held = nil
		}
	}
}

// goplsTest is an engine on the file a.go of a module, with a fake gopls.
type goplsTest struct {
	*Engine
	t    *testing.T
	mod  string // the module's directory
	ctl  string // the fake's
	read int    // messages already returned by log
}

func (g *goplsTest) path(name string) string { return filepath.Join(g.mod, name) }

func (g *goplsTest) write(name, text string) {
	g.t.Helper()
	path := g.path(name)
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		g.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
		g.t.Fatal(err)
	}
}

func (g *goplsTest) answer(format string, args ...any) {
	g.t.Helper()
	if err := os.WriteFile(filepath.Join(g.ctl, "answer"), fmt.Appendf(nil, format, args...), 0o666); err != nil {
		g.t.Fatal(err)
	}
}

// messages returns what the fake got since the last call, one string for
// each: the method, the file below mod, and the text or position.
func (g *goplsTest) messages() []string {
	g.t.Helper()
	data, err := os.ReadFile(filepath.Join(g.ctl, "log"))
	if err != nil && !os.IsNotExist(err) {
		g.t.Fatal(err)
	}
	lines := strings.SplitAfter(string(data), "\n")
	lines = lines[:len(lines)-1]
	var out []string
	for _, l := range lines[g.read:] {
		var m fakeMsg
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			g.t.Fatal(err)
		}
		method := strings.TrimPrefix(m.Method, "textDocument/")
		s := method
		if uri := m.Params.TextDocument.URI; uri != "" {
			path, _ := lsp.FilePath(uri)
			rel, _ := filepath.Rel(g.mod, path)
			s += " " + rel
		}
		switch method {
		case "didOpen":
			s += fmt.Sprintf(" %q", m.Params.TextDocument.Text)
		case "didChange":
			s += fmt.Sprintf(" v%d %q", m.Params.TextDocument.Version, m.Params.ContentChanges[0].Text)
		case "definition", "references", "implementation", "prepareCallHierarchy":
			s += fmt.Sprintf(" %d:%d", m.Params.Position.Line, m.Params.Position.Character)
			if d := m.Params.Context.IncludeDeclaration; d != nil {
				s += fmt.Sprintf(" %v", *d)
			}
		case "callHierarchy/incomingCalls":
			s += " " + string(m.Params.Item)
		case "":
			continue
		}
		out = append(out, s)
	}
	g.read = len(lines)
	return out
}

func (g *goplsTest) wantMessages(what string, want ...string) {
	g.t.Helper()
	if got := g.messages(); !slices.Equal(got, want) {
		g.t.Errorf("%s: gopls got:\n\t%s\nwant:\n\t%s", what,
			strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
	}
}

func (g *goplsTest) wantAt(what, name string, line int64, col int) {
	g.t.Helper()
	if s := g.scr; s.name != name || s.cursor != (Pos{Line: line, Col: col}) {
		g.t.Errorf("%s: at %s %v, want %s %d,%d; message %q", what, s.name, s.cursor, name, line, col, s.msg)
	}
}

func (g *goplsTest) wantMsg(what, want string) {
	g.t.Helper()
	if g.scr.msg != want {
		g.t.Errorf("%s: message %q, want %q", what, g.scr.msg, want)
	}
}

// wantMatches checks the places of the current tag group, as "file line:column"
// with the UTF-16 column.
func (g *goplsTest) wantMatches(what string, want ...string) {
	g.t.Helper()
	var got []string
	for _, m := range g.scr.tagMatches {
		got = append(got, fmt.Sprintf("%s %d:%d", filepath.Base(m.file), m.line, m.col16))
	}
	if !slices.Equal(got, want) {
		g.t.Errorf("%s: %q, want %q; message %q", what, got, want, g.scr.msg)
	}
}

// start puts the cursor at the start of a.go, whatever was done before.
func (g *goplsTest) start() {
	g.t.Helper()
	ex(g.t, g.Engine, "e! "+g.path("a.go"))
	keys(g.Engine, "1G0")
}

const goplsA = "package m\n\nvar é𝄞 = Two\n"

func newGoplsTest(t *testing.T) *goplsTest {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g := &goplsTest{t: t, mod: filepath.Join(dir, "m"), ctl: dir}
	t.Setenv(fakeGoplsEnv, dir)
	old := goplsCommand
	goplsCommand = os.Executable
	t.Cleanup(func() { goplsCommand = old })
	g.write("go.mod", "module m\n")
	g.write("a.go", goplsA)
	g.write("b.go", "package m\n\n// 𝄞é\nvar /*𝄞é*/ Two = 2\n")
	g.Engine = optionEngine(t, g.path("a.go"))
	ex(t, g.Engine, "set gopls")
	return g
}

const ctrlRB = "\x1d"

func TestGoplsJump(t *testing.T) {
	g := newGoplsTest(t)
	a, b := g.path("a.go"), g.path("b.go")
	if g.gopls != nil {
		t.Error("gopls was started before it was needed")
	}
	// Columns go out and come back in UTF-16: é is 1 unit and 𝄞 is 2.
	g.answer("%s 3 12", b)
	keys(g.Engine, "3G$b"+ctrlRB)
	g.wantAt("^]", b, 4, 11)
	g.wantMessages("^]", "initialize", "initialized",
		fmt.Sprintf("didOpen a.go %q", goplsA), "definition a.go 2:10")
	if n := len(g.scr.tagStack); n != 1 {
		t.Errorf("%d locations on the tag stack", n)
	}
	keys(g.Engine, "\x14")
	g.wantAt("^T", a, 3, 9)

	// From blanks, ^] takes the next word, and the cursor goes to it.
	g.answer("%s 0 0", a)
	keys(g.Engine, "3G03l"+ctrlRB+"\x14")
	g.wantAt("^] and ^T in the same file", a, 3, 4)
	// ^T read the file in again, so its text is sent again.
	g.wantMessages("back in a.go", fmt.Sprintf("didChange a.go v2 %q", goplsA), "definition a.go 2:4")

	// A position past the end is brought back into the file.
	g.answer("%s 99 99", a)
	keys(g.Engine, ctrlRB)
	g.wantAt("past the end", a, 3, 11)
}

func TestGoplsNames(t *testing.T) {
	g := newGoplsTest(t)
	g.write("sub/c.go", "package sub\n")
	ex(t, g.Engine, "cd "+g.mod)
	for _, tt := range []struct{ answer, want string }{
		{g.path("a.go"), g.path("a.go")}, // the name it was opened by
		{g.path("sub/c.go"), "sub/c.go"}, // below the current directory
		{writeTemp(t, t.TempDir(), "x.go", "package x\n"), ""},
	} {
		if tt.want == "" {
			tt.want = tt.answer
		}
		g.start()
		g.answer("%s 0 8", tt.answer)
		keys(g.Engine, ctrlRB)
		g.wantAt(tt.want, tt.want, 1, 8)
	}
}

func TestGoplsFailures(t *testing.T) {
	g := newGoplsTest(t)
	a := g.path("a.go")
	for _, tt := range []struct{ answer, want string }{
		{"null", "package: gopls found no definition"},
		{"error", "gopls: no can do"},
		{"die", "gopls ended: out of luck"},
		{"null", "package: gopls found no definition"}, // started again
	} {
		g.answer("%s", tt.answer)
		keys(g.Engine, "1G0"+ctrlRB)
		g.wantMsg(tt.answer, tt.want)
		g.wantAt(tt.answer, a, 1, 0)
	}
	if len(g.scr.tagStack) != 0 {
		t.Error("a failed ^] pushed a location")
	}

	// A modified buffer is not left.
	g.answer("%s 0 0", g.path("b.go"))
	keys(g.Engine, "x"+ctrlRB)
	if !strings.HasPrefix(g.scr.msg, "No write since last change") {
		t.Errorf("modified buffer: %q", g.scr.msg)
	}
	g.wantAt("modified buffer", a, 1, 0)

	ex(t, g.Engine, "set secure")
	keys(g.Engine, ctrlRB)
	g.wantMsg("secure", "The gopls option is not supported when the secure edit option is set")
}

func TestGoplsNotFound(t *testing.T) {
	g := newGoplsTest(t)
	dir := t.TempDir()
	for _, v := range []string{"PATH", "HOME", "GOBIN", "GOPATH"} {
		t.Setenv(v, dir)
	}
	goplsCommand = findGopls
	keys(g.Engine, ctrlRB)
	if !strings.HasPrefix(g.scr.msg, "gopls: not found; install it") {
		t.Errorf("message %q", g.scr.msg)
	}
	if len(g.gopls) != 0 {
		t.Error("a gopls that was not started is kept")
	}
	// Found where go install puts it.
	bin := filepath.Join(dir, "go", "bin")
	if err := os.MkdirAll(bin, 0o777); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(bin, "gopls")
	if err := os.WriteFile(want, nil, 0o777); err != nil {
		t.Fatal(err)
	}
	if got, err := findGopls(); got != want || err != nil {
		t.Errorf("findGopls: %q, %v", got, err)
	}
}

func TestGoplsEnv(t *testing.T) {
	empty, dir := t.TempDir(), t.TempDir()
	t.Setenv("PATH", empty)
	t.Setenv("GOROOT", "")
	old := goDirs
	t.Cleanup(func() { goDirs = old })
	goDirs = []string{empty, dir}

	g := newGoplsTest(t)
	keys(g.Engine, ctrlRB)
	g.wantMsg("no go command", "gopls: the go command, which it needs, was not found")

	if err := os.WriteFile(filepath.Join(dir, "go"), nil, 0o777); err != nil {
		t.Fatal(err)
	}
	env, err := goplsEnv()
	if want := "PATH=" + empty + ":" + dir; err != nil || env[len(env)-1] != want {
		t.Errorf("last of the environment %q, %v; want %q", env[len(env)-1], err, want)
	}
}

// Only a Go file's ^], with the option on, is for gopls.
func TestGoplsNotUsed(t *testing.T) {
	g := newGoplsTest(t)
	tags := writeTemp(t, t.TempDir(), "tags", "package\t"+g.path("b.go")+"\t2\n")
	ex(t, g.Engine, "set tags="+tags, "set nogopls")
	keys(g.Engine, ctrlRB)
	g.wantAt("option off", g.path("b.go"), 2, 0)
	ex(t, g.Engine, "set gopls", "e "+writeTemp(t, t.TempDir(), "f.txt", "package\n"))
	keys(g.Engine, ctrlRB)
	g.wantAt("text file", g.path("b.go"), 2, 0)
	if g.gopls != nil {
		t.Error("gopls was started")
	}
}

// What gopls is told before a query.
func TestGoplsSync(t *testing.T) {
	g := newGoplsTest(t)
	g.answer("null")
	keys(g.Engine, ctrlRB)
	g.messages()

	keys(g.Engine, "x")
	g.wantMessages("an edit")
	keys(g.Engine, ctrlRB)
	text := goplsA[1:]
	g.wantMessages("after an edit", fmt.Sprintf("didChange a.go v2 %q", text), "definition a.go 0:0")
	keys(g.Engine, "u"+ctrlRB)
	g.wantMessages("after undo", fmt.Sprintf("didChange a.go v3 %q", goplsA), "definition a.go 0:0")

	// Files changed on disk: read again, each by opening and closing it.
	g.write("b.go", "package m // changed\n")
	keys(g.Engine, ctrlRB)
	g.wantMessages("changed file", `didOpen b.go "package m // changed\n"`, "didClose b.go", "definition a.go 0:0")
	g.write("sub/new.go", "package sub\xff\n")
	g.write("notes.txt", "x")
	g.write(".hidden/x.go", "package x")
	g.write("testdata/x.go", "package x")
	keys(g.Engine, ctrlRB)
	g.wantMessages("new file", `didOpen sub/new.go "package sub`+"\uFFFD"+`\n"`, "didClose sub/new.go", "definition a.go 0:0")
	os.Remove(g.path("sub/new.go"))
	keys(g.Engine, ctrlRB)
	g.wantMessages("removed file", `didOpen sub/new.go ""`, "didClose sub/new.go", "definition a.go 0:0")
	keys(g.Engine, ctrlRB)
	g.wantMessages("nothing changed", "definition a.go 0:0")

	// Another screen's modified buffer goes out too (a.go still counts as
	// modified after the undo); when it is written, gopls goes back to the
	// file.
	ex(t, g.Engine, "E "+g.path("b.go"))
	keys(g.Engine, "x"+ctrlRB)
	g.wantMessages("second screen", `didOpen b.go "ackage m // changed\n"`, "definition b.go 0:0")
	keys(g.Engine, "\x17"+ctrlRB)
	g.wantMessages("both files", "definition a.go 0:0")
	keys(g.Engine, "\x17")
	ex(t, g.Engine, "w")
	keys(g.Engine, "\x17"+ctrlRB)
	g.wantMessages("written", "didClose b.go", `didOpen b.go "ackage m // changed\n"`, "didClose b.go", "definition a.go 0:0")

	// A changed go.mod, or very many files: gopls starts afresh.
	restarted := []string{"shutdown", "exit", "initialize", "initialized",
		"didOpen a.go " + strconv.Quote(goplsA), "definition a.go 0:0"}
	g.write("go.mod", "module m // changed\n")
	keys(g.Engine, ctrlRB)
	g.wantMessages("go.mod", restarted...)
	for i := range goplsMaxChanged + 1 {
		g.write(fmt.Sprintf("many%d.go", i), "package m\n")
	}
	keys(g.Engine, ctrlRB)
	g.wantMessages("many files", restarted...)
}

func TestGoplsText(t *testing.T) {
	for in, want := range map[string]string{
		"":               "",
		"a\nb\n":         "a\nb\n",
		"a\n\nb":         "a\n\nb",
		"\xff𝄞\r\né\xc3": "\uFFFD𝄞\r\né\uFFFD",
	} {
		e := optionEngine(t, writeTemp(t, t.TempDir(), "f.go", in))
		if got, err := goplsText(e.scr.exf); got != want || err != nil {
			t.Errorf("%q: %q, %v; want %q", in, got, err, want)
		}
	}
	line := []rune{'a', '𝄞', buffer.RawByteBase + 0xff, 'é', 'z'}
	for col, col16 := range []int{0, 1, 3, 4, 5, 6} {
		if got := utf16Col(line, col); got != col16 {
			t.Errorf("utf16Col(%d) = %d, want %d", col, got, col16)
		}
		if got := colOfUTF16(line, col16); got != col {
			t.Errorf("colOfUTF16(%d) = %d, want %d", col16, got, col)
		}
	}
}

// One gopls serves a module and the files outside it that its answers lead
// to; another module gets its own. All end with the engine or the option.
func TestGoplsProcesses(t *testing.T) {
	g := newGoplsTest(t)
	lib := t.TempDir()
	writeTemp(t, lib, "go.mod", "module lib\n")
	libFile := writeTemp(t, lib, "lib.go", "package lib\n")
	g.answer("%s 0 8", libFile)
	keys(g.Engine, ctrlRB)
	g.wantAt("dependency", libFile, 1, 8)
	first := g.gopls[g.mod]
	keys(g.Engine, ctrlRB)
	if len(g.gopls) != 2 || g.gopls[lib] != first {
		t.Errorf("the dependency has a gopls of its own: %v", g.gopls)
	}

	other := t.TempDir()
	writeTemp(t, other, "go.mod", "module other\n")
	ex(t, g.Engine, "e "+writeTemp(t, other, "o.go", "package other\n"))
	g.answer("null")
	keys(g.Engine, ctrlRB)
	second := g.gopls[other]
	if second == nil || second == first {
		t.Fatalf("no gopls of its own for another module: %v", g.gopls)
	}

	ex(t, g.Engine, "E", "set nogopls")
	if g.gopls == nil {
		t.Error("stopped while a screen has the option on")
	}
	keys(g.Engine, "\x17")
	ex(t, g.Engine, "set nogopls")
	if g.gopls != nil {
		t.Error("not stopped with the option off")
	}
	for i, c := range []*goplsConn{first, second} {
		select {
		case <-c.ended:
		default:
			t.Errorf("process %d is still running", i)
		}
	}
}

func TestGoplsRoot(t *testing.T) {
	top := t.TempDir()
	mk := func(name string) string {
		path := filepath.Join(top, name)
		os.MkdirAll(filepath.Dir(path), 0o777)
		if err := os.WriteFile(path, nil, 0o666); err != nil {
			t.Fatal(err)
		}
		return path
	}
	mk("w/go.work")
	mk("w/a/go.mod")
	mk("n/go.mod")
	for _, tt := range []struct {
		file, work, root string
		tree             bool
	}{
		{"w/a/b/x.go", "", "w", true},
		{"w/a/b/x.go", "off", "w/a", true},
		{"n/b/x.go", "", "n", true},
		{"p/x.go", "", "p", false},
	} {
		t.Setenv("GOWORK", tt.work)
		root, tree := goplsRoot(filepath.Join(top, tt.file))
		if root != filepath.Join(top, tt.root) || tree != tt.tree {
			t.Errorf("%s: %s, %v", tt.file, root, tree)
		}
	}
}

func TestGoplsInterrupt(t *testing.T) {
	g := newGoplsTest(t)
	g.answer("hang")
	time.AfterFunc(300*time.Millisecond, g.Interrupt)
	start := time.Now()
	keys(g.Engine, ctrlRB)
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("^C took %v", d)
	}
	g.wantMsg("^C", "Interrupted")
	// The same gopls answers the next query.
	g.answer("%s 0 8", g.path("b.go"))
	keys(g.Engine, ctrlRB)
	g.wantAt("after ^C", g.path("b.go"), 1, 8)
	if n := strings.Count(strings.Join(g.messages(), "\n"), "initialized"); n != 1 {
		t.Errorf("gopls was started %d times", n)
	}
}

func TestGoplsMkexrc(t *testing.T) {
	g := newGoplsTest(t)
	rc := filepath.Join(t.TempDir(), "rc")
	for _, on := range []bool{true, false} {
		if !on {
			ex(t, g.Engine, "set nogopls")
		}
		ex(t, g.Engine, "mkexrc! "+rc)
		data, err := os.ReadFile(rc)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(data), "gopls"); got != on {
			t.Errorf("gopls %v: written %v", on, got)
		}
	}
}

func TestGoplsCommand(t *testing.T) {
	g := newGoplsTest(t)
	a, b := g.path("a.go"), g.path("b.go")
	ex(t, g.Engine, "set nogopls") // the command does not need the option
	keys(g.Engine, "3G$b")
	g.answer("%s 3 12\n%s 2 0\n%s 0 8\n%[2]s 2 0", b, a, b)
	for _, tt := range []struct {
		cmd, word, msg string
		sent           []string
	}{
		{"gopls r", "references", "Two: 3 references.", []string{"references a.go 2:10 false"}},
		{"gopls references", "references", "Two: 3 references.", []string{"references a.go 2:10 false"}},
		{"gop i", "implementations", "Two: 3 implementations.", []string{"implementation a.go 2:10"}},
		{"gopls d", "definition", "Two: 3 definitions.", []string{"definition a.go 2:10"}},
	} {
		g.messages()
		keys(g.Engine, ":"+tt.cmd+"\r")
		// In the order of file and line, whatever order gopls has, and
		// each place once.
		g.wantAt(tt.cmd, a, 3, 0)
		g.wantMsg(tt.cmd, tt.msg)
		got := g.messages()
		if n := len(tt.sent); len(got) < n || !slices.Equal(got[len(got)-n:], tt.sent) {
			t.Errorf("%s: gopls got %q, want %q at the end", tt.cmd, got, tt.sent)
		}
		keys(g.Engine, ":tagn\r")
		g.wantAt(tt.cmd+", tagnext", b, 1, 8)
		keys(g.Engine, ":tagn\r")
		g.wantAt(tt.cmd+", tagnext again", b, 4, 11)
		keys(g.Engine, ":tagp\r:tagpr\r") // :tagp is :tagpop
		g.wantAt(tt.cmd+", tagpop", a, 3, 9)
	}
	// Only the places that call it are callers: two in c.go.
	g.write("c.go", "package m\n\nvar x = []any{Two, Two(1), Two[int](2), Two /**/}\n")
	c := g.path("c.go")
	g.answer("%s 2 14\n%[1]s 2 19\n%[1]s 2 27\n%[1]s 2 40", c)
	g.messages()
	g.Resize(20, 400)
	keys(g.Engine, ":gopls c\r")
	g.wantAt("callers", c, 3, 19)
	g.wantMatches("callers", "c.go 3:19", "c.go 3:27")
	// The new file's status line follows the count, on the same row, if the
	// row has room. Neither waits for a key.
	if m := g.scr.msg; !strings.HasPrefix(m, "Two: 2 callers; ") || !strings.Contains(m, "c.go: 3 lines") {
		t.Errorf("callers: message %q", m)
	}
	got := g.messages()
	if want := []string{"prepareCallHierarchy a.go 2:10",
		`callHierarchy/incomingCalls {"name":"f","data":[7]}`}; !slices.Equal(got[len(got)-2:], want) {
		t.Errorf("callers: gopls got %q, want %q at the end", got, want)
	}
	keys(g.Engine, "\x14")
	g.wantAt("callers, ^T", a, 3, 9)
	g.Resize(20, 30)
	keys(g.Engine, ":gopls c\r")
	g.wantMsg("callers, narrow", "Two: 2 callers")
	keys(g.Engine, "\x14")
	g.wantAt("callers, narrow, ^T", a, 3, 9)
	g.Resize(20, 400)

	if g.scr.lastTag != "" {
		t.Errorf("the previous tag is %q", g.scr.lastTag)
	}

	// The option's being off is what stops gopls, whoever started it.
	if g.gopls == nil {
		t.Error("gopls is not kept")
	}
	ex(t, g.Engine, "set nogopls")
	if g.gopls != nil {
		t.Error("not stopped by :set nogopls")
	}

	g.answer("null")
	for cmd, want := range map[string]string{
		"gopls":     "Usage: " + goplsUsage,
		"gopls x":   "Usage: " + goplsUsage,
		"gopls r x": "Usage: " + goplsUsage,
		"3gopls r":  "Usage: " + goplsUsage,
		"gopls r":   "Two: gopls found no references",
		"gopls c":   "Two: gopls found no callers",
		"go r":      "The go command is unknown",
		"Go r":      "The Go command is unknown",
		"G":         "The G command is unknown",
		"Gui":       "The Gui command is unknown",
	} {
		keys(g.Engine, "3G$b:"+cmd+"\r")
		g.wantMsg(cmd, want+".")
	}
	keys(g.Engine, "2G:gopls r\r")
	g.wantMsg("empty line", "Cursor not in a word.")
	ex(t, g.Engine, "e "+writeTemp(t, t.TempDir(), "f.txt", "word\n"))
	keys(g.Engine, ":gopls r\r")
	g.wantMsg("not Go", "gopls: the current file is not a Go file.")
}

// The vi commands gc gd gi gr, with gn and gp, and :gc :gd :gi :gr.
func TestGoplsShort(t *testing.T) {
	g := newGoplsTest(t)
	a, b := g.path("a.go"), g.path("b.go")
	keys(g.Engine, "3G$b")
	g.answer("%s 0 8\n%[1]s 2 0", b)
	for _, tt := range []struct{ in, word, sent string }{
		{"gd", "definitions", "definition a.go 2:10"},
		{"gi", "implementations", "implementation a.go 2:10"},
		{"gr", "references", "references a.go 2:10 false"},
		{":gd\r", "definitions", "definition a.go 2:10"},
		{":gi\r", "implementations", "implementation a.go 2:10"},
		{":gr\r", "references", "references a.go 2:10 false"},
	} {
		g.messages()
		keys(g.Engine, tt.in)
		g.wantAt(tt.in, b, 1, 8)
		if m := g.scr.msg; !strings.HasPrefix(m, "Two: 2 "+tt.word) {
			t.Errorf("%q: message %q", tt.in, m)
		}
		if got := g.messages(); len(got) == 0 || got[len(got)-1] != tt.sent {
			t.Errorf("%q: gopls got %q, want %q at the end", tt.in, got, tt.sent)
		}
		keys(g.Engine, "gn")
		g.wantAt(tt.in+" gn", b, 3, 0)
		keys(g.Engine, "gn")
		g.wantMsg(tt.in+" gn gn", "Already at the last tag of this group")
		keys(g.Engine, "gp")
		g.wantAt(tt.in+" gp", b, 1, 8)
		keys(g.Engine, "gp")
		g.wantMsg(tt.in+" gp gp", "Already at the first tag of this group")
		keys(g.Engine, ":tn\r")
		g.wantAt(tt.in+" :tn", b, 3, 0)
		keys(g.Engine, ":tp!\r")
		g.wantAt(tt.in+" :tp!", b, 1, 8)
		keys(g.Engine, "\x14")
		g.wantAt(tt.in+" ^T", a, 3, 9)
	}
	keys(g.Engine, "gn")
	g.wantMsg("gn, no tags", "The tags stack is empty")
	keys(g.Engine, "gp")
	g.wantMsg("gp, no tags", "The tags stack is empty")

	g.write("c.go", "package m\n\nvar x = []any{Two(1), Two}\n")
	g.answer("%s 2 14\n%[1]s 2 22", g.path("c.go"))
	for _, in := range []string{"gc", ":gc\r"} {
		keys(g.Engine, in)
		g.wantAt(in, g.path("c.go"), 3, 14)
		keys(g.Engine, "\x14")
		g.wantAt(in+" ^T", a, 3, 9)
	}

	// What is wrong with a command is said once both its keys are read, and
	// neither is left to do something else.
	const usage = "Usage: gc | gd | gi | gn | gp | gr"
	g.messages()
	text := bufText(g.Engine)
	for in, want := range map[string]string{
		"gx": usage, "gg": usage, "g\r": usage, "3gr": usage, "\"agr": usage,
		"dgr":   "g may not be used as a motion command",
		"cgd":   "g may not be used as a motion command",
		"g\x1b": "", "3g\x1b": "", "dg\x1b": "",
	} {
		keys(g.Engine, in)
		if g.scr.msg != want || !g.vi.idle() || g.scr.mode != ModeCommand {
			t.Errorf("%q: message %q, want %q; idle %v", in, g.scr.msg, want, g.vi.idle())
		}
		g.wantAt(in, a, 3, 9)
	}
	for in, want := range map[string]string{
		"gr x": "Usage: [Gg]r[!]", "3gd": "Usage: [Gg]d[!]", "tn x": "Usage: tn[!]", "2tp": "Usage: tp[!]",
		"gre": "The gre command is unknown", "Tn": "The Tn command is unknown",
	} {
		keys(g.Engine, ":"+in+"\r")
		g.wantMsg(in, want+".")
	}
	if got := g.messages(); len(got) != 0 || bufText(g.Engine) != text {
		t.Errorf("gopls got %q, text %q", got, bufText(g.Engine))
	}

	// '.' repeats the last change, not a g command; a g command is no change.
	g.answer("%s 0 8", a)
	keys(g.Engine, "1G0x3G$bgr")
	g.wantAt("gr in a changed file", a, 1, 7) // 8 is past the end now
	keys(g.Engine, "1G0.")
	if got, _, _ := strings.Cut(bufText(g.Engine), "\n"); got != "ckage m" {
		t.Errorf("after . line 1 is %q", got)
	}

	// The modified buffer is left with ! or in a new screen.
	g.answer("%s 0 8", b)
	keys(g.Engine, "3G$bgr")
	if !strings.HasPrefix(g.scr.msg, "No write since last change") {
		t.Errorf("gr, modified: %q", g.scr.msg)
	}
	keys(g.Engine, ":Gr\r")
	g.wantAt(":Gr", b, 1, 8)
	if len(g.screens) != 2 {
		t.Errorf(":Gr: %d screens", len(g.screens))
	}
	keys(g.Engine, ":q\r:gr!\r")
	g.wantAt(":gr!", b, 1, 8)
}

// A map of the user's comes before the g commands, and g is never mapped
// after its first key.
func TestGoplsShortMaps(t *testing.T) {
	g := newGoplsTest(t)
	a, b := g.path("a.go"), g.path("b.go")
	g.answer("%s 0 8", b)
	ex(t, g.Engine, "map gr 1G0", "map d j")
	keys(g.Engine, "3G$bgr")
	g.wantAt("mapped gr", a, 1, 0)
	keys(g.Engine, "3G$bgd")
	g.wantAt("gd with d mapped", b, 1, 8)
}

// With the option off g is no command and :gr and its like are unknown, as in
// nvi, and gopls is not asked. :tn and :tp are there all the same.
func TestGoplsShortOff(t *testing.T) {
	g := newGoplsTest(t)
	a, b := g.path("a.go"), g.path("b.go")
	out := func(cmd string) string {
		t.Helper()
		g.scr.pendingOutput = nil
		if err := g.exExecute(cmd); err != nil {
			t.Fatalf(":%s: %v", cmd, err)
		}
		return strings.Join(g.scr.pendingOutput, "\n")
	}
	help := []string{"exusage gr", "exusage Gr", "exusage gd", "exusage", "viusage g", "viusage"}
	for i, want := range []string{
		"Command: go to the references to the Go name at the cursor\n  Usage: [Gg]r[!]",
		"Command: go to the references to the Go name at the cursor\n  Usage: [Gg]r[!]",
		"Command: go to the definition of the Go name at the cursor\n  Usage: [Gg]d[!]",
		"       [Gg]r: go to", "Usage: gc | gd | gi | gn | gp | gr", "\n g go to",
	} {
		if got := out(help[i]); !strings.Contains(got, want) {
			t.Errorf(":%s: %q", help[i], got)
		}
	}
	g.scr.pendingOutput = nil

	ex(t, g.Engine, "set nogopls")
	for i, want := range []string{
		"The gr command is unknown", "The Gr command is unknown", "The gd command is unknown",
		"", "The g key has no current meaning", "",
	} {
		got := out(help[i])
		if want != "" && got != want || strings.Contains(got, "[Gg]r: ") || strings.Contains(got, "\n g go to") {
			t.Errorf("off, :%s: %q", help[i], got)
		}
	}
	g.scr.pendingOutput = nil
	if got := out("exusage g"); !strings.Contains(got, "g[lobal]") {
		t.Errorf(":exusage g: %q", got)
	}
	g.scr.pendingOutput = nil

	for _, c := range []string{"gc", "gd", "gi", "gr", "Gc", "Gd", "Gi", "Gr"} {
		keys(g.Engine, "3G$b:"+c+"\r")
		g.wantMsg(c, "The "+c+" command is unknown.")
		keys(g.Engine, ":"+c+"! x\r")
		g.wantMsg(c+"! x", "The "+c+" command is unknown.")
	}
	for _, in := range []string{"g", "3g", "\"ag", "dg"} {
		keys(g.Engine, "3G$b"+in)
		g.wantMsg(in, "g isn't a vi command")
		if !g.vi.idle() {
			t.Errorf("%q leaves a command begun", in)
		}
		g.wantAt(in, a, 3, 9)
	}
	if g.gopls != nil {
		t.Error("gopls was started")
	}

	// The groups of the tags files too.
	tags := writeTemp(t, t.TempDir(), "tags", "Two\t"+b+"\t1\nTwo\t"+b+"\t3\n")
	ex(t, g.Engine, "set tags="+tags)
	keys(g.Engine, ctrlRB)
	g.wantAt("^]", b, 1, 0)
	keys(g.Engine, ":tn\r")
	g.wantAt(":tn", b, 3, 0)
	keys(g.Engine, ":tp\r")
	g.wantAt(":tp", b, 1, 0)
	keys(g.Engine, ":tp\r")
	g.wantMsg(":tp at the first", "Already at the first tag of this group.")
}

func TestGoplsForceAndScreen(t *testing.T) {
	g := newGoplsTest(t)
	a, b := g.path("a.go"), g.path("b.go")
	g.answer("%s 0 8", b)
	keys(g.Engine, "x:gopls d\r")
	if !strings.HasPrefix(g.scr.msg, "No write since last change") {
		t.Errorf("modified buffer: %q", g.scr.msg)
	}
	keys(g.Engine, ":Gopls d\r")
	g.wantAt(":Gopls", b, 1, 8)
	if len(g.screens) != 2 || len(g.scr.tagStack) != 1 {
		t.Errorf("%d screens, %d tags", len(g.screens), len(g.scr.tagStack))
	}
	keys(g.Engine, ":q\r")
	g.wantAt("the first screen", a, 1, 0)
	keys(g.Engine, ":gopls! d\r")
	g.wantAt(":gopls!", b, 1, 8)
}

// The places of a group are found by their text once lines have moved.
func TestGoplsMovedLines(t *testing.T) {
	g := newGoplsTest(t)
	a := g.path("a.go")
	g.write("a.go", "package m\n\nvar a = 1\nvar b = a\n\xffvar c = a // é\nvar d = a\n")
	g.start()
	g.answer("%s 3 8\n%[1]s 4 9\n%[1]s 5 8", a)
	keys(g.Engine, "3Gw:gopls r\r")
	g.wantAt("first", a, 4, 8)
	keys(g.Engine, "1GOnew\x1bOnew\x1b:tagn\r")
	g.wantAt("lines added above", a, 7, 9)
	keys(g.Engine, "1G3dd:tagn\r")
	g.wantAt("lines deleted", a, 5, 8)
	keys(g.Engine, "4GA!\x1b1G:tagpr\r")
	if g.scr.cursor.Line != 5 || g.scr.msg != "r a: the line has changed since gopls was asked." {
		t.Errorf("changed line: %v %q", g.scr.cursor, g.scr.msg)
	}

	// An unwritten buffer's lines are known by the buffer's text.
	g.start()
	g.answer("%s 1 4", a)
	keys(g.Engine, "Ovar zz = 1\x1bjOvar zz2 = 1\x1b:gopls d\r")
	if len(g.scr.tagMatches) != 1 || g.scr.tagMatches[0].search != "var zz2 = 1" {
		t.Errorf("text of a line not written: %+v", g.scr.tagMatches)
	}
}

// TestGoplsReal runs the real gopls, found as the editor finds it, on a small
// module.
func TestGoplsReal(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	if _, err := findGopls(); err != nil {
		t.Skip(err)
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir() // reached through a symbolic link on macOS
	writeTemp(t, dir, "go.mod", "module m\n\ngo 1.21\n")
	b := writeTemp(t, dir, "b.go", "package m\n\nfunc (T) Close() {}\n\ntype T int\n\nfunc Close() {}\n")
	a := writeTemp(t, dir, "a.go", "package m\n\nimport \"errors\"\n\nfunc f(é T) error {\n\té.Close()\n\tClose()\n\treturn errors.New(\"𝄞\")\n}\n")
	writeTemp(t, dir, "x_plan9.go", "package m\n\nfunc onPlan9() {}\n\nfunc g() { onPlan9() }\n")
	g := &goplsTest{Engine: optionEngine(t, a), t: t, mod: dir}
	ex(t, g.Engine, "set gopls")

	keys(g.Engine, "6G$bb"+ctrlRB)
	g.wantAt("method", b, 3, 9)
	keys(g.Engine, "\x147G^"+ctrlRB)
	g.wantAt("function of the same name", b, 7, 5)
	keys(g.Engine, "\x14/New\r"+ctrlRB)
	if filepath.Base(g.scr.name) != "errors.go" || g.scr.cursor.Col != 5 {
		t.Errorf("standard library: %s %v %q", g.scr.name, g.scr.cursor, g.scr.msg)
	}
	keys(g.Engine, "/&errorString\rl"+ctrlRB)
	if got := string(g.scr.lineView(g.scr.cursor.Line)); !strings.HasPrefix(got, "type errorString") {
		t.Errorf("within the standard library: %q, message %q", got, g.scr.msg)
	}
	if n := len(map[*goplsConn]bool{g.gopls[dir]: true}); n != 1 || g.gopls[filepath.Dir(filepath.Dir(g.scr.name))] != g.gopls[dir] {
		t.Error("the standard library has a gopls of its own")
	}
	keys(g.Engine, "\x14\x14")

	// Text not written yet.
	keys(g.Engine, "7Gounsaved()\x1b4Gofunc unsaved() {}\x1b9G0"+ctrlRB)
	g.wantAt("unsaved text", a, 5, 5)
	ex(t, g.Engine, "e!")

	// Files changed, added and removed on disk.
	g.write("b.go", "package m\n\ntype T int\n\nfunc (T) Close() {}\n")
	g.write("c.go", "package m\n\nfunc Close() {}\n")
	keys(g.Engine, "7G^"+ctrlRB)
	g.wantAt("added file", g.path("c.go"), 3, 5)
	keys(g.Engine, "\x146G$bb"+ctrlRB)
	g.wantAt("changed file", b, 5, 9)
	keys(g.Engine, "\x14")
	os.Remove(g.path("c.go"))
	keys(g.Engine, "7G^"+ctrlRB)
	g.wantAt("removed file", a, 7, 1)

	g.write("i.go", "package m\n\ntype Closer interface{ Close() }\n\nfunc h(c Closer) {\n\tc.Close()\n\tvar f = f\n\t_ = f\n\t_, _ = Closer(T(1)), f(1)\n}\n\nfunc k() { f(2); f(3) }\n")
	keys(g.Engine, "5G0w")
	for cmd, want := range map[string][]string{
		"c": {"i.go 12:11", "i.go 12:17"},
		"r": {"i.go 7:9", "i.go 12:11", "i.go 12:17"},
		"d": {"a.go 5:5"},
	} {
		g.start()
		keys(g.Engine, "5G0w:gopls "+cmd+"\r")
		g.wantMatches("f, "+cmd, want...)
	}
	g.start()
	keys(g.Engine, "6G$bb:gopls c\r")
	g.wantMatches("the method Close, c", "a.go 6:3", "i.go 6:3")
	g.start()
	ex(t, g.Engine, "e "+g.path("i.go"))
	keys(g.Engine, "3G$bb:gopls i\r")
	g.wantMatches("implementations", "b.go 5:9")

	ex(t, g.Engine, "e "+g.path("x_plan9.go"))
	keys(g.Engine, "5G0fo"+ctrlRB)
	g.wantAt("another system's file", g.path("x_plan9.go"), 3, 5)
}
