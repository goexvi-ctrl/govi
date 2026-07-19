package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// run executes src in a fresh shell and returns (combined output, status).
func run(t *testing.T, src string) (string, int) {
	t.Helper()
	s := New()
	var out strings.Builder
	sio := &IO{in: strings.NewReader(""), out: &out, err: &out}
	status := s.Run(src, sio)
	s.runExitTrap(sio)
	return out.String(), status
}

func runIn(t *testing.T, src, stdin string) (string, int) {
	t.Helper()
	s := New()
	var out strings.Builder
	sio := &IO{in: strings.NewReader(stdin), out: &out, err: &out}
	status := s.Run(src, sio)
	return out.String(), status
}

type shTest struct {
	name   string
	src    string
	want   string
	status int
}

func runTable(t *testing.T, tests []shTest) {
	t.Helper()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, status := run(t, tc.src)
			if got != tc.want {
				t.Errorf("output:\n got: %q\nwant: %q", got, tc.want)
			}
			if status != tc.status {
				t.Errorf("status: got %d, want %d", status, tc.status)
			}
		})
	}
}

func TestBasics(t *testing.T) {
	runTable(t, []shTest{
		{"echo", `echo hello world`, "hello world\n", 0},
		{"echo-n", `echo -n hi`, "hi", 0},
		{"echo-e", `echo -e 'a\tb'`, "a\tb\n", 0},
		{"semicolons", `echo a; echo b`, "a\nb\n", 0},
		{"comment", "echo a # comment\necho b", "a\nb\n", 0},
		{"empty", ``, "", 0},
		{"status-true", `true`, "", 0},
		{"status-false", `false`, "", 1},
		{"not", `! false`, "", 0},
		{"not-true", `! true`, "", 1},
		{"line-continuation", "echo a \\\nb", "a b\n", 0},
		{"exit-status-var", `false; echo $?`, "1\n", 0},
		{"cmd-not-found", `nosuchcmd 2>/dev/null; echo $?`, "127\n", 0},
	})
}

func TestQuoting(t *testing.T) {
	runTable(t, []shTest{
		{"single", `echo 'a  $b  c'`, "a  $b  c\n", 0},
		{"double", `x=1; echo "x=$x"`, "x=1\n", 0},
		{"backslash", `echo a\ b`, "a b\n", 0},
		{"mixed", `echo 'a'"b"c\!`, "abc!\n", 0},
		{"empty-quotes", `set -- ""; echo $#`, "1\n", 0},
		{"dollar-in-single", `echo '$HOME'`, "$HOME\n", 0},
		{"nested-dq-in-subst", `echo "$(echo "a b")"`, "a b\n", 0},
	})
}

func TestVariables(t *testing.T) {
	runTable(t, []shTest{
		{"assign", `x=5; echo $x`, "5\n", 0},
		{"braces", `x=ab; echo ${x}c`, "abc\n", 0},
		{"default", `echo ${nope:-fallback}`, "fallback\n", 0},
		{"default-set", `x=v; echo ${x:-fallback}`, "v\n", 0},
		{"assign-default", `echo ${x:=zz}; echo $x`, "zz\nzz\n", 0},
		{"alt", `x=v; echo ${x:+alt}`, "alt\n", 0},
		{"alt-unset", `echo "[${x:+alt}]"`, "[]\n", 0},
		{"length", `x=hello; echo ${#x}`, "5\n", 0},
		{"strip-suffix", `x=file.tar.gz; echo ${x%.gz} ${x%%.t*}`, "file.tar file\n", 0},
		{"strip-prefix", `x=a/b/c; echo ${x#*/} ${x##*/}`, "b/c c\n", 0},
		{"unset", `x=1; unset x; echo "[$x]"`, "[]\n", 0},
		{"temp-assign", `f() { echo "$v"; }; v=1; v=2 f; echo "$v"`, "2\n1\n", 0},
		{"nounset", `set -u; echo $undefined_var_xyz 2>&1 >/dev/null; true`,
			"ish: undefined_var_xyz: parameter not set\n", 1},
	})
}

