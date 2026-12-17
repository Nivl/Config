#!/usr/bin/env bash
# Exercises shared_config/.agents/hooks/require-case-list.py against a fixture
# repo, a fixture run log, and a marker under a fixture session id.
#   no marker for the session                                  -> silent
#   marker, code changed, no cases line for the iteration      -> deny
#   marker, code changed, cases ... reaches= line present      -> silent
#   marker, cases line for an EARLIER iteration only           -> deny
#   marker, prose-only / test-only / comment-only diff         -> silent
#   CASE_LIST_OK=1 prefix                                      -> silent
#   not a git commit                                           -> silent
#   a second reopen of a locus with no user-decision for it    -> deny
#   any fix commit whose iteration has no score                -> deny
#   any fix commit with no t_fix stamp, or a typed one         -> deny
# Fixture logs carry `scored iter=N by=scorer` and `t_fix` lines so the cases that test
# something else are not denied for want of a score.
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
HOOK="${HOOK_ROOT:-$SCRIPT_DIR/shared_config/.agents/hooks}/require-case-list.py"

. "$(cd "$(dirname "$0")" && pwd)/test_helpers.sh"

FIX="/tmp/claude/require-case-list-fixture-$$"
SESSION="sess-case-$$"
MARKER_DIR="$HOME/.melvin/config/logs/review-and-fix"
MARKER="$MARKER_DIR/.active-$SESSION"
LOG="$FIX/run.md"
rm -rf "$FIX"
mkdir -p "$FIX/src" "$FIX/docs" "$FIX/src/__tests__" "$MARKER_DIR"
trap 'rm -f "$MARKER"; rm -rf "$FIX"' EXIT
cd "$FIX"
git init -q .
git config user.email t@example.com
git config user.name t
printf 'export const a = 1\n' >src/a.ts
printf '# notes\n' >docs/notes.md
printf 'test("x", () => {})\n' >src/__tests__/a.test.ts
git add -A
git commit -qm init

decision() {
  local payload out
  payload="$(jq -nc --arg c "$1" --arg d "$FIX" --arg s "$SESSION" '{cwd: $d, session_id: $s, tool_input: {command: $c}}')"
  out="$(printf '%s' "$payload" | python3 "$HOOK")"
  if [[ -z "$out" ]]; then echo "silent"; else jq -r '.hookSpecificOutput.permissionDecision' <<<"$out"; fi
}
stage() {
  printf '%s\n' "$2" >>"$1"
  git add "$1"
}
unstage_all() { git reset -q --hard HEAD; }

# ---- No marker: untouched ----
stage src/a.ts 'export const b = 2'
assert_eq "silent_no_marker" "silent" "$(decision 'git commit -m x')"

# ---- Marker, iteration 2 open, no cases line ----
printf '# run log\nscored iter=1 by=scorer\nscored iter=2 by=scorer\nscored iter=3 by=scorer\nt_fix iter=1 2026-09-18T00:00:01Z\nt_fix iter=2 2026-09-18T01:00:01Z\nt_fix iter=3 2026-09-18T02:00:01Z\nt0 iter=1 2026-09-18T00:00:00Z\ncases iter=1 findings=A reaches="x; y"\nt0 iter=2 2026-09-18T01:00:00Z\n' >"$LOG"
printf '%s' "$LOG" >"$MARKER"
assert_eq "deny_code_no_cases" "deny" "$(decision 'git commit -m x')"
assert_eq "silent_override" "silent" "$(decision 'CASE_LIST_OK=1 git commit -m x')"
assert_eq "silent_not_commit" "silent" "$(decision 'git status')"

