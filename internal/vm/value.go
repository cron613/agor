package vm

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	"agor/internal/bytecode"
)

// Agor values at runtime are plain Go values wrapped in `any`:
//   nil        -> none
//   int64      -> int
//   float64    -> float
//   string     -> string
//   bool       -> bool
//   *List      -> list
//   *Dict      -> dict
//   *Function  -> user-defined function
//   *Builtin   -> native function (also used for bound list/dict methods)
//   *RangeVal  -> the lazy sequence produced by range()
//   *Task      -> a `spawn`ed call, joined with task.wait()
//
// This representation was benchmarked against a hand-rolled tagged-union
// Value struct (Kind + a scalar word + an object pointer) meant to avoid
// boxing int64/float64 onto the heap. That struct came out to 32+ bytes,
// and since the VM copies a value on every stack push/pop and every
// local/global access — far more often than it actually creates a new
// value — the larger copy cost measurably outweighed the boxing it saved.
// `any` is 16 bytes and Go boxes a pointer-shaped value into it for free,
// so `*List`/`*Dict`/etc. cost nothing extra either way; only int64/
// float64 arithmetic results box, and that turned out to be cheaper in
// practice than carrying three extra dead fields through every copy.

// List and Dict carry their own mutex because a *List/*Dict is a plain Go
// pointer: if it's reachable from a global or passed as a spawn argument,
// more than one task can end up holding it. The lock only guarantees
// individual operations (push, index, ...) are memory-safe to run
// concurrently — it does not make multi-step sequences atomic, so a
// logical race (e.g. two tasks both doing `xs.push(xs.pop())`) is still
// possible, just not a memory-corrupting one.

type List struct {
	mu    sync.Mutex
	Items []any
}

// Len is the safe way for code outside this package (e.g. internal/builtins'
// len()) to read a list's length — direct access to Items bypasses the lock.
func (l *List) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.Items)
}

type Dict struct {
	mu   sync.Mutex
	keys []any
	vals map[any]any
}

func NewDict() *Dict {
	return &Dict{vals: map[any]any{}}
}

func (d *Dict) Get(key any) (any, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.vals[key]
	return v, ok
}

func (d *Dict) Set(key, val any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, exists := d.vals[key]; !exists {
		d.keys = append(d.keys, key)
	}
	d.vals[key] = val
}

// Keys returns a snapshot copy of the dict's insertion-ordered keys, safe
// to range over even if another task mutates the dict afterward.
func (d *Dict) Keys() []any {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]any, len(d.keys))
	copy(out, d.keys)
	return out
}

func (d *Dict) Len() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.keys)
}

type Function struct {
	Proto *bytecode.FunctionProto
	Captures []any

	// cache holds memoized results for a `memo func`, keyed by memoKey(args)
	// (see ops.go); nil until the first cacheable call. Guarded by mu since
	// concurrent tasks (see doSpawn) can call the same *Function at once —
	// a plain Go map isn't safe for that without one.
	mu    sync.Mutex
	cache map[string]any
}

type Builtin struct {
	Name string
	Fn   func(args []any) (any, error)
 ContextFn func(*VM, []any)(any,error)
}

type RangeVal struct {
	Start, Stop, Step int64
}

// Task is the value a `spawn f(...)` expression evaluates to. The spawning
// goroutine writes result/err exactly once, then closes done; Wait's
// channel receive happens-after that close, per Go's memory model, so no
// separate lock is needed to read them back safely.
type Task struct {
	done   chan struct{}
	result any
	err    error
}

// Wait blocks until the task's call finishes and returns its value, or the
// error it failed with (a *RuntimeError, if the failure happened inside
// Agor code being run).
func (t *Task) Wait() (any, error) {
	<-t.done
	return t.result, t.err
}

// Done reports whether the task has finished without blocking. It is useful
// when a program wants to keep doing work while periodically checking a
// background computation.
func (t *Task) Done() bool {
	select {
	case <-t.done:
		return true
	default:
		return false
	}
}

// Snapshot returns a stable copy of the list's current elements. Native
// builtins use this instead of holding the list lock while doing potentially
// expensive computation or waiting on tasks.
func (l *List) Snapshot() []any {
	l.mu.Lock()
	items := append([]any(nil), l.Items...)
	l.mu.Unlock()
	return items
}

type iterator struct {
	next func() (any, bool)
}

func newListIterator(l *List) *iterator {
	i := 0
	return &iterator{next: func() (any, bool) {
		l.mu.Lock()
		defer l.mu.Unlock()
		if i >= len(l.Items) {
			return nil, false
		}
		v := l.Items[i]
		i++
		return v, true
	}}
}

// newDictIterator walks a snapshot of the dict's keys taken once, up front
// (via Keys()) rather than re-locking on every step — so a task mutating
// the dict mid-iteration can't corrupt or be corrupted by the walk, at the
// cost of the iteration not seeing keys added after it started.
func newDictIterator(d *Dict) *iterator {
	keys := d.Keys()
	i := 0
	return &iterator{next: func() (any, bool) {
		if i >= len(keys) {
			return nil, false
		}
		v := keys[i]
		i++
		return v, true
	}}
}

func newRangeIterator(r *RangeVal) *iterator {
	cur := r.Start
	return &iterator{next: func() (any, bool) {
		if r.Step > 0 && cur >= r.Stop {
			return nil, false
		}
		if r.Step < 0 && cur <= r.Stop {
			return nil, false
		}
		v := cur
		cur += r.Step
		return v, true
	}}
}

