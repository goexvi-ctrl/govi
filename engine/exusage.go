package engine

import (
	"fmt"
	"strings"
)

// exUsageEntry is an entry of nvi's ex command table (ex/ex_cmd.c cmds[]):
// the name, whether a capitalized name runs the command in a new screen
// (E_NEWSCREEN), and the usage and help texts :exusage shows. govi is the
// name in govi's exCmds when it differs (nvi's "s" is govi's "substitute").
// gopls marks a command there is only while the gopls option is on.
type exUsageEntry struct {
	name      string
	newScreen bool
	usage     string
	help      string
	govi      string
	gopls     bool
}

// viKeyUsage is an entry of nvi's vi command table (vi/v_cmd.c vikeys[]).
type viKeyUsage struct {
	usage string
	help  string
}

// tildeMotionUsage is nvi's tmotion (vi/vi.c), the ~ command when the
// tildeop option is set.
var tildeMotionUsage = viKeyUsage{
	usage: "[count]~[count]motion",
	help:  " ~ change case to motion",
}

// goplsKeyUsage is govi's g, a command while the gopls option is on.
var goplsKeyUsage = viKeyUsage{
	usage: "gc | gd | gi | gn | gp | gr",
	help:  " g go to callers, definition, implementations, next, previous, references",
}

// viKeyEntry is the entry of a key (below len(viKeyTable)) as the options
// have it.
func (e *Engine) viKeyEntry(key rune) viKeyUsage {
	switch {
	case key == '~' && e.scr.opts.Bool("tildeop"):
		return tildeMotionUsage
	case key == 'g' && e.scr.opts.Bool("gopls"):
		return goplsKeyUsage
	}
	return viKeyTable[key]
}

// usageError reports a command-usage error for c, matching nvi's behavior when an
// argument count is wrong (e.g. a glob that expanded to more than one file name).
func (c *exCmd) usageError() error {
	name := ""
	if c.def != nil {
		name = c.def.full
	}
	if u, ok := nviUsage[name]; ok {
		return fmt.Errorf("Usage: %s", u)
	}
	if c.def != nil && c.def.usage != "" {
		return fmt.Errorf("Usage: %s", c.def.usage)
	}
	return fmt.Errorf("Usage: %s", name)
}

// exUsageFor returns the table entry for govi's command full (the first one:
// nvi has two "visual" entries, ex's and vi's).
func exUsageFor(full string) *exUsageEntry {
	for i := range exUsageTable {
		u := &exUsageTable[i]
		if u.name == full || u.govi == full {
			return u
		}
	}
	return nil
}

func init() {
	for i := range exCmds {
		if u := exUsageFor(exCmds[i].full); u != nil {
			exCmds[i].summary = u.help
			exCmds[i].usage = u.usage
		}
	}
}

func (e *Engine) exHelp(*exCmd) error {
	e.showOutput([]string{
		`To see the list of vi commands, enter ":viusage<CR>"`,
		`To see the list of ex commands, enter ":exusage<CR>"`,
		`For an ex command usage statement enter ":exusage [cmd]<CR>"`,
		`For a vi key usage statement enter ":viusage [key]<CR>"`,
		`To exit, enter ":q!"`,
	})
	return nil
}

// exExusage is nvi's ex_usage (ex/ex_usage.c), :exu[sage] [command]. With no
// argument it lists every command with its help text, the names right-aligned
// (nvi's ^D shown as "^D", a command that can run in a new screen as
// "[Ee]dit"). With one, the first command in the table whose name starts
// with it is described; a capital first letter asks for the new-screen form.
// Either way the result is output, not an error, even for an unknown command.
func (e *Engine) exExusage(c *exCmd) error {
	arg := trimExBlanks(c.arg) // the syntax has no "!": ":exu!" asks about :! (D486)
	gopls := e.scr.opts.Bool("gopls")
	if arg == "" {
		lines := make([]string, 0, len(exUsageTable))
		for _, u := range exUsageTable {
			if u.gopls && !gopls {
				continue
			}
			name := u.name
			switch {
			case name == "\x04":
				name = "^D"
			case u.newScreen:
				name = "[" + strings.ToUpper(name[:1]) + name[:1] + "]" + name[1:]
			}
			lines = append(lines, fmt.Sprintf("%*s: %s", maxCmdNameLen, name, u.help))
		}
		e.showOutput(lines)
		return nil
	}
	words := e.exWords(arg)
	if len(words) != 1 || words[0] == "" {
		return c.usageError()
	}
	arg = words[0]
	name := arg
	newScreen := name[0] >= 'A' && name[0] <= 'Z'
	if newScreen {
		name = strings.ToLower(name[:1]) + name[1:]
	}
	var found *exUsageEntry
	for i := range exUsageTable {
		if u := &exUsageTable[i]; strings.HasPrefix(u.name, name) && (gopls || !u.gopls) {
			found = u
			break
		}
	}
	if found == nil || newScreen && !found.newScreen {
		e.showOutput([]string{"The " + arg + " command is unknown"})
		return nil
	}
	lines := []string{"Command: " + found.help, "  Usage: " + found.usage}
	// "The "visual" command has two modes, one from ex, one from the vi
	// colon line. Don't ask." (ex_usage.c): both are shown.
	if found.name == "visual" {
		for i := range exUsageTable {
			if u := &exUsageTable[i]; u.name == "visual" && u != found {
				lines = append(lines, "Command: "+u.help, "  Usage: "+u.usage)
			}
		}
	}
	e.showOutput(lines)
	return nil
}

// maxCmdNameLen is the width of the name column of :exusage (nvi ex.h
// MAXCMDNAMELEN).
const maxCmdNameLen = 12

// exViusage is nvi's ex_viusage (ex/ex_usage.c), :viu[sage] [key]. With no
// argument it lists the help text of every vi command, in key order. With a
// key (one character) it shows the key's help and usage, or says the key has
// no current meaning: so does [ or ], whose commands are [[ and ]].
func (e *Engine) exViusage(c *exCmd) error {
	arg := trimExBlanks(c.arg)
	if arg == "" {
		var lines []string
		for key := range viKeyTable {
			if h := e.viKeyEntry(rune(key)).help; h != "" {
				lines = append(lines, h)
			}
		}
		e.showOutput(lines)
		return nil
	}
	if len(arg) != 1 {
		return c.usageError()
	}
	key := int(arg[0])
	var u viKeyUsage
	if key < len(viKeyTable) && key != '[' && key != ']' {
		u = e.viKeyEntry(rune(key))
	}
	if u.usage == "" {
		e.showOutput([]string{"The " + keyDisplay(rune(key)) + " key has no current meaning"})
		return nil
	}
	sep := " "
	if u.help[0] == ' ' || u.help[0] == '\t' {
		sep = ""
	}
	e.showOutput([]string{"  Key:" + sep + u.help, "Usage: " + u.usage})
	return nil
}
