package regex

import "slices"

// Counter-based NFA engine for backreference-free patterns whose flat NFA
// expansion exceeds maxNFAInsts (such as deeply nested counted repeats).
//
// Bytecode size is O(|pattern|) with zero compile-time expansion of counted
// bounds. Each active NFA state carries its bytecode PC plus the active
// interval counter vector (each counter in 0..255, clamped at lo for unbounded
// {lo,}). Empty-iteration prevention for nullable stars and optional interval
// iterations is tracked during epsilon closure via a per-depth bitmask
// (zeroVec) that resets to zero whenever a rune is consumed.
//
// Because the number of distinct (pc, counters) states is finite and depends
// only on the pattern, every backreference-free pattern runs in time linear in
// the line length (times a bound depending only on the pattern), with O(1) Go
// stack depth and ^C interruptibility.

type cntOp uint8

const (
	cOpMatch cntOp = iota
	cOpLit
	cOpAny
	cOpClass
	cOpBol
	cOpEol
	cOpWordStart
	cOpWordEnd
	cOpSplit
	cOpJmp
	cOpGroupStart
	cOpGroupEnd
	cOpZeroSet   // arg = zero slot z; sets zeroBit(z) = 1 -> out1
	cOpZeroCheck // arg = zero slot z; fails if zeroBit(z) == 1, else -> out1
	cOpIntLoop   // arg = counter slot; lo, hi, z; out1 = body, out2 = exit
	cOpIntNext   // arg = counter slot; lo, hi, z; out1 = loopPC
)

type cntInst struct {
	op   cntOp
	arg  int32 // folded rune (Lit), class idx (Class), 1-based group, zero slot, or counter slot
	out1 int32 // primary next pc
	out2 int32 // secondary next pc (cOpSplit, cOpIntLoop exit)
	lo   uint8 // interval lower bound (0..255)
	hi   int16 // interval upper bound (-1 or 0..255)
	z    int16 // zero-check slot (>= 0) or -1 if none
}

// cntVec holds active interval loop counters (each 0..255). Slots 0..7 live in
// lo with zero heap allocations; deeper nesting spills into canonicalized hi
// (trailing zero bytes stripped so equal vectors always compare equal with ==).
type cntVec struct {
	lo uint64
	hi string
}

func (v cntVec) get(slot int) uint8 {
	if slot < 8 {
		return uint8(v.lo >> (uint(slot) * 8))
	}
	idx := slot - 8
	if idx >= len(v.hi) {
		return 0
	}
	return v.hi[idx]
}

func (v cntVec) set(slot int, val uint8) cntVec {
	if slot < 8 {
		shift := uint(slot) * 8
		v.lo = (v.lo &^ (uint64(0xff) << shift)) | (uint64(val) << shift)
		return v
	}
	idx := slot - 8
	if val == 0 {
		if idx >= len(v.hi) || v.hi[idx] == 0 {
			return v
		}
		b := []byte(v.hi)
		b[idx] = 0
		end := len(b)
		for end > 0 && b[end-1] == 0 {
			end--
		}
		v.hi = string(b[:end])
		return v
	}
	if idx < len(v.hi) && v.hi[idx] == val {
		return v
	}
	n := len(v.hi)
	if idx+1 > n {
		n = idx + 1
	}
	b := make([]byte, n)
	copy(b, v.hi)
	b[idx] = val
	v.hi = string(b)
	return v
}

// zeroVec holds per-depth empty-iteration flags during epsilon closure. Bits
// 0..63 live in lo with zero heap allocations; deeper nesting spills into hi.
type zeroVec struct {
	lo uint64
	hi string
}

func (v zeroVec) get(z int) bool {
	if z < 64 {
		return (v.lo & (uint64(1) << uint(z))) != 0
	}
	idx := (z - 64) >> 3
	if idx >= len(v.hi) {
		return false
	}
	return (v.hi[idx] & (1 << uint((z-64)&7))) != 0
}

func (v zeroVec) set(z int) zeroVec {
	if z < 64 {
		v.lo |= uint64(1) << uint(z)
		return v
	}
	idx := (z - 64) >> 3
	bit := byte(1 << uint((z-64)&7))
	if idx < len(v.hi) && v.hi[idx]&bit != 0 {
		return v
	}
	n := len(v.hi)
	if idx+1 > n {
		n = idx + 1
	}
	b := make([]byte, n)
	copy(b, v.hi)
	b[idx] |= bit
	v.hi = string(b)
	return v
}

type cntStateKey struct {
	pc   int32
	cnts cntVec
}

type cntEpsKey struct {
	pc   int32
	cnts cntVec
	zero zeroVec
}

