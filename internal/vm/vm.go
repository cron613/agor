// Package vm implements the stack-based bytecode interpreter that runs
// compiled Agor chunks, whether they were just compiled in-process (the
// "run" path) or loaded back from a .agorc file (the "exec" path) — both
// end up calling the same VM.Run.
package vm

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"

	"agor/internal/bytecode"
)

// RuntimeError is a failure raised while executing bytecode, with the
// source line of the offending instruction attached.
type ErrorKind uint8

const (
 ErrorRuntime ErrorKind = iota
 ErrorBurnout
 ErrorLocalBudget
 ErrorHostLimit
 ErrorInternal
 ErrorFloatDisabled
)

type RuntimeError struct {
 Kind ErrorKind
	Line int
	Msg  string
}

func (e *RuntimeError) Error() string {
	return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
}

type frame struct {
	declared map[int32]string
	chunk      *bytecode.Chunk
	ip         int
	localsBase int // frame's locals live in vm.locals[localsBase : localsBase+NumLocals]

	// memoTarget/memoKey are set only for a call into a `memo func`; when
	// this frame's OpReturn fires, the return value is stored into
	// memoTarget.cache[memoKey] before the frame is popped. nil otherwise.
	memoTarget *Function
	memoKey    string
}

// unset marks a global slot that has been reserved (a compiled program
// referenced the name) but never actually assigned — distinct from Agor's
// `none`, which is represented by a plain Go nil.
type unsetT struct{}

var unset = unsetT{}

// MaxCallDepth bounds Agor call recursion. Go goroutine stacks grow
// automatically, but an unbounded recursive Agor program would eventually
// hit a fatal, unrecoverable stack overflow that kills the whole process;
// this turns that into an ordinary catchable RuntimeError well before that
// point.
const MaxCallDepth = 3000

// MaxOutstandingTasks prevents an accidental unbounded spawn loop from
// exhausting the host's memory or goroutine scheduler. The bound counts
// running tasks across the entire spawn family.
const MaxOutstandingTasks = 1024

type VM struct {
	// MaxSteps, if non-zero, caps the number of bytecode instructions a
	// single Run executes before it's aborted with a RuntimeError. Useful
	// for running untrusted or sandboxed Agor code under a hard execution
	// budget instead of letting it loop forever. Zero means unlimited.
	MaxSteps int64
 DisableFloat bool
 burnoutRemaining *atomic.Int64
 localBudgets []*atomic.Int64
 steps *atomic.Int64

	globals     []any
	globalTypes map[int32]string
	globalNames []string
	builtins    map[string]any
	stack       []any
	locals      []any // shared arena backing every frame's local variable slots
	frames      []frame

	// globalsMu guards every read/write of a vm.globals slot, but only once
	// concurrent (below) says a spawn has actually happened somewhere in
	// this VM's family — see the comment there. When it applies, `spawn`ed
	// tasks (all of which share this same *sync.RWMutex, see newChild) can
	// safely read and write the same global variables without corrupting
	// the `any` slot's internal (type, value) pointer pair. It does not
	// make read-modify-write sequences like `x = x + 1` atomic across
	// tasks — only individual slot accesses are synchronized.
	globalsMu *sync.RWMutex

	// concurrent is false until the first OpSpawn anywhere in this VM's
	// family (root + every VM it, or a task it spawned, has spawned) — set
	// once, by doSpawn, right before it starts that task's goroutine, and
	// shared by pointer so every family member observes the same flag. The
	// overwhelming majority of Agor programs never spawn a task, so global
	// access checks this with a single atomic load instead of always
	// paying for an uncontended RWMutex Lock/Unlock pair; a program that
	// does spawn pays one atomic load extra on top of the lock it needed
	// anyway. See OpLoadGlobal/OpStoreGlobal.
	concurrent *atomic.Bool

	// outstandingTasks is shared by a root VM and every child it spawns.
	// It is deliberately a family-wide counter: a child task can spawn more
	// work, so a per-VM counter would not protect the process.
	outstandingTasks *atomic.Int64
}

