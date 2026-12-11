import json
import tempfile
import unittest
from pathlib import Path

from stats.config import ConfigError, load_config

CONFIG = Path(__file__).resolve().parents[1] / "languages.json"


class LoadProjectConfigTests(unittest.TestCase):
    def test_repository_config_is_valid(self):
        config = load_config(CONFIG)
        agor = next(language for language in config.languages if language.name == "Agor")
        self.assertEqual(agor.color, "#7857D6")
        self.assertEqual(agor.extensions, (".agor",))
        self.assertEqual(config.percentage_basis, "bytes")

    def test_agor_extension_maps_to_agor(self):
        config = load_config(CONFIG)
        self.assertEqual(config.language_for("examples/fib.agor").name, "Agor")
        self.assertIsNone(config.language_for("README.md"))

    def test_new_language_can_be_added_by_configuration_only(self):
        raw = json.loads(CONFIG.read_text(encoding="utf-8"))
        raw["languages"].append(
            {
                "name": "Moa",
                "color": "#FF8800",
                "extensions": [".moa"],
                "commentPrefixes": ["#"],
            }
        )
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "languages.json"
            path.write_text(json.dumps(raw), encoding="utf-8")
            config = load_config(path)
        self.assertEqual(config.language_for("src/main.moa").name, "Moa")
        self.assertEqual(config.language_for("src/main.MOA").name, "Moa")

    def test_duplicate_extension_is_rejected(self):
        raw = json.loads(CONFIG.read_text(encoding="utf-8"))
        raw["languages"].append(
            {"name": "HAN", "color": "#123456", "extensions": [".agor"]}
        )
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "languages.json"
            path.write_text(json.dumps(raw), encoding="utf-8")
            with self.assertRaises(ConfigError):
                load_config(path)

    def test_invalid_colour_is_rejected(self):
        raw = json.loads(CONFIG.read_text(encoding="utf-8"))
        raw["languages"][0]["color"] = "purple"
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "languages.json"
            path.write_text(json.dumps(raw), encoding="utf-8")
            with self.assertRaises(ConfigError):
                load_config(path)

    def test_invalid_json_is_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "languages.json"
            path.write_text("{not json", encoding="utf-8")
            with self.assertRaises(ConfigError):
                load_config(path)