type cntStartSeed struct {
	key   cntStateKey
	start int
}

type cntPikeFrame struct {
	pc     int32
	cnts   cntVec
	zero   zeroVec
	slot   int32
	oldVal int
	undo   bool
}

type cntProg struct {
	insts      []cntInst
	classes    []compiledClass
	startPC    int32
	ic         bool
	hasAsserts bool
	hasWord    bool
}

func (p *cntProg) matchChar(inst *cntInst, ch rune) bool {
	switch inst.op {
	case cOpLit:
		if p.ic {
			return foldLower(ch) == inst.arg
		}
		return ch == inst.arg
	case cOpAny:
		return true
	case cOpClass:
		return p.classes[inst.arg].match(ch, p.ic)
	}
	return false
}

func cntAssertHolds(op cntOp, asserts uint8) bool {
	switch op {
	case cOpBol:
		return asserts&assertBol != 0
	case cOpEol:
		return asserts&assertEol != 0
	case cOpWordStart:
		return asserts&assertWordStart != 0
	case cOpWordEnd:
		return asserts&assertWordEnd != 0
	}
	return false
}

type cntCompiler struct {
	insts   []cntInst
	classes []compiledClass
	ic      bool
}

func (c *cntCompiler) here() int32 { return int32(len(c.insts)) }

func (c *cntCompiler) emit(inst cntInst) int32 {
	pc := int32(len(c.insts))
	c.insts = append(c.insts, inst)
	return pc
}

func (c *cntCompiler) addClass(n *classNode) int32 {
	idx := int32(len(c.classes))
	c.classes = append(c.classes, compileClass(n, c.ic))
	return idx
}

func (c *cntCompiler) compile(n node, cntDepth, zeroDepth int) {
	switch n := n.(type) {
	case emptyNode:
	case *litNode:
		r := n.r
		if c.ic {
			r = foldLower(r)
		}
		c.emit(cntInst{op: cOpLit, arg: r, out1: c.here() + 1})
	case anyNode:
		c.emit(cntInst{op: cOpAny, out1: c.here() + 1})
	case *classNode:
		idx := c.addClass(n)
		c.emit(cntInst{op: cOpClass, arg: idx, out1: c.here() + 1})
	case bolNode:
		c.emit(cntInst{op: cOpBol, out1: c.here() + 1})
	case eolNode:
		c.emit(cntInst{op: cOpEol, out1: c.here() + 1})
	case wordStartNode:
		c.emit(cntInst{op: cOpWordStart, out1: c.here() + 1})
	case wordEndNode:
		c.emit(cntInst{op: cOpWordEnd, out1: c.here() + 1})
	case *groupNode:
		c.emit(cntInst{op: cOpGroupStart, arg: int32(n.idx), out1: c.here() + 1})
		c.compile(n.sub, cntDepth, zeroDepth)
		c.emit(cntInst{op: cOpGroupEnd, arg: int32(n.idx), out1: c.here() + 1})
	case *concatNode:
		for _, sub := range n.nodes {
			c.compile(sub, cntDepth, zeroDepth)
		}
	case *altNode:
		if len(n.alts) == 0 {
			return
		}
		if len(n.alts) == 1 {
			c.compile(n.alts[0], cntDepth, zeroDepth)
			return
		}
		jmps := make([]int32, 0, len(n.alts)-1)
		for i, a := range n.alts {
			if i < len(n.alts)-1 {
				sp := c.emit(cntInst{op: cOpSplit})
				c.insts[sp].out1 = c.here()
				c.compile(a, cntDepth, zeroDepth)
				j := c.emit(cntInst{op: cOpJmp})
				jmps = append(jmps, j)
				c.insts[sp].out2 = c.here()
			} else {
				c.compile(a, cntDepth, zeroDepth)
			}
		}
		done := c.here()
		for _, j := range jmps {
			c.insts[j].out1 = done
		}
	case *starNode:
		loopPC := c.emit(cntInst{op: cOpSplit})
		c.insts[loopPC].out1 = c.here()
		if !nullable(n.sub) {
			c.compile(n.sub, cntDepth, zeroDepth)
			c.emit(cntInst{op: cOpJmp, out1: loopPC})
		} else {
			z := int32(zeroDepth)
			c.emit(cntInst{op: cOpZeroSet, arg: z, out1: c.here() + 1})
			c.compile(n.sub, cntDepth, zeroDepth+1)
			c.emit(cntInst{op: cOpZeroCheck, arg: z, out1: loopPC})
		}
		c.insts[loopPC].out2 = c.here()
	case *intervalNode:
		if n.lo == 0 && n.hi == -1 {
			c.compile(&starNode{sub: n.sub}, cntDepth, zeroDepth)
			return
		}
		if n.lo == 1 && n.hi == 1 {
			c.compile(n.sub, cntDepth, zeroDepth)
			return
		}
		if n.lo == 0 && n.hi == 1 {
			sp := c.emit(cntInst{op: cOpSplit})
			c.insts[sp].out1 = c.here()
			if !nullable(n.sub) {
				c.compile(n.sub, cntDepth, zeroDepth)
			} else {
				z := int32(zeroDepth)
				c.emit(cntInst{op: cOpZeroSet, arg: z, out1: c.here() + 1})
				c.compile(n.sub, cntDepth, zeroDepth+1)
				c.emit(cntInst{op: cOpZeroCheck, arg: z, out1: c.here() + 1})
			}
			c.insts[sp].out2 = c.here()
			return
		}
		if n.lo == 1 && n.hi == -1 && !nullable(n.sub) {
			bodyPC := c.here()
			c.compile(n.sub, cntDepth, zeroDepth)
			sp := c.emit(cntInst{op: cOpSplit, out1: bodyPC})
			c.insts[sp].out2 = c.here()
			return
		}
		slot := int32(cntDepth)
		z := int16(-1)
		nextZero := zeroDepth
		if nullable(n.sub) && (n.hi == -1 || n.hi > n.lo) {
			z = int16(zeroDepth)
			nextZero = zeroDepth + 1
		}
		loopPC := c.emit(cntInst{
			op:  cOpIntLoop,
			arg: slot,
			lo:  uint8(n.lo),
			hi:  int16(n.hi),
			z:   z,
		})
		c.insts[loopPC].out1 = c.here()
		c.compile(n.sub, cntDepth+1, nextZero)
		c.emit(cntInst{
			op:   cOpIntNext,
			arg:  slot,
			out1: loopPC,
			lo:   uint8(n.lo),
			hi:   int16(n.hi),
			z:    z,
		})
		c.insts[loopPC].out2 = c.here()
	}
}

