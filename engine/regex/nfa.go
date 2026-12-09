package regex

import "math/bits"

func assertsAt(in []rune, pos int, hasWord bool) uint8 {
	var a uint8
	if pos == 0 {
		a |= assertBol
	}
	if pos == len(in) {
		a |= assertEol
	}
	if hasWord {
		cur := pos < len(in) && isWordRune(in[pos])
		prev := pos > 0 && isWordRune(in[pos-1])
		if cur && !prev {
			a |= assertWordStart
		}
		if prev && !cur {
			a |= assertWordEnd
		}
	}
	return a
}

func assertHolds(op opCode, asserts uint8) bool {
	switch op {
	case opBol:
		return asserts&assertBol != 0
	case opEol:
		return asserts&assertEol != 0
	case opWordStart:
		return asserts&assertWordStart != 0
	case opWordEnd:
		return asserts&assertWordEnd != 0
	}
	return false
}

// closeAssertsSmall expands all active zero-width assertion states in st that
// hold under asserts, iterating to a fixed point (so chained assertions like
// \<^ or \<\< work in any order).
func closeAssertsSmall(p *nfaProg, st uint64, asserts uint8) uint64 {
	var expanded uint64
	pending := st & p.assertMask
	for pending != 0 {
		pc := bits.TrailingZeros64(pending)
		bit := uint64(1) << uint(pc)
		pending &^= bit
		expanded |= bit
		inst := p.insts[pc]
		if assertHolds(inst.op, asserts) {
			added := p.eps0[inst.out1]
			st |= added
			pending |= (added & p.assertMask) &^ expanded
		}
	}
	return st
}

// fastSmall scans forward from start using a single uint64 state set. It
// returns (coldp, firstEnd) where firstEnd is the first position where a match
// ends and coldp <= true leftmost start, or (-1, -1) if no match exists.
// Mirrors Spencer's fast() in engine.c.
func (p *nfaProg) fastSmall(re *Regex, m *machine, start int) (int, int) {
	in := m.in
	n := len(in)
	insts := p.insts
	stepEps := p.stepEps
	fresh := p.fresh
	matchBit := p.matchBit
	assertMask := p.assertMask
	consumeMask := p.consumeMask
	hasAsserts := p.hasAsserts
	hasWord := p.hasWord
	hasPrefix := re != nil && len(re.pf.prefix) > 0
	intr := m.intr

	var st uint64
	coldp := start
	for pos := start; ; pos++ {
		if intr != nil {
			m.poll()
		}
		if st == 0 {
			if hasPrefix {
				pos = re.candidate(in, pos)
				if pos < 0 {
					return -1, -1
				}
			}
			coldp = pos
		}
		st |= fresh
		if hasAsserts && st&assertMask != 0 {
			st = closeAssertsSmall(p, st, assertsAt(in, pos, hasWord))
		}
		if st&matchBit != 0 {
			return coldp, pos
		}
		if pos == n {
			return -1, -1
		}
		ch := in[pos]
		var next uint64
		for tmp := st & consumeMask; tmp != 0; {
			pc := bits.TrailingZeros64(tmp)
			tmp &= tmp - 1
			if p.matchChar(&insts[pc], ch) {
				next |= stepEps[pc]
			}
		}
		st = next
	}
}

// findEndAnchoredSmall finds the longest match beginning strictly at start,
// returning its end offset or -1. Mirrors Spencer's slow() in engine.c.
func (p *nfaProg) findEndAnchoredSmall(m *machine, start int) int {
	in := m.in
	n := len(in)
	insts := p.insts
	stepEps := p.stepEps
	matchBit := p.matchBit
	assertMask := p.assertMask
	consumeMask := p.consumeMask
	hasAsserts := p.hasAsserts
	hasWord := p.hasWord
	intr := m.intr

	st := p.fresh
	bestEnd := -1
	for pos := start; ; pos++ {
		if intr != nil {
			m.poll()
		}
		if hasAsserts && st&assertMask != 0 {
			st = closeAssertsSmall(p, st, assertsAt(in, pos, hasWord))
		}
		if st&matchBit != 0 {
			bestEnd = pos
		}
		if pos == n {
			return bestEnd
		}
		tmp := st & consumeMask
		if tmp == 0 {
			return bestEnd
		}
		ch := in[pos]
		var next uint64
		for tmp != 0 {
			pc := bits.TrailingZeros64(tmp)
			tmp &= tmp - 1
			if p.matchChar(&insts[pc], ch) {
				next |= stepEps[pc]
			}
		}
		st = next
		if st == 0 {
			return bestEnd
		}
	}
}

