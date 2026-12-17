"""Shared helpers for the analytics test suite."""

from __future__ import annotations

import subprocess
import tempfile
from pathlib import Path


class TempRepo:
    """A throwaway Git repository whose index drives the analyzer."""

    def __init__(self, files: dict[str, str | bytes] | None = None):
        self._temp = tempfile.TemporaryDirectory()
        self.root = Path(self._temp.name)
        subprocess.run(
            ["git", "-C", str(self.root), "init", "-q"],
            check=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
        )
        if files:
            self.write(files)
            self.add_all()

    def write(self, files: dict[str, str | bytes]) -> None:
        for relative, content in files.items():
            path = self.root / relative
            path.parent.mkdir(parents=True, exist_ok=True)
            if isinstance(content, bytes):
                path.write_bytes(content)
            else:
                path.write_text(content, encoding="utf-8", newline="")

    def add_all(self) -> None:
        subprocess.run(
            ["git", "-C", str(self.root), "add", "-A"],
            check=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
        )

    def cleanup(self) -> None:
        self._temp.cleanup()

    def __enter__(self) -> "TempRepo":
        return self

    def __exit__(self, *_exc: object) -> None:
        self.cleanup()
