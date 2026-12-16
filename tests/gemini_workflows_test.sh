#!/usr/bin/env bash
# Contract tests for the Gemini run_workflow engines in shared_config/.gemini/workflows.
#
# Each engine runs under tests/gemini_workflow_runtime.py, which injects the globals the
# Antigravity runtime gives a script. Every leaf goes through MELVIN_WORKFLOW_FAKE_LEAF, a script
# that reads the prompt on stdin, takes the label, leaf type and model as arguments, and prints
# JSON. The fake below logs each call and answers from the label and the prompt's stamp.
#
# work_on_validate.py's prompts are compared with a whole run of the Claude script under node, fed
# by the same fake. The reducer half runs the PROBE cases of tests/work_on_validation_test.sh through
# the Python reducers and the JS ones, and requires the same lines and that test's expected values.
#
# Roots (env overrides):
#   ENGINES_ROOT    the Gemini engines (default shared_config/.gemini/workflows)
#   WORKFLOWS_ROOT  the Claude scripts (default shared_config/claude_new/workflows)
#   DATA_ROOT       the neutral data (default shared_config/.agents/workflows)
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck source=tests/test_helpers.sh
source "$SCRIPT_DIR/tests/test_helpers.sh"

ENGINES_ROOT="${ENGINES_ROOT:-$SCRIPT_DIR/shared_config/.gemini/workflows}"
WORKFLOWS_ROOT="${WORKFLOWS_ROOT:-$SCRIPT_DIR/shared_config/claude_new/workflows}"
DATA_ROOT="${DATA_ROOT:-$SCRIPT_DIR/shared_config/.agents/workflows}"
RUNTIME="$SCRIPT_DIR/tests/gemini_workflow_runtime.py"
# mktemp, because this directory holds the fake leaf the engines execute. A fixed path could be
# pre-created or have its script swapped by another local user before it runs.
WORK="$(mktemp -d /tmp/gemini_workflows_test.XXXXXX)"
trap 'rm -rf "$WORK"' EXIT

RR="$ENGINES_ROOT/review_roles.py"
WV="$ENGINES_ROOT/work_on_validate.py"
for engine in "$RR" "$WV"; do
  if [[ ! -f "$engine" ]]; then
    echo "missing engine $engine" >&2
    exit 1
  fi
done

cat >"$WORK/fake_leaf.py" <<'FAKE'
#!/usr/bin/env -S python3 -I
"""Fake leaf. argv is label, leaf type, model. The prompt is on stdin."""
import json
import os
import re
import sys
import time

label, leaf_type, model = sys.argv[1], sys.argv[2], sys.argv[3]
prompt = sys.stdin.read()
first = prompt.split("\n", 1)[0]
stamp = dict(re.findall(r"(\w+)=(\S*)", first)) if first.startswith("<!-- review-roles ") else {}
with open(os.environ["FAKE_LEAF_LOG"], "a", encoding="utf-8") as fh:
    fh.write(json.dumps({"label": label, "leaf_type": leaf_type, "model": model, "first_line": first, "stamp": stamp, "prompt": prompt}) + "\n")
ids = [int(x) for x in re.findall(r"^### finding_id (\d+)$", prompt, re.M)]


def emit(obj):
    print(json.dumps(obj))
    sys.exit(0)


if stamp:
    role, attempt = int(stamp["role"]), int(stamp["attempt"])
    if role == 7 or (role == 3 and attempt == 1):
        sys.exit(0)
    if role == 11:
        emit({"findings": [{"id": 1}]})
    if role == 5:
        time.sleep(5)
    if role == 6:
        emit({"findings": [{"id": "r6", "title": "t", "file": "a.go", "line_range": "1-2", "severity": "minor", "category": "bug",
                            "description": "d", "suggested_fix": "s", "confidence": None, "role_agreement": 2.0}]})
    out ={"findings": [{"id": f"r{role}-i{stamp['inst']}", "title": "t", "file": "a.go", "line_range": "1-2",
                         "severity": "minor", "category": "bug", "description": "d", "suggested_fix": "s",
                         "confidence": None, "role_agreement": 1}]}
    if role == 10:
        out["tickets_examined"] = [{"id": "ABC-1", "gaps": 0, "status": "ok"}]
    emit(out)

kind, _, key = label.partition(":")
crit = {"claim": "tax applied twice", "status": "confirmed", "locator": "tax.ts:88", "verdict_critical": True, "reasoning": "read it"}
if kind == "lens":
    if key == "open-pr-overlap":
        sys.exit(0)
    if "NO_CRITICAL" in prompt:
        if key == "merged-delta":
            emit({"lens": key, "findings": [{"claim": "no status or locator"}], "questions": []})
        if key == "ticket-overlap" and "SLOW_LENS" in prompt:
            time.sleep(5)
        emit({"lens": key, "findings": [], "questions": []})
    findings = []
    if key in ("reproduce", "claim-audit"):
        findings = [dict(crit)]
    if key == "blast-radius":
        findings = [{"claim": "two callers", "status": "confirmed", "locator": "a.ts:1", "verdict_critical": False, "reasoning": "r"}]
    emit({"lens": key, "findings": findings, "questions": []})
