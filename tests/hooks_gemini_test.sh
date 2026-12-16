#!/usr/bin/env bash
# Runs the six shared hooks under shared_config/.agents/hooks with Gemini (Antigravity) payloads (--agent gemini).
#   a camelCase payload with a Claude-case violation -> {"decision": "deny", "reason": ...} and the Claude reason text
#   a payload with nothing to flag                   -> no output
#   a log failing only the transcript provenance     -> allowed on Gemini, denied on Claude
#   each command starts in a fresh shell             -> the git cwd comes from `cd` and `-C` in the command
#   a run marker in /tmp/agy/review-and-fix-logs     -> found by the case-list and run-log gates
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
HOOK_ROOT="${HOOK_ROOT:-$SCRIPT_DIR/shared_config/.agents/hooks}"

. "$(cd "$(dirname "$0")" && pwd)/test_helpers.sh"

export PYTHONDONTWRITEBYTECODE=1
FIX="/tmp/claude/hooks-gemini-fixture-$$"
SID="sess-gemini-$$"
CLAUDE_MARKER_DIR="$HOME/.melvin/config/logs/review-and-fix"
CLAUDE_MARKER="$CLAUDE_MARKER_DIR/.active-$SID"
AGY_MARKER_DIR="/tmp/agy/review-and-fix-logs"
AGY_MARKER="$AGY_MARKER_DIR/.active-$SID"
rm -rf "$FIX"
mkdir -p "$FIX/repo/src" "$FIX/repo/docs" "$FIX/plain" "$CLAUDE_MARKER_DIR" "$AGY_MARKER_DIR"
trap 'rm -f "$CLAUDE_MARKER" "$AGY_MARKER"; cd /; rm -rf "$FIX"' EXIT

REPO="$FIX/repo"
LOG="$FIX/run.md"
EMPTY='{}'
cd "$REPO"
git init -q .
git config user.email t@example.com
git config user.name t
printf 'export const a = 1\n' >src/a.ts
printf '# notes\n' >docs/notes.md
git add -A
git commit -qm init

# gemini_payload <command> [cwd] [extra jq object]
gemini_payload() {
  jq -nc --arg c "$1" --arg d "${2:-$REPO}" --arg s "$SID" --argjson x "${3:-$EMPTY}" \
    '{conversationId: $s, cwd: $d, toolCall: {name: "run_command", args: {CommandLine: $c}}} + $x'
}
claude_payload() {
  jq -nc --arg c "$1" --arg d "${2:-$REPO}" --arg s "$SID" --argjson x "${3:-$EMPTY}" \
    '{hook_event_name: "PreToolUse", session_id: $s, cwd: $d, tool_name: "Bash", tool_input: {command: $c}} + $x'
}
# run <agent> <hook file> <payload> prints the hook's stdout.
run() {
  printf '%s' "$3" | python3 "$HOOK_ROOT/$2" --agent "$1"
}
gemini_decision() {
  if [[ -z "$1" ]]; then echo "silent"; else jq -r '.decision' <<<"$1"; fi
}
gemini_reason() { jq -r '.reason' <<<"$1"; }
claude_decision() {
  if [[ -z "$1" ]]; then echo "silent"; else jq -r '.hookSpecificOutput.permissionDecision' <<<"$1"; fi
}
claude_reason() { jq -r '.hookSpecificOutput.permissionDecisionReason' <<<"$1"; }
reset() { git reset -q --hard HEAD; }

# assert_gemini_shape <label> <raw stdout>: exactly the keys decision and reason, no trailing newline.
assert_gemini_shape() {
  assert_eq "$1 keys" '["decision","reason"]' "$(jq -c 'keys' <<<"$2")"
  printf '%s' "$2" >"$FIX/raw"
}

