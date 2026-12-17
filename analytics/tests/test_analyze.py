import json
import unittest
from pathlib import Path

from stats.analyze import AnalysisError, analyze, percentages, tracked_files
from stats.config import load_config
from tests.support import TempRepo

CONFIG = Path(__file__).resolve().parents[1] / "languages.json"


class AgorRecognitionTests(unittest.TestCase):
    def setUp(self):
        self.config = load_config(CONFIG)

    def test_agor_sources_are_measured_with_real_bytes_and_lines(self):
        source = "x = 1\n\nprint(x)\n"
        with TempRepo({"examples/demo.agor": source}) as repo:
            stats = analyze(repo.root, self.config)
        self.assertEqual(len(stats["languages"]), 1)
        agor = stats["languages"][0]
        self.assertEqual(agor["name"], "Agor")
        self.assertEqual(agor["color"], "#7857D6")
        self.assertEqual(agor["files"], 1)
        self.assertEqual(agor["bytes"], len(source.encode("utf-8")))
        self.assertEqual(agor["codeLines"], 2)
        self.assertEqual(agor["blankLines"], 1)
        self.assertEqual(stats["agor"]["files"], 1)

    def test_untracked_files_are_ignored(self):
        with TempRepo({"main.agor": "print(1)\n"}) as repo:
            (repo.root / "scratch.agor").write_text("print(2)\n", encoding="utf-8")
            stats = analyze(repo.root, self.config)
        self.assertEqual(stats["totals"]["files"], 1)
        self.assertEqual(stats["totals"]["bytes"], len(b"print(1)\n"))

    def test_only_git_tracked_paths_are_listed(self):
        with TempRepo({"a.agor": "print(1)\n", "b/go.go": "package b\n"}) as repo:
            self.assertEqual(tracked_files(repo.root), ["a.agor", "b/go.go"])

    def test_non_repository_raises_analysis_error(self):
        with TempRepo() as repo:
            (repo.root / ".git").rename(repo.root / ".git-away")
            with self.assertRaises(AnalysisError):
                analyze(repo.root, self.config)


class PercentageTests(unittest.TestCase):
    def test_shares_use_one_decimal_and_sum_to_one_hundred(self):
        shares = percentages({"A": 1, "B": 1, "C": 1})
        self.assertEqual({key: round(value, 1) for key, value in shares.items()}, shares)
        self.assertAlmostEqual(sum(shares.values()), 100.0, places=6)
        self.assertEqual(sorted(shares.values()), [33.3, 33.3, 33.4])

    def test_language_shares_are_byte_based(self):
        config = load_config(CONFIG)
        with TempRepo(
            {
                "main.agor": "a" * 100,
                "main.go": "b" * 300,
            }
        ) as repo:
            stats = analyze(repo.root, config)
        shares = {language["name"]: language["percentage"] for language in stats["languages"]}
        self.assertEqual(shares["Agor"], 25.0)
        self.assertEqual(shares["Go"], 75.0)
        self.assertAlmostEqual(sum(shares.values()), 100.0)

    def test_empty_values_return_zero(self):
        self.assertEqual(percentages({}), {})
        self.assertEqual(percentages({"A": 0}), {"A": 0.0})

    def test_zero_byte_language_does_not_divide_by_zero(self):
        config = load_config(CONFIG)
        with TempRepo({"empty.agor": ""}) as repo:
            stats = analyze(repo.root, config)
        self.assertEqual(stats["languages"][0]["percentage"], 0.0)


class ExclusionTests(unittest.TestCase):
    def test_caches_build_outputs_and_dependencies_are_excluded(self):
        config = load_config(CONFIG)
        with TempRepo(
            {
                "cmd/main.go": "package main\n",
                "node_modules/pkg/index.js": "module.exports = 1;\n",
                "dist/bundle.js": "var x = 1;\n",
                "build/out.js": "var y = 2;\n",
                ".zig-cache/o/zig.c": "int main(void){return 0;}\n",
                "vendor/lib/lib.go": "package lib\n",
                "package-lock.json": "{}\n",
                "web/package-lock.json": "{}\n",
                "web/agor.wasm": b"\0asm\x01\0\0\0",
            }
        ) as repo:
            stats = analyze(repo.root, config)
        self.assertEqual(stats["totals"]["files"], 1)
        self.assertEqual(stats["languages"][0]["name"], "Go")
        self.assertGreaterEqual(stats["skipped"]["excluded"], 5)
        self.assertGreaterEqual(stats["skipped"]["binary"], 1)

    def test_generated_front_end_artifacts_are_excluded(self):
        config = load_config(CONFIG)
        with TempRepo(
            {
                "web/src/main.ts": "export const x = 1;\n",
                "web/main.js": '"use strict";\n',
                "web/wasm_exec.js": "// runtime shim\n",
                "web/index.html": "<html></html>\n",
            }
        ) as repo:
            stats = analyze(repo.root, config)
        names = {language["name"]: language for language in stats["languages"]}
        self.assertEqual(set(names), {"TypeScript", "HTML"})
        self.assertEqual(names["TypeScript"]["files"], 1)

    def test_binary_content_without_binary_extension_is_skipped(self):
        config = load_config(CONFIG)
        with TempRepo({"blob.agor": b"print(1)\x00\x01"}) as repo:
            stats = analyze(repo.root, config)
        self.assertEqual(stats["totals"]["files"], 0)
        self.assertEqual(stats["skipped"]["binary"], 1)

    def test_unknown_extensions_are_ignored(self):
        config = load_config(CONFIG)
        with TempRepo({"notes.xyz": "hello\n", "main.agor": "print(1)\n"}) as repo:
            stats = analyze(repo.root, config)
        self.assertEqual(stats["totals"]["files"], 1)
        self.assertEqual(stats["skipped"]["unknown"], 1)


