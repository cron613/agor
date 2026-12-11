package vm

import (
	"fmt"
	"math"

	"agor/internal/bytecode"
)

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case int64:
		return float64(x), true
	case float64:
		return x, true
	}
	return 0, false
}

// intArith handles OpAdd/OpSub/OpMul/OpDiv/OpMod for two int64 operands. It's
// split out from binaryArith so vm.loop's dispatch can call it directly for
// the int-int case (by far the most common in numeric code) without paying
// for binaryArith's string/list/float checks first — see the OpAdd..OpMod
// case in vm.go.
func intArith(op bytecode.Op, ai, bi int64) (any, error) {
	switch op {
	case bytecode.OpAdd:
		r := ai + bi
		if ((ai ^ r) & (bi ^ r)) < 0 {
			return nil, fmt.Errorf("integer overflow")
		}
		return r, nil
	case bytecode.OpSub:
		r := ai - bi
		if ((ai ^ bi) & (ai ^ r)) < 0 {
			return nil, fmt.Errorf("integer overflow")
		}
		return r, nil
	case bytecode.OpMul:
		r := ai * bi
		if ai != 0 && bi != 0 && (r/bi != ai || (ai == -1 && bi == math.MinInt64)) {
			return nil, fmt.Errorf("integer overflow")
		}
		return r, nil
	case bytecode.OpDiv:
		if bi == 0 {
			return nil, fmt.Errorf("division by zero")
		}
		if ai == math.MinInt64 && bi == -1 {
			return nil, fmt.Errorf("integer overflow")
		}
		if ai%bi == 0 {
			return ai / bi, nil
		}
		return float64(ai) / float64(bi), nil
	case bytecode.OpMod:
		if bi == 0 {
			return nil, fmt.Errorf("modulo by zero")
		}
		return ai % bi, nil
	}
	return nil, fmt.Errorf("unsupported operator %s", op)
}

func binaryArith(op bytecode.Op, a, b any) (any, error) {
 _,ae:=a.(*Exact);_,be:=b.(*Exact);if ae||be{return exactArith(op,a,b)}
	if ai, ok := a.(int64); ok {
		if bi, ok := b.(int64); ok {
			return intArith(op, ai, bi)
		}
	}

	if op == bytecode.OpAdd {
		if as, ok := a.(string); ok {
			if bs, ok := b.(string); ok {
				return as + bs, nil
			}
			return nil, fmt.Errorf("cannot add string and %s", typeName(b))
		}
		if al, ok := a.(*List); ok {
			if bl, ok := b.(*List); ok {
				// Locked one list at a time (never both at once) so this
				// can't deadlock against a concurrent `b + a` elsewhere.
				al.mu.Lock()
				aItems := append([]any(nil), al.Items...)
				al.mu.Unlock()
				bl.mu.Lock()
				bItems := append([]any(nil), bl.Items...)
				bl.mu.Unlock()
				items := make([]any, 0, len(aItems)+len(bItems))
				items = append(items, aItems...)
				items = append(items, bItems...)
				return &List{Items: items}, nil
			}
			return nil, fmt.Errorf("cannot add list and %s", typeName(b))
		}
	}

	af, ok1 := asFloat(a)
	bf, ok2 := asFloat(b)
	if ok1 && ok2 {
		switch op {
		case bytecode.OpAdd:
			return af + bf, nil
		case bytecode.OpSub:
			return af - bf, nil
		case bytecode.OpMul:
			return af * bf, nil
		case bytecode.OpDiv:
			if bf == 0 {
				return nil, fmt.Errorf("division by zero")
			}
			return af / bf, nil
		case bytecode.OpMod:
			if bf == 0 {
				return nil, fmt.Errorf("modulo by zero")
			}
			return mathMod(af, bf), nil
		}
	}

	return nil, fmt.Errorf("unsupported operand types for %s: '%s' and '%s'", op, typeName(a), typeName(b))
}

func mathMod(a, b float64) float64 {
	m := a - b*float64(int64(a/b))
	return m
}

// intCompare handles OpLt/OpGt/OpLe/OpGe for two int64 operands directly,
// both as a fast path (see the OpLt..OpGe case in vm.go) and so a large
// int64 is compared exactly rather than losing precision through the
// float64 conversion compare()'s general path uses.
func intCompare(op bytecode.Op, ai, bi int64) bool {
	switch op {
	case bytecode.OpLt:
		return ai < bi
	case bytecode.OpGt:
		return ai > bi
	case bytecode.OpLe:
		return ai <= bi
	default: // OpGe
		return ai >= bi
	}
}

func compare(op bytecode.Op, a, b any) (bool, error) {
	if ai, ok := a.(int64); ok {
		if bi, ok := b.(int64); ok {
			return intCompare(op, ai, bi), nil
		}
	}
	if af, ok1 := asFloat(a); ok1 {
		if bf, ok2 := asFloat(b); ok2 {
			switch op {
			case bytecode.OpLt:
				return af < bf, nil
			case bytecode.OpGt:
				return af > bf, nil
			case bytecode.OpLe:
				return af <= bf, nil
			case bytecode.OpGe:
				return af >= bf, nil
			}
		}
	}
	if as, ok1 := a.(string); ok1 {
		if bs, ok2 := b.(string); ok2 {
			switch op {
			case bytecode.OpLt:
				return as < bs, nil
			case bytecode.OpGt:
				return as > bs, nil
			case bytecode.OpLe:
				return as <= bs, nil
			case bytecode.OpGe:
				return as >= bs, nil
			}
		}
	}
	return false, fmt.Errorf("unsupported comparison between '%s' and '%s'", typeName(a), typeName(b))
}