if kind == "telemetry":
    emit({"source": key, "available": False, "unavailable_reason": "not connected", "findings": [], "questions": []})
if kind == "triage":
    if key in ("reachability", "exploit-realism"):
        emit({"agent": key, "findings": [{"claim": "flag off", "status": "confirmed", "locator": "f.ts:1", "gate_critical": True, "reasoning": "r"}], "questions": []})
    emit({"agent": key, "loe": {"size": "S", "because": "one file"},
          "findings": [{"claim": "cheap", "status": "confirmed", "locator": "g.ts:2", "gate_critical": False, "reasoning": "r"}],
          "questions": [{"question": "which tier?", "blocking": False, "why": "w", "options": [], "searched": []}]})
if kind == "refute":
    if key == "evidence" and "BAD_BALLOT" in prompt:
        emit({"ballots": [{"refuted": True}]})
    if key == "alternative-explanation":
        sys.exit(0)
    emit({"ballots": [{"finding_id": i, "refuted": True, "confidence": 90, "reasoning": "r"} for i in ids]})
if kind == "refute-retry":
    # Integral floats, which JSON allows for an integer field.
    emit({"ballots": [{"finding_id": float(i), "refuted": True, "confidence": 90.0, "reasoning": "r"} for i in ids]})
if kind == "gate-refute":
    emit({"ballots": [{"finding_id": i, "refuted": key == "alternative-explanation", "confidence": 60, "reasoning": "r"} for i in ids]})
if label == "completeness-critic":
    emit({"lens": "completeness-critic", "findings": [], "questions": [{"question": "q2", "blocking": False, "why": "w", "options": [], "searched": ["rg x"]}]})
if label == "synthesize-verdict":
    emit({"verdict": "valid", "rationale": "r", "evidence": [], "coverage_gaps": [], "blocking_questions": [], "open_questions": []})
sys.exit(3)
FAKE
chmod +x "$WORK/fake_leaf.py"
export MELVIN_WORKFLOW_FAKE_LEAF="$WORK/fake_leaf.py"
export MELVIN_WORKFLOW_TEST=1

# run_engine <engine> <args json file> <name> runs one engine alone and keeps its stdout, stderr
# and leaf log under WORK.
run_engine() {
  export FAKE_LEAF_LOG="$WORK/$3.leaves.jsonl"
  : >"$FAKE_LEAF_LOG"
  python3 -I "$RUNTIME" "$1" "$2" >"$WORK/$3.out.json" 2>"$WORK/$3.err.txt"
}
leaves() { jq -s -r "$2" "$WORK/$1.leaves.jsonl"; }
out() { jq -r "$2" "$WORK/$1.out.json"; }

# ---------------- review_roles.py ----------------
cat >"$WORK/rr1.json" <<'ARGS'
{"target": "4242", "mode": "pr", "instances": 2, "active_roles": [1, 3, 7, 10], "tag": "iter2",
 "role_prompts": {"1": "ROLE 1 PROMPT", "3": "ROLE 3 PROMPT", "7": "ROLE 7 PROMPT", "10": "ROLE 10 PROMPT"},
 "common_fragment": "COMMON FRAGMENT", "instance_models": {"2": "flash"}}
ARGS
run_engine "$RR" "$WORK/rr1.json" rr1