func New() *VM {
	return &VM{
		builtins: map[string]any{"burnout": &Builtin{Name:"burnout",ContextFn:burnoutBuiltin}, "mia": &Builtin{Name:"mia",ContextFn:miaBuiltin}, "mia_inspect": &Builtin{Name:"mia_inspect",ContextFn:miaInspect}, "mia_lazy": &Builtin{Name:"mia_lazy",ContextFn:miaLazy}, "burnout_status": &Builtin{Name:"burnout_status",ContextFn:burnoutStatus}, "bounded": &Builtin{Name:"bounded",ContextFn:boundedBuiltin}, "partial": &Builtin{Name:"partial",ContextFn:partialBuiltin}, "compose": &Builtin{Name:"compose",ContextFn:composeBuiltin}, "uncertain": &Builtin{Name:"uncertain",Fn:makeUncertain}, "lazy": &Builtin{Name:"lazy",Fn:makeLazy}, "buffer": &Builtin{Name:"buffer",Fn:makeBuffer}, "tensor": &Builtin{Name:"tensor",Fn:makeTensor}, "fixed": &Builtin{Name:"fixed",Fn:makeFixed}, "rational": &Builtin{Name:"rational",Fn:makeRational}, "cell": &Builtin{Name:"cell",Fn:makeStorage("cell")}, "adaptive": &Builtin{Name:"adaptive",Fn:makeStorage("adaptive")}, "history": &Builtin{Name:"history",Fn:makeStorage("history")}, "bounded_value": &Builtin{Name:"bounded_value",Fn:makeStorage("bounded_value")}},
		globalsMu:        &sync.RWMutex{},
		concurrent:       &atomic.Bool{},
		outstandingTasks: &atomic.Int64{},
	}
}

// newChild creates a VM for a spawned task: it shares globals, builtins,
// and the step budget with vm, but gets its own empty operand stack, locals
// arena, and call frames so concurrent tasks never touch each other's
// execution state.
func (vm *VM) newChild() *VM {
	return &VM{
		builtins:         vm.builtins,
		globals:          vm.globals,
		globalTypes: vm.globalTypes,
		globalNames:      vm.globalNames,
		globalsMu:        vm.globalsMu,
		concurrent:       vm.concurrent,
		outstandingTasks: vm.outstandingTasks,
		MaxSteps:         vm.MaxSteps,
 DisableFloat: vm.DisableFloat,
 burnoutRemaining: vm.burnoutRemaining,
 localBudgets: append([]*atomic.Int64(nil), vm.localBudgets...),
 steps: vm.steps,
	}
}

// RegisterBuiltin makes a native global (print, len, ...) available under
// name. It only takes effect for programs that actually reference name —
// slots are only allocated for globals the compiled chunk uses.
func (vm *VM) RegisterBuiltin(name string, value any) {
	vm.builtins[name] = value
}

func (vm *VM) push(v any) {
 if vm.DisableFloat {
  if _,ok:=v.(float64);ok {panic(&RuntimeError{Kind:ErrorFloatDisabled,Line:vm.currentLine(),Msg:"floating point disabled"})}
 }
 vm.stack = append(vm.stack,v)
}

func (vm *VM) pop() any {
	v := vm.stack[len(vm.stack)-1]
	vm.stack = vm.stack[:len(vm.stack)-1]
	return v
}

func (vm *VM) peek() any { return vm.stack[len(vm.stack)-1] }

// StackTop returns the value left on top of the stack after Run returns,
// if any. The REPL uses this to auto-print the result of a bare
// expression, mirroring how Python's interactive shell echoes `>>> 1+1`.
func (vm *VM) StackTop() (any, bool) {
	if len(vm.stack) == 0 {
		return nil, false
	}
	return vm.stack[len(vm.stack)-1], true
}

// growGlobals extends vm.globals so every slot chunk.Globals expects
// exists. Existing slots (and anything user code already stored in them,
// e.g. across successive REPL inputs) are left untouched; only newly
// created slots are seeded from registered builtins.
//
// Note: this replaces vm.globals with a new slice, but a task spawned by an
// earlier Run captured the *old* slice header in its own newChild copy (see
// newChild) and keeps using it. A `spawn`ed task that's still running when
// a later REPL input introduces a brand-new global name will therefore not
// see (or be seen by) that new slot. In practice `spawn` is meant for use
// within a single agor run/build program, not across REPL inputs, so this
// is a documented limitation rather than something worth a bigger redesign.
func (vm *VM) growGlobals(names []string) {
	vm.globalsMu.Lock()
	defer vm.globalsMu.Unlock()
	if len(names) <= len(vm.globals) {
		vm.globalNames = names
		return
	}
	grown := make([]any, len(names))
	copy(grown, vm.globals)
	for i := len(vm.globals); i < len(names); i++ {
		if bv, ok := vm.builtins[names[i]]; ok {
			grown[i] = bv
		} else {
			grown[i] = unset
		}
	}
	vm.globals = grown
	vm.globalNames = names
}

