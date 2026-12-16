"""Per-agent payload parsers and output emitters, keyed by agent name."""

from . import claude, codex, gemini

ADAPTERS = {"claude": claude, "codex": codex, "gemini": gemini}
