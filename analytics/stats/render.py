"""Render the language statistics as dependency-free, animated SVG.

The generator uses only the Python standard library and emits plain SVG, so
GitHub Actions can rebuild the images without an image server, API key or any
third-party package. Every number in the output comes from
``stats.analyze.analyze``.

GitHub renders README images inside ``<img>``, where scripts are disabled but
CSS is not. All motion is therefore expressed with CSS ``@keyframes`` in an
inline ``<style>`` element — no JavaScript, no SMIL, no external resources,
no web fonts — and every animation degrades to the fully drawn, static artwork
when the renderer ignores it. ``prefers-reduced-motion: reduce`` switches the
motion off completely.

The dashboard is laid out as a developer-facing widget: a gradient accent rail,
a header with the Agor mark and a live pill, four KPI chips, a glossy stacked
mix bar with a travelling shimmer, a legend whose Agor row is tinted, and a
footer strip that spells out the measured totals.
"""

from __future__ import annotations

import math
from typing import Any, Mapping
from xml.sax.saxutils import escape, quoteattr

WIDTH = 880
PADDING = 28
INNER = WIDTH - 2 * PADDING
BAR_HEIGHT = 18
LEGEND_ROW = 38
CARD_GAP = 12
KPI_TOP = 70
KPI_HEIGHT = 78
RADIUS = 12
AGOR_COLOR = "#7857D6"

_PALETTES: dict[str, dict[str, str]] = {
    "light": {
        "bg": "#ffffff",
        "frame": "#d7dde5",
        "card": "#f7f9fb",
        "cardStroke": "#e4e9ef",
        "panel": "#f7f9fb",
        "dot": "#dde3ea",
        "title": "#11161d",
        "sub": "#5b6572",
        "label": "#1a2028",
        "pct": "#414b57",
        "total": "#1a2028",
        "note": "#727d8b",
        "track": "#eaeef2",
        "kpiLabel": "#79838f",
        "kpiValue": "#11161d",
        "kpiSub": "#79838f",
        "liveBg": "#f4efff",
        "liveStroke": "#ddd0ff",
        "liveText": "#6d46c9",
        "agorTint": "#f4f0ff",
        "agorStroke": "#ddd0ff",
        "divider": "#e4e9ef",
        "ambient1": ".10",
        "ambient2": "0",
    },
    "dark": {
        "bg": "#0d1117",
        "frame": "#262d38",
        "card": "#161b22",
        "cardStroke": "#2a323d",
        "panel": "#151a21",
        "dot": "#1e2530",
        "title": "#eef2f7",
        "sub": "#9aa4b2",
        "label": "#e9eef5",
        "pct": "#c3ccd8",
        "total": "#e9eef5",
        "note": "#8b95a3",
        "track": "#222a34",
        "kpiLabel": "#8b95a3",
        "kpiValue": "#f2f6fa",
        "kpiSub": "#8b95a3",
        "liveBg": "#221a3a",
        "liveStroke": "#3b2f63",
        "liveText": "#c4b5fd",
        "agorTint": "#1b1630",
        "agorStroke": "#372e57",
        "divider": "#262d38",
        "ambient1": ".30",
        "ambient2": "0",
    },
}

_EASE = "cubic-bezier(.22,.68,.36,1)"