func compileCountNFA(root node, ic bool) *cntProg {
	c := &cntCompiler{ic: ic}
	c.compile(root, 0, 0)
	c.emit(cntInst{op: cOpMatch})
	p := &cntProg{
		insts:   c.insts,
		classes: c.classes,
		startPC: 0,
		ic:      ic,
	}
	for i := range p.insts {
		switch p.insts[i].op {
		case cOpBol, cOpEol:
			p.hasAsserts = true
		case cOpWordStart, cOpWordEnd:
			p.hasAsserts = true
			p.hasWord = true
		}
	}
	return p
}

// close performs epsilon + assertion + counter closure from the initial items
// already pushed onto m.cntWork. It populates consume with deduplicated
// consuming states and reports whether cOpMatch was reached.
func (p *cntProg) close(m *machine, asserts uint8, visited map[cntEpsKey]struct{}, consSeen map[cntStateKey]struct{}, consume *[]cntStateKey) bool {
	insts := p.insts
	work := m.cntWork
	intr := m.intr
	matched := false
	for len(work) > 0 {
		if intr != nil {
			m.poll()
		}
		k := work[len(work)-1]
		work = work[:len(work)-1]
		if _, seen := visited[k]; seen {
			continue
		}
		visited[k] = struct{}{}
		inst := insts[k.pc]
		switch inst.op {
		case cOpJmp, cOpGroupStart, cOpGroupEnd:
			work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero})
		case cOpSplit:
			work = append(work,
				cntEpsKey{pc: inst.out2, cnts: k.cnts, zero: k.zero},
				cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero},
			)
		case cOpBol, cOpEol, cOpWordStart, cOpWordEnd:
			if cntAssertHolds(inst.op, asserts) {
				work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero})
			}
		case cOpZeroSet:
			work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero.set(int(inst.arg))})
		case cOpZeroCheck:
			if !k.zero.get(int(inst.arg)) {
				work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero})
			}
		case cOpIntLoop:
			slot := int(inst.arg)
			cnt := k.cnts.get(slot)
			if inst.hi != -1 && int16(cnt) == inst.hi {
				work = append(work, cntEpsKey{pc: inst.out2, cnts: k.cnts.set(slot, 0), zero: k.zero})
			} else if cnt < inst.lo {
				work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero})
			} else {
				z := k.zero
				if inst.z >= 0 {
					z = z.set(int(inst.z))
				}
				work = append(work,
					cntEpsKey{pc: inst.out2, cnts: k.cnts.set(slot, 0), zero: k.zero},
					cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: z},
				)
			}
		case cOpIntNext:
			slot := int(inst.arg)
			cnt := k.cnts.get(slot)
			if cnt >= inst.lo && inst.z >= 0 && k.zero.get(int(inst.z)) {
				continue
			}
			nextCnt := cnt
			if inst.hi == -1 {
				if cnt < inst.lo {
					nextCnt = cnt + 1
				}
			} else {
				nextCnt = cnt + 1
			}
			work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts.set(slot, nextCnt), zero: k.zero})
		case cOpMatch:
			matched = true
		case cOpLit, cOpAny, cOpClass:
			ck := cntStateKey{pc: k.pc, cnts: k.cnts}
			if _, seen := consSeen[ck]; !seen {
				consSeen[ck] = struct{}{}
				*consume = append(*consume, ck)
			}
		}
	}
	m.cntWork = work[:0]
	return matched
}

