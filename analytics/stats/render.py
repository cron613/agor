"""Render the language statistics as dependency-free SVG.

The generator uses only the Python standard library and emits plain SVG, so
GitHub Actions can rebuild the images without an image server, API key or any
third-party package. Every number in the output comes from
``stats.analyze.analyze``.
"""

from __future__ import annotations

import math
from typing import Any, Mapping
from xml.sax.saxutils import escape, quoteattr

WIDTH = 880
PADDING = 28
BAR_HEIGHT = 14
LEGEND_ROW = 22

_PALETTES: dict[str, dict[str, str]] = {
    "light": {
        "bg": "#ffffff",
        "frame": "#d0d7de",
        "title": "#1f2328",
        "sub": "#59636e",
        "label": "#1f2328",
        "pct": "#59636e",
        "track": "#eaeef2",
    },
    "dark": {
        "bg": "#0d1117",
        "frame": "#30363d",
        "title": "#e6edf3",
        "sub": "#9198a1",
        "label": "#e6edf3",
        "pct": "#9198a1",
        "track": "#21262d",
    },
}


def format_bytes(size: int) -> str:
    if size < 1024:
        return f"{size:,} B"
    value = size / 1024
    for unit in ("KB", "MB", "GB"):
        if value < 1024 or unit == "GB":
            return f"{value:,.1f} {unit}"
        value /= 1024
    return f"{size:,} B"


def format_int(value: int) -> str:
    return f"{value:,}"


def format_percent(value: float) -> str:
    return f"{value:.1f}%"


def _style(theme: str) -> str:
    palette = _PALETTES[theme]
    rules = [
        ".bg{fill:%s}" % palette["bg"],
        ".frame{fill:%s;stroke:%s}" % (palette["bg"], palette["frame"]),
        ".title{fill:%s;font-size:18px;font-weight:600}" % palette["title"],
        ".sub{fill:%s;font-size:12px}" % palette["sub"],
        ".label{fill:%s;font-size:13px}" % palette["label"],
        ".pct{fill:%s;font-size:12.5px}" % palette["pct"],
        ".total{fill:%s;font-size:13px;font-weight:600}" % palette["title"],
        ".note{fill:%s;font-size:11px}" % palette["sub"],
        ".track{fill:%s}" % palette["track"],
    ]
    css = "".join(rules)
    if theme == "light":
        dark = _PALETTES["dark"]
        css += (
            "@media (prefers-color-scheme: dark){"
            ".bg{fill:%s}.frame{fill:%s;stroke:%s}.title{fill:%s}.sub{fill:%s}"
            ".label{fill:%s}.pct{fill:%s}.total{fill:%s}.note{fill:%s}.track{fill:%s}"
            "}" % (
                dark["bg"],
                dark["bg"],
                dark["frame"],
                dark["title"],
                dark["sub"],
                dark["label"],
                dark["pct"],
                dark["title"],
                dark["sub"],
                dark["track"],
            )
        )
    return css


def _bar(stats: Mapping[str, Any]) -> str:
    languages = stats["languages"]
    inner = WIDTH - 2 * PADDING
    total = sum(language[stats["percentageBasis"]] for language in languages)
    parts = [
        '<clipPath id="bar-clip"><rect x="%d" y="52" width="%d" height="%d" rx="7"/></clipPath>'
        % (PADDING, inner, BAR_HEIGHT)
    ]
    if total <= 0:
        parts.append(
            '<rect class="track" x="%d" y="52" width="%d" height="%d" rx="7"/>'
            % (PADDING, inner, BAR_HEIGHT)
        )
        return "".join(parts)
    parts.append('<g clip-path="url(#bar-clip)">')
    offset = 0.0
    for language in languages:
        width = inner * language[stats["percentageBasis"]] / total
        parts.append(
            '<rect x="%.2f" y="52" width="%.2f" height="%d" fill="%s"><title>%s: %s</title></rect>'
            % (
                PADDING + offset,
                max(width, 0.5),
                BAR_HEIGHT,
                language["color"],
                escape(language["name"]),
                format_percent(language["percentage"]),
            )
        )
        offset += width
    parts.append("</g>")
    return "".join(parts)


def _legend(stats: Mapping[str, Any], top: int) -> tuple[str, int]:
    languages = stats["languages"]
    if not languages:
        return "", top
    column_width = (WIDTH - 2 * PADDING) / 2
    parts: list[str] = []
    for index, language in enumerate(languages):
        column, row = index % 2, index // 2
        x = PADDING + column * column_width
        baseline = top + row * LEGEND_ROW
        parts.append(
            '<circle cx="%.1f" cy="%.1f" r="5" fill="%s"/>'
            % (x + 5, baseline - 4, language["color"])
        )
        parts.append(
            '<text class="label" x="%.1f" y="%d">%s</text>'
            % (x + 18, baseline, escape(language["name"]))
        )
        parts.append(
            '<text class="pct" x="%.1f" y="%d" text-anchor="end">%s</text>'
            % (x + column_width - 24, baseline, format_percent(language["percentage"]))
        )
    rows = math.ceil(len(languages) / 2)
    return "".join(parts), top + (rows - 1) * LEGEND_ROW


