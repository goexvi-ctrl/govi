//go:build !unix

package engine

import (
	"io"
	"os"
)

// There are no FIFOs in the file system here.

func (e *Engine) openFIFO(path string, flag int) (io.WriteCloser, error) {
	return os.OpenFile(path, flag, 0)
}

func (e *Engine) readFIFO(path string) ([]byte, error) { return os.ReadFile(path) }
