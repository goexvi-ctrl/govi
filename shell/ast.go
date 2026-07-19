package shell

// AST node types for the shell grammar.

// List is a sequence of and-or lists separated by ; & or newlines.
type List struct {
	AndOrs []*AndOr
}

// AndOr is a sequence of pipelines joined by && and ||.
type AndOr struct {
	Pipes []*Pipeline
	Ops   []string // between Pipes[i] and Pipes[i+1]: "&&" or "||"
	Bg    bool     // terminated by &
}

// Pipeline is one or more commands joined by |.
type Pipeline struct {
	Negate bool
	Cmds   []Command
}

// Command is one of *SimpleCmd, *IfCmd, *WhileCmd, *ForCmd, *CaseCmd,
// *GroupCmd, *FuncDef.
type Command interface{}

// Word is an unexpanded word; Raw preserves all quoting.
type Word struct {
	Raw string
}

// Assign is a variable assignment prefix (NAME=value).
type Assign struct {
	Name  string
	Value *Word
}

// Redir is a redirection.
type Redir struct {
	FD     int    // explicit fd, or -1 for default
	Op     string // < > >> >| >& <& <> << <<-
	Target *Word  // nil for heredocs
	Here   *heredoc
}

type SimpleCmd struct {
	Assigns []Assign
	Words   []*Word
	Redirs  []*Redir
}

type IfClause struct {
	Cond *List
	Body *List
}

type IfCmd struct {
	Clauses []IfClause // if/elif clauses in order
	Else    *List      // may be nil
	Redirs  []*Redir
}

type WhileCmd struct {
	Until  bool
	Cond   *List
	Body   *List
	Redirs []*Redir
}

type ForCmd struct {
	Name   string
	HasIn  bool // false: iterate over "$@"
	Words  []*Word
	Body   *List
	Redirs []*Redir
}

type CaseItem struct {
	Pats []*Word
	Body *List
}

type CaseCmd struct {
	Word   *Word
	Items  []*CaseItem
	Redirs []*Redir
}

type GroupCmd struct {
	Sub    bool // true: ( ... ) subshell, false: { ... }
	Body   *List
	Redirs []*Redir
}

type FuncDef struct {
	Name string
	Body Command
}
