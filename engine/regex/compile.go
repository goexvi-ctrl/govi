package regex

import "unicode"

// maxNFAInsts bounds the number of compacted instructions we expand into the
// flat state-set NFA. Patterns that exceed this cap (such as deeply nested
// counted repeats) are compiled to the counter-based NFA (countnfa.go) instead
// of falling back to the backtracker.
const maxNFAInsts = 8192

// rawNFALimit caps pre-compaction instruction emission before jump-threading
// removes temporary skip and landing jumps.
const rawNFALimit = 3 * maxNFAInsts

type opCode uint8

const (
	opMatch opCode = iota
	opLit
	opAny
	opClass
	opBol
	opEol
	opWordStart
	opWordEnd
	opSplit
	opJmp
	opGroupStart
	opGroupEnd
	opFail
)

const (
	assertBol uint8 = 1 << iota
	assertEol
	assertWordStart
	assertWordEnd
)

type nfaInst struct {
	op   opCode
	arg  int32 // folded rune for opLit, class index for opClass, 1-based group for opGroup*
	out1 int32 // primary next pc
	out2 int32 // secondary next pc (opSplit only)
}

type compiledClass struct {
	ascii [2]uint64 // precomputed match bitmap for ASCII 0..127 (incorporates neg and ic)
	neg   bool
	pred  func(rune) bool
}

func compileClass(n *classNode, ic bool) compiledClass {
	cc := compiledClass{neg: n.neg, pred: n.pred}
	for r := rune(0); r < 128; r++ {
		matched := n.pred(r)
		if ic && !matched {
			matched = n.pred(unicode.ToLower(r)) || n.pred(unicode.ToUpper(r))
		}
		if matched != n.neg {
			cc.ascii[r>>6] |= 1 << (uint(r) & 63)
		}
	}
	return cc
}

func (c *compiledClass) match(ch rune, ic bool) bool {
	if uint32(ch) < 128 {
		return (c.ascii[ch>>6] & (1 << (uint(ch) & 63))) != 0
	}
	matched := c.pred(ch)
	if ic && !matched {
		matched = c.pred(unicode.ToLower(ch)) || c.pred(unicode.ToUpper(ch))
	}
	return matched != c.neg
}

// foldLower matches unicode.ToLower with an inline ASCII fast path.
func foldLower(r rune) rune {
	if uint32(r) < 128 {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}
	return unicode.ToLower(r)
}

// nfaProg is a compiled NFA bytecode program for backreference-free patterns
// (and over-approximating prescreens of patterns with backreferences).
type nfaProg struct {
	insts      []nfaInst
	classes    []compiledClass
	startPC    int32
	matchPC    int32
	ic         bool
	hasAsserts bool
	hasWord    bool

	// Small-NFA (len(insts) <= 64) precomputed bitmask tables.
	small       bool
	fresh       uint64   // pure-epsilon closure of startPC
	matchBit    uint64   // 1 << matchPC
	assertMask  uint64   // bits of assertion instructions (opBol..opWordEnd)
	consumeMask uint64   // bits of consuming instructions (opLit, opAny, opClass)
	eps0        []uint64 // eps0[pc] = pure-epsilon closure starting at pc
	stepEps     []uint64 // stepEps[pc] = eps0[insts[pc].out1] for fast per-char step

	// Large-NFA (len(insts) > 64) word count.
	words int
}

func (p *nfaProg) matchChar(inst *nfaInst, ch rune) bool {
	switch inst.op {
	case opLit:
		if p.ic {
			return foldLower(ch) == inst.arg
		}
		return ch == inst.arg
	case opAny:
		return true
	case opClass:
		return p.classes[inst.arg].match(ch, p.ic)
	}
	return false
}

func hasBackref(n node) bool {
	switch n := n.(type) {
	case *backrefNode:
		return true
	case *concatNode:
		for _, c := range n.nodes {
			if hasBackref(c) {
				return true
			}
		}
	case *altNode:
		for _, a := range n.alts {
			if hasBackref(a) {
				return true
			}
		}
	case *starNode:
		return hasBackref(n.sub)
	case *intervalNode:
		return hasBackref(n.sub)
	case *groupNode:
		return hasBackref(n.sub)
	}
	return false
}

