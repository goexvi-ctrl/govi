package engine

import (
	"os"
	"runtime/debug"
)

// TuneGC sets the garbage collector up for an editor. A program that runs the
// engine calls it once, when it starts.
//
// Garbage may take half as much memory as what is in use, where Go lets it
// take as much again. A buffer's text, its undo log and its registers lie
// where the collector need not look (buffer.Image), so the collections this
// adds are short: large commands take about 5% longer, and use a fifth less
// memory. An explicit GOGC in the environment stands.
func TuneGC() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(50)
	}
}