func (p *cntProg) fast(re *Regex, m *machine, start int) (int, int) {
	in := m.in
	n := len(in)
	insts := p.insts
	hasAsserts := p.hasAsserts
	hasWord := p.hasWord
	hasPrefix := re != nil && len(re.pf.prefix) > 0
	intr := m.intr

	m.ensureCount()
	visited := m.cntVisited
	consSeen := m.cntConsSeen
	nextSeen := m.cntNextSeen
	consume := m.cntConsume[:0]
	nextSeeds := m.cntSeeds[:0]

	coldp := start
	for pos := start; ; pos++ {
		if intr != nil {
			m.poll()
		}
		if len(nextSeeds) == 0 {
			if hasPrefix {
				pos = re.candidate(in, pos)
				if pos < 0 {
					m.cntConsume = consume[:0]
					m.cntSeeds = nextSeeds[:0]
					return -1, -1
				}
			}
			coldp = pos
		}
		clear(visited)
		clear(consSeen)
		consume = consume[:0]
		work := m.cntWork[:0]
		for _, sd := range nextSeeds {
			work = append(work, cntEpsKey{pc: sd.pc, cnts: sd.cnts})
		}
		work = append(work, cntEpsKey{pc: p.startPC})
		m.cntWork = work

		var asserts uint8
		if hasAsserts {
			asserts = assertsAt(in, pos, hasWord)
		}
		if p.close(m, asserts, visited, consSeen, &consume) {
			m.cntConsume = consume[:0]
			m.cntSeeds = nextSeeds[:0]
			return coldp, pos
		}
		if pos == n {
			m.cntConsume = consume[:0]
			m.cntSeeds = nextSeeds[:0]
			return -1, -1
		}
		ch := in[pos]
		clear(nextSeen)
		nextSeeds = nextSeeds[:0]
		for _, ck := range consume {
			if p.matchChar(&insts[ck.pc], ch) {
				dst := cntStateKey{pc: insts[ck.pc].out1, cnts: ck.cnts}
				if _, seen := nextSeen[dst]; !seen {
					nextSeen[dst] = struct{}{}
					nextSeeds = append(nextSeeds, dst)
				}
			}
		}
	}
}

func (p *cntProg) findEndAnchored(m *machine, start int) int {
	in := m.in
	n := len(in)
	insts := p.insts
	hasAsserts := p.hasAsserts
	hasWord := p.hasWord
	intr := m.intr

	m.ensureCount()
	visited := m.cntVisited
	consSeen := m.cntConsSeen
	nextSeen := m.cntNextSeen
	consume := m.cntConsume[:0]
	nextSeeds := append(m.cntSeeds[:0], cntStateKey{pc: p.startPC})

	bestEnd := -1
	for pos := start; ; pos++ {
		if intr != nil {
			m.poll()
		}
		if len(nextSeeds) == 0 {
			m.cntConsume = consume[:0]
			m.cntSeeds = nextSeeds[:0]
			return bestEnd
		}
		clear(visited)
		clear(consSeen)
		consume = consume[:0]
		work := m.cntWork[:0]
		for _, sd := range nextSeeds {
			work = append(work, cntEpsKey{pc: sd.pc, cnts: sd.cnts})
		}
		m.cntWork = work

		var asserts uint8
		if hasAsserts {
			asserts = assertsAt(in, pos, hasWord)
		}
		if p.close(m, asserts, visited, consSeen, &consume) {
			bestEnd = pos
		}
		if pos == n || len(consume) == 0 {
			m.cntConsume = consume[:0]
			m.cntSeeds = nextSeeds[:0]
			return bestEnd
		}
		ch := in[pos]
		clear(nextSeen)
		nextSeeds = nextSeeds[:0]
		for _, ck := range consume {
			if p.matchChar(&insts[ck.pc], ch) {
				dst := cntStateKey{pc: insts[ck.pc].out1, cnts: ck.cnts}
				if _, seen := nextSeen[dst]; !seen {
					nextSeen[dst] = struct{}{}
					nextSeeds = append(nextSeeds, dst)
				}
			}
		}
	}
}