func newStringIterator(s string) *iterator {
	runes := []rune(s)
	i := 0
	return &iterator{next: func() (any, bool) {
		if i >= len(runes) {
			return nil, false
		}
		v := string(runes[i])
		i++
		return v, true
	}}
}

func getIterator(v any) (*iterator, error) {
	switch x := v.(type) {
	case *Vector: return newListIterator(&List{Items:x.Snapshot()}),nil
	case *List:
		return newListIterator(x), nil
	case *Dict:
		return newDictIterator(x), nil
	case *RangeVal:
		return newRangeIterator(x), nil
	case string:
		return newStringIterator(x), nil
	default:
		return nil, fmt.Errorf("'%s' object is not iterable", typeName(v))
	}
}

func truthy(v any) bool {
	switch x := v.(type) {
	case *Vector: return x.Len()>0
	case nil:
		return false
	case bool:
		return x
	case int64:
		return x != 0
	case float64:
		return x != 0
	case string:
		return x != ""
	case *List:
		x.mu.Lock()
		n := len(x.Items)
		x.mu.Unlock()
		return n > 0
	case *Dict:
		return x.Len() > 0
	default:
		return true
	}
}

// TypeName returns Agor's runtime type name for a value (used by the
// type() builtin and in error messages).
func TypeName(v any) string { return typeName(v) }

func typeName(v any) string {
	switch v.(type) {
 case *Bitset:return "bitset"
	case *Uncertain: return "uncertain"
 case *Lazy: return "lazy"
 case *Buffer: return "buffer"
 case *Tensor: return "tensor"
 case *Storage: return v.(*Storage).kind
 case *Exact: return v.(*Exact).kind
 case *Vector: return "vector"
	case nil:
		return "none"
	case bool:
		return "bool"
	case int64:
		return "int"
	case float64:
		return "float"
	case string:
		return "string"
	case *List:
		return "list"
	case *Dict:
		return "dict"
	case *Function:
		if x := v.(*Function); x.Proto.Kind == bytecode.FunctionKindProc { return "proc" }
		if x := v.(*Function); x.Proto.Kind == bytecode.FunctionKindLambda { return "lambda" }
		return "function"
	case *Builtin:
		return "function"
	case *RangeVal:
		return "range"
	case *Task:
		return "task"
	default:
		return fmt.Sprintf("%T", v)
	}
}

func valuesEqual(a, b any) bool {
 if x,ok:=a.(*Exact);ok {y,ok:=exactRat(b);return ok&&x.r.Cmp(y)==0};if x,ok:=b.(*Exact);ok {y,ok:=exactRat(a);return ok&&x.r.Cmp(y)==0}
	switch x := a.(type) {
	case int64:
		switch y := b.(type) {
		case int64:
			return x == y
		case float64:
			return float64(x) == y
		}
		return false
	case float64:
		switch y := b.(type) {
		case int64:
			return x == float64(y)
		case float64:
			return x == y
		}
		return false
	default:
		return a == b
	}
}

func formatFloat(f float64) string {
	if math.IsInf(f, 1) {
		return "inf"
	}
	if math.IsInf(f, -1) {
		return "-inf"
	}
	s := strconv.FormatFloat(f, 'g', -1, 64)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}

// ToDisplayString renders a value the way print() does.
func ToDisplayString(v any) string {
	switch x := v.(type) {
 case *Uncertain: return fmt.Sprintf("uncertain(%d, %d)",x.center,x.radius)
 case *Lazy: return "<lazy>"
 case *Buffer: return fmt.Sprintf("buffer(%d)",x.Len())
 case *Tensor: return fmt.Sprintf("tensor(%v)",x.shape)
 case *Exact: return x.display()
 case *Storage: return "<"+x.kind+">"
 case *Bitset:return fmt.Sprintf("bitset(%d)",x.Len())
	case *Vector: return ToDisplayString(&List{Items:x.Snapshot()})
	case nil:
		return "none"
	case bool:
		if x {
			return "true"
		}
		return "false"
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return formatFloat(x)
	case string:
		return x
	case *List:
		x.mu.Lock()
		items := append([]any(nil), x.Items...)
		x.mu.Unlock()
		parts := make([]string, len(items))
		for i, e := range items {
			parts[i] = ReprString(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *Dict:
		keys := x.Keys()
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			val, _ := x.Get(k)
			parts = append(parts, ReprString(k)+": "+ReprString(val))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case *Function:
		if x.Proto.Kind == bytecode.FunctionKindLambda { return "<lambda>" }
		if x.Proto.Kind == bytecode.FunctionKindProc { return fmt.Sprintf("<proc %s>", x.Proto.Name) }
		return fmt.Sprintf("<func %s>", x.Proto.Name)
	case *Builtin:
		return fmt.Sprintf("<builtin %s>", x.Name)
	case *RangeVal:
		return fmt.Sprintf("range(%d, %d, %d)", x.Start, x.Stop, x.Step)
	case *Task:
		return "<task>"
	default:
		return fmt.Sprintf("%v", v)
	}
}

// ReprString is like ToDisplayString but quotes strings, for use inside
// list/dict rendering (so print([1, "a"]) shows the quotes).
func ReprString(v any) string {
	if s, ok := v.(string); ok {
		return strconv.Quote(s)
	}
	return ToDisplayString(v)
}