func normalizeIndex(idx int64, length int) (int, error) {
	i := int(idx)
	if i < 0 {
		i += length
	}
	if i < 0 || i >= length {
		return 0, fmt.Errorf("index out of range")
	}
	return i, nil
}

func getIndex(container, idx any) (any, error) {
	switch c := container.(type) {
	case *Buffer: return c.get(idx)
 case *Tensor: return c.get(idx)
 case *Vector: return c.get(idx)
	case *List:
		i, ok := idx.(int64)
		if !ok {
			return nil, fmt.Errorf("list indices must be int, not %s", typeName(idx))
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		pos, err := normalizeIndex(i, len(c.Items))
		if err != nil {
			return nil, err
		}
		return c.Items[pos], nil
	case *Dict:
		if !isHashable(idx) {
			return nil, fmt.Errorf("unhashable key type: '%s'", typeName(idx))
		}
		v, ok := c.Get(idx)
		if !ok {
			return nil, fmt.Errorf("key not found: %s", ReprString(idx))
		}
		return v, nil
	case string:
		i, ok := idx.(int64)
		if !ok {
			return nil, fmt.Errorf("string indices must be int, not %s", typeName(idx))
		}
		runes := []rune(c)
		pos, err := normalizeIndex(i, len(runes))
		if err != nil {
			return nil, err
		}
		return string(runes[pos]), nil
	default:
		return nil, fmt.Errorf("'%s' object is not subscriptable", typeName(container))
	}
}

func setIndex(container, idx, val any) error {
	switch c := container.(type) {
	case *Buffer: return c.set(idx,val)
 case *Tensor: return c.set(idx,val)
 case *Vector: return c.set(idx,val)
	case *List:
		i, ok := idx.(int64)
		if !ok {
			return fmt.Errorf("list indices must be int, not %s", typeName(idx))
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		pos, err := normalizeIndex(i, len(c.Items))
		if err != nil {
			return err
		}
		c.Items[pos] = val
		return nil
	case *Dict:
		if !isHashable(idx) {
			return fmt.Errorf("unhashable key type: '%s'", typeName(idx))
		}
		c.Set(idx, val)
		return nil
	default:
		return fmt.Errorf("'%s' object does not support item assignment", typeName(container))
	}
}

func getAttr(obj any, name string) (any, error) {
	switch o := obj.(type) {
 case *Bitset:return o.attr(name)
	case *Storage: return o.attr(name)
 case *Uncertain: return o.attr(name)
 case *Lazy: return o.attr(name)
 case *Tensor: return o.attr(name)
 case *Vector: return o.attr(name)
	case *List:
		switch name {
		case "push":
			return &Builtin{Name: "push", Fn: func(args []any) (any, error) {
				if len(args) != 1 {
					return nil, fmt.Errorf("push() takes 1 argument")
				}
				o.mu.Lock()
				o.Items = append(o.Items, args[0])
				o.mu.Unlock()
				return nil, nil
			}}, nil
		case "pop":
			return &Builtin{Name: "pop", Fn: func(args []any) (any, error) {
				o.mu.Lock()
				defer o.mu.Unlock()
				if len(o.Items) == 0 {
					return nil, fmt.Errorf("pop from empty list")
				}
				last := o.Items[len(o.Items)-1]
				o.Items = o.Items[:len(o.Items)-1]
				return last, nil
			}}, nil
		}
	case *Dict:
		switch name {
		case "keys":
			return &Builtin{Name: "keys", Fn: func(args []any) (any, error) {
				return &List{Items: o.Keys()}, nil
			}}, nil
		case "get":
			return &Builtin{Name: "get", Fn: func(args []any) (any, error) {
				if len(args) < 1 || len(args) > 2 {
					return nil, fmt.Errorf("get() takes 1 or 2 arguments")
				}
				if v, ok := o.Get(args[0]); ok {
					return v, nil
				}
				if len(args) == 2 {
					return args[1], nil
				}
				return nil, nil
			}}, nil
		case "set":
			return &Builtin{Name: "set", Fn: func(args []any) (any, error) {
				if len(args) != 2 {
					return nil, fmt.Errorf("set() takes 2 arguments")
				}
				if !isHashable(args[0]) {
					return nil, fmt.Errorf("unhashable key type: '%s'", typeName(args[0]))
				}
				o.Set(args[0], args[1])
				return nil, nil
			}}, nil
		}
		// String-keyed dictionaries can also act as lightweight modules:
		// math.sqrt resolves the "sqrt" entry while ordinary dict methods
		// (get/set/keys) retain their method behavior.
		if value, ok := o.Get(name); ok {
			return value, nil
		}
	case *Task:
		switch name {
		case "wait":
			return &Builtin{Name: "wait", Fn: func(args []any) (any, error) {
				if len(args) != 0 {
					return nil, fmt.Errorf("wait() takes no arguments")
				}
				return o.Wait()
			}}, nil
		case "done":
			return &Builtin{Name: "done", Fn: func(args []any) (any, error) {
				if len(args) != 0 {
					return nil, fmt.Errorf("done() takes no arguments")
				}
				return o.Done(), nil
			}}, nil
		}
	}
	return nil, fmt.Errorf("'%s' object has no attribute '%s'", typeName(obj), name)
}