// Run executes a top-level chunk to completion. Global variable state
// (vm.globals) persists across multiple Run calls on the same VM, which is
// what lets the REPL keep earlier definitions alive between inputs; the
// operand stack and call frames are always reset at the start of a run.
func (vm *VM) Run(chunk *bytecode.Chunk) (err error) {
 if vm.DisableFloat {if err:=validateNoFloat(chunk,map[*bytecode.Chunk]bool{});err!=nil{return err}}
	vm.burnoutRemaining = &atomic.Int64{}
 vm.localBudgets = nil
 vm.steps = &atomic.Int64{}
 vm.growGlobals(chunk.Globals)
	if vm.globalTypes==nil {vm.globalTypes=make(map[int32]string)}
	vm.frames = append(vm.frames[:0], frame{chunk: chunk})
	vm.stack = vm.stack[:0]
	vm.locals = vm.locals[:0]

	defer func() {
		if r := recover(); r != nil {
			if e,ok:=r.(*RuntimeError);ok{err=e}else{err = &RuntimeError{Line: vm.currentLine(), Kind: ErrorInternal, Msg: fmt.Sprintf("internal error: %v", r)}}
		}
	}()
	return vm.loop()
}

func (vm *VM) currentLine() int {
	if len(vm.frames) == 0 {
		return 0
	}
	f := vm.frames[len(vm.frames)-1]
	ip := f.ip - 1
	if ip < 0 || ip >= len(f.chunk.Code) {
		return 0
	}
	return int(f.chunk.Code[ip].Line)
}

