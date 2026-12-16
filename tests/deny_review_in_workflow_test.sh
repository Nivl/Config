#!/usr/bin/env bash
# Exercises shared_config/.claude/hooks/deny-review-in-workflow.py: feeds it
# PreToolUse Workflow payloads and asserts the permission decision.
#   a fan-out review skill named anywhere in the call -> deny
#   anything else                                     -> silent
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
HOOK="${HOOK_ROOT:-$SCRIPT_DIR/shared_config/.claude/hooks}/deny-review-in-workflow.py"

. "$(cd "$(dirname "$0")" && pwd)/test_helpers.sh"

# Per-process, so two concurrent runs cannot delete each other's fixtures.
FIXTURES="/tmp/claude/deny-review-in-workflow.$$"
rm -rf "$FIXTURES"
mkdir -p "$FIXTURES/saved/.claude/workflows" "$FIXTURES/outside"
trap 'rm -rf "$FIXTURES"' EXIT

run_hook() {
  printf '%s' "$1" | python3 "$HOOK"
}

# One tool_input key set to a string, which covers script / scriptPath / name.
payload_for() {
  jq -nc --arg k "$1" --arg v "$2" '{tool_input: {($k): $v}}'
}

decision_of() {
  local out
  out="$(run_hook "$1")"
  if [[ -z "$out" ]]; then
    echo "silent"
  else
    jq -r '.hookSpecificOutput.permissionDecision' <<<"$out"
  fi
}

reason_of() {
  local out
  out="$(run_hook "$1")"
  if [[ -z "$out" ]]; then echo ""; else jq -r '.hookSpecificOutput.permissionDecisionReason' <<<"$out"; fi
}

decision() { decision_of "$(payload_for "$1" "$2")"; }
reason() { reason_of "$(payload_for "$1" "$2")"; }

# ---- Deny: the inline script names each fan-out skill ----
assert_eq "deny_in_depth_review" "deny" \
  "$(decision script "await agent({ skill: 'in-depth-review', prompt: brief })")"
assert_eq "deny_review_and_fix" "deny" \
  "$(decision script "await agent({ skill: 'review-and-fix' })")"
assert_eq "deny_pr_review" "deny" \
  "$(decision script "phases: [{ title: 'pr-review' }]")"
assert_eq "deny_work_on" "deny" \
  "$(decision script "run the work-on skill on WMP-837")"

# take-over runs work-on's steps, review-and-fix included, so it inherits the
# same loss. A longer name sharing its prefix falls through on BOUNDARY_AFTER.
assert_eq "deny_take_over" "deny" \
  "$(decision script "run the take-over skill on GRO-123")"
assert_eq "deny_take_over_in_name" "deny" \
  "$(decision name "take-over")"
assert_eq "silent_take_over_prefixed_workflow" "silent" \
  "$(decision script "export const meta = { name: 'take-over-check' };")"

# open-ticket is denied for a different reason than the fan-out skills above.
# It loses the human who approves the Jira
# creation, so it would either block forever or create unapproved issues.
assert_eq "deny_open_ticket" "deny" \
  "$(decision script "await agent({ skill: 'open-ticket', prompt: req })")"
assert_eq "deny_open_ticket_in_name" "deny" \
  "$(decision name "open-ticket")"
assert_eq "deny_open_ticket_capitalized" "deny" \
  "$(decision script "run Open-Ticket for this requirement")"

# BOUNDARY_BEFORE excludes letters and digits only, so a leading hyphen still
# matches and a prefixed name denies.
assert_eq "deny_nightly_open_ticket" "deny" \
  "$(decision script "await agent({ skill: 'nightly-open-ticket' })")"

# BOUNDARY_AFTER also excludes a hyphen, so a longer name sharing the prefix
# falls through. This is what lets a future open-ticket-validate workflow run.
assert_eq "silent_open_ticket_validate" "silent" \
  "$(decision script "await agent({ skill: 'open-ticket-validate' })")"

# ---- Deny: case and punctuation variants of the real spelling ----
assert_eq "deny_slash_prefix" "deny" "$(decision script "/pr-review 4821")"
assert_eq "deny_mixed_case" "deny" "$(decision script "skill: 'In-Depth-Review'")"

# ---- Deny: scriptPath contents, since a Workflow can be re-run by path ----
printf 'export const meta = { name: %s };\n' "'review-and-fix runner'" \
  >"$FIXTURES/persisted.js"
assert_eq "deny_script_path" "deny" "$(decision scriptPath "$FIXTURES/persisted.js")"

# ---- Deny: a saved workflow whose own name carries a fan-out skill ----
assert_eq "deny_saved_name" "deny" "$(decision name "nightly-pr-review")"

# ---- Deny: a saved workflow resolved under .claude/workflows/ ----
printf 'await agent({ skill: %s });\n' "'in-depth-review'" \
  >"$FIXTURES/saved/.claude/workflows/nightly-audit.js"
assert_eq "deny_saved_resolved" "deny" "$(decision_of "$(jq -nc \
  --arg n "nightly-audit" --arg c "$FIXTURES/saved" \
  '{cwd: $c, tool_input: {name: $n}}')")"

