#!/usr/bin/env bash
# Contract tests for the Codex workflow engines in shared_config/.codex/workflows.
#
# Each engine runs through run.mjs. Most leaves go through MELVIN_WORKFLOW_FAKE_LEAF, a script that
# reads the prompt on stdin, takes the label, leaf type, model and effort as arguments, and prints
# JSON. The fake below logs each call and answers from the label and the prompt's stamp. The real
# launcher is exercised with a fake `codex` executable first on PATH, which records its argv and
# writes the final message the way codex exec does.
#
# The prompts of both engines are compared with the Claude scripts run under node, fed by the same
# fake. The reducer half runs the PROBE cases of tests/work_on_validation_test.sh against the Codex
# engine's exports and the Claude reducers, and requires the same lines and that test's values.
#
# Roots (env overrides):
#   ENGINES_ROOT    the Codex engines (default shared_config/.codex/workflows)
#   WORKFLOWS_ROOT  the Claude scripts (default shared_config/claude_new/workflows)
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck source=tests/test_helpers.sh
source "$SCRIPT_DIR/tests/test_helpers.sh"

ENGINES_ROOT="${ENGINES_ROOT:-$SCRIPT_DIR/shared_config/.codex/workflows}"
WORKFLOWS_ROOT="${WORKFLOWS_ROOT:-$SCRIPT_DIR/shared_config/claude_new/workflows}"
DATA_ROOT="$SCRIPT_DIR/shared_config/.agents/workflows"
AGENTS_DIR="$SCRIPT_DIR/shared_config/.codex/agents"
# mktemp, because this directory holds the fake leaf and the fake codex the engines execute. A fixed
# path could be pre-created or have its scripts swapped by another local user before they run.
WORK="$(mktemp -d /tmp/codex_workflows_test.XXXXXX)"
trap 'rm -rf "$WORK"' EXIT

RUN="$ENGINES_ROOT/run.mjs"
for f in run.mjs runtime.mjs review-roles.mjs work-on-validate.mjs; do
  if [[ ! -f "$ENGINES_ROOT/$f" ]]; then
    echo "missing engine file $ENGINES_ROOT/$f" >&2
    exit 1
  fi
done

cat >"$WORK/fake_leaf.py" <<'FAKE'
#!/usr/bin/env -S python3 -I
"""Fake leaf. argv is label, leaf type, model and effort. The prompt is on stdin.

The Gemini engines pass no effort, which lets the cross-engine check run them on this fake too.
"""
import json
import os
import re
import subprocess
import sys
import time

label, leaf_type, model = sys.argv[1], sys.argv[2], sys.argv[3]
effort = sys.argv[4] if len(sys.argv) > 4 else None
prompt = sys.stdin.read()
first = prompt.split("\n", 1)[0]
stamp = dict(re.findall(r"(\w+)=(\S*)", first)) if first.startswith("<!-- review-roles ") else {}
started = time.time()
with open(os.environ["FAKE_LEAF_LOG"], "a", encoding="utf-8") as fh:
    fh.write(json.dumps({"label": label, "leaf_type": leaf_type, "model": model, "effort": effort, "first_line": first,
                         "stamp": stamp, "prompt": prompt, "leaf_env": os.environ.get("MELVIN_CODEX_LEAF")}) + "\n")
ids = [int(x) for x in re.findall(r"^### finding_id (\d+)$", prompt, re.M)]


def emit(obj):
    print(json.dumps(obj))
    sys.exit(0)


def finding(fid, agreement=1):
    return {"id": fid, "title": "t", "file": "a.go", "line_range": "1-2", "severity": "minor", "category": "bug",
            "description": "d", "suggested_fix": "s", "confidence": None, "role_agreement": agreement}


if stamp:
    role, attempt = int(stamp["role"]), int(stamp["attempt"])
    if stamp["target"] == "conc":
        time.sleep(0.5)
        with open(os.environ["FAKE_TIMES"], "a", encoding="utf-8") as fh:
            fh.write(json.dumps({"start": started, "end": time.time()}) + "\n")
        emit({"findings": []})
    if role == 7 or (role == 3 and attempt == 1):
        sys.exit(0)
    if role == 11:
        emit({"findings": [{"id": 1}]})
    if role == 5:
        # A helper in the leaf's process group. The timeout must kill it with the leaf.
        helper = subprocess.Popen(["sleep", "30"])
        with open(os.environ["FAKE_HELPERS"], "a", encoding="utf-8") as fh:
            fh.write(f"{helper.pid}\n")
        time.sleep(5)
    if role == 8 and stamp["target"] == "linger":
        # A helper that keeps the leaf's stdout open after the leaf exits with a good answer.
        helper = subprocess.Popen(["sleep", "30"])
        with open(os.environ["FAKE_HELPERS"], "a", encoding="utf-8") as fh:
            fh.write(f"{helper.pid}\n")
        print(json.dumps({"findings": [finding("r8")]}), flush=True)
        os._exit(0)
    if role == 6:
        emit({"findings": [finding("r6", 2.0)]})
    out = {"findings": [finding(f"r{role}-i{stamp['inst']}")]}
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
        findings = [{"claim": "flag off", "status": "confirmed", "locator": "f.ts:1", "gate_critical": True, "reasoning": "r"}]
        if "TWO_DISMISSALS" in prompt:
            findings.append({"claim": "no callers", "status": "confirmed", "locator": "f.ts:9", "gate_critical": True, "reasoning": "r"})
        emit({"agent": key, "findings": findings, "questions": []})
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
    if key == "evidence" and "TWO_DISMISSALS" in prompt:
        # Only the first dismissal gets a ballot, so the angle is short and retried for the second.
        emit({"ballots": [{"finding_id": 0, "refuted": False, "confidence": 60, "reasoning": "r"}]})
    emit({"ballots": [{"finding_id": i, "refuted": key == "alternative-explanation", "confidence": 60, "reasoning": "r"} for i in ids]})
if kind == "gate-refute-retry":
    emit({"ballots": [{"finding_id": i, "refuted": False, "confidence": 60, "reasoning": "r"} for i in ids]})
if label == "completeness-critic":
    emit({"lens": "completeness-critic", "findings": [], "questions": [{"question": "q2", "blocking": False, "why": "w", "options": [], "searched": ["rg x"]}]})
if label == "synthesize-verdict":
    emit({"verdict": "valid", "rationale": "r", "evidence": [], "coverage_gaps": [], "blocking_questions": [], "open_questions": []})