func (vm *VM) loop() error {
	return vm.loopUntil(0)
}
func (vm *VM) loopUntil(depth int) error {
 for len(vm.frames) > depth {
		if vm.MaxSteps > 0 {
			if vm.steps.Add(1) > vm.MaxSteps {
				return &RuntimeError{Line: vm.currentLine(), Kind: ErrorHostLimit, Msg: "execution step limit exceeded"}
			}
		}

		f := &vm.frames[len(vm.frames)-1]
		if f.ip >= len(f.chunk.Code) {
			vm.locals = vm.locals[:f.localsBase]
			vm.frames = vm.frames[:len(vm.frames)-1]
			continue
		}
		if !consumeBudget(vm.burnoutRemaining) {
 return &RuntimeError{Line:vm.currentLine(),Kind:ErrorBurnout,Msg:"BurnoutError: execution budget exhausted"}
 }
 for _, budget := range vm.localBudgets {
 if !consumeBudget(budget) {return &RuntimeError{Kind:ErrorLocalBudget,Line:vm.currentLine(),Msg:"local execution budget exhausted"}}
 }
 instr := f.chunk.Code[f.ip]
		f.ip++

		switch instr.Op {
		case bytecode.OpHalt:
 if depth>0{return fmt.Errorf("unexpected halt in protected call")}
			return nil

		case bytecode.OpConst:
			vm.push(f.chunk.Constants[instr.A])
		case bytecode.OpNone:
			vm.push(nil)
		case bytecode.OpTrue:
			vm.push(true)
		case bytecode.OpFalse:
			vm.push(false)
		case bytecode.OpPop:
			vm.pop()
		case bytecode.OpDup:
			vm.push(vm.peek())
		case bytecode.OpNop:
			// nothing — see OpNop's doc comment in bytecode/opcode.go

		case bytecode.OpLoadGlobal:
			var v any
			if vm.concurrent.Load() {
				vm.globalsMu.RLock()
				v = vm.globals[instr.A]
				vm.globalsMu.RUnlock()
			} else {
				v = vm.globals[instr.A]
			}
			if v == any(unset) {
				name := "?"
				if int(instr.A) < len(vm.globalNames) {
					name = vm.globalNames[instr.A]
				}
				return vm.rtErr(instr, fmt.Sprintf("undefined name '%s'", name))
			}
			vm.push(v)
		case bytecode.OpStoreGlobal, bytecode.OpDeclareGlobal:
			typ:=""
			if instr.Op==bytecode.OpDeclareGlobal {typ=vm.pop().(string)}
			val:=vm.pop()
			vm.globalsMu.Lock()
			val,err:=convertTyped(vm.globalTypes,instr.A,typ,val)
			if err==nil {err=storeTyped(vm.globalTypes,instr.A,typ,val)}
			if err==nil {vm.globals[instr.A]=val}
			vm.globalsMu.Unlock()
			if err!=nil{return vm.rtErr(instr,err.Error())}
		case bytecode.OpLoadLocal:
			vm.push(vm.locals[f.localsBase+int(instr.A)])
		case bytecode.OpStoreLocal, bytecode.OpDeclareLocal:
			typ:=""
			if instr.Op==bytecode.OpDeclareLocal {typ=vm.pop().(string);if f.declared==nil {f.declared=make(map[int32]string)}}
			val:=vm.pop()
			val,err:=convertTyped(f.declared,instr.A,typ,val);if err!=nil{return vm.rtErr(instr,err.Error())}
			if err:=storeTyped(f.declared,instr.A,typ,val);err!=nil{return vm.rtErr(instr,err.Error())}
			vm.locals[f.localsBase+int(instr.A)]=val

		case bytecode.OpAdd, bytecode.OpSub, bytecode.OpMul, bytecode.OpDiv, bytecode.OpMod:
			b := vm.pop()
			a := vm.pop()
			// int-int is by far the most common case (every loop counter,
			// array index, and plain integer arithmetic goes through
			// here), so it's checked directly rather than through
			// binaryArith's string/list/float checks first.
			var res any
			var err error
			if ai, ok := a.(int64); ok {
				if bi, ok := b.(int64); ok {
					res, err = intArith(instr.Op, ai, bi)
				} else {
					res, err = binaryArith(instr.Op, a, b)
				}
			} else {
				res, err = binaryArith(instr.Op, a, b)
			}
			if err != nil {
				return vm.wrapError(instr, err)
			}
			vm.push(res)

		case bytecode.OpBitNot:
 a,ok:=vm.pop().(int64);if !ok{return vm.rtErr(instr,"bitwise NOT requires int")};vm.push(^a)
 case bytecode.OpBitAnd,bytecode.OpBitOr,bytecode.OpBitXor,bytecode.OpShl,bytecode.OpShr:
 b,bok:=vm.pop().(int64);a,aok:=vm.pop().(int64);if !aok||!bok{return vm.rtErr(instr,"bitwise operators require int")}
 switch instr.Op {case bytecode.OpBitAnd:vm.push(a&b);case bytecode.OpBitOr:vm.push(a|b);case bytecode.OpBitXor:vm.push(a^b);case bytecode.OpShl,bytecode.OpShr:
 if b<0||b>=64{return vm.rtErr(instr,"shift count must be 0..63")};if instr.Op==bytecode.OpShl{vm.push(a<<uint(b))}else{vm.push(a>>uint(b))}}
 case bytecode.OpNeg:
			a := vm.pop()
			switch x := a.(type) {
			case int64:
				if x == math.MinInt64 {
					return vm.rtErr(instr, "integer overflow")
				}
				vm.push(-x)
			case float64:
				vm.push(-x)
			default:
				return vm.rtErr(instr, fmt.Sprintf("unsupported operand type for -: '%s'", typeName(a)))
			}
		case bytecode.OpNot:
			vm.push(!truthy(vm.pop()))

		case bytecode.OpEq:
			b, a := vm.pop(), vm.pop()
			vm.push(valuesEqual(a, b))
		case bytecode.OpNeq:
			b, a := vm.pop(), vm.pop()
			vm.push(!valuesEqual(a, b))
		case bytecode.OpLt, bytecode.OpGt, bytecode.OpLe, bytecode.OpGe:
			b := vm.pop()
			a := vm.pop()
			if ai, ok := a.(int64); ok {
				if bi, ok := b.(int64); ok {
					vm.push(intCompare(instr.Op, ai, bi))
					break
				}
			}
			res, err := compare(instr.Op, a, b)
			if err != nil {
				return vm.wrapError(instr, err)
			}
			vm.push(res)

		case bytecode.OpJump:
			f.ip = int(instr.A)
		case bytecode.OpJumpIfFalse:
			if !truthy(vm.pop()) {
				f.ip = int(instr.A)
			}
		case bytecode.OpJumpIfFalseOrPop:
			if !truthy(vm.peek()) {
				f.ip = int(instr.A)
			} else {
				vm.pop()
			}
		case bytecode.OpJumpIfTrueOrPop:
			if truthy(vm.peek()) {
				f.ip = int(instr.A)
			} else {
				vm.pop()
			}

		case bytecode.OpBuildList:
			n := int(instr.A)
			items := make([]any, n)
			for i := n - 1; i >= 0; i-- {
				items[i] = vm.pop()
			}
			vm.push(&List{Items: items})
		case bytecode.OpBuildDict:
			n := int(instr.A)
			flat := make([]any, 2*n)
			for i := 2*n - 1; i >= 0; i-- {
				flat[i] = vm.pop()
			}
			d := NewDict()
			for i := 0; i < n; i++ {
				k := flat[2*i]
				if !isHashable(k) {
					return vm.rtErr(instr, fmt.Sprintf("unhashable dict key type: '%s'", typeName(k)))
				}
				d.Set(k, flat[2*i+1])
			}
			vm.push(d)

		case bytecode.OpGetIndex:
			idx := vm.pop()
			container := vm.pop()
			v, err := getIndex(container, idx)
			if err != nil {
				return vm.wrapError(instr, err)
			}
			vm.push(v)
		case bytecode.OpSetIndex:
			val := vm.pop()
			idx := vm.pop()
			container := vm.pop()
			if err := setIndex(container, idx, val); err != nil {
				return vm.wrapError(instr, err)
			}
		case bytecode.OpGetAttr:
			name := f.chunk.Names[instr.A]
			obj := vm.pop()
			v, err := getAttr(obj, name)
			if err != nil {
				return vm.wrapError(instr, err)
			}
			vm.push(v)

		case bytecode.OpMakeFunction:
			proto := f.chunk.Constants[instr.A].(*bytecode.FunctionProto)
			vm.push(&Function{Proto: proto})
		case bytecode.OpMakeClosure:
			proto := f.chunk.Constants[instr.A].(*bytecode.FunctionProto)
			captures := make([]any, len(proto.CaptureSlots))
			for i := len(captures)-1; i >= 0; i-- { captures[i] = vm.pop() }
			vm.push(&Function{Proto: proto, Captures: captures})

		case bytecode.OpCall:
			if err := vm.doCall(int(instr.A), instr); err != nil {
				return err
			}
		case bytecode.OpSpawn:
			if err := vm.doSpawn(int(instr.A), instr); err != nil {
				return err
			}
		case bytecode.OpReturn:
			retval := vm.pop()
			if f.memoTarget != nil {
				fn := f.memoTarget
				fn.mu.Lock()
				if fn.cache == nil {
					fn.cache = map[string]any{}
				}
				fn.cache[f.memoKey] = retval
				fn.mu.Unlock()
			}
			vm.locals = vm.locals[:f.localsBase]
			vm.frames = vm.frames[:len(vm.frames)-1]
			if len(vm.frames) == 0 {
				return nil
			}
			vm.push(retval)

		case bytecode.OpGetIter:
			v := vm.pop()
			it, err := getIterator(v)
			if err != nil {
				return vm.wrapError(instr, err)
			}
			vm.push(it)
		case bytecode.OpForIter:
			it := vm.peek().(*iterator)
			if v, ok := it.next(); ok {
				vm.push(v)
			} else {
				f.ip = int(instr.A)
			}

		default:
			return &RuntimeError{Line:int(instr.Line),Kind:ErrorInternal,Msg:fmt.Sprintf("unimplemented opcode %v", instr.Op)}
		}
	}
	return nil
}