func TestPositional(t *testing.T) {
	runTable(t, []shTest{
		{"at-quoted", `set -- "a b" c; for x in "$@"; do echo "[$x]"; done`, "[a b]\n[c]\n", 0},
		{"at-empty", `set --; for x in "$@"; do echo "[$x]"; done; echo done`, "done\n", 0},
		{"star-quoted", `IFS=,; set -- a b c; echo "$*"`, "a,b,c\n", 0},
		{"count", `set -- a b c; echo $#`, "3\n", 0},
		{"shift", `set -- a b c; shift; echo "$1 $#"`, "b 2\n", 0},
		{"shift-n", `set -- a b c; shift 2; echo "$1"`, "c\n", 0},
		{"at-prefix", `set -- x y; echo "pre$@post"`, "prex ypost\n", 0},
	})
}

func TestFieldSplitting(t *testing.T) {
	runTable(t, []shTest{
		{"basic", `v="a b  c"; set -- $v; echo $#`, "3\n", 0},
		{"quoted-no-split", `v="a b"; set -- "$v"; echo $#`, "1\n", 0},
		{"custom-ifs", `IFS=:; v=a::b; set -- $v; echo "$#:[$1][$2][$3]"`, "3:[a][][b]\n", 0},
		{"ifs-join", `IFS=:; v="x:y"; set -- $v; echo "$1-$2"`, "x-y\n", 0},
		{"empty-var-vanishes", `v=; set -- a $v b; echo $#`, "2\n", 0},
	})
}

func TestArithmetic(t *testing.T) {
	runTable(t, []shTest{
		{"basic", `echo $((2+3*4))`, "14\n", 0},
		{"parens", `echo $(( (2+3)*4 ))`, "20\n", 0},
		{"vars", `x=7; echo $((x*2)) $(($x+1))`, "14 8\n", 0},
		{"compare", `echo $((3<5)) $((3>5))`, "1 0\n", 0},
		{"logical", `echo $((1&&0)) $((1||0))`, "0 1\n", 0},
		{"assign", `echo $((x=5)) $x`, "5 5\n", 0},
		{"op-assign", `x=10; echo $((x+=5))`, "15\n", 0},
		{"ternary", `echo $((1?2:3)) $((0?2:3))`, "2 3\n", 0},
		{"hex-octal", `echo $((0x10)) $((010))`, "16 8\n", 0},
		{"increment", `i=0; i=$((i+1)); i=$((i+1)); echo $i`, "2\n", 0},
		{"prefix-inc", `i=5; echo $((++i)) $i`, "6 6\n", 0},
		{"negative", `echo $((-3 + 1))`, "-2\n", 0},
		{"shifts", `echo $((1<<4)) $((256>>4))`, "16 16\n", 0},
	})
}

func TestControlFlow(t *testing.T) {
	runTable(t, []shTest{
		{"if-else", `if false; then echo t; else echo f; fi`, "f\n", 0},
		{"elif", `if false; then echo a; elif true; then echo b; fi`, "b\n", 0},
		{"if-status", `if false; then echo t; fi; echo $?`, "0\n", 0},
		{"while", `i=0; while [ $i -lt 3 ]; do echo $i; i=$((i+1)); done`, "0\n1\n2\n", 0},
		{"until", `i=0; until [ $i -ge 2 ]; do echo $i; i=$((i+1)); done`, "0\n1\n", 0},
		{"for-words", `for x in 1 2 3; do echo "n$x"; done`, "n1\nn2\nn3\n", 0},
		{"for-params", `set -- p q; for x; do echo $x; done`, "p\nq\n", 0},
		{"break", `for i in 1 2 3; do if [ $i = 2 ]; then break; fi; echo $i; done`, "1\n", 0},
		{"continue", `for i in 1 2 3; do if [ $i = 2 ]; then continue; fi; echo $i; done`, "1\n3\n", 0},
		{"break-2", `for i in 1 2; do for j in a b; do break 2; done; echo $i; done; echo end`, "end\n", 0},
		{"case", `case hello in h*) echo H;; *) echo other;; esac`, "H\n", 0},
		{"case-alt", `case b in a|b) echo ab;; esac`, "ab\n", 0},
		{"case-nomatch", `case z in a) echo a;; esac; echo $?`, "0\n", 0},
		{"case-var-pattern", `p="h*"; case hat in $p) echo yes;; esac`, "yes\n", 0},
		{"case-quoted-literal", `case "h*" in "h*") echo lit;; esac`, "lit\n", 0},
		{"andor", `true && echo a || echo b`, "a\n", 0},
		{"andor2", `false && echo a || echo b`, "b\n", 0},
		{"group", `{ echo a; echo b; } | wc -l`, "       2\n", 0},
		{"subshell-vars", `x=1; (x=2; echo $x); echo $x`, "2\n1\n", 0},
		{"negate-pipeline", `! echo hi | grep -q hi; echo $?`, "1\n", 0},
	})
}

