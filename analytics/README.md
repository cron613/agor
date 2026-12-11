# Native language analytics

GitHub Linguist has no definition for Agor, so this directory computes the
repository's language statistics itself. Everything is standard-library Python
3: no image server, package install, API key or paid service is involved, and
the output is plain SVG plus JSON.

```sh
python3 analytics/generate.py           # regenerate stats.json, SVGs and README
python3 analytics/generate.py --check   # exit 1 when generated files are stale
python3 -m unittest discover -s analytics/tests -t analytics
```

## What is measured

- **Tracked files only.** `git ls-files --cached` is the source of truth, so
  untracked scratch files and anything ignored by `.gitignore` never count.
- **Bytes** are the real size of each file in the working tree.
- **Code lines** are non-blank lines. Total, blank and comment-only lines are
  reported separately in `stats.json`, and comments stay part of the code-line
  count so the definition stays language-neutral.
- **Percentages** use tracked bytes (the same basis as GitHub's language bar),
  rounded to one decimal with the largest-remainder method so the shares always
  add up to exactly `100.0%`.
- **Categories.** Files are split into `implementation`, `test` and
  `benchmark` code by directory and filename rules, so tests never inflate the
  implementation numbers.

Excluded paths are listed in `languages.json`: dependency and cache
directories (`node_modules`, `vendor`, `dist`, `build`, `.zig-cache`, ...),
lock files (`go.sum`, `package-lock.json`, ...), generated artifacts
(`web/wasm_exec.js`, the committed TypeScript build output `web/main.js`,
`*.min.js`, `*.pb.go`, ...), and binaries (detected by extension and by a NUL
byte in the first 8 KiB). `.wasm` builds such as `web/agor.wasm` are therefore
never counted as code.

`stats.json` records what was skipped (`excluded`, `binary`, `unknown`,
`unreadable`) so the numbers stay auditable.

## Outputs

| Path | Contents |
| --- | --- |
| `analytics/stats.json` | Every measurement, including per-category buckets |
| `docs/language-stats.svg` | Dashboard with `prefers-color-scheme: dark` support |
| `docs/language-stats-dark.svg` | Fixed dark variant for GitHub's dark theme |
| `docs/agor-badge.svg` | Generated Agor language badge |
| `README.md` | Regenerated content between the `LANG_STATS_*` markers |

Nothing outside the markers is touched, and the output is deterministic: it
contains no timestamps or commit hashes, so an unchanged tree produces an
unchanged file and the workflow has nothing to commit.

## Adding a language

Edit `analytics/languages.json` only:

```json
{
  "name": "Moa",
  "color": "#FF8800",
  "extensions": [".moa"],
  "filenames": ["moafile"],
  "commentPrefixes": ["#"]
}
```

The analyzer, the SVG legend, the badge, the README table and the tests pick the
new language up automatically. Extensions must be unique and colours must be
`#RRGGBB`; `load_config` rejects anything else with a `ConfigError`. The
`categories` list can also grow (for example a `docs` category) without code
changes.

## Automation

`.github/workflows/language-stats.yml` runs on every push to `master` and on
manual dispatch. It runs the Python tests, verifies the Go test suite with
`go test ./...`, regenerates the outputs, and commits only when `git diff`
reports a change. The commit message ends in `[skip ci]`, the job skips
statistics-only commits, and generated-only paths are listed under
`paths-ignore`, so the job cannot loop on its own commits.
