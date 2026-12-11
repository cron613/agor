import unittest
import xml.etree.ElementTree as ET
from pathlib import Path

from stats.analyze import analyze
from stats.config import load_config
from stats.render import render_badge, render_dashboard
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
        self.assertIn('.bg{fill:#ffffff}', svg)

    def test_dark_svg_uses_dark_palette_without_media_query(self):
        svg = render_dashboard(self.stats, "dark")
        self.assertIn("#0d1117", svg)
        self.assertNotIn("@media", svg)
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
