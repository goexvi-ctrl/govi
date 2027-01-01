// Command govi is the terminal entry point for the govi editor: it wires the
// embeddable engine to the tcell terminal frontend. The engine carries no
// terminal dependency; this command is just one host for it. All of it is in
// package cli, so that another program can have the command inside it.
//
// Invoked as ex, nex, or goex, the session starts in ex mode instead of vi
// mode, following nvi's program-name convention; -e and -v choose the mode
// too, the last one given winning. view/nview/goview start with the readonly
// option set. In ex mode, -s (or a redirected stdin) selects nvi's silent
// batch mode: the ex commands on stdin run headlessly. Redirected stdin is
// also a script (G_SCRIPTED); -s on a terminal is silent only.
//
// With -g (or -G, which also waits for the files to be closed), govi instead
// opens the named files in the GoVi.app macOS GUI (see cli/launch_darwin.go) and
// does not start the terminal editor.
package main

import (
	"os"

	"govi/cli"
)

func main() { os.Exit(cli.Main()) }