def _summary(stats: Mapping[str, Any], top: int) -> tuple[str, int]:
    totals = stats["totals"]
    parts = [
        '<text class="total" x="%d" y="%d">%s files · %s code lines · %s</text>'
        % (
            PADDING,
            top,
            format_int(totals["files"]),
            format_int(totals["codeLines"]),
            format_bytes(totals["bytes"]),
        )
    ]
    agor = stats.get("agor") or {}
    if agor.get("files"):
        parts = [
            "%s implementation" % format_int(agor["implementation"]["codeLines"]),
            "%s test" % format_int(agor["test"]["codeLines"]),
        ]
        if agor.get("benchmark", {}).get("codeLines"):
            parts.append("benchmark %s" % format_int(agor["benchmark"]["codeLines"]))
        detail = "Agor %s · %s files · %s code lines (%s)" % (
            format_percent(agor["percentage"]),
            format_int(agor["files"]),
            format_int(agor["codeLines"]),
            ", ".join(parts),
        )
        parts.append(
            '<rect x="%d" y="%d" width="10" height="10" rx="2" fill="#7857D6"/>'
            % (PADDING, top + 10)
        )
        parts.append(
            '<text class="label" x="%d" y="%d">%s</text>'
            % (PADDING + 17, top + 19, escape(detail))
        )
    return "".join(parts), top + 19


def render_dashboard(stats: Mapping[str, Any], theme: str = "light") -> str:
    """Return a complete SVG document for the measured statistics."""
    if theme not in _PALETTES:
        raise ValueError(f"unknown theme: {theme}")
    languages = stats["languages"]
    legend, legend_bottom = _legend(stats, 92) if languages else ("", 78)
    summary_top = legend_bottom + 26
    summary, summary_bottom = _summary(stats, summary_top)
    footnote = summary_bottom + 21
    height = footnote + 35

    alt_languages = ", ".join(
        f"{language['name']} {format_percent(language['percentage'])}"
        for language in languages
    )
    title = "Agor language statistics"
    description = (
        f"Repository source code by language: {alt_languages}. "
        f"{format_int(stats['totals']['files'])} files, "
        f"{format_int(stats['totals']['codeLines'])} code lines."
        if languages
        else "No tracked source files were found."
    )

    body = [
        _bar(stats),
        legend,
        summary,
        '<text class="note" x="%d" y="%d">Percentages use tracked file bytes; code lines are non-blank lines.</text>'
        % (PADDING, footnote),
        '<text class="note" x="%d" y="%d">Measured natively from Git-tracked files — independent of GitHub Linguist.</text>'
        % (PADDING, footnote + 15),
    ]

    return (
        '<?xml version="1.0" encoding="UTF-8"?>\n'
        '<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" '
        'preserveAspectRatio="xMidYMid meet" role="img" aria-labelledby="stats-title stats-desc" '
        'style="max-width:100%%;height:auto" font-family="-apple-system,BlinkMacSystemFont,'
        "&#39;Segoe UI&#39;,Helvetica,Arial,sans-serif\">\n"
        "<title id=\"stats-title\">%s</title>\n"
        "<desc id=\"stats-desc\">%s</desc>\n"
        "<style>%s</style>\n"
        '<rect class="bg" width="%d" height="%d" rx="10"/>\n'
        '<rect class="frame" x="0.5" y="0.5" width="%d" height="%d" rx="10" fill="none"/>\n'
        '<text class="title" x="%d" y="36">Language Statistics</text>\n'
        '<text class="sub" x="%d" y="36" text-anchor="end">Git-tracked source files</text>\n'
        "%s\n</svg>\n"
        % (
            WIDTH,
            height,
            WIDTH,
            height,
            escape(title),
            escape(description),
            _style(theme),
            WIDTH,
            height,
            WIDTH - 1,
            height - 1,
            PADDING,
            WIDTH - PADDING,
            "\n".join(body),
        )
    )


def render_badge(stats: Mapping[str, Any], theme: str = "light") -> str:
    """Return a shields-style badge for Agor, generated from real numbers."""
    agor = stats.get("agor") or {}
    files = agor.get("files", 0)
    percentage = agor.get("percentage", 0.0)
    code_lines = agor.get("codeLines", 0)
    left = "language"
    right = f"Agor {format_percent(percentage)}"
    if files:
        right = f"{right} · {format_int(code_lines)} lines"
    label_width = 76
    right_width = max(90, int(10 + len(right) * 6.3))
    width = label_width + right_width
    text_color = "#ffffff" if theme == "light" else "#0d1117"
    label_fill = "#24292f"
    if theme == "dark":
        label_fill = "#161b22"
        text_color = "#e6edf3"
    color = agor.get("color") or "#7857D6"
    if not agor:
        color = "#7857D6"

    return (
        '<?xml version="1.0" encoding="UTF-8"?>\n'
        '<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="28" viewBox="0 0 %d 28" '
        'role="img" aria-label=%s font-family="-apple-system,BlinkMacSystemFont,'
        "&#39;Segoe UI&#39;,Helvetica,Arial,sans-serif\">\n"
        "<title>%s</title>\n"
        '<clipPath id="badge-clip"><rect width="%d" height="28" rx="6"/></clipPath>\n'
        '<g clip-path="url(#badge-clip)">\n'
        '<rect width="%d" height="28" fill="%s"/>\n'
        '<rect x="%d" width="%d" height="28" fill="%s"/>\n'
        "</g>\n"
        '<g fill="%s" font-size="11" font-weight="600" text-anchor="middle">\n'
        '<text x="%.1f" y="18.5">%s</text>\n'
        '<text x="%.1f" y="18.5">%s</text>\n'
        "</g>\n</svg>\n"
        % (
            width,
            width,
            quoteattr(right),
            escape(f"Agor language: {right}"),
            width,
            label_width,
            label_fill,
            label_width,
            right_width,
            color,
            text_color,
            label_width / 2,
            escape(left),
            label_width + right_width / 2,
            escape(right),
        )
    )
