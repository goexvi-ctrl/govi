package shell

import "govi/shell/textfmt"

func init() {
	reg("fmt", "fill paragraphs of text", biFmt)
}

// biFmt is fmt(1), so the vi idiom "!}fmt" works where no external program
// can run (the iPad). It gives the output of the macOS fmt; the differences
// are listed in package textfmt.
func biFmt(s *Shell, sio *IO, args []string) int {
	return textfmt.Run(args, sio.in, sio.out, sio.err)
}
