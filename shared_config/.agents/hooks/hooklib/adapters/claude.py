"""Claude Code adapter: snake_case payload in, hookSpecificOutput JSON out."""

import json

from ..model import Decision, Request

TOOL_KINDS = {
    "Bash": "shell",
    "Workflow": "workflow",
    "Read": "read",
    "Write": "write",
    "Edit": "write",
    "NotebookEdit": "write",
}

# Present only in a Gemini payload. Seeing one means the hook got the wrong agent's input.
FOREIGN_KEYS = ("toolCall", "conversationId", "transcriptPath")

# Today's Claude test fixtures send no hook_event_name, and every Claude hook
# registered on a tool call is PreToolUse apart from usage-lines.py.
DEFAULT_EVENT = "PreToolUse"


def parse_snake_case(raw, agent, tool_kinds, default_event=DEFAULT_EVENT):
    """Build a Request from a Claude-shaped payload, or None when it is another shape."""
    if not isinstance(raw, dict) or any(k in raw for k in FOREIGN_KEYS):
        return None
    if not any(k in raw for k in ("tool_name", "tool_input", "hook_event_name", "session_id")):
        return None
    tool_input = raw.get("tool_input")
    if not isinstance(tool_input, dict):
        tool_input = {}
    tool = tool_kinds.get(raw.get("tool_name"), "other")
    # Read without checking the tool, as today's hooks do. Their test fixtures send no tool_name.
    command = tool_input.get("command")
    path = tool_input.get("file_path") or tool_input.get("notebook_path") or ""
    return Request(
        agent=agent,
        event=raw.get("hook_event_name") or default_event,
        tool=tool,
        command=command if isinstance(command, str) else "",
        path=path if isinstance(path, str) else "",
        workflow=tool_input if tool == "workflow" else {},
        cwd=raw.get("cwd") or "",
        session_id=raw.get("session_id") or "",
        transcript_path=raw.get("transcript_path") or None,
        raw=raw,
    )


def hook_specific_output(decision, req):
    """Return the hookSpecificOutput object, or None for a `none` decision."""
    if decision.kind == "none":
        return None
    if decision.kind == "context":
        return {"hookSpecificOutput": {"hookEventName": req.event, "additionalContext": decision.reason}}
    return {
        "hookSpecificOutput": {
            "hookEventName": req.event,
            "permissionDecision": decision.kind,
            "permissionDecisionReason": decision.reason,
        }
    }


def parse(raw: dict):
    """Parse a Claude Code hook payload."""
    return parse_snake_case(raw, "claude", TOOL_KINDS)


def emit(decision: Decision, req: Request) -> str:
    """Render a decision as the hooks under shared_config/.claude/hooks print it."""
    obj = hook_specific_output(decision, req)
    # json.dump defaults and no trailing newline, to match those hooks byte for byte.
    return "" if obj is None else json.dumps(obj)