// findBoundsMinStart finds the exact leftmost-longest match [bestStart, bestEnd]
// with bestStart >= start in one linear pass over in[start:]. Seeds are closed
// in ascending start order so the first visit to any state carries its minimum
// start position and no state is ever visited twice at the same position.
func (p *cntProg) findBoundsMinStart(m *machine, start int) (int, int) {
	in := m.in
	n := len(in)
	insts := p.insts
	hasAsserts := p.hasAsserts
	hasWord := p.hasWord
	intr := m.intr

	m.ensureCount()
	visited := m.cntVisited
	consSeen := m.cntConsSeen
	nextIdx := m.cntNextIdx
	inSeeds := m.cntBoundsA[:0]
	outSeeds := m.cntBoundsB[:0]
	consume := m.cntBoundsC[:0]

	bestStart := n + 1
	bestEnd := -1

	closeFrom := func(seed cntStateKey, s int, asserts uint8, pos int) {
		work := append(m.cntWork[:0], cntEpsKey{pc: seed.pc, cnts: seed.cnts})
		for len(work) > 0 {
			if intr != nil {
				m.poll()
			}
			k := work[len(work)-1]
			work = work[:len(work)-1]
			if _, seen := visited[k]; seen {
				continue
			}
			visited[k] = struct{}{}
			inst := insts[k.pc]
			switch inst.op {
			case cOpJmp, cOpGroupStart, cOpGroupEnd:
				work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero})
			case cOpSplit:
				work = append(work,
					cntEpsKey{pc: inst.out2, cnts: k.cnts, zero: k.zero},
					cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero},
				)
			case cOpBol, cOpEol, cOpWordStart, cOpWordEnd:
				if cntAssertHolds(inst.op, asserts) {
					work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero})
				}
			case cOpZeroSet:
				work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero.set(int(inst.arg))})
			case cOpZeroCheck:
				if !k.zero.get(int(inst.arg)) {
					work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero})
				}
			case cOpIntLoop:
				slot := int(inst.arg)
				cnt := k.cnts.get(slot)
				if inst.hi != -1 && int16(cnt) == inst.hi {
					work = append(work, cntEpsKey{pc: inst.out2, cnts: k.cnts.set(slot, 0), zero: k.zero})
				} else if cnt < inst.lo {
					work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero})
				} else {
					z := k.zero
					if inst.z >= 0 {
						z = z.set(int(inst.z))
					}
					work = append(work,
						cntEpsKey{pc: inst.out2, cnts: k.cnts.set(slot, 0), zero: k.zero},
						cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: z},
					)
				}
			case cOpIntNext:
				slot := int(inst.arg)
				cnt := k.cnts.get(slot)
				if cnt >= inst.lo && inst.z >= 0 && k.zero.get(int(inst.z)) {
					continue
				}
				nextCnt := cnt
				if inst.hi == -1 {
					if cnt < inst.lo {
						nextCnt = cnt + 1
					}
				} else {
					nextCnt = cnt + 1
				}
				work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts.set(slot, nextCnt), zero: k.zero})
			case cOpMatch:
				if s < bestStart {
					bestStart = s
					bestEnd = pos
				} else if s == bestStart && pos > bestEnd {
					bestEnd = pos
				}
			case cOpLit, cOpAny, cOpClass:
				ck := cntStateKey{pc: k.pc, cnts: k.cnts}
				if _, seen := consSeen[ck]; !seen {
					consSeen[ck] = struct{}{}
					consume = append(consume, cntStartSeed{key: ck, start: s})
				}
			}
		}
		m.cntWork = work[:0]
	}

	for pos := start; ; pos++ {
		if intr != nil {
			m.poll()
		}
		clear(visited)
		clear(consSeen)
		consume = consume[:0]

		var asserts uint8
		if hasAsserts {
			asserts = assertsAt(in, pos, hasWord)
		}

		if len(inSeeds) > 1 {
			slices.SortFunc(inSeeds, func(a, b cntStartSeed) int {
				return a.start - b.start
			})
		}
		for _, sd := range inSeeds {
			if sd.start > bestStart {
				break
			}
			closeFrom(sd.key, sd.start, asserts, pos)
		}
		if pos <= bestStart {
			closeFrom(cntStateKey{pc: p.startPC}, pos, asserts, pos)
		}

		if pos == n {
			break
		}
		ch := in[pos]
		clear(nextIdx)
		outSeeds = outSeeds[:0]
		for _, sd := range consume {
			if sd.start > bestStart {
				continue
			}
			if p.matchChar(&insts[sd.key.pc], ch) {
				dst := cntStateKey{pc: insts[sd.key.pc].out1, cnts: sd.key.cnts}
				if idx, ok := nextIdx[dst]; !ok {
					nextIdx[dst] = len(outSeeds)
					outSeeds = append(outSeeds, cntStartSeed{key: dst, start: sd.start})
				} else if sd.start < outSeeds[idx].start {
					outSeeds[idx].start = sd.start
				}
			}
		}
		if len(outSeeds) == 0 && pos >= bestStart {
			break
		}
		inSeeds, outSeeds = outSeeds, inSeeds
	}
	m.cntBoundsA = inSeeds[:0]
	m.cntBoundsB = outSeeds[:0]
	m.cntBoundsC = consume[:0]
	if bestEnd < 0 {
		return -1, -1
	}
	return bestStart, bestEnd
}

