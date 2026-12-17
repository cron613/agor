// Package builtins wires Agor's native global functions (print, len,
// range, input, str, int, float, type) into a VM's global scope. Kept
// separate from package vm so the VM core has no I/O dependency.
package builtins

import (
	"bufio"
	"fmt"
	"io"
	"math/big"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"agor/internal/vm"
)

// Install registers every builtin, including native aggregation helpers and
// task coordination helpers, into v. It reads input from in and writes
// print() output to out.
func Install(v *vm.VM, out io.Writer, in io.Reader) {
	reader := bufio.NewReader(in)
	// Builtins are shared with every spawned child VM. A single lock keeps
	// a print line intact and prevents two tasks from racing the buffered
	// input reader (or the host Writer, which may not be concurrency-safe).
	var ioMu sync.Mutex
	// A stopwatch belongs to one VM installation and is shared with its
	// spawned child VMs through their shared builtin table. The mutex keeps
	// start/stop well-defined even when timing code runs in a task.
	var clockMu sync.Mutex
	var clockStarted time.Time

	reg := func(name string, fn func(args []any) (any, error)) {
		v.RegisterBuiltin(name, &vm.Builtin{Name: name, Fn: fn})
	}

	reg("print", func(args []any) (any, error) {
		parts := make([]string, len(args))
		for i, a := range args {
			parts[i] = vm.ToDisplayString(a)
		}
		ioMu.Lock()
		defer ioMu.Unlock()
		fmt.Fprintln(out, strings.Join(parts, " "))
		return nil, nil
	})

	reg("len", func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("len() takes exactly 1 argument")
		}
		switch x := args[0].(type) {
		case *vm.List:
			return int64(x.Len()), nil
		case *vm.Dict:
			return int64(x.Len()), nil
		case string:
			return int64(len([]rune(x))), nil
		default:
			return nil, fmt.Errorf("object of type '%s' has no len()", vm.ToDisplayString(x))
		}
	})

	// wait_all is the join primitive for a batch of spawn calls. Tasks are
	// already running concurrently; this only waits for them and returns
	// results in input order, making parallel work deterministic to consume.
	reg("wait_all", func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("wait_all() takes exactly 1 argument")
		}
		tasks, ok := args[0].(*vm.List)
		if !ok {
			return nil, fmt.Errorf("wait_all() argument must be a list of tasks")
		}
		items := tasks.Snapshot()
		results := make([]any, len(items))
		for i, item := range items {
			task, ok := item.(*vm.Task)
			if !ok {
				return nil, fmt.Errorf("wait_all() item %d must be task, not %s", i, vm.TypeName(item))
			}
			result, err := task.Wait()
			if err != nil {
				return nil, err
			}
			results[i] = result
		}
		return &vm.List{Items: results}, nil
	})

	// sum/min/max run their full scan in Go instead of interpreting an Agor
	// loop one bytecode instruction at a time. Besides being faster for data
	// processing, they preserve Agor's integer-overflow behavior.
	reg("sum", func(args []any) (any, error) {
		if r, ok, err := rangeArg("sum", args); err != nil {
			return nil, err
		} else if ok {
			return sumRange(r)
		}
		items, err := numericListArg("sum", args)
		if err != nil {
			return nil, err
		}
		var totalInt int64
		var totalFloat float64
		isFloat := false
		for _, item := range items {
			switch n := item.(type) {
			case int64:
				if isFloat {
					totalFloat += float64(n)
					continue
				}
				next := totalInt + n
				if ((totalInt ^ next) & (n ^ next)) < 0 {
					return nil, fmt.Errorf("integer overflow")
				}
				totalInt = next
			case float64:
				if !isFloat {
					totalFloat = float64(totalInt)
					isFloat = true
				}
				totalFloat += n
			}
		}
		if isFloat {
			return totalFloat, nil
		}
		return totalInt, nil
	})

	for _, spec := range []struct {
		name string
		pick func(any, any) bool
	}{
		{"min", numericLess},
		{"max", func(a, b any) bool { return numericLess(b, a) }},
	} {
		name, pick := spec.name, spec.pick
		reg(name, func(args []any) (any, error) {
			if r, ok, err := rangeArg(name, args); err != nil {
				return nil, err
			} else if ok {
				lo, hi, err := rangeBounds(r)
				if err != nil {
					return nil, err
				}
				if name == "min" {
					return lo, nil
				}
				return hi, nil
			}
			items, err := numericListArg(name, args)
			if err != nil {
				return nil, err
			}
			if len(items) == 0 {
				return nil, fmt.Errorf("%s() argument must not be empty", name)
			}
			best := items[0]
			for _, item := range items[1:] {
				if pick(item, best) {
					best = item
				}
			}
			return best, nil
		})
	}

	reg("range", func(args []any) (any, error) {
		toInt := func(v any) (int64, error) {
			i, ok := v.(int64)
			if !ok {
				return 0, fmt.Errorf("range() arguments must be int")
			}
			return i, nil
		}
		switch len(args) {
		case 1:
			stop, err := toInt(args[0])
			if err != nil {
				return nil, err
			}
			return &vm.RangeVal{Start: 0, Stop: stop, Step: 1}, nil
		case 2:
			start, err := toInt(args[0])
			if err != nil {
				return nil, err
			}
			stop, err := toInt(args[1])
			if err != nil {
				return nil, err
			}
			return &vm.RangeVal{Start: start, Stop: stop, Step: 1}, nil
		case 3:
			start, err := toInt(args[0])
			if err != nil {
				return nil, err
			}
			stop, err := toInt(args[1])
			if err != nil {
				return nil, err
			}
			step, err := toInt(args[2])
			if err != nil {
				return nil, err
			}
			if step == 0 {
				return nil, fmt.Errorf("range() step must not be zero")
			}
			return &vm.RangeVal{Start: start, Stop: stop, Step: step}, nil
		default:
			return nil, fmt.Errorf("range() takes 1 to 3 arguments")
		}
	})

	reg("random", func(args []any) (any, error) {
		// random(max) -> 0..max-1 ; random(min, max) -> min..max (inclusive),
		// which is the form a number-guessing game wants.
		switch len(args) {
		case 1:
			max, ok := args[0].(int64)
			if !ok || max <= 0 {
				return nil, fmt.Errorf("random() argument must be a positive int")
			}
			return int64(rand.Int63n(max)), nil
		case 2:
			lo, ok1 := args[0].(int64)
			hi, ok2 := args[1].(int64)
			if !ok1 || !ok2 || hi < lo {
				return nil, fmt.Errorf("random(min, max) requires int min <= max")
			}
			return lo + int64(rand.Int63n(hi-lo+1)), nil
		default:
			return nil, fmt.Errorf("random() takes 1 or 2 arguments")
		}
	})

	reg("input", func(args []any) (any, error) {
		ioMu.Lock()
		defer ioMu.Unlock()
		if len(args) > 0 {
			fmt.Fprint(out, vm.ToDisplayString(args[0]))
		}
		line, err := reader.ReadString('\n')
		if err != nil && line == "" {
			if err == io.EOF {
				return "", nil
			}
			return nil, err
		}
		return strings.TrimRight(line, "\r\n"), nil
	})

	reg("str", func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("str() takes exactly 1 argument")
		}
		return vm.ToDisplayString(args[0]), nil
	})

	reg("int", func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("int() takes exactly 1 argument")
		}
		switch x := args[0].(type) {
		case int64:
			return x, nil
		case float64:
			return int64(x), nil
		case bool:
			if x {
				return int64(1), nil
			}
			return int64(0), nil
		case string:
			v, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
			if err != nil {
				return nil, fmt.Errorf("invalid literal for int(): %q", x)
			}
			return v, nil
		default:
			return nil, fmt.Errorf("cannot convert '%s' to int", vm.ToDisplayString(x))
		}
	})

	reg("float", func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("float() takes exactly 1 argument")
		}
		switch x := args[0].(type) {
		case int64:
			return float64(x), nil
		case float64:
			return x, nil
		case string:
			v, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
			if err != nil {
				return nil, fmt.Errorf("invalid literal for float(): %q", x)
			}
			return v, nil
		default:
			return nil, fmt.Errorf("cannot convert '%s' to float", vm.ToDisplayString(x))
		}
	})

	reg("clock", func(args []any) (any, error) {
		if len(args) != 0 {
			return nil, fmt.Errorf("clock() takes no arguments")
		}
		return float64(time.Now().UnixNano()) / 1e9, nil
	})

	reg("clock_start", func(args []any) (any, error) {
		if len(args) != 0 {
			return nil, fmt.Errorf("clock_start() takes no arguments")
		}
		clockMu.Lock()
		clockStarted = time.Now()
		clockMu.Unlock()
		return nil, nil
	})

	reg("clock_stop", func(args []any) (any, error) {
		if len(args) != 0 {
			return nil, fmt.Errorf("clock_stop() takes no arguments")
		}
		clockMu.Lock()
		started := clockStarted
		clockMu.Unlock()
		if started.IsZero() {
			return nil, fmt.Errorf("clock_stop() called before clock_start()")
		}
		return time.Since(started).Seconds(), nil
	})

	// read_file reads a whole file as a string. No sandboxing: `agor run`
	// already has ordinary filesystem access, so this doesn't grant a
	// script anything the CLI invocation itself didn't already have.
	reg("read_file", func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("read_file() takes exactly 1 argument")
		}
		path, ok := args[0].(string)
		if !ok {
			return nil, fmt.Errorf("read_file() argument must be a string")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read_file(): %v", err)
		}
		return string(data), nil
	})

	reg("type", func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("type() takes exactly 1 argument")
		}
		return vm.TypeName(args[0]), nil
	})

	installModules(v)
}