func TestFunctions(t *testing.T) {
	runTable(t, []shTest{
		{"basic", `f() { echo "hi $1"; }; f world`, "hi world\n", 0},
		{"ksh-style", `function g { echo "g:$1"; }; g x`, "g:x\n", 0},
		{"return", `f() { return 3; }; f; echo $?`, "3\n", 0},
		{"return-early", `f() { echo a; return; echo b; }; f`, "a\n", 0},
		{"local", `x=out; f() { local x=in; echo $x; }; f; echo $x`, "in\nout\n", 0},
		{"local-restores-unset", `f() { local z=v; }; f; echo "[$z]"`, "[]\n", 0},
		{"params-restored", `set -- a b; f() { echo $#; }; f 1 2 3; echo $#`, "3\n2\n", 0},
		{"recursive", `fact() { if [ $1 -le 1 ]; then echo 1; else echo $(( $1 * $(fact $(($1-1))) )); fi; }; fact 5`, "120\n", 0},
	})
}

func TestCommandSubst(t *testing.T) {
	runTable(t, []shTest{
		{"basic", `echo $(echo inner)`, "inner\n", 0},
		{"backtick", "echo `echo bt`", "bt\n", 0},
		{"nested", `echo $(echo a $(echo b))`, "a b\n", 0},
		{"strip-newlines", `x=$(printf "a\n\n"); echo "[$x]"`, "[a]\n", 0},
		{"subst-status", `x=$(false); echo $?`, "1\n", 0},
		{"no-leak", `x=1; y=$(x=2; echo $x); echo "$x$y"`, "12\n", 0},
		{"split", `set -- $(echo a b c); echo $#`, "3\n", 0},
		{"quoted-no-split", `set -- "$(echo a b)"; echo $#`, "1\n", 0},
	})
}

func TestHeredoc(t *testing.T) {
	runTable(t, []shTest{
		{"basic", "cat <<EOF\nline1\nline2\nEOF", "line1\nline2\n", 0},
		{"expand", "x=5\ncat <<EOF\nvalue: $x\nEOF", "value: 5\n", 0},
		{"quoted-delim", "cat <<'EOF'\nno $expand here\nEOF", "no $expand here\n", 0},
		{"strip-tabs", "cat <<-EOF\n\tindented\nEOF", "indented\n", 0},
		{"two-on-line", "cat <<A; cat <<B\naaa\nA\nbbb\nB", "aaa\nbbb\n", 0},
	})
}

func TestRedirection(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "out.txt")
	runTable(t, []shTest{
		{"write-read", `echo data > ` + f + `; cat < ` + f, "data\n", 0},
		{"append", `echo 1 > ` + f + `; echo 2 >> ` + f + `; cat ` + f, "1\n2\n", 0},
		{"stderr", `{ echo o; echo e >&2; } 2>/dev/null`, "o\n", 0},
		{"dup", `{ echo e >&2; } 2>&1 | cat`, "e\n", 0},
		{"in-command", `echo hidden > /dev/null; echo shown`, "shown\n", 0},
		{"compound-redir", `for i in 1 2; do echo $i; done > ` + f + `; wc -l < ` + f, "       2\n", 0},
		{"exec-redir", `exec > ` + f + `; echo persisted; pwd > /dev/null`, "", 0},
	})
	b, _ := os.ReadFile(f)
	if string(b) != "persisted\n" {
		t.Errorf("exec redirection: got %q", string(b))
	}
}