assert_eq "rr_eight_results" "8" "$(out rr1 '.results | length')"
assert_eq "rr_instances" "2" "$(out rr1 '.instances')"
assert_eq "rr_roles_by_instance" '{"1":[1,3,7,10],"2":[1,3,7,10]}' "$(out rr1 '.roles_by_instance | tojson')"
assert_eq "rr_role3_has_findings" "r3-i1,r3-i2" "$(out rr1 '[.results[] | select(.role == 3) | .findings[0].id] | join(",")')"
assert_eq "rr_role3_attempted_twice" "1,1,2,2" "$(leaves rr1 '[.[] | select(.stamp.role == "3") | .stamp.attempt] | sort | join(",")')"
assert_eq "rr_role7_null" "null,null" "$(out rr1 '[.results[] | select(.role == 7) | .findings | tostring] | join(",")')"
assert_eq "rr_role7_tickets_null" "null,null" "$(out rr1 '[.results[] | select(.role == 7) | .tickets_examined | tostring] | join(",")')"
assert_eq "rr_role7_attempted_twice_per_instance" "4" "$(leaves rr1 '[.[] | select(.stamp.role == "7")] | length')"
assert_eq "rr_role10_tickets" "ABC-1" "$(out rr1 '[.results[] | select(.role == 10) | .tickets_examined[0].id] | unique | join(",")')"
assert_eq "rr_role1_tickets_null" "null" "$(out rr1 '[.results[] | select(.role == 1) | .tickets_examined | tostring] | unique | join(",")')"
assert_eq "rr_leaf_count" "12" "$(leaves rr1 'length')"
assert_eq "rr_role10_mcp_leaf" "in-depth-review-role" "$(leaves rr1 '[.[] | select(.stamp.role == "10") | .leaf_type] | unique | join(",")')"
assert_eq "rr_lite_leaf" "in-depth-review-role-lite" "$(leaves rr1 '[.[] | select(.stamp.role != "10") | .leaf_type] | unique | join(",")')"
assert_eq "rr_default_model_pro" "pro" "$(leaves rr1 '[.[] | select(.stamp.inst == "1") | .model] | unique | join(",")')"
assert_eq "rr_instance_model_override" "flash" "$(leaves rr1 '[.[] | select(.stamp.inst == "2") | .model] | unique | join(",")')"
assert_eq "rr_label" "inst1:role3" "$(leaves rr1 '[.[] | select(.stamp.role == "3" and .stamp.inst == "1") | .label] | unique | join(",")')"
# Each prompt's first line is exactly the stamp its job and attempt call for.
assert_eq "rr_every_prompt_starts_with_stamp" "0" "$(leaves rr1 '[.[] | select(.first_line != "<!-- review-roles inst=\(.stamp.inst) role=\(.stamp.role) attempt=\(.stamp.attempt) tag=iter2 target=4242 -->")] | length')"
assert_eq "rr_stamp_shape" "<!-- review-roles inst=1 role=1 attempt=1 tag=iter2 target=4242 -->" "$(leaves rr1 '[.[] | select(.stamp.role == "1" and .stamp.inst == "1") | .first_line] | first')"
PERSONA_LITE="$(head -1 "$SCRIPT_DIR/shared_config/.gemini/personas/in-depth-review-role-lite.md")"
PERSONA_MCP="$(head -1 "$SCRIPT_DIR/shared_config/.gemini/personas/in-depth-review-role.md")"
P1="$(leaves rr1 '[.[] | select(.stamp.role == "1" and .stamp.inst == "1") | .prompt] | first')"
P10="$(leaves rr1 '[.[] | select(.stamp.role == "10" and .stamp.inst == "1") | .prompt] | first')"
assert_contains "rr_lite_persona_in_prompt" "$PERSONA_LITE" "$P1"
assert_contains "rr_mcp_persona_in_prompt" "$PERSONA_MCP" "$P10"
assert_contains "rr_common_fragment_in_prompt" "COMMON FRAGMENT" "$P1"
assert_contains "rr_role_prompt_in_prompt" "ROLE 1 PROMPT" "$P1"
assert_contains "rr_target_section" "4242 (pr mode). You are instance 1 of 2. Other instances" "$P1"
assert_contains "rr_missing_logged" "role(s) missing after retry: inst1:role7, inst2:role7" "$(cat "$WORK/rr1.err.txt")"
assert_contains "rr_retry_logged" "inst1 role3 returned nothing, retrying once" "$(cat "$WORK/rr1.err.txt")"

# With the persona block taken out, the prompt is byte for byte the one Claude's run() builds.
{
  printf 'export function load(args, agent, log) {\n'
  awk '/^const FINDING = \{/,/^  \)$/' "$WORKFLOWS_ROOT/review-roles.js"
  printf 'return { run }\n}\n'
} >"$WORK/rr.mjs"
cat >"$WORK/rr_prompts.mjs" <<'JS'
import { readFileSync, writeFileSync } from 'node:fs'
import { load } from './rr.mjs'
const work = process.argv[2]
const args = JSON.parse(readFileSync(`${work}/rr1.json`, 'utf8'))
const M = load(args, (prompt) => ({ prompt }), () => {})
const rows = readFileSync(`${work}/rr1.leaves.jsonl`, 'utf8').trim().split('\n').map((l) => JSON.parse(l))
let bad = 0
for (const r of rows) {
  const j = { inst: Number(r.stamp.inst), role: Number(r.stamp.role) }
  const want = M.run(j, Number(r.stamp.attempt)).prompt
  const persona = readFileSync(`${process.argv[3]}/${r.leaf_type}.md`, 'utf8').replace(/\n$/, '')
  const got = r.prompt.replace(`\n\n${persona}`, '')
  if (got !== want) bad += 1
}
writeFileSync(`${work}/rr_prompt_diffs.txt`, String(bad))
JS
node "$WORK/rr_prompts.mjs" "$WORK" "$SCRIPT_DIR/shared_config/.gemini/personas"
assert_eq "rr_prompt_equals_claude_prompt" "0" "$(cat "$WORK/rr_prompt_diffs.txt" 2>/dev/null || echo missing)"

cat >"$WORK/rr2.json" <<'ARGS'
{"target": "abc..HEAD", "mode": "branch", "instances": 1, "active_roles": [2, 4, 10, 11], "skip_ticket": true,
 "role_prompts": {"2": "R2", "4": "R4", "10": "R10", "11": "R11"}, "common_fragment": "C"}