// closeLarge performs iterative epsilon + assertion closure into dstBits and
// dstConsume for programs with more than 64 instructions.
func (p *nfaProg) closeLarge(m *machine, asserts uint8, dstBits []uint64, dstConsume *[]int32) bool {
	insts := p.insts
	work := m.work
	matched := false
	for len(work) > 0 {
		pc := work[len(work)-1]
		work = work[:len(work)-1]
		w := uint(pc) >> 6
		bit := uint64(1) << (uint(pc) & 63)
		if dstBits[w]&bit != 0 {
			continue
		}
		dstBits[w] |= bit
		inst := insts[pc]
		switch inst.op {
		case opFail:
		case opJmp, opGroupStart, opGroupEnd:
			work = append(work, inst.out1)
		case opSplit:
			work = append(work, inst.out2, inst.out1)
		case opBol, opEol, opWordStart, opWordEnd:
			if assertHolds(inst.op, asserts) {
				work = append(work, inst.out1)
			}
		case opMatch:
			matched = true
		case opLit, opAny, opClass:
			*dstConsume = append(*dstConsume, pc)
		}
	}
	m.work = work[:0]
	return matched
}

func (p *nfaProg) fastLarge(re *Regex, m *machine, start int) (int, int) {
	in := m.in
	n := len(in)
	insts := p.insts
	hasAsserts := p.hasAsserts
	hasWord := p.hasWord
	hasPrefix := re != nil && len(re.pf.prefix) > 0
	intr := m.intr

	m.ensureLarge(p.words, len(insts))
	curBits := m.curBits[:p.words]
	consume := m.activeCur[:0]
	nextSeeds := m.activeNext[:0]

	coldp := start
	for pos := start; ; pos++ {
		if intr != nil {
			m.poll()
		}
		if len(nextSeeds) == 0 {
			if hasPrefix {
				pos = re.candidate(in, pos)
				if pos < 0 {
					return -1, -1
				}
			}
			coldp = pos
		}
		clear(curBits)
		consume = consume[:0]
		m.work = append(m.work[:0], nextSeeds...)
		m.work = append(m.work, p.startPC)
		var asserts uint8
		if hasAsserts {
			asserts = assertsAt(in, pos, hasWord)
		}
		if p.closeLarge(m, asserts, curBits, &consume) {
			return coldp, pos
		}
		if pos == n {
			return -1, -1
		}
		ch := in[pos]
		nextSeeds = nextSeeds[:0]
		for _, pc := range consume {
			if p.matchChar(&insts[pc], ch) {
				nextSeeds = append(nextSeeds, insts[pc].out1)
			}
		}
	}
}

func (p *nfaProg) findEndAnchoredLarge(m *machine, start int) int {
	in := m.in
	n := len(in)
	insts := p.insts
	hasAsserts := p.hasAsserts
	hasWord := p.hasWord
	intr := m.intr

	m.ensureLarge(p.words, len(insts))
	curBits := m.curBits[:p.words]
	consume := m.activeCur[:0]
	nextSeeds := append(m.activeNext[:0], p.startPC)

	bestEnd := -1
	for pos := start; ; pos++ {
		if intr != nil {
			m.poll()
		}
		if len(nextSeeds) == 0 {
			return bestEnd
		}
		clear(curBits)
		consume = consume[:0]
		m.work = append(m.work[:0], nextSeeds...)
		var asserts uint8
		if hasAsserts {
			asserts = assertsAt(in, pos, hasWord)
		}
		if p.closeLarge(m, asserts, curBits, &consume) {
			bestEnd = pos
		}
		if pos == n || len(consume) == 0 {
			return bestEnd
		}
		ch := in[pos]
		nextSeeds = nextSeeds[:0]
		for _, pc := range consume {
			if p.matchChar(&insts[pc], ch) {
				nextSeeds = append(nextSeeds, insts[pc].out1)
			}
		}
	}
}

