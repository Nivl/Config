# Phase 5: Per-agent workflow engines

Read `docs/superpowers/plans/2026-12-16-generic-agent-config/README.md` (Global Constraints) and the workflow rows of `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`.

Each agent gets its own engine for the two batches the skills run, `review-roles` and `work-on-validate`. Engines are agent code and live in the agent's folder. They all honor one contract, so the skills stay neutral.

**The contract** comes from the baseline `shared_config/.claude/workflows/review-roles.js`:
- Input `args`: `instances`, `active_roles`, `instance_roles?`, `instance_models?`, `skip_ticket?`, `tag?`, `target`, `mode`, `examined?`, `common_fragment`, `role_prompts`.
- Output: `{ results: [{instance, role, findings: Finding[] | null, tickets_examined: string[] | null}], instances, roles_by_instance }`.
- Behavior:
  - one leaf per (instance, role)
  - one retry for a leaf that returns nothing
  - `null` after the second failure
  - roles 4 and 10 use the agent that has MCP access, and the rest use the read-only one
  - every leaf prompt starts with the `<!-- review-roles inst= role= attempt= tag= target= -->` stamp

The `work-on-validate` contract is the input and output of the script embedded in the baseline `work-on/VALIDATION.md`. Task 1 writes both contracts down in `shared_config/.agents/workflows/CONTRACT.md`.

### Task 1: Claude engines moved out of the skill text

**Files:**
- Create: `shared_config/.agents/workflows/CONTRACT.md`
- Create: `shared_config/claude_new/workflows/review-roles.js` (byte copy of the baseline)
- Create: `shared_config/claude_new/workflows/work-on-validate.js` (the fenced `javascript` block from baseline `work-on/VALIDATION.md`, byte-identical)
- Modify: `shared_config/.agents/skills/work-on/references/claude-code.md` (add `## Moved to the Claude workflow`, naming the moved block)
- Modify: `tests/work_on_validation_test.sh`, `tests/deny_review_in_workflow_test.sh` (read the script from `${WORKFLOWS_ROOT:-...}/work-on-validate.js` when the new tree is selected, and from the fenced block otherwise)

**Interfaces:**
- Produces: saved Claude workflows `review-roles` and `work-on-validate`. The Claude vocabulary page already says "run the `<name>` batch" means the saved workflow `<name>`.

- [ ] **Step 1: Write the failing test.** `tests/claude_workflows_parity_test.sh` asserts that `claude_new/workflows/review-roles.js` equals the baseline byte-for-byte, and that `work-on-validate.js` equals the extracted fenced block byte-for-byte.
- [ ] **Step 2:** Run. Expected: FAIL (files missing).
- [ ] **Step 3:** Create both files and `CONTRACT.md`. Adjust the two suites to the new source.
- [ ] **Step 4:** Run the parity test and both suites against both trees. Expected: PASS. `deny_review_in_workflow_test.sh` must still allow the real `review-roles.js` and the real `work-on-validate.js`.
- [ ] **Step 5:** Commit: `feat(agents,workflows): Claude review-roles and work-on-validate as saved workflows`.

### Task 2: Gemini engines

**Files:**
- Create: `shared_config/.gemini/workflows/review_roles.py`, `work_on_validate.py` (from the Gemini port, with `AUDIT.md` `regression` rows reverted)
- Test: `tests/gemini_workflows_test.sh`

**Interfaces:**
- Consumes: `CONTRACT.md`.
- Produces: scripts `run_workflow` runs with `ScriptPath`. The leaf launcher is the port's call. Tests replace it through the env var `MELVIN_WORKFLOW_FAKE_LEAF=<path to a script that reads a prompt on stdin and prints JSON>`. That fake path is the only test seam.

- [ ] **Step 1: Write failing tests** with a fake leaf that returns fixed findings, returns empty on the first attempt for role 3, and always returns empty for role 7. Assert:
  - 2 instances x `active_roles=[1,3,7,10]` gives 8 results
  - role 3 has findings and was attempted twice
  - role 7 has `findings: null`
  - `skip_ticket=true` drops role 10 from `roles_by_instance`
  - roles 4 and 10 go to the MCP leaf type
  - each prompt starts with the stamp
  - for `work_on_validate.py`, the `tallyVotes` cases in `tests/work_on_validation_test.sh` give the same results through the Python reducer
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Port the two scripts and add the fake-leaf seam.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(agents,workflows): Gemini run_workflow engines with contract tests`.

### Task 3: Codex engines

The Codex port is untested. Treat every behavior as unverified until a test pins it.

**Files:**
- Create: `shared_config/.codex/workflows/{run,runtime,review-roles,work-on-validate}.mjs` (from the port, with `AUDIT.md` rows applied)
- Test: `tests/codex_workflows_test.sh`

**Interfaces:**
- Consumes: `CONTRACT.md`.
- Produces: `node ~/.codex/workflows/run.mjs <name> --args <json-file> --out <json-file>`, which writes the contract output to `--out`. Leaves are started through the port's CLI launcher. Tests replace it with the same `MELVIN_WORKFLOW_FAKE_LEAF` seam as Task 2.
- Defaults: at most 20 concurrent leaves (the Codex limit in the port's `PILOT.md`). A leaf timeout kills its process group.

- [ ] **Step 1: Write failing tests:**
  - the same contract cases as Task 2
  - a leaf that sleeps past the timeout is recorded as `null` after one retry
  - 30 jobs never run more than 20 at once (the fake leaf records start and end times to a file)
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Port and fix until the tests pass. Record every fix in `AUDIT.md` as a new `fix` row.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5:** Add CI jobs for Tasks 1 to 3 and the `AGENTS.md` rows. Commit: `feat(agents,workflows): Codex runner with contract tests`.