ARGS
run_engine "$RR" "$WORK/rr2.json" rr2
assert_eq "rr_skip_ticket_drops_role10" '{"1":[2,4,11]}' "$(out rr2 '.roles_by_instance | tojson')"
assert_eq "rr_skip_ticket_no_role10_leaf" "0" "$(leaves rr2 '[.[] | select(.stamp.role == "10")] | length')"
assert_eq "rr_role4_mcp_leaf" "in-depth-review-role" "$(leaves rr2 '[.[] | select(.stamp.role == "4") | .leaf_type] | unique | join(",")')"
assert_eq "rr_role2_lite_leaf" "in-depth-review-role-lite" "$(leaves rr2 '[.[] | select(.stamp.role == "2") | .leaf_type] | unique | join(",")')"
assert_eq "rr_tag_absent_is_none" "none" "$(leaves rr2 '[.[] | .stamp.tag] | unique | join(",")')"
assert_eq "rr_schema_invalid_output_is_null" "null" "$(out rr2 '[.results[] | select(.role == 11) | .findings | tostring] | join(",")')"
assert_eq "rr_schema_invalid_output_retried" "2" "$(leaves rr2 '[.[] | select(.stamp.role == "11")] | length')"

cat >"$WORK/rr3.json" <<'ARGS'
{"target": "9", "mode": "pr", "instances": 1, "active_roles": [1], "tag": "", "role_prompts": {"1": "R1"},
 "common_fragment": "C", "examined": "- inst1 role2 dropped"}
ARGS
run_engine "$RR" "$WORK/rr3.json" rr3
assert_eq "rr_empty_tag_stamps_empty" "<!-- review-roles inst=1 role=1 attempt=1 tag= target=9 -->" "$(leaves rr3 '.[0].first_line')"
assert_contains "rr_examined_block" "## Already examined in this run" "$(leaves rr3 '.[0].prompt')"
assert_contains "rr_fake_seam_logged" "MELVIN_WORKFLOW_FAKE_LEAF is set, leaves are faked" "$(cat "$WORK/rr3.err.txt")"
assert_eq "rr_fake_seam_logged_once" "1" "$(grep -c 'leaves are faked' "$WORK/rr3.err.txt")"
# Only role 11 broke its schema in rr2, so only role 11 is null and the batch survives it.
assert_eq "rr_only_schema_breaker_null" "[11]" "$(out rr2 '[.results[] | select(.findings == null) | .role] | tojson')"
assert_contains "rr_schema_failure_logged" "inst1:role11 returned output that fails its schema" "$(cat "$WORK/rr2.err.txt")"

# A role with no prompt is recorded as missing without a launch. The other role still runs.
cat >"$WORK/rr4.json" <<'ARGS'
{"target": "9", "mode": "pr", "instances": 1, "active_roles": [1, 2], "role_prompts": {"1": "R1"}, "common_fragment": "C"}
ARGS
run_engine "$RR" "$WORK/rr4.json" rr4
assert_eq "rr_unprompted_role_null" "null:null" "$(out rr4 '.results[] | select(.role == 2) | "\(.findings):\(.tickets_examined)"')"
assert_eq "rr_unprompted_role_not_launched" "0" "$(leaves rr4 '[.[] | select(.stamp.role == "2")] | length')"
assert_eq "rr_prompted_role_ran" "r1-i1" "$(out rr4 '.results[] | select(.role == 1) | .findings[0].id')"
assert_contains "rr_unprompted_logged" "inst1 role2 has no prompt, recorded as missing" "$(cat "$WORK/rr4.err.txt")"

# A role that outlives role_timeout_s is a dead attempt, retried once, then null. Role 5 sleeps 5s.
cat >"$WORK/rr5.json" <<'ARGS'
{"target": "9", "mode": "pr", "instances": 1, "active_roles": [1, 5], "role_prompts": {"1": "R1", "5": "R5"},
 "common_fragment": "C", "role_timeout_s": 1}
ARGS
run_engine "$RR" "$WORK/rr5.json" rr5
assert_eq "rr_timed_out_role_null" "null" "$(out rr5 '.results[] | select(.role == 5) | .findings | tostring')"
assert_eq "rr_timed_out_role_attempted_twice" "2" "$(leaves rr5 '[.[] | select(.stamp.role == "5")] | length')"
assert_eq "rr_other_role_unaffected" "r1-i1" "$(out rr5 '.results[] | select(.role == 1) | .findings[0].id')"
assert_contains "rr_timeout_logged" "inst1:role5 timed out after 1s" "$(cat "$WORK/rr5.err.txt")"