# ---- A request from an agent with no transcript skips the typed t_fix check and says so ----
reason_for() {
  jq -nc --arg c "git commit -m x" --arg d "$FIX" --arg s "$SESSION" '{cwd: $d, session_id: $s, tool_input: {command: $c}}' |
    python3 "$HOOK" "$@" | jq -r '.hookSpecificOutput.permissionDecisionReason'
}
# The pre-hooklib copy takes no --agent flag.
if grep -q hooklib "$HOOK"; then
  # Codex keeps its marker in a private temp directory of its own.
  CODEX_TMP="$FIX/codex-tmp"
  CODEX_MARKERS="$CODEX_TMP/codex-review-$(id -u)"
  mkdir -p "$CODEX_MARKERS"
  chmod 700 "$CODEX_MARKERS"
  printf '%s' "$LOG" >"$CODEX_MARKERS/.active-$SESSION"
  assert_contains "codex_reason_names_skipped_check" "Not checked on codex: typed t_fix stamp." "$(TMPDIR="$CODEX_TMP" reason_for --agent codex)"
  CLAUDE_REASON="$(reason_for --agent claude)"
  assert_eq "claude_reason_has_no_skip_note" "no" "$([[ "$CLAUDE_REASON" == *"Not checked on"* ]] && echo yes || echo no)"
fi

# ---- A cases line for iteration 2 with reaches= lifts the deny ----
printf 'cases iter=2 findings=B changes="c"\ncases iter=2 findings=B keeps="k"\ncases iter=2 findings=B reaches="the case; the null path"\n' >>"$LOG"
assert_eq "silent_with_cases" "silent" "$(decision 'git commit -m x')"
unstage_all

# ---- Iteration 3 opens: the iteration-2 list no longer counts ----
printf 't0 iter=3 2026-09-18T02:00:00Z\n' >>"$LOG"
stage src/a.ts 'export const c = 3'
assert_eq "deny_stale_iteration_list" "deny" "$(decision 'git commit -m x')"
unstage_all

# ---- Prose, test and comment-only diffs pass without a list ----
stage docs/notes.md 'a doc line'
assert_eq "silent_prose_only" "silent" "$(decision 'git commit -m x')"
unstage_all
stage src/__tests__/a.test.ts 'test("y", () => {})'
assert_eq "silent_test_only" "silent" "$(decision 'git commit -m x')"
unstage_all
stage src/a.ts '// a comment about a'
assert_eq "silent_comment_only" "silent" "$(decision 'git commit -m x')"
unstage_all

# ---- Real log shapes: bare t0= plus stamps:, and ## Iteration N headings ----
printf '# run log\nscored iter=1 by=scorer\nscored iter=2 by=scorer\nscored iter=3 by=scorer\nt_fix iter=1 2026-09-18T00:00:01Z\nt_fix iter=2 2026-09-18T01:00:01Z\nt_fix iter=3 2026-09-18T02:00:01Z\nt0=2026-09-18T00:00:00Z range=1\nstamps: iter=1 t0=x t_fix=y t1=z t2=w\ncases iter=1 findings=A reaches="x"\nt0=2026-09-18T01:00:00Z range=2\n' >"$LOG"
stage src/a.ts 'export const d = 4'
assert_eq "deny_bare_t0_after_stamps" "deny" "$(decision 'git commit -m x')"
printf 'cases iter=2 findings=B reaches="the case; a neighbour"\n' >>"$LOG"
assert_eq "silent_bare_t0_with_cases" "silent" "$(decision 'git commit -m x')"
printf '# run log\nscored iter=1 by=scorer\nscored iter=2 by=scorer\nscored iter=3 by=scorer\nt_fix iter=1 2026-09-18T00:00:01Z\nt_fix iter=2 2026-09-18T01:00:01Z\nt_fix iter=3 2026-09-18T02:00:01Z\n## Iteration 1\ncases iter=1 findings=A reaches="x"\n## Iteration 1 summary\n## Iteration 2\n' >"$LOG"
assert_eq "deny_heading_iteration" "deny" "$(decision 'git commit -m x')"
unstage_all

