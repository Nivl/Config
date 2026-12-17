#!/usr/bin/env bash
# Exercises shared_config/claude_new/hooks/usage-lines.py with fixture transcripts.
#   not a Workflow, or a Workflow with no args.tag   -> silent
#   tagged Workflow, no marker                      -> additionalContext carrying the lines
#   tagged Workflow, marker -> run log              -> lines appended, second firing appends 0
#   lines for another tag                           -> not included
#   a logged line with fewer turns                  -> replaced, one line per id
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
SKILLS_ROOT="${SKILLS_ROOT:-$SCRIPT_DIR/shared_config/.agents/skills}"
HOOK="${HOOK_ROOT:-$SCRIPT_DIR/shared_config/claude_new/hooks}/usage-lines.py"

. "$(cd "$(dirname "$0")" && pwd)/test_helpers.sh"

# The hook must price with the shared skills tree. The old .claude tree is gone.
case "$HOOK" in
*/claude_new/hooks/*)
  assert_eq "new_hook_reads_shared_usage_jq" "1" "$(grep -c '"\.agents", "skills", "review-and-fix", "usage\.jq"' "$HOOK" || true)"
  assert_eq "new_hook_skips_frozen_usage_jq" "0" "$(grep -c '"\.claude", "skills"' "$HOOK" || true)"
  ;;
esac

FIX="/tmp/claude/usage-lines-fixture-$$"
SESSION="sess-$$"
rm -rf "$FIX"
mkdir -p "$FIX/$SESSION/subagents/workflows/wf1"
: >"$FIX/$SESSION.jsonl"

# A transcript: first record carries the stamp, then one assistant turn with usage.
mk() {
  local file="$1" stamp="$2"
  jq -nc --arg s "$stamp" '{type:"user", message:{role:"user", content:$s}}' >"$file"
  jq -nc '{type:"assistant", message:{model:"claude-opus-5", usage:{input_tokens:10, cache_read_input_tokens:1000000, cache_creation_input_tokens:100000, output_tokens:2000}}}' >>"$file"
}
ROLE1="$FIX/$SESSION/subagents/workflows/wf1/agent-aaaa1111bbbb.jsonl"
mk "$ROLE1" "<!-- review-roles inst=1 role=2 attempt=1 tag=iter1 target=15 -->"
# A second assistant turn, so this agent's total (turns=2) exceeds the partial
# line the mid-run case below plants for it.
jq -nc '{type:"assistant", message:{model:"claude-opus-5", usage:{input_tokens:10, cache_read_input_tokens:1000000, cache_creation_input_tokens:100000, output_tokens:2000}}}' >>"$ROLE1"
mk "$FIX/$SESSION/subagents/workflows/wf1/agent-cccc2222dddd.jsonl" "<!-- review-roles inst=2 role=9 attempt=1 tag=iter1 target=15 -->"
mk "$FIX/$SESSION/subagents/agent-eeee3333ffff.jsonl" "<!-- gh-style tag=iter2 target=15 -->"
# A workflow launched from a slash command gets a harness relay record first, and the stamped
# prompt second. The filter has to find the stamp there too.
R="$FIX/$SESSION/subagents/workflows/wf1/agent-0000bbbb2222.jsonl"
jq -nc '{type:"user", message:{role:"user", content:"[Workflow harness - user request] relayed slash command"}}' >"$R"
jq -nc '{type:"user", message:{role:"user", content:"<!-- review-roles inst=1 role=5 attempt=1 tag=iter1 target=15 -->"}}' >>"$R"
jq -nc '{type:"assistant", message:{model:"claude-opus-5", usage:{input_tokens:10, cache_read_input_tokens:500000, cache_creation_input_tokens:50000, output_tokens:1000}}}' >>"$R"

# One API response written as three records (thinking, text, tool_use), all
# with the same message id and usage, is one turn and is priced once.
SPLIT="$FIX/$SESSION/subagents/workflows/wf1/agent-5p1i7aaaa000.jsonl"
jq -nc '{type:"user", message:{role:"user", content:"<!-- review-roles inst=1 role=8 attempt=1 tag=iter3 target=15 -->"}}' >"$SPLIT"
for _ in 1 2 3; do
  jq -nc '{type:"assistant", message:{id:"msg_1", model:"claude-opus-5", usage:{input_tokens:0, cache_read_input_tokens:1000000, cache_creation_input_tokens:0, output_tokens:0}}}' >>"$SPLIT"
done
SPLIT_LINE="$(jq -r -n -f "$SKILLS_ROOT/review-and-fix/usage.jq" "$SPLIT")"
assert_contains "split_records_one_turn" "turns=1 " "$SPLIT_LINE"
assert_contains "split_records_priced_once" "est_usd=0.5" "$SPLIT_LINE"
# The first record of a response carries a partial output count and a later
# one the final count. The final one is what gets priced.
jq -nc '{type:"assistant", message:{id:"msg_2", model:"claude-opus-5", usage:{input_tokens:0, cache_read_input_tokens:0, cache_creation_input_tokens:0, output_tokens:2}}}' >>"$SPLIT"
jq -nc '{type:"assistant", message:{id:"msg_2", model:"claude-opus-5", usage:{input_tokens:0, cache_read_input_tokens:0, cache_creation_input_tokens:0, output_tokens:40000}}}' >>"$SPLIT"
SPLIT_LINE="$(jq -r -n -f "$SKILLS_ROOT/review-and-fix/usage.jq" "$SPLIT")"
assert_contains "split_output_takes_final" "turns=2 " "$SPLIT_LINE"
assert_contains "split_output_priced_final" "est_usd=1.5" "$SPLIT_LINE"
rm -f "$SPLIT"

# A one-hour cache write bills at 2x input, a five-minute one at 1.25x.
CW="$FIX/$SESSION/subagents/workflows/wf1/agent-cw1hbbbb0000.jsonl"
jq -nc '{type:"user", message:{role:"user", content:"<!-- review-roles inst=1 role=3 attempt=1 tag=iter4 target=15 -->"}}' >"$CW"
jq -nc '{type:"assistant", message:{id:"msg_9", model:"claude-opus-5", usage:{input_tokens:0, cache_read_input_tokens:0, cache_creation_input_tokens:1000000, cache_creation:{ephemeral_1h_input_tokens:1000000, ephemeral_5m_input_tokens:0}, output_tokens:0}}}' >>"$CW"
assert_contains "one_hour_write_at_2x" "est_usd=10" "$(jq -r -n -f "$SKILLS_ROOT/review-and-fix/usage.jq" "$CW")"
assert_contains "one_hour_share_printed" "cache_write_1h=1M" "$(jq -r -n -f "$SKILLS_ROOT/review-and-fix/usage.jq" "$CW")"
# The same write on a record with no message id takes the same rate.
jq -nc '{type:"user", message:{role:"user", content:"<!-- review-roles inst=1 role=3 attempt=1 tag=iter4 target=15 -->"}}' >"$CW"
jq -nc '{type:"assistant", message:{model:"claude-opus-5", usage:{input_tokens:0, cache_read_input_tokens:0, cache_creation_input_tokens:1000000, cache_creation:{ephemeral_1h_input_tokens:1000000, ephemeral_5m_input_tokens:0}, output_tokens:0}}}' >>"$CW"
assert_contains "one_hour_write_no_id_at_2x" "est_usd=10" "$(jq -r -n -f "$SKILLS_ROOT/review-and-fix/usage.jq" "$CW")"
# Many sub-cent responses add up instead of each rounding to zero.
SUB="$FIX/$SESSION/subagents/workflows/wf1/agent-subcent000000.jsonl"
jq -nc '{type:"user", message:{role:"user", content:"<!-- review-roles inst=1 role=4 attempt=1 tag=iter5 target=15 -->"}}' >"$SUB"
for n in 1 2 3 4 5 6 7 8 9 10; do
  jq -nc --arg id "msg_$n" '{type:"assistant", message:{id:$id, model:"claude-opus-5", usage:{input_tokens:0, cache_read_input_tokens:8000, cache_creation_input_tokens:0, output_tokens:0}}}' >>"$SUB"
done
assert_contains "subcent_responses_sum" "est_usd=0.04" "$(jq -r -n -f "$SKILLS_ROOT/review-and-fix/usage.jq" "$SUB")"
# Haiku 5.5: a prompt over 100K tokens is billed at the 5x tier.
printf '%s\n' "$(jq -nc '{type:"user", message:{role:"user", content:"<!-- review-scorer batch=1 tag=iter5 target=15 -->"}}')" >"$SUB"
jq -nc '{type:"assistant", message:{id:"h1", model:"claude-haiku-5-5", usage:{input_tokens:0, cache_read_input_tokens:50000, cache_creation_input_tokens:0, output_tokens:0}}}' >>"$SUB"
assert_contains "haiku_low_tier" "est_usd=0" "$(jq -r -n -f "$SKILLS_ROOT/review-and-fix/usage.jq" "$SUB")"
jq -nc '{type:"assistant", message:{id:"h2", model:"claude-haiku-5-5", usage:{input_tokens:0, cache_read_input_tokens:1000000, cache_creation_input_tokens:0, output_tokens:0}}}' >>"$SUB"
assert_contains "haiku_high_tier" "est_usd=0.05" "$(jq -r -n -f "$SKILLS_ROOT/review-and-fix/usage.jq" "$SUB")"
rm -f "$SUB"

# A <synthetic> response carries no billable usage and must not unprice the line.
jq -nc '{type:"assistant", message:{id:"msg_s", model:"<synthetic>", usage:{input_tokens:0, cache_read_input_tokens:0, cache_creation_input_tokens:0, output_tokens:0}}}' >>"$CW"
assert_contains "synthetic_does_not_unprice" "est_usd=10" "$(jq -r -n -f "$SKILLS_ROOT/review-and-fix/usage.jq" "$CW")"
assert_contains "synthetic_not_in_model" "model=opus-5 " "$(jq -r -n -f "$SKILLS_ROOT/review-and-fix/usage.jq" "$CW")"
rm -f "$CW"

# --arg since drops responses before the run started, compared to the second. A main-thread
# transcript has no agent- prefix, so its id is the file name's first eight characters.
MAIN="$FIX/orchmain0-1111.jsonl"
jq -nc '{type:"assistant", timestamp:"2026-10-15T18:00:00.000Z", message:{id:"o1", model:"claude-opus-5", usage:{input_tokens:0, cache_read_input_tokens:0, cache_creation_input_tokens:0, output_tokens:1000000}}}' >"$MAIN"
jq -nc '{type:"assistant", timestamp:"2026-10-15T18:39:32.500Z", message:{id:"o2", model:"claude-opus-5", usage:{input_tokens:0, cache_read_input_tokens:2000000, cache_creation_input_tokens:0, output_tokens:0}}}' >>"$MAIN"
assert_contains "since_unset_prices_all" "est_usd=26" "$(jq -r -n -f "$SKILLS_ROOT/review-and-fix/usage.jq" "$MAIN")"
assert_contains "since_drops_earlier" "est_usd=1" "$(jq -r -n --arg since 2026-10-15T18:39:32Z -f "$SKILLS_ROOT/review-and-fix/usage.jq" "$MAIN")"
assert_contains "main_transcript_id" "id=orchmain " "$(jq -r -n -f "$SKILLS_ROOT/review-and-fix/usage.jq" "$MAIN")"
rm -f "$MAIN"

run() {
  local tool="$1" tag="$2"
  jq -nc --arg t "$tool" --arg g "$tag" --arg tp "$FIX/$SESSION.jsonl" --arg sid "$SESSION" \
    '{session_id:$sid, transcript_path:$tp, tool_name:$t, tool_input:{args:(if $g=="" then {} else {tag:$g} end)}}' |
    python3 "$HOOK"
}
ctx() { jq -r '.hookSpecificOutput.additionalContext'; }

# ---- Silent cases ----
assert_eq "silent_not_workflow" "" "$(run Bash iter1)"
assert_eq "silent_no_tag" "" "$(run Workflow '')"
assert_eq "silent_unknown_tag" "" "$(run Workflow iter9)"

# ---- args passed as a JSON string still yields the tag ----
STR_OUT="$(jq -nc --arg tp "$FIX/$SESSION.jsonl" --arg sid "$SESSION" '{session_id:$sid, transcript_path:$tp, tool_name:"Workflow", tool_input:{args:"{\"tag\": \"iter1\"}"}}' | python3 "$HOOK" | ctx)"
assert_contains "string_args_parsed" "usage kind=review-roles inst=1 role=2" "$STR_OUT"

# ---- An agent without usage_lines gets nothing. The pre-hooklib copy takes no --agent flag. ----
if grep -q hooklib "$HOOK"; then
  CODEX_OUT="$(jq -nc --arg tp "$FIX/$SESSION.jsonl" --arg sid "$SESSION" '{session_id:$sid, transcript_path:$tp, tool_name:"Workflow", tool_input:{args:{tag:"iter1"}}}' | python3 "$HOOK" --agent codex)"
  assert_eq "silent_without_usage_lines_capability" "" "$CODEX_OUT"
fi

# ---- No marker: lines come back as context, filtered by tag ----
OUT="$(run Workflow iter1 | ctx)"
assert_contains "ctx_has_inst1" "usage kind=review-roles inst=1 role=2 attempt=1 tag=iter1 target=15 id=aaaa1111" "$OUT"
assert_contains "ctx_has_inst2" "inst=2 role=9" "$OUT"
assert_contains "ctx_has_relayed_stamp" "inst=1 role=5 attempt=1 tag=iter1" "$OUT"
assert_eq "ctx_no_unstamped" "0" "$(grep -c 'kind=unstamped' <<<"$OUT" || true)"
assert_contains "ctx_priced" "est_usd=" "$OUT"
assert_eq "ctx_excludes_other_tag" "0" "$(grep -c 'tag=iter2' <<<"$OUT" || true)"

# ---- Marker: lines appended to the run log, idempotently ----
MARKER_DIR="$HOME/.melvin/config/logs/review-and-fix"
mkdir -p "$MARKER_DIR"
LOG="$FIX/run.md"
printf '# run log\ncomment id=aaaa1111 on the ticket, not a usage line\n' >"$LOG"
printf '%s' "$LOG" >"$MARKER_DIR/.active-$SESSION"
# The fixtures above are this run's agents, so the marker predates them.
touch -t 202001010000 "$MARKER_DIR/.active-$SESSION"
trap 'rm -f "$MARKER_DIR/.active-$SESSION"; rm -rf "$FIX"' EXIT
# An earlier run's agent in the same session, last written before the marker.
STALE="$FIX/$SESSION/subagents/workflows/wf1/agent-01d0000aaaa0.jsonl"
mk "$STALE" "<!-- review-roles inst=1 role=7 attempt=1 tag=iter1 target=15 -->"
touch -t 201901010000 "$STALE"

OUT="$(run Workflow iter1 | ctx)"
assert_contains "marker_appended_three" "appended 3 usage line(s)" "$OUT"
assert_eq "log_has_three" "3" "$(grep -c '^usage kind=' "$LOG")"
assert_eq "earlier_run_agent_skipped" "0" "$(grep -c 'id=01d0000a' "$LOG")"
OUT="$(run Workflow iter1 | ctx)"
assert_contains "marker_second_firing_zero" "appended 0 usage line(s)" "$OUT"
assert_eq "log_still_three" "3" "$(grep -c '^usage kind=' "$LOG")"
OUT="$(run Workflow iter2 | ctx)"
assert_contains "marker_other_tag" "appended 1 usage line(s) for tag=iter2" "$OUT"
assert_eq "log_has_four" "4" "$(grep -c '^usage kind=' "$LOG")"

# ---- A line written mid-run is replaced, not skipped ----
# Same id, fewer turns than the agent's own total: the partial line loses.
PARTIAL="usage kind=review-roles inst=1 role=2 attempt=1 tag=iter1 target=15 id=aaaa1111 model=opus-5 turns=1 cache_read=0.1M cache_write=0.0M in=0K out=0K est_usd=0.05"
printf '# run log\ncomment id=aaaa1111 on the ticket, not a usage line\n%s\n' "$PARTIAL" >"$LOG"
OUT="$(run Workflow iter1 | ctx)"
assert_contains "midrun_replaced_one" "replaced 1 that had been written mid-run" "$OUT"
assert_contains "midrun_appended_two" "appended 2 usage line(s)" "$OUT"
assert_eq "midrun_one_line_per_id" "1" "$(grep -c 'id=aaaa1111 model' "$LOG")"
assert_eq "midrun_partial_gone" "0" "$(grep -c 'id=aaaa1111 model=opus-5 turns=1 ' "$LOG")"
assert_eq "midrun_complete_kept" "1" "$(grep -c 'id=aaaa1111 model=opus-5 turns=2 ' "$LOG")"
assert_eq "midrun_non_usage_kept" "1" "$(grep -c 'on the ticket' "$LOG")"
OUT="$(run Workflow iter1 | ctx)"
assert_contains "midrun_then_idempotent" "appended 0 usage line(s)" "$OUT"
assert_contains "midrun_then_no_replace" "replaced 0 that had been written mid-run" "$OUT"
assert_eq "midrun_log_three" "3" "$(grep -c '^usage kind=' "$LOG")"

# ---- Same turn count, lower cost: the last response was caught mid-write ----
SAME="usage kind=review-roles inst=1 role=2 attempt=1 tag=iter1 target=15 id=aaaa1111 model=opus-5 turns=2 cache_read=0.1M cache_write=0.0M in=0K out=0K est_usd=0.01"
printf '# run log\n%s\n' "$SAME" >"$LOG"
OUT="$(run Workflow iter1 | ctx)"
assert_contains "same_turns_lower_cost_replaced" "replaced 1 that had been written mid-run" "$OUT"
assert_eq "same_turns_one_line" "1" "$(grep -c 'id=aaaa1111 model' "$LOG")"
assert_eq "same_turns_partial_gone" "0" "$(grep -c 'est_usd=0.01' "$LOG")"

# ---- Bash after a background workflow: sweep every stamped transcript ----
# The Workflow tool returns before its agents write anything, so the lines have
# to land on a later Bash call. Every tag, no unstamped lines, and a .seen stamp
# so an unchanged set of transcripts costs one stat pass.
trap 'rm -f "$MARKER_DIR/.active-$SESSION" "$MARKER_DIR/.active-$SESSION.seen"; rm -rf "$FIX"' EXIT
printf '# run log\n' >"$LOG"
rm -f "$MARKER_DIR/.active-$SESSION.seen"
OUT="$(run Bash '' | ctx)"
assert_contains "bash_sweep_appended_four" "appended 4 usage line(s)" "$OUT"
assert_eq "bash_sweep_log_four" "4" "$(grep -c '^usage kind=' "$LOG")"
assert_eq "bash_sweep_has_iter2" "1" "$(grep -c 'tag=iter2' "$LOG")"
assert_eq "bash_sweep_skips_earlier_run" "0" "$(grep -c 'id=01d0000a' "$LOG")"
assert_eq "bash_sweep_seen_written" "yes" "$([[ -s "$MARKER_DIR/.active-$SESSION.seen" ]] && echo yes || echo no)"
assert_eq "bash_sweep_unchanged_silent" "" "$(run Bash '')"
# No sleep: an append inside the same mtime tick must still be seen, through the size.
jq -nc '{type:"assistant", message:{model:"claude-opus-5", usage:{input_tokens:10, cache_read_input_tokens:1000000, cache_creation_input_tokens:100000, output_tokens:2000}}}' >>"$ROLE1"
OUT="$(run Bash '' | ctx)"
assert_contains "bash_sweep_grown_replaced" "replaced 1 written mid-run" "$OUT"
assert_eq "bash_sweep_one_line_per_id" "1" "$(grep -c 'id=aaaa1111 model' "$LOG")"
assert_eq "bash_sweep_turns_three" "1" "$(grep -c 'id=aaaa1111 model=opus-5 turns=3 ' "$LOG")"
rm -f "$MARKER_DIR/.active-$SESSION"
assert_eq "bash_no_marker_silent" "" "$(run Bash '')"

echo "usage-lines.py: all tests passed"