// numericListArg validates the one-list input shared by native numeric
// aggregations. A snapshot lets spawned tasks mutate the original list
// safely while the aggregation works on a stable input.
func numericListArg(name string, args []any) ([]any, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("%s() takes exactly 1 argument", name)
	}
	list, ok := args[0].(*vm.List)
	if !ok {
		return nil, fmt.Errorf("%s() argument must be a list", name)
	}
	items := list.Snapshot()
	for _, item := range items {
		if _, ok := asNumber(item); !ok {
			return nil, fmt.Errorf("%s() items must be numbers, not %s", name, vm.TypeName(item))
		}
	}
	return items, nil
}

// rangeArg recognizes the fast aggregation form without making range values
// materialize into a list. The list path remains available for arbitrary
// numeric data.
func rangeArg(name string, args []any) (*vm.RangeVal, bool, error) {
	if len(args) != 1 {
		return nil, false, fmt.Errorf("%s() takes exactly 1 argument", name)
	}
	r, ok := args[0].(*vm.RangeVal)
	return r, ok, nil
}

// rangeCount calculates the number of terms with big.Int so even ranges
// whose endpoint difference would overflow int64 are handled correctly.
func rangeCount(r *vm.RangeVal) *big.Int {
	start := big.NewInt(r.Start)
	stop := big.NewInt(r.Stop)
	step := big.NewInt(r.Step)
	delta := new(big.Int)
	stepAbs := new(big.Int).Set(step)
	if r.Step > 0 {
		if r.Start >= r.Stop {
			return big.NewInt(0)
		}
		delta.Sub(stop, start)
	} else {
		if r.Start <= r.Stop {
			return big.NewInt(0)
		}
		delta.Sub(start, stop)
		stepAbs.Neg(stepAbs)
	}
	// ceil(delta / abs(step))
	delta.Add(delta, new(big.Int).Sub(stepAbs, big.NewInt(1)))
	return delta.Quo(delta, stepAbs)
}