# ---- Paired state in reaches= needs an invariant= line ----
printf '# run log\nscored iter=1 by=scorer\nscored iter=2 by=scorer\nscored iter=3 by=scorer\nt_fix iter=1 2026-09-18T00:00:01Z\nt_fix iter=2 2026-09-18T01:00:01Z\nt_fix iter=3 2026-09-18T02:00:01Z\nt0 iter=2 x\ncases iter=2 findings=C reaches="claim on the paid arm; release on the normal return"\n' >"$LOG"
stage src/a.ts 'export const f = 6'
assert_eq "deny_paired_without_invariant" "deny" "$(decision 'git commit -m x')"
printf 'cases iter=2 findings=C invariant="a claim taken on the path is released on every exit while still ours"\n' >>"$LOG"
assert_eq "silent_paired_with_invariant" "silent" "$(decision 'git commit -m x')"
printf '# run log\nscored iter=1 by=scorer\nscored iter=2 by=scorer\nscored iter=3 by=scorer\nt_fix iter=1 2026-09-18T00:00:01Z\nt_fix iter=2 2026-09-18T01:00:01Z\nt_fix iter=3 2026-09-18T02:00:01Z\nt0 iter=2 x\ncases iter=2 findings=C reaches="the tax field; the total field; the null path"\n' >"$LOG"
assert_eq "silent_unpaired_no_invariant_needed" "silent" "$(decision 'git commit -m x')"
printf '# run log\nscored iter=1 by=scorer\nscored iter=2 by=scorer\nscored iter=3 by=scorer\nt_fix iter=1 2026-09-18T00:00:01Z\nt_fix iter=2 2026-09-18T01:00:01Z\nt_fix iter=3 2026-09-18T02:00:01Z\nt0 iter=2 x\ncases iter=2 findings=C reaches="the tax field; the total field" note="a retry loop upstream handles this"\n' >"$LOG"
assert_eq "silent_paired_word_in_other_field" "silent" "$(decision 'git commit -m x')"
printf '# run log\nscored iter=1 by=scorer\nscored iter=2 by=scorer\nscored iter=3 by=scorer\nt_fix iter=1 2026-09-18T00:00:01Z\nt_fix iter=2 2026-09-18T01:00:01Z\nt_fix iter=3 2026-09-18T02:00:01Z\nt0 iter=2 x\ncases iter=2 findings=C reaches="the tax claim in the invoice comment; the total field"\n' >"$LOG"
assert_eq "silent_prose_claim" "silent" "$(decision 'git commit -m x')"
printf '# run log\nscored iter=1 by=scorer\nscored iter=2 by=scorer\nscored iter=3 by=scorer\nt_fix iter=1 2026-09-18T00:00:01Z\nt_fix iter=2 2026-09-18T01:00:01Z\nt_fix iter=3 2026-09-18T02:00:01Z\nt0 iter=2 x\ncases iter=2 findings=C reaches="claim on the paid arm; release on the normal return, invariant=x in passing"\n' >"$LOG"
assert_eq "deny_invariant_inside_reaches_text" "deny" "$(decision 'git commit -m x')"
printf '# run log\nscored iter=1 by=scorer\nscored iter=2 by=scorer\nscored iter=3 by=scorer\nt_fix iter=1 2026-09-18T00:00:01Z\nt_fix iter=2 2026-09-18T01:00:01Z\nt_fix iter=3 2026-09-18T02:00:01Z\nt0 iter=2 x\ncases iter=2 findings=C reaches="the job retries after a timeout; the total field"\n' >"$LOG"
assert_eq "deny_paired_retries" "deny" "$(decision 'git commit -m x')"
printf '# run log\nscored iter=1 by=scorer\nscored iter=2 by=scorer\nscored iter=3 by=scorer\nt_fix iter=1 2026-09-18T00:00:01Z\nt_fix iter=2 2026-09-18T01:00:01Z\nt_fix iter=3 2026-09-18T02:00:01Z\nt0 iter=2 x\ncases iter=2 findings=C reaches="a webhook retried by Stripe; the total field"\n' >"$LOG"
assert_eq "deny_paired_retried" "deny" "$(decision 'git commit -m x')"
unstage_all