func (p *nfaProg) fast(re *Regex, m *machine, start int) (int, int) {
	if p.small {
		return p.fastSmall(re, m, start)
	}
	return p.fastLarge(re, m, start)
}

func (p *nfaProg) findEndAnchored(m *machine, start int) int {
	if p.small {
		return p.findEndAnchoredSmall(m, start)
	}
	return p.findEndAnchoredLarge(m, start)
}

type startSeed struct {
	pc    int32
	start int
}

// findBoundsMinStart finds the exact leftmost-longest match [bestStart, bestEnd]
// with bestStart >= start in one linear pass over in[start:]. Each active NFA
// state carries only the minimum start position among all paths reaching it,
// which strictly dominates any larger start at the same (state, pos).
func (p *nfaProg) findBoundsMinStart(m *machine, start int) (int, int) {
	in := m.in
	n := len(in)
	insts := p.insts
	nInst := len(insts)
	hasAsserts := p.hasAsserts
	hasWord := p.hasWord
	intr := m.intr

	m.ensureBounds(nInst)
	curVal := m.curVal[:nInst]
	curGen := m.curGen[:nInst]
	consGen := m.consGen[:nInst]
	nextIdx := m.nextIdx[:nInst]
	nextGen := m.nextGen[:nInst]

	inSeeds := m.seedsA[:0]
	outSeeds := m.seedsB[:0]
	consume := m.activeCur[:0]

	bestStart := n + 1
	bestEnd := -1

	for pos := start; ; pos++ {
		if intr != nil {
			m.poll()
		}
		m.gen++
		if m.gen == 0 {
			clear(curGen)
			clear(consGen)
			clear(nextGen)
			m.gen = 1
		}
		gen := m.gen

		var asserts uint8
		if hasAsserts {
			asserts = assertsAt(in, pos, hasWord)
		}

		work := m.work[:0]
		consume = consume[:0]

		relax := func(pc int32, s int) {
			if s > bestStart {
				return
			}
			if curGen[pc] != gen || s < curVal[pc] {
				curGen[pc] = gen
				curVal[pc] = s
				work = append(work, pc)
			}
		}

		for _, sd := range inSeeds {
			relax(sd.pc, sd.start)
		}
		if pos <= bestStart {
			relax(p.startPC, pos)
		}

		for len(work) > 0 {
			pc := work[len(work)-1]
			work = work[:len(work)-1]
			s := curVal[pc]
			if s > bestStart {
				continue
			}
			inst := insts[pc]
			switch inst.op {
			case opFail:
			case opJmp, opGroupStart, opGroupEnd:
				relax(inst.out1, s)
			case opSplit:
				relax(inst.out2, s)
				relax(inst.out1, s)
			case opBol, opEol, opWordStart, opWordEnd:
				if assertHolds(inst.op, asserts) {
					relax(inst.out1, s)
				}
			case opMatch:
				if s < bestStart {
					bestStart = s
					bestEnd = pos
				} else if s == bestStart && pos > bestEnd {
					bestEnd = pos
				}
			case opLit, opAny, opClass:
				if consGen[pc] != gen {
					consGen[pc] = gen
					consume = append(consume, pc)
				}
			}
		}
		m.work = work[:0]

		if pos == n {
			break
		}
		ch := in[pos]
		outSeeds = outSeeds[:0]
		for _, pc := range consume {
			s := curVal[pc]
			if s > bestStart {
				continue
			}
			if p.matchChar(&insts[pc], ch) {
				dst := insts[pc].out1
				if nextGen[dst] != gen {
					nextGen[dst] = gen
					nextIdx[dst] = int32(len(outSeeds))
					outSeeds = append(outSeeds, startSeed{pc: dst, start: s})
				} else if s < outSeeds[nextIdx[dst]].start {
					outSeeds[nextIdx[dst]].start = s
				}
			}
		}
		if len(outSeeds) == 0 && pos >= bestStart {
			break
		}
		inSeeds, outSeeds = outSeeds, inSeeds
	}
	m.seedsA = inSeeds[:0]
	m.seedsB = outSeeds[:0]
	m.activeCur = consume[:0]
	if bestEnd < 0 {
		return -1, -1
	}
	return bestStart, bestEnd
}

