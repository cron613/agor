# The Agor Language

Agor is a small, dynamically-typed, Python-like scripting language. Blocks are
delimited by indentation (not braces), statements are typically one per line,
and there is no static type system — a variable can hold any type and can be
reassigned to a different type at any time.

This document describes the language as implemented by the lexer, parser,
compiler, and VM in this repository. It only describes what's actually
implemented — see `examples/` for complete runnable programs.

## Lexical structure

- **Comments** start with `#` and run to end of line.
- **Indentation is significant.** A block is opened by a trailing `:` on the
  header line (`if ...:`, `func ...:`, `while ...:`, `for ...:`) and consists
  of the following more-deeply-indented lines, exactly like Python.
- Statements end at a newline; an expression may be split across multiple
  lines while inside unclosed `(`, `[`, or `{`.
- Identifiers are `[A-Za-z_][A-Za-z0-9_]*`. Keywords (cannot be used as
  identifiers): `func proc lambda if elif else while for in return true false none and
  or not break continue`.

## Values and types

| Type | Literals / construction | Notes |
|---|---|---|
| `none` | `none` | the absence of a value |
| `bool` | `true`, `false` | |
| `int` | `42`, `-7` | 64-bit signed; arithmetic overflow is a runtime error |
| `float` | `3.14` | |
| `string` | `"hello"` | concatenate with `+` |
| `list` | `[1, 2, 3]` | ordered, heterogeneous, mutable |
| `dict` | `{"a": 1, "b": 2}` | insertion-ordered keys; keys must be hashable (`int`, `float`, `string`, `bool`, `none`) |
| `range` | `range(stop)`, `range(start, stop)`, `range(start, stop, step)` | lazily produced, mainly meant for `for ... in range(...)` |
| function | `func name(...): ...` | named function with explicit `return`; first-class value |
| proc | `proc name(...): ...` | named multi-statement callable; final bare expression is returned automatically; `type(p)` reports `"proc"` |
| lambda | `lambda args: expression` | anonymous single-expression callable; `type(f)` reports `"lambda"` |

`type(x)` returns a value's type name as a string; `str(x)` renders it the
way `print` does.

## Variables and assignment

There is no declaration keyword — assigning to a name creates it:

```agor
x = 1
x = "now a string"
nums[0] = 99          # index assignment
info["key"] = "value" # dict index assignment
```

At the top level, every assigned name is a **global**. Inside a `func` body,
any name assigned *anywhere* in that function (including inside nested `if`
/`while`/`for` blocks) is a **local** for the function's entire body — this
matches Python's scoping rule, including the gotcha that assigning to a name
later in a function makes every earlier reference to that name in the same
function refer to the (not-yet-assigned) local, not an outer global.

## Operators

Arithmetic: `+ - * / % ` and unary `-`.
- `+` also does string concatenation (`"a" + "b"`) and list concatenation
  (`[1] + [2]` → `[1, 2]`).
- `/` returns an `int` when the division is exact, otherwise a `float`
  (`4 / 2` → `2`, `5 / 2` → `2.5`).
- `%` is modulo; division/modulo by zero and integer overflow are runtime
  errors, not silent wraparound.

Comparison: `== != < > <= >=` (numbers compare by value across `int`/`float`;
strings compare lexicographically).

Logical: `and`, `or`, `not` — `and`/`or` short-circuit and evaluate to one of
their operands (not necessarily a `bool`), the same as Python.

Indexing/attributes: `x[i]`, `x.attr`, negative list/string indices count
from the end (`xs[-1]` is the last element).

## Control flow

```agor
if cond:
    ...
elif other_cond:
    ...
else:
    ...

while cond:
    ...
    if done:
        break
    continue

for x in iterable:
    ...
```

`for` accepts a `list`, a `dict` (iterates its keys), a `string` (iterates
its characters), or a `range(...)`. `break` and `continue` behave as usual
and are only valid inside `while`/`for`.

## Functions, procedures, and lambdas

A conventional `func` uses explicit return statements:

```agor
func fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)
```

A `proc` is a named, multi-statement callable. If its final statement is a
bare expression, that expression is returned automatically. Explicit
`return` remains available:

```agor
proc calculate_total(price, quantity):
    subtotal = price * quantity
    tax = subtotal * 0.1
    subtotal + tax

print(calculate_total(100, 3)) # 330.0
```

