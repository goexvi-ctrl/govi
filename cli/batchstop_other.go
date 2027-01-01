//go:build !unix

package cli

// batchStop does nothing where there is no job control: the script goes on.
var batchStop = func() {}
