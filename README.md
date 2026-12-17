<div align="center">

[![Agor — Where thought becomes execution](docs/agor-brand.svg)](https://cron613.github.io/agor/)

# AGOR

**Where thought becomes execution.**

A readable programming language. Its own compiler. Its own virtual machine.

Python-like syntax · Go runtime · Custom bytecode · Concurrent tasks

**A project of [MIA Foundation](https://cron613.github.io/agor/foundation/).**

Founded and maintained by [cron613](https://github.com/cron613) · [MIA Foundation on GitHub](https://github.com/Mia-Faundation).

[![Download source](https://img.shields.io/badge/DOWNLOAD-SOURCE_ZIP-16774c?style=for-the-badge)](https://github.com/cron613/agor/archive/refs/heads/master.zip)
[![Official website](https://img.shields.io/badge/OFFICIAL-WEBSITE-2458a6?style=for-the-badge)](https://cron613.github.io/agor/)
[![Releases](https://img.shields.io/badge/RELEASES-GITHUB-444444?style=for-the-badge)](https://github.com/cron613/agor/releases)

[Documentation](LANGUAGE.md) · [Standard library](stdlib/README.md) · [Build instructions](#build-and-run) · [Source code](https://github.com/cron613/agor)

![Go CI](https://github.com/cron613/agor/actions/workflows/go-ci.yml/badge.svg)

</div>

## Download Agor

| Platform | Distribution | Install |
| --- | --- | --- |
| Windows | Source ZIP | [Download source](https://github.com/cron613/agor/archive/refs/heads/master.zip) |
| macOS | Source ZIP | [Download source](https://github.com/cron613/agor/archive/refs/heads/master.zip) |
| Linux | Source ZIP | [Download source](https://github.com/cron613/agor/archive/refs/heads/master.zip) |

These are source archives, not prebuilt installers. Check [Releases](https://github.com/cron613/agor/releases) for published binaries. The official website link becomes available after GitHub Pages is enabled for `master /docs`.

## Your first program

```agor
memo func fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)

tasks = [spawn fib(30), spawn fib(31)]
print(sum(wait_all(tasks)))
```

## Build and run

Install [Go](https://go.dev/dl/) (version specified in `go.mod`) and extract the source ZIP or clone the repository.

**Windows (PowerShell)**

```powershell
go build -o agor.exe ./cmd/agor
.\agor.exe run examples/fib.agor
```

**macOS / Linux**

```sh
go build -o agor ./cmd/agor
./agor run examples/fib.agor
```

## Explore the language

| Feature | Description |
| --- | --- |
| Readable syntax | Indentation-based blocks, functions, lists and dictionaries |
| Compiler | Custom bytecode with `.agorc` output |
| Runtime | Stack-based VM, shared by CLI and WebAssembly |
| Concurrency | `spawn`, task handles, and `wait_all()` |
| Memoization | Explicit `memo func` caching |
| Diagnostics | Static structural checks with `agor check` |
| Interactive shell | REPL with history and completion |

More syntax details are available in the [language reference](LANGUAGE.md). Native functions are documented in the [standard library](stdlib/README.md).

## Developer resources

[MIA Foundation](docs/foundation/README.md) is the independent, individually maintained project group behind Agor. The name is an umbrella identity, not a registered foundation or an external funding organization.

[Architecture](CLAUDE.md) · [Examples](examples/) · [Benchmarks](bench/) · [Analytics](analytics/README.md) · [Issues](https://github.com/cron613/agor/issues)

The repository includes a browser playground and an experimental flight-console presentation. After Pages is enabled, visit the [flight experience](https://cron613.github.io/agor/flight-experience.html).

```sh
go test ./...
go vet ./...
```

<details>
<summary>Compiler architecture and repository layout</summary>

```mermaid
flowchart LR
    S[Source] --> L[Lexer] --> P[Parser] --> A[AST] --> C[Compiler] --> B[Bytecode] --> V[Stack VM]
    A --> D[Static checker]
    B --> F[.agorc file]
    F --> V
```

| Path | Purpose |
| --- | --- |
| `cmd/agor/` | Command-line interface |
| `internal/` | Lexer, parser, checker, compiler, bytecode and VM |
| `examples/` | Runnable programs |
| `stdlib/` | Built-in API reference and examples |
| `wasm/`, `web/` | Browser runtime and frontend |
| `docs/` | Official website source |
| `analytics/` | Repository language statistics |

</details>

<!-- LANG_STATS_START -->
## Language Statistics

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/language-stats-dark.svg">
  <img src="docs/language-stats.svg" alt="Language statistics for cron613/agor: Go 59.5%, Python 17.9%, Agor 11.3%, JavaScript 5.5%, HTML 5.2%, TypeScript 0.6%, Batchfile 0.0%. 99 files, 14,330 code lines." width="880">
</picture>

<a href="LANGUAGE.md"><img src="docs/agor-badge.svg" alt="Agor language badge" height="28"></a>

| Language | Files | Code lines | Size | Share |
| --- | ---: | ---: | ---: | ---: |
| Go | 42 | 9,536 | 293.7 KB | 59.5% |
| Python | 15 | 2,104 | 88.2 KB | 17.9% |
| **Agor** | 29 | 1,733 | 55.7 KB | 11.3% |
| JavaScript | 6 | 617 | 27.1 KB | 5.5% |
| HTML | 5 | 240 | 25.4 KB | 5.2% |
| TypeScript | 1 | 93 | 3.1 KB | 0.6% |
| Batchfile | 1 | 7 | 124 B | 0.0% |
| **Total** | **99** | **14,330** | **493.3 KB** | **100.0%** |

**Agor:** 1,733 code lines in 29 files (11.3% of tracked source by bytes) — 1,477 implementation, 142 test, 114 benchmark.

| Category | Files | Code lines | Share of code |
| --- | ---: | ---: | ---: |
| Implementation | 57 | 11,162 | 77.9% |
| Test | 36 | 3,024 | 21.1% |
| Benchmark | 6 | 144 | 1.0% |

<sub>These figures are calculated by this repository's own analyzer (`analytics/generate.py`) from files tracked by Git, using the language definitions in `analytics/languages.json`. They are separate from GitHub Linguist's language bar, which does not know Agor as a language. Percentages use tracked file bytes; code lines are non-blank lines.</sub>
<!-- LANG_STATS_END -->
