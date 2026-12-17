#!/usr/bin/env bash
# Exercises shared_config/.agents/hooks/require-run-log-complete.py.
#   deleting this session's marker with a complete log     -> silent
#   the same with a summary, scoring or report missing     -> deny naming the gap
#   an iteration that found nothing needs no scoring       -> silent
#   a row 0 abort log                                      -> silent
#   RUN_LOG_OK=1, another session's marker, not a delete   -> silent
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
HOOK="${HOOK_ROOT:-$SCRIPT_DIR/shared_config/.agents/hooks}/require-run-log-complete.py"

. "$(cd "$(dirname "$0")" && pwd)/test_helpers.sh"

FIX="/tmp/claude/run-log-complete-fixture-$$"
SESSION="sess-rlc-$$"
MARKER_DIR="$HOME/.melvin/config/logs/review-and-fix"
MARKER="$MARKER_DIR/.active-$SESSION"
mkdir -p "$FIX" "$MARKER_DIR"
LOG="$FIX/run.md"
printf '%s' "$LOG" >"$MARKER"
trap 'rm -f "$MARKER"; rm -rf "$FIX"' EXIT

RM="rm -f ~/.melvin/config/logs/review-and-fix/.active-$SESSION ~/.melvin/config/logs/review-and-fix/.active-$SESSION.seen"

decision() {
  local out
  out="$(jq -nc --arg c "$1" --arg s "${2:-$SESSION}" '{session_id: $s, tool_input: {command: $c}}' | python3 "$HOOK")"
  if [[ -z "$out" ]]; then echo "silent"; else jq -r '.hookSpecificOutput.permissionDecision' <<<"$out"; fi
}
reason() {
  jq -nc --arg c "$1" --arg s "$SESSION" '{session_id: $s, tool_input: {command: $c}}' | python3 "$HOOK" | jq -r '.hookSpecificOutput.permissionDecisionReason'
}

