package regex

type btOp uint8

const (
	btMatch btOp = iota
	btLit
	btAny
	btClass
	btBol
	btEol
	btWordStart
	btWordEnd
	btBackref
	btJmp
	btChoice
	btGroupStart
	btGroupEnd
	btStarPushPos
	btStarCheckPos
	btIntInit
	btIntLoop
	btIntNext
	btIntExit
)

type btInst struct {
	op   btOp
	arg  int32 // rune (folded if ic), class idx, group idx, target pc, or lo
	arg2 int32 // hi for btIntLoop; loopPC for btIntNext
	arg3 int32 // exitPC for btIntLoop
}

type btProg struct {
	insts   []btInst
	classes []compiledClass
	ic      bool
}

type btCompiler struct {
	insts   []btInst
	classes []compiledClass
	ic      bool
}

func (c *btCompiler) here() int32 { return int32(len(c.insts)) }

func (c *btCompiler) emit(inst btInst) int32 {
	pc := int32(len(c.insts))
	c.insts = append(c.insts, inst)
	return pc
}

func (c *btCompiler) compile(n node) {
	switch n := n.(type) {
	case emptyNode:
	case *litNode:
		r := n.r
		if c.ic {
			r = foldLower(r)
		}
		c.emit(btInst{op: btLit, arg: r})
	case anyNode:
		c.emit(btInst{op: btAny})
	case *classNode:
		idx := int32(len(c.classes))
		c.classes = append(c.classes, compileClass(n, c.ic))
		c.emit(btInst{op: btClass, arg: idx})
	case bolNode:
		c.emit(btInst{op: btBol})
	case eolNode:
		c.emit(btInst{op: btEol})
	case wordStartNode:
		c.emit(btInst{op: btWordStart})
	case wordEndNode:
		c.emit(btInst{op: btWordEnd})
	case *backrefNode:
		c.emit(btInst{op: btBackref, arg: int32(n.idx)})
	case *groupNode:
		c.emit(btInst{op: btGroupStart, arg: int32(n.idx)})
		c.compile(n.sub)
		c.emit(btInst{op: btGroupEnd, arg: int32(n.idx)})
	case *concatNode:
		for _, sub := range n.nodes {
			c.compile(sub)
		}
	case *altNode:
		if len(n.alts) == 0 {
			return
		}
		if len(n.alts) == 1 {
			c.compile(n.alts[0])
			return
		}
		jmps := make([]int32, 0, len(n.alts)-1)
		for i, a := range n.alts {
			if i < len(n.alts)-1 {
				ch := c.emit(btInst{op: btChoice})
				c.compile(a)
				j := c.emit(btInst{op: btJmp})
				jmps = append(jmps, j)
				c.insts[ch].arg = c.here()
			} else {
				c.compile(a)
			}
		}
		done := c.here()
		for _, j := range jmps {
			c.insts[j].arg = done
		}
	case *starNode:
		loopPC := c.here()
		ch := c.emit(btInst{op: btChoice})
		c.emit(btInst{op: btStarPushPos})
		c.compile(n.sub)
		c.emit(btInst{op: btStarCheckPos, arg: loopPC})
		c.insts[ch].arg = c.here()
	case *intervalNode:
		c.emit(btInst{op: btIntInit})
		loopPC := c.emit(btInst{op: btIntLoop, arg: int32(n.lo), arg2: int32(n.hi)})
		c.compile(n.sub)
		c.emit(btInst{op: btIntNext, arg: int32(n.lo), arg2: loopPC})
		exitPC := c.emit(btInst{op: btIntExit})
		c.insts[loopPC].arg3 = exitPC
	}
}

func compileBT(root node, ic bool) *btProg {
	c := &btCompiler{ic: ic}
	c.compile(root)
	c.emit(btInst{op: btMatch})
	return &btProg{
		insts:   c.insts,
		classes: c.classes,
		ic:      ic,
	}
}

type btFrameKind uint8

const (
	btFrameAlt btFrameKind = iota
	btFrameUndoCap
	btFramePopPos
	btFrameRestorePos
	btFramePopCnt
	btFrameRestoreCnt
	btFrameDecCnt
)

type btFrame struct {
	kind btFrameKind
	a    int32 // alt pc or cap slot
	b    int   // alt pos, old cap val, restored pos, or restored cnt
}

