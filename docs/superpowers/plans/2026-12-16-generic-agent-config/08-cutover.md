# Phase 8: Cutover, the shared gate, cleanup

Read `docs/superpowers/plans/2026-12-16-generic-agent-config/README.md` (Rollback, Global Constraints).

Each agent switches on its own. Claude goes last. Before each switch, write that agent's undo commands into `docs/superpowers/plans/2026-12-16-generic-agent-config/ROLLBACK.md` and show them to the user. Each switch runs on this machine with the user present, `--dry-run` first, and the dry-run diff is read together before the real run.

### Task 1: Gemini

- [ ] **Step 1:** Append to `ROLLBACK.md`: remove the `~/.gemini/config/plugins/melvin` link, restore `~/.gemini/config/plugins/melvin-dev-kit` from the state-dir backup the dry-run reports (`shared_config/.sync-state/gemini/backup/<stamp>/.gemini/config/plugins/melvin-dev-kit`), and restore `~/.gemini/antigravity-cli/settings.json` from its `.bkp`.
- [ ] **Step 2:** Run `melvin-config agents sync --agent gemini --dry-run`. Read the diff with the user. Expected: no line touches `mcp_config.json`, `mcp_oauth_tokens.json` or `trustedWorkspaces`.
- [ ] **Step 3:** Run it for real. Then in Antigravity:
  - (a) the 11 skills are listed once, from `~/.agents/skills`, with none under the `melvin` plugin
  - (b) `git init` inside a repo is denied by `deny-git-init-in-repo`
  - (c) a commit whose message says `every caller` is denied by `ask-prose-claims`
  - (d) `in-depth-review` on a small fixture branch runs `review_roles.py` and returns findings
- [ ] **Step 4:** Add `gemini` to the `MELVIN_AGENTS` fallback in `internal/cmd/root.go`, with a test. Commit: `feat(agents): Gemini cutover`.

### Task 2: Codex

- [ ] **Step 1:** Append to `ROLLBACK.md`:
  - restore `~/.codex/config.toml` and `~/.codex/hooks.json` from their `.bkp` files
  - re-point `~/.agents/skills/<skill>` and `~/.codex/agents/<agent>.toml` at `~/.codex/claude-migration/project/...` (list each link)
  - `~/.codex/claude-migration` stays on disk until Task 5
- [ ] **Step 1a:** Before switching Codex, verify two things on the real Codex. Every Codex coverage claim in AUDIT.md ("Permission translation") depends on both answers:
  - A command matched by `prefix_rule(decision="allow")` still runs inside the `migration-pilot` sandbox. Test it with `cat ~/.ssh/x` under a `cat` allow. Expected: the read is denied.
  - How a compound or shell-wrapped command (`git add x && git commit`) is matched against `prefix_rule`.
  - Whether `migration-pilot` filesystem denies accept globs. If they do, add a `~/.netrc*` profile deny, which re-enables the Codex allows that `Bash(* ~/.netrc*)` currently downgrades.
  - Whether the shell CWD persists in Codex. Run `cd /tmp` and then `pwd` as two separate calls. Then update the "Shell working directory" section of `shared_config/.agents/agent-tools/codex.md` with the answer. It currently says to treat the directory as not persisting.
  If any answer is worse than the AUDIT.md assumption, stop and change the translator before the cutover.
- [ ] **Step 2:** Dry-run and read it together. Expected: the three misplaced keys move. `[mcp_servers.*]`, `[projects.*]`, `[marketplaces.*]`, `[plugins.*]` and `[hooks.state.*]` are unchanged. The herdr hook stays.
- [ ] **Step 3:** Run it for real. Re-trust the hooks in Codex. Then check:
  - `/status` shows profile `migration-pilot` and approval `on-request`
  - the same (a) to (c) checks as Task 1 Step 3
  - `node ~/.codex/workflows/run.mjs review-roles` on a fixture diff returns the contract shape
- [ ] **Step 4:** Add `codex` to the `MELVIN_AGENTS` fallback, with a test. Commit: `feat(agents): Codex cutover`.

### Task 3: Claude

**Files:**
- Modify: `internal/cmd/setup.go`, `internal/cmd/claude.go` (`claude sync` and setup use `ClaudeTarget`. `ClaudeLegacyTarget` stays reachable with `--legacy-layout` until Task 5)
- Test: `internal/cmd/setup_orchestration_test.go`, `internal/cmd/claude_test.go`

