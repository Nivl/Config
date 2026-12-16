#!/usr/bin/env bash
# Runs the six shared hooks under shared_config/.agents/hooks with Codex payloads (--agent codex).
#   a Codex payload with a Claude-case violation    -> Codex's deny shape (one line, trailing newline)
#   the same reason text as the Claude run          -> plus "Not checked on codex: ..." where a check is skipped
#   a Codex payload with nothing to flag            -> no output
#   a log failing only the transcript provenance    -> allowed on Codex, denied on Claude
#   session.py (SessionStart)                       -> tells the model its marker path
# Marker files for Codex live under a private temp dir, so this suite sets TMPDIR for the hooks.
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
HOOK_ROOT="${HOOK_ROOT:-$SCRIPT_DIR/shared_config/.agents/hooks}"
SESSION_HOOK="${SESSION_HOOK:-$SCRIPT_DIR/shared_config/.codex/hooks/session.py}"

. "$(cd "$(dirname "$0")" && pwd)/test_helpers.sh"

export PYTHONDONTWRITEBYTECODE=1
FIX="/tmp/claude/hooks-codex-fixture-$$"
SID="sess-codex-$$"
CLAUDE_MARKER_DIR="$HOME/.melvin/config/logs/review-and-fix"
CLAUDE_MARKER="$CLAUDE_MARKER_DIR/.active-$SID"
CODEX_TMP="$FIX/tmp"
CODEX_MARKER_DIR="$CODEX_TMP/codex-review-$(id -u)"
CODEX_MARKER="$CODEX_MARKER_DIR/.active-$SID"
rm -rf "$FIX"
mkdir -p "$FIX/repo/src" "$FIX/repo/docs" "$FIX/plain" "$CODEX_MARKER_DIR" "$CLAUDE_MARKER_DIR"
chmod 700 "$CODEX_MARKER_DIR"
trap 'rm -f "$CLAUDE_MARKER"; cd /; rm -rf "$FIX"' EXIT

REPO="$FIX/repo"
LOG="$FIX/run.md"
cd "$REPO"
git init -q .
git config user.email t@example.com
git config user.name t
printf 'export const a = 1\n' >src/a.ts
printf '# notes\n' >docs/notes.md
git add -A
git commit -qm init

EMPTY='{}'
# codex_payload <command> [cwd] [extra jq object]
codex_payload() {
  jq -nc --arg c "$1" --arg d "${2:-$REPO}" --arg s "$SID" --argjson x "${3:-$EMPTY}" \
    '{hook_event_name: "PreToolUse", session_id: $s, cwd: $d, tool_name: "Bash", tool_input: {command: $c}} + $x'
}
claude_payload() {
  jq -nc --arg c "$1" --arg d "${2:-$REPO}" --arg s "$SID" --argjson x "${3:-$EMPTY}" \
    '{hook_event_name: "PreToolUse", session_id: $s, cwd: $d, tool_name: "Bash", tool_input: {command: $c}} + $x'
}
# run <agent> <hook file> <payload> prints the hook's stdout.
run() {
  printf '%s' "$3" | TMPDIR="$CODEX_TMP" python3 "$HOOK_ROOT/$2" --agent "$1"
}
decision_of() {
  if [[ -z "$1" ]]; then echo "silent"; else jq -r '.hookSpecificOutput.permissionDecision' <<<"$1"; fi
}
reason_of() { jq -r '.hookSpecificOutput.permissionDecisionReason' <<<"$1"; }
reset() { git reset -q --hard HEAD; }

# assert_codex_shape <label> <raw stdout>: one JSON line ending in a newline, Claude's keys, PreToolUse.
assert_codex_shape() {
  local raw_file="$FIX/raw"
  printf '%s' "$2" >"$raw_file"
  assert_eq "$1 hookEventName" "PreToolUse" "$(jq -r '.hookSpecificOutput.hookEventName' <<<"$2")"
  assert_eq "$1 is one line" "1" "$(printf '%s\n' "$2" | wc -l | tr -d ' ')"
}