// growLocals extends the shared locals arena by n slots and returns the
// base offset of the newly reserved window. Reusing spare capacity (rather
// than allocating a fresh []any per call) is what keeps ordinary function
// calls allocation-free once the arena has warmed up to the program's peak
// call depth. Only slots [argc, n) are zeroed — [0, argc) is about to be
// overwritten by the caller's arg copy anyway (see doCall), and a function
// whose only locals are its params (the common case) skips the zero loop
// entirely.
func (vm *VM) growLocals(n, argc int) int {
	base := len(vm.locals)
	total := base + n
	if total <= cap(vm.locals) {
		vm.locals = vm.locals[:total]
	} else {
		newCap := cap(vm.locals) * 2
		if newCap < total {
			newCap = total
		}
		grown := make([]any, total, newCap)
		copy(grown, vm.locals)
		vm.locals = grown
	}
	for i := base + argc; i < total; i++ {
		vm.locals[i] = nil
	}
	return base
}

// doCall dispatches a CALL instruction. argc arguments sit on top of
// vm.stack, with the callee just beneath them; both the callee-not-callable
// and arity-mismatch paths must still report errors without corrupting the
// stack, so calleeIdx is computed once up front.
func (vm *VM) doCall(argc int, instr bytecode.Instruction) error {
	calleeIdx := len(vm.stack) - argc - 1
	callee := vm.stack[calleeIdx]
	argsStart := calleeIdx + 1

	switch fn := callee.(type) {
	case *Builtin:
		// Builtins run synchronously and don't retain args past the call,
		// so it's safe to hand them a view into vm.stack instead of copying.
		args := vm.stack[argsStart:len(vm.stack):len(vm.stack)]
		var res any;var err error
 if fn.ContextFn!=nil {res,err=fn.ContextFn(vm,args)}else{res,err=fn.Fn(args)}
		vm.stack = vm.stack[:calleeIdx]
		if err != nil {
			return vm.wrapError(instr, err)
		}
		vm.push(res)
		return nil
	case *Function:
		if argc != len(fn.Proto.Params) {
			return vm.rtErr(instr, fmt.Sprintf(
				"%s() takes %d argument(s) but %d were given", fn.Proto.Name, len(fn.Proto.Params), argc))
		}
		if len(vm.frames) >= MaxCallDepth {
			return vm.rtErr(instr, "maximum recursion depth exceeded")
		}
		var memoTarget *Function
		var key string
		if fn.Proto.Memo {
			if k, ok := memoKey(vm.stack[argsStart:]); ok {
				fn.mu.Lock()
				cached, hit := fn.cache[k]
				fn.mu.Unlock()
				if hit {
					vm.stack = vm.stack[:calleeIdx]
					vm.push(cached)
					return nil
				}
				memoTarget, key = fn, k
			}
		}
		base := vm.growLocals(fn.Proto.NumLocals, argc)
		copy(vm.locals[base:base+argc], vm.stack[argsStart:])
		if len(fn.Captures) != len(fn.Proto.CaptureSlots) {
			return vm.rtErr(instr, "invalid closure capture state")
		}
		for i, slot := range fn.Proto.CaptureSlots {
			if slot < 0 || slot >= fn.Proto.NumLocals {
				return vm.rtErr(instr, "invalid closure capture slot")
			}
			vm.locals[base+slot] = fn.Captures[i]
		}
		vm.stack = vm.stack[:calleeIdx]
		vm.frames = append(vm.frames, frame{chunk: fn.Proto.Chunk, localsBase: base, memoTarget: memoTarget, memoKey: key})
		return nil
	default:
		return vm.rtErr(instr, fmt.Sprintf("'%s' object is not callable", typeName(callee)))
	}
}