- [ ] **Step 1:** Append to `ROLLBACK.md`: `melvin-config claude sync --legacy-layout`. That relinks or copies from `shared_config/.claude` and restores `settings.json` hook paths. Plus the `.bkp` paths the dry-run reports.
- [ ] **Step 2: Write failing tests:**
  - `TestClaudeSync_DefaultUsesNewLayout`
  - `TestClaudeSync_LegacyLayoutFlag`
- [ ] **Step 3:** Implement. Run `go test ./...`. Expected: PASS.
- [ ] **Step 4:** On this machine (copy mode), run `melvin-config claude sync --dry-run`. With the user, read every hunk. Expected:
  - hook command paths change
  - `skills` entries re-point to `shared_config/.agents/skills`
  - the drift already in `~/.claude` (for example `agents/fix-implementer.md`) shows as local-only and isn't deleted
  - no other permission or setting changes
- [ ] **Step 5:** Run it for real. In a new Claude Code session, check:
  - a `git init` in a repo is denied
  - a commit with `every caller` in the message is denied
  - `/rpe` loads
  - `in-depth-review` on a fixture branch runs the `review-roles` workflow
  - `review-and-fix` writes `usage kind=review-roles` lines (proving `usage-lines.py` fired)
- [ ] **Step 6:** Commit: `feat(claude): Claude cutover to the shared layout`.

### Task 4: `require-review-ask` for every agent

This is a deliberate behavior change for Claude and Codex, approved in `DESIGN.md`.

**Files:**
- Create: `shared_config/.agents/hooks/require-review-ask.py` (from the Gemini port, on `hooklib`)
- Modify: `shared_config/.agents/hooks/registry.json`:
  - claude: `PreToolUse`, matcher `Workflow`, fires when the workflow name or script is `review-roles`
  - codex: `PreToolUse`, matcher `^Bash$`, fires when the command runs `run.mjs review-roles`
  - gemini: `run_workflow`, fires when `ScriptPath` basename is `review_roles.py`
- Test: `tests/require_review_ask_test.sh`

- [ ] **Step 1: Write failing tests** from the Gemini hook's logic, one per agent payload shape:
  - two consecutive `any_logic_change=false` iterations without a `user-decision iter=<N> locus=run` line deny the next launch
  - an `ask-suppressed iter=<N>` line allows it
  - a Step 2 `user-decision` with a file locus doesn't clear it
  - three consecutive iterations with self-inflicted findings over half of kept deny
  - no run marker allows
  - a non-review workflow allows
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement, regenerate (`agents generate`), and resync all three agents.
- [ ] **Step 4:** Run every suite and `agents generate --check`. Expected: PASS. Add the hook to the `AGENTS.md` hooks section and `shared_config/.agents/AGENTS.md` "Commit-time checks" list.
- [ ] **Step 5:** Commit: `feat(agents,hooks): require the Step 3 ask before another review round`.

### Task 5: Remove the old trees (only after the user says so)

- [ ] **Step 1:** Ask the user whether one week of use on all three agents is enough, or how long to wait. Stop until they answer.
- [ ] **Step 2:** Delete `shared_config/.claude/`, keeping its `.sync-state/` by moving it to `shared_config/.sync-state/claude/`. Delete `ClaudeLegacyTarget`, `--legacy-layout`, `tests/claude_frozen_test.sh`, the `old` CI matrix rows, and the `HOOK_ROOT`/`SKILLS_ROOT` fallbacks to the old tree.
- [ ] **Step 3:** Ask before deleting `~/.codex/claude-migration` and `~/Desktop/gemini_conf`. Those are outside the repo and belong to the user.
- [ ] **Step 4:** Run `go test ./...`, `golangci-lint run`, every `tests/*.sh`, and `agents generate --check`. Expected: PASS.
- [ ] **Step 5:** Rewrite the `AGENTS.md` sections that name `shared_config/.claude` (Layout, Claude Code config sync, Claude Code hooks and review-skill internals, Keep this file fresh table), and the `README.md` commands table. Commit: `chore(agents): remove the pre-migration Claude tree`.