// findBoundsMaxStart finds the exact rightmost-start, longest-end match
// [bestStart, bestEnd] with 0 <= bestStart <= limit in one linear pass over in.
// Seeds are closed in descending start order so each state is visited at most
// once per position with its maximum start position.
func (p *cntProg) findBoundsMaxStart(m *machine, limit int) (int, int) {
	in := m.in
	n := len(in)
	if limit > n {
		limit = n
	}
	if limit < 0 {
		return -1, -1
	}
	insts := p.insts
	hasAsserts := p.hasAsserts
	hasWord := p.hasWord
	intr := m.intr

	m.ensureCount()
	visited := m.cntVisited
	consSeen := m.cntConsSeen
	nextIdx := m.cntNextIdx
	inSeeds := m.cntBoundsA[:0]
	outSeeds := m.cntBoundsB[:0]
	consume := m.cntBoundsC[:0]

	bestStart := -1
	bestEnd := -1

	closeFrom := func(seed cntStateKey, s int, asserts uint8, pos int) {
		work := append(m.cntWork[:0], cntEpsKey{pc: seed.pc, cnts: seed.cnts})
		for len(work) > 0 {
			if intr != nil {
				m.poll()
			}
			k := work[len(work)-1]
			work = work[:len(work)-1]
			if _, seen := visited[k]; seen {
				continue
			}
			visited[k] = struct{}{}
			inst := insts[k.pc]
			switch inst.op {
			case cOpJmp, cOpGroupStart, cOpGroupEnd:
				work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero})
			case cOpSplit:
				work = append(work,
					cntEpsKey{pc: inst.out2, cnts: k.cnts, zero: k.zero},
					cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero},
				)
			case cOpBol, cOpEol, cOpWordStart, cOpWordEnd:
				if cntAssertHolds(inst.op, asserts) {
					work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero})
				}
			case cOpZeroSet:
				work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero.set(int(inst.arg))})
			case cOpZeroCheck:
				if !k.zero.get(int(inst.arg)) {
					work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero})
				}
			case cOpIntLoop:
				slot := int(inst.arg)
				cnt := k.cnts.get(slot)
				if inst.hi != -1 && int16(cnt) == inst.hi {
					work = append(work, cntEpsKey{pc: inst.out2, cnts: k.cnts.set(slot, 0), zero: k.zero})
				} else if cnt < inst.lo {
					work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: k.zero})
				} else {
					z := k.zero
					if inst.z >= 0 {
						z = z.set(int(inst.z))
					}
					work = append(work,
						cntEpsKey{pc: inst.out2, cnts: k.cnts.set(slot, 0), zero: k.zero},
						cntEpsKey{pc: inst.out1, cnts: k.cnts, zero: z},
					)
				}
			case cOpIntNext:
				slot := int(inst.arg)
				cnt := k.cnts.get(slot)
				if cnt >= inst.lo && inst.z >= 0 && k.zero.get(int(inst.z)) {
					continue
				}
				nextCnt := cnt
				if inst.hi == -1 {
					if cnt < inst.lo {
						nextCnt = cnt + 1
					}
				} else {
					nextCnt = cnt + 1
				}
				work = append(work, cntEpsKey{pc: inst.out1, cnts: k.cnts.set(slot, nextCnt), zero: k.zero})
			case cOpMatch:
				if s > bestStart {
					bestStart = s
					bestEnd = pos
				} else if s == bestStart && pos > bestEnd {
					bestEnd = pos
				}
			case cOpLit, cOpAny, cOpClass:
				ck := cntStateKey{pc: k.pc, cnts: k.cnts}
				if _, seen := consSeen[ck]; !seen {
					consSeen[ck] = struct{}{}
					consume = append(consume, cntStartSeed{key: ck, start: s})
				}
			}
		}
		m.cntWork = work[:0]
	}

	for pos := 0; ; pos++ {
		if intr != nil {
			m.poll()
		}
		clear(visited)
		clear(consSeen)
		consume = consume[:0]

		var asserts uint8
		if hasAsserts {
			asserts = assertsAt(in, pos, hasWord)
		}

		// pos is >= every surviving seed's start, so close startPC first.
		if pos <= limit && pos >= bestStart {
			closeFrom(cntStateKey{pc: p.startPC}, pos, asserts, pos)
		}
		if len(inSeeds) > 1 {
			slices.SortFunc(inSeeds, func(a, b cntStartSeed) int {
				return b.start - a.start
			})
		}
		for _, sd := range inSeeds {
			if sd.start < bestStart {
				break
			}
			closeFrom(sd.key, sd.start, asserts, pos)
		}

		if pos == n {
			break
		}
		ch := in[pos]
		clear(nextIdx)
		outSeeds = outSeeds[:0]
		for _, sd := range consume {
			if sd.start < bestStart {
				continue
			}
			if p.matchChar(&insts[sd.key.pc], ch) {
				dst := cntStateKey{pc: insts[sd.key.pc].out1, cnts: sd.key.cnts}
				if idx, ok := nextIdx[dst]; !ok {
					nextIdx[dst] = len(outSeeds)
					outSeeds = append(outSeeds, cntStartSeed{key: dst, start: sd.start})
				} else if sd.start > outSeeds[idx].start {
					outSeeds[idx].start = sd.start
				}
			}
		}
		if pos >= limit && len(outSeeds) == 0 {
			break
		}
		inSeeds, outSeeds = outSeeds, inSeeds
	}
	m.cntBoundsA = inSeeds[:0]
	m.cntBoundsB = outSeeds[:0]
	m.cntBoundsC = consume[:0]
	if bestEnd < 0 {
		return -1, -1
	}
	return bestStart, bestEnd
}