# ---- A deleted logic file is a code change ----
printf '# run log\nscored iter=1 by=scorer\nscored iter=2 by=scorer\nscored iter=3 by=scorer\nt_fix iter=1 2026-09-18T00:00:01Z\nt_fix iter=2 2026-09-18T01:00:01Z\nt_fix iter=3 2026-09-18T02:00:01Z\nt0 iter=2 2026-09-18T01:00:00Z\n' >"$LOG"
git rm -q src/a.ts
assert_eq "deny_deleted_file" "deny" "$(decision 'git commit -m x')"
unstage_all

# ---- Mixed prose and code: code wins ----
stage docs/notes.md 'a doc line'
stage src/a.ts 'export const e = 5'
assert_eq "deny_mixed" "deny" "$(decision 'git commit -m x')"
unstage_all

# ---- A helper under a test directory is logic, not a test ----
printf 'export const helper = 1\n' >src/__tests__/helpers.ts
git add src/__tests__/helpers.ts
assert_eq "deny_helper_in_test_dir" "deny" "$(decision 'git commit -m x')"
unstage_all
git checkout -q -- . 2>/dev/null || true
rm -f src/__tests__/helpers.ts

# ---- A second reopen of a locus needs a user-decision for that locus ----
cat >"$LOG" <<'EOF'
# run log
t0 iter=1 2026-09-18T00:00:00Z
stamps: iter=1 t0=a
t0 iter=2 2026-09-18T01:00:00Z
reopened iter=2 finding=G3 locus=billing.ts:paidTerm prior=aaa fact="proration"
stamps: iter=2 t0=a
t0 iter=3 2026-09-18T02:00:00Z
cases iter=3 findings=H1 reaches="the case; the null path"
scored iter=3 by=scorer H1=80
t_fix iter=3 2026-09-18T02:00:01Z
reopened iter=3 finding=H1 locus=billing.ts:paidTerm prior=bbb fact="credit balance"
EOF
stage src/a.ts 'export const c = 3'
assert_eq "deny_second_reopen_unasked" "deny" "$(decision 'git commit -m x')"
printf 'user-decision iter=3 chose="keep reviewing"\n' >>"$LOG"
assert_eq "deny_generic_decision_is_not_the_locus" "deny" "$(decision 'git commit -m x')"
printf 'user-decision iter=3 locus=billing.ts:paidTerm chose=held-keep\n' >>"$LOG"
assert_eq "deny_held_answer_is_not_the_reopen_decision" "deny" "$(decision 'git commit -m x')"
printf 'user-decision iter=3 locus=billing.ts:paidTerm chose="invoice.total > 0"\n' >>"$LOG"
assert_eq "silent_second_reopen_asked" "silent" "$(decision 'git commit -m x')"
printf 'reopened iter=3 finding=H2,H3 locus=billing.ts:other locus=billing.ts:refund prior=ccc fact="batched"\n' >>"$LOG"
printf 'reopened iter=2 finding=G9 locus=billing.ts:refund prior=ddd fact="earlier"\n' >>"$LOG"
assert_eq "deny_second_locus_on_a_batched_line" "deny" "$(decision 'git commit -m x')"
unstage_all

cat >"$LOG" <<'EOF'
# run log
t0 iter=1 2026-09-18T00:00:00Z
cases iter=1 findings=A reaches="the case; the null path"
reopened iter=1 finding=A locus=billing.ts:paidTerm prior=aaa fact="first time"
scored iter=1 by=scorer A=70
t_fix iter=1 2026-09-18T00:00:01Z
EOF
stage src/a.ts 'export const d = 4'
assert_eq "silent_first_reopen" "silent" "$(decision 'git commit -m x')"
unstage_all