func TestGlobbing(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"a.txt", "b.txt", "c.md", ".hidden"} {
		os.WriteFile(filepath.Join(dir, n), nil, 0644)
	}
	old, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(old)
	runTable(t, []shTest{
		{"star", `echo *.txt`, "a.txt b.txt\n", 0},
		{"question", `echo ?.md`, "c.md\n", 0},
		{"class", `echo [ab].txt`, "a.txt b.txt\n", 0},
		{"neg-class", `echo [!a].txt`, "b.txt\n", 0},
		{"no-match-literal", `echo *.zzz`, "*.zzz\n", 0},
		{"quoted-no-glob", `echo "*.txt"`, "*.txt\n", 0},
		{"hidden-needs-dot", `echo .h*`, ".hidden\n", 0},
		{"hidden-excluded", `echo *`, "a.txt b.txt c.md\n", 0},
		{"noglob", `set -f; echo *.txt`, "*.txt\n", 0},
		{"var-globs", `p="*.md"; echo $p`, "c.md\n", 0},
	})
}

func TestTestBuiltin(t *testing.T) {
	runTable(t, []shTest{
		{"str-eq", `[ abc = abc ]; echo $?`, "0\n", 0},
		{"str-ne", `[ abc != abc ]; echo $?`, "1\n", 0},
		{"num", `[ 10 -gt 9 ]; echo $?`, "0\n", 0},
		{"z-n", `[ -z "" ] && [ -n x ]; echo $?`, "0\n", 0},
		{"and-or", `[ 1 = 1 -a 2 = 3 ]; echo $?`, "1\n", 0},
		{"not", `[ ! -z x ]; echo $?`, "0\n", 0},
		{"single-arg", `[ x ]; echo $?; [ "" ]; echo $?`, "0\n1\n", 0},
		{"file-d", `[ -d / ]; echo $?`, "0\n", 0},
		{"file-e", `[ -e /nonexistent-xyz ]; echo $?`, "1\n", 0},
	})
}

func TestBuiltinsText(t *testing.T) {
	runTable(t, []shTest{
		{"pipeline", `seq 3 | wc -l`, "       3\n", 0},
		{"grep", `printf "aa\nbb\nab\n" | grep a`, "aa\nab\n", 0},
		{"grep-v", `printf "aa\nbb\n" | grep -v a`, "bb\n", 0},
		{"grep-i", `printf "Hello\n" | grep -i hello`, "Hello\n", 0},
		{"grep-c", `printf "a\nb\na\n" | grep -c a`, "2\n", 0},
		{"grep-q", `echo hit | grep -q hit; echo $?`, "0\n", 0},
		{"grep-status", `echo x | grep -q nothere; echo $?`, "1\n", 0},
		{"head", `seq 10 | head -n 2`, "1\n2\n", 0},
		{"tail", `seq 10 | tail -n 2`, "9\n10\n", 0},
		{"sort", `printf "b\na\nc\n" | sort`, "a\nb\nc\n", 0},
		{"sort-rn", `printf "2\n10\n1\n" | sort -rn`, "10\n2\n1\n", 0},
		{"uniq-c", `printf "a\na\nb\n" | uniq -c`, "      2 a\n      1 b\n", 0},
		{"tr", `echo abc | tr a-c x-z`, "xyz\n", 0},
		{"tr-d", `echo a1b2 | tr -d 0-9`, "ab\n", 0},
		{"cut-f", `printf "a:b:c\n" | cut -d : -f 1,3`, "a:c\n", 0},
		{"cut-c", `echo abcdef | cut -c 2-4`, "bcd\n", 0},
		{"basename", `basename /a/b/c.txt .txt`, "c\n", 0},
		{"dirname", `dirname /a/b/c`, "/a/b\n", 0},
		{"seq-step", `seq 0 2 6 | tr '\n' ' '`, "0 2 4 6 ", 0},
		{"printf-reuse", `printf "%s-" a b c`, "a-b-c-", 0},
		{"pipe-read", `echo val | read x; echo $x`, "val\n", 0},
	})
}

