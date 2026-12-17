package ir

import (
	"fmt"
	"strings"
)

var opNames = map[Op]string{
	OpConst: "CONST", OpLoadGlobal: "LOAD_GLOBAL", OpStoreGlobal: "STORE_GLOBAL",
	OpAdd: "ADD", OpSub: "SUB", OpMul: "MUL", OpDiv: "DIV", OpMod: "MOD",
	OpNeg: "NEG", OpNot: "NOT",
	OpEq: "EQ", OpNeq: "NEQ", OpLt: "LT", OpGt: "GT", OpLe: "LE", OpGe: "GE",
	OpBuildList: "BUILD_LIST", OpBuildDict: "BUILD_DICT",
	OpGetIndex: "GET_INDEX", OpSetIndex: "SET_INDEX", OpGetAttr: "GET_ATTR",
	OpCall: "CALL", OpSpawn: "SPAWN", OpMakeFunction: "MAKE_FUNCTION",
	OpGetIter: "GET_ITER", OpForIterValue: "FOR_ITER_VALUE",
	OpPhi: "PHI", OpParam: "PARAM",
}

func (op Op) String() string {
	if n, ok := opNames[op]; ok {
		return n
	}
	return "UNKNOWN"
}

func valueStr(v Value) string {
	if v == Undef {
		return "undef"
	}
	return fmt.Sprintf("%%%d", v)
}

// String renders instr in the project roadmap's "%1 = ADD x, y" style.
func (instr *Instruction) String() string {
	var b strings.Builder
	if instr.Result != Undef {
		fmt.Fprintf(&b, "%s = ", valueStr(instr.Result))
	}
	b.WriteString(instr.Op.String())
	var operands []string
	for _, a := range instr.Args {
		operands = append(operands, valueStr(a))
	}
	if instr.Imm != nil {
		operands = append(operands, fmt.Sprintf("%v", instr.Imm))
	}
	if len(operands) > 0 {
		b.WriteString(" " + strings.Join(operands, ", "))
	}
	return b.String()
}

func termString(t Term) string {
	switch x := t.(type) {
	case nil:
		return "(no terminator)"
	case *Jump:
		return fmt.Sprintf("JUMP block%d", x.Target.ID)
	case *Branch:
		return fmt.Sprintf("BRANCH %s ? block%d : block%d", valueStr(x.Cond), x.True.ID, x.False.ID)
	case *ForBranch:
		return fmt.Sprintf("FOR_BRANCH %s -> block%d else block%d", valueStr(x.Iter), x.Body.ID, x.Exit.ID)
	case *Ret:
		return fmt.Sprintf("RET %s", valueStr(x.Value))
	default:
		return "?"
	}
}

// Dump renders fn as readable text, one basic block per section, for tests
// and manual inspection (see the `agor irdump` CLI subcommand).
func Dump(fn *Function) string {
	var b strings.Builder
	fmt.Fprintf(&b, "func %s(%s):\n", fn.Name, strings.Join(fn.Params, ", "))
	for _, blk := range fn.Blocks {
		fmt.Fprintf(&b, "block%d:\n", blk.ID)
		for _, instr := range blk.Instrs {
			fmt.Fprintf(&b, "    %s\n", instr.String())
		}
		fmt.Fprintf(&b, "    %s\n", termString(blk.Term))
	}
	return b.String()
}

// DumpModule renders every function in mod, top-level script first.
func DumpModule(mod *Module) string {
	var b strings.Builder
	b.WriteString(Dump(mod.TopLevel))
	for _, fn := range mod.Functions {
		b.WriteString(Dump(fn))
	}
	return b.String()
}