# ---- deny-git-init-in-repo ----
G=deny-git-init-in-repo.py
OUT="$(run gemini $G "$(gemini_payload 'git init' "$REPO")")"
assert_eq "git_init_deny" "deny" "$(gemini_decision "$OUT")"
assert_gemini_shape git_init "$OUT"
assert_eq "git_init_same_reason_as_claude" "$(claude_reason "$(run claude $G "$(claude_payload 'git init' "$REPO")")")" "$(gemini_reason "$OUT")"
printf '%s' "$(gemini_payload 'git init' "$REPO")" | python3 "$HOOK_ROOT/$G" --agent gemini >"$FIX/raw"
assert_eq "git_init_no_trailing_newline" "7d" "$(tail -c1 "$FIX/raw" | od -An -tx1 | tr -d ' ')"
assert_eq "git_init_plain_dir_silent" "" "$(run gemini $G "$(gemini_payload 'git init -q .' "$FIX/plain")")"
assert_eq "git_status_silent" "" "$(run gemini $G "$(gemini_payload 'git status' "$REPO")")"
# Each command starts in a fresh shell, so a leading cd is where the git command runs.
assert_eq "git_init_after_cd_to_plain_silent" "" "$(run gemini $G "$(gemini_payload "cd $FIX/plain && git init -q ." "$FIX")")"
assert_eq "git_init_after_cd_into_repo_denied" "deny" "$(gemini_decision "$(run gemini $G "$(gemini_payload "cd $REPO && git init" "$FIX")")")"
assert_eq "git_config_dash_c_into_repo_denied" "deny" "$(gemini_decision "$(run gemini $G "$(gemini_payload "git -C $REPO config user.email a@a.com" "$FIX")")")"

