package engine

import "strings"

// pathSearch is nvi's file_spath (common/exf.c), run on the name of every file
// about to be edited: a relative name that is not found in the current
// directory is looked for in the directories of the path option, and the first
// one that has it gives the file its name, "dir/name". A name that starts with
// "/", "./" or "../" says where the file is and is not searched for. A name
// found nowhere is returned as it is, for a new file.
//
// nvi passes over a directory with a one-letter name (its test is off by one);
// govi looks there too (D241).
func (e *Engine) pathSearch(s *screen, name string) string {
	dirs := s.opts.Str("path")
	if dirs == "" || name == "" ||
		strings.HasPrefix(name, "/") || strings.HasPrefix(name, "./") || strings.HasPrefix(name, "../") {
		return name
	}
	if e.fileExists(name) {
		return name
	}
	for dir := range strings.SplitSeq(dirs, ":") {
		if dir == "" {
			continue // the current directory, already tried
		}
		if found := dir + "/" + name; e.fileExists(found) {
			return found
		}
	}
	return name
}
