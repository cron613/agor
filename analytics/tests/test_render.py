import re
import unittest
import xml.etree.ElementTree as ET
from pathlib import Path

from stats.analyze import analyze
from stats.config import load_config
from stats.render import format_bytes, format_int, render_badge, render_dashboard
from tests.support import TempRepo

CONFIG = Path(__file__).resolve().parents[1] / "languages.json"
SVG = "{http://www.w3.org/2000/svg}"


def stats_for(files: dict[str, str | bytes]):
    config = load_config(CONFIG)
    repo = TempRepo(files)
    try:
        return analyze(repo.root, config)
    finally:
        repo.cleanup()


def elements_with_class(svg: str, name: str) -> list[ET.Element]:
    root = ET.fromstring(svg.encode("utf-8"))
    return [
        element
        for element in root.iter()
        if name in (element.get("class") or "").split()
    ]


def delays(elements: list[ET.Element]) -> list[float]:
    values = []
    for element in elements:
        match = re.search(r"--d:([0-9.]+)s", element.get("style") or "")
        values.append(float(match.group(1)) if match else None)
    return values


class DashboardSvgTests(unittest.TestCase):
    def setUp(self):
        self.stats = stats_for(
            {
                "main.agor": "print(1)\nprint(2)\n",
                "cmd/main.go": "package main\n" * 10,
            }
        )

    def test_output_is_well_formed_svg(self):
        svg = render_dashboard(self.stats, "light")
        root = ET.fromstring(svg.encode("utf-8"))
        self.assertEqual(root.tag, SVG + "svg")
        self.assertEqual(root.get("viewBox"), "0 0 880 %s" % root.get("height"))
        self.assertEqual(root.get("width"), "880")
        self.assertIn("max-width:100%", root.get("style"))

    def test_contains_real_language_names_and_one_decimal_percentages(self):
        svg = render_dashboard(self.stats, "light")
        self.assertIn("Agor", svg)
        self.assertIn("Go", svg)
        expected = "%.1f%%" % self.stats["languages"][0]["percentage"]
        self.assertIn(expected, svg)
        self.assertNotIn(expected + "0%", svg)
        for language in self.stats["languages"]:
            self.assertIn(language["color"], svg)

    def test_contains_totals_and_agor_summary(self):
        svg = render_dashboard(self.stats, "light")
        self.assertIn("2 files", svg)
        self.assertIn("code lines", svg)
        self.assertIn("Agor %.1f%%" % self.stats["agor"]["percentage"], svg)

    def test_benchmark_lines_are_shown_in_agor_summary(self):
        stats = stats_for(
            {
                "main.agor": "print(1)\n",
                "bench/fib_bench.agor": "print(2)\nprint(3)\n",
            }
        )
        svg = render_dashboard(stats, "light")
        self.assertIn("benchmark 2", svg)

    def test_light_svg_supports_dark_preference(self):
        svg = render_dashboard(self.stats, "light")
        self.assertIn("@media (prefers-color-scheme: dark)", svg)
        self.assertIn(".bg{fill:#ffffff}", svg)

    def test_dark_svg_uses_dark_palette_without_scheme_query(self):
        svg = render_dashboard(self.stats, "dark")
        self.assertIn("#0d1117", svg)
        self.assertNotIn("prefers-color-scheme", svg)
        ET.fromstring(svg.encode("utf-8"))

    def test_special_characters_are_escaped(self):
        stats = stats_for({"main.agor": "print(1)\n"})
        stats["languages"][0]["name"] = "A&B <script>"
        svg = render_dashboard(stats, "light")
        ET.fromstring(svg.encode("utf-8"))
        self.assertIn("A&amp;B &lt;script&gt;", svg)

    def test_empty_statistics_render_without_languages(self):
        stats = stats_for({"README.md": "# hi\n"})
        svg = render_dashboard(stats, "light")
        ET.fromstring(svg.encode("utf-8"))
        self.assertIn("0 files", svg)
        self.assertNotIn("Agor 0.0%", svg)

    def test_unknown_theme_is_rejected(self):
        with self.assertRaises(ValueError):
            render_dashboard(self.stats, "sepia")

    def test_motion_is_pure_css_without_scripts(self):
        svg = render_dashboard(self.stats, "light")
        self.assertNotIn("<script", svg)
        self.assertNotIn("javascript:", svg)
        self.assertIn("@keyframes stats-bar-in", svg)
        self.assertIn("@keyframes stats-row-in", svg)
        self.assertIn("@keyframes stats-glow", svg)
        self.assertNotIn("<animate", svg)  # CSS keyframes only, never SMIL

    def test_stacked_bar_segments_grow_in_sequence(self):
        svg = render_dashboard(self.stats, "light")
        segments = elements_with_class(svg, "seg")
        self.assertEqual(len(segments), len(self.stats["languages"]))
        values = delays(segments)
        self.assertEqual(values[0], 0.0)
        self.assertEqual(values, sorted(values))
        self.assertGreater(values[-1], values[0])
        # Every segment is a width-only transform animation inside the bar clip.
        self.assertIn(".seg{transform-box:fill-box;transform-origin:left center", svg)
        self.assertIn('clip-path="url(#bar-clip)"', svg)

    def test_agor_accent_keeps_pulsing(self):
        svg = render_dashboard(self.stats, "light")
        agor_segments = elements_with_class(svg, "seg-agor")
        self.assertEqual(len(agor_segments), 1)
        self.assertIn("stats-glow", svg)
        halos = elements_with_class(svg, "halo")
        self.assertGreaterEqual(len(halos), 2)  # legend dot + summary swatch
        for halo in halos:
            self.assertEqual(halo.get("fill"), "#7857D6")
        self.assertIn(".halo{animation:stats-soft", svg)

    def test_legend_rows_fade_in_with_staggered_rows(self):
        svg = render_dashboard(self.stats, "light")
        rows = elements_with_class(svg, "row")
        self.assertEqual(len(rows), len(self.stats["languages"]))
        values = delays(rows)
        self.assertEqual(values, sorted(values))
        self.assertGreater(values[-1], values[0])
        # Each row carries its own proportional bar that animates after it.
        self.assertEqual(len(elements_with_class(svg, "rowbar")), len(rows))
        self.assertIn("@keyframes stats-row-in", svg)

    def test_rows_and_bars_use_the_palette_tracks(self):
        svg = render_dashboard(self.stats, "light")
        tracks = elements_with_class(svg, "track")
        # One stacked-bar track only when empty; otherwise one track per row.
        self.assertEqual(len(tracks), len(self.stats["languages"]))
        self.assertIn(".track{fill:#eaeef2}", svg)

    def test_reduced_motion_is_honoured_in_both_themes(self):
        for theme in ("light", "dark"):
            svg = render_dashboard(self.stats, theme)
            self.assertIn("@media (prefers-reduced-motion: reduce)", svg)
            self.assertIn("animation:none", svg)
            for selector in (".seg", ".seg-agor", ".row", ".rowbar", ".halo"):
                self.assertIn(selector, svg.split("prefers-reduced-motion")[1])

    def test_card_has_accent_rail_dot_grid_and_ambient_glow(self):
        svg = render_dashboard(self.stats, "light")
        self.assertIn('fill="url(#accent)"', svg)
        self.assertIn("@keyframes", svg)
        self.assertIn('<linearGradient id="accent"', svg)
        self.assertIn('<pattern id="grid-dots"', svg)
        self.assertIn('<radialGradient id="ambient"', svg)
        self.assertIn('clip-path="url(#card-clip)"', svg)
        # The mark and the pills live in pure SVG, never in a raster image.
        self.assertNotIn("<image", svg)

    def test_header_carries_symbol_and_live_pill(self):
        svg = render_dashboard(self.stats, "light")
        self.assertIn('class="pulse"', svg)
        self.assertIn('class="live-dot"', svg)
        self.assertIn(">LIVE<", svg)
        self.assertIn("@keyframes stats-pulse", svg)
        # The Agor mark is drawn as a monoline A inside the gradient tile.
        self.assertIn('stroke-linecap="round"', svg)
        self.assertIn("url(#agor-grad)", svg)

    def test_kpi_chips_summarise_totals_and_composition(self):
        svg = render_dashboard(self.stats, "light")
        totals = self.stats["totals"]
        for label in ("FILES", "CODE LINES", "SIZE", "IMPL · TEST · BENCH"):
            self.assertIn(">%s<" % label, svg)
        self.assertIn(format_int(totals["files"]), svg)
        self.assertIn(format_int(totals["codeLines"]), svg)
        self.assertIn(format_bytes(totals["bytes"]), svg)
        categories = totals["byCategory"]
        for bucket in ("implementation", "test", "benchmark"):
            lines = (categories.get(bucket) or {}).get("codeLines", 0)
            if lines:
                self.assertIn(format_int(lines), svg)
        self.assertIn("impl ", svg)
        self.assertIn("test ", svg)
        self.assertIn("bench ", svg)

    def test_stacked_bar_has_gloss_and_a_shimmer_sweep(self):
        svg = render_dashboard(self.stats, "light")
        self.assertIn('fill="url(#gloss)"', svg)
        self.assertIn('class="shimmer"', svg)
        self.assertIn("@keyframes stats-shimmer", svg)
        # The sweep is clipped to the track so it never spills past the bar.
        bar = svg.split('clip-path="url(#bar-clip)"')[1].split("</g>")[0]
        self.assertIn('class="shimmer"', bar)

    def test_agor_legend_row_is_tinted(self):
        svg = render_dashboard(self.stats, "light")
        self.assertIn('class="row-agor"', svg)
        self.assertIn(".row-agor{fill:", svg)

    def test_dark_override_paints_every_themed_selector(self):
        svg = render_dashboard(self.stats, "light")
        block = svg.split("@media (prefers-color-scheme: dark)")[1]
        selectors = (
            ".bg", ".frame", ".card", ".panel", ".dot", ".title", ".sub",
            ".label", ".pct", ".total", ".note", ".track", ".kpi-label",
            ".kpi-value", ".kpi-sub", ".divider", ".pill", ".live-text",
            ".live-dot", ".pulse", ".row-agor", ".amb-1", ".amb-2", ".bar-frame",
        )
        for selector in selectors:
            self.assertTrue(
                selector + "{" in block or selector + "," in block,
                "dark override is missing %s" % selector,
            )

    def test_no_external_resources_are_requested(self):
        for theme in ("light", "dark"):
            svg = render_dashboard(self.stats, theme)
            self.assertNotIn("@import", svg)
            self.assertNotIn("url(http", svg)
            self.assertNotIn("fonts.googleapis", svg)
            self.assertNotIn("<foreignObject", svg)
        badge = render_badge(self.stats)
        self.assertNotIn("url(http", badge)
        self.assertNotIn("@import", badge)

    def test_static_artwork_still_readable_without_motion(self):
        # Entrance animations must fall back to the fully drawn artwork.
        svg = render_dashboard(self.stats, "light")
        self.assertIn("animation-fill-mode:backwards", svg)
        root = ET.fromstring(svg.encode("utf-8"))
        for element in root.iter():
            self.assertNotEqual(element.get("opacity"), "0")