A `lambda` is an anonymous, single-expression callable. It can be stored,
passed to another function, returned, and called like any other function:

```agor
double = lambda value: value * 2
print(double(21))

func make_multiplier(factor):
    return lambda value: value * factor

triple = make_multiplier(3)
print(triple(14)) # 42
```

Lambda expressions capture enclosing function-local values when the lambda
is created. Captures are by value: reassigning the original local later does
not change the captured binding. Lists and dictionaries are reference values,
so mutations to a captured collection remain visible. Global names are
resolved through the normal global scope rather than captured.

- `func`, `proc`, and `lambda` values are first-class and can be passed,
  returned, stored, and spawned.
- `func` and `proc` declarations are top-level only; nested named
  declarations are not supported.
- `return` with no value (or falling off the end) yields `none`.
- A `proc` only performs implicit return when its final statement is a
  bare expression. A final control-flow statement without explicit return
  yields `none`.
- Calling with the wrong number of arguments is a runtime error; there are
  no default/optional parameters or varargs.
- Recursion is supported up to a depth of 3000 calls.


## Memoization: `memo func`

`memo func` caches a function's results by its argument values: calling it
again with the same arguments returns the cached result instantly instead
of re-running the body. This turns naive exponential recursion into
something that finishes immediately:

```agor
memo func fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)

print(fib(80))   # instant — plain recursive fib(80) would never finish
```

Caching only kicks in when every argument is a hashable value (`none`,
`bool`, `int`, `float`, or `string` — the same rule as dict keys); a call
with a `list`, `dict`, function, `task`, or `range` argument just runs
normally, uncached, every time. The cache lives for as long as the
function value does and is shared by every call site, including calls
made from different `spawn`ed tasks.

**Only use `memo` on a function whose result depends purely on its
arguments.** A memoized function that reads a global, calls `input()`, or
otherwise has a side effect will have that side effect skipped on every
call after the first with the same arguments — there's no purity check,
this is entirely on you, the same trade-off as Python's
`functools.lru_cache`.

## Concurrency: `spawn` / `wait`

`spawn` runs a function call in the background and evaluates immediately to
a `task` value; `task.wait()` blocks until that call finishes and returns
its result (or raises whatever error it failed with):

```agor
func fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)

a = spawn fib(30)
b = spawn fib(31)
print(a.wait() + b.wait())   # both fib calls run at the same time
```

`spawn` must be followed directly by a call expression (`spawn f(x)`, not
`spawn f` or `spawn (f(x))`). Several tasks' handles can be collected in a
list and joined later:

```agor
tasks = []
for n in range(10):
    tasks.push(spawn fib(n))
results = []
for t in tasks:
    results.push(t.wait())
```

To protect the host from an accidental unbounded spawn loop, at most 1,024
unfinished tasks may exist in one program at a time. Spawning past this
limit raises a normal runtime error; join batches with `wait_all` before
starting the next batch.

For a batch, `wait_all(tasks)` joins every task and returns a list of
results in the same order as the task list. The tasks themselves still run
in parallel; preserving input order only makes consuming the output
predictable. `task.done()` checks whether a task has completed without
blocking.

```agor
tasks = [spawn fib(30), spawn fib(31), spawn fib(32)]
if not tasks[0].done():
    print("still computing")
results = wait_all(tasks)
print(results)
```

Global variables and `list`/`dict` values are safe to read and write from
multiple tasks at once — the runtime won't crash or corrupt memory over it —
but that safety is per-operation, not per-statement. `x = x + 1` is still a
read followed by a separate write, so two tasks doing that to the same
global can still lose an update, the same way it would in any language with
shared mutable state and no explicit locking. There's currently no way to
assign to an outer global from inside a function body at all (see
"Variables and assignment" above), so a task that needs to report a scalar
result back should return it and let the caller collect it via `wait()`,
rather than trying to mutate a shared variable directly.

## Lists and dicts

```agor
nums = [1, 2, 3]
nums.push(4)        # append
last = nums.pop()   # remove & return the last element
len(nums)

info = {"name": "Agor", "year": 2026}
info.set("lang", true)     # info["lang"] = true also works
info.get("year")           # -> 2026
info.get("missing", "n/a") # default if key absent
info.keys()                 # -> a list of keys, insertion order
```