# ---- Silent: args is data, so it is never scanned, even naming a skill outright ----
assert_eq "silent_args_brief" "silent" "$(decision_of "$(jq -nc \
  '{tool_input: {script: "export const meta = {};", args: {brief: "hand this to work-on"}}}')")"

# ---- Silent: DENIED_AGENT_TYPES is empty and the hook still runs ----
# The tuple held pr-review-finder-indepth while that wrapper existed. It is
# deleted, so the tuple is empty on purpose, and this case pins that an empty
# agent-type list does not break pattern compilation or turn every script into a
# deny. A leaf agent type is the thing that must stay allowed.
assert_eq "silent_empty_agent_types_leaf" "silent" \
  "$(decision script "await agent({ agentType: 'in-depth-review-role', prompt: role })")"

# ---- Reason must name the matched skill and steer to the main thread ----
assert_contains "reason_names_skill" "in-depth-review" \
  "$(reason script "skill: 'in-depth-review'")"
assert_contains "reason_main_thread" "main thread" \
  "$(reason script "skill: 'in-depth-review'")"
assert_contains "reason_names_match" "review-and-fix" \
  "$(reason script "skill: 'review-and-fix'")"

# ---- Reason must explain the work-on case, which is a second-hand loss ----
assert_contains "reason_work_on_case" "work-on hands" \
  "$(reason script "run the work-on skill on WMP-837")"

# ---- Silent: gh-style-review is a leaf pass and spawns nothing ----
assert_eq "silent_gh_style" "silent" \
  "$(decision script "await agent({ skill: 'gh-style-review' })")"
assert_eq "silent_gh_style_name" "silent" "$(decision name "nightly-gh-style-review")"

# ---- Silent: a workflow that names none of them ----
assert_eq "silent_unrelated" "silent" \
  "$(decision script "await agent({ prompt: 'summarize the release notes' })")"
assert_eq "silent_telemetry" "silent" \
  "$(decision script "await agent({ skill: 'datadog-probe' })")"

# ---- Silent: an identifier that only happens to contain a skill name ----
assert_eq "silent_network_only" "silent" "$(decision script "const NETWORK_ONLY = true;")"
assert_eq "silent_work_on_queue" "silent" \
  "$(decision script "def work_on_queue(items): return items")"
assert_eq "silent_framework_only" "silent" \
  "$(decision script "if (framework_only) return;")"

# ---- Silent: work-on's own Step 2 workflow, a legitimate fan-out of leaves ----
assert_eq "silent_work_on_validate" "silent" \
  "$(decision script "export const meta = { name: 'work-on-validate' };")"
assert_eq "silent_work_on_scratch_args" "silent" "$(decision_of "$(jq -nc \
  '{tool_input: {script: "export const meta = {};", args: {branch_commits: "work-on-WMP-837-branch-commits.txt"}}}')")"
# Step 2's args carry other people's prose. One commit subject from this repo's
# own history names work-on on a word boundary, which is why args stays out of
# the scan. Scanning it made that single subject enough to kill the call.
assert_eq "silent_step2_real_shape" "silent" "$(decision_of "$(jq -nc \
  '{tool_input: {script: "export const meta = { name: \"work-on-validate\" };", args: {repo: {branch_commits: "feat(claude,skill): work-on: write to Jira and open the PR without asking"}}}}')")"

# ---- Silent: leaf agent types, which a workflow script is meant to launch ----
assert_eq "silent_leaf_role" "silent" \
  "$(decision script "await agent({ agentType: 'in-depth-review-role' })")"
assert_eq "silent_leaf_ghstyle" "silent" \
  "$(decision script "await agent({ agentType: 'pr-review-finder-ghstyle' })")"
assert_eq "silent_leaf_proposer" "silent" \
  "$(decision script "await agent({ agentType: 'pr-review-approach-proposer' })")"
assert_eq "silent_leaf_judge" "silent" \
  "$(decision script "await agent({ agentType: 'pr-review-nuanced-judge' })")"

# ---- Silent: a name that is not a plain filename resolves to no workflow ----
printf 'await agent({ skill: %s });\n' "'in-depth-review'" >"$FIXTURES/outside/notes.md"
printf 'await agent({ skill: %s });\n' "'in-depth-review'" >"$FIXTURES/saved/escaped.md"
assert_eq "silent_etc_hosts_name" "silent" "$(decision name "/etc/hosts")"
assert_eq "silent_absolute_name" "silent" "$(decision name "$FIXTURES/outside/notes.md")"
assert_eq "silent_traversal_name" "silent" "$(decision_of "$(jq -nc \
  --arg n "../../escaped" --arg c "$FIXTURES/saved" \
  '{cwd: $c, tool_input: {name: $n}}')")"

# ---- Silent: nothing to inspect ----
assert_eq "silent_empty_input" "silent" "$(decision_of '{"tool_input": {}}')"
assert_eq "silent_no_input" "silent" "$(decision_of '{}')"
assert_eq "silent_empty_script" "silent" "$(decision script "")"