sys.exit(3)
FAKE
chmod +x "$WORK/fake_leaf.py"
export MELVIN_WORKFLOW_FAKE_LEAF="$WORK/fake_leaf.py"
export MELVIN_WORKFLOW_TEST=1
export FAKE_TIMES="$WORK/times.jsonl"
export FAKE_HELPERS="$WORK/helpers.txt"
: >"$FAKE_TIMES"
: >"$FAKE_HELPERS"

# run_engine <batch> <args json file> <name> runs one engine alone and keeps its output, stderr and
# leaf log under WORK.
run_engine() {
  export FAKE_LEAF_LOG="$WORK/$3.leaves.jsonl"
  : >"$FAKE_LEAF_LOG"
  node "$RUN" "$1" --args "$2" --out "$WORK/$3.out.json" 2>"$WORK/$3.err.txt"
}
leaves() { jq -s -r "$2" "$WORK/$1.leaves.jsonl"; }
out() { jq -r "$2" "$WORK/$1.out.json"; }

# The dir a caller fills for roles 4 and 10. WORK sits under /tmp, which the engine requires.
PREFETCH="$WORK/prefetch"
mkdir "$PREFETCH"
PREFETCH_REAL="$(cd "$PREFETCH" && pwd -P)"
# with_prefetch <args json file> sets prefetch_dir in that file.
with_prefetch() {
  jq --arg d "$PREFETCH" '.prefetch_dir = $d' "$1" >"$1.tmp"
  mv "$1.tmp" "$1"
}

# ---------------- run.mjs ----------------
echo '{}' >"$WORK/empty.json"
set +e
node "$RUN" review-roles --args "$WORK/empty.json" 2>"$WORK/usage.err.txt"
usage_rc=$?
MELVIN_CODEX_LEAF=1 node "$RUN" review-roles --args "$WORK/empty.json" --out "$WORK/nested.json" 2>"$WORK/nested.err.txt"
nested_rc=$?
set -e
assert_eq "run_usage_exit" "1" "$usage_rc"
assert_contains "run_usage_line" "usage: node run.mjs <review-roles|work-on-validate> --args <json-file> --out <json-file>" "$(cat "$WORK/usage.err.txt")"
assert_eq "run_refuses_inside_leaf" "1" "$nested_rc"
assert_contains "run_refuses_inside_leaf_logged" "a leaf never starts a batch" "$(cat "$WORK/nested.err.txt")"
assert_eq "run_refuses_inside_leaf_no_output" "no" "$([[ -e "$WORK/nested.json" ]] && echo yes || echo no)"

# ---------------- review-roles ----------------
cat >"$WORK/rr1.json" <<'ARGS'
{"target": "4242", "mode": "pr", "instances": 2, "active_roles": [1, 3, 7, 10], "tag": "iter2",
 "role_prompts": {"1": "ROLE 1 PROMPT", "3": "ROLE 3 PROMPT", "7": "ROLE 7 PROMPT", "10": "ROLE 10 PROMPT"},
 "common_fragment": "COMMON FRAGMENT", "instance_models": {"2": "gpt-other"}}
ARGS
with_prefetch "$WORK/rr1.json"
run_engine review-roles "$WORK/rr1.json" rr1

assert_eq "rr_eight_results" "8" "$(out rr1 '.results | length')"
assert_eq "rr_instances" "2" "$(out rr1 '.instances')"
assert_eq "rr_roles_by_instance" '{"1":[1,3,7,10],"2":[1,3,7,10]}' "$(out rr1 '.roles_by_instance | tojson')"
assert_eq "rr_output_keys" "instances,results,roles_by_instance,usage" "$(out rr1 'keys | join(",")')"
assert_eq "rr_result_keys" "findings,instance,role,tickets_examined" "$(out rr1 '[.results[] | keys | join(",")] | unique | join("|")')"
assert_eq "rr_role3_has_findings" "r3-i1,r3-i2" "$(out rr1 '[.results[] | select(.role == 3) | .findings[0].id] | join(",")')"
assert_eq "rr_role3_attempted_twice" "1,1,2,2" "$(leaves rr1 '[.[] | select(.stamp.role == "3") | .stamp.attempt] | sort | join(",")')"
assert_eq "rr_role7_null" "null,null" "$(out rr1 '[.results[] | select(.role == 7) | .findings | tostring] | join(",")')"
assert_eq "rr_role7_tickets_null" "null,null" "$(out rr1 '[.results[] | select(.role == 7) | .tickets_examined | tostring] | join(",")')"
assert_eq "rr_role7_attempted_twice_per_instance" "4" "$(leaves rr1 '[.[] | select(.stamp.role == "7")] | length')"
assert_eq "rr_role10_tickets" "ABC-1" "$(out rr1 '[.results[] | select(.role == 10) | .tickets_examined[0].id] | unique | join(",")')"
assert_eq "rr_role1_tickets_null" "null" "$(out rr1 '[.results[] | select(.role == 1) | .tickets_examined | tostring] | unique | join(",")')"
assert_eq "rr_leaf_count" "12" "$(leaves rr1 'length')"
assert_eq "rr_usage_row_per_attempt" "12" "$(out rr1 '.usage | length')"
assert_eq "rr_usage_rows_name_the_attempt" "1:iter2:false,2:iter2:true" "$(out rr1 '[.usage[] | select(.inst == 1 and .role == 3) | "\(.attempt):\(.tag):\(.complete)"] | join(",")')"
assert_eq "rr_role10_mcp_leaf" "in-depth-review-role" "$(leaves rr1 '[.[] | select(.stamp.role == "10") | .leaf_type] | unique | join(",")')"
assert_eq "rr_lite_leaf" "in-depth-review-role-lite" "$(leaves rr1 '[.[] | select(.stamp.role != "10") | .leaf_type] | unique | join(",")')"
assert_eq "rr_default_model_from_toml" "gpt-6.2-sol" "$(leaves rr1 '[.[] | select(.stamp.inst == "1") | .model] | unique | join(",")')"
assert_eq "rr_instance_model_override" "gpt-other" "$(leaves rr1 '[.[] | select(.stamp.inst == "2") | .model] | unique | join(",")')"
assert_eq "rr_effort_from_toml" "medium" "$(leaves rr1 '[.[].effort] | unique | join(",")')"
assert_eq "rr_leaf_env_marked" "1" "$(leaves rr1 '[.[].leaf_env] | unique | join(",")')"
assert_eq "rr_label" "inst1:role3" "$(leaves rr1 '[.[] | select(.stamp.role == "3" and .stamp.inst == "1") | .label] | unique | join(",")')"
assert_eq "rr_every_prompt_starts_with_stamp" "0" "$(leaves rr1 '[.[] | select(.first_line != "<!-- review-roles inst=\(.stamp.inst) role=\(.stamp.role) attempt=\(.stamp.attempt) tag=iter2 target=4242 -->")] | length')"
assert_eq "rr_stamp_shape" "<!-- review-roles inst=1 role=1 attempt=1 tag=iter2 target=4242 -->" "$(leaves rr1 '[.[] | select(.stamp.role == "1" and .stamp.inst == "1") | .first_line] | first')"
P1="$(leaves rr1 '[.[] | select(.stamp.role == "1" and .stamp.inst == "1") | .prompt] | first')"
P10="$(leaves rr1 '[.[] | select(.stamp.role == "10" and .stamp.inst == "1") | .prompt] | first')"
assert_contains "rr_lite_persona_in_prompt" "This role needs no MCP server." "$P1"
assert_contains "rr_common_fragment_in_prompt" "COMMON FRAGMENT" "$P1"
assert_contains "rr_role_prompt_in_prompt" "ROLE 10 PROMPT" "$P10"
assert_contains "rr_mcp_prompt_names_prefetch" "PREFETCHED CONTEXT: $PREFETCH_REAL" "$P10"
assert_eq "rr_lite_prompt_no_prefetch" "no" "$([[ "$P1" == *'PREFETCHED CONTEXT'* ]] && echo yes || echo no)"
assert_contains "rr_target_section" "4242 (pr mode). You are instance 1 of 2. Other instances" "$P1"
assert_contains "rr_missing_logged" "role(s) missing after retry: inst1:role7, inst2:role7" "$(cat "$WORK/rr1.err.txt")"
assert_contains "rr_retry_logged" "inst1 role3 returned nothing, retrying once" "$(cat "$WORK/rr1.err.txt")"
assert_contains "rr_twice_logged" "inst1 role7 returned nothing twice, recorded as missing" "$(cat "$WORK/rr1.err.txt")"