# ---- deny-git-init-in-repo ----
G=deny-git-init-in-repo.py
OUT="$(run codex $G "$(codex_payload 'git init' "$REPO")")"
assert_eq "git_init_deny" "deny" "$(decision_of "$OUT")"
assert_codex_shape git_init "$OUT"
assert_eq "git_init_same_reason_as_claude" "$(reason_of "$(run claude $G "$(claude_payload 'git init' "$REPO")")")" "$(reason_of "$OUT")"
printf '%s' "$(codex_payload 'git init' "$REPO")" | python3 "$HOOK_ROOT/$G" --agent codex >"$FIX/raw"
assert_eq "git_init_trailing_newline" "0a" "$(tail -c1 "$FIX/raw" | od -An -tx1 | tr -d ' ')"
assert_eq "git_init_plain_dir_silent" "" "$(run codex $G "$(codex_payload 'git init -q .' "$FIX/plain")")"
assert_eq "git_status_silent" "" "$(run codex $G "$(codex_payload 'git status' "$REPO")")"

# ---- deny-review-in-workflow ----
G=deny-review-in-workflow.py
wf_payload() {
  jq -nc --arg s "$1" --arg d "$REPO" --arg sid "$SID" \
    '{hook_event_name: "PreToolUse", session_id: $sid, cwd: $d, tool_name: "Workflow", tool_input: {script: $s}}'
}
OUT="$(run codex $G "$(wf_payload "await agent({ skill: 'in-depth-review' })")")"
assert_eq "workflow_deny" "deny" "$(decision_of "$OUT")"
assert_codex_shape workflow "$OUT"
assert_eq "workflow_same_reason_as_claude" "$(reason_of "$(run claude $G "$(wf_payload "await agent({ skill: 'in-depth-review' })")")")" "$(reason_of "$OUT")"
assert_eq "workflow_allow" "" "$(run codex $G "$(wf_payload "await agent({ skill: 'gh-style-review' })")")"

# ---- ask-prose-claims ----
G=ask-prose-claims.py
printf 'This helper is the only reader of the flag.\n' >>docs/notes.md
git add docs/notes.md
OUT="$(run codex $G "$(codex_payload 'git commit -m "docs"')")"
assert_eq "prose_deny" "deny" "$(decision_of "$OUT")"
assert_codex_shape prose "$OUT"
assert_eq "prose_same_reason_as_claude" "$(reason_of "$(run claude $G "$(claude_payload 'git commit -m "docs"')")")" "$(reason_of "$OUT")"
assert_contains "prose_reason_names_hit" "docs/notes.md:2: \`only\`" "$(reason_of "$OUT")"
reset
assert_eq "prose_allow_clean" "" "$(run codex $G "$(codex_payload 'git commit -m "add a thing"')")"
assert_eq "prose_allow_status" "" "$(run codex $G "$(codex_payload 'git status')")"

# ---- check-staged-code ----
G=check-staged-code.py
printf 'export function chargeCustomerNow() {}\nexport function refundCustomerLater() {}\n' >src/billing.ts
printf '# Billing\n\n`chargeCustomerNow` charges at once.\n' >docs/map.md
git add -A
git commit -qm billing
printf 'export function refundCustomerLater() {}\n' >src/billing.ts
git add -A
OUT="$(run codex $G "$(codex_payload 'git commit -m x')")"
assert_eq "code_deny" "deny" "$(decision_of "$OUT")"
assert_codex_shape code "$OUT"
assert_eq "code_same_reason_as_claude" "$(reason_of "$(run claude $G "$(claude_payload 'git commit -m x')")")" "$(reason_of "$OUT")"
assert_contains "code_reason_names_ref" "docs/map.md:3" "$(reason_of "$OUT")"
reset
assert_eq "code_allow_nothing_staged" "" "$(run codex $G "$(codex_payload 'git commit -m x')")"
assert_eq "code_allow_status" "" "$(run codex $G "$(codex_payload 'git status')")"

