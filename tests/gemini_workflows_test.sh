#!/usr/bin/env bash
# Contract tests for the Gemini run_workflow engines in shared_config/.gemini/workflows.
#
# Each engine runs under tests/gemini_workflow_runtime.py, which injects the globals the
# Antigravity runtime gives a script. Every leaf goes through MELVIN_WORKFLOW_FAKE_LEAF, a script
# that reads the prompt on stdin, takes the label, leaf type and model as arguments, and prints
# JSON. The fake below logs each call and answers from the label and the prompt's stamp.
#
# The reducer half runs the tallyVotes cases of tests/work_on_validation_test.sh through the
# Python reducer and through the JS one cut out of the Claude script, and requires the same lines.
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
    out = {"findings": [{"id": f"r{role}-i{stamp['inst']}", "title": "t", "file": "a.go", "line_range": "1-2",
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
    findings = []
    if key in ("reproduce", "claim-audit"):
        findings = [dict(crit)]
    if key == "blast-radius":
        findings = [{"claim": "two callers", "status": "confirmed", "locator": "a.ts:1", "verdict_critical": False, "reasoning": "r"}]
    emit({"lens": key, "findings": findings, "questions": []})
if kind == "telemetry":
    emit({"source": key, "available": False, "unavailable_reason": "not connected", "findings": [], "questions": []})
if kind == "triage":
    if key == "reachability":
        emit({"agent": key, "findings": [{"claim": "flag off", "status": "confirmed", "locator": "f.ts:1", "gate_critical": True, "reasoning": "r"}], "questions": []})
    emit({"agent": key, "loe": {"size": "S", "because": "one file"},
          "findings": [{"claim": "cheap", "status": "confirmed", "locator": "g.ts:2", "gate_critical": False, "reasoning": "r"}],
          "questions": [{"question": "which tier?", "blocking": False, "why": "w", "options": [], "searched": []}]})
if kind == "refute":
    if key == "alternative-explanation":
        sys.exit(0)
    emit({"ballots": [{"finding_id": i, "refuted": True, "confidence": 90, "reasoning": "r"} for i in ids]})
if kind == "refute-retry":
    emit({"ballots": [{"finding_id": i, "refuted": True, "confidence": 90, "reasoning": "r"} for i in ids]})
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

# ---------------- work_on_validate.py ----------------
cat >"$WORK/wv1.json" <<'ARGS'
{"ticket": {"key": "ABC-1", "summary": "Tax applied twice"}, "repo": {"root": "/r", "branch_commits": "a", "missing_commits": "b", "missing_stat": "c"},
 "merged_prs": [], "open_prs": [], "related_tickets": [], "coverage_notes": "", "known": [],
 "telemetry": {"datadog": true}, "kind": "bug", "kind_because": "says bug"}
ARGS
run_engine "$WV" "$WORK/wv1.json" wv1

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

# Every Investigate prompt is byte for byte the one Claude's dispatch builds from the same args.
{
  printf 'export function load(args, agent) {\nconst parallel = (thunks) => thunks\n'
  awk '/^const MAX_REFUTED = /,/^phase\(.Investigate.\)$/' "$WORKFLOWS_ROOT/work-on-validate.js" | sed '$d'
  awk '/^const probes = \[$/,/^\]$/' "$WORKFLOWS_ROOT/work-on-validate.js"
  awk '/^const raw = await parallel\($/,/^\)$/' "$WORKFLOWS_ROOT/work-on-validate.js" | sed 's/^const raw = await parallel($/const raw = parallel(/'
  printf 'return { probes, raw }\n}\n'
} >"$WORK/wv.mjs"
cat >"$WORK/wv_prompts.mjs" <<'JS'
import { readFileSync, writeFileSync } from 'node:fs'
import { load } from './wv.mjs'
const work = process.argv[2]
const args = JSON.parse(readFileSync(`${work}/wv1.json`, 'utf8'))
const M = load(args, (prompt) => ({ prompt }))
const rows = readFileSync(`${work}/wv1.leaves.jsonl`, 'utf8').trim().split('\n').map((l) => JSON.parse(l))
const want = new Map(M.probes.map((p, i) => [`${p.kind}:${p.key}`, M.raw[i]().prompt]))
let compared = 0
let bad = 0
for (const r of rows) {
  if (!want.has(r.label)) continue
  compared += 1
  if (r.prompt !== want.get(r.label)) bad += 1
}
writeFileSync(`${work}/wv_prompt_check.txt`, `${compared}:${bad}`)
JS
node "$WORK/wv_prompts.mjs" "$WORK"
assert_eq "wv_investigate_prompts_equal_claude_prompts" "10:0" "$(cat "$WORK/wv_prompt_check.txt")"

# ---------------- the deny hook lets both engines run ----------------
# The hook reads a run_workflow ScriptPath's file, so an engine that named a fan-out skill would be
# denied at launch. Silence is an allow.
for engine in "$RR" "$WV"; do
  jq -nc --arg p "$engine" '{conversationId: "s1", cwd: "/tmp", toolCall: {name: "run_workflow", args: {ScriptPath: $p}}}' >"$WORK/hook.json"
  python3 -I "$SCRIPT_DIR/shared_config/.agents/hooks/deny-review-in-workflow.py" --agent gemini <"$WORK/hook.json" >"$WORK/hook.out"
  assert_eq "deny_hook_allows_$(basename "$engine")" "" "$(cat "$WORK/hook.out")"
done

# ---------------- the reducer ----------------
{
  awk '/^const REFUTE_PRIORITY = \[/,/^\]$/' "$WORKFLOWS_ROOT/work-on-validate.js"
  awk '/^function roundRobin\(/,/^}$/' "$WORKFLOWS_ROOT/work-on-validate.js"
  awk '/^function selectForRefutation\(/,/^}$/' "$WORKFLOWS_ROOT/work-on-validate.js"
  awk '/^function composeStanding\(/,/^}$/' "$WORKFLOWS_ROOT/work-on-validate.js"
  awk '/^function tallyVotes\(/,/^}$/' "$WORKFLOWS_ROOT/work-on-validate.js"
} >"$WORK/tally.mjs"
assert_contains "js_tally_extracted" "function tallyVotes" "$(cat "$WORK/tally.mjs")"
cat >>"$WORK/tally.mjs" <<'PROBE'

const f = { claim: 'c', verdict_critical: true }
const kill = { refuted: true }
const keep = { refuted: false }
const out = (votes, panel) => {
  const r = tallyVotes(f, votes, panel)
  return [r.survived, r.contested, r.panelShort, r.refutationRan].join(',')
}
console.log('both_refute=' + out([kill, kill], 2))
console.log('both_keep=' + out([keep, keep], 2))
console.log('split=' + out([kill, keep], 2))
console.log('split_reversed=' + out([keep, kill], 2))
console.log('one_dead_refutes=' + out([null, kill], 2))
console.log('one_dead_keeps=' + out([keep, null], 2))
console.log('both_dead=' + out([null, null], 2))
console.log('claim_preserved=' + tallyVotes(f, [keep, keep], 2).claim)
console.log('votes_exclude_null=' + tallyVotes(f, [null, keep], 2).votes.length)
const dunno = { refuted: true, undecided: true }
console.log('both_undecided=' + out([dunno, dunno], 2))
console.log('one_undecided_one_kill=' + out([dunno, kill], 2))
console.log('undecided_not_in_votes=' + tallyVotes(f, [dunno, keep], 2).votes.length)
console.log('dead_panel_why=' + tallyVotes(f, [null, null], 2).whyUnrefuted)
console.log('live_panel_why=' + (tallyVotes(f, [keep, keep], 2).whyUnrefuted === undefined))
const c = (lens, claim, locator, status = 'confirmed') => ({ lens, claim, locator, status, verdict_critical: true })
const sel = (arr, cap) => {
  const r = selectForRefutation(arr, cap)
  return [r.selected.map((x) => x.lens + ':' + x.claim).join('|'), r.deferred.map((x) => x.lens + ':' + x.claim).join('|'), r.duplicates.length]
}
const dup = sel([
  c('reproduce', 'tax applied twice', 'tax.ts:88'),
  c('claim-audit', 'TAX APPLIED TWICE', ' tax.ts:88 '),
  c('solution-feasibility', 'tax applied twice', 'tax.ts:88'),
  c('datadog', 'stopped when 812 merged', 'query:1'),
], 4)
console.log('dup_picked=' + dup[0])
console.log('dup_count=' + dup[2])
const floor = sel([
  c('blast-radius', 'a', 'l1'),
  c('solution-feasibility', 'b', 'l2'),
  c('claim-audit', 'c', 'l3'),
  c('reproduce', 'd', 'l4'),
  c('merged-delta', 'e', 'l5'),
  c('open-pr-overlap', 'f', 'l6'),
  c('ticket-overlap', 'g', 'l7'),
  c('amplitude', 'h', 'l8'),
  c('datadog', 'i', 'l9'),
], 6)
console.log('floor_picked=' + floor[0])
console.log('floor_deferred=' + floor[1])
const contra = selectForRefutation([
  c('reproduce', 'tax applied twice', 'tax.ts:88', 'confirmed'),
  c('claim-audit', 'tax applied twice', 'tax.ts:88', 'refuted'),
], 6)
console.log('contra_kept=' + contra.selected.length)
console.log('contra_dupes=' + contra.duplicates.length)
console.log('contra_flagged=' + (contra.selected[0].contradicted_by || []).map((x) => x.lens + ':' + x.status).join(','))
console.log('contra_not_agreement=' + (contra.selected[0].also_reported_by === undefined))
const dupA = c('reproduce', 'same claim', 'same:1')
const dupB = c('claim-audit', 'same claim', 'same:1')
const allF = [dupA, dupB]
const picked = selectForRefutation(allF, 6)
const refuted = picked.selected.map((x) => tallyVotes(x, [kill, kill], 2))
console.log('standing_after_refuted_dup=' + composeStanding(allF, picked.selected, picked.duplicates, refuted, []).length)
const survived = picked.selected.map((x) => tallyVotes(x, [keep, keep], 2))
console.log('standing_after_survived_dup=' + composeStanding(allF, picked.selected, picked.duplicates, survived, []).length)
PROBE
node "$WORK/tally.mjs" >"$WORK/js_reducer.txt"
python3 -I "$SCRIPT_DIR/tests/gemini_reducer_cases.py" "$WV" "$DATA_ROOT/work-on-validate/constants.json" >"$WORK/py_reducer.txt"

if ! cmp -s "$WORK/js_reducer.txt" "$WORK/py_reducer.txt"; then
  diff "$WORK/js_reducer.txt" "$WORK/py_reducer.txt" >&2 || true
fi
assert_eq "py_reducer_matches_js" "$(cat "$WORK/js_reducer.txt")" "$(cat "$WORK/py_reducer.txt")"

# The expected values of tests/work_on_validation_test.sh, so the shared lines are pinned too.
result() { grep "^$1=" "$WORK/py_reducer.txt" | cut -d= -f2-; }
assert_eq "both_refute_kills" "false,false,false,true" "$(result both_refute)"
assert_eq "both_keep_survives" "true,false,false,true" "$(result both_keep)"
assert_eq "split_is_contested" "true,true,false,true" "$(result split)"
assert_eq "split_order_agnostic" "true,true,false,true" "$(result split_reversed)"
assert_eq "one_dead_refutes_survives" "true,false,true,true" "$(result one_dead_refutes)"
assert_eq "one_dead_keeps_survives" "true,false,true,true" "$(result one_dead_keeps)"
assert_eq "both_dead_survives_unchallenged" "true,false,true,false" "$(result both_dead)"
assert_eq "claim_preserved" "c" "$(result claim_preserved)"
assert_eq "votes_exclude_null" "1" "$(result votes_exclude_null)"
assert_eq "both_undecided_survives" "true,false,true,false" "$(result both_undecided)"
assert_eq "one_undecided_cannot_be_outvoted" "true,false,true,true" "$(result one_undecided_one_kill)"
assert_eq "undecided_excluded_from_votes" "1" "$(result undecided_not_in_votes)"
assert_eq "dead_panel_has_reason" "panel-failed" "$(result dead_panel_why)"
assert_eq "live_panel_has_no_reason" "true" "$(result live_panel_why)"
assert_eq "dup_collapses_to_one_slot" "datadog:stopped when 812 merged|reproduce:tax applied twice" "$(result dup_picked)"
assert_eq "dup_counted" "2" "$(result dup_count)"
assert_eq "all_six_flippers_refuted" "datadog:i|amplitude:h|ticket-overlap:g|open-pr-overlap:f|merged-delta:e|reproduce:d" "$(result floor_picked)"
assert_eq "only_non_flippers_deferred" "claim-audit:c|solution-feasibility:b|blast-radius:a" "$(result floor_deferred)"
assert_eq "contradiction_both_survive" "2" "$(result contra_kept)"
assert_eq "contradiction_not_deduped" "0" "$(result contra_dupes)"
assert_eq "contradiction_flagged" "claim-audit:refuted" "$(result contra_flagged)"
assert_eq "contradiction_not_agreement" "true" "$(result contra_not_agreement)"
assert_eq "refuted_dup_not_revived" "0" "$(result standing_after_refuted_dup)"
assert_eq "survived_dup_appears_once" "1" "$(result standing_after_survived_dup)"

echo "gemini_workflows_test: ok"
