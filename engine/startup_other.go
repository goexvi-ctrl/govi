//go:build !unix

package engine

import "os"

// LoadStartup interprets NEXINIT/EXINIT on non-Unix hosts. Startup files are
// not read.
func (e *Engine) LoadStartup() error {
	defer e.noteStartOpts() // what the startup files gave, for :gui
	// A set but empty variable counts, as in nvi (D399).
	if nexinit, ok := e.lookupEnv("NEXINIT"); ok {
		return e.runStartupScript("NEXINIT", nexinit)
	}
	if exinit, ok := e.lookupEnv("EXINIT"); ok {
		return e.runStartupScript("EXINIT", exinit)
	}
	return nil
}