class BadgeTests(unittest.TestCase):
    def test_badge_contains_agor_colour_and_measured_numbers(self):
        stats = stats_for({"main.agor": "print(1)\n"})
        svg = render_badge(stats)
        root = ET.fromstring(svg.encode("utf-8"))
        self.assertEqual(root.tag, SVG + "svg")
        self.assertIn("#7857D6", svg)
        self.assertIn("Agor 100.0%", svg)
        self.assertIn("1 lines", svg)

    def test_badge_without_agor_files(self):
        stats = stats_for({"main.go": "package main\n"})
        svg = render_badge(stats)
        ET.fromstring(svg.encode("utf-8"))
        self.assertIn("Agor 0.0%", svg)
        self.assertIn("#7857D6", svg)

    def test_badge_has_icon_sheen_and_clipped_beacon(self):
        stats = stats_for({"main.agor": "print(1)\n"})
        svg = render_badge(stats)
        ET.fromstring(svg.encode("utf-8"))
        self.assertIn("badge-icon-fill", svg)
        self.assertIn("badge-sheen", svg)
        self.assertIn('clip-path="url(#badge-label-clip)"', svg)
        self.assertIn('class="beacon"', svg)

    def test_badge_shimmers_with_pure_css(self):
        stats = stats_for({"main.agor": "print(1)\n"})
        svg = render_badge(stats)
        ET.fromstring(svg.encode("utf-8"))
        self.assertNotIn("<script", svg)
        self.assertIn("@keyframes badge-shine", svg)
        self.assertIn("badge-shine-gradient", svg)
        self.assertIn('class="shine"', svg)
        self.assertIn('class="glow"', svg)
        self.assertIn("@media (prefers-reduced-motion: reduce)", svg)
        # The sweep stays inside the Agor-coloured half of the badge.
        self.assertIn('clip-path="url(#badge-right-clip)"', svg)


