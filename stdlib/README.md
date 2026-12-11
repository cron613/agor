# Agor Standard Library

**Release line:** Agor 0.x  
**Status:** Public reference for the standard library implemented by the runtime.  
**Implementation:** `internal/builtins` and VM-provided collection/task methods.

Agor's current standard library is built into the runtime and is available as global functions. It is not a collection of importable source modules: Agor 0.x does not yet implement `import`, packages, or a module namespace. This directory publishes the API contract and runnable examples without pretending those missing mechanisms already exist.

## Built-in functions

| Function | Signature | Description |
|---|---|---|
| `print` | `print(...values)` | Prints values separated by spaces, followed by a newline. |
| `len` | `len(value)` | Returns the number of Unicode code points in a string, or the number of entries in a list/dictionary. |
| `range` | `range(stop)`, `range(start, stop[, step])` | Creates a lazy integer sequence. The stop value is exclusive; step cannot be zero. |
| `random` | `random(max)`, `random(min, max)` | Returns a random integer in `[0, max)` or the inclusive interval `[min, max]`. |
| `input` | `input([prompt])` | Writes an optional prompt and reads one line. Returns an empty string at EOF. |
| `str` | `str(value)` | Converts a value to its display string. |
| `int` | `int(value)` | Converts an integer-compatible value or decimal string to an integer. |
| `float` | `float(value)` | Converts a number or decimal string to a float. |
| `type` | `type(value)` | Returns the runtime type name as a string. |
| `clock` | `clock()` | Returns seconds since the Unix epoch as a float. |
| `clock_start` | `clock_start()` | Starts or restarts the runtime stopwatch. |
| `clock_stop` | `clock_stop()` | Returns seconds elapsed since the most recent stopwatch start. |
| `wait_all` | `wait_all(tasks)` | Waits for a list of tasks and returns results in input order. |
| `sum` | `sum(values)` | Sums a numeric list or range. |
| `min` | `min(values)` | Returns the smallest item in a non-empty numeric list or range. |
| `max` | `max(values)` | Returns the largest item in a non-empty numeric list or range. |

### Collections

List values support:

- `list.push(value)`: append a value.
- `list.pop()`: remove and return the final value.

Dictionary values support:

- `dict.set(key, value)`: insert or replace a value.
- `dict.get(key)`: retrieve a value; a missing key is a runtime error.
- `dict.get(key, default)`: retrieve a value or return the supplied default.
- `dict.keys()`: return keys in insertion order.

Dictionary keys must be hashable: `none`, `bool`, `int`, `float`, or `string`.

### Tasks

A `spawn function_call` expression returns a task. Task values support:

- `task.wait()`: wait for completion and return the function result.
- `task.done()`: return whether the task has completed.

At most 1,024 unfinished tasks may exist in one program. Shared collection operations are memory-safe, but compound operations are not automatically atomic.

## Modules

The runtime currently exposes eleven module-like dictionaries through attribute access:

### `math`

Constants: `pi`, `e`, `tau`, `inf`, `nan`.

Functions: `sqrt`, `sin`, `cos`, `tan`, `asin`, `acos`, `atan`, `atan2`, `sinh`, `cosh`, `tanh`, `exp`, `log`, `log10`, `log2`, `pow`, `hypot`, `floor`, `ceil`, `trunc`, `fabs`, `degrees`, `radians`, `factorial`, `gcd`, `lcm`, `isfinite`, `isinf`, `isnan`.

Example:

```agor
radius = 5
area = math.pi * math.pow(radius, 2)
print(math.sqrt(81), math.floor(3.9), area)
print(math.gcd(24, 36), math.factorial(5))
```

### `json`

Functions: `dumps(value)`, `loads(text)`.

- `json.dumps` serializes Agor `none`, booleans, numbers, strings, lists, and dictionaries.
- JSON object keys must be strings.
- Non-finite floats and runtime-only values such as tasks and ranges are rejected.
- `json.loads` parses JSON into Agor values: objects become dictionaries, arrays become lists, integers that fit signed 64-bit become `int`, and other JSON numbers become `float`.
- Trailing non-whitespace data is rejected.

```agor
record = {"name": "Agor", "version": 1, "active": true}
text = json.dumps(record)
restored = json.loads(text)
print(restored["name"], restored["version"])
```

### `os`

Portable, read-only environment helpers:

- `os.getcwd()`: current working directory.
- `os.getenv(name[, default])`: environment variable or a fallback string.
- `os.listdir([path])`: directory entry names as a list.
- `os.exists(path)`, `os.isfile(path)`, `os.isdir(path)`: filesystem predicates.

This initial API deliberately excludes destructive filesystem operations. Programs can inspect paths and environment state without receiving a general-purpose delete or overwrite primitive.

### `pathlib`

Path helpers operate on strings and return normalized path strings:

- `pathlib.Path(path)`, `pathlib.name(path)`, `pathlib.parent(path)`
- `pathlib.suffix(path)`, `pathlib.stem(path)`
- `pathlib.join(path, ...)`
- `pathlib.exists(path)`, `pathlib.is_file(path)`, `pathlib.is_dir(path)`