// pikeVM extracts exact submatch captures for the known leftmost-longest match
// span [start, end] in strict DFS priority order, with zero Go recursion.
func (p *cntProg) pikeVM(m *machine, start, end, ngroups int) [][2]int {
	in := m.in
	insts := p.insts
	slots := 2 * ngroups
	hasAsserts := p.hasAsserts
	hasWord := p.hasWord
	intr := m.intr

	m.ensureCount()
	visited := m.cntVisited
	consSeen := m.cntConsSeen

	workCaps := make([]int, slots)
	bestCaps := make([]int, slots)
	curKeys := m.cntConsume[:0]
	nextKeys := m.cntSeeds[:0]
	curCaps := m.cntCapsA[:0]
	nextCaps := m.cntCapsB[:0]

	addThread := func(entry cntStateKey, src []int, pos int, asserts uint8, dstKeys *[]cntStateKey, dstCaps *[]int) bool {
		if src == nil {
			for i := range workCaps {
				workCaps[i] = -1
			}
		} else {
			copy(workCaps, src)
		}
		stack := append(m.cntPikeStack[:0], cntPikeFrame{pc: entry.pc, cnts: entry.cnts})
		found := false
		for len(stack) > 0 {
			if intr != nil {
				m.poll()
			}
			f := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if f.undo {
				workCaps[f.slot] = f.oldVal
				continue
			}
			ek := cntEpsKey{pc: f.pc, cnts: f.cnts, zero: f.zero}
			if _, seen := visited[ek]; seen {
				continue
			}
			visited[ek] = struct{}{}
			inst := insts[f.pc]
			switch inst.op {
			case cOpJmp:
				stack = append(stack, cntPikeFrame{pc: inst.out1, cnts: f.cnts, zero: f.zero})
			case cOpSplit:
				// Push out2 first so out1 (higher priority) is popped first.
				stack = append(stack,
					cntPikeFrame{pc: inst.out2, cnts: f.cnts, zero: f.zero},
					cntPikeFrame{pc: inst.out1, cnts: f.cnts, zero: f.zero},
				)
			case cOpBol, cOpEol, cOpWordStart, cOpWordEnd:
				if cntAssertHolds(inst.op, asserts) {
					stack = append(stack, cntPikeFrame{pc: inst.out1, cnts: f.cnts, zero: f.zero})
				}
			case cOpGroupStart:
				sl := 2 * int(inst.arg-1)
				stack = append(stack,
					cntPikeFrame{undo: true, slot: int32(sl), oldVal: workCaps[sl]},
					cntPikeFrame{pc: inst.out1, cnts: f.cnts, zero: f.zero},
				)
				workCaps[sl] = pos
			case cOpGroupEnd:
				sl := 2*int(inst.arg-1) + 1
				stack = append(stack,
					cntPikeFrame{undo: true, slot: int32(sl), oldVal: workCaps[sl]},
					cntPikeFrame{pc: inst.out1, cnts: f.cnts, zero: f.zero},
				)
				workCaps[sl] = pos
			case cOpZeroSet:
				stack = append(stack, cntPikeFrame{pc: inst.out1, cnts: f.cnts, zero: f.zero.set(int(inst.arg))})
			case cOpZeroCheck:
				if !f.zero.get(int(inst.arg)) {
					stack = append(stack, cntPikeFrame{pc: inst.out1, cnts: f.cnts, zero: f.zero})
				}
			case cOpIntLoop:
				slot := int(inst.arg)
				cnt := f.cnts.get(slot)
				if inst.hi != -1 && int16(cnt) == inst.hi {
					stack = append(stack, cntPikeFrame{pc: inst.out2, cnts: f.cnts.set(slot, 0), zero: f.zero})
				} else if cnt < inst.lo {
					stack = append(stack, cntPikeFrame{pc: inst.out1, cnts: f.cnts, zero: f.zero})
				} else {
					z := f.zero
					if inst.z >= 0 {
						z = z.set(int(inst.z))
					}
					// Push exit (out2) first so body (out1) is popped first.
					stack = append(stack,
						cntPikeFrame{pc: inst.out2, cnts: f.cnts.set(slot, 0), zero: f.zero},
						cntPikeFrame{pc: inst.out1, cnts: f.cnts, zero: z},
					)
				}
			case cOpIntNext:
				slot := int(inst.arg)
				cnt := f.cnts.get(slot)
				if cnt >= inst.lo && inst.z >= 0 && f.zero.get(int(inst.z)) {
					continue
				}
				nextCnt := cnt
				if inst.hi == -1 {
					if cnt < inst.lo {
						nextCnt = cnt + 1
					}
				} else {
					nextCnt = cnt + 1
				}
				stack = append(stack, cntPikeFrame{pc: inst.out1, cnts: f.cnts.set(slot, nextCnt), zero: f.zero})
			case cOpMatch:
				if pos == end {
					copy(bestCaps, workCaps)
					found = true
					stack = stack[:0]
				}
			case cOpLit, cOpAny, cOpClass:
				if pos < end {
					ck := cntStateKey{pc: f.pc, cnts: f.cnts}
					if _, seen := consSeen[ck]; !seen {
						consSeen[ck] = struct{}{}
						*dstKeys = append(*dstKeys, ck)
						*dstCaps = append(*dstCaps, workCaps...)
					}
				}
			}
		}
		m.cntPikeStack = stack[:0]
		return found
	}

	clear(visited)
	clear(consSeen)
	var asserts uint8
	if hasAsserts {
		asserts = assertsAt(in, start, hasWord)
	}
	matched := addThread(cntStateKey{pc: p.startPC}, nil, start, asserts, &curKeys, &curCaps)

	for pos := start; !matched && pos < end; pos++ {
		if intr != nil {
			m.poll()
		}
		ch := in[pos]
		nextKeys = nextKeys[:0]
		nextCaps = nextCaps[:0]
		clear(visited)
		clear(consSeen)
		var nextAsserts uint8
		if hasAsserts {
			nextAsserts = assertsAt(in, pos+1, hasWord)
		}
		for i, ck := range curKeys {
			if p.matchChar(&insts[ck.pc], ch) {
				src := curCaps[i*slots : (i+1)*slots]
				dst := cntStateKey{pc: insts[ck.pc].out1, cnts: ck.cnts}
				if addThread(dst, src, pos+1, nextAsserts, &nextKeys, &nextCaps) {
					matched = true
					break
				}
			}
		}
		curKeys, nextKeys = nextKeys, curKeys
		curCaps, nextCaps = nextCaps, curCaps
	}
	m.cntConsume = curKeys[:0]
	m.cntSeeds = nextKeys[:0]
	m.cntCapsA = curCaps[:0]
	m.cntCapsB = nextCaps[:0]

	groups := make([][2]int, ngroups+1)
	groups[0] = [2]int{start, end}
	if matched {
		for g := 1; g <= ngroups; g++ {
			groups[g] = [2]int{bestCaps[2*(g-1)], bestCaps[2*(g-1)+1]}
		}
	} else {
		for g := 1; g <= ngroups; g++ {
			groups[g] = [2]int{-1, -1}
		}
	}
	return groups
}