func nullable(n node) bool {
	switch n := n.(type) {
	case emptyNode, bolNode, eolNode, wordStartNode, wordEndNode:
		return true
	case *litNode, anyNode, *classNode:
		return false
	case *starNode:
		return true
	case *intervalNode:
		return n.lo == 0 || nullable(n.sub)
	case *groupNode:
		return nullable(n.sub)
	case *concatNode:
		for _, c := range n.nodes {
			if !nullable(c) {
				return false
			}
		}
		return true
	case *altNode:
		for _, a := range n.alts {
			if nullable(a) {
				return true
			}
		}
		return false
	}
	return false
}

type nfaCompiler struct {
	insts    []nfaInst
	classes  []compiledClass
	ic       bool
	failPC   int32
	overflow bool
}

func (c *nfaCompiler) here() int32 { return int32(len(c.insts)) }

func (c *nfaCompiler) emit(op opCode, arg, out1, out2 int32) int32 {
	if len(c.insts) >= rawNFALimit {
		c.overflow = true
		return 0
	}
	pc := int32(len(c.insts))
	c.insts = append(c.insts, nfaInst{op: op, arg: arg, out1: out1, out2: out2})
	return pc
}

func (c *nfaCompiler) addClass(n *classNode) int32 {
	idx := int32(len(c.classes))
	c.classes = append(c.classes, compileClass(n, c.ic))
	return idx
}

// emitNormal compiles n so that matching paths fall through to c.here().
func (c *nfaCompiler) emitNormal(n node) {
	if c.overflow {
		return
	}
	switch n := n.(type) {
	case emptyNode:
		// zero-width no-op
	case *litNode:
		r := n.r
		if c.ic {
			r = foldLower(r)
		}
		c.emit(opLit, r, c.here()+1, 0)
	case anyNode:
		c.emit(opAny, 0, c.here()+1, 0)
	case *classNode:
		idx := c.addClass(n)
		c.emit(opClass, idx, c.here()+1, 0)
	case bolNode:
		c.emit(opBol, 0, c.here()+1, 0)
	case eolNode:
		c.emit(opEol, 0, c.here()+1, 0)
	case wordStartNode:
		c.emit(opWordStart, 0, c.here()+1, 0)
	case wordEndNode:
		c.emit(opWordEnd, 0, c.here()+1, 0)
	case *groupNode:
		c.emit(opGroupStart, int32(n.idx), c.here()+1, 0)
		c.emitNormal(n.sub)
		c.emit(opGroupEnd, int32(n.idx), c.here()+1, 0)
	case *concatNode:
		for _, sub := range n.nodes {
			c.emitNormal(sub)
			if c.overflow {
				return
			}
		}
	case *altNode:
		if len(n.alts) == 0 {
			return
		}
		if len(n.alts) == 1 {
			c.emitNormal(n.alts[0])
			return
		}
		jmps := make([]int32, 0, len(n.alts)-1)
		for i, a := range n.alts {
			if i < len(n.alts)-1 {
				sp := c.emit(opSplit, 0, 0, 0)
				if c.overflow {
					return
				}
				c.insts[sp].out1 = c.here()
				c.emitNormal(a)
				if c.overflow {
					return
				}
				j := c.emit(opJmp, 0, 0, 0)
				if c.overflow {
					return
				}
				jmps = append(jmps, j)
				c.insts[sp].out2 = c.here()
			} else {
				c.emitNormal(a)
			}
		}
		done := c.here()
		for _, j := range jmps {
			c.insts[j].out1 = done
		}
	case *starNode:
		// Greedy 0 or more non-empty repetitions of n.sub.
		loopPC := c.emit(opSplit, 0, 0, 0)
		if c.overflow {
			return
		}
		c.insts[loopPC].out1 = c.here()
		c.emitZeroChain(n.sub, loopPC, c.failPC)
		if c.overflow {
			return
		}
		c.insts[loopPC].out2 = c.here()
	case *intervalNode:
		for i := 0; i < n.lo; i++ {
			c.emitNormal(n.sub)
			if c.overflow {
				return
			}
		}
		if n.hi == -1 {
			loopPC := c.emit(opSplit, 0, 0, 0)
			if c.overflow {
				return
			}
			c.insts[loopPC].out1 = c.here()
			c.emitZeroChain(n.sub, loopPC, c.failPC)
			if c.overflow {
				return
			}
			c.insts[loopPC].out2 = c.here()
			return
		}
		opt := n.hi - n.lo
		if opt <= 0 {
			return
		}
		splits := make([]int32, 0, opt)
		for i := 0; i < opt; i++ {
			sp := c.emit(opSplit, 0, 0, 0)
			if c.overflow {
				return
			}
			splits = append(splits, sp)
			c.insts[sp].out1 = c.here()
			c.emitNonEmpty(n.sub)
			if c.overflow {
				return
			}
		}
		done := c.here()
		for _, sp := range splits {
			c.insts[sp].out2 = done
		}
	}
}