# ---- require-case-list ----
G=require-case-list.py
LOG_HEAD='# run log\nscored iter=1 by=scorer\nscored iter=2 by=scorer\nt_fix iter=1 2026-09-18T00:00:01Z\nt_fix iter=2 2026-09-18T01:00:01Z\nt0 iter=1 2026-09-18T00:00:00Z\ncases iter=1 findings=A reaches="x; y"\nt0 iter=2 2026-09-18T01:00:00Z\n'
printf "$LOG_HEAD" >"$LOG"
printf '%s' "$LOG" >"$CODEX_MARKER"
printf '%s' "$LOG" >"$CLAUDE_MARKER"
printf 'export const b = 2\n' >>src/a.ts
git add src/a.ts
OUT="$(run codex $G "$(codex_payload 'git commit -m x')")"
assert_eq "case_list_deny" "deny" "$(decision_of "$OUT")"
assert_codex_shape case_list "$OUT"
CLAUDE_REASON="$(reason_of "$(run claude $G "$(claude_payload 'git commit -m x')")")"
# The reason names the marker file, which sits in a different home per agent.
CODEX_REASON="$(reason_of "$OUT")"
assert_eq "case_list_same_reason_as_claude" "${CLAUDE_REASON//$CLAUDE_MARKER/$CODEX_MARKER} Not checked on codex: typed t_fix stamp." "$CODEX_REASON"
assert_eq "case_list_override_silent" "" "$(run codex $G "$(codex_payload 'CASE_LIST_OK=1 git commit -m x')")"
rm -f "$CLAUDE_MARKER"
assert_eq "case_list_codex_private_marker_alone_denies" "deny" "$(decision_of "$(run codex $G "$(codex_payload 'git commit -m x')")")"
assert_eq "case_list_codex_bad_session_id_silent" "" "$(run codex $G "$(codex_payload 'git commit -m x' "$REPO" '{"session_id": "a.b"}')")"
printf '%s' "$LOG" >"$CLAUDE_MARKER"
printf 'cases iter=2 findings=B reaches="the case; the null path"\n' >>"$LOG"
assert_eq "case_list_allow_with_cases" "" "$(run codex $G "$(codex_payload 'git commit -m x')")"
reset

# A t_fix stamp the model typed is caught on Claude. Codex has no transcript to check it against.
TR="$FIX/session.jsonl"
{
  printf '%s\n' '{"type":"assistant","timestamp":"2026-09-18T01:30:00Z","message":{"content":[{"type":"text","text":"t_fix iter=2 2026-09-18T01:07:13Z"}]}}'
} >"$TR"
printf "$LOG_HEAD" | sd 't_fix iter=2 2026-09-18T01:00:01Z' 't_fix iter=2 2026-09-18T01:07:13Z' >"$LOG"
printf 'cases iter=2 findings=B reaches="the case; the null path"\n' >>"$LOG"
printf 'export const c = 3\n' >>src/a.ts
git add src/a.ts
TP="$(jq -nc --arg t "$TR" '{transcript_path: $t}')"
assert_eq "case_list_typed_stamp_denied_on_claude" "deny" "$(decision_of "$(run claude $G "$(claude_payload 'git commit -m x' "$REPO" "$TP")")")"
assert_eq "case_list_typed_stamp_allowed_on_codex" "" "$(run codex $G "$(codex_payload 'git commit -m x' "$REPO" "$TP")")"
reset