complete_log() {
  cat >"$LOG" <<'EOF'
# review-and-fix run log
orchestrator agent=claude model=claude-opus-5-5
## Iteration 1
t0 iter=1 2026-09-24T00:00:00Z
usage kind=review-roles inst=1 role=2 attempt=1 tag=iter1 target=x id=aaaa model=opus-5-5 turns=5 est_usd=0.4
scored iter=1 by=scorer F1=80
stamps: iter=1 t0=a t_fix=b t1=c t2=d
severity iter=1 kept: critical=0 major=1 minor=0 suggestion=0 | dropped: critical=0 major=0 minor=0 suggestion=0 | fixed: critical=0 major=1 minor=0 suggestion=0
### Iteration 1 summary
Iter 1: roles 1-9,11.
## Iteration 2
t0 iter=2 2026-09-24T00:10:00Z
usage kind=review-roles inst=1 role=9 attempt=1 tag=iter2 target=x id=bbbb model=opus-5-5 turns=5 est_usd=0.4
stamps: iter=2 t0=a t_fix=b t1=c t2=d
severity iter=2 kept: critical=0 major=0 minor=0 suggestion=0 | dropped: critical=0 major=0 minor=0 suggestion=0 | fixed: critical=0 major=0 minor=0 suggestion=0
### Iteration 2 summary
Iter 2: role 9, clean.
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
assert_eq "silent_not_a_delete" "silent" "$(decision 'git status')"
assert_eq "silent_other_session" "silent" "$(decision "$RM" "someone-else")"
assert_eq "silent_complete_log" "silent" "$(decision "$RM")"

sd '^### Iteration 2 summary$' '' "$LOG"
assert_eq "deny_missing_summary" "deny" "$(decision "$RM")"
assert_contains "reason_names_summary" "iteration 2: the \`### Iteration 2 summary\` block" "$(reason "$RM")"

# ---- An agent with no transcript skips the stamp check against it and says so ----
# The pre-hooklib copy takes no --agent flag.
if grep -q hooklib "$HOOK"; then
  # Codex keeps its marker in a private temp directory of its own.
  CODEX_TMP="$FIX/codex-tmp"
  CODEX_MARKERS="$CODEX_TMP/codex-review-$(id -u)"
  mkdir -p "$CODEX_MARKERS"
  chmod 700 "$CODEX_MARKERS"
  printf '%s' "$LOG" >"$CODEX_MARKERS/.active-$SESSION"
  CODEX_REASON="$(jq -nc --arg c "$RM" --arg s "$SESSION" '{session_id: $s, tool_input: {command: $c}}' | TMPDIR="$CODEX_TMP" python3 "$HOOK" --agent codex | jq -r '.hookSpecificOutput.permissionDecisionReason')"
  assert_contains "codex_reason_names_skipped_check" "Not checked on codex: stamps against the session transcript." "$CODEX_REASON"
  assert_eq "claude_reason_has_no_skip_note" "no" "$([[ "$(reason "$RM")" == *"Not checked on"* ]] && echo yes || echo no)"
fi
assert_eq "silent_override" "silent" "$(decision "RUN_LOG_OK=1 $RM")"

complete_log
sd '^scored iter=1 .*$' '' "$LOG"
assert_contains "reason_names_scoring" "iteration 1: a scoring record" "$(reason "$RM")"
assert_eq "zero_finding_iter_needs_no_scoring" "0" "$(reason "$RM" | grep -c 'iteration 2' || true)"

complete_log
sd '^scored iter=1 by=scorer' 'scored iter=1 by=agreement' "$LOG"
assert_contains "reason_agreement_is_not_a_score" "iteration 1: a scoring record" "$(reason "$RM")"

complete_log
sd '^### Spend$' '' "$LOG"
assert_contains "reason_names_section" "\`### Spend\`" "$(reason "$RM")"

complete_log
sd '^usage kind=review-roles .*tag=iter1 .*$' '' "$LOG"
assert_contains "reason_names_usage" "iteration 1: \`usage kind=review-roles ... tag=iter1\` lines" "$(reason "$RM")"

complete_log
sd '^usage kind=review-roles .*tag=iter2 .*$' 'roles iter=2 none' "$LOG"
assert_eq "silent_no_roles_marker" "silent" "$(decision "$RM")"

complete_log
sd '^### Iteration 2 summary$' '' "$LOG"
M=~/.melvin/config/logs/review-and-fix
assert_eq "silent_unrelated_rm_in_chain" "silent" "$(decision "rm -f /tmp/claude/x.txt && cat $M/.active-$SESSION")"
assert_eq "silent_marker_write" "silent" "$(decision "printf '%s' /tmp/log > $M/.active-$SESSION")"
assert_eq "deny_find_delete" "deny" "$(decision "find $M -name .active-$SESSION -delete")"
assert_eq "deny_glob_delete" "deny" "$(decision "rm -f $M/.active-*")"
assert_eq "deny_dir_delete" "deny" "$(decision "rm -rf $M/")"
assert_eq "deny_quoted_path" "deny" "$(decision "rm -f \"$M/.active-$SESSION\"")"

complete_log
sd 'severity iter=1 kept: critical=0 major=1' 'severity iter=1 kept: critical=0 major=0' "$LOG"
sd '^scored iter=1 .*$' '' "$LOG"
assert_eq "silent_fixed_only_needs_no_scoring" "0" "$(reason "$RM" | grep -c 'scoring record' || true)"

complete_log
sd 'kept: critical=0 major=1 minor=0' 'kept: critical=0 major=1 minor=2' "$LOG"
assert_contains "reason_kept_not_fixed" "iteration 1: 2 kept finding(s) neither fixed nor on a" "$(reason "$RM")"
printf 'not-fixed iter=1 finding=A reason="out of scope"\nnot-fixed iter=1 finding=B reason="user chose to leave it"\n' >>"$LOG"
assert_contains "reason_not_fixed_after_report" "(2 such line(s) sit after the Final Report" "$(reason "$RM")"
complete_log
sd 'kept: critical=0 major=1 minor=0' 'kept: critical=0 major=1 minor=2' "$LOG"
sd '(?m)^## Review and Fix Report' 'not-fixed iter=1 finding=A reason="out of scope"
not-fixed iter=1 finding=B reason="user chose to leave it"

## Review and Fix Report' "$LOG"
assert_eq "silent_kept_with_not_fixed" "silent" "$(decision "$RM")"

complete_log
sd '^orchestrator .*$' '' "$LOG"
assert_contains "reason_names_orchestrator_line" "orchestrator agent=<claude|codex|gemini> model=<id>" "$(reason "$RM")"

complete_log
sd '^orchestrator agent=claude ' 'orchestrator ' "$LOG"
assert_contains "reason_names_missing_agent" "orchestrator agent=<claude|codex|gemini> model=<id>" "$(reason "$RM")"