// emitNonEmpty compiles n restricted to matches that consume >= 1 rune,
// falling through to c.here().
func (c *nfaCompiler) emitNonEmpty(n node) {
	if c.overflow {
		return
	}
	if !nullable(n) {
		c.emitNormal(n)
		return
	}
	c.emitZeroChainToHere(n)
}

// emitZeroChainToHere emits non-empty n so all non-empty exits land at c.here()
// after this call returns.
func (c *nfaCompiler) emitZeroChainToHere(n node) {
	// emitZeroChain needs its landing PC before the body is emitted, so the
	// body is preceded by a landing pad that is patched afterwards:
	//   jmp L_start
	// L_land:
	//   jmp L_done   (patched to c.here() at the end)
	// L_start:
	//   emitZeroChain(n, L_land, failPC)
	// L_done:
	// That adds only 2 trivial jumps (collapsed by eps0 and trivial in PikeVM)
	// and never requires tracking patch lists across recursive calls.
	skip := c.emit(opJmp, 0, 0, 0)
	land := c.emit(opJmp, 0, 0, 0)
	if c.overflow {
		return
	}
	c.insts[skip].out1 = c.here()
	c.emitZeroChain(n, land, c.failPC)
	if c.overflow {
		return
	}
	c.insts[land].out1 = c.here()
}

