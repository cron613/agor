import contextlib
import io
import unittest
from pathlib import Path

from tests.support import TempRepo

ANALYTICS = Path(__file__).resolve().parents[1]
CONFIG = ANALYTICS / "languages.json"

import sys

sys.path.insert(0, str(ANALYTICS))

import generate  # noqa: E402


class GeneratorTests(unittest.TestCase):
    def run_cli(self, *args: str) -> int:
        with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
            return generate.main(list(args))

    def test_generates_all_outputs_and_preserves_readme(self):
        with TempRepo({"main.agor": "print(1)\n", "cmd/main.go": "package main\n"}) as repo:
            readme = repo.root / "README.md"
            readme.write_text("# Agor\n\nHand-written intro.\n", encoding="utf-8")
            self.assertEqual(self.run_cli("--repo", str(repo.root), "--config", str(CONFIG)), 0)

            self.assertTrue((repo.root / "analytics" / "stats.json").is_file())
            self.assertTrue((repo.root / "docs" / "language-stats.svg").is_file())
            self.assertTrue((repo.root / "docs" / "language-stats-dark.svg").is_file())
            self.assertTrue((repo.root / "docs" / "agor-badge.svg").is_file())
            updated = readme.read_text(encoding="utf-8")
            self.assertIn("Hand-written intro.", updated)
            self.assertIn("<!-- LANG_STATS_START -->", updated)

            # A second run finds nothing to change.
            self.assertEqual(
                self.run_cli("--repo", str(repo.root), "--config", str(CONFIG), "--check"), 0
            )

    def test_check_fails_when_source_changes(self):
        with TempRepo({"main.agor": "print(1)\n"}) as repo:
            self.assertEqual(self.run_cli("--repo", str(repo.root), "--config", str(CONFIG)), 0)
            (repo.root / "extra.agor").write_text("print(2)\nprint(3)\n", encoding="utf-8")
            repo.add_all()
            self.assertEqual(
                self.run_cli("--repo", str(repo.root), "--config", str(CONFIG), "--check"), 1
            )

    def test_missing_config_returns_error_code(self):
        with TempRepo({"main.agor": "print(1)\n"}) as repo:
            self.assertEqual(
                self.run_cli("--repo", str(repo.root), "--config", str(repo.root / "nope.json")),
                2,
            )