#: Motion shared by both dashboard themes. Delays are driven by the ``--d``
#: custom property so each row and bar can be staggered from Python.
_MOTION_CSS = (
    "@keyframes stats-bar-in{0%{transform:scaleX(0)}100%{transform:scaleX(1)}}"
    "@keyframes stats-row-in{0%{opacity:0;transform:translateY(7px)}100%{opacity:1;transform:translateY(0)}}"
    "@keyframes stats-soft{0%,100%{opacity:.26}50%{opacity:.5}}"
    "@keyframes stats-glow{0%,100%{opacity:1}50%{opacity:.78}}"
    "@keyframes stats-shimmer{0%{transform:translateX(-220px);opacity:0}"
    "6%{opacity:.7}30%{opacity:.55}44%{opacity:0}"
    "100%{transform:translateX(1010px);opacity:0}}"
    "@keyframes stats-pulse{0%{transform:scale(.55);opacity:.65}"
    "70%{transform:scale(2.2);opacity:0}100%{transform:scale(2.2);opacity:0}}"
    "@keyframes stats-live{0%,100%{opacity:1}50%{opacity:.45}}"
    ".seg{transform-box:fill-box;transform-origin:left center;"
    "animation-name:stats-bar-in;animation-duration:.9s;animation-timing-function:"
    + _EASE
    + ";animation-fill-mode:backwards;animation-delay:var(--d,0s)}"
    ".seg-agor{transform-box:fill-box;transform-origin:left center;"
    "animation-name:stats-bar-in,stats-glow;animation-duration:.9s,3.4s;"
    "animation-timing-function:"
    + _EASE
    + ",ease-in-out;animation-fill-mode:backwards,none;"
    "animation-delay:var(--d,0s),calc(var(--d,0s) + 1.6s);"
    "animation-iteration-count:1,infinite}"
    ".row{animation-name:stats-row-in;animation-duration:.62s;"
    "animation-timing-function:"
    + _EASE
    + ";animation-fill-mode:backwards;"
    "animation-delay:var(--d,0s)}"
    ".rowbar{transform-box:fill-box;transform-origin:left center;"
    "animation-name:stats-bar-in;animation-duration:1.05s;animation-timing-function:"
    + _EASE
    + ";animation-fill-mode:backwards;animation-delay:calc(var(--d,0s) + .12s)}"
    ".halo{animation:stats-soft 3.6s ease-in-out 1.4s infinite}"
    ".shimmer{animation:stats-shimmer 5.6s cubic-bezier(.35,0,.25,1) 1.1s infinite}"
    ".pulse{transform-box:fill-box;transform-origin:center;"
    "animation:stats-pulse 2.6s ease-out infinite}"
    ".live-dot{animation:stats-live 2.6s ease-in-out infinite}"
    ".accent-glow{animation:stats-soft 5.5s ease-in-out 0s infinite}"
    "@media (prefers-reduced-motion: reduce){"
    ".seg,.seg-agor,.row,.rowbar,.halo,.shimmer,.pulse,.live-dot,.accent-glow"
    "{animation:none}}"
)

#: Declarations that carry theme colours. The light dashboard reuses the same
#: selectors inside ``prefers-color-scheme: dark`` so a single file follows the
#: reader's GitHub theme.
_THEME_SELECTORS = (
    ("bg", ".bg{fill:%s}"),
    ("frame", ".frame{stroke:%s}"),
    ("card", ".card{fill:%s;stroke:%s}"),
    ("panel", ".panel{fill:%s;stroke:%s}"),
    ("dot", ".dot{fill:%s}"),
    ("title", ".title{fill:%s}"),
    ("sub", ".sub{fill:%s}"),
    ("label", ".label{fill:%s}"),
    ("pct", ".pct{fill:%s}"),
    ("total", ".total{fill:%s}"),
    ("note", ".note{fill:%s}"),
    ("track", ".track{fill:%s}"),
    ("kpiLabel", ".kpi-label{fill:%s}"),
    ("kpiValue", ".kpi-value{fill:%s}"),
    ("kpiSub", ".kpi-sub{fill:%s}"),
    ("divider", ".divider{stroke:%s}"),
)


def _palette_css(palette: Mapping[str, str], override: bool = False) -> str:
    """Colour rules for one palette; ``override`` drops the static typography."""
    if override:
        return (
            ".bg{fill:%(bg)s}"
            ".frame{stroke:%(frame)s}"
            ".card{fill:%(card)s;stroke:%(cardStroke)s}"
            ".panel{fill:%(panel)s;stroke:%(cardStroke)s}"
            ".dot{fill:%(dot)s}"
            ".title{fill:%(title)s}"
            ".sub{fill:%(sub)s}"
            ".label{fill:%(label)s}"
            ".pct{fill:%(pct)s}"
            ".total{fill:%(total)s}"
            ".note{fill:%(note)s}"
            ".track{fill:%(track)s}"
            ".kpi-label{fill:%(kpiLabel)s}"
            ".kpi-value{fill:%(kpiValue)s}"
            ".kpi-sub{fill:%(kpiSub)s}"
            ".divider{stroke:%(divider)s}"
            ".pill{fill:%(liveBg)s;stroke:%(liveStroke)s}"
            ".live-text,.live-dot{fill:%(liveText)s}"
            ".pulse{stroke:%(liveText)s}"
            ".row-agor{fill:%(agorTint)s;stroke:%(agorStroke)s}"
            ".amb-1{stop-opacity:%(ambient1)s}"
            ".amb-2{stop-opacity:%(ambient2)s}"
            ".bar-frame{stroke:%(cardStroke)s}"
            % palette
        )
    return (
        ".bg{fill:%(bg)s}"
        ".frame{fill:none;stroke:%(frame)s}"
        ".card{fill:%(card)s;stroke:%(cardStroke)s}"
        ".panel{fill:%(panel)s;stroke:%(cardStroke)s}"
        ".dot{fill:%(dot)s}"
        ".title{fill:%(title)s;font-size:19px;font-weight:700;letter-spacing:-.2px}"
        ".sub{fill:%(sub)s;font-size:11.5px}"
        ".label{fill:%(label)s;font-size:13px}"
        ".pct{fill:%(pct)s;font-size:12.5px;font-weight:600;"
        "font-variant-numeric:tabular-nums}"
        ".total{fill:%(total)s;font-size:11.5px;font-weight:500;"
        "font-variant-numeric:tabular-nums}"
        ".note{fill:%(note)s;font-size:10.5px}"
        ".track{fill:%(track)s}"
        ".kpi-label{fill:%(kpiLabel)s;font-size:9.5px;font-weight:700;"
        "letter-spacing:1.1px}"
        ".kpi-value{fill:%(kpiValue)s;font-size:21px;font-weight:700;"
        "letter-spacing:-.4px;font-variant-numeric:tabular-nums}"
        ".kpi-sub{fill:%(kpiSub)s;font-size:10px}"
        ".divider{stroke-width:1}"
        ".pill{fill:%(liveBg)s;stroke:%(liveStroke)s}"
        ".live-text{fill:%(liveText)s;font-size:9.5px;font-weight:700;"
        "letter-spacing:1.3px}"
        ".live-dot{fill:%(liveText)s}"
        ".pulse{fill:none;stroke:%(liveText)s;stroke-width:1.2}"
        ".row-agor{fill:%(agorTint)s;stroke:%(agorStroke)s}"
        ".amb-1{stop-opacity:%(ambient1)s}"
        ".amb-2{stop-opacity:%(ambient2)s}"
        ".bar-frame{fill:none;stroke:%(cardStroke)s}"
        % palette
    )