func TestRead(t *testing.T) {
	out, status := runIn(t, `read a b; echo "a=$a b=$b"`, "one two three\n")
	if out != "a=one b=two three\n" || status != 0 {
		t.Errorf("read: got %q status %d", out, status)
	}
	out, _ = runIn(t, `while read line; do echo "L:$line"; done`, "x\ny\n")
	if out != "L:x\nL:y\n" {
		t.Errorf("read loop: got %q", out)
	}
	_, status = runIn(t, `read x`, "")
	if status != 1 {
		t.Errorf("read at EOF: status %d, want 1", status)
	}
}

func TestMisc(t *testing.T) {
	runTable(t, []shTest{
		{"eval", `eval 'echo from-eval'`, "from-eval\n", 0},
		{"eval-vars", `cmd="echo x"; eval "$cmd"`, "x\n", 0},
		{"export-env", `export FOO=bar; env | grep '^FOO='`, "FOO=bar\n", 0},
		{"type", `type echo`, "echo is a shell builtin\n", 0},
		{"errexit", `set -e; false; echo unreached`, "", 1},
		{"errexit-cond", `set -e; if false; then :; fi; echo ok`, "ok\n", 0},
		{"errexit-andor", `set -e; false || true; echo ok`, "ok\n", 0},
		{"xtrace", `set -x; echo hi`, "+ echo hi\nhi\n", 0},
		{"exit-trap", `trap 'echo trapped' EXIT; echo main`, "main\ntrapped\n", 0},
		{"exec-blocked", `exec ls 2>&1; echo $?`,
			"exec: ls: external command execution is disabled in this shell\n127\n", 0},
		{"tilde", `HOME=/myhome; echo ~/x`, "/myhome/x\n", 0},
		{"assign-only-subst-status", `x=$(exit 5); echo $?`, "5\n", 0},
		{"getopts", `set -- -a -b arg pos; while getopts ab: o; do echo "$o:$OPTARG"; done; echo "ind=$OPTIND"`,
			"a:\nb:arg\nind=4\n", 0},
	})
}

func TestSourceAndScripts(t *testing.T) {
	dir := t.TempDir()
	lib := filepath.Join(dir, "lib.sh")
	os.WriteFile(lib, []byte("greet() { echo \"hello $1\"; }\nLIB_VAR=loaded\n"), 0644)
	runTable(t, []shTest{
		{"source", `. ` + lib + `; greet world; echo $LIB_VAR`, "hello world\nloaded\n", 0},
	})
}

func TestRealisticScript(t *testing.T) {
	dir := t.TempDir()
	script := `
# a small realistic script
count_words() {
    local total=0
    for f in "$@"; do
        n=$(wc -w < "$f")
        total=$((total + n))
    done
    echo $total
}

cd ` + dir + `
mkdir -p work
echo "one two three" > work/a.txt
echo "four five" > work/b.txt

total=$(count_words work/a.txt work/b.txt)
if [ "$total" -eq 5 ]; then
    echo "PASS: $total words"
else
    echo "FAIL: $total"
fi

case "$total" in
    [0-9]) echo "single digit" ;;
    *)     echo "multi digit" ;;
esac

i=1
sum=0
while [ $i -le 10 ]; do
    sum=$((sum + i))
    i=$((i + 1))
done
echo "sum=$sum"
`
	old, _ := os.Getwd()
	defer os.Chdir(old)
	out, status := run(t, script)
	want := "PASS: 5 words\nsingle digit\nsum=55\n"
	if out != want || status != 0 {
		t.Errorf("script: got %q status %d, want %q status 0", out, status, want)
	}
}
