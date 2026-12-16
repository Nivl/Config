#!/usr/bin/env bash
# Exercises shared_config/.agents/hooks/require-review-ask.py on the payload of each agent.
#   two any_logic_change=false iterations, no run-level answer -> deny the next review-roles launch
#   a user-decision locus=run or ask-suppressed after them     -> allow
#   a Step 2 user-decision with a file locus                   -> still deny
#   three iterations with self-inflicted over half of kept      -> deny
#   no run marker, or a launch that is not review-roles        -> allow
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
HOOK="${HOOK_ROOT:-$SCRIPT_DIR/shared_config/.agents/hooks}/require-review-ask.py"

. "$(cd "$(dirname "$0")" && pwd)/test_helpers.sh"

export PYTHONDONTWRITEBYTECODE=1
FIX="/tmp/claude/review-ask-fixture-$$"
SID="sess-rra-$$"
CLAUDE_MARKER_DIR="$HOME/.melvin/config/logs/review-and-fix"
CLAUDE_MARKER="$CLAUDE_MARKER_DIR/.active-$SID"
CODEX_TMP="$FIX/tmp"
CODEX_MARKER_DIR="$CODEX_TMP/codex-review-$(id -u)"
rm -rf "$FIX"
mkdir -p "$CODEX_MARKER_DIR" "$CLAUDE_MARKER_DIR"
chmod 700 "$CODEX_MARKER_DIR"
LOG="$FIX/run.md"
trap 'rm -f "$CLAUDE_MARKER"; rm -rf "$FIX"' EXIT

claude_payload() { jq -nc --arg s "$SID" --arg n "${1:-review-roles}" '{session_id: $s, tool_name: "Workflow", tool_input: {name: $n, args: {tag: "iter3"}}}'; }
codex_payload() { jq -nc --arg s "$SID" --arg c "${1:-node ~/.codex/workflows/run.mjs review-roles --args /tmp/a.json --out /tmp/b.json}" '{hook_event_name: "PreToolUse", session_id: $s, tool_name: "Bash", tool_input: {command: $c}}'; }
gemini_payload() { jq -nc --arg s "$SID" --arg p "${1:-$HOME/.gemini/config/plugins/melvin/workflows/review_roles.py}" '{conversationId: $s, cwd: "/tmp", toolCall: {name: "run_workflow", args: {ScriptPath: $p}}}'; }

# decision <agent> <payload> prints deny or silent.
decision() {
  local out
  out="$(printf '%s' "$2" | TMPDIR="$CODEX_TMP" python3 "$HOOK" --agent "$1")"
  if [[ -z "$out" ]]; then echo "silent"; elif [[ "$1" == gemini ]]; then jq -r '.decision' <<<"$out"; else jq -r '.hookSpecificOutput.permissionDecision' <<<"$out"; fi
}

markers_on() {
  printf '%s' "$LOG" >"$CLAUDE_MARKER"
  printf '%s' "$LOG" >"$CODEX_MARKER_DIR/.active-$SID"
}
markers_off() { rm -f "$CLAUDE_MARKER" "$CODEX_MARKER_DIR/.active-$SID"; }

# all_agents <label> <expected> runs the default review-roles launch for each agent.
all_agents() {
  assert_eq "$1 claude" "$2" "$(decision claude "$(claude_payload)")"
  assert_eq "$1 codex" "$2" "$(decision codex "$(codex_payload)")"
  assert_eq "$1 gemini" "$2" "$(decision gemini "$(gemini_payload)")"
}

no_logic_log() {
  cat >"$LOG" <<'EOF'
## Iteration 1
t0 iter=1 x
any_logic_change=true
severity iter=1 kept: critical=0 major=2 minor=0 suggestion=0 | dropped: critical=0 major=0 minor=0 suggestion=0 | fixed: critical=0 major=2 minor=0 suggestion=0
## Iteration 2
t0 iter=2 x
any_logic_change=false
## Iteration 3
t0 iter=3 x
any_logic_change=false
EOF
}

markers_on
no_logic_log
all_agents no_logic_deny deny
REASON="$(printf '%s' "$(claude_payload)" | python3 "$HOOK" --agent claude | jq -r '.hookSpecificOutput.permissionDecisionReason')"
assert_contains no_logic_reason "user-decision iter=3 locus=run" "$REASON"

no_logic_log
printf '%s\n' 'user-decision iter=3 locus=run chose=continue' >>"$LOG"
all_agents run_decision_allow silent

no_logic_log
printf '%s\n' 'ask-suppressed iter=3 trigger=no-logic self_inflicted=0,0 spend=$10 branch_logic_commits=0' >>"$LOG"
all_agents ask_suppressed_allow silent

no_logic_log
printf '%s\n' 'user-decision iter=3 locus=loop chose=last-pass' >>"$LOG"
all_agents last_pass_allow silent

no_logic_log
printf '%s\n' 'user-decision iter=3 locus=src/a.ts:10-20 chose=keep' >>"$LOG"
all_agents file_locus_still_deny deny

cat >"$LOG" <<'EOF'
## Iteration 1
any_logic_change=false
user-decision iter=1 locus=run chose=continue
## Iteration 2
any_logic_change=false
EOF
all_agents answer_before_trigger_deny deny

cat >"$LOG" <<'EOF'
## Iteration 1
any_logic_change=true
severity iter=1 kept: critical=0 major=4 minor=0 suggestion=0 | dropped: critical=0 major=0 minor=0 suggestion=0 | fixed: critical=0 major=4 minor=0 suggestion=0
self_inflicted=3
## Iteration 2
any_logic_change=true
severity iter=2 kept: critical=0 major=2 minor=0 suggestion=0 | dropped: critical=0 major=0 minor=0 suggestion=0 | fixed: critical=0 major=2 minor=0 suggestion=0
self-inflicted iter=2 finding=A1 blamed=abc
self-inflicted iter=2 finding=A2 blamed=abc
## Iteration 3
any_logic_change=true
severity iter=3 kept: critical=0 major=3 minor=0 suggestion=0 | dropped: critical=0 major=0 minor=0 suggestion=0 | fixed: critical=0 major=3 minor=0 suggestion=0
self_inflicted=2
EOF
all_agents majority_deny deny
printf '%s\n' 'user-decision iter=3 locus=run chose=continue' >>"$LOG"
all_agents majority_answered_allow silent

cat >"$LOG" <<'EOF'
## Iteration 1
any_logic_change=true
severity iter=1 kept: critical=0 major=4 minor=0 suggestion=0 | dropped: critical=0 major=0 minor=0 suggestion=0 | fixed: critical=0 major=4 minor=0 suggestion=0
self_inflicted=2
## Iteration 2
any_logic_change=true
EOF
all_agents no_trigger_allow silent

no_logic_log
assert_eq other_workflow_claude silent "$(decision claude "$(claude_payload work-on-validate)")"
assert_eq other_command_codex silent "$(decision codex "$(codex_payload 'node ~/.codex/workflows/run.mjs work-on-validate --args a --out b')")"
assert_eq other_script_gemini silent "$(decision gemini "$(gemini_payload "$HOME/.gemini/config/plugins/melvin/workflows/work_on_validate.py")")"
assert_eq claude_script_path_deny deny "$(decision claude "$(jq -nc --arg s "$SID" '{session_id: $s, tool_name: "Workflow", tool_input: {scriptPath: "/x/workflows/review-roles.js"}}')")"

markers_off
all_agents no_marker_allow silent

echo "require_review_ask_test: ok"