def _style(theme: str) -> str:
    palette = _PALETTES[theme]
    css = _palette_css(palette) + _MOTION_CSS
    if theme == "light":
        css += (
            "@media (prefers-color-scheme: dark){"
            + _palette_css(_PALETTES["dark"], override=True)
            + "}"
        )
    return css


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


def _delay(seconds: float) -> str:
    """Seconds as the inline delay used to stagger an element's entrance."""
    return "%.2fs" % seconds


def _share(part: float, whole: float) -> float:
    return (part / whole) if whole else 0.0


def _defs(height: int) -> str:
    return (
        "<defs>"
        '<linearGradient id="accent" x1="0" y1="0" x2="1" y2="0">'
        '<stop offset="0" stop-color="#6d46c9"/>'
        '<stop offset=".34" stop-color="#8b6be8"/>'
        '<stop offset=".66" stop-color="#b79cff"/>'
        '<stop offset="1" stop-color="#7857d6"/>'
        "</linearGradient>"
        '<linearGradient id="agor-grad" x1="0" y1="0" x2="1" y2="1">'
        '<stop offset="0" stop-color="#9a7bf0"/>'
        '<stop offset=".55" stop-color="#7857d6"/>'
        '<stop offset="1" stop-color="#5b3cb8"/>'
        "</linearGradient>"
        '<linearGradient id="gloss" x1="0" y1="0" x2="0" y2="1">'
        '<stop offset="0" stop-color="#ffffff" stop-opacity=".34"/>'
        '<stop offset=".55" stop-color="#ffffff" stop-opacity=".08"/>'
        '<stop offset="1" stop-color="#ffffff" stop-opacity="0"/>'
        "</linearGradient>"
        '<linearGradient id="row-gloss" x1="0" y1="0" x2="0" y2="1">'
        '<stop offset="0" stop-color="#ffffff" stop-opacity=".30"/>'
        '<stop offset="1" stop-color="#ffffff" stop-opacity="0"/>'
        "</linearGradient>"
        '<linearGradient id="shimmer" x1="0" y1="0" x2="1" y2="0">'
        '<stop offset="0" stop-color="#ffffff" stop-opacity="0"/>'
        '<stop offset=".5" stop-color="#ffffff" stop-opacity=".5"/>'
        '<stop offset="1" stop-color="#ffffff" stop-opacity="0"/>'
        "</linearGradient>"
        '<radialGradient id="ambient" cx=".86" cy="-.05" r="1.1">'
        '<stop class="amb-1" offset="0" stop-color="#7857d6"/>'
        '<stop class="amb-2" offset="1" stop-color="#7857d6"/>'
        "</radialGradient>"
        '<pattern id="grid-dots" width="18" height="18" patternUnits="userSpaceOnUse">'
        '<circle class="dot" cx="1.2" cy="1.2" r="1.1"/>'
        "</pattern>"
        '<clipPath id="card-clip"><rect width="%d" height="%d" rx="%d"/></clipPath>'
        '<clipPath id="tile-clip"><rect x="%d" y="20" width="36" height="36" rx="11"/>'
        "</clipPath>"
        "</defs>"
        % (WIDTH, height, RADIUS, PADDING)
    )