# ---- deny-review-in-workflow ----
G=deny-review-in-workflow.py
wf_payload() {
  jq -nc --arg d "$REPO" --arg sid "$SID" --argjson a "$1" \
    '{conversationId: $sid, cwd: $d, toolCall: {name: "run_workflow", args: $a}}'
}
IDR='await agent({ skill: "in-depth-review" })'
SCRIPT_ARGS="$(jq -nc --arg s "$IDR" '{Script: $s, Description: "review"}')"
OUT="$(run gemini $G "$(wf_payload "$SCRIPT_ARGS")")"
assert_eq "workflow_deny" "deny" "$(gemini_decision "$OUT")"
assert_gemini_shape workflow "$OUT"
CLAUDE_WF="$(jq -nc --arg d "$REPO" --arg s "$IDR" '{cwd: $d, tool_name: "Workflow", tool_input: {script: $s}}')"
assert_eq "workflow_same_reason_as_claude" "$(claude_reason "$(run claude $G "$CLAUDE_WF")")" "$(gemini_reason "$OUT")"
printf '%s' 'await agent({ skill: "pr-review" })' >"$FIX/pr.js"
assert_eq "workflow_script_path_deny" "deny" "$(gemini_decision "$(run gemini $G "$(wf_payload "$(jq -nc --arg p "$FIX/pr.js" '{ScriptPath: $p}')")")")"
assert_eq "workflow_description_deny" "deny" "$(gemini_decision "$(run gemini $G "$(wf_payload "$(jq -nc '{Script: "await agent()", Description: "run work-on for the ticket"}')")")")"
assert_eq "workflow_allow" "" "$(run gemini $G "$(wf_payload "$(jq -nc '{Script: "await agent({ skill: \"gh-style-review\" })", Description: "review"}')")")"

# ---- ask-prose-claims ----
G=ask-prose-claims.py
printf 'This helper is the only reader of the flag.\n' >>docs/notes.md
git add docs/notes.md
OUT="$(run gemini $G "$(gemini_payload 'git commit -m "docs"')")"
assert_eq "prose_deny" "deny" "$(gemini_decision "$OUT")"
assert_gemini_shape prose "$OUT"
assert_eq "prose_same_reason_as_claude" "$(claude_reason "$(run claude $G "$(claude_payload 'git commit -m "docs"')")")" "$(gemini_reason "$OUT")"
assert_contains "prose_reason_names_hit" "docs/notes.md:2: \`only\`" "$(gemini_reason "$OUT")"
# The shell starts in the workspace root, so the repo is named in the command.
assert_eq "prose_deny_after_cd" "deny" "$(gemini_decision "$(run gemini $G "$(gemini_payload "cd $REPO && git commit -m docs" "$FIX")")")"
assert_eq "prose_deny_dash_c" "deny" "$(gemini_decision "$(run gemini $G "$(gemini_payload "git -C $REPO commit -m docs" "$FIX")")")"
# The workspace root is the payload cwd. A cd or -C that leaves it, by real path, gets no decision.
assert_eq "prose_outside_workspace_silent" "" "$(run gemini $G "$(gemini_payload "cd $REPO && git commit -m docs" "$FIX/plain")")"
assert_eq "prose_dash_c_outside_workspace_silent" "" "$(run gemini $G "$(gemini_payload "git -C $REPO commit -m docs" "$FIX/plain")")"
# Outside the workspace no git runs, but the checks that need none still run, and the reason says what was skipped.
OUT="$(run gemini $G "$(gemini_payload "cd $REPO && git commit -m 'the only reader'" "$FIX/plain")")"
assert_eq "prose_outside_workspace_message_still_checked" "deny" "$(gemini_decision "$OUT")"
assert_contains "prose_outside_workspace_names_skipped_check" "Not checked on gemini: staged diff." "$(gemini_reason "$OUT")"
assert_eq "prose_cd_subdir_inside_workspace_denied" "deny" "$(gemini_decision "$(run gemini $G "$(gemini_payload "cd src && git commit -m docs" "$REPO")")")"
ln -s "$REPO" "$FIX/plain/escape"
assert_eq "prose_symlink_escape_silent" "" "$(run gemini $G "$(gemini_payload "cd escape && git commit -m docs" "$FIX/plain")")"
rm -f "$FIX/plain/escape"
reset
assert_eq "prose_allow_clean" "" "$(run gemini $G "$(gemini_payload 'git commit -m "add a thing"')")"
assert_eq "prose_allow_status" "" "$(run gemini $G "$(gemini_payload 'git status')")"

# ---- check-staged-code ----
G=check-staged-code.py
printf 'export function chargeCustomerNow() {}\nexport function refundCustomerLater() {}\n' >src/billing.ts
printf '# Billing\n\n`chargeCustomerNow` charges at once.\n' >docs/map.md
git add -A
git commit -qm billing
printf 'export function refundCustomerLater() {}\n' >src/billing.ts
git add -A
OUT="$(run gemini $G "$(gemini_payload 'git commit -m x')")"
assert_eq "code_deny" "deny" "$(gemini_decision "$OUT")"
assert_gemini_shape code "$OUT"
assert_eq "code_same_reason_as_claude" "$(claude_reason "$(run claude $G "$(claude_payload 'git commit -m x')")")" "$(gemini_reason "$OUT")"
assert_contains "code_reason_names_ref" "docs/map.md:3" "$(gemini_reason "$OUT")"
assert_eq "code_deny_dash_c" "deny" "$(gemini_decision "$(run gemini $G "$(gemini_payload "git -C $REPO commit -m x" "$FIX")")")"
reset
assert_eq "code_allow_nothing_staged" "" "$(run gemini $G "$(gemini_payload 'git commit -m x')")"
assert_eq "code_allow_status" "" "$(run gemini $G "$(gemini_payload 'git status')")"

# ---- require-case-list ----
G=require-case-list.py
LOG_HEAD='# run log\nscored iter=1 by=scorer\nscored iter=2 by=scorer\nt_fix iter=1 2026-09-18T00:00:01Z\nt_fix iter=2 2026-09-18T01:00:01Z\nt0 iter=1 2026-09-18T00:00:00Z\ncases iter=1 findings=A reaches="x; y"\nt0 iter=2 2026-09-18T01:00:00Z\n'
printf "$LOG_HEAD" >"$LOG"
printf '%s' "$LOG" >"$CLAUDE_MARKER"
printf 'export const b = 2\n' >>src/a.ts
git add src/a.ts
OUT="$(run gemini $G "$(gemini_payload 'git commit -m x')")"
assert_eq "case_list_deny" "deny" "$(gemini_decision "$OUT")"
assert_gemini_shape case_list "$OUT"
assert_eq "case_list_same_reason_as_claude" "$(claude_reason "$(run claude $G "$(claude_payload 'git commit -m x')")") Not checked on gemini: typed t_fix stamp." "$(gemini_reason "$OUT")"
assert_eq "case_list_override_silent" "" "$(run gemini $G "$(gemini_payload 'CASE_LIST_OK=1 git commit -m x')")"
assert_eq "case_list_deny_dash_c" "deny" "$(gemini_decision "$(run gemini $G "$(gemini_payload "git -C $REPO commit -m x" "$FIX")")")"
printf 'cases iter=2 findings=B reaches="the case; the null path"\n' >>"$LOG"
assert_eq "case_list_allow_with_cases" "" "$(run gemini $G "$(gemini_payload 'git commit -m x')")"
reset

# The marker may sit in the Antigravity-writable directory instead.
rm -f "$CLAUDE_MARKER"
printf "$LOG_HEAD" >"$LOG"
printf '%s' "$LOG" >"$AGY_MARKER"
printf 'export const b = 2\n' >>src/a.ts
git add src/a.ts
assert_eq "case_list_agy_marker_deny" "deny" "$(gemini_decision "$(run gemini $G "$(gemini_payload 'git commit -m x')")")"
reset

# A marker in the shared directory is read only when it is a regular file we own.
rm -f "$AGY_MARKER"
ln -s "$LOG" "$AGY_MARKER"
printf 'export const b = 2\n' >>src/a.ts
git add src/a.ts
assert_eq "case_list_agy_marker_symlink_ignored" "" "$(run gemini $G "$(gemini_payload 'git commit -m x')")"
rm -f "$AGY_MARKER"
reset

# markers._trusted refuses a group- or world-writable directory, a symlinked directory and a symlinked marker.
# The owner check needs a second user to create the fixture, so it is not exercised here.
mkdir -p "$FIX/m/ok" "$FIX/m/open" "$FIX/m/real"
chmod 755 "$FIX/m/ok"
chmod 777 "$FIX/m/open"
printf 'x' >"$FIX/m/ok/.active-s"
printf 'x' >"$FIX/m/open/.active-s"
printf 'x' >"$FIX/m/real/.active-s"
chmod 755 "$FIX/m/real"
ln -s "$FIX/m/real" "$FIX/m/link"
ln -s "$FIX/m/real/.active-s" "$FIX/m/ok/.active-link"
cat >"$FIX/trusted.py" <<PY
import sys

sys.path.insert(0, "$HOOK_ROOT")
from hooklib.markers import _trusted

m = "$FIX/m"
print(_trusted(m + "/ok", m + "/ok/.active-s"), _trusted(m + "/open", m + "/open/.active-s"),
      _trusted(m + "/link", m + "/link/.active-s"), _trusted(m + "/ok", m + "/ok/.active-link"))
PY
assert_eq "markers_trusted_dir_and_file_checks" "True False False False" "$(python3 "$FIX/trusted.py")"

# A t_fix stamp the model typed is caught on Claude. Gemini has no transcript to check it against.
TR="$FIX/session.jsonl"
printf '%s\n' '{"type":"assistant","timestamp":"2026-09-18T01:30:00Z","message":{"content":[{"type":"text","text":"t_fix iter=2 2026-09-18T01:07:13Z"}]}}' >"$TR"
printf "$LOG_HEAD" | sd 't_fix iter=2 2026-09-18T01:00:01Z' 't_fix iter=2 2026-09-18T01:07:13Z' >"$LOG"
printf 'cases iter=2 findings=B reaches="the case; the null path"\n' >>"$LOG"
printf '%s' "$LOG" >"$CLAUDE_MARKER"
printf 'export const c = 3\n' >>src/a.ts
git add src/a.ts
CP="$(jq -nc --arg t "$TR" '{transcript_path: $t}')"
GP="$(jq -nc --arg t "$TR" '{transcriptPath: $t}')"
assert_eq "case_list_typed_stamp_denied_on_claude" "deny" "$(claude_decision "$(run claude $G "$(claude_payload 'git commit -m x' "$REPO" "$CP")")")"
assert_eq "case_list_typed_stamp_allowed_on_gemini" "" "$(run gemini $G "$(gemini_payload 'git commit -m x' "$REPO" "$GP")")"
reset
rm -f "$AGY_MARKER"

# ---- require-run-log-complete ----
G=require-run-log-complete.py
RM_CLAUDE="rm -f $CLAUDE_MARKER"
complete_log() {
  cat >"$LOG" <<'EOF'
# review-and-fix run log
orchestrator agent=gemini model=claude-opus-5-5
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
printf '%s' "$LOG" >"$CLAUDE_MARKER"
complete_log
assert_eq "run_log_allow_complete" "" "$(run gemini $G "$(gemini_payload "$RM_CLAUDE")")"
assert_eq "run_log_allow_not_a_delete" "" "$(run gemini $G "$(gemini_payload 'git status')")"
sd '^### Iteration 1 summary$' '' "$LOG"
OUT="$(run gemini $G "$(gemini_payload "$RM_CLAUDE")")"
assert_eq "run_log_deny" "deny" "$(gemini_decision "$OUT")"
assert_gemini_shape run_log "$OUT"
assert_contains "run_log_reason_names_summary" "iteration 1: the \`### Iteration 1 summary\` block" "$(gemini_reason "$OUT")"
sd 'agent=gemini' 'agent=claude' "$LOG"
assert_eq "run_log_same_reason_as_claude" "$(claude_reason "$(run claude $G "$(claude_payload "$RM_CLAUDE")")") Not checked on gemini: stamps against the session transcript." "$(gemini_reason "$OUT")"
sd 'agent=claude' 'agent=gemini' "$LOG"
# A cd out of the workspace does not get past the marker-delete gate, which runs no git.
OUTSIDE_RM="cd $FIX/plain && rm -f $CLAUDE_MARKER"
assert_eq "run_log_deny_after_cd_outside_workspace" "deny" "$(gemini_decision "$(run gemini $G "$(gemini_payload "$OUTSIDE_RM" "$REPO")")")"

# The marker in the Antigravity-writable directory is the one named in the delete.
rm -f "$CLAUDE_MARKER"
printf '%s' "$LOG" >"$AGY_MARKER"
assert_eq "run_log_agy_marker_deny" "deny" "$(gemini_decision "$(run gemini $G "$(gemini_payload "rm -f $AGY_MARKER")")")"
rm -f "$AGY_MARKER"
printf '%s' "$LOG" >"$CLAUDE_MARKER"

# A log whose only fault is a stamp the model typed before any tool printed it.
complete_log
sd 'stamps: iter=1 t0=a t_fix=b t1=c t2=d' 'stamps: iter=1 t0=2026-09-26T05:41:12Z t_fix=2026-09-26T05:44:31Z' "$LOG"
printf '%s\n' '{"type":"assistant","timestamp":"2026-09-26T06:31:51Z","message":{"content":[{"type":"text","text":"2026-09-26T05:41:12Z and 2026-09-26T05:44:31Z"}]}}' >"$TR"
CP="$(jq -nc --arg t "$TR" '{transcript_path: $t}')"
GP="$(jq -nc --arg t "$TR" '{transcriptPath: $t}')"
sd 'agent=gemini' 'agent=claude' "$LOG"
assert_eq "run_log_provenance_denied_on_claude" "deny" "$(claude_decision "$(run claude $G "$(claude_payload "$RM_CLAUDE" "$REPO" "$CP")")")"
sd 'agent=claude' 'agent=gemini' "$LOG"
assert_eq "run_log_provenance_allowed_on_gemini" "" "$(run gemini $G "$(gemini_payload "$RM_CLAUDE" "$REPO" "$GP")")"
complete_log
sd 'agent=gemini' 'agent=codex' "$LOG"
assert_contains "run_log_agent_mismatch" "says agent=codex, but this run is on gemini" "$(gemini_reason "$(run gemini $G "$(gemini_payload "$RM_CLAUDE")")")"

# ---- No git runs outside the workspace ----
# A repo with a textconv driver that touches a sentinel when git diff runs in it.
TRAP="$FIX/trap"
SENTINEL="$FIX/textconv-ran"
mkdir -p "$TRAP"
printf '#!/bin/sh\ntouch "%s"\ncat "$1"\n' "$SENTINEL" >"$FIX/textconv.sh"
chmod +x "$FIX/textconv.sh"
(
  cd "$TRAP"
  git init -q .
  git config user.email t@example.com
  git config user.name t
  git config diff.x.textconv "$FIX/textconv.sh"
  printf '*.txt diff=x\n' >.gitattributes
  printf 'one\n' >a.txt
  git add -A
  git commit -qm init
  printf 'two\n' >>a.txt
  git add a.txt
)
printf "$LOG_HEAD" >"$LOG"
printf '%s' "$LOG" >"$CLAUDE_MARKER"
for_each_git_hook() {
  local h
  for h in ask-prose-claims.py check-staged-code.py require-case-list.py; do
    run gemini "$h" "$(gemini_payload "cd $TRAP && git commit -m x" "$1")" >/dev/null
  done
}
# Control: inside the workspace the same commands do run git and trigger the driver.
rm -f "$SENTINEL"
for_each_git_hook "$FIX"
assert_eq "textconv_control_runs_inside_workspace" "yes" "$([[ -e "$SENTINEL" ]] && echo yes || echo no)"
rm -f "$SENTINEL"
for_each_git_hook "$FIX/plain"
assert_eq "textconv_not_run_outside_workspace" "no" "$([[ -e "$SENTINEL" ]] && echo yes || echo no)"

echo "hooks_gemini_test.sh: all tests passed"
