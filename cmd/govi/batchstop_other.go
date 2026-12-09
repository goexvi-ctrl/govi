//go:build !unix

package main

// batchStop does nothing where there is no job control: the script goes on.
var batchStop = func() {}
