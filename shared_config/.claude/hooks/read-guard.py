#!/usr/bin/env python3
# PreToolUse hook: gate Read by sensitivity and location.
#
# Decisions, first match wins:
#   1. Sensitive file (env files, private keys, credential stores) → ASK,
#      regardless of location. A `.env` inside a repo root still prompts —
#      the sensitivity check runs before the root check on purpose.
#   2. Path under a configured root (/tmp, $WORKTREES_ROOT, $REPOS_ROOT,
#      $HOME/.melvin/config) → ALLOW.
#   3. Otherwise → silent (falls through to Claude Code's default prompt).
#
# A relative file_path is resolved against the session cwd from the hook
# input (Claude Code provides `cwd`), falling back to the hook process's own
# getcwd() only when absent. realpath is applied before the root boundary
# check so symlinks / `..` can't escape a root.
#
# Decision 0 sits in front of all of the above: shared_config/.emacs.d/elpa
# is hundreds of bulky vendored Emacs package files — reading them only
# burns context, never helps — so it is hard-DENIED regardless of location.

import os
import sys

try:
    sys.path.insert(0, os.path.join(os.path.dirname(os.path.realpath(__file__)), "..", "..", ".agents", "hooks"))
    from hooklib.model import Decision, Request
    from hooklib.run import main
except Exception:
    # The import is outside main(), so it has its own guard. No library, no check.
    sys.exit(0)

ROOT_SPECS = (
    ("WORKTREES_ROOT", None),
    ("REPOS_ROOT", None),
    ("HOME", ".melvin/config"),
)
FIXED_ROOTS = ("/tmp", "/private/tmp")

# Path components of the committed Emacs package tree. Matched as a
# contiguous segment run rather than one absolute path so a worktree
# checkout of this repo is covered too, not just ~/.melvin/config.
ELPA_SEGMENTS = ("shared_config", ".emacs.d", "elpa")

# Look like .env files but carry no real secrets — safe to read, so NOT asked.
ENV_TEMPLATE_SUFFIXES = (".example", ".sample", ".template", ".dist", ".defaults")

# Exact basenames that are always sensitive.
SENSITIVE_NAMES = {
    "id_rsa",
    "id_dsa",
    "id_ecdsa",
    "id_ed25519",
    ".netrc",
    ".pgpass",
    ".git-credentials",
    "credentials.json",
}

# Basename extensions indicating private keys / keystores.
SENSITIVE_EXTS = (".pem", ".key", ".p12", ".pfx", ".p8")


def is_elpa_path(path: str) -> bool:
    parts = [p for p in path.split(os.sep) if p]
    span = len(ELPA_SEGMENTS)
    for i in range(len(parts) - span + 1):
        if tuple(parts[i : i + span]) == ELPA_SEGMENTS:
            return True
    return False


def is_sensitive(name: str) -> bool:
    if name in SENSITIVE_NAMES:
        return True
    if name.endswith(SENSITIVE_EXTS):
        return True
    if name.endswith(".json") and "service-account" in name:
        return True
    # env files: `.env`, `*.env`, and `.env.*` — but not template variants.
    if name == ".env" or name.endswith(".env"):
        return True
    if name.startswith(".env."):
        return not name.endswith(ENV_TEMPLATE_SUFFIXES)
    return False


def allowed_roots():
    roots = [os.path.realpath(r) for r in FIXED_ROOTS]
    for var, sub in ROOT_SPECS:
        value = os.environ.get(var, "").strip()
        if not value:
            continue
        path = os.path.join(value, sub) if sub else value
        roots.append(os.path.realpath(path))
    return roots


def emit(decision: str, reason: str) -> Decision:
    return Decision(decision, reason)


def decide(req: Request) -> Decision:
    data = req.raw

    file_path = (data.get("tool_input") or {}).get("file_path") or ""
    if not file_path:
        return Decision("none")

    if not os.path.isabs(file_path):
        base = (data.get("cwd") or "").strip() or os.getcwd()
        file_path = os.path.join(base, file_path)
    target = os.path.realpath(file_path)

    # 0. The Emacs package tree is bulky vendored deps. Reading it wastes
    #    context, so hard-deny — check both the requested path and the
    #    symlink target so a link into elpa can't slip past.
    if is_elpa_path(file_path) or is_elpa_path(target):
        return emit("deny", "shared_config/.emacs.d/elpa is bulky vendored Emacs deps; reading it is blocked")

    # 1. Sensitive files ASK regardless of location. Check both the requested
    #    name and the symlink target's name so `read cfg` (cfg -> /x/.env)
    #    can't slip a secret read past the filter.
    if is_sensitive(os.path.basename(file_path)) or is_sensitive(
        os.path.basename(target)
    ):
        return emit("ask", "sensitive file (may contain secrets) — confirm before reading")

    # 2. Reads under a configured root auto-allow.
    for root in allowed_roots():
        try:
            if os.path.commonpath([target, root]) == root:
                return emit("allow", f"path is inside {root}")
        except ValueError:
            continue

    # 3. Otherwise stay silent → default prompt.
    return Decision("none")


if __name__ == "__main__":
    sys.exit(main(decide, sys.argv[1:]))
