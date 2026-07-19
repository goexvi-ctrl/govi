package shell

import (
	"errors"
	"fmt"
	"strconv"
)

// ErrIncomplete indicates the input ended in the middle of a construct;
// interactive mode uses it to prompt for continuation lines.
var ErrIncomplete = errors.New("incomplete input")

type parser struct {
	l   *lexer
	tok token
	hd  *heredoc // heredoc attached to current token, if it is a heredoc delimiter
}

func newParser(src string) *parser {
	p := &parser{l: newLexer(src)}
	p.next()
	return p
}

func parseScript(src string) (*List, error) {
	return newParser(src).parseProgram()
}

func (p *parser) next() {
	p.l.lastHd = nil
	p.tok = p.l.next()
	p.hd = p.l.lastHd
}

func (p *parser) isWord(s string) bool { return p.tok.kind == tWord && p.tok.val == s }
func (p *parser) isOp(s string) bool   { return p.tok.kind == tOp && p.tok.val == s }

func (p *parser) skipNewlines() {
	for p.tok.kind == tNewline {
		p.next()
	}
}

func (p *parser) syntaxErr(format string, args ...interface{}) error {
	if p.tok.kind == tEOF || p.l.incomplete {
		return ErrIncomplete
	}
	return fmt.Errorf("line %d: syntax error: %s", p.l.line(), fmt.Sprintf(format, args...))
}

func (p *parser) errUnexpected() error {
	if p.tok.kind == tEOF || p.l.incomplete {
		return ErrIncomplete
	}
	v := p.tok.val
	if p.tok.kind == tNewline {
		v = "newline"
	}
	return fmt.Errorf("line %d: syntax error near %q", p.l.line(), v)
}

func (p *parser) expectWord(w string) error {
	if !p.isWord(w) {
		return p.syntaxErr("expected %q, got %q", w, p.tok.val)
	}
	p.next()
	return nil
}

func (p *parser) parseProgram() (*List, error) {
	list, err := p.parseList(nil)
	if err != nil {
		return nil, err
	}
	if p.tok.kind != tEOF {
		return nil, p.errUnexpected()
	}
	if p.l.incomplete {
		return nil, ErrIncomplete
	}
	return list, nil
}

var redirOps = map[string]bool{
	"<": true, ">": true, ">>": true, ">|": true,
	"<&": true, ">&": true, "<>": true, "<<": true, "<<-": true,
}

var reservedEnd = map[string]bool{
	"}": true, "then": true, "else": true, "elif": true, "fi": true,
	"do": true, "done": true, "esac": true,
}

// parseList parses commands until EOF, an unmatched ) or ;;, or a word in stops
// at command position.
func (p *parser) parseList(stops map[string]bool) (*List, error) {
	list := &List{}
	p.skipNewlines()
	for {
		if p.tok.kind == tEOF {
			break
		}
		if p.tok.kind == tOp && (p.tok.val == ")" || p.tok.val == ";;") {
			break
		}
		if p.tok.kind == tWord && stops != nil && stops[p.tok.val] {
			break
		}
		ao, err := p.parseAndOr()
		if err != nil {
			return nil, err
		}
		if p.isOp("&") {
			ao.Bg = true
			p.next()
		} else if p.isOp(";") {
			p.next()
		}
		list.AndOrs = append(list.AndOrs, ao)
		p.skipNewlines()
	}
	return list, nil
}

func (p *parser) parseAndOr() (*AndOr, error) {
	ao := &AndOr{}
	for {
		pl, err := p.parsePipeline()
		if err != nil {
			return nil, err
		}
		ao.Pipes = append(ao.Pipes, pl)
		if p.isOp("&&") || p.isOp("||") {
			ao.Ops = append(ao.Ops, p.tok.val)
			p.next()
			p.skipNewlines()
			continue
		}
		break
	}
	return ao, nil
}

func (p *parser) parsePipeline() (*Pipeline, error) {
	pl := &Pipeline{}
	for p.isWord("!") {
		pl.Negate = !pl.Negate
		p.next()
	}
	for {
		cmd, err := p.parseCommand()
		if err != nil {
			return nil, err
		}
		pl.Cmds = append(pl.Cmds, cmd)
		if p.isOp("|") {
			p.next()
			p.skipNewlines()
			continue
		}
		break
	}
	return pl, nil
}

func (p *parser) parseCommand() (Command, error) {
	if p.tok.kind == tWord {
		switch p.tok.val {
		case "if":
			return p.parseIf()
		case "while":
			return p.parseWhile(false)
		case "until":
			return p.parseWhile(true)
		case "for":
			return p.parseFor()
		case "case":
			return p.parseCase()
		case "{":
			return p.parseGroup()
		case "function":
			return p.parseKshFunction()
		}
		if reservedEnd[p.tok.val] {
			return nil, p.syntaxErr("unexpected %q", p.tok.val)
		}
	}
	if p.isOp("(") {
		return p.parseSubshell()
	}
	return p.parseSimple()
}

