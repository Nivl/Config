#!/usr/bin/env bash
# Exercises shared_config/.agents/hooks/hooklib through a tiny logic module.
#   claude, codex and gemini payloads   -> each agent's own deny shape, byte for byte
#   a payload from the wrong agent      -> silent, exit 0
#   malformed stdin or a raising logic  -> silent, exit 0
#   Request.has                         -> per-agent capabilities
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
HOOKS_DIR="$SCRIPT_DIR/shared_config/.agents/hooks"

. "$(cd "$(dirname "$0")" && pwd)/test_helpers.sh"

mkdir -p /tmp/claude
FIX="$(mktemp -d /tmp/claude/hook_adapters.XXXXXX)"
trap 'rm -rf "$FIX"' EXIT

# Keep the test run from writing bytecode into the repo tree.
export PYTHONDONTWRITEBYTECODE=1

cat >"$FIX/echo_hook.py" <<EOF
"""Test logic module for hook_adapters_test.sh."""
import sys

sys.path.insert(0, "$HOOKS_DIR")

from hooklib.model import Decision
from hooklib.run import main


def logic(req):
    """Deny on deny-me, report capabilities on has-transcript, raise on boom."""
    if "boom" in req.command:
        raise RuntimeError("boom")
    if "has-transcript" in req.command:
        return Decision("context", str(req.has("transcript")))
    if "deny-me" in req.command:
        return Decision("deny", "X")
    return Decision("none")


if __name__ == "__main__":
    sys.exit(main(logic, sys.argv[1:]))
EOF

# run_hook <stdin> <args...> writes stdout to $FIX/out and the exit code to $FIX/rc.
run_hook() {
  local input="$1"
  shift
  local rc=0
  printf '%s' "$input" | python3 "$FIX/echo_hook.py" "$@" >"$FIX/out" || rc=$?
  echo "$rc" >"$FIX/rc"
}

# assert_out <label> <expected bytes, printf %b escapes allowed>
assert_out() {
  printf '%b' "$2" >"$FIX/expected"
  if ! cmp -s "$FIX/expected" "$FIX/out"; then
    printf '[%s] expected bytes:\n' "$1" >&2
    od -c "$FIX/expected" >&2
    printf 'actual bytes:\n' >&2
    od -c "$FIX/out" >&2
    exit 1
  fi
  assert_eq "$1 exit" "0" "$(cat "$FIX/rc")"
}

CLAUDE_BASH='{"hook_event_name": "PreToolUse", "session_id": "s1", "cwd": "/tmp", "transcript_path": "/tmp/t.jsonl", "tool_name": "Bash", "tool_input": {"command": "echo deny-me"}}'
CODEX_BASH='{"hook_event_name": "PreToolUse", "session_id": "s2", "cwd": "/tmp", "tool_name": "Bash", "tool_input": {"command": "echo deny-me"}}'
GEMINI_RUN='{"conversationId": "c1", "transcriptPath": "/tmp/g.jsonl", "cwd": "/tmp", "toolCall": {"name": "run_command", "args": {"CommandLine": "echo deny-me"}}}'

run_hook "$CLAUDE_BASH"
assert_out "claude_deny" '{"hookSpecificOutput": {"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": "X"}}'

run_hook "$CLAUDE_BASH" --agent claude
assert_out "claude_deny_explicit_agent" '{"hookSpecificOutput": {"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": "X"}}'

# Today's Claude test fixtures carry no hook_event_name, so the event defaults to PreToolUse.
run_hook '{"cwd": "/tmp", "tool_input": {"command": "deny-me"}}'
assert_out "claude_deny_no_event" '{"hookSpecificOutput": {"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": "X"}}'

run_hook '{"cwd": "/tmp", "tool_input": {"command": "deny-me"}}' --event PostToolUse
assert_out "claude_event_flag" '{"hookSpecificOutput": {"hookEventName": "PostToolUse", "permissionDecision": "deny", "permissionDecisionReason": "X"}}'

run_hook "$GEMINI_RUN" --agent gemini
assert_out "gemini_deny" '{"decision": "deny", "reason": "X"}'

run_hook "$CODEX_BASH" --agent codex
assert_out "codex_deny" '{"hookSpecificOutput": {"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": "X"}}\n'

run_hook "$GEMINI_RUN" --agent claude
assert_out "gemini_payload_as_claude" ''

run_hook "$CLAUDE_BASH" --agent gemini
assert_out "claude_payload_as_gemini" ''

run_hook 'not json'
assert_out "not_json" ''

run_hook '[1, 2]'
assert_out "json_not_object" ''

run_hook '{"tool_name": "Bash", "tool_input": {"command": "boom"}}'
assert_out "logic_raises" ''

run_hook "$CLAUDE_BASH" --agent nope
assert_out "unknown_agent" ''

run_hook '{"tool_name": "Bash", "tool_input": {"command": "echo fine"}}'
assert_out "decision_none" ''

run_hook '{"tool_name": "Bash", "transcript_path": "/tmp/t.jsonl", "tool_input": {"command": "has-transcript"}}'
assert_out "claude_has_transcript" '{"hookSpecificOutput": {"hookEventName": "PreToolUse", "additionalContext": "True"}}'

run_hook '{"tool_name": "Bash", "session_id": "s2", "tool_input": {"command": "has-transcript"}}' --agent codex
assert_out "codex_has_transcript" '{"hookSpecificOutput": {"hookEventName": "PreToolUse", "additionalContext": "False"}}\n'

echo "hook_adapters_test.sh: all tests passed"