# ---- require-run-log-complete ----
G=require-run-log-complete.py
RM_CODEX="rm -f $CODEX_MARKER"
RM_CLAUDE="rm -f $CLAUDE_MARKER"
complete_log() {
  cat >"$LOG" <<'EOF'
# review-and-fix run log
orchestrator agent=codex model=claude-opus-5-5
## Iteration 1
t0 iter=1 2026-09-24T00:00:00Z
usage kind=review-roles inst=1 role=2 attempt=1 tag=iter1 target=x id=aaaa model=opus-5-5 turns=5 est_usd=0.4
scored iter=1 by=scorer F1=80
stamps: iter=1 t0=a t_fix=b t1=c t2=d
severity iter=1 kept: critical=0 major=1 minor=0 suggestion=0 | dropped: critical=0 major=0 minor=0 suggestion=0 | fixed: critical=0 major=1 minor=0 suggestion=0
### Iteration 1 summary
Iter 1: roles 1-9,11.
## Review and Fix Report
### Coverage
complete
### Spend
total $1
### Severity
table
### Outcome
Clean batch.
EOF
}
complete_log
assert_eq "run_log_allow_complete" "" "$(run codex $G "$(codex_payload "$RM_CODEX")")"
assert_eq "run_log_allow_not_a_delete" "" "$(run codex $G "$(codex_payload 'git status')")"
sd '^### Iteration 1 summary$' '' "$LOG"
OUT="$(run codex $G "$(codex_payload "$RM_CODEX")")"
assert_eq "run_log_deny" "deny" "$(decision_of "$OUT")"
assert_codex_shape run_log "$OUT"
assert_contains "run_log_reason_names_summary" "iteration 1: the \`### Iteration 1 summary\` block" "$(reason_of "$OUT")"
sd 'agent=codex' 'agent=claude' "$LOG"
CLAUDE_REASON="$(reason_of "$(run claude $G "$(claude_payload "$RM_CLAUDE")")")"
sd 'agent=claude' 'agent=codex' "$LOG"
assert_eq "run_log_same_reason_as_claude" "$CLAUDE_REASON Not checked on codex: stamps against the session transcript." "$(reason_of "$OUT")"

# A log whose only fault is a stamp the model typed before any tool printed it.
complete_log
sd 'stamps: iter=1 t0=a t_fix=b t1=c t2=d' 'stamps: iter=1 t0=2026-09-26T05:41:12Z t_fix=2026-09-26T05:44:31Z' "$LOG"
printf '%s\n' '{"type":"assistant","timestamp":"2026-09-26T06:31:51Z","message":{"content":[{"type":"text","text":"2026-09-26T05:41:12Z and 2026-09-26T05:44:31Z"}]}}' >"$TR"
TP="$(jq -nc --arg t "$TR" '{transcript_path: $t}')"
sd 'agent=codex' 'agent=claude' "$LOG"
assert_eq "run_log_provenance_denied_on_claude" "deny" "$(decision_of "$(run claude $G "$(claude_payload "$RM_CLAUDE" "$REPO" "$TP")")")"
sd 'agent=claude' 'agent=codex' "$LOG"
assert_eq "run_log_provenance_allowed_on_codex" "" "$(run codex $G "$(codex_payload "$RM_CODEX" "$REPO" "$TP")")"
complete_log
sd 'agent=codex' 'agent=claude' "$LOG"
assert_contains "run_log_agent_mismatch" "says agent=claude, but this run is on codex" "$(reason_of "$(run codex $G "$(codex_payload "$RM_CODEX")")")"

# ---- session.py ----
sess() { printf '%s' "$1" | TMPDIR="$CODEX_TMP" python3 "$SESSION_HOOK" --agent codex; }
OUT="$(sess "$(jq -nc --arg s "$SID" --arg d "$REPO" '{hook_event_name: "SessionStart", session_id: $s, cwd: $d, source: "startup"}')")"
assert_eq "session_event" "SessionStart" "$(jq -r '.hookSpecificOutput.hookEventName' <<<"$OUT")"
assert_eq "session_marker_path" "review-and-fix active marker for this session: $(cd "$CODEX_MARKER_DIR" && pwd -P)/.active-$SID. Write a new marker only when starting review-and-fix." "$(jq -r '.hookSpecificOutput.additionalContext' <<<"$OUT")"
assert_eq "session_bad_id_silent" "" "$(sess "$(jq -nc --arg d "$REPO" '{hook_event_name: "SessionStart", session_id: "../x", cwd: $d}')")"
assert_eq "session_not_json_silent" "" "$(sess 'not json')"

echo "hooks_codex_test.sh: all tests passed"
