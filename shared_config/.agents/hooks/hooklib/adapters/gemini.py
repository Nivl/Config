"""Gemini (Antigravity) adapter: camelCase protojson payload in, decision JSON out."""

import json

from ..model import Decision, Request

TOOL_KINDS = {"run_command": "shell", "run_workflow": "workflow"}


def parse(raw: dict):
    """Parse an Antigravity hook payload, or None when it has no toolCall object."""
    if not isinstance(raw, dict):
        return None
    tool_call = raw.get("toolCall")
    if not isinstance(tool_call, dict):
        return None
    args = tool_call.get("args")
    if not isinstance(args, dict):
        args = {}
    tool = TOOL_KINDS.get(tool_call.get("name"), "other")
    command = args.get("CommandLine")
    return Request(
        agent="gemini",
        event=raw.get("hookEventName") or "PreToolUse",
        tool=tool,
        command=command if isinstance(command, str) else "",
        path="",
        workflow=args if tool == "workflow" else {},
        cwd=raw.get("cwd") or "",
        session_id=raw.get("conversationId") or "",
        transcript_path=raw.get("transcriptPath") or None,
        raw=raw,
    )


def emit(decision: Decision, req: Request) -> str:
    """Render a decision the way the Antigravity port's _agy_hook.emit_deny writes it."""
    # The port has a deny shape and no allow, ask or context shape, so those print nothing.
    if decision.kind != "deny":
        return ""
    return json.dumps({"decision": "deny", "reason": decision.reason})
