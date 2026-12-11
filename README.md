<div align="center">

![Agor animated flight computation console](docs/agor-cockpit.svg)

[Flight website source](docs/index.html) · [Download source ZIP](https://github.com/cron613/agor/archive/refs/heads/master.zip) · [Language reference](LANGUAGE.md) · [Standard library](stdlib/README.md) · [Architecture](CLAUDE.md) · [MIA archive](https://github.com/cron613)

![Go CI](https://github.com/cron613/agor/actions/workflows/go-ci.yml/badge.svg)

</div>

# Agor

**Agor is an independent, Python-like programming language implemented in Go.** Its hand-written lexer and parser produce an AST, which the compiler lowers to custom bytecode for a stack-based virtual machine. A WebAssembly build and TypeScript front end provide a browser playground.

> Design principle: a readable source language, a distinct bytecode format, and a shared execution engine.

```agor
memo func fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)

tasks = [spawn fib(30), spawn fib(31)]
print(sum(wait_all(tasks)))
```

## Capabilities

![RUNTIME CONTROL animated instrument panel](docs/console-capabilities.svg)

| Subsystem | Capability |
|:--|:--|
| Syntax | Indentation-defined blocks, lists, dictionaries and Python-like control flow |
| Execution | In-memory compilation or serialized `.agorc` bytecode through the same VM |
| Diagnostics | `agor check` detects undefined names, arity mismatches, misplaced loop control and unreachable statements |
| Functions | Named `func`, implicit-return `proc`, lexical `lambda` closures |
| Memoization | Opt-in `memo func` caching |
| Concurrency | `spawn`, `task.wait()`, `wait_all()` |
| Interactive shell | REPL history and completion |
| Browser | WebAssembly VM with TypeScript front end |

The default branch is dynamically typed; experimental type-system extensions may exist on development branches.

## Quick start

![BOOT TERMINAL animated instrument panel](docs/console-boot.svg)

| Command | Purpose |
|:--|:--|
| `go run ./cmd/agor run examples/fib.agor` | Execute source |
| `go build -o bin/agor ./cmd/agor` | Build CLI |
| `go run ./cmd/agor check examples/fizzbuzz.agor` | Analyze without executing |
| `go test ./...` | Run tests |

The REPL uses `golang.org/x/term` for raw-terminal input.

## System architecture

![SIGNAL ROUTING animated instrument panel](docs/console-architecture.svg)

```mermaid
flowchart LR
    S[Source] --> L[Lexer] --> P[Parser] --> A[AST] --> C[Compiler] --> B[Bytecode] --> V[Stack VM]
    A --> D[Static checker]
    B --> F[.agorc file]
    F --> V
```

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

![LIBRARY BUS animated instrument panel](docs/console-library.svg)

The current built-in API is documented in [stdlib/README.md](stdlib/README.md), with runnable examples in [stdlib/examples/](stdlib/examples/). Agor 0.x exposes these functions globally; it does not yet support source-level `import` or independently installable library packages.

## Documentation

![ARCHIVE ACCESS animated instrument panel](docs/console-archive.svg)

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

![Telemetry receiver](docs/console-telemetry.svg)

<!-- LANG_STATS_START -->
## Language Statistics

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/language-stats-dark.svg">
  <img src="docs/language-stats.svg" alt="Language statistics for cron613/agor: Go 60.6%, Python 25.6%, JavaScript 7.3%, HTML 3.6%, Agor 2.0%, TypeScript 0.9%, Batchfile 0.0%. 78 files, 10,226 code lines." width="880">
</picture>

<a href="LANGUAGE.md"><img src="docs/agor-badge.svg" alt="Agor language badge" height="28"></a>

| Language | Files | Code lines | Size | Share |
| --- | ---: | ---: | ---: | ---: |
| Go | 35 | 7,060 | 208.7 KB | 60.6% |
| Python | 15 | 2,104 | 88.2 KB | 25.6% |
| JavaScript | 5 | 586 | 25.3 KB | 7.3% |
| HTML | 3 | 149 | 12.3 KB | 3.6% |
| **Agor** | 18 | 227 | 6.9 KB | 2.0% |
| TypeScript | 1 | 93 | 3.1 KB | 0.9% |
| Batchfile | 1 | 7 | 124 B | 0.0% |
| **Total** | **78** | **10,226** | **344.7 KB** | **100.0%** |

**Agor:** 227 code lines in 18 files (2.0% of tracked source by bytes) — 191 implementation, 25 test, 11 benchmark.

| Category | Files | Code lines | Share of code |
| --- | ---: | ---: | ---: |
| Implementation | 45 | 8,053 | 78.8% |
| Test | 30 | 2,132 | 20.8% |
| Benchmark | 3 | 41 | 0.4% |

<sub>These figures are calculated by this repository's own analyzer (`analytics/generate.py`) from files tracked by Git, using the language definitions in `analytics/languages.json`. They are separate from GitHub Linguist's language bar, which does not know Agor as a language. Percentages use tracked file bytes; code lines are non-blank lines.</sub>
<!-- LANG_STATS_END -->
