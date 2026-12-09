package regex

import "unicode"

// machine holds reusable scratch buffers for one match attempt. A Regex keeps
// one spare machine and reuses it across MatchAt / MatchLast calls (see
// Regex.getMachine), so hot loops perform zero per-character heap allocations.
type machine struct {
	in    []rune
	ic    bool
	intr  func() bool // optional host interrupt check (vi ^C); nil = never
	steps int         // steps since the attempt started

	// Large-NFA bitset and worklist buffers.
	curBits    []uint64
	work       []int32
	activeCur  []int32
	activeNext []int32

	// Bounds-finding (minStart / maxStart) buffers.
	gen     uint32
	curVal  []int
	curGen  []uint32
	consGen []uint32
	nextIdx []int32
	nextGen []uint32
	seedsA  []startSeed
	seedsB  []startSeed

	// PikeVM capture-extraction buffers.
	pikeGen     uint32
	pikeVisited []uint32
	pikeStack   []pikeFrame
	capPool     []int

	// Counter-based NFA buffers (used for backreference-free patterns whose
	// flat NFA exceeds maxNFAInsts).
	cntWork      []cntEpsKey
	cntVisited   map[cntEpsKey]struct{}
	cntConsSeen  map[cntStateKey]struct{}
	cntNextSeen  map[cntStateKey]struct{}
	cntNextIdx   map[cntStateKey]int
	cntConsume   []cntStateKey
	cntSeeds     []cntStateKey
	cntBoundsA   []cntStartSeed
	cntBoundsB   []cntStartSeed
	cntBoundsC   []cntStartSeed
	cntPikeStack []cntPikeFrame
	cntCapsA     []int
	cntCapsB     []int

	// Iterative backtracking VM buffers (used only for backreferences).
	caps     []int // 2*(ngroups+1) slots; -1 when unset
	bestCaps []int
	btFrames []btFrame
	btPos    []int
	btCnt    []int
}

func (m *machine) ensureLarge(words, nInst int) {
	if len(m.curBits) < words {
		m.curBits = make([]uint64, words)
	}
	if cap(m.work) < nInst {
		m.work = make([]int32, 0, nInst)
	}
	if cap(m.activeCur) < nInst {
		m.activeCur = make([]int32, 0, nInst)
	}
	if cap(m.activeNext) < nInst {
		m.activeNext = make([]int32, 0, nInst)
	}
}

func (m *machine) ensureBounds(nInst int) {
	if len(m.curVal) < nInst {
		m.curVal = make([]int, nInst)
		m.curGen = make([]uint32, nInst)
		m.consGen = make([]uint32, nInst)
		m.nextIdx = make([]int32, nInst)
		m.nextGen = make([]uint32, nInst)
	}
	if cap(m.work) < nInst {
		m.work = make([]int32, 0, nInst)
	}
	if cap(m.activeCur) < nInst {
		m.activeCur = make([]int32, 0, nInst)
	}
	if cap(m.seedsA) < nInst {
		m.seedsA = make([]startSeed, 0, nInst)
		m.seedsB = make([]startSeed, 0, nInst)
	}
}

func (m *machine) ensurePike(nInst, slots int) {
	if len(m.pikeVisited) < nInst {
		m.pikeVisited = make([]uint32, nInst)
	}
	need := (2*nInst + 2) * slots
	if len(m.capPool) < need {
		m.capPool = make([]int, need)
	}
	if cap(m.activeCur) < nInst {
		m.activeCur = make([]int32, 0, nInst)
	}
	if cap(m.activeNext) < nInst {
		m.activeNext = make([]int32, 0, nInst)
	}
	if cap(m.pikeStack) < nInst*2 {
		m.pikeStack = make([]pikeFrame, 0, nInst*2)
	}
}

func (m *machine) ensureCount() {
	if m.cntVisited == nil {
		m.cntVisited = make(map[cntEpsKey]struct{}, 64)
		m.cntConsSeen = make(map[cntStateKey]struct{}, 32)
		m.cntNextSeen = make(map[cntStateKey]struct{}, 32)
		m.cntNextIdx = make(map[cntStateKey]int, 32)
	}
}

// matchInterrupted unwinds a match attempt when the host's interrupt check
// fires; MatchAt / MatchLast recover it and report no match. The layers above
// already turn a failed operation with the interrupt flag set into
// "Interrupted".
type matchInterrupted struct{}

// pollEvery is how many steps pass between interrupt checks (must be a power
// of two).
const pollEvery = 1024

// poll is called from the matching loops so a long match (huge line or
// backtracking with backreferences) can be broken from the keyboard instead of
// hanging the editor. Inert when no interrupt hook was supplied.
func (m *machine) poll() {
	if m.intr == nil {
		return
	}
	if m.steps++; m.steps&(pollEvery-1) == 0 && m.intr() {
		panic(matchInterrupted{})
	}
}

func isWordRune(r rune) bool {
	if uint32(r) < 128 {
		return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_'
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// node is one parsed regex AST element.
type node interface {
	isNode()
}

// emptyNode matches the empty string (zero-width). Used for an immediately
// closed \(\) group body -- Spencer emits OLPAREN/ORPAREN with nothing between
// and does not call p_bre, so the empty group is legal.
type emptyNode struct{}

func (emptyNode) isNode() {}

type litNode struct{ r rune }

func (*litNode) isNode() {}

type anyNode struct{}

func (anyNode) isNode() {}

type classNode struct {
	neg  bool
	pred func(rune) bool
}

func (*classNode) isNode() {}

type concatNode struct{ nodes []node }

func (*concatNode) isNode() {}

// altNode is reachable from ERE | or BRE \| when Options.Alt is set (cscope).
type altNode struct{ alts []node }

func (*altNode) isNode() {}

type starNode struct{ sub node }

func (*starNode) isNode() {}

type intervalNode struct {
	sub    node
	lo, hi int // hi == -1 means unbounded
}

func (*intervalNode) isNode() {}

type groupNode struct {
	idx int
	sub node
}

func (*groupNode) isNode() {}

type backrefNode struct{ idx int }

func (*backrefNode) isNode() {}

type bolNode struct{}

func (bolNode) isNode() {}

type eolNode struct{}

func (eolNode) isNode() {}

type wordStartNode struct{}

func (wordStartNode) isNode() {}

type wordEndNode struct{}

func (wordEndNode) isNode() {}
