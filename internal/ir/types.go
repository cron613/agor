// Package ir is Agor's Phase 1 intermediate representation: a side analysis
// layer built from the same *ast.Program that internal/compiler already
// lowers straight to bytecode. It exists to let later compiler phases (type
// specialization, batching, vectorization, ...) reason about control flow
// and data dependencies before any of them change how a program actually
// runs.
//
// Phase 1 scope, deliberately: this package never feeds internal/vm. It is
// built, inspected, and tested entirely on the side; internal/compiler
// remains the only path from source to execution. See docs/phase1-ir.md for
// the reasoning and how this maps to the project roadmap's later phases.
package ir

// Value is an SSA-style result identifier, unique within one Function.
type Value int32

// Undef marks a Phi/merge operand with no real incoming definition on that
// edge -- e.g. a variable read after a loop whose body never ran, or a name
// only assigned on one side of a branch. It is purely an analysis marker:
// nothing in this package ever "executes" it.
const Undef Value = -1

// Type is the IR's (optimistic, not yet enforced) notion of a value's
// runtime type. Agor stays dynamically typed on purpose -- see
// internal/checker's package doc -- so Type is informational only in Phase
// 1 and never gates how anything here is built.
type Type int

const (
	TUnknown Type = iota
	TNone
	TBool
	TInt
	TFloat
	TString
	TList
	TDict
	TFunc
	TRange
	TTask
)

// NumKind distinguishes a numeric Value's intended representation. It is
// unused (always NumDefault) throughout Phase 1 -- reserved so the
// float-vs-fixed-point selection and big-number support the project roadmap
// places in later phases attach to this existing field instead of forcing
// another IR redesign once they land.
type NumKind int

const (
	NumDefault NumKind = iota
	NumFixed
	NumBig
)
