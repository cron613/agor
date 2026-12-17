#!/usr/bin/env python3
"""Regenerate Agor's native language statistics.

Usage:
    python3 analytics/generate.py            # rewrite stats.json, SVG and README
    python3 analytics/generate.py --check    # exit 1 if any output would change

The script uses only the Python standard library. It reads the language
definitions in ``analytics/languages.json`` and measures only files that Git
tracks, then writes:

    analytics/stats.json                  machine-readable measurements
    docs/language-stats.svg               light (auto-dark) dashboard
    docs/language-stats-dark.svg          fixed dark dashboard for GitHub themes
    docs/agor-badge.svg                   generated Agor badge
    README.md                             marker-delimited statistics section
"""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "analytics"))

from stats import (  # noqa: E402  (path setup must precede the import)
    AnalysisError,
    ConfigError,
    analyze,
    build_section,
    load_config,
    render_badge,
    render_dashboard,
    update_readme,
)


def build_outputs(root: Path, config_path: Path) -> dict[Path, str]:
    config = load_config(config_path)
    stats = analyze(root, config)
    section = build_section(stats)

    readme_path = root / "README.md"
    readme = readme_path.read_text(encoding="utf-8") if readme_path.exists() else ""
    updated_readme = update_readme(readme, section)

    return {
        root / "analytics" / "stats.json": json.dumps(stats, ensure_ascii=False, indent=2)
        + "\n",
        root / "docs" / "language-stats.svg": render_dashboard(stats, "light"),
        root / "docs" / "language-stats-dark.svg": render_dashboard(stats, "dark"),
        root / "docs" / "agor-badge.svg": render_badge(stats),
        readme_path: updated_readme,
    }


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--repo", type=Path, default=ROOT, help="repository root (default: %(default)s)"
    )
    parser.add_argument(
        "--config",
        type=Path,
        default=None,
        help="language configuration (default: analytics/languages.json)",
    )
    parser.add_argument(
        "--check",
        action="store_true",
        help="do not write; fail if generated files are out of date",
    )
    parser.add_argument("--quiet", action="store_true", help="only print errors")
    args = parser.parse_args(argv)

    root = args.repo.resolve()
    config_path = args.config or (root / "analytics" / "languages.json")

    try:
        outputs = build_outputs(root, config_path)
    except (AnalysisError, ConfigError) as error:
        print(f"error: {error}", file=sys.stderr)
        return 2

    stale: list[Path] = []
    for path, content in outputs.items():
        current = path.read_text(encoding="utf-8") if path.exists() else None
        if current != content:
            stale.append(path)
            if not args.check:
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(content, encoding="utf-8", newline="\n")

    for path in stale:
        print(f"{'stale' if args.check else 'updated'} {path.relative_to(root)}")

    if args.check and stale:
        return 1
    if not args.quiet:
        stats = json.loads(outputs[root / "analytics" / "stats.json"])
        totals = stats["totals"]
        agor = stats["agor"]
        print(
            f"{totals['files']} files · {totals['codeLines']:,} code lines · "
            f"Agor {agor['percentage']:.1f}% ({agor['codeLines']:,} lines, "
            f"{agor['files']} files)"
        )
        if not stale:
            print("statistics already up to date")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
