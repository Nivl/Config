# Phase 1: Baseline, port audit and guard tests

Read `docs/superpowers/plans/2026-12-16-generic-agent-config/README.md` (Global Constraints) and `docs/superpowers/plans/2026-12-16-generic-agent-config/DESIGN.md` first.

### Task 1: Freeze the baseline

**Files:**
- Create: `docs/superpowers/plans/2026-12-16-generic-agent-config/BASELINE`
- Create: `tests/claude_frozen_test.sh`
- Modify: `.github/workflows/tests.yml` (job `claude-frozen`)

**Interfaces:**
- Produces: `docs/superpowers/plans/2026-12-16-generic-agent-config/BASELINE`, one line, the full SHA of HEAD when this task starts.

- [ ] **Step 1:** Write `docs/superpowers/plans/2026-12-16-generic-agent-config/BASELINE` with the output of `git rev-parse HEAD`.
- [ ] **Step 2: Write the failing test.** `tests/claude_frozen_test.sh` runs `git diff --quiet "$(cat docs/superpowers/plans/2026-12-16-generic-agent-config/BASELINE)" -- shared_config/.claude ':!shared_config/.claude/.sync-state'`. Exit non-zero means fail, printing `shared_config/.claude changed since baseline`. Check it fails by touching a file under `shared_config/.claude/skills/rpe/SKILL.md` in the working tree, then restore the file.
- [ ] **Step 3:** Run `bash tests/claude_frozen_test.sh`. Expected: PASS on a clean tree.
- [ ] **Step 4:** Add the `claude-frozen` job to CI. Add the row to `AGENTS.md` "Tests & CI".
- [ ] **Step 5:** Commit: `test(agents): freeze shared_config/.claude at the migration baseline`.

### Task 2: Audit both ports against the baseline

The output is a decision record, not code. Later phases read it.

**Files:**
- Create: `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`
- Create: `docs/superpowers/plans/2026-12-16-generic-agent-config/audit/` (raw diffs, one file per ported file, gitignored. Add `docs/superpowers/plans/2026-12-16-generic-agent-config/audit/` to `.gitignore`)

**Interfaces:**
- Produces: `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`, a table with one row per difference: `| agent | file | hunk summary | class | reason |`. `class` is one of `adapt` (a needed agent adaptation, kept in that agent's adapter or reference page), `fix` (a real bug fix, applied to the shared copy), `regression` (dropped), `extra` (content not on the baseline, dropped) or `user` (needs the user).

- [ ] **Step 1:** Diff only these Gemini paths, and read nothing else from `~/Desktop/gemini_conf`: `config/plugins/melvin-dev-kit/{skills,hooks,rules,hooks.json,plugin.json}` against `shared_config/.claude/{skills,hooks,AGENTS.md,settings.json}`. Use `diff -ru`, with output into `docs/superpowers/plans/2026-12-16-generic-agent-config/audit/gemini-*.diff`.
- [ ] **Step 2:** Diff `~/.codex/claude-migration/project/{.agents/skills,.codex/hooks,.codex/agents,.codex/workflows,AGENTS.md}` the same way, into `docs/superpowers/plans/2026-12-16-generic-agent-config/audit/codex-*.diff`. Read `~/.codex/config.toml` only to record the misplaced keys. Copy no `[mcp_servers]` content.
- [ ] **Step 3:** Classify every hunk into `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`. These rows are pinned by the spec:
  - `take-over/RECORD.md` and `take-over/classify-commits.py`: `extra`.
  - Codex `in-depth-review/COLLECTING.md`, `roles/10-ticket.md`, `roles/04-prior-pr.md` shrinkage: `regression`.
  - Gemini removal of `read-guard`, `write-under-roots`, `usage-lines`: `adapt` (Claude-only hooks, see Phase 2 Task 1).
  - Gemini `require-review-ask.py`: `fix`, adopted in Phase 8 Task 4.
  - Gemini fresh-shell CWD rewrites: `adapt`.
  - Codex removal of transcript provenance checks: `adapt`, as a capability switch (Phase 2).
- [ ] **Step 4:** List every `user` row at the top of `AUDIT.md`. Stop and ask the user about them before Phase 2.
- [ ] **Step 5:** Commit `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md` and the `.gitignore` line: `docs(agents): audit the Gemini and Codex ports against the baseline`.

### Task 3: Guard tests for the new trees

**Files:**
- Create: `tests/agents_limits_test.sh`
- Create: `tests/agents_no_secrets_test.sh`
- Modify: `.github/workflows/tests.yml` (jobs `agents-limits`, `agents-no-secrets`)

**Interfaces:**
- Produces: two suites later phases must keep green. Both pass vacuously while `shared_config/.agents` doesn't exist.

- [ ] **Step 1: Write `tests/agents_limits_test.sh`.** It walks `shared_config/.agents/skills/*/`, and these are its assertions, each a separate `fail` line naming the file:
  - `SKILL.md` size `<= 24000` bytes
  - every other `*.md` size `<= 46080` bytes and line count `<= 800`
  - frontmatter `name` matches `^[a-z0-9-]{1,64}$` and equals the directory name
  - `description` length `<= 1024`
  - each generated rules file (`shared_config/claude_new/AGENTS.md`, `shared_config/.codex/AGENTS.md`, `shared_config/.gemini/rules/AGENTS.md`) size `<= 24000` when it exists

  Fixture cases go under `/tmp/claude/agents_limits.XXXXXX`, driven by `AGENTS_ROOT`: a 24,001-byte `SKILL.md` fails, a 24,000-byte one passes, an 801-line page fails, a name `Bad_Name` fails.
- [ ] **Step 2: Write `tests/agents_no_secrets_test.sh`.** It runs over `git ls-files shared_config/.agents shared_config/.codex shared_config/.gemini shared_config/claude_new future`. It fails on any of:
  - a line matching `(?i)(api[_-]?key|secret|token|password|bearer)\s*[:=]\s*["']?[A-Za-z0-9_\-]{16,}`
  - a `-----BEGIN [A-Z ]*PRIVATE KEY-----` line
  - a TOML `[mcp_servers` table
  - any file named `mcp_config.json`, `auth.json` or `mcp_oauth_tokens.json`

  Fixture cases: one per pattern fails, and `op://vault/item/field` passes.
- [ ] **Step 3:** Run both. Expected: PASS (fixtures included).
- [ ] **Step 4:** Add both CI jobs and the `AGENTS.md` "Tests & CI" rows.
- [ ] **Step 5:** Commit: `test(agents): size-limit and no-secrets guards for the shared config`.