def _symbol(x: float, y: float) -> str:
    """The Agor mark: a monoline A inside a rounded, gradient-lit tile."""
    return (
        '<g>'
        '<rect x="%.1f" y="%.1f" width="36" height="36" rx="11" fill="url(#agor-grad)"/>'
        '<rect x="%.1f" y="%.1f" width="36" height="36" rx="11" fill="url(#gloss)"/>'
        '<rect x="%.1f" y="%.1f" width="36" height="36" rx="11" fill="none" '
        'stroke="#ffffff" stroke-opacity=".22"/>'
        '<g transform="translate(%.1f,%.1f)" fill="none" stroke="#ffffff" '
        'stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round">'
        '<path d="M1.5 15.4 L7 1.6"/>'
        '<path d="M7 1.6 L12.5 15.4"/>'
        '<path d="M4 10.4 L10 10.4"/>'
        "</g>"
        "</g>"
        % (x, y, x, y, x, y, x + 11.0, y + 10.0)
    )


def _header(stats: Mapping[str, Any]) -> str:
    parts = [_symbol(PADDING, 20)]
    parts.append(
        '<text class="title" x="%d" y="39">Language Statistics</text>'
        % (PADDING + 48)
    )
    languages = stats["languages"]
    subtitle = "Git-tracked source files · measured natively"
    if languages:
        subtitle = "Git-tracked source files · %d languages · measured natively" % len(
            languages
        )
    parts.append(
        '<text class="sub" x="%d" y="55">%s</text>'
        % (PADDING + 48, escape(subtitle))
    )

    right = WIDTH - PADDING
    # LIVE pill with a breathing dot: the dashboard reads as a live feed.
    live_w, live_h = 62, 22
    live_x = right - live_w
    parts.append(
        '<rect class="pill" x="%.1f" y="21" width="%d" height="%d" rx="%d"/>'
        % (live_x, live_w, live_h, live_h // 2)
    )
    parts.append(
        '<circle class="pulse" cx="%.1f" cy="32" r="4"/>' % (live_x + 15)
    )
    parts.append(
        '<circle class="live-dot" cx="%.1f" cy="32" r="2.8"/>' % (live_x + 15)
    )
    parts.append(
        '<text class="live-text" x="%.1f" y="35.6">LIVE</text>' % (live_x + 25)
    )

    agor = stats.get("agor") or {}
    if agor.get("percentage") is not None and agor.get("files"):
        label = "Agor %s" % format_percent(agor["percentage"])
        pill_w = max(66, int(len(label) * 6.4) + 26)
        pill_x = live_x - 8 - pill_w
        parts.append(
            '<rect x="%.1f" y="21" width="%d" height="22" rx="11" '
            'fill="url(#agor-grad)"/>' % (pill_x, pill_w)
        )
        parts.append(
            '<rect x="%.1f" y="21" width="%d" height="22" rx="11" fill="url(#gloss)"/>'
            % (pill_x, pill_w)
        )
        parts.append(
            '<text x="%.1f" y="35.6" fill="#ffffff" font-size="10.5" '
            'font-weight="700" text-anchor="middle">%s</text>'
            % (pill_x + pill_w / 2.0, escape(label))
        )
    return "".join(parts)


def _kpi_card(
    x: float, top: float, width: float, label: str, value: str, caption: str
) -> str:
    return (
        '<g>'
        '<rect class="card" x="%.1f" y="%.1f" width="%.1f" height="%d" rx="10"/>'
        '<text class="kpi-label" x="%.1f" y="%.1f">%s</text>'
        '<text class="kpi-value" x="%.1f" y="%.1f">%s</text>'
        '<text class="kpi-sub" x="%.1f" y="%.1f">%s</text>'
        "</g>"
        % (
            x,
            top,
            width,
            KPI_HEIGHT,
            x + 14,
            top + 20,
            escape(label),
            x + 14,
            top + 48,
            escape(value),
            x + 14,
            top + 65,
            escape(caption),
        )
    )


def _kpis(stats: Mapping[str, Any], top: float) -> str:
    totals = stats["totals"]
    categories = totals.get("byCategory") or {}
    narrow = 166.0
    wide = INNER - 3 * narrow - 3 * CARD_GAP
    parts: list[str] = []

    parts.append(
        _kpi_card(
            PADDING,
            top,
            narrow,
            "FILES",
            format_int(totals["files"]),
            "%d languages" % totals.get("languages", len(stats["languages"])),
        )
    )
    parts.append(
        _kpi_card(
            PADDING + narrow + CARD_GAP,
            top,
            narrow,
            "CODE LINES",
            format_int(totals["codeLines"]),
            "non-blank lines",
        )
    )
    parts.append(
        _kpi_card(
            PADDING + 2 * (narrow + CARD_GAP),
            top,
            narrow,
            "SIZE",
            format_bytes(totals["bytes"]),
            "%s lines in total" % format_int(totals.get("totalLines", 0)),
        )
    )

    # Composition chip: how the measured code splits between implementation,
    # tests and benchmarks.
    total_lines = float(totals.get("codeLines") or 0)
    wide_x = PADDING + 3 * (narrow + CARD_GAP)
    columns = (
        ("impl", categories.get("implementation") or {}),
        ("test", categories.get("test") or {}),
        ("bench", categories.get("benchmark") or {}),
    )
    parts.append(
        '<rect class="card" x="%.1f" y="%.1f" width="%.1f" height="%d" rx="10"/>'
        % (wide_x, top, wide, KPI_HEIGHT)
    )
    parts.append(
        '<text class="kpi-label" x="%.1f" y="%.1f">IMPL · TEST · BENCH</text>'
        % (wide_x + 14, top + 20)
    )
    step = (wide - 28) / 3.0
    for index in (1, 2):
        divider_x = wide_x + 14 + index * step - 16
        parts.append(
            '<line class="divider" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f"/>'
            % (divider_x, top + 33, divider_x, top + 57)
        )
    for index, (name, bucket) in enumerate(columns):
        column_x = wide_x + 14 + index * step
        lines = bucket.get("codeLines", 0)
        parts.append(
            '<text class="kpi-value" x="%.1f" y="%.1f" font-size="15">%s</text>'
            % (column_x, top + 47, format_int(lines))
        )
        parts.append(
            '<text class="kpi-sub" x="%.1f" y="%.1f">%s %.1f%%</text>'
            % (column_x, top + 64, name, _share(lines, total_lines) * 100.0)
        )
    return "".join(parts)


def _bar(stats: Mapping[str, Any], top: float) -> str:
    languages = stats["languages"]
    total = sum(language[stats["percentageBasis"]] for language in languages)
    rx = BAR_HEIGHT / 2.0
    parts = [
        '<clipPath id="bar-clip"><rect x="%d" y="%.1f" width="%d" height="%d" '
        'rx="%.1f"/></clipPath>' % (PADDING, top, INNER, BAR_HEIGHT, rx)
    ]
    if total <= 0:
        parts.append(
            '<rect class="track" x="%d" y="%.1f" width="%d" height="%d" rx="%.1f"/>'
            % (PADDING, top, INNER, BAR_HEIGHT, rx)
        )
        return "".join(parts)
    parts.append('<g clip-path="url(#bar-clip)">')
    offset = 0.0
    for index, language in enumerate(languages):
        width = INNER * language[stats["percentageBasis"]] / total
        is_agor = language["color"].upper() == AGOR_COLOR.upper()
        css_class = "seg seg-agor" if is_agor else "seg"
        parts.append(
            '<rect class="%s" x="%.2f" y="%.1f" width="%.2f" height="%d" fill="%s" '
            'style="--d:%s"><title>%s: %s</title></rect>'
            % (
                css_class,
                PADDING + offset,
                top,
                max(width, 0.5),
                BAR_HEIGHT,
                language["color"],
                _delay(index * 0.09),
                escape(language["name"]),
                format_percent(language["percentage"]),
            )
        )
        offset += width
    # Glass: a vertical highlight over the whole track, then one travelling
    # shimmer pass every five seconds.
    parts.append(
        '<rect x="%d" y="%.1f" width="%d" height="%d" fill="url(#gloss)"/>'
        % (PADDING, top, INNER, BAR_HEIGHT)
    )
    parts.append(
        '<rect class="shimmer" x="%d" y="%.1f" width="180" height="%d" '
        'fill="url(#shimmer)"/>' % (PADDING, top, BAR_HEIGHT)
    )
    parts.append("</g>")
    parts.append(
        '<rect class="bar-frame" x="%d" y="%.1f" width="%d" height="%d" rx="%.1f"/>'
        % (PADDING, top, INNER, BAR_HEIGHT, rx)
    )
    return "".join(parts)


def _legend(stats: Mapping[str, Any], top: float) -> tuple[str, float]:
    languages = stats["languages"]
    if not languages:
        return "", top - 22
    column_width = INNER / 2.0
    total = sum(language[stats["percentageBasis"]] for language in languages)
    dot_offset = 16.0
    text_offset = 28.0
    bar_x_offset = 28.0
    bar_width = column_width - 34 - bar_x_offset
    parts: list[str] = []
    for index, language in enumerate(languages):
        column, row = index % 2, index // 2
        x = PADDING + column * column_width
        baseline = top + row * LEGEND_ROW
        is_agor = language["color"].upper() == AGOR_COLOR.upper()
        parts.append('<g class="row" style="--d:%s">' % _delay(index * 0.07))
        if is_agor:
            # A tinted plate pulls the eye to the project's own language.
            parts.append(
                '<rect class="row-agor" x="%.1f" y="%.1f" width="%.1f" height="26" '
                'rx="8"/>' % (x, baseline - 16, column_width - 18)
            )
            parts.append(
                '<circle class="halo" cx="%.1f" cy="%.1f" r="9" fill="%s" opacity=".26"/>'
                % (x + dot_offset, baseline - 4, language["color"])
            )
        parts.append(
            '<circle cx="%.1f" cy="%.1f" r="4.5" fill="%s"/>'
            % (x + dot_offset, baseline - 4, language["color"])
        )
        parts.append(
            '<text class="label" x="%.1f" y="%.1f"%s>%s</text>'
            % (
                x + text_offset,
                baseline,
                ' font-weight="700"' if is_agor else "",
                escape(language["name"]),
            )
        )
        parts.append(
            '<text class="pct" x="%.1f" y="%.1f" text-anchor="end">%s</text>'
            % (x + column_width - 34, baseline, format_percent(language["percentage"]))
        )
        parts.append(
            '<rect class="track" x="%.1f" y="%.1f" width="%.1f" height="5" rx="2.5"/>'
            % (x + bar_x_offset, baseline + 8, bar_width)
        )
        share = _share(language[stats["percentageBasis"]], total)
        fill_width = bar_width * share
        if share >= 0.001:
            # Keep sub-percent shares visible without inventing a sliver for 0.0%.
            fill_width = max(fill_width, 1.5)
        parts.append(
            '<rect class="rowbar" x="%.1f" y="%.1f" width="%.2f" height="5" rx="2.5" '
            'fill="%s"><title>%s: %s</title></rect>'
            % (
                x + bar_x_offset,
                baseline + 8,
                fill_width,
                language["color"],
                escape(language["name"]),
                format_percent(language["percentage"]),
            )
        )
        parts.append(
            '<rect x="%.1f" y="%.1f" width="%.2f" height="2" rx="1" '
            'fill="url(#row-gloss)"/>'
            % (x + bar_x_offset, baseline + 8, fill_width)
        )
        parts.append("</g>")
    rows = math.ceil(len(languages) / 2)
    return "".join(parts), top + (rows - 1) * LEGEND_ROW + 20


def _footer(stats: Mapping[str, Any], top: float) -> tuple[str, float]:
    totals = stats["totals"]
    agor = stats.get("agor") or {}
    height = 74 if agor.get("files") else 56
    parts = [
        '<rect class="panel" x="%d" y="%.1f" width="%d" height="%d" rx="10"/>'
        % (PADDING, top, INNER, height),
        '<rect x="%d" y="%.1f" width="3" height="%d" rx="1.5" fill="url(#agor-grad)"/>'
        % (PADDING, top + 11, height - 22),
    ]
    line = top + 26
    if agor.get("files"):
        detail_parts = [
            "%s implementation" % format_int(agor["implementation"]["codeLines"]),
            "%s test" % format_int(agor["test"]["codeLines"]),
        ]
        if agor.get("benchmark", {}).get("codeLines"):
            detail_parts.append(
                "benchmark %s" % format_int(agor["benchmark"]["codeLines"])
            )
        detail = "Agor %s · %s files · %s code lines (%s)" % (
            format_percent(agor["percentage"]),
            format_int(agor["files"]),
            format_int(agor["codeLines"]),
            ", ".join(detail_parts),
        )
        parts.append(
            '<rect class="halo" x="%.1f" y="%.1f" width="18" height="18" rx="6" '
            'fill="%s" opacity=".2"/>' % (PADDING + 16, line - 12, AGOR_COLOR)
        )
        parts.append(
            '<rect x="%.1f" y="%.1f" width="12" height="12" rx="3.5" '
            'fill="url(#agor-grad)"/>' % (PADDING + 19, line - 9)
        )
        parts.append(
            '<text class="label" x="%.1f" y="%.1f" font-weight="600">%s</text>'
            % (PADDING + 38, line, escape(detail))
        )
        line += 19
    parts.append(
        '<text class="total" x="%.1f" y="%.1f">%s files · %s code lines · %s</text>'
        % (
            PADDING + 19,
            line,
            format_int(totals["files"]),
            format_int(totals["codeLines"]),
            format_bytes(totals["bytes"]),
        )
    )
    parts.append(
        '<text class="note" x="%.1f" y="%.1f">Percentages use tracked file bytes; '
        "code lines are non-blank. Measured natively from Git-tracked files — "
        "independent of GitHub Linguist.</text>" % (PADDING + 19, line + 16)
    )
    return "".join(parts), top + height


def render_dashboard(stats: Mapping[str, Any], theme: str = "light") -> str:
    """Return a complete SVG document for the measured statistics."""
    if theme not in _PALETTES:
        raise ValueError(f"unknown theme: {theme}")
    languages = stats["languages"]
    bar_top = KPI_TOP + KPI_HEIGHT + 14
    legend_top = bar_top + BAR_HEIGHT + 22
    legend, legend_bottom = _legend(stats, legend_top) if languages else ("", bar_top + BAR_HEIGHT)
    footer_top = legend_bottom + 14
    footer, footer_bottom = _footer(stats, footer_top)
    height = int(math.ceil(footer_bottom + 24))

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
        _header(stats),
        _kpis(stats, KPI_TOP),
        _bar(stats, bar_top),
        legend,
        footer,
    ]

    return (
        '<?xml version="1.0" encoding="UTF-8"?>\n'
        '<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" '
        'preserveAspectRatio="xMidYMid meet" role="img" aria-labelledby="stats-title stats-desc" '
        'style="max-width:100%%;height:auto" font-family="-apple-system,BlinkMacSystemFont,'
        "&#39;Segoe UI&#39;,Helvetica,Arial,sans-serif\">\n"
        '<title id="stats-title">%s</title>\n'
        '<desc id="stats-desc">%s</desc>\n'
        "<style>%s</style>\n"
        "%s\n"
        '<g clip-path="url(#card-clip)">\n'
        '<rect class="bg" width="%d" height="%d"/>\n'
        '<rect width="%d" height="%d" fill="url(#grid-dots)"/>\n'
        '<rect width="%d" height="%d" fill="url(#ambient)"/>\n'
        '<rect width="%d" height="3.5" fill="url(#accent)"/>\n'
        '<rect class="accent-glow" x="0" y="3" width="%d" height="9" '
        'fill="url(#accent)" opacity=".09"/>\n'
        "</g>\n"
        '<rect class="frame" x="0.5" y="0.5" width="%d" height="%d" rx="%d"/>\n'
        "%s\n</svg>\n"
        % (
            WIDTH,
            height,
            WIDTH,
            height,
            escape(title),
            escape(description),
            _style(theme),
            _defs(height),
            WIDTH,
            height,
            WIDTH,
            height,
            WIDTH,
            height,
            WIDTH,
            WIDTH,
            WIDTH - 1,
            height - 1,
            RADIUS,
            "\n".join(body),
        )
    )