# ---- Silent: an unreadable scriptPath must not crash and must not deny ----
assert_eq "silent_missing_path" "silent" \
  "$(decision scriptPath "$FIXTURES/absent/persisted.js")"
assert_eq "silent_dir_path" "silent" "$(decision scriptPath "$FIXTURES")"

# ---- The escape hatch, for a workflow that must name these skills ----
# A reason on the same line is required. A bare marker is not a bypass, and the
# next line of code must not be able to serve as the reason.
assert_eq "silent_hatch_with_reason" "silent" \
  "$(decision script "// no-fanout-ok: this workflow edits the review skills
await agent({ prompt: 'rewrite pr-review/SKILL.md' })")"
assert_eq "deny_hatch_bare_marker" "deny" \
  "$(decision script "// no-fanout-ok:
await agent({ skill: 'pr-review' })")"

# ---- Silent: a body past the read cap is not scanned ----
# Locks in the cap that keeps a huge or unending file from stalling the tool
# call. Delete MAX_READ_BYTES and this case denies.
head -c 1000000 /dev/zero | tr '\0' 'x' >"$FIXTURES/huge.js"
printf "\nawait agent({ skill: 'in-depth-review' });\n" >>"$FIXTURES/huge.js"
assert_eq "silent_past_read_cap" "silent" "$(decision scriptPath "$FIXTURES/huge.js")"
assert_eq "deny_within_read_cap" "deny" \
  "$(decision scriptPath "$FIXTURES/persisted.js")"

# ---- Allow: the real saved role-dispatch script, fed by scriptPath ----
# This is the one workflow the review skills drive from the main thread. Its
# body names in-depth-review-role, which the trailing word boundary allows, and
# must name no entry of DENIED_SKILLS anywhere, comments included. Feeding
# the real file rather than a quote is what makes a later edit that adds a
# denied name fail here instead of at run time.
#
# The new tree is selected when SKILLS_ROOT names a directory other than the
# baseline skills, with symlinks resolved on both sides. Its scripts are saved
# workflows under WORKFLOWS_ROOT, which
# defaults to shared_config/claude_new/workflows so that setting SKILLS_ROOT
# alone finds them.
BASELINE_SKILLS="$SCRIPT_DIR/shared_config/.claude/skills"
WORKFLOWS_ROOT="${WORKFLOWS_ROOT:-$SCRIPT_DIR/shared_config/claude_new/workflows}"
NEW_TREE=0
if [[ -n "${SKILLS_ROOT:-}" && "$(cd "$SKILLS_ROOT" && pwd -P)" != "$(cd "$BASELINE_SKILLS" && pwd -P)" ]]; then
  NEW_TREE=1
fi
REAL_SCRIPTS=("$SCRIPT_DIR/shared_config/.claude/workflows/review-roles.js")
if ((NEW_TREE)); then
  REAL_SCRIPTS+=("$WORKFLOWS_ROOT/review-roles.js")
fi
for REAL_SCRIPT in "${REAL_SCRIPTS[@]}"; do
  [[ -f "$REAL_SCRIPT" ]] || {
    echo "FAIL: real script missing at $REAL_SCRIPT"
    exit 1
  }
  assert_eq "silent_real_review_roles_script $REAL_SCRIPT" "silent" \
    "$(decision scriptPath "$REAL_SCRIPT")"
done
assert_eq "silent_real_review_roles_by_name" "silent" \
  "$(decision name "review-roles")"

# ---- Allow: work-on's real Step 2 script ----
# A denied name added to one of its comments would kill Step 2. Feeding the
# real script catches that here. The new tree keeps it as the saved workflow
# WORKFLOWS_ROOT/work-on-validate.js, fed by its path and by its name resolved
# under a .claude/workflows directory. The baseline keeps it as the javascript
# fence in work-on/VALIDATION.md.
WORK_ON_DIR="${SKILLS_ROOT:-$BASELINE_SKILLS}/work-on"
VALIDATION_MD="$WORK_ON_DIR/VALIDATION.md"
if ((NEW_TREE)); then
  WOV_SCRIPT="$WORKFLOWS_ROOT/work-on-validate.js"
else
  WOV_SCRIPT="$FIXTURES/work-on-validate.js"
  sed -n '/^```javascript$/,/^```$/p' "$VALIDATION_MD" | sed '1d;$d' >"$WOV_SCRIPT"
fi
[[ -s "$WOV_SCRIPT" ]] || {
  echo "FAIL: no work-on validation script at $WOV_SCRIPT"
  exit 1
}
assert_eq "silent_real_work_on_validate_script" "silent" \
  "$(decision scriptPath "$WOV_SCRIPT")"
mkdir -p "$FIXTURES/wov/.claude/workflows"
cp "$WOV_SCRIPT" "$FIXTURES/wov/.claude/workflows/work-on-validate.js"
assert_eq "silent_real_work_on_validate_by_name" "silent" "$(decision_of "$(jq -nc \
  --arg n "work-on-validate" --arg c "$FIXTURES/wov" \
  '{cwd: $c, tool_input: {name: $n}}')")"

rm -rf "$FIXTURES"
echo "deny-review-in-workflow.py: all tests passed"
