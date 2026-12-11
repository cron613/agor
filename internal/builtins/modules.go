package builtins

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"agor/internal/vm"
)

// installModules exposes small, familiar standard-library modules as
// attribute-accessible dictionaries (math.sqrt, statistics.mean, ...).
// This uses the existing attribute and call machinery; it does not add
// source-level imports or pretend Agor already has a module loader.
func installModules(v *vm.VM) {
 installEntropy(v)
 installBits(v)
	mathModule := vm.NewDict()
	constants := map[string]float64{
		"pi": math.Pi, "e": math.E, "tau": 2 * math.Pi,
		"inf": math.Inf(1), "nan": math.NaN(),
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

	// Portable, read-only environment and path helpers.
	osModule := vm.NewDict()
	osFn := func(name string, minArgs, maxArgs int, fn func([]any) (any, error)) {
		osModule.Set(name, &vm.Builtin{Name: "os."+name, Fn: arity("os."+name, minArgs, maxArgs, fn)})
	}
	osFn("getcwd", 0, 0, func(args []any) (any, error) { return os.Getwd() })
	osFn("getenv", 1, 2, func(args []any) (any, error) {
		key, ok := args[0].(string); if !ok { return nil, fmt.Errorf("os.getenv() name must be a string") }
		value, exists := os.LookupEnv(key); if exists { return value, nil }
		if len(args) == 2 { return args[1], nil }; return "", nil
	})
	osFn("listdir", 0, 1, func(args []any) (any, error) {
		path := "."; if len(args) == 1 { p, ok := args[0].(string); if !ok { return nil, fmt.Errorf("os.listdir() path must be a string") }; path = p }
		entries, err := os.ReadDir(path); if err != nil { return nil, err }
		items := make([]any, len(entries)); for i, entry := range entries { items[i] = entry.Name() }; return &vm.List{Items: items}, nil
	})
	osFn("exists", 1, 1, func(args []any) (any, error) { p, ok := args[0].(string); if !ok { return nil, fmt.Errorf("os.exists() path must be a string") }; _, err := os.Stat(p); return err == nil, nil })
	osFn("isfile", 1, 1, func(args []any) (any, error) { p, ok := args[0].(string); if !ok { return nil, fmt.Errorf("os.isfile() path must be a string") }; info, err := os.Stat(p); return err == nil && info.Mode().IsRegular(), nil })
	osFn("isdir", 1, 1, func(args []any) (any, error) { p, ok := args[0].(string); if !ok { return nil, fmt.Errorf("os.isdir() path must be a string") }; info, err := os.Stat(p); return err == nil && info.IsDir(), nil })
	v.RegisterBuiltin("os", osModule)

	pathModule := vm.NewDict()
	pathFn := func(name string, minArgs, maxArgs int, fn func([]any) (any, error)) { pathModule.Set(name, &vm.Builtin{Name: "pathlib."+name, Fn: arity("pathlib."+name, minArgs, maxArgs, fn)}) }
	pathArg := func(name string, value any) (string, error) { p, ok := value.(string); if !ok { return "", fmt.Errorf("pathlib.%s() path must be a string", name) }; return p, nil }
	pathFn("Path", 1, 1, func(args []any) (any, error) { p, err := pathArg("Path", args[0]); if err != nil { return nil, err }; return filepath.Clean(p), nil })
	pathFn("name", 1, 1, func(args []any) (any, error) { p, err := pathArg("name", args[0]); if err != nil { return nil, err }; return filepath.Base(p), nil })
	pathFn("parent", 1, 1, func(args []any) (any, error) { p, err := pathArg("parent", args[0]); if err != nil { return nil, err }; return filepath.Dir(p), nil })
	pathFn("suffix", 1, 1, func(args []any) (any, error) { p, err := pathArg("suffix", args[0]); if err != nil { return nil, err }; return filepath.Ext(p), nil })
	pathFn("stem", 1, 1, func(args []any) (any, error) { p, err := pathArg("stem", args[0]); if err != nil { return nil, err }; return strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), nil })
	pathFn("join", 1, -1, func(args []any) (any, error) { parts := make([]string, len(args)); for i, arg := range args { p, err := pathArg("join", arg); if err != nil { return nil, err }; parts[i] = p }; return filepath.Join(parts...), nil })
	pathFn("exists", 1, 1, func(args []any) (any, error) { p, err := pathArg("exists", args[0]); if err != nil { return nil, err }; _, err = os.Stat(p); return err == nil, nil })
	pathFn("is_file", 1, 1, func(args []any) (any, error) { p, err := pathArg("is_file", args[0]); if err != nil { return nil, err }; info, err := os.Stat(p); return err == nil && info.Mode().IsRegular(), nil })
	pathFn("is_dir", 1, 1, func(args []any) (any, error) { p, err := pathArg("is_dir", args[0]); if err != nil { return nil, err }; info, err := os.Stat(p); return err == nil && info.IsDir(), nil })
	v.RegisterBuiltin("pathlib", pathModule)

	sysModule := vm.NewDict()
	sysModule.Set("platform", runtime.GOOS); sysModule.Set("implementation", "Agor"); sysModule.Set("version", "0.x")
	sysModule.Set("maxint", int64(9223372036854775807)); sysModule.Set("argv", &vm.List{Items: []any{}})
	v.RegisterBuiltin("sys", sysModule)

	dateModule := vm.NewDict()
	dateModule.Set("now", &vm.Builtin{Name: "datetime.now", Fn: arity("datetime.now", 0, 0, func(args []any) (any, error) { return datetimeValue(time.Now(), true), nil })})
	dateModule.Set("today", &vm.Builtin{Name: "datetime.today", Fn: arity("datetime.today", 0, 0, func(args []any) (any, error) { return datetimeValue(time.Now(), false), nil })})
	dateModule.Set("from_timestamp", &vm.Builtin{Name: "datetime.from_timestamp", Fn: arity("datetime.from_timestamp", 1, 1, func(args []any) (any, error) {
		seconds, err := numberArg("datetime.from_timestamp", args[0]); if err != nil { return nil, err }
		return datetimeValue(time.Unix(0, int64(seconds*1e9)).Local(), true), nil
	})})
	v.RegisterBuiltin("datetime", dateModule)

	reModule := vm.NewDict()
	reFn := func(name string, minArgs, maxArgs int, fn func([]any) (any, error)) {
		reModule.Set(name, &vm.Builtin{Name: "re."+name, Fn: arity("re."+name, minArgs, maxArgs, fn)})
	}
	compilePattern := func(name string, args []any) (*regexp.Regexp, string, error) {
		pattern, ok := args[0].(string); if !ok { return nil, "", fmt.Errorf("re.%s() pattern must be a string", name) }
		text, ok := args[len(args)-1].(string); if !ok { return nil, "", fmt.Errorf("re.%s() text must be a string", name) }
		r, err := regexp.Compile(pattern); if err != nil { return nil, "", fmt.Errorf("re.%s(): %w", name, err) }
		return r, text, nil
	}
	reFn("search", 2, 2, func(args []any) (any, error) {
		r, text, err := compilePattern("search", args); if err != nil { return nil, err }
		loc := r.FindStringIndex(text); if loc == nil { return nil, nil }
		result := vm.NewDict(); result.Set("match", text[loc[0]:loc[1]]); result.Set("start", int64(loc[0])); result.Set("end", int64(loc[1])); return result, nil
	})
	reFn("match", 2, 2, func(args []any) (any, error) {
		r, text, err := compilePattern("match", args); if err != nil { return nil, err }
		loc := r.FindStringIndex(text); if loc == nil || loc[0] != 0 { return nil, nil }
		result := vm.NewDict(); result.Set("match", text[loc[0]:loc[1]]); result.Set("start", int64(loc[0])); result.Set("end", int64(loc[1])); return result, nil
	})
	reFn("findall", 2, 2, func(args []any) (any, error) {
		r, text, err := compilePattern("findall", args); if err != nil { return nil, err }
		matches := r.FindAllString(text, -1); items := make([]any, len(matches)); for i, m := range matches { items[i] = m }; return &vm.List{Items: items}, nil
	})
	reFn("sub", 3, 3, func(args []any) (any, error) {
		pattern, ok := args[0].(string); if !ok { return nil, fmt.Errorf("re.sub() pattern must be a string") }
		repl, ok := args[1].(string); if !ok { return nil, fmt.Errorf("re.sub() replacement must be a string") }
		text, ok := args[2].(string); if !ok { return nil, fmt.Errorf("re.sub() text must be a string") }
		r, err := regexp.Compile(pattern); if err != nil { return nil, fmt.Errorf("re.sub(): %w", err) }
		return r.ReplaceAllString(text, repl), nil
	})
	reFn("split", 2, 2, func(args []any) (any, error) {
		r, text, err := compilePattern("split", args); if err != nil { return nil, err }
		parts := r.Split(text, -1); items := make([]any, len(parts)); for i, part := range parts { items[i] = part }; return &vm.List{Items: items}, nil
	})
	v.RegisterBuiltin("re", reModule)

	collectionsModule := vm.NewDict()
	collectionsModule.Set("Counter", &vm.Builtin{Name: "collections.Counter", Fn: arity("collections.Counter", 1, 1, func(args []any) (any, error) {
		list, ok := args[0].(*vm.List); if !ok { return nil, fmt.Errorf("collections.Counter() requires a list") }
		counter := vm.NewDict()
		for _, item := range list.Snapshot() {
			if !isHashableValue(item) { return nil, fmt.Errorf("collections.Counter() items must be hashable") }
			current, exists := counter.Get(item)
			if !exists { counter.Set(item, int64(1)); continue }
			count, ok := current.(int64); if !ok { return nil, fmt.Errorf("collections.Counter() internal count error") }
			if count == int64(^uint64(0)>>1) { return nil, fmt.Errorf("collections.Counter() count overflow") }
			counter.Set(item, count+1)
		}
		return counter, nil
	})})
	collectionsModule.Set("deque", &vm.Builtin{Name: "collections.deque", Fn: arity("collections.deque", 1, 1, func(args []any) (any, error) {
		list, ok := args[0].(*vm.List); if !ok { return nil, fmt.Errorf("collections.deque() requires a list") }
		return &vm.List{Items: list.Snapshot()}, nil
	})})
	v.RegisterBuiltin("collections", collectionsModule)

	stringModule := vm.NewDict()
	stringModule.Set("ascii_lowercase", "abcdefghijklmnopqrstuvwxyz")
	stringModule.Set("ascii_uppercase", "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	stringModule.Set("ascii_letters", "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")
	stringModule.Set("digits", "0123456789")
	stringModule.Set("hexdigits", "0123456789abcdefABCDEF")
	stringModule.Set("octdigits", "01234567")
	stringModule.Set("punctuation", "!\\\"#$%&'()*+,-./:;<=>?@[\\\\]^_`{|}~")
	stringModule.Set("whitespace", " \\t\\n\\r\\v\\f")
	stringModule.Set("printable", "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!\\\"#$%&'()*+,-./:;<=>?@[\\\\]^_`{|}~ \\t\\n\\r\\v\\f")
	v.RegisterBuiltin("string", stringModule)

	itertoolsModule := vm.NewDict()
	const maxMaterialized = 100000
	sequenceValues := func(name string, value any) ([]any, error) {
		switch x := value.(type) {
		case *vm.List:
			return x.Snapshot(), nil
		case string:
			runes := []rune(x); values := make([]any, len(runes)); for i, r := range runes { values[i] = string(r) }; return values, nil
		case *vm.RangeVal:
			count := rangeCount(x)
			if count.Cmp(big.NewInt(maxMaterialized)) > 0 { return nil, fmt.Errorf("itertools.%s() input exceeds %d items", name, maxMaterialized) }
			values := make([]any, 0, int(count.Int64()))
			current := big.NewInt(x.Start)
			for i := int64(0); i < count.Int64(); i++ {
				if !current.IsInt64() { return nil, fmt.Errorf("itertools.%s() range value overflow", name) }
				values = append(values, current.Int64())
				current.Add(current, big.NewInt(x.Step))
			}
			return values, nil
		default:
			return nil, fmt.Errorf("itertools.%s() argument must be a list or string", name)
		}
	}
	itertoolsModule.Set("chain", &vm.Builtin{Name: "itertools.chain", Fn: func(args []any) (any, error) {
		result := make([]any, 0)
		for _, arg := range args {
			values, err := sequenceValues("chain", arg); if err != nil { return nil, err }
			if len(result)+len(values) > maxMaterialized { return nil, fmt.Errorf("itertools.chain() result exceeds %d items", maxMaterialized) }
			result = append(result, values...)
		}
		return &vm.List{Items: result}, nil
	}})
	itertoolsModule.Set("repeat", &vm.Builtin{Name: "itertools.repeat", Fn: arity("itertools.repeat", 2, 2, func(args []any) (any, error) {
		n, ok := args[1].(int64); if !ok || n < 0 || n > maxMaterialized { return nil, fmt.Errorf("itertools.repeat() count must be between 0 and %d", maxMaterialized) }
		items := make([]any, int(n)); for i := range items { items[i] = args[0] }; return &vm.List{Items: items}, nil
	})})
	itertoolsModule.Set("combinations", &vm.Builtin{Name: "itertools.combinations", Fn: arity("itertools.combinations", 2, 2, func(args []any) (any, error) {
		values, err := sequenceValues("combinations", args[0]); if err != nil { return nil, err }
		r, ok := args[1].(int64); if !ok || r < 0 || r > int64(len(values)) { return nil, fmt.Errorf("itertools.combinations() r must be between 0 and sequence length") }
		if combinationCount(len(values), int(r)).Cmp(big.NewInt(maxMaterialized)) > 0 { return nil, fmt.Errorf("itertools.combinations() result exceeds %d items", maxMaterialized) }
		result := make([]any, 0)
		var build func(int, []any)
		build = func(start int, current []any) {
			if len(current) == int(r) { result = append(result, &vm.List{Items: append([]any(nil), current...)}); return }
			need := int(r)-len(current)
			for i:=start; i<=len(values)-need; i++ { build(i+1, append(current, values[i])) }
		}
		build(0, nil); return &vm.List{Items: result}, nil
	})})
	itertoolsModule.Set("permutations", &vm.Builtin{Name: "itertools.permutations", Fn: arity("itertools.permutations", 1, 2, func(args []any) (any, error) {
		values, err := sequenceValues("permutations", args[0]); if err != nil { return nil, err }
		r := len(values); if len(args)==2 { n, ok := args[1].(int64); if !ok || n < 0 || n > int64(len(values)) { return nil, fmt.Errorf("itertools.permutations() r must be between 0 and sequence length") }; r=int(n) }
		if permutationCount(len(values), r).Cmp(big.NewInt(maxMaterialized)) > 0 { return nil, fmt.Errorf("itertools.permutations() result exceeds %d items", maxMaterialized) }
		result := make([]any, 0); used := make([]bool, len(values))
		var build func([]any)
		build = func(current []any) {
			if len(current)==r { result=append(result,&vm.List{Items:append([]any(nil),current...)}); return }
			for i,value := range values { if used[i] { continue }; used[i]=true; build(append(current,value)); used[i]=false }
		}
		build(nil); return &vm.List{Items:result},nil
	})})
	itertoolsModule.Set("product", &vm.Builtin{Name: "itertools.product", Fn: func(args []any) (any, error) {
		sets:=make([][]any,len(args)); count:=big.NewInt(1)
		for i,arg:=range args { values,err:=sequenceValues("product",arg); if err!=nil{return nil,err}; sets[i]=values; count.Mul(count,big.NewInt(int64(len(values)))) }
		if count.Cmp(big.NewInt(maxMaterialized))>0{return nil,fmt.Errorf("itertools.product() result exceeds %d items",maxMaterialized)}
		if len(args)==0{return &vm.List{Items:[]any{&vm.List{Items:[]any{}}}},nil}
		result:=make([]any,0,count.Int64())
		var build func(int,[]any)
		build=func(depth int,current []any){if depth==len(sets){result=append(result,&vm.List{Items:append([]any(nil),current...)});return};for _,value:=range sets[depth]{build(depth+1,append(current,value))}}
		build(0,nil);return &vm.List{Items:result},nil
	}})
	v.RegisterBuiltin("itertools", itertoolsModule)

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

func datetimeValue(t time.Time, includeTime bool) *vm.Dict {
	result := vm.NewDict()
	result.Set("year", int64(t.Year())); result.Set("month", int64(t.Month())); result.Set("day", int64(t.Day()))
	result.Set("weekday", int64(t.Weekday())); result.Set("unix", t.Unix())
	result.Set("iso", t.Format("2006-01-02"))
	if includeTime {
		result.Set("hour", int64(t.Hour())); result.Set("minute", int64(t.Minute())); result.Set("second", int64(t.Second()))
		result.Set("iso", t.Format(time.RFC3339Nano))
	}
	return result
}

func isHashableValue(value any) bool {
	switch value.(type) {
	case nil, bool, int64, float64, string:
		return true
	default:
		return false
	}
}

func combinationCount(n, r int) *big.Int {
	if r > n-r { r = n-r }
	result := big.NewInt(1)
	for i:=1;i<=r;i++ { result.Mul(result,big.NewInt(int64(n-r+i))); result.Div(result,big.NewInt(int64(i))) }
	return result
}

func permutationCount(n, r int) *big.Int {
	result := big.NewInt(1)
	for i:=0;i<r;i++ { result.Mul(result,big.NewInt(int64(n-i))) }
	return result
}