// emitZeroChain compiles n starting in zero-consumed mode:
//   - any path that consumes >= 1 rune jumps to posNextPC
//   - any path that consumes 0 runes jumps to zeroNextPC
//
// Exact DFS priority order of the AST is preserved.
func (c *nfaCompiler) emitZeroChain(n node, posNextPC, zeroNextPC int32) {
	if c.overflow {
		return
	}
	if !nullable(n) {
		c.emitNormal(n)
		c.emit(opJmp, 0, posNextPC, 0)
		return
	}
	switch n := n.(type) {
	case emptyNode:
		c.emit(opJmp, 0, zeroNextPC, 0)
	case bolNode:
		c.emit(opBol, 0, zeroNextPC, 0)
	case eolNode:
		c.emit(opEol, 0, zeroNextPC, 0)
	case wordStartNode:
		c.emit(opWordStart, 0, zeroNextPC, 0)
	case wordEndNode:
		c.emit(opWordEnd, 0, zeroNextPC, 0)
	case *groupNode:
		c.emit(opGroupStart, int32(n.idx), c.here()+1, 0)
		if c.overflow {
			return
		}
		skip := c.emit(opJmp, 0, 0, 0)
		posEnd := c.emit(opGroupEnd, int32(n.idx), posNextPC, 0)
		zeroEnd := c.failPC
		if zeroNextPC != c.failPC {
			zeroEnd = c.emit(opGroupEnd, int32(n.idx), zeroNextPC, 0)
		}
		if c.overflow {
			return
		}
		c.insts[skip].out1 = c.here()
		c.emitZeroChain(n.sub, posEnd, zeroEnd)
	case *altNode:
		if len(n.alts) == 0 {
			c.emit(opJmp, 0, zeroNextPC, 0)
			return
		}
		for i, a := range n.alts {
			if i < len(n.alts)-1 {
				sp := c.emit(opSplit, 0, 0, 0)
				if c.overflow {
					return
				}
				c.insts[sp].out1 = c.here()
				c.emitZeroChain(a, posNextPC, zeroNextPC)
				if c.overflow {
					return
				}
				c.insts[sp].out2 = c.here()
			} else {
				c.emitZeroChain(a, posNextPC, zeroNextPC)
			}
		}
	case *starNode:
		// Greedy: try >= 1 non-empty iteration first (entering posNextPC),
		// else 0 iterations (entering zeroNextPC).
		if zeroNextPC == c.failPC {
			// Must match >= 1 non-empty iteration.
			bodyPC := c.here()
			skip := c.emit(opJmp, 0, 0, 0)
			loopPC := c.emit(opSplit, 0, 0, posNextPC)
			if c.overflow {
				return
			}
			bodyPC = c.here()
			c.insts[skip].out1 = bodyPC
			c.insts[loopPC].out1 = bodyPC
			c.emitZeroChain(n.sub, loopPC, c.failPC)
			return
		}
		sp := c.emit(opSplit, 0, 0, zeroNextPC)
		loopPC := c.emit(opSplit, 0, 0, posNextPC)
		if c.overflow {
			return
		}
		bodyPC := c.here()
		c.insts[sp].out1 = bodyPC
		c.insts[loopPC].out1 = bodyPC
		c.emitZeroChain(n.sub, loopPC, c.failPC)
	case *intervalNode:
		if n.lo == 0 {
			if n.hi == -1 {
				c.emitZeroChain(&starNode{sub: n.sub}, posNextPC, zeroNextPC)
				return
			}
			if n.hi <= 0 {
				c.emit(opJmp, 0, zeroNextPC, 0)
				return
			}
			// 1..hi non-empty iterations (greedy) -> posNextPC; else 0 iters -> zeroNextPC.
			var sp int32 = -1
			if zeroNextPC != c.failPC {
				sp = c.emit(opSplit, 0, 0, zeroNextPC)
				if c.overflow {
					return
				}
				c.insts[sp].out1 = c.here()
			}
			// First iteration is mandatory non-empty.
			c.emitNonEmpty(n.sub)
			if c.overflow {
				return
			}
			// Remaining hi-1 iterations are optional non-empty.
			for i := 1; i < n.hi; i++ {
				optSp := c.emit(opSplit, 0, 0, posNextPC)
				if c.overflow {
					return
				}
				c.insts[optSp].out1 = c.here()
				c.emitNonEmpty(n.sub)
				if c.overflow {
					return
				}
			}
			c.emit(opJmp, 0, posNextPC, 0)
			return
		}
		// lo >= 1 and nullable(n.sub): expand as lo mandatory copies plus optional tail.
		items := make([]node, 0, n.lo+1)
		for i := 0; i < n.lo; i++ {
			items = append(items, n.sub)
		}
		if n.hi == -1 {
			items = append(items, &starNode{sub: n.sub})
		} else if n.hi > n.lo {
			items = append(items, &intervalNode{sub: n.sub, lo: 0, hi: n.hi - n.lo})
		}
		c.emitZeroChainConcat(items, posNextPC, zeroNextPC)
	case *concatNode:
		c.emitZeroChainConcat(n.nodes, posNextPC, zeroNextPC)
	}
}