# With the persona block taken out, each prompt is byte for byte the one Claude's run() builds. The
# persona is the developer_instructions line of the leaf's generated toml, plus the prefetch block
# on the MCP leaf.
{
  printf 'export function load(args, agent, log) {\n'
  awk '/^const FINDING = \{/,/^  \)$/' "$WORKFLOWS_ROOT/review-roles.js"
  printf 'return { run }\n}\n'
} >"$WORK/rr.mjs"
cat >"$WORK/rr_prompts.mjs" <<'JS'
import { readFileSync, realpathSync, writeFileSync } from 'node:fs'
import { load } from './rr.mjs'
const [work, agentsDir, engines] = process.argv.slice(2)
const { prefetchBlock } = await import(`${engines}/review-roles.mjs`)
const args = JSON.parse(readFileSync(`${work}/rr1.json`, 'utf8'))
const M = load(args, (prompt) => ({ prompt }), () => {})
const persona = (type) => {
  const line = readFileSync(`${agentsDir}/${type}.toml`, 'utf8').split('\n').find((l) => l.startsWith('developer_instructions = '))
  const text = JSON.parse(line.slice('developer_instructions = '.length))
  return type === 'in-depth-review-role' ? `${text}\n\n${prefetchBlock(realpathSync(args.prefetch_dir))}` : text
}
const rows = readFileSync(`${work}/rr1.leaves.jsonl`, 'utf8').trim().split('\n').map((l) => JSON.parse(l))
let bad = 0
for (const r of rows) {
  const want = M.run({ inst: Number(r.stamp.inst), role: Number(r.stamp.role) }, Number(r.stamp.attempt)).prompt
  if (r.prompt.replace(`\n\n${persona(r.leaf_type)}`, '') !== want) bad += 1
}
writeFileSync(`${work}/rr_prompt_diffs.txt`, `${rows.length}:${bad}`)
JS
node "$WORK/rr_prompts.mjs" "$WORK" "$AGENTS_DIR" "$ENGINES_ROOT"
assert_eq "rr_prompt_equals_claude_prompt" "12:0" "$(cat "$WORK/rr_prompt_diffs.txt" 2>/dev/null || echo missing)"

cat >"$WORK/rr2.json" <<'ARGS'
{"target": "abc..HEAD", "mode": "branch", "instances": 1, "active_roles": [2, 4, 10, 11], "skip_ticket": true,
 "role_prompts": {"2": "R2", "4": "R4", "10": "R10", "11": "R11"}, "common_fragment": "C"}
ARGS
with_prefetch "$WORK/rr2.json"
run_engine review-roles "$WORK/rr2.json" rr2
assert_eq "rr_skip_ticket_drops_role10" '{"1":[2,4,11]}' "$(out rr2 '.roles_by_instance | tojson')"
assert_eq "rr_skip_ticket_no_role10_leaf" "0" "$(leaves rr2 '[.[] | select(.stamp.role == "10")] | length')"
assert_eq "rr_role4_mcp_leaf" "in-depth-review-role" "$(leaves rr2 '[.[] | select(.stamp.role == "4") | .leaf_type] | unique | join(",")')"
assert_eq "rr_role2_lite_leaf" "in-depth-review-role-lite" "$(leaves rr2 '[.[] | select(.stamp.role == "2") | .leaf_type] | unique | join(",")')"
assert_eq "rr_tag_absent_is_none" "none" "$(leaves rr2 '[.[] | .stamp.tag] | unique | join(",")')"
assert_eq "rr_schema_invalid_output_is_null" "[11]" "$(out rr2 '[.results[] | select(.findings == null) | .role] | tojson')"
assert_eq "rr_schema_invalid_output_retried" "2" "$(leaves rr2 '[.[] | select(.stamp.role == "11")] | length')"
assert_contains "rr_schema_failure_logged" "inst1:role11 returned output that fails its schema" "$(cat "$WORK/rr2.err.txt")"

# A string "10" survives skip_ticket, as it does in Claude's engine.
cat >"$WORK/rr2s.json" <<'ARGS'
{"target": "9", "mode": "pr", "instances": 1, "active_roles": [1, "10"], "skip_ticket": true,
 "role_prompts": {"1": "R1", "10": "R10"}, "common_fragment": "C"}
ARGS
with_prefetch "$WORK/rr2s.json"
run_engine review-roles "$WORK/rr2s.json" rr2s
assert_eq "rr_string_role_survives_skip_ticket" '{"1":[1,"10"]}' "$(out rr2s '.roles_by_instance | tojson')"
assert_eq "rr_string_role_gets_mcp_leaf" "in-depth-review-role" "$(leaves rr2s '[.[] | select(.stamp.role == "10") | .leaf_type] | unique | join(",")')"