// spawnHaltChunk is a one-instruction chunk shared read-only by every
// spawned task's root frame. doSpawn hands doCall a bare [callee, args...]
// stack with this as the sole existing frame beneath it, so the normal
// calling convention (arity check, locals arena, frame push) runs
// unmodified; when the called function's OpReturn later pops its own frame,
// this frame is still there to receive the pushed return value, and control
// falls through to this chunk's OpHalt, ending the goroutine with exactly
// the return value left on the child VM's stack.
var spawnHaltChunk = &bytecode.Chunk{Code: []bytecode.Instruction{{Op: bytecode.OpHalt}}}

// doSpawn dispatches a SPAWN instruction: argc arguments and the callee sit
// on top of vm.stack exactly as for OpCall. Unlike OpCall, it doesn't run
// the call itself — it hands it to a fresh child VM (see newChild) running
// in its own goroutine, and immediately pushes a *Task the caller can poll
// with task.wait(). Only the "is this even a function" check happens
// synchronously (so a typo like `spawn 5()` fails right at the spawn site);
// everything else the call could go wrong on — wrong arity, a runtime error
// inside the function — is reported later, from task.wait().
func (vm *VM) doSpawn(argc int, instr bytecode.Instruction) error {
	calleeIdx := len(vm.stack) - argc - 1
	callee := vm.stack[calleeIdx]
	if _, ok := callee.(*Function); !ok {
		vm.stack = vm.stack[:calleeIdx]
		return vm.rtErr(instr, fmt.Sprintf("'%s' object is not spawnable", typeName(callee)))
	}
	if vm.outstandingTasks.Add(1) > MaxOutstandingTasks {
		vm.outstandingTasks.Add(-1)
		vm.stack = vm.stack[:calleeIdx]
		return vm.rtErr(instr, fmt.Sprintf("too many outstanding tasks (limit %d)", MaxOutstandingTasks))
	}

	callAndArgs := make([]any, argc+1)
	copy(callAndArgs, vm.stack[calleeIdx:])
	vm.stack = vm.stack[:calleeIdx]

	// Flip the shared flag before this task's goroutine can possibly touch
	// a global, so every family member's OpLoadGlobal/OpStoreGlobal starts
	// locking from here on (see the `concurrent` field's doc comment).
	vm.concurrent.Store(true)

	task := &Task{done: make(chan struct{})}
	child := vm.newChild()
	go func() {
		defer func() {
			vm.outstandingTasks.Add(-1)
			if r := recover(); r != nil {
				if e,ok:=r.(*RuntimeError);ok{task.err=e}else{task.err = &RuntimeError{Line: child.currentLine(), Kind: ErrorInternal, Msg: fmt.Sprintf("internal error: %v", r)}}
			}
			close(task.done)
		}()
		child.frames = []frame{{chunk: spawnHaltChunk}}
		child.stack = callAndArgs
		if err := child.doCall(argc, instr); err != nil {
			task.err = err
			return
		}
		if err := child.loop(); err != nil {
			task.err = err
			return
		}
		if top, ok := child.StackTop(); ok {
			task.result = top
		}
	}()
	vm.push(task)
	return nil
}