// findBoundsMaxStart finds the exact rightmost-start, longest-end match
// [bestStart, bestEnd] with 0 <= bestStart <= limit in one linear pass over in.
// Each active NFA state carries the maximum start position <= limit among all
// paths reaching it, which strictly dominates any smaller start.
func (p *nfaProg) findBoundsMaxStart(m *machine, limit int) (int, int) {
	in := m.in
	n := len(in)
	if limit > n {
		limit = n
	}
	if limit < 0 {
		return -1, -1
	}
	insts := p.insts
	nInst := len(insts)
	hasAsserts := p.hasAsserts
	hasWord := p.hasWord
	intr := m.intr

	m.ensureBounds(nInst)
	curVal := m.curVal[:nInst]
	curGen := m.curGen[:nInst]
	consGen := m.consGen[:nInst]
	nextIdx := m.nextIdx[:nInst]
	nextGen := m.nextGen[:nInst]

	inSeeds := m.seedsA[:0]
	outSeeds := m.seedsB[:0]
	consume := m.activeCur[:0]

	bestStart := -1
	bestEnd := -1

	for pos := 0; ; pos++ {
		if intr != nil {
			m.poll()
		}
		m.gen++
		if m.gen == 0 {
			clear(curGen)
			clear(consGen)
			clear(nextGen)
			m.gen = 1
		}
		gen := m.gen

		var asserts uint8
		if hasAsserts {
			asserts = assertsAt(in, pos, hasWord)
		}

		work := m.work[:0]
		consume = consume[:0]

		relax := func(pc int32, s int) {
			if s < bestStart {
				return
			}
			if curGen[pc] != gen || s > curVal[pc] {
				curGen[pc] = gen
				curVal[pc] = s
				work = append(work, pc)
			}
		}

		for _, sd := range inSeeds {
			relax(sd.pc, sd.start)
		}
		if pos <= limit {
			relax(p.startPC, pos)
		}

		for len(work) > 0 {
			pc := work[len(work)-1]
			work = work[:len(work)-1]
			s := curVal[pc]
			if s < bestStart {
				continue
			}
			inst := insts[pc]
			switch inst.op {
			case opFail:
			case opJmp, opGroupStart, opGroupEnd:
				relax(inst.out1, s)
			case opSplit:
				relax(inst.out2, s)
				relax(inst.out1, s)
			case opBol, opEol, opWordStart, opWordEnd:
				if assertHolds(inst.op, asserts) {
					relax(inst.out1, s)
				}
			case opMatch:
				if s > bestStart {
					bestStart = s
					bestEnd = pos
				} else if s == bestStart && pos > bestEnd {
					bestEnd = pos
				}
			case opLit, opAny, opClass:
				if consGen[pc] != gen {
					consGen[pc] = gen
					consume = append(consume, pc)
				}
			}
		}
		m.work = work[:0]

		if pos == n {
			break
		}
		ch := in[pos]
		outSeeds = outSeeds[:0]
		for _, pc := range consume {
			s := curVal[pc]
			if s < bestStart {
				continue
			}
			if p.matchChar(&insts[pc], ch) {
				dst := insts[pc].out1
				if nextGen[dst] != gen {
					nextGen[dst] = gen
					nextIdx[dst] = int32(len(outSeeds))
					outSeeds = append(outSeeds, startSeed{pc: dst, start: s})
				} else if s > outSeeds[nextIdx[dst]].start {
					outSeeds[nextIdx[dst]].start = s
				}
			}
		}
		if pos >= limit && len(outSeeds) == 0 {
			break
		}
		inSeeds, outSeeds = outSeeds, inSeeds
	}
	m.seedsA = inSeeds[:0]
	m.seedsB = outSeeds[:0]
	m.activeCur = consume[:0]
	if bestEnd < 0 {
		return -1, -1
	}
	return bestStart, bestEnd
}

type pikeFrame struct {
	pc     int32
	slot   int32
	oldVal int
	undo   bool
}

