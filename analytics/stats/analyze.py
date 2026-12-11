"""Measure the source code that Git tracks in this repository.

Only files that ``git ls-files`` reports are read, so untracked scratch files,
build output and anything ignored by ``.gitignore`` never skew the numbers.
Files are grouped by the language definitions in ``analytics/languages.json``
and by category (implementation, test, benchmark).
"""

from __future__ import annotations

import math
import subprocess
from pathlib import Path, PurePosixPath
from typing import Any, Iterable

from .config import Config

SCHEMA_VERSION = 1
_SNIFF_BYTES = 8192


class AnalysisError(RuntimeError):
    """Raised when the repository cannot be inspected."""


def tracked_files(repo: str | Path) -> list[str]:
    """Return repository-relative paths of all files in the Git index."""
    repo = Path(repo)
    try:
        completed = subprocess.run(
            ["git", "-C", str(repo), "ls-files", "-z", "--cached"],
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )
    except FileNotFoundError as exc:  # pragma: no cover - git always present in CI
        raise AnalysisError("the git executable was not found") from exc
    if completed.returncode != 0:
        message = completed.stderr.decode("utf-8", "replace").strip()
        raise AnalysisError(f"git ls-files failed in {repo}: {message}")
    raw = completed.stdout.decode("utf-8", "surrogateescape")
    return sorted(path for path in raw.split("\0") if path)


def _is_binary(data: bytes, config: Config, path: str) -> bool:
    if config.is_binary_path(path):
        return True
    head = data[:_SNIFF_BYTES]
    return b"\0" in head


def _line_counts(data: bytes, comment_prefixes: Iterable[str]) -> dict[str, int]:
    text = data.decode("utf-8", "replace")
    if text.startswith("\ufeff"):
        text = text[1:]
    lines = text.splitlines()
    prefixes = tuple(comment_prefixes)
    blank = comment = 0
    for line in lines:
        stripped = line.strip()
        if not stripped:
            blank += 1
        elif prefixes and stripped.startswith(prefixes):
            comment += 1
    total = len(lines)
    return {
        "totalLines": total,
        "blankLines": blank,
        "commentLines": comment,
        "codeLines": total - blank,
    }


def _empty_bucket() -> dict[str, int]:
    return {"files": 0, "bytes": 0, "codeLines": 0, "totalLines": 0, "blankLines": 0, "commentLines": 0}


def _add(bucket: dict[str, int], values: dict[str, int]) -> None:
    for key, value in values.items():
        bucket[key] = bucket.get(key, 0) + value


def percentages(values: dict[str, int], decimals: int = 1) -> dict[str, float]:
    """Percentage shares that always sum to exactly 100.0 (largest remainder)."""
    total = sum(values.values())
    if total <= 0:
        return {key: 0.0 for key in values}
    scale = 10**decimals
    exact = {key: value * 100 * scale / total for key, value in values.items()}
    units = {key: int(math.floor(value)) for key, value in exact.items()}
    remaining = 100 * scale - sum(units.values())
    ranked = sorted(
        values,
        key=lambda key: (-(exact[key] - units[key]), key),
    )
    for key in ranked[:remaining]:
        units[key] += 1
    return {key: units[key] / scale for key in values}


def analyze(repo: str | Path, config: Config) -> dict[str, Any]:
    """Return a deterministic statistics document for ``repo``."""
    repo = Path(repo)
    paths = tracked_files(repo)

    languages: dict[str, dict[str, Any]] = {}
    for language in config.languages:
        languages[language.name] = {
            "name": language.name,
            "color": language.color,
            "extensions": list(language.extensions),
            **{key: 0 for key in _empty_bucket()},
            "categories": {},
        }

    totals = _empty_bucket()
    totals_by_category: dict[str, dict[str, int]] = {}
    skipped = {"excluded": 0, "binary": 0, "unknown": 0, "unreadable": 0}

    for relative in paths:
        if config.is_excluded(relative):
            skipped["excluded"] += 1
            continue

        language = config.language_for(relative)
        if language is None:
            if config.is_binary_path(relative):
                skipped["binary"] += 1
            else:
                skipped["unknown"] += 1
            continue

        absolute = repo / PurePosixPath(relative)
        try:
            data = absolute.read_bytes()
        except OSError:
            skipped["unreadable"] += 1
            continue

        if _is_binary(data, config, relative):
            skipped["binary"] += 1
            continue

        category = config.category_for(relative)
        measured = {"files": 1, "bytes": len(data)}
        measured.update(_line_counts(data, language.comment_prefixes))

        entry = languages[language.name]
        _add(entry, measured)
        bucket = entry["categories"].setdefault(category, _empty_bucket())
        _add(bucket, measured)
        _add(totals, measured)
        _add(totals_by_category.setdefault(category, _empty_bucket()), measured)

    basis = config.percentage_basis
    basis_values = {
        name: entry[basis] for name, entry in languages.items() if entry["files"]
    }
    shares = percentages(basis_values)

    language_list = []
    for name, entry in languages.items():
        if not entry["files"]:
            continue
        language_list.append({**entry, "percentage": shares[name]})
    language_list.sort(key=lambda item: (-item[basis], item["name"]))

    summary = {
        "files": totals["files"],
        "bytes": totals["bytes"],
        "codeLines": totals["codeLines"],
        "totalLines": totals["totalLines"],
        "blankLines": totals["blankLines"],
        "commentLines": totals["commentLines"],
        "languages": len(language_list),
        "byCategory": {
            name: bucket for name, bucket in sorted(totals_by_category.items())
        },
    }

    agor = next((item for item in language_list if item["name"] == "Agor"), None)

    return {
        "schemaVersion": SCHEMA_VERSION,
        "percentageBasis": basis,
        "codeLinePolicy": config.code_line_policy,
        "totals": summary,
        "languages": language_list,
        "agor": (
            {
                "files": agor["files"],
                "bytes": agor["bytes"],
                "codeLines": agor["codeLines"],
                "percentage": agor["percentage"],
                "implementation": agor["categories"].get(
                    "implementation", _empty_bucket()
                ),
                "test": agor["categories"].get("test", _empty_bucket()),
                "benchmark": agor["categories"].get("benchmark", _empty_bucket()),
            }
            if agor
            else {
                "files": 0,
                "bytes": 0,
                "codeLines": 0,
                "percentage": 0.0,
                "implementation": _empty_bucket(),
                "test": _empty_bucket(),
                "benchmark": _empty_bucket(),
            }
        ),
        "skipped": skipped,
    }
