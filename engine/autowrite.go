package engine

// awReadonlyMsg is nvi's refusal to autowrite a readonly file (common/exf.c
// file_aw, "266|File readonly, modifications not auto-written"). It is an
// M_INFO message: not in inverse video, and dropped by a silent script.
const awReadonlyMsg = "File readonly, modifications not auto-written"

// autoWrite is nvi's file_aw (common/exf.c), the one autowrite routine every
// autowrite site uses: ^Z, :stop and :suspend (ex_stop.c), :!cmd with no
// address (ex_bang.c), and the file-switching commands through
// checkModified (file_m1: :next, :prev, :rewind, the tag commands, ^^).
// When the buffer is modified and autowrite is set, the file is written,
// except that a readonly session is never written: nvi follows System V
// there ("the principle of least surprise is violated if readonly is set and
// vi writes the file"). The refusal is an error the caller returns, so the
// command it guards does not run; a failed write is returned the same way.
// In GoVi.app the same rule applies: the engine is the only autowrite site.
func (e *Engine) autoWrite() error {
	if !e.scr.dirty() || !e.scr.opts.Bool("autowrite") {
		return nil
	}
	if e.scr.opts.Bool("readonly") {
		return e.infoFail(awReadonlyMsg)
	}
	return e.Save("")
}
