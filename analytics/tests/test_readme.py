import unittest
from pathlib import Path

from stats.analyze import analyze
from stats.config import load_config
from stats.readme import (
    END_MARKER,
    START_MARKER,
    build_section,
    update_readme,
)
from tests.support import TempRepo

CONFIG = Path(__file__).resolve().parents[1] / "languages.json"


class ReadmeUpdateTests(unittest.TestCase):
    def setUp(self):
        config = load_config(CONFIG)
        repo = TempRepo(
            {
                "main.agor": "print(1)\n",
                "cmd/main.go": "package main\n",
                "cmd/main_test.go": "package main\n",
            }
        )
        try:
            self.stats = analyze(repo.root, config)
        finally:
            repo.cleanup()
        self.section = build_section(self.stats)

    def test_section_has_markers_and_measured_values(self):
        self.assertTrue(self.section.startswith(START_MARKER))
        self.assertTrue(self.section.rstrip().endswith(END_MARKER))
        self.assertIn("## Language Statistics", self.section)
        self.assertIn("| **Agor** | 1 | 1 |", self.section)
        self.assertIn("docs/language-stats.svg", self.section)
        self.assertIn("docs/language-stats-dark.svg", self.section)
        self.assertIn("docs/agor-badge.svg", self.section)

    def test_section_splits_implementation_and_tests(self):
        self.assertIn("| Implementation | 2 |", self.section)
        self.assertIn("| Test | 1 |", self.section)

    def test_update_preserves_surrounding_prose(self):
        original = "# Agor\n\nIntro text.\n\n## License\n\nMIT.\n"
        updated = update_readme(original, self.section)
        self.assertTrue(updated.startswith("# Agor\n\nIntro text.\n"))
        self.assertIn(START_MARKER, updated)
        self.assertIn("## License\n\nMIT.\n", updated)
        self.assertEqual(updated.count(START_MARKER), 1)

    def test_update_is_idempotent(self):
        once = update_readme("# Agor\n\nBody.\n", self.section)
        twice = update_readme(once, self.section)
        self.assertEqual(once, twice)

    def test_update_replaces_old_generated_content(self):
        stale = (
            "# Agor\n\n"
            + START_MARKER
            + "\n## Language Statistics\n\nstale\n"
            + END_MARKER
            + "\n\nTrailing prose.\n"
        )
        updated = update_readme(stale, self.section)
        self.assertNotIn("stale", updated)
        self.assertIn("Trailing prose.", updated)

    def test_mismatched_markers_are_rejected(self):
        with self.assertRaises(ValueError):
            update_readme("text\n" + START_MARKER + "\n", self.section)
