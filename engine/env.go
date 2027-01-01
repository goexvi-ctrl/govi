package engine

import "errors"

// getenv is os.Getenv in the editor's own environment (Options.LookupEnv).
func (e *Engine) getenv(name string) string {
	v, _ := e.lookupEnv(name)
	return v
}

// homeDir is $HOME of the editor's own environment, or else the directory of
// SetHomeDir or $HOME of the process.
func (e *Engine) homeDir() (string, error) {
	if !e.ownEnv {
		return userHomeDir()
	}
	if home := e.getenv("HOME"); home != "" {
		return home, nil
	}
	return "", errors.New("$HOME is not defined")
}
