package engine

// Event is an input delivered to the engine via Engine.Input. It models nvi's
// EVENT (key.h) but as a Go sum type. Hosts construct concrete events from
// their own input source (terminal keys, GUI key events, IPC) so the engine
// never reads a device directly.
type Event interface{ isEvent() }

// Mod is a set of modifier keys held during a KeyEvent. Plain typed text
// arrives as a KeyEvent with Mods == 0 (or as a StringEvent for pasted runs).
type Mod uint8

const (
	ModCtrl Mod = 1 << iota
	ModAlt
	ModShift // typically only meaningful with SpecialKey events
)

// SpecialKey names a non-text key. KeyNone means the event carries a rune in
// KeyEvent.Rune instead.
type SpecialKey uint8

const (
	KeyNone SpecialKey = iota
	KeyEscape
	KeyEnter
	KeyTab
	KeyBackspace
	KeyDelete
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyInsert
	KeyFunc    // function key; FuncN carries the number
	KeyBacktab // Shift-Tab: no command, but it can be mapped
	KeyOther   // a key that nothing is known about; ignored
)

// KeyEvent is a single keypress. If Key != KeyNone it is a named key and Rune
// is ignored; otherwise Rune is the typed character. Mods carries modifiers,
// and FuncN is the function-key number when Key == KeyFunc.
type KeyEvent struct {
	Rune  rune
	Key   SpecialKey
	Mods  Mod
	FuncN int
}

func (KeyEvent) isEvent() {}

// StringEvent delivers a whole paste at once. In text input it goes in as
// literal text; elsewhere the engine treats it as if the runes were typed,
// but not mapped (paste.go).
type StringEvent struct {
	Text string
}

func (StringEvent) isEvent() {}

// PasteEvent brackets the KeyEvents of a paste that arrives key by key, the
// terminal's bracketed paste: one with Start set comes before them and one
// without after them. A host that may have lost the end of a paste sends the
// end again; a second one does nothing.
type PasteEvent struct {
	Start bool
}

func (PasteEvent) isEvent() {}

// ResizeEvent reports new viewport geometry. Engine.Resize is the usual entry
// point; ResizeEvent exists so geometry changes can be queued in the same
// stream as keys when that is convenient for a host.
type ResizeEvent struct {
	Rows, Cols int
}

func (ResizeEvent) isEvent() {}

// InterruptEvent corresponds to the user's interrupt (SIGINT / typed ^C),
// cancelling an in-progress command or input.
type InterruptEvent struct{}

func (InterruptEvent) isEvent() {}

// SuspendEvent requests job-control suspend (^Z). Terminal hosts honor it; GUI
// hosts typically ignore it.
type SuspendEvent struct{}

func (SuspendEvent) isEvent() {}

// TimeoutEvent fires when an input wait elapses, used to resolve ambiguous map
// prefixes (the keytimeout/timeout options).
type TimeoutEvent struct{}

func (TimeoutEvent) isEvent() {}