func (vm *VM) rtErr(instr bytecode.Instruction, msg string) *RuntimeError {
	return &RuntimeError{Line: int(instr.Line), Msg: msg}
}

func isHashable(v any) bool {
	switch v.(type) {
	case string, int64, float64, bool, nil:
		return true
	default:
		return false
	}
}

// memoKey builds the cache key for a `memo func` call from its argument
// values, or reports false if any argument isn't hashable (a *List, *Dict,
// etc. — those are mutable, so caching by identity or by a snapshot would
// both be wrong; the call just isn't cached that time). Each part is
// tagged with a one-letter type prefix so e.g. the int 5, the float 5.0,
// and the string "5" never collide.
func memoKey(args []any) (string, bool) {
	var sb strings.Builder
	for i, a := range args {
		if i > 0 {
			sb.WriteByte('\x1f')
		}
		switch v := a.(type) {
		case nil:
			sb.WriteString("n")
		case bool:
			if v {
				sb.WriteString("b1")
			} else {
				sb.WriteString("b0")
			}
		case int64:
			fmt.Fprintf(&sb, "i%d", v)
		case float64:
			fmt.Fprintf(&sb, "f%g", v)
		case string:
			fmt.Fprintf(&sb, "s%q", v)
		default:
			return "", false
		}
	}
	return sb.String(), true
}

func storeTyped(types map[int32]string, slot int32, declaration string, value any) error {
 typ:=types[slot]
 if declaration!="" {
  typ=declaration
 }
 if lo,hi,ok:=integerBounds(typ);ok {n,isInt:=value.(int64);if !isInt||n<lo||n>hi{return fmt.Errorf("expected %s integer in range [%d,%d]",typ,lo,hi)}} else if typ!="" && typ!="any" && declaredValueType(value)!=typ {return fmt.Errorf("expected %s, got %s",typ,typeName(value))}
 if declaration!="" {types[slot]=typ}
 return nil
}

func integerBounds(t string)(int64,int64,bool){switch t{case "i8":return -128,127,true;case "i16":return -32768,32767,true;case "i32":return -2147483648,2147483647,true;case "i64":return -1<<63,1<<63-1,true;case "u8":return 0,255,true;case "u16":return 0,65535,true;case "u32":return 0,4294967295,true};return 0,0,false}

func burnoutBuiltin(vm *VM,args []any)(any,error){
 if len(args)==0 {n:=vm.burnoutRemaining.Load();if n<0{return int64(0),nil};return n,nil}
 if len(args)!=1{return nil,fmt.Errorf("burnout expects zero or one argument")}
 n,ok:=args[0].(int64);if !ok||n<0{return nil,fmt.Errorf("burnout budget must be a nonnegative integer")}
 vm.burnoutRemaining.Store(n)
 return nil,nil
}

func protectedCall(vm *VM, value any) (any, error) {
 fn, ok := value.(*Function)
 if !ok || len(fn.Proto.Params) != 0 {
  return nil, fmt.Errorf("protected call requires a zero-argument function")
 }
 return invokeCallable(vm,fn,nil)
}

func invokeCallable(vm *VM, fn any, args []any) (any,error) {
 depth, localBase, stackBase := len(vm.frames), len(vm.locals), len(vm.stack)
 vm.push(fn)
 for _,a:=range args{vm.push(a)}
 err := vm.doCall(len(args), bytecode.Instruction{})
 if err == nil { err = vm.loopUntil(depth) }
 if err != nil {
  clear(vm.frames[depth:])
  clear(vm.locals[localBase:])
  clear(vm.stack[stackBase:])
  vm.frames = vm.frames[:depth]
  vm.locals = vm.locals[:localBase]
  vm.stack = vm.stack[:stackBase]
  return nil, err
 }
 if len(vm.stack) != stackBase+1 {
  return nil, &RuntimeError{Kind: ErrorInternal, Msg: "invalid protected call stack"}
 }
 return vm.pop(), nil
}

func recoverable(err error) (*RuntimeError, bool) {
 r, ok := err.(*RuntimeError)
 return r, ok && r.Kind == ErrorRuntime
}

func miaBuiltin(vm *VM, args []any) (any, error) {
 if len(args) != 2 { return nil, fmt.Errorf("mia expects a function and fallback") }
 fn, fallback := args[0], args[1]
 result, err := protectedCall(vm, fn)
 if _, ok := recoverable(err); ok { return fallback, nil }
 return result, err
}