# ---- A fix commit needs this iteration's findings scored ----
cat >"$LOG" <<'EOF'
# run log
t0 iter=1 2026-09-18T00:00:00Z
t_fix iter=1 2026-09-18T00:00:01Z
cases iter=1 findings=A reaches="the case; the null path"
EOF
stage docs/notes.md 'a prose fix'
assert_eq "deny_prose_commit_unscored" "deny" "$(decision 'git commit -m x')"
printf 'scored iter=1 by=agreement A=kept\n' >>"$LOG"
assert_eq "deny_agreement_is_not_a_score" "deny" "$(decision 'git commit -m x')"
printf 'scored iter=1 by=scorer A=80 inline_fallback_count=0\n' >>"$LOG"
assert_eq "silent_scored_line" "silent" "$(decision 'git commit -m x')"
unstage_all
cat >"$LOG" <<'EOF'
# run log
t0 iter=1 2026-09-18T00:00:00Z
cases iter=1 findings=A reaches="the case; the null path"
usage kind=review-scorer batch=1 tag=iter1 target=x id=abcd model=sonnet-5 turns=4 est_usd=0.2
t_fix iter=1 2026-09-18T00:00:01Z
EOF
stage src/a.ts 'export const e = 5'
assert_eq "silent_scorer_usage_line" "silent" "$(decision 'git commit -m x')"
unstage_all
sd 'tag=iter1 ' 'tag=r2iter1 ' "$LOG"
stage src/a.ts 'export const e = 6'
assert_eq "silent_prefixed_scorer_tag" "silent" "$(decision 'git commit -m x')"
unstage_all
sd '^usage kind=review-scorer .*$' 'scored iter=1 by=review-scorer A=80' "$LOG"
stage src/a.ts 'export const e = 7'
assert_eq "silent_by_review_scorer" "silent" "$(decision 'git commit -m x')"
unstage_all

# ---- A fix commit needs a t_fix stamp taken from the clock ----
TR="$FIX/session.jsonl"
decision_tr() {
  local payload out
  payload="$(jq -nc --arg c "$1" --arg d "$FIX" --arg s "$SESSION" --arg t "$TR" '{cwd: $d, session_id: $s, transcript_path: $t, tool_input: {command: $c}}')"
  out="$(printf '%s' "$payload" | python3 "$HOOK")"
  if [[ -z "$out" ]]; then echo "silent"; else jq -r '.hookSpecificOutput.permissionDecision' <<<"$out"; fi
}
cat >"$LOG" <<'EOF'
# run log
t0 iter=1 2026-09-18T00:00:00Z
cases iter=1 findings=A reaches="the case; the null path"
scored iter=1 by=scorer A=80
EOF
stage docs/notes.md 'a prose fix'
assert_eq "deny_no_t_fix" "deny" "$(decision 'git commit -m x')"
printf 't_fix=2026-09-18T00:05:12Z\n' >>"$LOG"
assert_eq "silent_bare_t_fix" "silent" "$(decision 'git commit -m x')"
printf '%s\n' '{"type":"assistant","timestamp":"2026-09-18T00:05:20Z","message":{"content":[{"type":"text","text":"t_fix iter=1 2026-09-18T00:05:00Z"}]}}' >"$TR"
printf '%s\n' '{"type":"user","timestamp":"2026-09-18T00:05:13Z","message":{"content":[{"type":"tool_result","tool_use_id":"d1","content":"2026-09-18T00:05:12Z"}]}}' >>"$TR"
assert_eq "silent_t_fix_from_date" "silent" "$(decision_tr 'git commit -m x')"
printf 't_fix iter=1 2026-09-18T00:05:00Z\n' >>"$LOG"
assert_eq "deny_typed_t_fix" "deny" "$(decision_tr 'git commit -m x')"
# The implementer commits, and its hook may be handed its own transcript, where
# the orchestrator's typed stamp arrives in the prompt.
mkdir -p "$FIX/session/subagents"
mv "$TR" "$FIX/session.jsonl"
TR="$FIX/session/subagents/agent-a1.jsonl"
printf '%s\n' '{"type":"user","timestamp":"2026-09-18T00:05:21Z","message":{"content":"t_fix iter=1 2026-09-18T00:05:00Z"}}' >"$TR"
assert_eq "deny_typed_t_fix_seen_from_subagent" "deny" "$(decision_tr 'git commit -m x')"
unstage_all

echo "require-case-list.py: all tests passed"
