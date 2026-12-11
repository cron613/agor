package bytecode

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"io"
	"os"
)

// FunctionProto is the compiled form of a function: its own instruction
// chunk plus enough metadata for the VM to set up a call frame.
type FunctionKind uint8

const (
	FunctionKindFunc FunctionKind = iota
	FunctionKindProc
	FunctionKindLambda
)

type FunctionProto struct {
	Name      string
	Params    []string
	NumLocals int
	Chunk     *Chunk
	// Memo marks a `memo func`: the VM caches results by argument tuple
	// instead of re-running the body for a repeated call. See vm.Function.
	Memo bool
	Kind FunctionKind
	CaptureSlots []int // local slots initialized from a closure's captured values, in order
}

// Chunk is a flat instruction stream plus the constant pool and interned
// name table referenced by LOAD/STORE/CALL-family instructions.
type Chunk struct {
	Code      []Instruction
	Constants []any    // int64 | float64 | string | bool | *FunctionProto
	Names     []string // attribute names, used by OpGetAttr only

	// Globals is the slot -> name table for the whole program (shared by
	// the top-level chunk and every function chunk it references). Only
	// populated on the chunk passed to VM.Run; OpLoadGlobal/OpStoreGlobal
	// address globals by slot (an index into this table) rather than by
	// name, so the VM can use a plain slice instead of a map lookup on
	// every global access.
	Globals []string
}

// GlobalTable assigns a stable slot index to each global name encountered
// during compilation, shared across the top-level chunk and every nested
// function chunk so a name always resolves to the same slot everywhere.
type GlobalTable struct {
	names []string
	index map[string]int32
}

func NewGlobalTable() *GlobalTable {
	return &GlobalTable{index: map[string]int32{}}
}

// Intern returns name's slot, assigning a new one if this is the first
// time name has been seen.
func (g *GlobalTable) Intern(name string) int32 {
	if i, ok := g.index[name]; ok {
		return i
	}
	i := int32(len(g.names))
	g.names = append(g.names, name)
	g.index[name] = i
	return i
}

// Names returns a snapshot of the slot -> name table.
func (g *GlobalTable) Names() []string {
	out := make([]string, len(g.names))
	copy(out, g.names)
	return out
}

func NewChunk() *Chunk {
	return &Chunk{}
}

func (c *Chunk) AddConstant(v any) int32 {
	c.Constants = append(c.Constants, v)
	return int32(len(c.Constants) - 1)
}

func (c *Chunk) AddName(name string) int32 {
	for i, n := range c.Names {
		if n == name {
			return int32(i)
		}
	}
	c.Names = append(c.Names, name)
	return int32(len(c.Names) - 1)
}

func (c *Chunk) Emit(op Op, a int32, line int) int {
	c.Code = append(c.Code, Instruction{Op: op, A: a, Line: int32(line)})
	return len(c.Code) - 1
}

// Patch overwrites the operand of an already-emitted instruction; used for
// back-patching forward jumps (if/while/for/break/continue).
func (c *Chunk) Patch(pos int, a int32) {
	c.Code[pos].A = a
}

func (c *Chunk) Here() int32 { return int32(len(c.Code)) }

const magic = "AGORBC02"

func init() {
	gob.Register(&FunctionProto{})
	gob.Register(int64(0))
	gob.Register(float64(0))
	gob.Register("")
	gob.Register(false)
}

// Write serializes the chunk to the .agorc binary format used by `agor
// build` / `agor exec`.
func (c *Chunk) Write(w io.Writer) error {
	if _, err := w.Write([]byte(magic)); err != nil {
		return err
	}
	enc := gob.NewEncoder(w)
	return enc.Encode(c)
}

// Read deserializes a chunk previously produced by Write.
func Read(r io.Reader) (*Chunk, error) {
	buf := make([]byte, len(magic))
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, fmt.Errorf("not an agor bytecode file: %w", err)
	}
	if string(buf) != magic {
		return nil, fmt.Errorf("not an agor bytecode file (bad magic)")
	}
	dec := gob.NewDecoder(r)
	c := &Chunk{}
	if err := dec.Decode(c); err != nil {
		return nil, fmt.Errorf("corrupt agor bytecode file: %w", err)
	}
	return c, nil
}

// WriteFile writes the compiled chunk to path.
func (c *Chunk) WriteFile(path string) error {
	var buf bytes.Buffer
	if err := c.Write(&buf); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// ReadFile loads a compiled chunk previously written by WriteFile.
func ReadFile(path string) (*Chunk, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Read(bytes.NewReader(data))
}