class CategoryTests(unittest.TestCase):
    def test_tests_and_benchmarks_are_separate_from_implementation(self):
        config = load_config(CONFIG)
        with TempRepo(
            {
                "internal/vm/vm.go": "package vm\n",
                "internal/vm/vm_test.go": "package vm\n",
                "tests/test_cli.py": "print('x')\n",
                "test_root.agor": "print(1)\n",
                "bench/fib_bench.agor": "print(2)\n",
                "examples/fib.agor": "print(3)\n",
            }
        ) as repo:
            stats = analyze(repo.root, config)
        by_category = stats["totals"]["byCategory"]
        self.assertEqual(by_category["implementation"]["files"], 2)
        self.assertEqual(by_category["test"]["files"], 3)
        self.assertEqual(by_category["benchmark"]["files"], 1)
        agor = stats["agor"]
        self.assertEqual(agor["implementation"]["files"], 1)
        self.assertEqual(agor["test"]["files"], 1)
        self.assertEqual(agor["benchmark"]["files"], 1)

    def test_file_named_test_is_test_code(self):
        config = load_config(CONFIG)
        with TempRepo({"test.py": "print(1)\n"}) as repo:
            stats = analyze(repo.root, config)
        self.assertEqual(stats["totals"]["byCategory"]["test"]["files"], 1)


class LineCountingTests(unittest.TestCase):
    def setUp(self):
        self.config = load_config(CONFIG)

    def test_blank_comment_and_crlf_lines(self):
        source = "a\r\n\r\n  \r\n# comment\r\nb"
        with TempRepo({"main.agor": source}) as repo:
            stats = analyze(repo.root, self.config)
        agor = stats["languages"][0]
        self.assertEqual(agor["totalLines"], 5)
        self.assertEqual(agor["blankLines"], 2)
        self.assertEqual(agor["commentLines"], 1)
        self.assertEqual(agor["codeLines"], 3)

    def test_utf8_bom_and_unicode_content(self):
        source = "\ufeff# 이름\ndef add(a, b):\n    return a + b\n"
        with TempRepo({"한글/파일.agor": source}) as repo:
            stats = analyze(repo.root, self.config)
        agor = stats["languages"][0]
        self.assertEqual(agor["files"], 1)
        self.assertEqual(agor["commentLines"], 1)
        self.assertEqual(agor["codeLines"], 3)

    def test_invalid_utf8_is_counted_not_crashed(self):
        with TempRepo({"bad.agor": b"print(1)\n\xff\xfe\n"}) as repo:
            stats = analyze(repo.root, self.config)
        self.assertEqual(stats["languages"][0]["files"], 1)
        self.assertEqual(stats["languages"][0]["codeLines"], 2)


class EdgeCaseTests(unittest.TestCase):
    def setUp(self):
        self.config = load_config(CONFIG)

    def test_empty_repository(self):
        with TempRepo() as repo:
            stats = analyze(repo.root, self.config)
        self.assertEqual(stats["totals"]["files"], 0)
        self.assertEqual(stats["languages"], [])
        self.assertEqual(stats["agor"]["percentage"], 0.0)

    def test_results_are_deterministic(self):
        with TempRepo({"a.agor": "print(1)\n", "b.go": "package b\n"}) as repo:
            first = analyze(repo.root, self.config)
            second = analyze(repo.root, self.config)
        self.assertEqual(
            json.dumps(first, sort_keys=True), json.dumps(second, sort_keys=True)
        )

    def test_unknown_extensions_are_not_reported_as_languages(self):
        with TempRepo({"data.csv": "a,b\n", "README.md": "# hi\n"}) as repo:
            stats = analyze(repo.root, self.config)
        self.assertEqual(stats["languages"], [])
        self.assertEqual(stats["skipped"]["unknown"], 2)