cat >"$WORK/rr3.json" <<'ARGS'
{"target": "9", "mode": "pr", "instances": 1, "active_roles": [1], "tag": "", "role_prompts": {"1": "R1"},
 "common_fragment": "C", "examined": "- inst1 role2 dropped"}
ARGS
run_engine review-roles "$WORK/rr3.json" rr3
assert_eq "rr_empty_tag_stamps_empty" "<!-- review-roles inst=1 role=1 attempt=1 tag= target=9 -->" "$(leaves rr3 '.[0].first_line')"
assert_contains "rr_examined_block" "## Already examined in this run" "$(leaves rr3 '.[0].prompt')"
assert_contains "rr_fake_seam_logged" "MELVIN_WORKFLOW_FAKE_LEAF is set, leaves are faked" "$(cat "$WORK/rr3.err.txt")"
assert_eq "rr_fake_seam_logged_once" "1" "$(grep -c 'leaves are faked' "$WORK/rr3.err.txt")"

# A role with no prompt is recorded as missing without a launch. The other role still runs.
cat >"$WORK/rr4.json" <<'ARGS'
{"target": "9", "mode": "pr", "instances": 1, "active_roles": [1, 2], "role_prompts": {"1": "R1"}, "common_fragment": "C"}
ARGS
run_engine review-roles "$WORK/rr4.json" rr4
assert_eq "rr_unprompted_role_null" "null:null" "$(out rr4 '.results[] | select(.role == 2) | "\(.findings):\(.tickets_examined)"')"
assert_eq "rr_unprompted_role_not_launched" "0" "$(leaves rr4 '[.[] | select(.stamp.role == "2")] | length')"
assert_eq "rr_prompted_role_ran" "r1-i1" "$(out rr4 '.results[] | select(.role == 1) | .findings[0].id')"
assert_contains "rr_unprompted_logged" "inst1 role2 has no prompt, recorded as missing" "$(cat "$WORK/rr4.err.txt")"

# A leaf that sleeps past role_timeout_s is a dead attempt, retried once, then null. Role 5 sleeps
# 5s after starting a helper, and the timeout kills the helper with it.
cat >"$WORK/rr5.json" <<'ARGS'
{"target": "9", "mode": "pr", "instances": 1, "active_roles": [1, 5], "role_prompts": {"1": "R1", "5": "R5"},
 "common_fragment": "C", "role_timeout_s": 1}
ARGS
SECONDS=0
run_engine review-roles "$WORK/rr5.json" rr5
rr5_secs=$SECONDS
assert_eq "rr_timed_out_role_null" "null" "$(out rr5 '.results[] | select(.role == 5) | .findings | tostring')"
assert_eq "rr_timed_out_role_attempted_twice" "2" "$(leaves rr5 '[.[] | select(.stamp.role == "5")] | length')"
assert_eq "rr_other_role_unaffected" "r1-i1" "$(out rr5 '.results[] | select(.role == 1) | .findings[0].id')"
assert_contains "rr_timeout_logged" "inst1:role5 timed out after 1s" "$(cat "$WORK/rr5.err.txt")"
assert_eq "rr_timeout_bounds_the_run" "yes" "$([[ $rr5_secs -lt 5 ]] && echo yes || echo "no ($rr5_secs s)")"
assert_eq "rr_timeout_helpers_started" "2" "$(wc -l <"$FAKE_HELPERS" | tr -d ' ')"
sleep 0.5
alive=""
while read -r pid; do
  if kill -0 "$pid" 2>/dev/null; then alive="$alive $pid"; fi
done <"$FAKE_HELPERS"
assert_eq "rr_timeout_kills_process_group" "" "$alive"

# Without prefetch_dir, roles 4 and 10 are recorded as missing and never launched. A prefetch_dir
# outside /tmp is ignored with a log line, so it fails closed the same way.
cat >"$WORK/rr6.json" <<'ARGS'
{"target": "9", "mode": "pr", "instances": 1, "active_roles": [1, 4, 10], "role_prompts": {"1": "R1", "4": "R4", "10": "R10"},
 "common_fragment": "C"}
ARGS
run_engine review-roles "$WORK/rr6.json" rr6
assert_eq "rr_no_prefetch_null" "4:null:null,10:null:null" "$(out rr6 '[.results[] | select(.role != 1) | "\(.role):\(.findings):\(.tickets_examined)"] | join(",")')"
assert_eq "rr_no_prefetch_not_launched" "1" "$(leaves rr6 '[.[].stamp.role] | unique | join(",")')"
assert_eq "rr_no_prefetch_other_role_ran" "r1-i1" "$(out rr6 '.results[] | select(.role == 1) | .findings[0].id')"
assert_contains "rr_no_prefetch_logged_4" "inst1 role4 needs network, recorded as unavailable on codex (pass prefetch_dir)" "$(cat "$WORK/rr6.err.txt")"
assert_contains "rr_no_prefetch_logged_10" "inst1 role10 needs network, recorded as unavailable on codex (pass prefetch_dir)" "$(cat "$WORK/rr6.err.txt")"
jq --arg d "$SCRIPT_DIR" '.prefetch_dir = $d' "$WORK/rr6.json" >"$WORK/rr6b.json"
run_engine review-roles "$WORK/rr6b.json" rr6b
assert_contains "rr_bad_prefetch_logged" "is not a directory under /tmp, ignored" "$(cat "$WORK/rr6b.err.txt")"
assert_eq "rr_bad_prefetch_not_launched" "1" "$(leaves rr6b '[.[].stamp.role] | unique | join(",")')"

# A leaf that exits with a good answer while a helper still holds its stdout keeps that answer. The
# group is killed when the leader exits, so the run does not wait for the timeout.
: >"$FAKE_HELPERS"
cat >"$WORK/rr11.json" <<'ARGS'
{"target": "linger", "mode": "pr", "instances": 1, "active_roles": [8], "role_prompts": {"8": "R8"}, "common_fragment": "C",
 "role_timeout_s": 4}
