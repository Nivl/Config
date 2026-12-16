"""Hook entrypoint: read stdin, run the logic through the chosen agent's adapter."""

import json
import sys
from dataclasses import replace

from .adapters import ADAPTERS


def _flag(argv, name):
    """Return the value of `--name VALUE` or `--name=VALUE`, or None when absent."""
    for i, arg in enumerate(argv):
        if arg == name and i + 1 < len(argv):
            return argv[i + 1]
        if arg.startswith(name + "="):
            return arg[len(name) + 1:]
    return None


def main(logic, argv) -> int:
    """Run `logic` on stdin's payload and print the decision. Returns 0 on every path.

    `--agent {claude,codex,gemini}` picks the adapter, default claude. `--event NAME`
    names the hook event when the payload carries none, for a hook such as
    usage-lines.py that is registered on PostToolUse.
    """
    # A hook that crashes or exits nonzero would block the agent's tool call, so
    # every failure here prints nothing and exits 0, as the hooks it replaces do.
    try:
        adapter = ADAPTERS.get(_flag(argv, "--agent") or "claude")
        if adapter is None:
            return 0
        req = adapter.parse(json.loads(sys.stdin.read()))
        if req is None:
            return 0
        event = _flag(argv, "--event")
        if event and not req.raw.get("hook_event_name") and not req.raw.get("hookEventName"):
            req = replace(req, event=event)
        out = adapter.emit(logic(req), req)
    except Exception:
        return 0
    if out:
        sys.stdout.write(out)
    return 0