def render_badge(stats: Mapping[str, Any], theme: str = "light") -> str:
    """Return an animated shields-style badge for Agor, generated from real numbers."""
    agor = stats.get("agor") or {}
    files = agor.get("files", 0)
    percentage = agor.get("percentage", 0.0)
    code_lines = agor.get("codeLines", 0)
    left = "language"
    right = f"Agor {format_percent(percentage)}"
    if files:
        right = f"{right} · {format_int(code_lines)} lines"
    label_width = 92
    icon_size = 15.0
    icon_x = 11.0
    right_width = max(96, int(12 + len(right) * 6.3))
    width = label_width + right_width
    text_color = "#ffffff" if theme == "light" else "#0d1117"
    if theme == "dark":
        text_color = "#e6edf3"
    label_light = "#2f3843" if theme == "light" else "#1f2630"
    label_dark = "#1c222a" if theme == "light" else "#0f141b"
    color = agor.get("color") or AGOR_COLOR
    if not agor:
        color = AGOR_COLOR

    # The shine travels from just outside the label edge to just past the far
    # end of the badge, so it always reads as a single soft pass.
    shine_start = -34
    shine_end = right_width + 34
    style = (
        "@keyframes badge-shine{0%%{transform:translateX(%dpx);opacity:0}"
        "6%%{opacity:.9}38%%{transform:translateX(%dpx);opacity:0}"
        "100%%{transform:translateX(%dpx);opacity:0}}"
        "@keyframes badge-glow{0%%,100%%{opacity:0}50%%{opacity:.10}}"
        "@keyframes badge-pulse{0%%{transform:scale(.6);opacity:.65}"
        "70%%{transform:scale(2.2);opacity:0}100%%{transform:scale(2.2);opacity:0}}"
        ".shine{animation:badge-shine 5.2s ease-in-out 1.1s infinite}"
        ".glow{animation:badge-glow 3.4s ease-in-out 1.2s infinite}"
        ".beacon{transform-box:fill-box;transform-origin:center;"
        "animation:badge-pulse 2.8s ease-out infinite}"
        "@media (prefers-reduced-motion: reduce){.shine,.glow,.beacon{animation:none}}"
        % (shine_start, shine_end, shine_end)
    )

    label_center = icon_x + icon_size + (label_width - icon_x - icon_size - 6) / 2.0

    return (
        '<?xml version="1.0" encoding="UTF-8"?>\n'
        '<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="28" viewBox="0 0 %d 28" '
        'role="img" aria-label=%s font-family="-apple-system,BlinkMacSystemFont,'
        "&#39;Segoe UI&#39;,Helvetica,Arial,sans-serif\">\n"
        "<title>%s</title>\n"
        "<style>%s</style>\n"
        "<defs>\n"
        '<linearGradient id="badge-shine-gradient" x1="0" y1="0" x2="1" y2="0">\n'
        '<stop offset="0" stop-color="#ffffff" stop-opacity="0"/>\n'
        '<stop offset="0.5" stop-color="#ffffff" stop-opacity="0.55"/>\n'
        '<stop offset="1" stop-color="#ffffff" stop-opacity="0"/>\n'
        "</linearGradient>\n"
        '<linearGradient id="badge-sheen" x1="0" y1="0" x2="0" y2="1">\n'
        '<stop offset="0" stop-color="#ffffff" stop-opacity="0.22"/>\n'
        '<stop offset="0.48" stop-color="#ffffff" stop-opacity="0.04"/>\n'
        '<stop offset="1" stop-color="#000000" stop-opacity="0.16"/>\n'
        "</linearGradient>\n"
        '<linearGradient id="badge-label-fill" x1="0" y1="0" x2="0" y2="1">\n'
        '<stop offset="0" stop-color="%s"/>\n'
        '<stop offset="1" stop-color="%s"/>\n'
        "</linearGradient>\n"
        '<linearGradient id="badge-icon-fill" x1="0" y1="0" x2="1" y2="1">\n'
        '<stop offset="0" stop-color="#9a7bf0"/>\n'
        '<stop offset="0.55" stop-color="#7857d6"/>\n'
        '<stop offset="1" stop-color="#5b3cb8"/>\n'
        "</linearGradient>\n"
        "</defs>\n"
        '<clipPath id="badge-clip"><rect width="%d" height="28" rx="6"/></clipPath>\n'
        '<clipPath id="badge-label-clip"><rect width="%d" height="28" rx="6"/></clipPath>\n'
        '<clipPath id="badge-right-clip"><rect x="%d" width="%d" height="28"/></clipPath>\n'
        '<g clip-path="url(#badge-clip)">\n'
        '<rect width="%d" height="28" fill="url(#badge-label-fill)"/>\n'
        '<rect x="%d" width="%d" height="28" fill="%s"/>\n'
        '<rect width="%d" height="28" fill="url(#badge-sheen)"/>\n'
        '<rect x="%d" width="1" height="28" fill="#ffffff" fill-opacity="0.22"/>\n'
        '<g clip-path="url(#badge-right-clip)">\n'
        '<rect class="glow" x="%d" width="%d" height="28" fill="#ffffff"/>\n'
        '<rect class="shine" x="%d" y="0" width="34" height="28" '
        'fill="url(#badge-shine-gradient)"/>\n'
        "</g>\n"
        "</g>\n"
        '<g clip-path="url(#badge-label-clip)">'
        '<circle class="beacon" cx="%.1f" cy="%.1f" r="%.1f" fill="none" '
        'stroke="#ffffff" stroke-opacity="0.32" stroke-width="1.1"/>'
        "</g>\n"
        '<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%.1f" '
        'fill="url(#badge-icon-fill)"/>\n'
        '<g transform="translate(%.1f,%.1f)" fill="none" stroke="#ffffff" '
        'stroke-width="1.45" stroke-linecap="round" stroke-linejoin="round">\n'
        '<path d="M3 10.6 L7 2.9"/>\n'
        '<path d="M7 2.9 L11 10.6"/>\n'
        '<path d="M4.5 7.8 L9.5 7.8"/>\n'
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
            style,
            label_light,
            label_dark,
            width,
            label_width,
            label_width,
            right_width,
            label_width,
            label_width,
            right_width,
            color,
            width,
            label_width - 1,
            label_width,
            right_width,
            label_width,
            icon_x + icon_size / 2.0,
            14.0,
            icon_size / 2.0 + 2.0,
            icon_x,
            6.5,
            icon_size,
            icon_size,
            icon_size * 0.3,
            icon_x + 1.0,
            7.5,
            text_color,
            label_center,
            escape(left),
            label_width + right_width / 2,
            escape(right),
        )
    )