ARGS
SECONDS=0
run_engine review-roles "$WORK/rr11.json" rr11
rr11_secs=$SECONDS
assert_eq "rr_linger_result_kept" "r8" "$(out rr11 '.results[0].findings[0].id')"
assert_eq "rr_linger_one_attempt" "1" "$(leaves rr11 'length')"
assert_eq "rr_linger_not_timed_out" "0" "$(grep -c 'timed out' "$WORK/rr11.err.txt" || true)"
assert_eq "rr_linger_fast" "yes" "$([[ $rr11_secs -lt 4 ]] && echo yes || echo "no ($rr11_secs s)")"
sleep 0.3
linger_pid="$(head -1 "$FAKE_HELPERS")"
assert_eq "rr_linger_helper_killed" "dead" "$(kill -0 "$linger_pid" 2>/dev/null && echo alive || echo dead)"

# role_agreement as 2.0 is an integer. A role_timeout_s that is not a number falls back to the
# default with a log line, and the run goes on.
cat >"$WORK/rr7.json" <<'ARGS'
{"target": "9", "mode": "pr", "instances": 1, "active_roles": [6], "role_prompts": {"6": "R6"}, "common_fragment": "C",
 "role_timeout_s": "soon"}
ARGS
run_engine review-roles "$WORK/rr7.json" rr7
assert_eq "rr_integral_float_accepted" "r6" "$(out rr7 '.results[0].findings[0].id')"
assert_eq "rr_integral_float_one_attempt" "1" "$(leaves rr7 'length')"
assert_contains "rr_bad_timeout_logged" 'role_timeout_s="soon" is not a number, using the default 600s' "$(cat "$WORK/rr7.err.txt")"

# 30 jobs, each 0.5s long. No more than 20 leaves run at once, and the run comes near the cap. A
# slow machine can start the 20th leaf after the first has ended, so the floor is 15.
jq -n '{target: "conc", mode: "pr", instances: 3, active_roles: [range(1; 11)], common_fragment: "C",
  role_prompts: ([range(1; 11) | {key: tostring, value: "R"}] | from_entries)}' >"$WORK/rr8.json"
with_prefetch "$WORK/rr8.json"
run_engine review-roles "$WORK/rr8.json" rr8
assert_eq "rr_conc_jobs" "30" "$(wc -l <"$FAKE_TIMES" | tr -d ' ')"
peak="$(jq -s '[.[] | {t: .start, d: 1}, {t: .end, d: -1}] | sort_by(.t, .d) | reduce .[] as $e ({c: 0, m: 0}; .c += $e.d | .m = ([.m, .c] | max)) | .m' "$FAKE_TIMES")"
assert_eq "rr_conc_peak_at_most_cap" "yes" "$([[ $peak -le 20 ]] && echo yes || echo "no ($peak)")"
assert_eq "rr_conc_peak_near_cap" "yes" "$([[ $peak -ge 15 ]] && echo yes || echo "no ($peak)")"

# ---------------- the real launcher, with a fake codex on PATH ----------------
mkdir "$WORK/bin"
cat >"$WORK/bin/codex" <<'CODEX'
#!/usr/bin/env -S python3 -I
"""Fake codex exec. Records argv and env, prints --json events and writes the final message."""
import json
import os
import re
import subprocess
import sys
import time

argv = sys.argv[1:]
prompt = sys.stdin.read()
stamp = dict(re.findall(r"(\w+)=(\S*)", prompt.split("\n", 1)[0]))
final = argv[argv.index("--output-last-message") + 1]
with open(argv[argv.index("--output-schema") + 1], encoding="utf-8") as fh:
    schema = json.load(fh)
with open(os.environ["FAKE_CODEX_LOG"], "a", encoding="utf-8") as fh:
    fh.write(json.dumps({"argv": argv, "role": stamp.get("role"), "schema": schema, "prompt": prompt,
                         "leaf_env": os.environ.get("MELVIN_CODEX_LEAF")}) + "\n")
role = stamp.get("role")
if stamp.get("target") == "hang":
    # Never answers. The runner is killed while this and its helper run.
    helper = subprocess.Popen(["sleep", "60"])
    with open(os.environ["FAKE_HANG"], "a", encoding="utf-8") as fh:
        fh.write(json.dumps({"pid": os.getpid(), "helper": helper.pid, "dir": os.path.dirname(final)}) + "\n")
    time.sleep(60)
print(json.dumps({"type": "thread.started", "thread_id": f"th-{role}"}))
print(json.dumps({"type": "turn.started"}))
if role == "2":
    reply = {"findings": None, "tickets_examined": []}
else:
    # The strict schema makes codex write every optional key, as null when it has nothing.
    reply = {"findings": [{"id": f"real-{role}", "title": "t", "file": "a.go", "line_range": "1", "severity": "major",
                           "category": "bug", "ticket_id": None, "description": "d", "suggested_fix": "s",
                           "confidence": None, "role_agreement": 1, "citation_verified": None, "permalink": None,
                           "pattern": None}],
             "tickets_examined": None}
with open(final, "w", encoding="utf-8") as fh:
    json.dump(reply, fh)
print(json.dumps({"type": "turn.completed", "usage": {"input_tokens": 100, "cached_input_tokens": 40, "output_tokens": 7}}))
CODEX
chmod +x "$WORK/bin/codex"
cat >"$WORK/rr9.json" <<'ARGS'
{"target": "9", "mode": "pr", "instances": 1, "active_roles": [1, 2, 4], "role_prompts": {"1": "R1", "2": "R2", "4": "R4"},
 "common_fragment": "C"}