Indexing (`nums[0]`, `info["name"]`) works for both reading and assignment.
A missing dict key raises a runtime error on `d[key]`; use `.get(key,
default)` to avoid that.

## Built-in functions

| Function | Description |
|---|---|
| `print(...)` | writes its arguments space-separated, then a newline |
| `len(x)` | length of a `list`, `dict`, or `string` |
| `range(stop)` / `range(start, stop)` / `range(start, stop, step)` | integer range, exclusive of `stop` |
| `random(max)` / `random(min, max)` | random `int` in `[0, max)` or `[min, max]` |
| `input(prompt?)` | reads one line from stdin (or a browser `prompt()` in the WASM playground), returns `""` at EOF |
| `str(x)` / `int(x)` / `float(x)` | type conversion (string parsing errors are runtime errors) |
| `type(x)` | the value's type name as a string |
| `clock()` | seconds since the Unix epoch, as a `float`; used for timing (see `bench/fib_bench.agor`) |
| `clock_start()` | starts or restarts the built-in stopwatch; returns `none` |
| `clock_stop()` | returns seconds elapsed since the most recent `clock_start()` |
| `wait_all(tasks)` | waits for a list of spawned tasks and returns their results in task-list order |
| `sum(values)` | fast native sum of a numeric list or `range`; preserves integer-overflow errors |
| `min(values)` / `max(values)` | fast native minimum/maximum of a non-empty numeric list or `range` |

### Variable-free timing

Use the built-in stopwatch when you only need to print a duration and do not
need to retain the start value yourself:

```agor
clock_start()
result = sum(range(1000000))
print(clock_stop()) # elapsed seconds as a float
```

Calling `clock_start()` again restarts the stopwatch. `clock_stop()` before
the first start is a runtime error.

## Accelerated data processing

`sum`, `min`, and `max` process a numeric list inside the runtime rather
than executing an Agor-level loop for each element. They accept a list of
`int` and/or `float`, and take a safe snapshot so a concurrently spawned
task may continue to update the original list without corrupting the
aggregation. For `range`, the same functions use constant-time arithmetic
instead of iterating every value: `sum(range(1000000000))` completes
immediately while returning the exact checked-integer result.

For compute-heavy pure functions, combine batch spawning with `wait_all` and
a native reduction:

```agor
memo func score(n):
    if n < 2:
        return n
    return score(n - 1) + score(n - 2)

tasks = []
for n in range(30, 36):
    tasks.push(spawn score(n))
print(sum(wait_all(tasks)))
```

## Standard-library modules

Agor currently exposes the `math`, `statistics`, `json`, `os`, `pathlib`, `sys`, `datetime`, `re`, `collections`, `string`, and `itertools` standard-library modules as runtime globals. They are accessed with attributes:

```agor
print(math.sqrt(81))
print(math.pi)
print(statistics.mean([10, 20, 30]))
print(pathlib.name(pathlib.Path("src/main.go")))
print(datetime.today()["iso"])
```

The module API is documented in [stdlib/README.md](stdlib/README.md). These are runtime-provided module values, not source files loaded with `import`. General-purpose source module imports are not implemented yet.

## What Agor does *not* have

No classes/objects, no user-defined source modules or `import`, no exceptions/`try`/`catch` (a
runtime error simply halts the program with a source line and message), no
closures/lambdas, no string formatting beyond `+` concatenation and `str()`,
no default or variadic function parameters.

## Errors

Every runtime failure is reported as `line N: <message>` and stops
execution — there's no way to catch or recover from one inside an Agor
program.

## Static checking

`agor check <file.agor>` analyzes a program without compiling or running
it, and reports *every* issue it finds in one pass (not just the first):

```
$ agor check bad.agor
line 5:17: error: undefined name 'nam'
line 11:9: warning: unreachable code
line 13:13: error: add() takes 2 argument(s) but 3 were given
agor: 2 error(s), 1 warning(s)
```

It stays true to Agor being dynamically typed — it never reasons about what
type a value holds — but it does catch things that are structurally wrong
no matter what runs: undefined names, wrong argument counts, `break`/
`continue` outside a loop, duplicate parameters, nested `func`, and
unreachable code. Exits non-zero only if it found at least one error
(warnings alone exit `0`).