func isRedirStart(t token) bool {
	return t.kind == tIONum || (t.kind == tOp && redirOps[t.val])
}

func (p *parser) parseSimple() (Command, error) {
	cmd := &SimpleCmd{}
	seenWord := false
	for {
		if isRedirStart(p.tok) {
			r, err := p.parseRedir()
			if err != nil {
				return nil, err
			}
			cmd.Redirs = append(cmd.Redirs, r)
			continue
		}
		if p.tok.kind != tWord {
			break
		}
		w := p.tok.val
		if !seenWord {
			if name, val, ok := splitAssign(w); ok {
				cmd.Assigns = append(cmd.Assigns, Assign{name, &Word{val}})
				p.next()
				continue
			}
		}
		p.next()
		// function definition: NAME ( ) command
		if !seenWord && len(cmd.Assigns) == 0 && len(cmd.Redirs) == 0 &&
			validName(w) && p.isOp("(") {
			p.next()
			if !p.isOp(")") {
				return nil, p.syntaxErr("expected ')' in function definition")
			}
			p.next()
			p.skipNewlines()
			body, err := p.parseCommand()
			if err != nil {
				return nil, err
			}
			return &FuncDef{Name: w, Body: body}, nil
		}
		cmd.Words = append(cmd.Words, &Word{w})
		seenWord = true
	}
	if len(cmd.Words) == 0 && len(cmd.Assigns) == 0 && len(cmd.Redirs) == 0 {
		return nil, p.errUnexpected()
	}
	return cmd, nil
}

func (p *parser) parseRedir() (*Redir, error) {
	fd := -1
	if p.tok.kind == tIONum {
		fd, _ = strconv.Atoi(p.tok.val)
		p.next()
	}
	if p.tok.kind != tOp || !redirOps[p.tok.val] {
		return nil, p.errUnexpected()
	}
	op := p.tok.val
	p.next()
	if op == "<<" || op == "<<-" {
		if p.tok.kind != tWord {
			return nil, p.syntaxErr("expected heredoc delimiter")
		}
		hd := p.hd
		p.next()
		return &Redir{FD: fd, Op: op, Here: hd}, nil
	}
	if p.tok.kind != tWord && p.tok.kind != tIONum {
		return nil, p.syntaxErr("expected redirection target")
	}
	target := p.tok.val
	if p.tok.kind == tWord {
		p.next()
	} else {
		// tIONum: digits followed by another redirection (e.g. >&2</dev/null);
		// consume the digits as the target and let the next redir parse.
		p.next()
	}
	return &Redir{FD: fd, Op: op, Target: &Word{target}}, nil
}

func (p *parser) parseTrailingRedirs() ([]*Redir, error) {
	var rs []*Redir
	for isRedirStart(p.tok) {
		r, err := p.parseRedir()
		if err != nil {
			return nil, err
		}
		rs = append(rs, r)
	}
	return rs, nil
}

var stopsThen = map[string]bool{"then": true}
var stopsFi = map[string]bool{"fi": true, "else": true, "elif": true}
var stopsDo = map[string]bool{"do": true}
var stopsDone = map[string]bool{"done": true}
var stopsEsac = map[string]bool{"esac": true}
var stopsBrace = map[string]bool{"}": true}

func (p *parser) parseIf() (Command, error) {
	p.next() // if
	cmd := &IfCmd{}
	for {
		cond, err := p.parseList(stopsThen)
		if err != nil {
			return nil, err
		}
		if err := p.expectWord("then"); err != nil {
			return nil, err
		}
		body, err := p.parseList(stopsFi)
		if err != nil {
			return nil, err
		}
		cmd.Clauses = append(cmd.Clauses, IfClause{cond, body})
		if p.isWord("elif") {
			p.next()
			continue
		}
		break
	}
	if p.isWord("else") {
		p.next()
		els, err := p.parseList(map[string]bool{"fi": true})
		if err != nil {
			return nil, err
		}
		cmd.Else = els
	}
	if err := p.expectWord("fi"); err != nil {
		return nil, err
	}
	rs, err := p.parseTrailingRedirs()
	if err != nil {
		return nil, err
	}
	cmd.Redirs = rs
	return cmd, nil
}

func (p *parser) parseWhile(until bool) (Command, error) {
	p.next() // while/until
	cond, err := p.parseList(stopsDo)
	if err != nil {
		return nil, err
	}
	if err := p.expectWord("do"); err != nil {
		return nil, err
	}
	body, err := p.parseList(stopsDone)
	if err != nil {
		return nil, err
	}
	if err := p.expectWord("done"); err != nil {
		return nil, err
	}
	rs, err := p.parseTrailingRedirs()
	if err != nil {
		return nil, err
	}
	return &WhileCmd{Until: until, Cond: cond, Body: body, Redirs: rs}, nil
}

