#!/usr/bin/env python3
# SessionStart hook (Codex): tell the model where this session's review-and-fix
# run marker lives. Codex session ids are not in any path the model can see, and
# the marker sits under a private temp directory, so the hook names the path.
# An invalid session id or any failure prints nothing.

import os
import re
import sys

try:
    # The hook sits in shared_config/.codex/hooks and the library in shared_config/.agents/hooks.
    sys.path.insert(0, os.path.join(os.path.dirname(os.path.realpath(__file__)), "..", "..", ".agents", "hooks"))
    from hooklib.markers import marker_dirs
    from hooklib.model import Decision, Request
    from hooklib.run import main
except Exception:
    # The import is outside main(), so it has its own guard. No library, no marker note.
    sys.exit(0)

SESSION_ID = re.compile(r"[A-Za-z0-9_-]+")


def decide(req: Request) -> Decision:
    if not SESSION_ID.fullmatch(req.session_id):
        return Decision("none")
    directory = marker_dirs("codex")[0]
    # The directory is private to the user, as the cores' marker reads expect.
    os.makedirs(directory, mode=0o700, exist_ok=True)
    st = os.stat(directory)
    if os.path.islink(directory) or st.st_uid != os.getuid() or st.st_mode & 0o077:
        return Decision("none")
    marker = os.path.join(os.path.realpath(directory), f".active-{req.session_id}")
    return Decision(
        "context",
        f"review-and-fix active marker for this session: {marker}. "
        "Write a new marker only when starting review-and-fix.",
    )


if __name__ == "__main__":
    sys.exit(main(decide, sys.argv[1:]))