ARGS
with_prefetch "$WORK/rr9.json"
export FAKE_CODEX_LOG="$WORK/codex.jsonl"
: >"$FAKE_CODEX_LOG"
MELVIN_WORKFLOW_FAKE_LEAF='' PATH="$WORK/bin:$PATH" node "$RUN" review-roles --args "$WORK/rr9.json" --out "$WORK/rr9.out.json" 2>"$WORK/rr9.err.txt"
codex_rows() { jq -s -r "$1" "$FAKE_CODEX_LOG"; }
assert_eq "real_not_faked" "0" "$(grep -c 'leaves are faked' "$WORK/rr9.err.txt" || true)"
assert_eq "real_optional_nulls_dropped" "real-1" "$(out rr9 '.results[] | select(.role == 1) | .findings[0].id')"
assert_eq "real_allowed_null_kept" "true" "$(out rr9 '.results[] | select(.role == 1) | .findings[0] | has("ticket_id") and .ticket_id == null')"
assert_eq "real_bad_output_null" "null" "$(out rr9 '.results[] | select(.role == 2) | .findings | tostring')"
assert_contains "real_bad_output_logged" "inst1:role2 returned output that fails its schema" "$(cat "$WORK/rr9.err.txt")"
assert_eq "real_launches" "4" "$(codex_rows 'length')"
assert_eq "real_usage_tokens" "100:40:7:th-1" "$(out rr9 '.usage[] | select(.role == 1) | "\(.input_tokens):\(.cached_input_tokens):\(.output_tokens):\(.thread_id)"')"
assert_eq "real_leaf_env_marked" "1" "$(codex_rows '[.[].leaf_env] | unique | join(",")')"
assert_eq "real_strict_schema" "false" "$(codex_rows '.[0].schema.additionalProperties | tostring')"
ARGV1="$(codex_rows '[.[] | select(.role == "1") | .argv | join(" ")] | first')"
ARGV4="$(codex_rows '[.[] | select(.role == "4") | .argv | join(" ")] | first')"
assert_contains "real_approval_never" "-a never exec" "$ARGV1"
assert_contains "real_ignores_user_config" "--ignore-user-config" "$ARGV1"
assert_contains "real_ignores_rules" "--ignore-rules" "$ARGV1"
assert_contains "real_approval_policy_config" 'approval_policy = "never"' "$ARGV1"
assert_contains "real_git_global_config_off" 'GIT_CONFIG_GLOBAL = "/dev/null"' "$ARGV1"
assert_contains "real_model" "--model gpt-6.2-sol" "$ARGV1"
assert_contains "real_effort" 'model_reasoning_effort="medium"' "$ARGV1"
assert_contains "real_workspace_read_only" '":workspace_roots" = { "." = "read"' "$ARGV1"
assert_contains "real_env_files_denied" '"**/.env" = "deny"' "$ARGV1"
assert_contains "real_ssh_denied" '"~/.ssh" = "deny"' "$ARGV1"
assert_contains "real_config_denied" '"~/.config" = "deny"' "$ARGV1"
assert_contains "real_codex_home_denied" '"~/.codex" = "deny"' "$ARGV1"
assert_contains "real_claude_home_denied" '"~/.claude" = "deny"' "$ARGV1"
assert_contains "real_gemini_home_denied" '"~/.gemini" = "deny"' "$ARGV1"
assert_contains "real_leaf_env_set_in_shell" 'shell_environment_policy.set = { MELVIN_CODEX_LEAF = "1", ' "$ARGV1"
assert_contains "real_lite_network_off" "network = { enabled = false }" "$ARGV1"
assert_eq "real_lite_no_prefetch_read" "no" "$([[ "$ARGV1" == *"\"$PREFETCH_REAL\" = \"read\""* ]] && echo yes || echo no)"
assert_contains "real_mcp_network_off" "network = { enabled = false }" "$ARGV4"
assert_contains "real_mcp_reads_prefetch" "\"$PREFETCH_REAL\" = \"read\"" "$ARGV4"
assert_contains "real_mcp_prompt_names_prefetch" "PREFETCHED CONTEXT: $PREFETCH_REAL" "$(codex_rows '[.[] | select(.role == "4") | .prompt] | first')"
assert_eq "real_no_network_on" "0" "$(codex_rows '[.[].argv[] | select(test("enabled = true"))] | length')"
assert_eq "real_no_gh_read" "0" "$(codex_rows '[.[].argv[] | select(test("config/gh"))] | length')"
assert_eq "real_no_mcp_servers" "0" "$(codex_rows '[.[].argv[] | select(test("mcp_servers"))] | length')"
left=""
for f in $(codex_rows '.[].argv as $a | $a[($a | index("--output-schema")) + 1]'); do
  if [[ -e "$(dirname "$f")" ]]; then left="$left $f"; fi
done
assert_eq "real_leaf_dirs_removed" "" "$left"

# The fake seam is ignored without MELVIN_WORKFLOW_TEST=1, so the real launcher runs.
FAKE_CODEX_LOG="$WORK/codex_b.jsonl"
: >"$FAKE_CODEX_LOG"
FAKE_CODEX_LOG="$FAKE_CODEX_LOG" MELVIN_WORKFLOW_TEST='' PATH="$WORK/bin:$PATH" node "$RUN" review-roles --args "$WORK/rr9.json" --out "$WORK/rr9b.out.json" 2>"$WORK/rr9b.err.txt"
assert_contains "fake_needs_test_flag" "MELVIN_WORKFLOW_FAKE_LEAF is set without MELVIN_WORKFLOW_TEST=1, ignoring it" "$(cat "$WORK/rr9b.err.txt")"
assert_eq "fake_ignored_without_test_flag" "0" "$(grep -c 'leaves are faked' "$WORK/rr9b.err.txt" || true)"
assert_eq "fake_ignored_real_launches" "4" "$(codex_rows 'length')"
FAKE_CODEX_LOG="$WORK/codex.jsonl"

# A runner killed mid-batch kills each live leaf group and removes each leaf dir.
cat >"$WORK/rr10.json" <<'ARGS'
{"target": "hang", "mode": "pr", "instances": 1, "active_roles": [1, 2, 3], "role_prompts": {"1": "R1", "2": "R2", "3": "R3"},
 "common_fragment": "C", "role_timeout_s": 0}
ARGS
export FAKE_HANG="$WORK/hang.jsonl"
: >"$FAKE_HANG"
MELVIN_WORKFLOW_FAKE_LEAF='' PATH="$WORK/bin:$PATH" node "$RUN" review-roles --args "$WORK/rr10.json" --out "$WORK/rr10.out.json" 2>"$WORK/rr10.err.txt" &
runner=$!
for _ in $(seq 1 100); do
  [[ "$(wc -l <"$FAKE_HANG" | tr -d ' ')" == 3 ]] && break
  sleep 0.1
done
assert_eq "kill_leaves_started" "3" "$(wc -l <"$FAKE_HANG" | tr -d ' ')"
kill -TERM "$runner"
set +e
wait "$runner"
kill_rc=$?
set -e
sleep 0.3
assert_eq "kill_runner_exit" "143" "$kill_rc"
alive=""
for pid in $(jq -r '.pid, .helper' "$FAKE_HANG"); do
  if kill -0 "$pid" 2>/dev/null; then alive="$alive $pid"; fi
done
assert_eq "kill_leaf_groups_gone" "" "$alive"
left=""
for dir in $(jq -r '.dir' "$FAKE_HANG"); do
  if [[ -e "$dir" ]]; then left="$left $dir"; fi
done
assert_eq "kill_leaf_dirs_removed" "" "$left"
assert_eq "kill_no_output" "no" "$([[ -e "$WORK/rr10.out.json" ]] && echo yes || echo no)"