func (p *parser) parseFor() (Command, error) {
	p.next() // for
	if p.tok.kind != tWord || !validName(p.tok.val) {
		return nil, p.syntaxErr("expected variable name after 'for'")
	}
	cmd := &ForCmd{Name: p.tok.val}
	p.next()
	// optional separators before in/do
	for p.tok.kind == tNewline || p.isOp(";") {
		p.next()
	}
	if p.isWord("in") {
		cmd.HasIn = true
		p.next()
		for p.tok.kind == tWord {
			cmd.Words = append(cmd.Words, &Word{p.tok.val})
			p.next()
		}
		if p.isOp(";") {
			p.next()
		} else if p.tok.kind == tNewline {
			p.next()
		} else if !p.isWord("do") {
			return nil, p.errUnexpected()
		}
		p.skipNewlines()
	}
	if err := p.expectWord("do"); err != nil {
		return nil, err
	}
	body, err := p.parseList(stopsDone)
	if err != nil {
		return nil, err
	}
	if err := p.expectWord("done"); err != nil {
		return nil, err
	}
	rs, err := p.parseTrailingRedirs()
	if err != nil {
		return nil, err
	}
	cmd.Body = body
	cmd.Redirs = rs
	return cmd, nil
}

func (p *parser) parseCase() (Command, error) {
	p.next() // case
	if p.tok.kind != tWord {
		return nil, p.syntaxErr("expected word after 'case'")
	}
	cmd := &CaseCmd{Word: &Word{p.tok.val}}
	p.next()
	p.skipNewlines()
	if err := p.expectWord("in"); err != nil {
		return nil, err
	}
	p.skipNewlines()
	for !p.isWord("esac") {
		if p.tok.kind == tEOF {
			return nil, ErrIncomplete
		}
		if p.isOp("(") {
			p.next()
		}
		item := &CaseItem{}
		for {
			if p.tok.kind != tWord {
				return nil, p.syntaxErr("expected case pattern")
			}
			item.Pats = append(item.Pats, &Word{p.tok.val})
			p.next()
			if p.isOp("|") {
				p.next()
				continue
			}
			break
		}
		if !p.isOp(")") {
			return nil, p.syntaxErr("expected ')' after case pattern")
		}
		p.next()
		body, err := p.parseList(stopsEsac)
		if err != nil {
			return nil, err
		}
		item.Body = body
		cmd.Items = append(cmd.Items, item)
		if p.isOp(";;") {
			p.next()
			p.skipNewlines()
			continue
		}
		p.skipNewlines()
		if !p.isWord("esac") {
			return nil, p.syntaxErr("expected ';;' or 'esac'")
		}
	}
	p.next() // esac
	rs, err := p.parseTrailingRedirs()
	if err != nil {
		return nil, err
	}
	cmd.Redirs = rs
	return cmd, nil
}

func (p *parser) parseGroup() (Command, error) {
	p.next() // {
	body, err := p.parseList(stopsBrace)
	if err != nil {
		return nil, err
	}
	if err := p.expectWord("}"); err != nil {
		return nil, err
	}
	rs, err := p.parseTrailingRedirs()
	if err != nil {
		return nil, err
	}
	return &GroupCmd{Sub: false, Body: body, Redirs: rs}, nil
}

func (p *parser) parseSubshell() (Command, error) {
	p.next() // (
	body, err := p.parseList(nil)
	if err != nil {
		return nil, err
	}
	if !p.isOp(")") {
		return nil, p.errUnexpected()
	}
	p.next()
	rs, err := p.parseTrailingRedirs()
	if err != nil {
		return nil, err
	}
	return &GroupCmd{Sub: true, Body: body, Redirs: rs}, nil
}

// parseKshFunction handles ksh-style: function name { ...; }
func (p *parser) parseKshFunction() (Command, error) {
	p.next() // function
	if p.tok.kind != tWord || !validName(p.tok.val) {
		return nil, p.syntaxErr("expected function name")
	}
	name := p.tok.val
	p.next()
	if p.isOp("(") {
		p.next()
		if !p.isOp(")") {
			return nil, p.syntaxErr("expected ')' in function definition")
		}
		p.next()
	}
	p.skipNewlines()
	body, err := p.parseCommand()
	if err != nil {
		return nil, err
	}
	return &FuncDef{Name: name, Body: body}, nil
}

// splitAssign reports whether raw is a NAME=value assignment word.
func splitAssign(w string) (string, string, bool) {
	for i := 0; i < len(w); i++ {
		c := w[i]
		if c == '=' {
			if i == 0 {
				return "", "", false
			}
			return w[:i], w[i+1:], true
		}
		if !isNameChar(c, i) {
			return "", "", false
		}
	}
	return "", "", false
}

func isNameChar(c byte, pos int) bool {
	if c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
		return true
	}
	return pos > 0 && c >= '0' && c <= '9'
}

func validName(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isNameChar(s[i], i) {
			return false
		}
	}
	return true
}
