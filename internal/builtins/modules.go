package builtins

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/big"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"agor/internal/vm"
)

// installModules exposes small, familiar standard-library modules as
// attribute-accessible dictionaries (math.sqrt, statistics.mean, ...).
// This uses the existing attribute and call machinery; it does not add
// source-level imports or pretend Agor already has a module loader.
func installModules(v *vm.VM) {
	mathModule := vm.NewDict()
	constants := map[string]float64{
		"pi": math.Pi, "e": math.E, "tau": 2 * math.Pi,
		"inf": math.Inf(1), "nan": math.NaN,
	}
	for name, value := range constants {
		mathModule.Set(name, value)
	}
	add := func(name string, minArgs, maxArgs int, fn func([]any) (any, error)) {
		mathModule.Set(name, &vm.Builtin{Name: "math."+name, Fn: arity("math."+name, minArgs, maxArgs, fn)})
	}
	unary := func(name string, fn func(float64) float64) {
		add(name, 1, 1, func(args []any) (any, error) {
			x, err := numberArg("math."+name, args[0])
			if err != nil { return nil, err }
			return fn(x), nil
		})
	}
	for name, fn := range map[string]func(float64) float64{
		"sqrt": math.Sqrt, "sin": math.Sin, "cos": math.Cos, "tan": math.Tan,
		"asin": math.Asin, "acos": math.Acos, "atan": math.Atan,
		"sinh": math.Sinh, "cosh": math.Cosh, "tanh": math.Tanh,
		"exp": math.Exp, "log10": math.Log10, "log2": math.Log2,
		"fabs": math.Abs,
	} { unary(name, fn) }
	for name, fn := range map[string]func(float64) float64{
		"floor": math.Floor, "ceil": math.Ceil, "trunc": math.Trunc,
	} {
		name, fn := name, fn
		add(name, 1, 1, func(args []any) (any, error) {
			x, err := numberArg("math."+name, args[0]); if err != nil { return nil, err }
			rounded := fn(x)
			if math.IsNaN(rounded) || math.IsInf(rounded, 0) || rounded >= 9223372036854775808.0 || rounded < -9223372036854775808.0 {
				return nil, fmt.Errorf("math.%s() result out of int64 range", name)
			}
			return int64(rounded), nil
		})
	}
	add("log", 1, 2, func(args []any) (any, error) {
		x, err := numberArg("math.log", args[0]); if err != nil { return nil, err }
		if len(args) == 1 { return math.Log(x), nil }
		base, err := numberArg("math.log", args[1]); if err != nil { return nil, err }
		return math.Log(x) / math.Log(base), nil
	})
	add("pow", 2, 2, func(args []any) (any, error) {
		a, err := numberArg("math.pow", args[0]); if err != nil { return nil, err }
		b, err := numberArg("math.pow", args[1]); if err != nil { return nil, err }
		return math.Pow(a, b), nil
	})
	add("atan2", 2, 2, func(args []any) (any, error) {
		y, err := numberArg("math.atan2", args[0]); if err != nil { return nil, err }
		x, err := numberArg("math.atan2", args[1]); if err != nil { return nil, err }
		return math.Atan2(y, x), nil
	})
	add("hypot", 0, -1, func(args []any) (any, error) {
		result := 0.0
		for _, arg := range args { x, err := numberArg("math.hypot", arg); if err != nil { return nil, err }; result = math.Hypot(result, x) }
		return result, nil
	})
	add("degrees", 1, 1, func(args []any) (any, error) {
		x, err := numberArg("math.degrees", args[0]); if err != nil { return nil, err }
		return x * 180 / math.Pi, nil
	})
	add("radians", 1, 1, func(args []any) (any, error) {
		x, err := numberArg("math.radians", args[0]); if err != nil { return nil, err }
		return x * math.Pi / 180, nil
	})
	add("isfinite", 1, 1, func(args []any) (any, error) {
		x, err := numberArg("math.isfinite", args[0]); if err != nil { return nil, err }; return !math.IsInf(x, 0) && !math.IsNaN(x), nil
	})
	add("isinf", 1, 1, func(args []any) (any, error) {
		x, err := numberArg("math.isinf", args[0]); if err != nil { return nil, err }; return math.IsInf(x, 0), nil
	})
	add("isnan", 1, 1, func(args []any) (any, error) {
		x, err := numberArg("math.isnan", args[0]); if err != nil { return nil, err }; return math.IsNaN(x), nil
	})
	add("factorial", 1, 1, func(args []any) (any, error) {
		n, ok := args[0].(int64); if !ok || n < 0 { return nil, fmt.Errorf("math.factorial() requires a non-negative int") }
		result := big.NewInt(1)
		for i := int64(2); i <= n; i++ { result.Mul(result, big.NewInt(i)); if !result.IsInt64() { return nil, fmt.Errorf("math.factorial() integer overflow") } }
		return result.Int64(), nil
	})
	add("gcd", 0, -1, func(args []any) (any, error) {
		result := big.NewInt(0)
		for _, arg := range args {
			n, ok := arg.(int64); if !ok { return nil, fmt.Errorf("math.gcd() arguments must be ints") }
			value := big.NewInt(n); value.Abs(value)
			result.GCD(nil, nil, result, value)
		}
		if !result.IsInt64() { return nil, fmt.Errorf("math.gcd() integer overflow") }
		return result.Int64(), nil
	})
	add("lcm", 0, -1, func(args []any) (any, error) {
		result := int64(1)
		for _, arg := range args {
			n, ok := arg.(int64); if !ok { return nil, fmt.Errorf("math.lcm() arguments must be ints") }
			if result == 0 || n == 0 { result = 0; continue }
			a := big.NewInt(result); a.Abs(a)
			b := big.NewInt(n); b.Abs(b)
			a.Div(a, new(big.Int).GCD(nil, nil, a, b)); a.Mul(a, b)
			if !a.IsInt64() { return nil, fmt.Errorf("math.lcm() integer overflow") }
			result = a.Int64()
		}
		return result, nil
	})
	v.RegisterBuiltin("math", mathModule)

	stats := vm.NewDict()
	statsFn := func(name string, minArgs, maxArgs int, fn func([]any) (any, error)) {
		stats.Set(name, &vm.Builtin{Name: "statistics."+name, Fn: arity("statistics."+name, minArgs, maxArgs, fn)})
	}
	numeric := func(name string, args []any) ([]float64, error) {
		if len(args) != 1 { return nil, fmt.Errorf("statistics.%s() takes exactly 1 argument", name) }
		list, ok := args[0].(*vm.List); if !ok { return nil, fmt.Errorf("statistics.%s() argument must be a list", name) }
		items := list.Snapshot()
		if len(items) == 0 { return nil, fmt.Errorf("statistics.%s() requires at least one data point", name) }
		values := make([]float64, len(items))
		for i, item := range items { x, err := numberArg("statistics."+name, item); if err != nil { return nil, err }; values[i] = x }
		return values, nil
	}
	statsFn("mean", 1, 1, func(args []any) (any, error) {
		xs, err := numeric("mean", args); if err != nil { return nil, err }
		total := 0.0; for _, x := range xs { total += x }; return total / float64(len(xs)), nil
	})
	statsFn("median", 1, 1, func(args []any) (any, error) {
		xs, err := numeric("median", args); if err != nil { return nil, err }
		sort.Float64s(xs); n := len(xs)
		if n%2 == 1 { return xs[n/2], nil }
		return (xs[n/2-1] + xs[n/2]) / 2, nil
	})
	for _, sample := range []bool{false, true} {
		sample := sample
		prefix := "p"
		if sample { prefix = "" }
		statsFn(prefix+"variance", 1, 1, func(args []any) (any, error) {
			xs, err := numeric(prefix+"variance", args); if err != nil { return nil, err }
			if sample && len(xs) < 2 { return nil, fmt.Errorf("statistics.variance() requires at least two data points") }
			mean := 0.0; for _, x := range xs { mean += x }; mean /= float64(len(xs))
			total := 0.0; for _, x := range xs { d := x-mean; total += d*d }
			denom := len(xs); if sample { denom-- }; return total / float64(denom), nil
		})
		statsFn(prefix+"stdev", 1, 1, func(args []any) (any, error) {
			xs, err := numeric(prefix+"stdev", args); if err != nil { return nil, err }
			if sample && len(xs) < 2 { return nil, fmt.Errorf("statistics.stdev() requires at least two data points") }
			mean := 0.0; for _, x := range xs { mean += x }; mean /= float64(len(xs))
			total := 0.0; for _, x := range xs { d := x-mean; total += d*d }
			denom := len(xs); if sample { denom-- }; return math.Sqrt(total / float64(denom)), nil
		})
	}
	v.RegisterBuiltin("statistics", stats)

	jsonModule := vm.NewDict()
	jsonModule.Set("dumps", &vm.Builtin{Name: "json.dumps", Fn: arity("json.dumps", 1, 1, func(args []any) (any, error) {
		var out bytes.Buffer
		if err := encodeJSON(&out, args[0]); err != nil { return nil, fmt.Errorf("json.dumps(): %w", err) }
		return out.String(), nil
	})})
	jsonModule.Set("loads", &vm.Builtin{Name: "json.loads", Fn: arity("json.loads", 1, 1, func(args []any) (any, error) {
		source, ok := args[0].(string)
		if !ok { return nil, fmt.Errorf("json.loads() argument must be a string") }
		decoder := json.NewDecoder(strings.NewReader(source))
		decoder.UseNumber()
		value, err := decodeJSON(decoder)
		if err != nil { return nil, fmt.Errorf("json.loads(): %w", err) }
		if _, err := decoder.Token(); err == nil {
			return nil, fmt.Errorf("json.loads(): unexpected trailing JSON data")
		} else if err != io.EOF {
			return nil, fmt.Errorf("json.loads(): %w", err)
		}
		return value, nil
	})})
	v.RegisterBuiltin("json", jsonModule)

	randomModule := vm.NewDict()
	var randomMu sync.Mutex
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	randomFn := func(name string, minArgs, maxArgs int, fn func([]any) (any, error)) {
		randomModule.Set(name, &vm.Builtin{Name: "random."+name, Fn: arity("random."+name, minArgs, maxArgs, fn)})
	}
	randomFn("random", 0, 0, func(args []any) (any, error) {
		randomMu.Lock(); defer randomMu.Unlock(); return rng.Float64(), nil
	})
	randomFn("randint", 2, 2, func(args []any) (any, error) {
		lo, ok1 := args[0].(int64); hi, ok2 := args[1].(int64)
		if !ok1 || !ok2 || hi < lo { return nil, fmt.Errorf("random.randint() requires integer bounds with a <= b") }
		if hi == int64(^uint64(0)>>1) { return nil, fmt.Errorf("random.randint() upper bound is too large") }
		randomMu.Lock(); defer randomMu.Unlock()
		return lo + rng.Int63n(hi-lo+1), nil
	})
	randomFn("uniform", 2, 2, func(args []any) (any, error) {
		a, err := numberArg("random.uniform", args[0]); if err != nil { return nil, err }
		b, err := numberArg("random.uniform", args[1]); if err != nil { return nil, err }
		randomMu.Lock(); defer randomMu.Unlock()
		return a + (b-a)*rng.Float64(), nil
	})
	randomFn("randrange", 1, 3, func(args []any) (any, error) {
		toInt := func(v any) (int64, bool) { n, ok := v.(int64); return n, ok }
		start, stop, step := int64(0), int64(0), int64(1)
		switch len(args) {
		case 1: var ok bool; stop, ok = toInt(args[0]); if !ok { return nil, fmt.Errorf("random.randrange() arguments must be ints") }
		case 2: var ok bool; start, ok = toInt(args[0]); if !ok { return nil, fmt.Errorf("random.randrange() arguments must be ints") }; stop, ok = toInt(args[1]); if !ok { return nil, fmt.Errorf("random.randrange() arguments must be ints") }
		case 3: var ok bool; start, ok = toInt(args[0]); if !ok { return nil, fmt.Errorf("random.randrange() arguments must be ints") }; stop, ok = toInt(args[1]); if !ok { return nil, fmt.Errorf("random.randrange() arguments must be ints") }; step, ok = toInt(args[2]); if !ok { return nil, fmt.Errorf("random.randrange() arguments must be ints") }
		}
		if step == 0 { return nil, fmt.Errorf("random.randrange() step must not be zero") }
		count := new(big.Int)
		delta := new(big.Int)
		if step > 0 && start < stop { delta.Sub(big.NewInt(stop), big.NewInt(start)); count.Add(delta, big.NewInt(step-1)); count.Div(count, big.NewInt(step)) }
		if step < 0 && start > stop { delta.Sub(big.NewInt(start), big.NewInt(stop)); absStep := new(big.Int).Neg(big.NewInt(step)); count.Add(delta, new(big.Int).Sub(absStep, big.NewInt(1))); count.Div(count, absStep) }
		if count.Sign() <= 0 || !count.IsInt64() { return nil, fmt.Errorf("random.randrange() empty or excessively large range") }
		randomMu.Lock(); index := rng.Int63n(count.Int64()); randomMu.Unlock()
		value := new(big.Int).Mul(big.NewInt(index), big.NewInt(step)); value.Add(value, big.NewInt(start))
		if !value.IsInt64() { return nil, fmt.Errorf("random.randrange() result overflow") }
		return value.Int64(), nil
	})
	randomFn("choice", 1, 1, func(args []any) (any, error) {
		switch seq := args[0].(type) {
		case *vm.List:
			items := seq.Snapshot(); if len(items) == 0 { return nil, fmt.Errorf("random.choice() cannot choose from an empty sequence") }
			randomMu.Lock(); index := rng.Intn(len(items)); randomMu.Unlock(); return items[index], nil
		case string:
			runes := []rune(seq); if len(runes) == 0 { return nil, fmt.Errorf("random.choice() cannot choose from an empty sequence") }
			randomMu.Lock(); index := rng.Intn(len(runes)); randomMu.Unlock(); return string(runes[index]), nil
		default: return nil, fmt.Errorf("random.choice() requires a list or string")
		}
	})
	randomFn("seed", 1, 1, func(args []any) (any, error) {
		seed, ok := args[0].(int64); if !ok { return nil, fmt.Errorf("random.seed() requires an int") }
		randomMu.Lock(); rng.Seed(seed); randomMu.Unlock(); return nil, nil
	})
	v.RegisterBuiltin("random", randomModule)
}