# ---------------- work-on-validate ----------------
cat >"$WORK/wv1.json" <<'ARGS'
{"ticket": {"key": "ABC-1", "summary": "Tax applied twice"}, "repo": {"root": "/r", "branch_commits": "a", "missing_commits": "b", "missing_stat": "c"},
 "merged_prs": [], "open_prs": [], "related_tickets": [], "coverage_notes": "", "known": [],
 "telemetry": {"datadog": true}, "kind": "bug", "kind_because": "says bug"}
ARGS
run_engine work-on-validate "$WORK/wv1.json" wv1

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
assert_eq "wv_output_keys" "contested,coverage_gaps,critique_ran,dismissals_contested,dismissals_refuted,dismissals_unattacked,findings,gate_coverage,kept_unchallenged,probes_missing,refute_duplicates_collapsed,refuted,telemetry,telemetry_unavailable,triage,triage_loe,unearned_questions,unrefuted_critical,usage,verdict" "$(out wv1 'keys | join(",")')"
assert_eq "wv_retry_launched" "1" "$(leaves wv1 '[.[] | select(.label == "refute-retry:alternative-explanation")] | length')"
assert_eq "wv_labels" "completeness-critic,gate-refute:alternative-explanation,gate-refute:evidence,lens:blast-radius,lens:claim-audit,lens:merged-delta,lens:open-pr-overlap,lens:reproduce,lens:solution-feasibility,lens:ticket-overlap,refute-retry:alternative-explanation,refute:alternative-explanation,refute:evidence,synthesize-verdict,telemetry:datadog,triage:fix-cost,triage:reachability" "$(leaves wv1 '[.[].label] | sort | join(",")')"
assert_eq "wv_model" "gpt-6.2-sol" "$(leaves wv1 '[.[].model] | unique | join(",")')"
assert_eq "wv_integral_float_ballots_accepted" "0" "$(grep -c 'refute-retry.*fails its schema' "$WORK/wv1.err.txt" || true)"
assert_contains "wv_skeptic_context_omits_logs" "<omitted: go to the locator instead>" "$(leaves wv1 '[.[] | select(.label == "refute:evidence") | .prompt] | first')"
assert_contains "wv_refuted_logged" "refuted by the full panel and dropped: tax applied twice" "$(cat "$WORK/wv1.err.txt")"

# Every prompt of a whole run is byte for byte the one Claude's script builds from the same args and
# the same leaf answers, and every leaf gets the effort Claude's call names for it.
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
  const r = spawnSync(fake, [opts.label, 'default', opts.model, opts.effort], { input: prompt })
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
# wv_same_prompts <name> runs the Claude script on <name>.json and compares every leaf prompt and effort.
wv_same_prompts() {
  FAKE_LEAF_LOG="$WORK/$1.js.leaves.jsonl" node "$WORK/wv_js_run.mjs" "$WORK/$1.json"
  jq -s -c 'map({label, prompt, effort}) | sort_by(.label)' "$WORK/$1.leaves.jsonl" >"$WORK/$1.codex.prompts.json"
  jq -s -c 'map({label, prompt, effort}) | sort_by(.label)' "$WORK/$1.js.leaves.jsonl" >"$WORK/$1.js.prompts.json"
  assert_eq "$1_labels_equal_claude_labels" "$(jq -r '[.[].label] | join(",")' "$WORK/$1.js.prompts.json")" "$(jq -r '[.[].label] | join(",")' "$WORK/$1.codex.prompts.json")"
  assert_eq "$1_prompts_equal_claude_prompts" "0" "$(jq -n --slurpfile a "$WORK/$1.codex.prompts.json" --slurpfile b "$WORK/$1.js.prompts.json" '[range($a[0] | length) as $i | select($a[0][$i] != $b[0][$i])] | length')"
}
wv_same_prompts wv1

# A take-over run on a security ticket with two dismissals. The take-over section reaches every site,
# the gate pass's evidence angle comes back short and is retried, and every prompt still equals Claude's.
cat >"$WORK/wv2.json" <<'ARGS'
{"ticket": {"key": "ABC-2", "summary": "Token logged in plain text TWO_DISMISSALS"}, "repo": {"root": "/r", "branch_commits": "a", "missing_commits": "b", "missing_stat": "c"},
 "merged_prs": [], "open_prs": [{"number": 77}], "related_tickets": [], "coverage_notes": "", "known": [],
 "telemetry": {"amplitude": true}, "kind": "security", "kind_because": "says security",
 "takeover": {"baseline": "origin/main~3", "pr": 77}}
ARGS
run_engine work-on-validate "$WORK/wv2.json" wv2
assert_eq "wv2_verdict" "valid" "$(out wv2 '.verdict.verdict')"
assert_contains "wv2_takeover_in_lens_prompt" "origin/main~3" "$(leaves wv2 '[.[] | select(.label == "lens:reproduce") | .prompt] | first')"
assert_contains "wv2_takeover_in_synth_prompt" "origin/main~3" "$(leaves wv2 '[.[] | select(.label == "synthesize-verdict") | .prompt] | first')"
assert_eq "wv2_gate_retry_launched" "1" "$(leaves wv2 '[.[] | select(.label == "gate-refute-retry:evidence")] | length')"
assert_contains "wv2_gate_retry_logged" "gate refute retry: evidence missing 1" "$(cat "$WORK/wv2.err.txt")"
assert_eq "wv2_gate_retry_mapped_back" "flag off:true:false,no callers:true:false" "$(out wv2 '[.triage[] | select(.lens == "exploit-realism") | "\(.claim):\(.contested):\(.panelShort)"] | join(",")')"
wv_same_prompts wv2

# Nothing verdict-critical and no triage agent, so both refute passes are empty and start no skeptic.
# ticket-overlap sleeps past agent_timeout_s, and merged-delta's finding breaks FINDING_ITEM. Each is
# null alone, and the run finishes.
cat >"$WORK/wv3.json" <<'ARGS'
{"ticket": {"key": "ABC-3", "summary": "NO_CRITICAL SLOW_LENS"}, "repo": {"root": "/r"}, "merged_prs": [], "open_prs": [],
 "related_tickets": [], "coverage_notes": "", "known": [], "telemetry": {}, "kind": "feature", "kind_because": "k",
 "agent_timeout_s": 1}