complete_log
sd 'orchestrator agent=claude' 'orchestrator agent=gemini' "$LOG"
assert_contains "reason_names_agent_mismatch" "says agent=gemini, but this run is on claude" "$(reason "$RM")"

# ---- Stamps: on the minute everywhere, or after the session's last turn ----
TR="$FIX/session.jsonl"
printf '%s\n' '{"type":"assistant","timestamp":"2026-09-26T06:31:51.276Z","message":{}}' >"$TR"
treason() {
  jq -nc --arg c "$1" --arg s "$SESSION" --arg t "$TR" '{session_id: $s, transcript_path: $t, tool_input: {command: $c}}' | python3 "$HOOK" | jq -r '.hookSpecificOutput.permissionDecisionReason'
}
complete_log
sd 'stamps: iter=1 t0=a t_fix=b t1=c t2=d' 'stamps: iter=1 t0=2026-09-26T05:41:00Z t_fix=2026-09-26T05:44:00Z t1=2026-09-26T05:43:00Z t2=2026-09-26T06:05:00Z' "$LOG"
assert_contains "reason_stamps_on_the_minute" "every \`stamps:\` time is on the minute" "$(treason "$RM")"
complete_log
sd 'stamps: iter=1 t0=a t_fix=b t1=c t2=d' 'stamps: iter=1 t0=2026-09-26T05:41:12Z t_fix=2026-09-26T05:44:31Z t1=2026-09-26T05:43:07Z t2=2026-09-26T08:10:44Z' "$LOG"
assert_contains "reason_stamp_after_last_turn" "2026-09-26T08:10:44Z" "$(treason "$RM")"
complete_log
sd 'stamps: iter=1 t0=a t_fix=b t1=c t2=d' 'stamps: iter=1 t0=2026-09-26T05:41:12Z t_fix=2026-09-26T05:44:31Z t1=2026-09-26T05:43:07Z t2=2026-09-26T06:05:44Z' "$LOG"
assert_eq "silent_real_stamps" "" "$(treason "$RM" | sd '^null$' '')"
# ---- Stamps checked against the times the session's own date calls printed ----
{
  printf '%s\n' '{"type":"assistant","timestamp":"2026-09-26T05:41:10Z","message":{"content":[{"type":"tool_use","id":"d1","name":"Bash","input":{"command":"date -u +%FT%TZ"}}]}}'
  printf '%s\n' '{"type":"user","timestamp":"2026-09-26T05:41:12Z","message":{"content":[{"type":"tool_result","tool_use_id":"d1","content":"2026-09-26T05:41:12Z"}]}}'
  printf '%s\n' '{"type":"assistant","timestamp":"2026-09-26T05:44:30Z","message":{"content":[{"type":"tool_use","id":"d2","name":"Bash","input":{"command":"date -u +%FT%TZ"}}]}}'
  printf '%s\n' '{"type":"user","timestamp":"2026-09-26T05:44:31Z","message":{"content":[{"type":"tool_result","tool_use_id":"d2","content":[{"type":"text","text":"2026-09-26T05:44:31Z"}]}]}}'
  printf '%s\n' '{"type":"assistant","timestamp":"2026-09-26T06:31:51Z","message":{"content":[{"type":"tool_use","id":"e1","name":"Bash","input":{"command":"echo 2026-09-26T05:50:00Z"}}]}}'
  printf '%s\n' '{"type":"user","timestamp":"2026-09-26T06:31:51Z","message":{"content":[{"type":"tool_result","tool_use_id":"e1","content":"2026-09-26T05:50:00Z"}]}}'
} >"$TR"
complete_log
sd 'stamps: iter=1 t0=a t_fix=b t1=c t2=d' 'stamps: iter=1 t0=2026-09-26T05:41:12Z t_fix=2026-09-26T05:44:31Z' "$LOG"
assert_eq "silent_stamps_match_date_output" "" "$(treason "$RM" | sd '^null$' '')"
complete_log
sd 'stamps: iter=1 t0=a t_fix=b t1=c t2=d' 'stamps: iter=1 t0=2026-09-26T05:41:12Z t_fix=2026-09-26T05:50:00Z' "$LOG"
assert_contains "reason_stamp_not_from_date" "wrote before any tool printed them: 2026-09-26T05:50:00Z" "$(treason "$RM")"
printf '%s\n' '{"type":"assistant","timestamp":"2026-09-26T06:31:51.276Z","message":{}}' >"$TR"

