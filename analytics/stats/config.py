"""Language definitions for the native Agor language analytics.

The definitions deliberately live in ``analytics/languages.json`` instead of
this module so that a new language (Moa, Nuri, HAN, Agors, ...) can be added
without touching Python code: add an entry with its name, colour, extensions
and comment prefixes, and it will be measured and drawn automatically.
"""

from __future__ import annotations

import fnmatch
import json
import re
from dataclasses import dataclass
from pathlib import Path, PurePosixPath

_HEX_COLOR = re.compile(r"^#[0-9A-Fa-f]{6}$")


class ConfigError(ValueError):
    """Raised when ``languages.json`` is malformed or inconsistent."""


@dataclass(frozen=True)
class Language:
    name: str
    color: str
    extensions: tuple[str, ...]
    filenames: tuple[str, ...] = ()
    comment_prefixes: tuple[str, ...] = ()


@dataclass(frozen=True)
class CategoryRule:
    name: str
    directories: tuple[str, ...] = ()
    patterns: tuple[str, ...] = ()


@dataclass(frozen=True)
class Config:
    languages: tuple[Language, ...]
    categories: tuple[CategoryRule, ...]
    excluded_directories: frozenset[str]
    excluded_files: frozenset[str]
    excluded_patterns: tuple[str, ...]
    binary_extensions: frozenset[str]
    default_category: str = "implementation"
    percentage_basis: str = "bytes"
    code_line_policy: str = (
        "A code line is any non-blank line. Blank lines and comment-only "
        "lines are counted separately."
    )

    # -- lookup ---------------------------------------------------------

    def language_for(self, path: str) -> Language | None:
        """Return the configured language for a repository-relative path."""
        name = PurePosixPath(path).name
        suffix = PurePosixPath(path).suffix.lower()
        for language in self.languages:
            if name in language.filenames:
                return language
        for language in self.languages:
            if suffix and suffix in language.extensions:
                return language
        return None

    def is_excluded(self, path: str) -> bool:
        """True when a tracked path is a cache, build output or generated file."""
        pure = PurePosixPath(path)
        if path in self.excluded_files or pure.name in self.excluded_files:
            return True
        for part in pure.parts[:-1]:
            if part.lower() in self.excluded_directories:
                return True
        name = pure.name
        return any(
            fnmatch.fnmatch(name, pattern) or fnmatch.fnmatch(path, pattern)
            for pattern in self.excluded_patterns
        )

    def is_binary_path(self, path: str) -> bool:
        return PurePosixPath(path).suffix.lower() in self.binary_extensions

    def category_for(self, path: str) -> str:
        """Classify a source file as implementation, test or benchmark code."""
        pure = PurePosixPath(path)
        name = pure.name
        parts = {part.lower() for part in pure.parts[:-1]}
        for rule in self.categories:
            if parts.intersection(rule.directories):
                return rule.name
            if any(
                fnmatch.fnmatch(name, pattern) or fnmatch.fnmatch(path, pattern)
                for pattern in rule.patterns
            ):
                return rule.name
        return self.default_category


def load_config(path: str | Path) -> Config:
    path = Path(path)
    try:
        raw = json.loads(path.read_text(encoding="utf-8"))
    except FileNotFoundError as exc:
        raise ConfigError(f"language configuration not found: {path}") from exc
    except json.JSONDecodeError as exc:
        raise ConfigError(f"invalid JSON in {path}: {exc}") from exc
    if not isinstance(raw, dict):
        raise ConfigError("language configuration must be a JSON object")

    languages_raw = raw.get("languages")
    if not isinstance(languages_raw, list) or not languages_raw:
        raise ConfigError("'languages' must be a non-empty list")

    languages: list[Language] = []
    seen_extensions: dict[str, str] = {}
    seen_names: set[str] = set()
    for index, entry in enumerate(languages_raw):
        if not isinstance(entry, dict):
            raise ConfigError(f"languages[{index}] must be an object")
        name = entry.get("name")
        if not isinstance(name, str) or not name.strip():
            raise ConfigError(f"languages[{index}].name must be a non-empty string")
        if name in seen_names:
            raise ConfigError(f"duplicate language name: {name}")
        seen_names.add(name)
        color = entry.get("color", "#999999")
        if not isinstance(color, str) or not _HEX_COLOR.match(color):
            raise ConfigError(f"languages[{index}].color must be a #RRGGBB colour")
        raw_extensions = entry.get("extensions", [])
        if not isinstance(raw_extensions, list):
            raise ConfigError(f"languages[{index}].extensions must be a list")
        extensions: list[str] = []
        for extension in raw_extensions:
            if not isinstance(extension, str) or not extension.startswith("."):
                raise ConfigError(
                    f"languages[{index}].extensions entries must start with '.': {extension!r}"
                )
            extension = extension.lower()
            if extension in seen_extensions:
                raise ConfigError(
                    f"extension {extension} is claimed by both "
                    f"{seen_extensions[extension]} and {name}"
                )
            seen_extensions[extension] = name
            extensions.append(extension)
        filenames_raw = entry.get("filenames", [])
        if not isinstance(filenames_raw, list):
            raise ConfigError(f"languages[{index}].filenames must be a list")
        comments_raw = entry.get("commentPrefixes", [])
        if not isinstance(comments_raw, list):
            raise ConfigError(f"languages[{index}].commentPrefixes must be a list")
        languages.append(
            Language(
                name=name,
                color=color.upper(),
                extensions=tuple(extensions),
                filenames=tuple(str(f) for f in filenames_raw),
                comment_prefixes=tuple(str(c) for c in comments_raw),
            )
        )

    categories_raw = raw.get("categories", [])
    if not isinstance(categories_raw, list):
        raise ConfigError("'categories' must be a list")
    categories: list[CategoryRule] = []
    for index, entry in enumerate(categories_raw):
        if not isinstance(entry, dict) or not isinstance(entry.get("name"), str):
            raise ConfigError(f"categories[{index}] must be an object with a name")
        categories.append(
            CategoryRule(
                name=entry["name"],
                directories=tuple(str(d).lower() for d in entry.get("directories", [])),
                patterns=tuple(str(p) for p in entry.get("patterns", [])),
            )
        )

    exclude_raw = raw.get("exclude", {})
    if not isinstance(exclude_raw, dict):
        raise ConfigError("'exclude' must be an object")

    percentage_basis = raw.get("percentageBasis", "bytes")
    if percentage_basis not in {"bytes", "codeLines"}:
        raise ConfigError("percentageBasis must be 'bytes' or 'codeLines'")

    return Config(
        languages=tuple(languages),
        categories=tuple(categories),
        excluded_directories=frozenset(
            str(d).lower() for d in exclude_raw.get("directories", [])
        ),
        excluded_files=frozenset(str(f) for f in exclude_raw.get("files", [])),
        excluded_patterns=tuple(str(p) for p in exclude_raw.get("patterns", [])),
        binary_extensions=frozenset(
            str(e).lower() for e in exclude_raw.get("binaryExtensions", [])
        ),
        default_category=str(raw.get("defaultCategory", "implementation")),
        percentage_basis=percentage_basis,
        code_line_policy=str(raw.get("codeLinePolicy", Config.code_line_policy)),
    )
