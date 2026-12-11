<div align="center">

![Agor computation core](docs/agor-core.svg)

[Web dashboard source](dashboard/) · [Language reference](LANGUAGE.md) · [Standard library](stdlib/README.md) · [Architecture](CLAUDE.md) · [MIA archive](https://github.com/cron613)

![Go CI](https://github.com/cron613/agor/actions/workflows/go-ci.yml/badge.svg)

</div>

# Agor

Agor is a small, dynamically typed, Python-like programming language implemented
in Go. It has a hand-written lexer and parser, an AST, a compiler that lowers the
AST to a custom bytecode, and a stack-based virtual machine that executes it.
A WebAssembly build plus a TypeScript front end let the language run in a
browser playground.

```agor
memo func fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)

tasks = [spawn fib(30), spawn fib(31)]
print(sum(wait_all(tasks)))
```

## Highlights

- **Python-like syntax** — indentation-defined blocks, `func`, `proc`, `lambda`,
  `for ... in`, lists, dicts, and no static type system.
- **One execution path** — `agor run` compiles and executes in one process,
  while `agor build` / `agor exec` produce and consume `.agorc` bytecode files
  through the same VM.
- **Static checking** — `agor check` reports every undefined name, arity
  mismatch, misplaced `break`/`continue` and unreachable statement in one pass,
  without compiling or running the program.
- **Functions and closures** — named `func`, implicit-return `proc`, and first-class
  `lambda` closures with lexical local-variable capture.
- **Memoization and concurrency** — opt-in `memo func` caching, and `spawn` /
  `task.wait()` / `wait_all()` for parallel calls.
- **Interactive REPL** — arrow-key history and Tab completion for keywords,
  builtins and session globals.
- **Browser playground** — the same VM compiled to WebAssembly, driven by
  `web/`.

## Quick start

```sh
# Run a program
go run ./cmd/agor run examples/fib.agor

# Build the CLI
go build -o bin/agor ./cmd/agor

# Analyse a program without running it
go run ./cmd/agor check examples/fizzbuzz.agor

# Run the test suite
go test ./...
```

The only non-standard-library dependency is `golang.org/x/term`, used for the
REPL's raw-terminal line editor.

## Repository layout

| Path | Contents |
| --- | --- |
| `cmd/agor/` | CLI entry point: `run`, `build`, `exec`, `check`, `repl` |
| `internal/lexer`, `internal/parser`, `internal/ast` | Front end |
| `internal/compiler`, `internal/bytecode` | AST → bytecode, `.agorc` format |
| `internal/vm` | Stack-based VM, values, builtins integration |
| `internal/checker` | Static analysis used by `agor check` |
| `examples/`, `bench/` | Runnable sample programs and benchmarks |
| `wasm/`, `web/` | WebAssembly entry point and browser playground |
| `analytics/` | Native language statistics generator (Python, stdlib only) |
| `docs/` | Generated language statistics SVGs |

## Standard library

The current built-in API is documented in [stdlib/README.md](stdlib/README.md), with runnable examples in [stdlib/examples/](stdlib/examples/). Agor 0.x exposes these functions globally; it does not yet support source-level `import` or independently installable library packages.

## Documentation

- [`LANGUAGE.md`](LANGUAGE.md) — the language reference: lexical structure,
  values, scoping, operators, control flow, functions, memoization,
  concurrency, builtins, and what Agor deliberately does not have.
- [`CLAUDE.md`](CLAUDE.md) — architecture notes for contributors: pipeline,
  VM design, concurrency, memoization, and the REPL line editor.
- [`analytics/README.md`](analytics/README.md) — how the native language
  statistics are measured and how to add a language.

Agor is not a language GitHub Linguist knows, so the repository measures its own
source distribution from the files Git tracks and renders it as SVG. The numbers
below are generated — see [`analytics/generate.py`](analytics/generate.py) and
the workflow in [`.github/workflows/language-stats.yml`](.github/workflows/language-stats.yml).

<!-- LANG_STATS_START -->
## Language Statistics

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/language-stats-dark.svg">
  <img src="docs/language-stats.svg" alt="Language statistics for cron613/agor: Go 66.5%, Python 28.1%, Agor 2.2%, HTML 1.5%, TypeScript 1.0%, JavaScript 0.7%, Batchfile 0.0%. 74 files, 9,641 code lines." width="880">
</picture>

<a href="LANGUAGE.md"><img src="docs/agor-badge.svg" alt="Agor language badge" height="28"></a>

| Language | Files | Code lines | Size | Share |
| --- | ---: | ---: | ---: | ---: |
| Go | 35 | 7,060 | 208.7 KB | 66.5% |
| Python | 15 | 2,104 | 88.2 KB | 28.1% |
| **Agor** | 18 | 227 | 6.9 KB | 2.2% |
| HTML | 2 | 124 | 4.9 KB | 1.5% |
| TypeScript | 1 | 93 | 3.1 KB | 1.0% |
| JavaScript | 2 | 26 | 2.1 KB | 0.7% |
| Batchfile | 1 | 7 | 124 B | 0.0% |
| **Total** | **74** | **9,641** | **314.0 KB** | **100.0%** |

**Agor:** 227 code lines in 18 files (2.2% of tracked source by bytes) — 191 implementation, 25 test, 11 benchmark.

| Category | Files | Code lines | Share of code |
| --- | ---: | ---: | ---: |
| Implementation | 41 | 7,468 | 77.5% |
| Test | 30 | 2,132 | 22.1% |
| Benchmark | 3 | 41 | 0.4% |

<sub>These figures are calculated by this repository's own analyzer (`analytics/generate.py`) from files tracked by Git, using the language definitions in `analytics/languages.json`. They are separate from GitHub Linguist's language bar, which does not know Agor as a language. Percentages use tracked file bytes; code lines are non-blank lines.</sub>
<!-- LANG_STATS_END -->