complete_log
sd 'stamps: iter=1 t0=a t_fix=b t1=c t2=d' 'stamps: iter=1 t0=a t_fix=2026-09-26T05:44:00Z(est) t1=c t2=d' "$LOG"
assert_contains "reason_stamp_marked_est" "marked as estimates" "$(reason "$RM")"

# ---- Per-iteration records written after the Final Report do not count ----
complete_log
sd '^### Iteration 2 summary$' '' "$LOG"
sd '^stamps: iter=2 .*$' '' "$LOG"
printf 'stamps: iter=2 t0=a t_fix=b t1=c t2=d\n### Iteration 2 summary\nlate\n' >>"$LOG"
assert_contains "reason_stamps_after_report" "\`stamps: iter=2\` sits after the Final Report" "$(reason "$RM")"
assert_contains "reason_summary_after_report" "\`### Iteration 2 summary\` block sits after the Final Report" "$(reason "$RM")"

# A resumed run's earlier report does not hide the iterations after it.
complete_log
sd '^## Iteration 2$' "## Review and Fix Report
### Outcome
stopped, resumed below
## Iteration 2" "$LOG"
assert_eq "silent_two_reports" "silent" "$(decision "$RM")"

# ---- A stamp left as a word instead of a time ----
complete_log
sd 't1=c t2=d' 't1=unstamped t2=d' "$LOG"
assert_contains "reason_names_unstamped" "stamps left without a clock time: t1=unstamped" "$(reason "$RM")"
complete_log
sd '^t0 iter=2 .*$' 't0 iter=2 not-stamped range=2' "$LOG"
assert_contains "reason_names_not_stamped_t0" "stamps left without a clock time: not-stamped" "$(reason "$RM")"
complete_log
printf 'arrival iter=1 instance=1 at=unstamped\n' >>"$LOG"
assert_eq "deny_unstamped_arrival" "deny" "$(decision "$RM")"
complete_log
sd 't_fix=b' 't_fix=2026-11-13T01:50:26Z(late)' "$LOG"
assert_contains "reason_names_late" "(late)" "$(reason "$RM")"
# A `cases` line may name an unstamped row in the code under review.
complete_log
sd '^scored iter=1 ' 'cases iter=1 findings=F1 reaches="the unstamped row"\nscored iter=1 ' "$LOG"
assert_eq "silent_unstamped_in_cases" "silent" "$(decision "$RM")"

# The scorer agent's own name is a scorer.
complete_log
sd '^scored iter=1 by=scorer' 'scored iter=1 by=review-scorer' "$LOG"
assert_eq "silent_by_review_scorer" "silent" "$(decision "$RM")"

# ---- A resumed run's tag prefix still counts ----
complete_log
sd 'tag=iter1 ' 'tag=r2iter1 ' "$LOG"
assert_eq "silent_prefixed_tag" "silent" "$(decision "$RM")"
complete_log
sd 'tag=iter1 ' 'tag=iter11 ' "$LOG"
assert_contains "reason_iter11_is_not_iter1" "iteration 1: \`usage kind=review-roles" "$(reason "$RM")"

printf '# review-and-fix run log\nREVIEW_UNAVAILABLE_NO_FANOUT: no Agent tool\n' >"$LOG"
assert_eq "silent_row0_abort" "silent" "$(decision "$RM")"

printf '# review-and-fix run log\nuser-decision iter=0 locus=session chose=restart-fresh\n' >"$LOG"
assert_eq "silent_user_stop_before_iter1" "silent" "$(decision "$RM")"

printf '# review-and-fix run log\nuser-decision iter=0 locus=session chose=restart-fresh\nt0 iter=1 2026-10-26T03:55:00Z\n' >"$LOG"
assert_eq "deny_user_stop_after_iter1_started" "deny" "$(decision "$RM")"

printf '# review-and-fix run log\nuser-decision iter=0 locus=session chose=restart-fresh\nt0=2026-10-26T03:55:00Z\n' >"$LOG"
assert_eq "deny_user_stop_after_bare_t0" "deny" "$(decision "$RM")"

rm -f "$MARKER"
assert_eq "silent_no_marker" "silent" "$(decision "$RM")"

echo "require-run-log-complete.py: all tests passed"
