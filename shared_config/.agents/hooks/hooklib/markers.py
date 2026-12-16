"""Where each agent keeps the review-and-fix run marker `.active-<session_id>`."""

import os
import tempfile

CLAUDE_DIR = os.path.expanduser("~/.melvin/config/logs/review-and-fix")
# Antigravity runs each command in a sandbox that can write here.
GEMINI_EXTRA_DIR = "/tmp/agy/review-and-fix-logs"


def marker_dirs(agent):
    """Return the directories to look in for `agent`'s marker, best first."""
    if agent == "codex":
        # The first entry is where the Codex SessionStart hook sends the model.
        # The Claude directory stays readable for a marker written there.
        return [os.path.join(tempfile.gettempdir(), f"codex-review-{os.getuid()}"), CLAUDE_DIR]
    if agent == "gemini":
        return [CLAUDE_DIR, GEMINI_EXTRA_DIR]
    return [CLAUDE_DIR]


def marker_path(agent, session_id):
    """Return the existing marker for the session, else the first candidate path."""
    paths = [os.path.join(d, f".active-{session_id}") for d in marker_dirs(agent)]
    return next((p for p in paths if os.path.exists(p)), paths[0])
