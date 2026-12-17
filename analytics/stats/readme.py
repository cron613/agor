"""Insert generated language statistics into README.md without touching prose.

Everything between the two marker comments is regenerated; everything outside
them is preserved byte for byte, so hand-written documentation survives every
automation run.
"""

from __future__ import annotations

from typing import Any, Mapping

from .analyze import percentages
from .render import format_bytes, format_int, format_percent

START_MARKER = "<!-- LANG_STATS_START -->"
END_MARKER = "<!-- LANG_STATS_END -->"


def _alt_text(stats: Mapping[str, Any]) -> str:
    languages = stats["languages"]
    if not languages:
        return "No tracked source files were found."
    shares = ", ".join(
        f"{language['name']} {format_percent(language['percentage'])}"
        for language in languages
    )
    return (
        f"Language statistics for cron613/agor: {shares}. "
        f"{format_int(stats['totals']['files'])} files, "
        f"{format_int(stats['totals']['codeLines'])} code lines."
    )


def build_section(stats: Mapping[str, Any]) -> str:
    """Return the complete marker-delimited README section."""
    totals = stats["totals"]
    rows = [
        "| Language | Files | Code lines | Size | Share |",
        "| --- | ---: | ---: | ---: | ---: |",
    ]
    for language in stats["languages"]:
        name = f"**{language['name']}**" if language["name"] == "Agor" else language["name"]
        rows.append(
            "| %s | %s | %s | %s | %s |"
            % (
                name,
                format_int(language["files"]),
                format_int(language["codeLines"]),
                format_bytes(language["bytes"]),
                format_percent(language["percentage"]),
            )
        )
    rows.append(
        "| **Total** | **%s** | **%s** | **%s** | **100.0%%** |"
        % (
            format_int(totals["files"]),
            format_int(totals["codeLines"]),
            format_bytes(totals["bytes"]),
        )
    )

    category_rows = [
        "| Category | Files | Code lines | Share of code |",
        "| --- | ---: | ---: | ---: |",
    ]
    by_category = totals["byCategory"]
    code_shares = percentages({name: bucket["codeLines"] for name, bucket in by_category.items()})
    for name in ("implementation", "test", "benchmark"):
        bucket = by_category.get(name)
        if not bucket:
            continue
        category_rows.append(
            "| %s | %s | %s | %s |"
            % (
                name.capitalize(),
                format_int(bucket["files"]),
                format_int(bucket["codeLines"]),
                format_percent(code_shares.get(name, 0.0)),
            )
        )

    agor = stats["agor"]
    agor_line = (
        "**Agor:** %s code lines in %s files (%s of tracked source by bytes) — "
        "%s implementation, %s test, %s benchmark."
        % (
            format_int(agor["codeLines"]),
            format_int(agor["files"]),
            format_percent(agor["percentage"]),
            format_int(agor["implementation"]["codeLines"]),
            format_int(agor["test"]["codeLines"]),
            format_int(agor["benchmark"]["codeLines"]),
        )
        if agor["files"]
        else "**Agor:** no tracked `.agor` files yet."
    )

    return "\n".join(
        [
            START_MARKER,
            "## Language Statistics",
            "",
            "<picture>",
            '  <source media="(prefers-color-scheme: dark)" srcset="docs/language-stats-dark.svg">',
            '  <img src="docs/language-stats.svg" alt="%s" width="880">' % _alt_text(stats),
            "</picture>",
            "",
            '<a href="LANGUAGE.md"><img src="docs/agor-badge.svg" alt="Agor language badge" height="28"></a>',
            "",
            *rows,
            "",
            agor_line,
            "",
            *category_rows,
            "",
            "<sub>These figures are calculated by this repository's own analyzer "
            "(`analytics/generate.py`) from files tracked by Git, using the language "
            "definitions in `analytics/languages.json`. They are separate from GitHub "
            "Linguist's language bar, which does not know Agor as a language. "
            "Percentages use tracked file bytes; code lines are non-blank lines.</sub>",
            END_MARKER,
            "",
        ]
    )


def update_readme(text: str, section: str) -> str:
    """Replace the marker-delimited section, appending it when absent."""
    if START_MARKER in text and END_MARKER in text:
        start = text.index(START_MARKER)
        end = text.index(END_MARKER, start) + len(END_MARKER)
        before = text[:start]
        after = text[end:]
        if after.startswith("\n"):
            after = after[1:]
        result = before + section
        if after.strip():
            result += "\n" + after
        return result
    if START_MARKER in text or END_MARKER in text:
        raise ValueError("README has only one of the language statistics markers")
    stripped = text.rstrip("\n")
    if stripped:
        stripped += "\n\n"
    return stripped + section
