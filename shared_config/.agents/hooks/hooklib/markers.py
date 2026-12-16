"""Where each agent keeps the review-and-fix run marker `.active-<session_id>`."""

import os
import re
import stat
import tempfile

CLAUDE_DIR = os.path.expanduser("~/.melvin/config/logs/review-and-fix")
# Antigravity runs each command in a sandbox that can write here.
GEMINI_EXTRA_DIR = "/tmp/agy/review-and-fix-logs"
# Same id check the Codex SessionStart hook applies before it names a path.
CODEX_SESSION_ID = re.compile(r"[A-Za-z0-9_-]+")
# A path that never exists, returned when a marker is refused.
NO_MARKER = os.path.join(os.sep, "dev", "null", "no-marker")


def marker_dirs(agent):
    """Return the directories to look in for `agent`'s marker, best first."""
    if agent == "codex":
        # This is where the Codex SessionStart hook sends the model.
        return [os.path.join(tempfile.gettempdir(), f"codex-review-{os.getuid()}")]
    if agent == "gemini":
        return [CLAUDE_DIR, GEMINI_EXTRA_DIR]
    return [CLAUDE_DIR]


def _trusted(directory, path):
    """Report whether a marker outside the Claude directory is ours and not writable by others."""
    try:
        dir_st = os.lstat(directory)
        file_st = os.lstat(path)
    except OSError:
        return False
    # 0o022 and not 0o077, since Antigravity may create /tmp/agy as 0755.
    dir_ok = stat.S_ISDIR(dir_st.st_mode) and dir_st.st_uid == os.getuid() and not dir_st.st_mode & 0o022
    return dir_ok and stat.S_ISREG(file_st.st_mode) and file_st.st_uid == os.getuid()


def marker_path(agent, session_id):
    """Return the trusted marker for the session, else a path to read that fails."""
    if agent == "codex" and not CODEX_SESSION_ID.fullmatch(session_id):
        return NO_MARKER
    dirs = marker_dirs(agent)
    first = os.path.join(dirs[0], f".active-{session_id}")
    for directory in dirs:
        path = os.path.join(directory, f".active-{session_id}")
        if directory == CLAUDE_DIR:
            if os.path.exists(path):
                return path
        elif _trusted(directory, path):
            return path
    # Nothing usable. Claude's own path stays the answer when it is the first candidate.
    if dirs[0] == CLAUDE_DIR or not os.path.lexists(first):
        return first
    return NO_MARKER
