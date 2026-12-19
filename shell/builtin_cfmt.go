package shell

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/pborman/cfmt/comment"
)

func init() {
	reg("cfmt", "reformat the comment at the start of the input", biCfmt)
}

// biCfmt is github.com/pborman/cfmt built in, so the vi idiom "!}cfmt"
// reformats a block comment where no external program can run (the iPad).
// Like cfmt, it fills the comment lines at the start of standard input to
// --target columns (80) and copies everything from the first line that is
// not a comment through unchanged. The delimiter is --delim, or else
// whichever of "-- ", "//" and "#" the comment starts with, after any
// indentation. cfmt's --spell is left out: it runs aspell.
func biCfmt(s *Shell, sio *IO, args []string) int {
	type cfmtOpts struct {
		Delim  string `getopt:"--delim=STRING -d comment delimiter (defaults to autodetect)"`
		Target int    `getopt:"--target=N -n target line length of comments"`
	}
	opts := &cfmtOpts{Target: 80}
	rest, ok := parseFlags("cfmt", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) > 0 {
		return errf(sio, "cfmt", "unexpected argument %q (cfmt reads standard input)", rest[0])
	}
	var text, code bytes.Buffer
	if err := cfmtFormat(&text, &code, sio.in, opts.Target, opts.Delim); err != nil {
		return errf(sio, "cfmt", "%v", err)
	}
	if _, err := sio.out.Write(text.Bytes()); err != nil {
		return errf(sio, "cfmt", "%v", err)
	}
	if _, err := sio.out.Write(code.Bytes()); err != nil {
		return errf(sio, "cfmt", "%v", err)
	}
	return 0
}

// cfmtFormat is comment.Format2 made safe to run inside the editor. The
// formatter panics with an index out of range when the room left for the
// text is less than a character -- a tiny --target, or a comment indented
// so far that its tabs (8 columns each) use the target up -- which would
// take the editor down with it rather than just fail the command. It also
// builds the comment in a package variable that a panic leaves full, to be
// prepended to the next comment formatted; formatting one non-comment line
// with a wide target flushes it.
func cfmtFormat(text, code io.Writer, in io.Reader, target int, delim string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			comment.Format(io.Discard, strings.NewReader("x\n"), 1<<20, "//")
			err = fmt.Errorf("comment does not fit in %d columns", target)
		}
	}()
	return comment.Format2(text, code, in, target, delim)
}