# The non-fake path. agent() returns canned replies, role 2's without the required findings key.
cat >"$WORK/rr6.json" <<'ARGS'
{"target": "9", "mode": "pr", "instances": 1, "active_roles": [1, 2], "role_prompts": {"1": "R1", "2": "R2"}, "common_fragment": "C"}
ARGS
cat >"$WORK/rr6.replies.json" <<'REPLIES'
{"inst1:role1": {"findings": []}, "inst1:role2": {"tickets_examined": []}}
REPLIES
MELVIN_WORKFLOW_FAKE_LEAF='' GEMINI_RUNTIME_AGENT_REPLIES="$WORK/rr6.replies.json" python3 -I "$RUNTIME" "$RR" "$WORK/rr6.json" >"$WORK/rr6.out.json" 2>"$WORK/rr6.err.txt"
assert_eq "rr_real_path_good_role" "[]" "$(out rr6 '.results[] | select(.role == 1) | .findings | tojson')"
assert_eq "rr_real_path_bad_role_null" "null" "$(out rr6 '.results[] | select(.role == 2) | .findings | tostring')"
assert_contains "rr_real_path_schema_logged" "inst1:role2 returned output that fails its schema" "$(cat "$WORK/rr6.err.txt")"
assert_eq "rr_real_path_not_faked" "0" "$(grep -c 'leaves are faked' "$WORK/rr6.err.txt" || true)"

# The fake seam is ignored without MELVIN_WORKFLOW_TEST=1, so the real agent() path runs.
MELVIN_WORKFLOW_TEST='' GEMINI_RUNTIME_AGENT_REPLIES="$WORK/rr6.replies.json" python3 -I "$RUNTIME" "$RR" "$WORK/rr6.json" >"$WORK/rr6b.out.json" 2>"$WORK/rr6b.err.txt"
assert_contains "rr_fake_needs_test_flag" "MELVIN_WORKFLOW_FAKE_LEAF is set without MELVIN_WORKFLOW_TEST=1, ignoring it" "$(cat "$WORK/rr6b.err.txt")"
assert_eq "rr_fake_ignored_without_test_flag" "0" "$(grep -c 'leaves are faked' "$WORK/rr6b.err.txt" || true)"
assert_eq "rr_fake_ignored_real_path_ran" "[]" "$(out rr6b '.results[] | select(.role == 1) | .findings | tojson')"

# Role 6 returns role_agreement as 2.0, which JavaScript reads as an integer. A role_timeout_s that
# is not a number falls back to the default with a log line, and the run goes on.
cat >"$WORK/rr7.json" <<'ARGS'
{"target": "9", "mode": "pr", "instances": 1, "active_roles": [6], "role_prompts": {"6": "R6"}, "common_fragment": "C",
 "role_timeout_s": "soon"}
ARGS
run_engine "$RR" "$WORK/rr7.json" rr7
assert_eq "rr_integral_float_accepted" "r6" "$(out rr7 '.results[0].findings[0].id')"
assert_eq "rr_integral_float_one_attempt" "1" "$(leaves rr7 'length')"
assert_contains "rr_bad_timeout_logged" 'role_timeout_s="soon" is not a number, using the default 600s' "$(cat "$WORK/rr7.err.txt")"

# ---------------- work_on_validate.py ----------------
cat >"$WORK/wv1.json" <<'ARGS'
{"ticket": {"key": "ABC-1", "summary": "Tax applied twice"}, "repo": {"root": "/r", "branch_commits": "a", "missing_commits": "b", "missing_stat": "c"},
 "merged_prs": [], "open_prs": [], "related_tickets": [], "coverage_notes": "", "known": [],
 "telemetry": {"datadog": true}, "kind": "bug", "kind_because": "says bug"}
ARGS
run_engine "$WV" "$WORK/wv1.json" wv1
MELVIN_WORKFLOW_TEST='' python3 -I "$RUNTIME" "$WV" "$WORK/wv1.json" >"$WORK/wv1b.out.json" 2>"$WORK/wv1b.err.txt" || true
assert_contains "wv_fake_needs_test_flag" "MELVIN_WORKFLOW_FAKE_LEAF is set without MELVIN_WORKFLOW_TEST=1, ignoring it" "$(cat "$WORK/wv1b.err.txt")"
assert_eq "wv_fake_ignored_without_test_flag" "0" "$(grep -c 'leaves are faked' "$WORK/wv1b.err.txt" || true)"