ARGS
run_engine work-on-validate "$WORK/wv3.json" wv3
assert_eq "wv3_no_skeptics" "0" "$(leaves wv3 '[.[] | select(.label | test("refute"))] | length')"
assert_eq "wv3_tallies_empty" "[]:[]:[]" "$(out wv3 '"\(.refuted | tojson):\(.contested | tojson):\(.dismissals_refuted | tojson)"')"
assert_eq "wv3_probes_missing" '["lens:merged-delta","lens:open-pr-overlap","lens:ticket-overlap"]' "$(out wv3 '.probes_missing | tojson')"
assert_contains "wv3_timeout_logged" "lens:ticket-overlap timed out after 1s" "$(cat "$WORK/wv3.err.txt")"
assert_contains "wv3_schema_logged" "lens:merged-delta returned output that fails its schema" "$(cat "$WORK/wv3.err.txt")"
assert_eq "wv3_critic_and_synth_ran" "true:valid" "$(out wv3 '"\(.critique_ran):\(.verdict.verdict)"')"

# A ballot with no finding_id breaks REFUTE_BATCH_SCHEMA. That angle reads as dead and is retried.
jq '.ticket.summary = "BAD_BALLOT"' "$WORK/wv1.json" >"$WORK/wv4.json"
run_engine work-on-validate "$WORK/wv4.json" wv4
assert_contains "wv4_bad_ballot_logged" "refute:evidence returned output that fails its schema" "$(cat "$WORK/wv4.err.txt")"
assert_eq "wv4_bad_angle_retried" "1" "$(leaves wv4 '[.[] | select(.label == "refute-retry:evidence")] | length')"
assert_eq "wv4_verdict" "valid" "$(out wv4 '.verdict.verdict')"

# An agent_timeout_s that is not a number falls back to the default with a log line.
jq '.agent_timeout_s = "slow"' "$WORK/wv1.json" >"$WORK/wv5.json"
run_engine work-on-validate "$WORK/wv5.json" wv5
assert_contains "wv5_bad_timeout_logged" 'agent_timeout_s="slow" is not a number, using the default 900s' "$(cat "$WORK/wv5.err.txt")"
assert_eq "wv5_verdict" "valid" "$(out wv5 '.verdict.verdict')"

# ---------------- the reducer ----------------
# The PROBE block of tests/work_on_validation_test.sh runs twice: against the reducers cut out of the
# Claude script, and against the Codex engine's exports. The expected values are that test's own
# assert_eq lines.
JS_TEST="$SCRIPT_DIR/tests/work_on_validation_test.sh"
awk '/^cat >>"\$WORK\/tally.mjs" <<.PROBE.$/ {on = 1; next} /^PROBE$/ {on = 0} on' "$JS_TEST" >"$WORK/probe.js"
assert_contains "js_probe_extracted" "console.log('gate_orphan_why=' " "$(cat "$WORK/probe.js")"
{
  awk '/^const REFUTE_PRIORITY = \[/,/^\]$/' "$WORKFLOWS_ROOT/work-on-validate.js"
  for fn in roundRobin selectForRefutation composeStanding tallyVotes orderGateFindings composeGateStanding; do
    awk "/^function $fn\\(/,/^}\$/" "$WORKFLOWS_ROOT/work-on-validate.js"
  done
  cat "$WORK/probe.js"
} >"$WORK/tally_claude.mjs"
{
  printf "import { roundRobin, selectForRefutation, composeStanding, tallyVotes, orderGateFindings, composeGateStanding } from '%s'\n" "$ENGINES_ROOT/work-on-validate.mjs"
  cat "$WORK/probe.js"
} >"$WORK/tally_codex.mjs"
node "$WORK/tally_claude.mjs" >"$WORK/claude_reducer.txt"
node "$WORK/tally_codex.mjs" >"$WORK/codex_reducer.txt"
if ! cmp -s "$WORK/claude_reducer.txt" "$WORK/codex_reducer.txt"; then
  diff "$WORK/claude_reducer.txt" "$WORK/codex_reducer.txt" >&2 || true
fi
assert_eq "codex_reducer_matches_claude" "$(cat "$WORK/claude_reducer.txt")" "$(cat "$WORK/codex_reducer.txt")"
assert_eq "reducer_case_count" "49" "$(wc -l <"$WORK/codex_reducer.txt" | tr -d ' ')"
awk '/\\$/ {sub(/\\$/, ""); buf = buf $0; next} {print buf $0; buf = ""}' "$JS_TEST" |
  sed -nE 's/^assert_eq "[^"]*" +"([^"]*)" +"\$\(result ([a-z_]+)\)"$/\2=\1/p' >"$WORK/js_expected.txt"
assert_eq "js_expected_count" "49" "$(wc -l <"$WORK/js_expected.txt" | tr -d ' ')"
assert_eq "codex_reducer_meets_js_expected" "" "$(grep -vxF -f "$WORK/codex_reducer.txt" "$WORK/js_expected.txt" || true)"

# ---------------- Codex against Gemini ----------------
# One scenario per workflow runs through the Gemini engine on the same fake leaf. The outputs must
# match once usage is dropped and numbers are normalised, since Python writes 2.0 where node writes 2.
GEMINI_ENGINES="$SCRIPT_DIR/shared_config/.gemini/workflows"
GEMINI_RUNTIME="$SCRIPT_DIR/tests/gemini_workflow_runtime.py"
norm='del(.usage) | walk(if type == "number" then . + 0 else . end)'
FAKE_LEAF_LOG="$WORK/rr1.gemini.leaves.jsonl" python3 -I "$GEMINI_RUNTIME" "$GEMINI_ENGINES/review_roles.py" "$WORK/rr1.json" >"$WORK/rr1.gemini.json" 2>"$WORK/rr1.gemini.err.txt"
FAKE_LEAF_LOG="$WORK/wv1.gemini.leaves.jsonl" python3 -I "$GEMINI_RUNTIME" "$GEMINI_ENGINES/work_on_validate.py" "$WORK/wv1.json" >"$WORK/wv1.gemini.json" 2>"$WORK/wv1.gemini.err.txt"
for name in rr1 wv1; do
  jq -S "$norm" "$WORK/$name.out.json" >"$WORK/$name.codex.norm.json"
  jq -S "$norm" "$WORK/$name.gemini.json" >"$WORK/$name.gemini.norm.json"
  if ! cmp -s "$WORK/$name.codex.norm.json" "$WORK/$name.gemini.norm.json"; then
    diff "$WORK/$name.codex.norm.json" "$WORK/$name.gemini.norm.json" >&2 || true
  fi
  assert_eq "${name}_codex_equals_gemini" "same" "$(cmp -s "$WORK/$name.codex.norm.json" "$WORK/$name.gemini.norm.json" && echo same || echo differs)"
done

echo "codex_workflows_test: ok"