This is a lightweight path API, not yet Python's object-oriented `Path` type. In particular, returned paths do not currently expose methods or operator overloading.

### `sys`

Read-only runtime information: `sys.platform`, `sys.implementation`, `sys.version`, `sys.maxint`, and `sys.argv`.

The initial `argv` list is empty because the CLI does not yet pass script arguments into the VM.

### `datetime`

- `datetime.now()`: local date/time fields as a dictionary, including `year`, `month`, `day`, `hour`, `minute`, `second`, `weekday`, `unix`, and RFC 3339 `iso`.
- `datetime.today()`: local date fields and ISO date string.
- `datetime.from_timestamp(seconds)`: local date/time fields for a Unix timestamp.

Example:

```agor
today = datetime.today()
print(today["iso"])
print(datetime.now()["hour"])
print(pathlib.name(pathlib.Path("src/main.go")))
print(os.getenv("HOME", "unknown"))
```

### `re`

Regular-expression helpers use Go's RE2 engine:

- `re.search(pattern, text))`: first match anywhere, or `none`; a match is a dictionary with `match`, `start`, and `end`.
- `re.match(pattern, text)`: match only at the beginning of the string.
- `re.findall(pattern, text)`: all non-overlapping matches as a list of strings.
- `re.sub(pattern, replacement, text)`: replace all matches.
- `re.split(pattern, text)`: split on matches.

RE2 intentionally does not support some Python regular-expression features, including look-around and backreferences. Match offsets are UTF-8 byte offsets.

### `collections`

- `collections.Counter(list)`: returns a dictionary mapping each hashable item to its count.
- `collections.deque(list)`: returns an independent Agor list snapshot. The list's `push` and `pop` methods provide basic queue/stack operations; efficient left-side deque operations are not implemented yet.

Example:

```agor
words = ["oak", "pine", "oak"]
counts = collections.Counter(words)
print(counts.get("oak"))

match = re.search("[0-9]+", "item-42")
print(match["match"])
```

### `string`

ASCII string constants: `ascii_lowercase`, `ascii_uppercase`, `ascii_letters`, `digits`, `hexdigits`, `octdigits`, `punctuation`, `whitespace`, and `printable`.

### `itertools`

Materialized iterator helpers:

- `itertools.chain(...sequences)`: concatenate lists, strings, or ranges.
- `itertools.repeat(value, count)`: repeat a value a finite number of times.
- `itertools.combinations(sequence, r)`: combinations without replacement.
- `itertools.permutations(sequence[, r])`: ordered selections without replacement.
- `itertools.product(...sequences)`: Cartesian product.

Results are returned as lists. To prevent accidental memory exhaustion, inputs and materialized outputs are capped at 100,000 items. Infinite iterators such as `count` and `cycle` are not implemented.

Example:

```agor
print(string.digits)
print(itertools.combinations([1, 2, 3], 2))
print(itertools.product(["A", "B"], [1, 2]))
```

### `statistics`

Functions: `mean`, `median`, `variance`, `stdev`, `pvariance`, `pstdev`.

These functions accept a non-empty numeric list. Sample variance and standard deviation require at least two values.

```agor
scores = [72, 85, 91, 85, 77]
print(statistics.mean(scores))
print(statistics.median(scores))
print(statistics.stdev(scores))
```

These module names are runtime globals, not importable source modules. Attribute access is supported through string-keyed dictionaries. A future import/module loader can replace this representation without changing the public call shape.

## Runnable examples

Run examples from the repository root:

```sh
go run ./cmd/agor run stdlib/examples/core.agor
go run ./cmd/agor run stdlib/examples/collections.agor
go run ./cmd/agor run stdlib/examples/concurrency.agor
go run ./cmd/agor run stdlib/examples/math_statistics.agor
go run ./cmd/agor run stdlib/examples/json.agor
go run ./cmd/agor run stdlib/examples/environment_datetime.agor
go run ./cmd/agor run stdlib/examples/regex_collections.agor
go run ./cmd/agor run stdlib/examples/string_itertools.agor
```

## Compatibility and guarantees

- This reference describes the implementation in this repository, not a proposed future API.
- Built-ins are global names; no import statement is required or currently available.
- The checker maintains a separate built-in name/arity table. Any future built-in addition or signature change must update runtime registration, checker metadata, tests, and this reference together.
- `sum`, `min`, and `max` accept numeric lists or ranges. Empty numeric lists are accepted by `sum` (result `0`) but rejected by `min` and `max`.
- Integer overflow in checked integer operations is reported as a runtime error.
- `random(max)` requires a positive integer. `random(min, max)` requires integer bounds with `min <= max`.
- `int(float)` truncates toward zero. String conversions use decimal parsing.

## Source of truth

- [Language reference](../LANGUAGE.md)
- [Normative language specification](../docs/LANGUAGE_SPEC.md)
- [Runtime built-ins](../internal/builtins/builtins.go)
- [VM values and collection/task methods](../internal/vm/value.go)
- [Static checker built-in metadata](../internal/checker/checker.go)

The standard library is versioned with Agor itself until a stable module and package compatibility model exists.