// execAt runs the iterative backtracking VM for a match starting strictly at s.
// It explores every way to match at s (recording the first walk reaching the
// longest end, stopping early if len(in) is reached) with zero Go recursion.
func (p *btProg) execAt(m *machine, s int, ngroups int) (Match, bool) {
	in := m.in
	n := len(in)
	insts := p.insts
	ic := p.ic
	intr := m.intr

	caps := m.caps
	for i := range caps {
		caps[i] = -1
	}
	caps[0] = s
	best := -1
	bestCaps := m.bestCaps

	frames := m.btFrames[:0]
	posStack := m.btPos[:0]
	cntStack := m.btCnt[:0]

	pc := int32(0)
	pos := s

	for {
		if intr != nil {
			m.poll()
		}
		inst := insts[pc]
		switch inst.op {
		case btMatch:
			if pos > best {
				best = pos
				copy(bestCaps, caps)
			}
			if pos == n {
				goto done
			}
			goto backtrack

		case btLit:
			if pos < n {
				ch := in[pos]
				if ic {
					ch = foldLower(ch)
				}
				if ch == inst.arg {
					pos++
					pc++
					continue
				}
			}
			goto backtrack

		case btAny:
			if pos < n {
				pos++
				pc++
				continue
			}
			goto backtrack

		case btClass:
			if pos < n && p.classes[inst.arg].match(in[pos], ic) {
				pos++
				pc++
				continue
			}
			goto backtrack

		case btBol:
			if pos == 0 {
				pc++
				continue
			}
			goto backtrack

		case btEol:
			if pos == n {
				pc++
				continue
			}
			goto backtrack

		case btWordStart:
			cur := pos < n && isWordRune(in[pos])
			prev := pos > 0 && isWordRune(in[pos-1])
			if cur && !prev {
				pc++
				continue
			}
			goto backtrack

		case btWordEnd:
			prev := pos > 0 && isWordRune(in[pos-1])
			cur := pos < n && isWordRune(in[pos])
			if prev && !cur {
				pc++
				continue
			}
			goto backtrack

		case btBackref:
			idx := int(inst.arg)
			if 2*idx+1 >= len(caps) {
				goto backtrack
			}
			gs, ge := caps[2*idx], caps[2*idx+1]
			if gs < 0 || ge < 0 {
				goto backtrack
			}
			length := ge - gs
			if pos+length > n {
				goto backtrack
			}
			// The captured text is compared exactly, even under ic: nvi's
			// Spencer regex compares a back-reference with memcmp
			// (regex/engine.c backref, OBACK_), so with ignorecase
			// \(d\)\1 matches "dd" and "DD" but not "Dd" (D484).
			ok := true
			for i := 0; i < length; i++ {
				if in[pos+i] != in[gs+i] {
					ok = false
					break
				}
			}
			if !ok {
				goto backtrack
			}
			pos += length
			pc++
			continue

		case btJmp:
			pc = inst.arg
			continue

		case btChoice:
			frames = append(frames, btFrame{kind: btFrameAlt, a: inst.arg, b: pos})
			pc++
			continue

		case btGroupStart:
			sl := 2 * int32(inst.arg)
			frames = append(frames, btFrame{kind: btFrameUndoCap, a: sl, b: caps[sl]})
			caps[sl] = pos
			pc++
			continue

		case btGroupEnd:
			sl := 2*int32(inst.arg) + 1
			frames = append(frames, btFrame{kind: btFrameUndoCap, a: sl, b: caps[sl]})
			caps[sl] = pos
			pc++
			continue

		case btStarPushPos:
			posStack = append(posStack, pos)
			frames = append(frames, btFrame{kind: btFramePopPos})
			pc++
			continue

		case btStarCheckPos:
			prev := posStack[len(posStack)-1]
			if pos == prev {
				goto backtrack
			}
			posStack = posStack[:len(posStack)-1]
			frames = append(frames, btFrame{kind: btFrameRestorePos, b: prev})
			pc = inst.arg
			continue

		case btIntInit:
			cntStack = append(cntStack, 0)
			frames = append(frames, btFrame{kind: btFramePopCnt})
			pc++
			continue

		case btIntLoop:
			lo := int(inst.arg)
			hi := int(inst.arg2)
			exitPC := inst.arg3
			cnt := cntStack[len(cntStack)-1]
			if hi != -1 && cnt == hi {
				// Reached upper bound; exit directly (popping count via btIntExit).
				pc = exitPC
				continue
			}
			if cnt >= lo {
				frames = append(frames, btFrame{kind: btFrameAlt, a: exitPC, b: pos})
			}
			posStack = append(posStack, pos)
			frames = append(frames, btFrame{kind: btFramePopPos})
			pc++
			continue

		case btIntNext:
			lo := int(inst.arg)
			loopPC := inst.arg2
			prev := posStack[len(posStack)-1]
			cnt := cntStack[len(cntStack)-1]
			if pos == prev && cnt >= lo {
				goto backtrack
			}
			posStack = posStack[:len(posStack)-1]
			frames = append(frames, btFrame{kind: btFrameRestorePos, b: prev})
			cntStack[len(cntStack)-1] = cnt + 1
			frames = append(frames, btFrame{kind: btFrameDecCnt})
			pc = loopPC
			continue

		case btIntExit:
			cnt := cntStack[len(cntStack)-1]
			cntStack = cntStack[:len(cntStack)-1]
			frames = append(frames, btFrame{kind: btFrameRestoreCnt, b: cnt})
			pc++
			continue
		}

	backtrack:
		for len(frames) > 0 {
			f := frames[len(frames)-1]
			frames = frames[:len(frames)-1]
			switch f.kind {
			case btFrameAlt:
				pc = f.a
				pos = f.b
				goto nextInst
			case btFrameUndoCap:
				caps[f.a] = f.b
			case btFramePopPos:
				posStack = posStack[:len(posStack)-1]
			case btFrameRestorePos:
				posStack = append(posStack, f.b)
			case btFramePopCnt:
				cntStack = cntStack[:len(cntStack)-1]
			case btFrameRestoreCnt:
				cntStack = append(cntStack, f.b)
			case btFrameDecCnt:
				cntStack[len(cntStack)-1]--
			}
		}
		break

	nextInst:
	}

done:
	m.btFrames = frames[:0]
	m.btPos = posStack[:0]
	m.btCnt = cntStack[:0]

	if best < 0 {
		return Match{}, false
	}
	groups := make([][2]int, ngroups+1)
	groups[0] = [2]int{s, best}
	for g := 1; g <= ngroups; g++ {
		groups[g] = [2]int{bestCaps[2*g], bestCaps[2*g+1]}
	}
	return Match{Start: s, End: best, Groups: groups}, true
}
