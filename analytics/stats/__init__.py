"""Native language statistics for the Agor repository.

Run ``python3 analytics/generate.py`` to regenerate ``analytics/stats.json``,
the SVG dashboards in ``docs/`` and the README statistics section.
"""

from .analyze import AnalysisError, analyze, percentages, tracked_files
from .config import Config, ConfigError, Language, load_config
from .readme import END_MARKER, START_MARKER, build_section, update_readme
from .render import render_badge, render_dashboard

__all__ = [
    "AnalysisError",
    "Config",
    "ConfigError",
    "END_MARKER",
    "Language",
    "START_MARKER",
    "analyze",
    "build_section",
    "load_config",
    "percentages",
    "render_badge",
    "render_dashboard",
    "tracked_files",
    "update_readme",
]