func miaInspect(vm *VM, args []any) (any, error) {
 if len(args) != 1 { return nil, fmt.Errorf("mia_inspect expects one function") }
 value, err := protectedCall(vm, args[0])
 d := NewDict()
 d.Set("ok", err == nil)
 d.Set("value", value)
 d.Set("error", nil)
 d.Set("line", nil)
 if err != nil {
  r, ok := recoverable(err)
  if !ok { return nil, err }
  d.Set("error", r.Msg)
  d.Set("line", int64(r.Line))
 }
 return d, nil
}

func miaLazy(vm *VM, args []any) (any, error) {
 if len(args) != 2 { return nil, fmt.Errorf("mia_lazy expects two functions") }
 fn, fallback := args[0], args[1]
 f, ok := fallback.(*Function)
 if !ok || len(f.Proto.Params) != 0 { return nil, fmt.Errorf("fallback must be a zero-argument function") }
 value, err := protectedCall(vm, fn)
 if _, ok := recoverable(err); ok { return protectedCall(vm, fallback) }
 return value, err
}

func burnoutStatus(vm *VM, args []any) (any, error) {
 if len(args) != 0 { return nil, fmt.Errorf("burnout_status expects no arguments") }
 n := vm.burnoutRemaining.Load()
 d := NewDict()
 d.Set("limited", n != 0)
 d.Set("exhausted", n < 0)
 if n < 0 { n = 0 }
 d.Set("remaining", n)
 d.Set("host_limit", vm.MaxSteps)
 d.Set("host_steps", vm.steps.Load())
 return d, nil
}

func consumeBudget(b *atomic.Int64) bool {
 for {
  n:=b.Load()
  if n<0{return false}
  if n==0{return true}
  next:=n-1
  if next==0{next=-1}
  if b.CompareAndSwap(n,next){return true}
 }
}
func (vm *VM) wrapError(instr bytecode.Instruction, err error) *RuntimeError {
 if r,ok:=err.(*RuntimeError);ok{return r}
 return vm.rtErr(instr,err.Error())
}

func boundedBuiltin(vm *VM, args []any) (any,error) {
 if len(args)!=3{return nil,fmt.Errorf("bounded expects function, positive budget, fallback")}
 fn, fallback := args[0], args[2]
 n,ok:=args[1].(int64)
 if !ok||n<=0{return nil,fmt.Errorf("bounded budget must be positive")}
 b:=&atomic.Int64{}
 b.Store(n)
 vm.localBudgets=append(vm.localBudgets,b)
 defer func(){vm.localBudgets=vm.localBudgets[:len(vm.localBudgets)-1]}()
 value,err:=protectedCall(vm,fn)
 if r,ok:=err.(*RuntimeError);ok&&r.Kind==ErrorLocalBudget&&b.Load()<0 {
  // An exhausted outer scope must still propagate.
  for _,outer:=range vm.localBudgets[:len(vm.localBudgets)-1]{if outer.Load()<0{return nil,err}}
  return fallback,nil
 }
 return value,err
}

func validateNoFloat(c *bytecode.Chunk, seen map[*bytecode.Chunk]bool) error {
 if c==nil||seen[c]{return nil}
 seen[c]=true
 for _,v:=range c.Constants {
 switch x:=v.(type){
 case float64:return &RuntimeError{Kind:ErrorFloatDisabled,Msg:"floating point constant disabled"}
 case *bytecode.FunctionProto:if err:=validateNoFloat(x.Chunk,seen);err!=nil{return err}
 }
 }
 return nil
}

func callable(v any) bool {
 switch v.(type){case *Function,*Builtin:return true};return false
}
func partialBuiltin(_ *VM,args []any)(any,error){
 if len(args)<1||!callable(args[0]){return nil,fmt.Errorf("partial requires a callable")}
 fn:=args[0]
 bound:=append([]any(nil),args[1:]...)
 return &Builtin{Name:"partial",ContextFn:func(v *VM,rest []any)(any,error){
  all:=append(append([]any(nil),bound...),rest...)
  return invokeCallable(v,fn,all)
 }},nil
}
func composeBuiltin(_ *VM,args []any)(any,error){
 if len(args)!=2||!callable(args[0])||!callable(args[1]){return nil,fmt.Errorf("compose requires two callables")}
 outer,inner:=args[0],args[1]
 return &Builtin{Name:"compose",ContextFn:func(v *VM,values []any)(any,error){
  x,e:=invokeCallable(v,inner,append([]any(nil),values...));if e!=nil{return nil,e}
  return invokeCallable(v,outer,[]any{x})
 }},nil
}
