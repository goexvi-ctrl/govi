//go:build !unix

package tcell

import "os"

func keepForeground(*os.File) func() { return func() {} }