func arity(name string, minArgs, maxArgs int, fn func([]any) (any, error)) func([]any) (any, error) {
	return func(args []any) (any, error) {
		if len(args) < minArgs || (maxArgs >= 0 && len(args) > maxArgs) {
			if minArgs == maxArgs { return nil, fmt.Errorf("%s() takes exactly %d argument(s)", name, minArgs) }
			if maxArgs < 0 { return nil, fmt.Errorf("%s() takes at least %d argument(s)", name, minArgs) }
			return nil, fmt.Errorf("%s() takes %d to %d arguments", name, minArgs, maxArgs)
		}
		return fn(args)
	}
}

func numberArg(name string, value any) (float64, error) {
	switch n := value.(type) {
	case int64: return float64(n), nil
	case float64: return n, nil
	default: return 0, fmt.Errorf("%s() argument must be a number, not %s", name, vm.TypeName(value))
	}
}

// encodeJSON serializes only Agor's JSON-compatible values. Unsupported
// runtime objects fail explicitly rather than being stringified silently.
func encodeJSON(out *bytes.Buffer, value any) error {
	switch x := value.(type) {
	case nil: out.WriteString("null")
	case bool: if x { out.WriteString("true") } else { out.WriteString("false") }
	case int64: out.WriteString(strconv.FormatInt(x, 10))
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) { return fmt.Errorf("non-finite floats are not valid JSON") }
		out.WriteString(strconv.FormatFloat(x, 'g', -1, 64))
	case string:
		encoded, _ := json.Marshal(x); out.Write(encoded)
	case *vm.List:
		out.WriteByte('[')
		for i, item := range x.Snapshot() {
			if i > 0 { out.WriteByte(',') }
			if err := encodeJSON(out, item); err != nil { return err }
		}
		out.WriteByte(']')
	case *vm.Dict:
		out.WriteByte('{')
		keys := x.Keys()
		first := true
		for _, key := range keys {
			name, ok := key.(string)
			if !ok { return fmt.Errorf("JSON object keys must be strings") }
			value, _ := x.Get(key)
			if !first { out.WriteByte(',') }; first = false
			encoded, _ := json.Marshal(name); out.Write(encoded); out.WriteByte(':')
			if err := encodeJSON(out, value); err != nil { return err }
		}
		out.WriteByte('}')
	default:
		return fmt.Errorf("value of type %s is not JSON serializable", vm.TypeName(value))
	}
	return nil
}

func decodeJSON(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil { return nil, err }
	switch x := token.(type) {
	case nil: return nil, nil
	case bool: return x, nil
	case string: return x, nil
	case json.Number:
		if i, err := x.Int64(); err == nil { return i, nil }
		f, err := x.Float64(); if err != nil { return nil, err }; return f, nil
	case json.Delim:
		switch x {
		case '[':
			items := []any{}
			for decoder.More() { value, err := decodeJSON(decoder); if err != nil { return nil, err }; items = append(items, value) }
			if _, err := decoder.Token(); err != nil { return nil, err }
			return &vm.List{Items: items}, nil
		case '{':
			result := vm.NewDict()
			for decoder.More() {
				keyToken, err := decoder.Token(); if err != nil { return nil, err }
				key, ok := keyToken.(string); if !ok { return nil, fmt.Errorf("object key is not a string") }
				value, err := decodeJSON(decoder); if err != nil { return nil, err }
				result.Set(key, value)
			}
			if _, err := decoder.Token(); err != nil { return nil, err }
			return result, nil
		}
	}
	return nil, fmt.Errorf("unsupported JSON token")
}