// shareableNonEmpty reports whether emitNormal(n) starts with an opSplit whose
// out1 enters a non-empty >=1-iteration body that shares the same posTrack exit.
// When wrapped in one or more capturing groups, groupIdxs lists them outermost
// first.
func shareableNonEmpty(n node) (ok bool, groupIdxs []int32) {
	for {
		switch x := n.(type) {
		case *groupNode:
			groupIdxs = append(groupIdxs, int32(x.idx))
			n = x.sub
		case *starNode:
			return !nullable(x.sub), groupIdxs
		case *intervalNode:
			return x.lo == 0 && x.hi != 0 && !nullable(x.sub), groupIdxs
		default:
			return false, nil
		}
	}
}

func (c *nfaCompiler) emitZeroChainConcat(nodes []node, posNextPC, zeroNextPC int32) {
	k := len(nodes)
	if k == 0 {
		c.emit(opJmp, 0, zeroNextPC, 0)
		return
	}
	if k == 1 {
		c.emitZeroChain(nodes[0], posNextPC, zeroNextPC)
		return
	}
	// Jump over the shared posTrack for nodes[1..k-1] so we know posPC[1..k].
	skip := c.emit(opJmp, 0, 0, 0)
	if c.overflow {
		return
	}
	posPC := make([]int32, k+1)
	// For each nodes[i] (i >= 1) that is a 0-or-more or 0..hi repeat of a
	// non-nullable body (optionally wrapped in groups), nonEmptyPC[i] records
	// the body entry inside posTrack so zeroTrack can jump directly into it
	// without duplicating the repeat.
	nonEmptyPC := make([]int32, k)
	nonEmptyGroups := make([][]int32, k)
	for i := 1; i < k; i++ {
		posPC[i] = c.here()
		shareOK, gIdxs := shareableNonEmpty(nodes[i])
		c.emitNormal(nodes[i])
		if c.overflow {
			return
		}
		if shareOK {
			// emitNormal emitted len(gIdxs) opGroupStart instructions followed
			// by the leading opSplit whose out1 is the non-empty body entry.
			spPC := posPC[i] + int32(len(gIdxs))
			if int(spPC) < len(c.insts) && c.insts[spPC].op == opSplit {
				nonEmptyPC[i] = c.insts[spPC].out1
				nonEmptyGroups[i] = gIdxs
			}
		}
	}
	c.emit(opJmp, 0, posNextPC, 0)
	posPC[k] = posNextPC
	if c.overflow {
		return
	}
	c.insts[skip].out1 = c.here()

	// Emit zeroTrack for nodes[0..k-1]: each i transitions to posPC[i+1] on
	// consuming >= 1 rune, or to zeroPC[i+1] on consuming 0 runes.
	for i := 0; i < k; i++ {
		var zTarget int32
		var landZ int32 = -1
		if i < k-1 {
			skipZ := c.emit(opJmp, 0, 0, 0)
			landZ = c.emit(opJmp, 0, 0, 0)
			if c.overflow {
				return
			}
			c.insts[skipZ].out1 = c.here()
			zTarget = landZ
		} else {
			zTarget = zeroNextPC
		}

		if i >= 1 && nonEmptyPC[i] != 0 {
			gIdxs := nonEmptyGroups[i]
			for _, g := range gIdxs {
				c.emit(opGroupStart, g, c.here()+1, 0)
			}
			if zTarget == c.failPC {
				c.emit(opJmp, 0, nonEmptyPC[i], 0)
			} else if len(gIdxs) == 0 {
				c.emit(opSplit, 0, nonEmptyPC[i], zTarget)
			} else {
				sp := c.emit(opSplit, 0, nonEmptyPC[i], 0)
				if c.overflow {
					return
				}
				c.insts[sp].out2 = c.here()
				for j := len(gIdxs) - 1; j >= 0; j-- {
					c.emit(opGroupEnd, gIdxs[j], c.here()+1, 0)
				}
				c.emit(opJmp, 0, zTarget, 0)
			}
		} else {
			c.emitZeroChain(nodes[i], posPC[i+1], zTarget)
		}
		if c.overflow {
			return
		}
		if landZ >= 0 {
			c.insts[landZ].out1 = c.here()
		}
	}
}

