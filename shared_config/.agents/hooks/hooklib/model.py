"""Agent-neutral hook request and decision types."""

# Keeps `str | None` legal on Python 3.9, where it is not evaluated at runtime.
from __future__ import annotations

from dataclasses import dataclass
from typing import Literal

Agent = Literal["claude", "codex", "gemini"]
ToolKind = Literal["shell", "workflow", "read", "write", "other"]

# A hook core asks req.has(...) instead of testing the agent name, so a check
# that needs a capability is skipped explicitly rather than by payload shape.
CAPABILITIES: dict[Agent, frozenset[str]] = {
    "claude": frozenset({"transcript", "usage_lines", "workflow_tool"}),
    "codex": frozenset(),
    "gemini": frozenset({"workflow_tool"}),
}


@dataclass(frozen=True)
class Request:
    """One tool call or lifecycle event, normalized from an agent's payload."""

    agent: Agent
    event: str
    tool: ToolKind
    command: str
    path: str
    workflow: dict
    cwd: str
    session_id: str
    transcript_path: str | None
    raw: dict

    def has(self, capability: str) -> bool:
        """Report whether this request's agent supports the named capability."""
        return capability in CAPABILITIES.get(self.agent, frozenset())


@dataclass(frozen=True)
class Decision:
    """What a hook core decided. `none` prints nothing, `context` adds model context."""

    kind: Literal["none", "allow", "ask", "deny", "context"]
    reason: str = ""