assert_eq "wv_verdict" "valid" "$(out wv1 '.verdict.verdict')"
assert_eq "wv_probes_missing" '["lens:open-pr-overlap"]' "$(out wv1 '.probes_missing | tojson')"
assert_eq "wv_refuted_after_retry" '["tax applied twice"]' "$(out wv1 '[.refuted[].claim] | tojson')"
assert_eq "wv_duplicate_collapsed" '[{"claim":"tax applied twice","lens":"claim-audit"}]' "$(out wv1 '.refute_duplicates_collapsed | tojson')"
assert_eq "wv_telemetry_unavailable" '[{"source":"datadog","reason":"not connected"}]' "$(out wv1 '.telemetry_unavailable | tojson')"
assert_eq "wv_telemetry_probe_key" "datadog:telemetry" "$(out wv1 '.telemetry[0] | "\(.probeKey):\(.probeKind)"')"
assert_eq "wv_dismissal_contested" '["flag off"]' "$(out wv1 '[.dismissals_contested[].claim] | tojson')"
assert_eq "wv_triage_loe" '[{"agent":"fix-cost","loe":{"size":"S","because":"one file"}}]' "$(out wv1 '.triage_loe | tojson')"
assert_eq "wv_unearned_questions" '[{"from":"fix-cost","question":"which tier?"}]' "$(out wv1 '.unearned_questions | tojson')"
assert_eq "wv_critique_ran" "true" "$(out wv1 '.critique_ran')"
assert_eq "wv_standing_whys" "blast-radius:false:not-verdict-critical" "$(out wv1 '[.findings[] | "\(.lens):\(.refutationRan):\(.whyUnrefuted)"] | join(",")')"
assert_eq "wv_triage_standing" "fix-cost:argues-for-fixing,reachability:true" "$(out wv1 '[.triage[] | "\(.lens):\(.whyUnrefuted // .refutationRan)"] | join(",")')"
assert_eq "wv_contested_triage_flags" "true:true:false" "$(out wv1 '.triage[] | select(.lens == "reachability") | "\(.survived):\(.contested):\(.panelShort)"')"
assert_eq "wv_gate_coverage" '{"triage_agents_enabled":["reachability","fix-cost"],"triage_agents_that_returned_nothing":[],"dismissals_never_attacked":[],"dismissals_kept_without_a_full_challenge":[]}' "$(out wv1 '.gate_coverage | tojson')"
assert_eq "wv_coverage_gaps_keys" "completeness_critique_ran,critical_findings_never_refuted,dismissals_kept_without_a_full_challenge,dismissals_never_attacked,findings_kept_without_a_full_challenge,probes_that_returned_nothing,telemetry_unavailable,triage_agents_enabled,triage_agents_that_returned_nothing" "$(out wv1 '.coverage_gaps | keys | join(",")')"
assert_eq "wv_output_keys" "contested,coverage_gaps,critique_ran,dismissals_contested,dismissals_refuted,dismissals_unattacked,findings,gate_coverage,kept_unchallenged,probes_missing,refute_duplicates_collapsed,refuted,telemetry,telemetry_unavailable,triage,triage_loe,unearned_questions,unrefuted_critical,verdict" "$(out wv1 'keys | join(",")')"
assert_eq "wv_retry_launched" "1" "$(leaves wv1 '[.[] | select(.label == "refute-retry:alternative-explanation")] | length')"
assert_eq "wv_labels" "completeness-critic,gate-refute:alternative-explanation,gate-refute:evidence,lens:blast-radius,lens:claim-audit,lens:merged-delta,lens:open-pr-overlap,lens:reproduce,lens:solution-feasibility,lens:ticket-overlap,refute-retry:alternative-explanation,refute:alternative-explanation,refute:evidence,synthesize-verdict,telemetry:datadog,triage:fix-cost,triage:reachability" "$(leaves wv1 '[.[].label] | sort | join(",")')"
assert_eq "wv_telemetry_on_flash" "flash" "$(leaves wv1 '[.[] | select(.label | startswith("telemetry:")) | .model] | unique | join(",")')"
assert_eq "wv_rest_on_pro" "pro" "$(leaves wv1 '[.[] | select(.label | startswith("telemetry:") | not) | .model] | unique | join(",")')"
LENS_PROMPT="$(leaves wv1 '[.[] | select(.label == "lens:reproduce") | .prompt] | first')"
assert_contains "wv_lens_prompt_head" 'You are the "reproduce" lens validating a Jira ticket.' "$LENS_PROMPT"
assert_contains "wv_lens_prompt_ask" "$(head -3 "$DATA_ROOT/work-on-validate/lenses/reproduce.md")" "$LENS_PROMPT"
assert_contains "wv_lens_prompt_untrusted" "$(sed -n 2,4p "$DATA_ROOT/work-on-validate/untrusted.md")" "$LENS_PROMPT"
assert_contains "wv_skeptic_context_omits_logs" "<omitted: go to the locator instead>" "$(leaves wv1 '[.[] | select(.label == "refute:evidence") | .prompt] | first')"
assert_contains "wv_refuted_logged" "refuted by the full panel and dropped: tax applied twice" "$(cat "$WORK/wv1.err.txt")"

# Every prompt of a whole run is byte for byte the one Claude's script builds from the same args and
# the same leaf answers. That covers the Investigate dispatch, both refute passes, the retry, the
# critic and the synthesizer. The Claude script runs whole under node, wrapped in a function, with
# agent() calling the same fake leaf and logging to its own file.
{
  printf 'export async function main(args, agent, parallel, phase, log) {\n'
  sed 's/^export const meta = /const meta = /' "$WORKFLOWS_ROOT/work-on-validate.js"
  printf '\n}\n'
} >"$WORK/wvrun.mjs"
cat >"$WORK/wv_js_run.mjs" <<'JS'
import { readFileSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import { main } from './wvrun.mjs'
const args = JSON.parse(readFileSync(process.argv[2], 'utf8'))
const fake = process.env.MELVIN_WORKFLOW_FAKE_LEAF
const agent = async (prompt, opts) => {
  const r = spawnSync(fake, [opts.label, 'self', opts.model], { input: prompt })
  const text = r.stdout ? r.stdout.toString() : ''
  if (r.status !== 0 || !text.trim()) return null
  try {
    return JSON.parse(text)
  } catch {
    return null
  }
}
const parallel = (thunks) => Promise.all(thunks.map((t) => t()))
await main(args, agent, parallel, () => {}, () => {})
JS
# wv_same_prompts <name> runs the Claude script on <name>.json and compares every leaf prompt.
wv_same_prompts() {
  FAKE_LEAF_LOG="$WORK/$1.js.leaves.jsonl" node "$WORK/wv_js_run.mjs" "$WORK/$1.json"
  jq -s -c 'map({label, prompt}) | sort_by(.label)' "$WORK/$1.leaves.jsonl" >"$WORK/$1.py.prompts.json"
  jq -s -c 'map({label, prompt}) | sort_by(.label)' "$WORK/$1.js.leaves.jsonl" >"$WORK/$1.js.prompts.json"
  assert_eq "$1_labels_equal_claude_labels" "$(jq -r '[.[].label] | join(",")' "$WORK/$1.js.prompts.json")" "$(jq -r '[.[].label] | join(",")' "$WORK/$1.py.prompts.json")"
  assert_eq "$1_prompts_equal_claude_prompts" "0" "$(jq -n --slurpfile a "$WORK/$1.py.prompts.json" --slurpfile b "$WORK/$1.js.prompts.json" '[range($a[0] | length) as $i | select($a[0][$i] != $b[0][$i])] | length')"
}
wv_same_prompts wv1

# A take-over run on a security ticket. The take-over section reaches the lenses, the skeptics, the
# critic, the triage agents and the synthesizer, and every prompt still equals Claude's.
cat >"$WORK/wv2.json" <<'ARGS'
{"ticket": {"key": "ABC-2", "summary": "Token logged in plain text"}, "repo": {"root": "/r", "branch_commits": "a", "missing_commits": "b", "missing_stat": "c"},
 "merged_prs": [], "open_prs": [{"number": 77}], "related_tickets": [], "coverage_notes": "", "known": [],
 "telemetry": {"amplitude": true}, "kind": "security", "kind_because": "says security",
 "takeover": {"baseline": "origin/main~3", "pr": 77}}
ARGS
run_engine "$WV" "$WORK/wv2.json" wv2
assert_eq "wv2_verdict" "valid" "$(out wv2 '.verdict.verdict')"
assert_contains "wv2_takeover_in_lens_prompt" "origin/main~3" "$(leaves wv2 '[.[] | select(.label == "lens:reproduce") | .prompt] | first')"
assert_contains "wv2_takeover_in_synth_prompt" "origin/main~3" "$(leaves wv2 '[.[] | select(.label == "synthesize-verdict") | .prompt] | first')"
wv_same_prompts wv2

# Nothing verdict-critical and no triage agent, so both refute passes are empty and start no skeptic.
# ticket-overlap sleeps past agent_timeout_s, and merged-delta's finding breaks FINDING_ITEM. Each is
# null alone, and the run finishes.
cat >"$WORK/wv3.json" <<'ARGS'
{"ticket": {"key": "ABC-3", "summary": "NO_CRITICAL SLOW_LENS"}, "repo": {"root": "/r"}, "merged_prs": [], "open_prs": [],
 "related_tickets": [], "coverage_notes": "", "known": [], "telemetry": {}, "kind": "feature", "kind_because": "k",
 "agent_timeout_s": 1}
ARGS
run_engine "$WV" "$WORK/wv3.json" wv3
assert_eq "wv3_no_skeptics" "0" "$(leaves wv3 '[.[] | select(.label | test("refute"))] | length')"
assert_eq "wv3_tallies_empty" "[]:[]:[]" "$(out wv3 '"\(.refuted | tojson):\(.contested | tojson):\(.dismissals_refuted | tojson)"')"
assert_eq "wv3_probes_missing" '["lens:merged-delta","lens:open-pr-overlap","lens:ticket-overlap"]' "$(out wv3 '.probes_missing | tojson')"
assert_contains "wv3_timeout_logged" "lens:ticket-overlap timed out after 1s" "$(cat "$WORK/wv3.err.txt")"
assert_contains "wv3_schema_logged" "lens:merged-delta returned output that fails its schema" "$(cat "$WORK/wv3.err.txt")"
assert_eq "wv3_critic_and_synth_ran" "true:valid" "$(out wv3 '"\(.critique_ran):\(.verdict.verdict)"')"

# A ballot with no finding_id breaks REFUTE_BATCH_SCHEMA. That angle reads as dead and is retried.
jq '.ticket.summary = "BAD_BALLOT"' "$WORK/wv1.json" >"$WORK/wv4.json"
run_engine "$WV" "$WORK/wv4.json" wv4
assert_contains "wv4_bad_ballot_logged" "refute:evidence returned output that fails its schema" "$(cat "$WORK/wv4.err.txt")"
assert_eq "wv4_bad_angle_retried" "1" "$(leaves wv4 '[.[] | select(.label == "refute-retry:evidence")] | length')"
assert_eq "wv4_verdict" "valid" "$(out wv4 '.verdict.verdict')"

# The refute-retry fake returns finding_id and confidence as integral floats. They pass the schema
# and map back to the original finding, so wv1's kill above needed them.
assert_eq "wv_integral_float_ballots_accepted" "0" "$(grep -c 'refute-retry.*fails its schema' "$WORK/wv1.err.txt" || true)"

# An agent_timeout_s that is not a number falls back to the default with a log line.
jq '.agent_timeout_s = "slow"' "$WORK/wv1.json" >"$WORK/wv5.json"
run_engine "$WV" "$WORK/wv5.json" wv5
assert_contains "wv5_bad_timeout_logged" 'agent_timeout_s="slow" is not a number, using the default 900s' "$(cat "$WORK/wv5.err.txt")"
assert_eq "wv5_verdict" "valid" "$(out wv5 '.verdict.verdict')"

# ---------------- the deny hook lets both engines run ----------------
# The hook reads a run_workflow ScriptPath's file, so an engine that named a fan-out skill would be
# denied at launch. Silence is an allow.
for engine in "$RR" "$WV"; do
  jq -nc --arg p "$engine" '{conversationId: "s1", cwd: "/tmp", toolCall: {name: "run_workflow", args: {ScriptPath: $p}}}' >"$WORK/hook.json"
  python3 -I "$SCRIPT_DIR/shared_config/.agents/hooks/deny-review-in-workflow.py" --agent gemini <"$WORK/hook.json" >"$WORK/hook.out"
  assert_eq "deny_hook_allows_$(basename "$engine")" "" "$(cat "$WORK/hook.out")"
done

# ---------------- the reducer ----------------
# The JS side runs the PROBE block of tests/work_on_validation_test.sh as written, against the
# reducers cut out of the Claude script. The Python side runs the same cases in
# tests/gemini_reducer_cases.py. The expected values are that test's own assert_eq lines.
JS_TEST="$SCRIPT_DIR/tests/work_on_validation_test.sh"
{
  awk '/^const REFUTE_PRIORITY = \[/,/^\]$/' "$WORKFLOWS_ROOT/work-on-validate.js"
  for fn in roundRobin selectForRefutation composeStanding tallyVotes orderGateFindings composeGateStanding; do
    awk "/^function $fn\\(/,/^}\$/" "$WORKFLOWS_ROOT/work-on-validate.js"
  done
  awk '/^cat >>"\$WORK\/tally.mjs" <<.PROBE.$/ {on = 1; next} /^PROBE$/ {on = 0} on' "$JS_TEST"
} >"$WORK/tally.mjs"
for fn in tallyVotes orderGateFindings composeGateStanding; do
  assert_contains "js_${fn}_extracted" "function $fn" "$(cat "$WORK/tally.mjs")"
done
assert_contains "js_probe_extracted" "console.log('gate_orphan_why=' " "$(cat "$WORK/tally.mjs")"
node "$WORK/tally.mjs" >"$WORK/js_reducer.txt"
python3 -I "$SCRIPT_DIR/tests/gemini_reducer_cases.py" "$WV" "$DATA_ROOT/work-on-validate/constants.json" >"$WORK/py_reducer.txt"

if ! cmp -s "$WORK/js_reducer.txt" "$WORK/py_reducer.txt"; then
  diff "$WORK/js_reducer.txt" "$WORK/py_reducer.txt" >&2 || true
fi
assert_eq "py_reducer_matches_js" "$(cat "$WORK/js_reducer.txt")" "$(cat "$WORK/py_reducer.txt")"
assert_eq "reducer_case_count" "49" "$(wc -l <"$WORK/py_reducer.txt" | tr -d ' ')"

# Each `assert_eq "<name>" "<expected>" "$(result <key>)"` of the JS test becomes a key=expected
# line, with backslash-continued asserts joined first, and every one must be in the Python output.
awk '/\\$/ {sub(/\\$/, ""); buf = buf $0; next} {print buf $0; buf = ""}' "$JS_TEST" |
  sed -nE 's/^assert_eq "[^"]*" +"([^"]*)" +"\$\(result ([a-z_]+)\)"$/\2=\1/p' >"$WORK/js_expected.txt"
assert_eq "js_expected_count" "49" "$(wc -l <"$WORK/js_expected.txt" | tr -d ' ')"
assert_eq "py_reducer_meets_js_expected" "" "$(grep -vxF -f "$WORK/py_reducer.txt" "$WORK/js_expected.txt" || true)"

echo "gemini_workflows_test: ok"
