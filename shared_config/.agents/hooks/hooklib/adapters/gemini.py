"""Gemini (Antigravity) adapter: camelCase protojson payload in, decision JSON out."""

import json
import os
import shlex

from ..model import Decision, Request

TOOL_KINDS = {"run_command": "shell", "run_workflow": "workflow"}

GIT_NAMES = {"git", "/usr/bin/git", "/opt/homebrew/bin/git", "/usr/local/bin/git", "/opt/local/bin/git"}
# Git options that take a separate value, so the value is not read as the subcommand.
GIT_VALUE_OPTS = {"-c", "--git-dir", "--work-tree", "--namespace", "--super-prefix"}
SEPARATORS = {";", "&&", "||", "|"}


def _segments(line: str):
    """Split one command line into token lists at ; && || and |, or [] on a lex error."""
    try:
        lex = shlex.shlex(line, posix=True, punctuation_chars=True)
        lex.whitespace_split = True
        tokens = list(lex)
    except ValueError:
        return []
    segments, seg = [], []
    for token in tokens:
        if token in SEPARATORS:
            if seg:
                segments.append(seg)
                seg = []
        else:
            seg.append(token)
    if seg:
        segments.append(seg)
    return segments


def _git_cwd(seg, start: int, cur: str) -> str:
    """Return the directory a git command runs in once its `-C <dir>` options apply."""
    git_cwd = cur
    i = start
    while i < len(seg):
        arg = seg[i]
        if arg == "-C" and i + 1 < len(seg):
            git_cwd = os.path.normpath(os.path.join(git_cwd, os.path.expanduser(seg[i + 1])))
            i += 2
        elif arg.startswith("-C") and len(arg) > 2:
            git_cwd = os.path.normpath(os.path.join(git_cwd, os.path.expanduser(arg[2:])))
            i += 1
        elif arg in GIT_VALUE_OPTS:
            i += 2
        elif arg.startswith("-"):
            i += 1
        else:
            break
    return git_cwd


def effective_cwd(command: str, base_cwd: str) -> str:
    """Resolve where the first git command in `command` runs.

    Antigravity starts a fresh shell for every command, so a leading `cd` is not
    carried over from an earlier call and the payload cwd alone is not enough.
    Follows `cd <dir>` and `git -C <dir>`. With no git command it returns the
    directory the last `cd` left behind.
    """
    cur = base_cwd or os.getcwd()
    for line in command.splitlines():
        for seg in _segments(line):
            idx = 0
            while idx < len(seg) and "=" in seg[idx] and not seg[idx].startswith("-") and seg[idx] not in GIT_NAMES:
                idx += 1
            if idx >= len(seg):
                continue
            head = seg[idx]
            if head == "cd" and idx + 1 < len(seg):
                target = os.path.expanduser(seg[idx + 1])
                if target != "-":
                    cur = os.path.normpath(os.path.join(cur, target))
            elif head in GIT_NAMES:
                return _git_cwd(seg, idx + 1, cur)
    return cur


def _workflow_args(args: dict) -> dict:
    """Give a run_workflow call the script, scriptPath and name keys the hook cores read."""
    out = dict(args)
    script = args.get("Script") if isinstance(args.get("Script"), str) else args.get("script")
    description = args.get("Description")
    if isinstance(script, str) or isinstance(description, str):
        # The description is prose a caller wrote, scanned like the script text.
        out["script"] = "\n".join(s for s in (script, description) if isinstance(s, str))
    if "scriptPath" not in out and isinstance(args.get("ScriptPath"), str):
        out["scriptPath"] = args["ScriptPath"]
    return out


def _inside(path: str, root: str) -> bool:
    """Report whether `path` is `root` or below it, comparing real paths so a symlink cannot escape."""
    real, real_root = os.path.realpath(path), os.path.realpath(root)
    return real == real_root or real.startswith(real_root.rstrip(os.sep) + os.sep)


def parse(raw: dict):
    """Parse an Antigravity hook payload, or None without a toolCall. Marks git_cwd as revoked when the command moves outside the workspace."""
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
    command = command if isinstance(command, str) else ""
    cwd = raw.get("cwd") or ""
    revoked = frozenset()
    if tool == "shell" and command:
        resolved = effective_cwd(command, cwd)
        # The command text picks where hook git would run, and it is not approved yet.
        # Outside the workspace root, by real path, the cores must run no git there.
        if not _inside(resolved, cwd or os.getcwd()):
            revoked = frozenset({"git_cwd"})
        cwd = resolved
    return Request(
        agent="gemini",
        event=raw.get("hookEventName") or "PreToolUse",
        tool=tool,
        command=command,
        path="",
        workflow=_workflow_args(args) if tool == "workflow" else {},
        cwd=cwd,
        session_id=raw.get("conversationId") or "",
        transcript_path=raw.get("transcriptPath") or None,
        raw=raw,
        revoked=revoked,
    )


def emit(decision: Decision, req: Request) -> str:
    """Render a decision the way the Antigravity port's _agy_hook.emit_deny writes it."""
    # The port has a deny shape and no allow, ask or context shape, so those print nothing.
    if decision.kind != "deny":
        return ""
    return json.dumps({"decision": "deny", "reason": decision.reason})
