package ir

import "slices"

// DepGraph exposes data-dependency queries over one Function's IR. It is
// read-only analysis: building or querying it never changes the IR, and
// nothing in internal/compiler or internal/vm consumes it yet -- see the
// package doc in types.go.
type DepGraph struct {
	def map[Value]*Instruction // producing instruction for each Result; absent for Param/Undef
}

// BuildDepGraph indexes every instruction in fn by the Value it produces.
func BuildDepGraph(fn *Function) *DepGraph {
	dg := &DepGraph{def: map[Value]*Instruction{}}
	for _, blk := range fn.Blocks {
		for _, instr := range blk.Instrs {
			if instr.Result != Undef {
				dg.def[instr.Result] = instr
			}
		}
	}
	return dg
}

// DependsOn reports whether a's operands transitively include b's result.
func (dg *DepGraph) DependsOn(a, b *Instruction) bool {
	seen := map[Value]bool{}
	var walk func(v Value) bool
	walk = func(v Value) bool {
		if v == b.Result {
			return true
		}
		if seen[v] {
			return false
		}
		seen[v] = true
		def, ok := dg.def[v]
		if !ok {
			return false
		}
		return slices.ContainsFunc(def.Args, walk)
	}
	return slices.ContainsFunc(a.Args, walk)
}

// Independent reports whether two instructions share no data dependency in
// either direction -- the condition the project roadmap's batching example
// relies on: given
//
//	%1 = ADD x, y
//	%2 = ADD p, q
//	%3 = MUL %1, %2
//
// Independent(%1, %2) is true, and both DependsOn(%3, %1) and
// DependsOn(%3, %2) are true.
func (dg *DepGraph) Independent(a, b *Instruction) bool {
	if a == b {
		return false
	}
	return !dg.DependsOn(a, b) && !dg.DependsOn(b, a)
}

// IndependentGroups partitions a block's same-Op instructions into maximal
// mutually-independent sets -- candidate batches for a future batch
// executor (project roadmap Phase 4). Phase 1 only identifies these groups;
// nothing here changes how the block actually executes.
func (dg *DepGraph) IndependentGroups(blk *BasicBlock) map[Op][][]*Instruction {
	byOp := map[Op][]*Instruction{}
	for _, instr := range blk.Instrs {
		if instr.Result == Undef {
			continue
		}
		byOp[instr.Op] = append(byOp[instr.Op], instr)
	}

	out := map[Op][][]*Instruction{}
	for op, instrs := range byOp {
		used := make([]bool, len(instrs))
		var groups [][]*Instruction
		for i := range instrs {
			if used[i] {
				continue
			}
			group := []*Instruction{instrs[i]}
			used[i] = true
			for j := i + 1; j < len(instrs); j++ {
				if used[j] {
					continue
				}
				indep := true
				for _, g := range group {
					if !dg.Independent(g, instrs[j]) {
						indep = false
						break
					}
				}
				if indep {
					group = append(group, instrs[j])
					used[j] = true
				}
			}
			groups = append(groups, group)
		}
		out[op] = groups
	}
	return out
}