func rangeBounds(r *vm.RangeVal) (int64, int64, error) {
	n := rangeCount(r)
	if n.Sign() == 0 {
		return 0, 0, fmt.Errorf("range aggregation argument must not be empty")
	}
	end, err := rangeLast(r, n)
	if err != nil {
		return 0, 0, err
	}
	if r.Step > 0 {
		return r.Start, end, nil
	}
	return end, r.Start, nil
}

func rangeLast(r *vm.RangeVal, n *big.Int) (int64, error) {
	last := big.NewInt(r.Start)
	last.Add(last, new(big.Int).Mul(new(big.Int).Sub(n, big.NewInt(1)), big.NewInt(r.Step)))
	if !last.IsInt64() {
		return 0, fmt.Errorf("integer overflow")
	}
	return last.Int64(), nil
}

// sumRange uses the arithmetic-series formula n * (first + last) / 2.
// It keeps all intermediates in big.Int to preserve Agor's checked int64
// arithmetic semantics while making even billion-element ranges constant
// time.
func sumRange(r *vm.RangeVal) (any, error) {
	n := rangeCount(r)
	if n.Sign() == 0 {
		return int64(0), nil
	}
	last, err := rangeLast(r, n)
	if err != nil {
		return nil, err
	}
	total := new(big.Int).Add(big.NewInt(r.Start), big.NewInt(last))
	total.Mul(total, n)
	total.Quo(total, big.NewInt(2))
	if !total.IsInt64() {
		return nil, fmt.Errorf("integer overflow")
	}
	return total.Int64(), nil
}

func asNumber(value any) (float64, bool) {
	switch n := value.(type) {
	case int64:
		return float64(n), true
	case float64:
		return n, true
	default:
		return 0, false
	}
}

// numericLess keeps pure-int comparisons exact; mixed numeric comparisons
// intentionally follow the VM's existing int/float comparison semantics.
func numericLess(a, b any) bool {
	if ai, ok := a.(int64); ok {
		if bi, ok := b.(int64); ok {
			return ai < bi
		}
	}
	af, _ := asNumber(a)
	bf, _ := asNumber(b)
	return af < bf
}
