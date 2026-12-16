"""Codex adapter: the Claude payload and output shape, printed with a newline."""

import json

from ..model import Decision, Request
from .claude import hook_specific_output, parse_snake_case

# The Codex port registers its hooks on Bash and SessionStart only.
TOOL_KINDS = {"Bash": "shell"}


def parse(raw: dict):
    """Parse a Codex hook payload."""
    return parse_snake_case(raw, "codex", TOOL_KINDS)


def emit(decision: Decision, req: Request) -> str:
    """Render a decision the way the Codex port's session.py deny_tool prints it."""
    obj = hook_specific_output(decision, req)
    # deny_tool uses print(json.dumps(...)), so the line ends in a newline.
    return "" if obj is None else json.dumps(obj) + "\n"