// compactInsts threads all opJmp chains, simplifies splits with an opFail
// branch, and packs only reachable instructions into a dense slice.
func compactInsts(insts []nfaInst, startPC, matchPC, failPC int32) ([]nfaInst, int32, int32) {
	n := len(insts)
	resolved := make([]int32, n)
	path := make([]int32, 0, 32)

	resolveAll := func() {
		for i := range resolved {
			resolved[i] = -1
		}
		for i := 0; i < n; i++ {
			if resolved[i] != -1 {
				continue
			}
			if insts[i].op != opJmp {
				resolved[i] = int32(i)
				continue
			}
			path = path[:0]
			cur := int32(i)
			var target int32
			for {
				if resolved[cur] >= 0 {
					target = resolved[cur]
					break
				}
				if resolved[cur] == -2 {
					target = failPC
					break
				}
				if insts[cur].op != opJmp {
					target = cur
					resolved[cur] = cur
					break
				}
				resolved[cur] = -2
				path = append(path, cur)
				cur = insts[cur].out1
			}
			for _, p := range path {
				resolved[p] = target
			}
		}
	}

	// Iteratively thread jumps and fold splits that have a failing arm.
	for {
		resolveAll()
		changed := false
		for i := range insts {
			if insts[i].op != opSplit {
				continue
			}
			o1 := resolved[insts[i].out1]
			o2 := resolved[insts[i].out2]
			f1 := insts[o1].op == opFail
			f2 := insts[o2].op == opFail
			if f1 && f2 {
				insts[i] = nfaInst{op: opFail}
				changed = true
			} else if f1 {
				insts[i] = nfaInst{op: opJmp, out1: o2}
				changed = true
			} else if f2 {
				insts[i] = nfaInst{op: opJmp, out1: o1}
				changed = true
			} else if o1 == o2 {
				insts[i] = nfaInst{op: opJmp, out1: o1}
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	// Collect reachable instructions from resolved[startPC] in DFS order.
	oldToNew := make([]int32, n)
	for i := range oldToNew {
		oldToNew[i] = -1
	}
	order := make([]int32, 0, n)
	stack := make([]int32, 0, 64)
	root := resolved[startPC]
	stack = append(stack, root)
	for len(stack) > 0 {
		pc := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if oldToNew[pc] >= 0 {
			continue
		}
		oldToNew[pc] = int32(len(order))
		order = append(order, pc)
		inst := insts[pc]
		switch inst.op {
		case opFail, opMatch:
		case opSplit:
			stack = append(stack, resolved[inst.out2], resolved[inst.out1])
		default:
			stack = append(stack, resolved[inst.out1])
		}
	}

	out := make([]nfaInst, len(order))
	for newPC, oldPC := range order {
		inst := insts[oldPC]
		switch inst.op {
		case opFail, opMatch:
		case opSplit:
			inst.out1 = oldToNew[resolved[inst.out1]]
			inst.out2 = oldToNew[resolved[inst.out2]]
		default:
			inst.out1 = oldToNew[resolved[inst.out1]]
		}
		out[newPC] = inst
	}

	newMatch := oldToNew[matchPC]
	if newMatch < 0 {
		newMatch = int32(len(out))
		out = append(out, nfaInst{op: opMatch})
	}
	return out, oldToNew[root], newMatch
}

// minNFAConsume returns a guaranteed lower bound on the number of consuming
// instructions in the compacted flat NFA for n, capped at limit. If it exceeds
// maxNFAInsts, compileNFA can reject without allocating any expansion buffer.
func minNFAConsume(n node, limit int) int {
	switch n := n.(type) {
	case *litNode, anyNode, *classNode:
		return 1
	case *groupNode:
		return minNFAConsume(n.sub, limit)
	case *concatNode:
		total := 0
		for _, c := range n.nodes {
			total += minNFAConsume(c, limit-total)
			if total >= limit {
				return limit
			}
		}
		return total
	case *altNode:
		total := 0
		for _, a := range n.alts {
			total += minNFAConsume(a, limit-total)
			if total >= limit {
				return limit
			}
		}
		return total
	case *starNode:
		return minNFAConsume(n.sub, limit)
	case *intervalNode:
		sub := minNFAConsume(n.sub, limit)
		if sub == 0 {
			return 0
		}
		copies := n.hi
		if copies < 0 {
			copies = n.lo + 1
		}
		if copies == 0 {
			return 0
		}
		if copies >= limit || sub > limit/copies {
			return limit
		}
		return copies * sub
	}
	return 0
}

// compileNFA compiles a backreference-free AST into an nfaProg.
// Returns (nil, false) if expansion exceeds maxNFAInsts.
func compileNFA(root node, ic bool) (*nfaProg, bool) {
	if minNFAConsume(root, maxNFAInsts+1) > maxNFAInsts {
		return nil, false
	}
	c := &nfaCompiler{ic: ic}
	// Reserve PC 0 as the shared opFail instruction.
	c.failPC = c.emit(opFail, 0, 0, 0)
	startPC := c.here()
	c.emitNormal(root)
	if c.overflow {
		return nil, false
	}
	matchPC := c.emit(opMatch, 0, 0, 0)
	if c.overflow {
		return nil, false
	}
	insts, startPC, matchPC := compactInsts(c.insts, startPC, matchPC, c.failPC)
	if len(insts) > maxNFAInsts {
		return nil, false
	}
	p := &nfaProg{
		insts:   insts,
		classes: c.classes,
		startPC: startPC,
		matchPC: matchPC,
		ic:      ic,
	}
	p.finalize()
	return p, true
}

func (p *nfaProg) finalize() {
	n := len(p.insts)
	for i := range p.insts {
		switch p.insts[i].op {
		case opBol, opEol:
			p.hasAsserts = true
		case opWordStart, opWordEnd:
			p.hasAsserts = true
			p.hasWord = true
		}
	}
	if n <= 64 {
		p.small = true
		p.matchBit = uint64(1) << uint(p.matchPC)
		for i := range p.insts {
			bit := uint64(1) << uint(i)
			switch p.insts[i].op {
			case opBol, opEol, opWordStart, opWordEnd:
				p.assertMask |= bit
			case opLit, opAny, opClass:
				p.consumeMask |= bit
			}
		}
		p.eps0 = make([]uint64, n)
		for i := 0; i < n; i++ {
			p.eps0[i] = p.computeEps0(int32(i))
		}
		p.stepEps = make([]uint64, n)
		for i := 0; i < n; i++ {
			if out1 := p.insts[i].out1; int(out1) < n {
				p.stepEps[i] = p.eps0[out1]
			}
		}
		p.fresh = p.eps0[p.startPC]
	} else {
		p.words = (n + 63) / 64
	}
}

// computeEps0 returns the bitmask of all stopping states (consuming, assertion,
// or opMatch) reachable from pc via pure epsilon transitions (opJmp, opSplit,
// opGroupStart, opGroupEnd).
func (p *nfaProg) computeEps0(start int32) uint64 {
	var visited, result uint64
	// Each split pops one entry and pushes two, so with at most 64
	// instructions (at most 63 splits) the stack never exceeds 64; the
	// extra room is slack.
	var stack [128]int32
	top := 0
	stack[top] = start
	top++
	for top > 0 {
		top--
		pc := stack[top]
		bit := uint64(1) << uint(pc)
		if visited&bit != 0 {
			continue
		}
		visited |= bit
		inst := p.insts[pc]
		switch inst.op {
		case opFail:
		case opJmp, opGroupStart, opGroupEnd:
			stack[top] = inst.out1
			top++
		case opSplit:
			stack[top] = inst.out2
			top++
			stack[top] = inst.out1
			top++
		default:
			// opLit, opAny, opClass, opBol, opEol, opWordStart, opWordEnd, opMatch
			result |= bit
		}
	}
	return result
}

// compilePrescreenNFA builds an over-approximating NFA for a pattern containing
// backreferences by replacing each \i with a conservative approximation of
// group i (anchors stripped, or .* if group i itself contains backrefs or is
// missing). Any string matched by the real pattern is guaranteed to match the
// prescreen NFA, so a miss or coldp bound from fast() is 100% sound.
func compilePrescreenNFA(root node, ic bool) *nfaProg {
	groups := make(map[int]node)
	collectGroups(root, groups)
	approx := replaceBackrefs(root, groups, 0, ic)
	p, ok := compileNFA(approx, ic)
	if !ok {
		return nil
	}
	return p
}

func collectGroups(n node, groups map[int]node) {
	switch n := n.(type) {
	case *groupNode:
		groups[n.idx] = n.sub
		collectGroups(n.sub, groups)
	case *concatNode:
		for _, c := range n.nodes {
			collectGroups(c, groups)
		}
	case *altNode:
		for _, a := range n.alts {
			collectGroups(a, groups)
		}
	case *starNode:
		collectGroups(n.sub, groups)
	case *intervalNode:
		collectGroups(n.sub, groups)
	}
}

// Under ic a back-reference compares through unicode.ToLower, which matches
// text a bracket class does not: the Kelvin sign U+212A lowercases to 'k' but
// does not uppercase back to 'K', so \([K]\)\1 matches "K\u212a" while [K][K]
// would not.  Classes inside a substituted copy therefore become '.', which
// keeps the prescreen an over-approximation.  Literals compare the same way
// as the back-reference and stay.
func replaceBackrefs(n node, groups map[int]node, depth int, ic bool) node {
	switch n := n.(type) {
	case *backrefNode:
		if depth >= 3 {
			return &starNode{sub: anyNode{}}
		}
		sub, ok := groups[n.idx]
		if !ok {
			return &starNode{sub: anyNode{}}
		}
		return stripAnchorsAndGroups(replaceBackrefs(sub, groups, depth+1, ic), ic)
	case *groupNode:
		return replaceBackrefs(n.sub, groups, depth, ic)
	case *concatNode:
		out := make([]node, len(n.nodes))
		for i, c := range n.nodes {
			out[i] = replaceBackrefs(c, groups, depth, ic)
		}
		return &concatNode{nodes: out}
	case *altNode:
		out := make([]node, len(n.alts))
		for i, a := range n.alts {
			out[i] = replaceBackrefs(a, groups, depth, ic)
		}
		return &altNode{alts: out}
	case *starNode:
		return &starNode{sub: replaceBackrefs(n.sub, groups, depth, ic)}
	case *intervalNode:
		return &intervalNode{sub: replaceBackrefs(n.sub, groups, depth, ic), lo: n.lo, hi: n.hi}
	default:
		return n
	}
}

// stripAnchorsAndGroups turns the copy of a group substituted for a
// back-reference into a plain over-approximation: no anchors, no captures,
// and under ic no classes (see replaceBackrefs).
func stripAnchorsAndGroups(n node, ic bool) node {
	switch n := n.(type) {
	case bolNode, eolNode, wordStartNode, wordEndNode:
		return emptyNode{}
	case *classNode:
		if ic {
			return anyNode{}
		}
		return n
	case *groupNode:
		return stripAnchorsAndGroups(n.sub, ic)
	case *concatNode:
		out := make([]node, len(n.nodes))
		for i, c := range n.nodes {
			out[i] = stripAnchorsAndGroups(c, ic)
		}
		return &concatNode{nodes: out}
	case *altNode:
		out := make([]node, len(n.alts))
		for i, a := range n.alts {
			out[i] = stripAnchorsAndGroups(a, ic)
		}
		return &altNode{alts: out}
	case *starNode:
		return &starNode{sub: stripAnchorsAndGroups(n.sub, ic)}
	case *intervalNode:
		return &intervalNode{sub: stripAnchorsAndGroups(n.sub, ic), lo: n.lo, hi: n.hi}
	default:
		return n
	}
}