// pikeVM extracts exact submatch captures for the known leftmost-longest match
// span [start, end] in O((end-start) * len(insts) * ngroups) time, with zero
// recursion and zero per-character heap allocations. Threads are stepped in
// strict DFS priority order, so the first thread reaching opMatch at end holds
// the exact captures of the first leftmost-longest walk.
func (p *nfaProg) pikeVM(m *machine, start, end, ngroups int) [][2]int {
	in := m.in
	insts := p.insts
	nInst := len(insts)
	slots := 2 * ngroups
	hasAsserts := p.hasAsserts
	hasWord := p.hasWord
	intr := m.intr

	m.ensurePike(nInst, slots)
	capPool := m.capPool
	visited := m.pikeVisited[:nInst]
	curPCs := m.activeCur[:0]
	nextPCs := m.activeNext[:0]

	curBase := 0
	nextBase := nInst * slots
	workCaps := capPool[2*nInst*slots : (2*nInst+1)*slots]
	bestCaps := capPool[(2*nInst+1)*slots : (2*nInst+2)*slots]

	var gen uint32
	bumpGen := func() uint32 {
		m.pikeGen++
		if m.pikeGen == 0 {
			clear(visited)
			m.pikeGen = 1
		}
		return m.pikeGen
	}

	addThread := func(entryPC int32, src []int, pos int, asserts uint8, dstBase int, dstPCs *[]int32) bool {
		if src == nil {
			for i := range workCaps {
				workCaps[i] = -1
			}
		} else {
			copy(workCaps, src)
		}
		stack := append(m.pikeStack[:0], pikeFrame{pc: entryPC})
		found := false
		for len(stack) > 0 {
			f := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if f.undo {
				workCaps[f.slot] = f.oldVal
				continue
			}
			pc := f.pc
			if visited[pc] == gen {
				continue
			}
			visited[pc] = gen
			inst := insts[pc]
			switch inst.op {
			case opFail:
			case opJmp:
				stack = append(stack, pikeFrame{pc: inst.out1})
			case opSplit:
				// Push out2 first so out1 (higher priority) is popped first.
				stack = append(stack, pikeFrame{pc: inst.out2}, pikeFrame{pc: inst.out1})
			case opBol, opEol, opWordStart, opWordEnd:
				if assertHolds(inst.op, asserts) {
					stack = append(stack, pikeFrame{pc: inst.out1})
				}
			case opGroupStart:
				sl := 2 * int(inst.arg-1)
				stack = append(stack,
					pikeFrame{undo: true, slot: int32(sl), oldVal: workCaps[sl]},
					pikeFrame{pc: inst.out1},
				)
				workCaps[sl] = pos
			case opGroupEnd:
				sl := 2*int(inst.arg-1) + 1
				stack = append(stack,
					pikeFrame{undo: true, slot: int32(sl), oldVal: workCaps[sl]},
					pikeFrame{pc: inst.out1},
				)
				workCaps[sl] = pos
			case opMatch:
				if pos == end {
					copy(bestCaps, workCaps)
					found = true
					stack = stack[:0]
				}
			case opLit, opAny, opClass:
				if pos < end {
					idx := len(*dstPCs)
					*dstPCs = append(*dstPCs, pc)
					copy(capPool[dstBase+idx*slots:dstBase+(idx+1)*slots], workCaps)
				}
			}
		}
		m.pikeStack = stack[:0]
		return found
	}

	gen = bumpGen()
	var asserts uint8
	if hasAsserts {
		asserts = assertsAt(in, start, hasWord)
	}
	matched := addThread(p.startPC, nil, start, asserts, curBase, &curPCs)

	for pos := start; !matched && pos < end; pos++ {
		if intr != nil {
			m.poll()
		}
		ch := in[pos]
		nextPCs = nextPCs[:0]
		gen = bumpGen()
		var nextAsserts uint8
		if hasAsserts {
			nextAsserts = assertsAt(in, pos+1, hasWord)
		}
		for i, pc := range curPCs {
			if p.matchChar(&insts[pc], ch) {
				src := capPool[curBase+i*slots : curBase+(i+1)*slots]
				if addThread(insts[pc].out1, src, pos+1, nextAsserts, nextBase, &nextPCs) {
					matched = true
					break
				}
			}
		}
		curPCs, nextPCs = nextPCs, curPCs
		curBase, nextBase = nextBase, curBase
	}
	m.activeCur = curPCs[:0]
	m.activeNext = nextPCs[:0]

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
