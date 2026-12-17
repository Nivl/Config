# Phase 6: One sync engine, three targets

Read `docs/superpowers/plans/2026-12-16-generic-agent-config/README.md` (Global Constraints, Review Focus 1 and 2) and `AGENTS.md` "Claude Code config sync".

The setup flow keeps calling today's Claude sync until Phase 8 Task 3. This phase adds Codex and Gemini as new targets, and defines the Claude target without wiring it in.

### Task 1: Generalize the sync engine to targets (refactor, no behavior change)

**Files:**
- Create: `internal/agents/sync/target.go`
- Modify: `internal/claude/sync/{sync.go,linkdir.go,symlink.go}`, `internal/claude/sync/state/{paths.go,git.go}`
- Test: every existing `internal/claude/sync/...` test, unchanged

**Interfaces:**
- Produces:
  ```go
  type ItemKind int // KindSettings, KindFile, KindLinkedDir, KindMergedDir
  type Item struct {
      HomeRel string        // path under Target.HomeDir, e.g. "skills"
      RepoRel string        // path under the config repo, e.g. "shared_config/.agents/skills"
      LegacyRepoRel string  // optional. Where the merge base lived before this item moved. Read only when this target has no last-sync-commit.
      Kind ItemKind
  }
  type Target struct {
      Name string           // "claude" | "codex" | "gemini"
      HomeDir string        // e.g. $HOME/.claude
      StateDir string       // <configDir>/shared_config/.sync-state/<Name>. The Claude legacy target keeps shared_config/.claude/.sync-state.
      Items []Item
      Protected []string    // home-relative globs the engine refuses to read, write, link or back up
  }
  func ClaudeLegacyTarget(configDir, home string) Target // exactly today's curated set and paths
  func Sync(ctx context.Context, t Target, opts Options) (Summary, error)
  ```
- `state.Paths` gains `Target`. `git.go` builds `<sha>:<item.RepoRel>/<rel>` instead of `RepoSubdir + "/" + rel`. `RepoSubdir` stays only inside `ClaudeLegacyTarget`.
- Every target's `Protected` list includes `auth.json`, `.credentials*`, `**/mcp_oauth_tokens.json*`, `**/mcp_config.json`. The engine returns `ErrProtectedPath` before touching one.

- [ ] **Step 1:** Run `go test ./internal/claude/sync/...`. Expected: PASS. Record the count.
- [ ] **Step 2: Write failing tests:**
  - `TestClaudeLegacyTarget_MatchesCuratedItems`: the items equal today's `settingsFile`, `topFiles`, `linkedDirs` (`skills`, `workflows`) and `mergedDirs` (`agents`, `commands`), with `RepoRel` under `shared_config/.claude`
  - `TestSync_RefusesProtectedPath`: an item whose home path is `auth.json` gives `ErrProtectedPath`, and the file is unchanged
- [ ] **Step 3:** Refactor. `claude/sync.Sync(ctx, paths, opts)` becomes a thin call to `agents/sync.Sync(ctx, ClaudeLegacyTarget(...), opts)`.
- [ ] **Step 4:** Run `go test ./...` and `golangci-lint run`. Expected: PASS, with the same test count plus the new ones. Run `go run ./cmd/melvin-config claude sync --dry-run` on this machine and save its stderr before and after the refactor, to `/tmp/claude/sync-before.txt` and `/tmp/claude/sync-after.txt`. Expected: `diff` empty.
- [ ] **Step 5:** Commit: `refactor(claude,sync): sync engine over a list of targets`.

### Task 2: Codex and Gemini target definitions and first-sync behavior

**Files:**
- Modify: `internal/agents/sync/target.go`
- Modify: `.gitignore` (`shared_config/.sync-state/`)
- Test: `internal/agents/sync/target_test.go`

**Interfaces:**
- Produces:
  ```go
  func CodexTarget(configDir, home string) Target
  func GeminiTarget(configDir, home string) Target // items are finalized in Task 4
  func ClaudeTarget(configDir, home string) Target // new layout, used from Phase 8 Task 3
  ```
- Codex items. The home is `$HOME/.codex`, and `../.agents/skills` is reached as an item whose `HomeRel` is `../.agents/skills`:
  - `AGENTS.md` (file)
  - `agents` (linked)
  - `workflows` (linked)
  - `rules/melvin.rules` (file)
  - `../.agents/skills` (linked)
  - `config.toml` and `hooks.json` are handled by Task 3, not as items
- Claude items:
  - `settings.json` from `claude_new/settings.json` (settings), legacy `shared_config/.claude/settings.json`
  - `AGENTS.md`, `CLAUDE.md` from `claude_new/` (file), legacy under `shared_config/.claude/`
  - `skills` from `.agents/skills` (linked)
  - `workflows` from `claude_new/` (linked)
  - no `hooks` item, because `settings.json` calls hooks by their repo path, and `~/.claude/hooks` holds content the repo doesn't own
  - `agents`, `commands` from `claude_new/` (merged), legacy `shared_config/.claude/agents`, `shared_config/.claude/commands`
- First sync (no `last-sync-commit`):
  - With `LegacyRepoRel` set and the legacy target's `last-sync-commit` present, the base is the legacy path at that SHA.
  - Otherwise there's no base. Every file that differs from the repo is a true conflict and goes through the existing prompter (`--merge-resolution` applies).
  - Linked dirs replace only entries the repo owns by name.

- [ ] **Step 1: Write failing tests** with a temp HOME:
  - `TestCodexFirstSync_ExistingAgentsMdPrompts` (a differing `~/.codex/AGENTS.md` prompts, and `skip` leaves it untouched with `HadSkips`)
  - `TestCodexFirstSync_KeepsForeignSkills` (`~/.agents/skills/mlflow-onboarding` survives, and `~/.agents/skills/fix-pr` becomes a link into the repo)
  - `TestClaudeTarget_LegacyBaseUsed` (old state at SHA X plus a home file equal to the old content means a clean take-remote with no prompt)
  - `TestClaudeTarget_ParityOnFixtureHome`: a fixture home synced by `ClaudeLegacyTarget` at the baseline and one synced by `ClaudeTarget` end with the same files, link targets aside
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `go test ./...`. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(agents,sync): Codex and Claude targets with first-sync rules`.

### Task 3: Codex `config.toml` and `hooks.json`, managed parts only

**Files:**
- Modify: `internal/managedblock/managedblock.go` (add `UpsertOpts.Position`, `PositionBottom` default, `PositionTop`)
- Create: `internal/agents/sync/codexconfig.go`, `codexconfig_test.go`
- Create: `internal/agents/sync/hooksjson.go`, `hooksjson_test.go`

**Interfaces:**
- Produces:
  ```go
  // CodexConfig upserts shared_config/.codex/config.managed.toml as a managed block at the top of
  // ~/.codex/config.toml. On the first run it also removes, after a .bkp backup in the target StateDir:
  // the unfenced [permissions.migration-pilot*] tables, and approval_policy, default_permissions and
  // sandbox_mode inside [plugins."warp@codex-warp"]. The same keys at the top level outside the block
  // are also removed. Every other line is preserved byte for byte.
  func CodexConfig(path string, managed []byte, opts UpsertOpts) error
  // MergeHooksJSON keeps every hook entry whose command does not contain "/.melvin/config/shared_config/",
  // drops owned entries no longer generated, and adds the generated ones, in generated order after foreign entries.
  func MergeHooksJSON(existing, generated []byte) ([]byte, error)
  ```
- After any change to `hooks.json`, sync prints: `Codex hooks changed. Open Codex and re-trust the hooks in /hooks.` (Codex keys trust by hook position in `hooks.state`.)

- [ ] **Step 1: Write failing tests** with a fixture copy of today's `~/.codex/config.toml` structure (no MCP URLs copied in, using placeholder server names):
  - `TestCodexConfig_MovesMisplacedKeys` (the warp table loses the three keys, and the managed block at the top has `sandbox_mode = "workspace-write"`)
  - `TestCodexConfig_KeepsTrustMcpMarketplacesHooksState` (those sections are byte-identical after)
  - `TestCodexConfig_Idempotent` (a second run is a no-op, with mtime preserved)
  - `TestCodexConfig_ParsesAsToml`, using the `codex` binary when present (`codex --version` succeeds) and skipped otherwise
  - `TestMergeHooksJSON_KeepsHerdr`
  - `TestMergeHooksJSON_DropsStaleOwned`
  - `TestManagedblock_PositionTop`
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `go test ./...`. Expected: PASS. Then run `--dry-run` against this machine's real `~/.codex` and read the diff. Only the expected lines may change.
- [ ] **Step 5:** Commit: `feat(agents,sync): managed Codex config and hooks merge`.

### Task 4: Gemini spike, then target

**Files:**
- Create: `docs/superpowers/plans/2026-12-16-generic-agent-config/GEMINI-SPIKE.md` (findings)
- Modify: `internal/agents/sync/target.go` (`GeminiTarget`)
- Create: `internal/agents/sync/geminisettings.go`, `geminisettings_test.go`
- Create: `shared_config/.gemini/plugin.json` (`{"name": "melvin-dev-kit"}`)

**Interfaces:**
- Produces: `func MergeGeminiPermissions(existing []byte, managed []string, prevManaged []string) ([]byte, error)`. It sets `permissions.allow` to (existing minus prevManaged) plus managed, sorted. Every other key is preserved. `prevManaged` is read from and written to `<StateDir>/managed-permissions.json`.

- [ ] **Step 1: Spike** (throwaway, in a copy of `~/.gemini/config/plugins` under `/tmp/claude/gemini-spike`, pointed at by Antigravity only if it supports a plugin-dir override. Otherwise do it live with the user watching). Answer in `GEMINI-SPIKE.md`:
  - (a) Does Antigravity load `skills/<x>` when `<x>` is a symlink?
  - (b) Does it load `rules/AGENTS.md` and `hooks.json` when they're symlinks?
  - (c) Does a hook `command` run through a shell, so `$HOME` expands?
  - (d) With `~/.gemini/skills -> ~/.agents/skills` present, does a skill appear twice?
  - (e) Does a `*.bkp` directory under `plugins/` load as a plugin?
- [ ] **Step 2:** From the answers, fix `GeminiTarget`:
  - home `$HOME/.gemini/config/plugins/melvin-dev-kit`
  - items `plugin.json`, `hooks.json`, `rules/AGENTS.md` (file), `skills` (linked if (a), copied otherwise)
  - settings path `$HOME/.gemini/antigravity-cli/settings.json`, through `MergeGeminiPermissions`
  - backups always in `StateDir`, never under `plugins/` when (e) is yes
  - if (c) is no, change `GeminiHooks` (Phase 3) to plugin-relative wrapper scripts and regenerate
- [ ] **Step 3: Write failing tests:**
  - `TestMergeGeminiPermissions_KeepsUserEntries` (`write_file(/Users/melvin/.rush)` survives)
  - `TestMergeGeminiPermissions_DropsRemovedManaged`
  - `TestMergeGeminiPermissions_KeepsTrustedWorkspacesAndModel`
  - `TestGeminiTarget_ExistingPluginDirBackedUpToStateDir`
- [ ] **Step 4:** Implement, then run `go test ./...`. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(agents,sync): Gemini plugin target` (and `docs(agents): Gemini spike findings`).

### Task 5: `melvin-config agents sync` and setup wiring

**Files:**
- Modify: `internal/cmd/agents.go`, `internal/cmd/setup.go`, `internal/cmd/root.go`
- Test: `internal/cmd/agents_test.go`, `internal/cmd/setup_orchestration_test.go`

**Interfaces:**
- Produces:
  - `melvin-config agents sync [--agent codex|gemini|claude ...] [--personal] [--merge-resolution X] [--dry-run]`
  - `--agent` is repeatable. The default is every agent in the resolved `MELVIN_AGENTS` list.
  - New knob: flag `--agents` on `setup` and `agents sync`, env `MELVIN_AGENTS`, a comma list. Until Phase 8 the fallback is `claude`. `claude` in the list means today's legacy Claude sync until Phase 8 Task 3 flips it.
  - `claude` with the new target is reachable only by `--agent claude --new-layout` until Phase 8.
  - Resolved in `RunE` via `resolveString`, and threaded through `setupParams.Agents []string`.
- `setup` runs, in order: the legacy Claude sync (unchanged), then `agents generate --check` (fails setup with a pointer to `agents generate` when stale), then each non-Claude agent in the list whose home dir exists. An agent whose home dir is missing is skipped with a one-line note.

- [ ] **Step 1: Write failing tests:**
  - `TestSetup_DefaultAgentsRunsOnlyLegacyClaude`
  - `TestSetup_AgentsEnvAddsCodex`
  - `TestSetup_FlagWinsOverEnv`
  - `TestSetup_MissingHomeSkipped`
  - `TestAgentsSync_ClaudeNewLayoutRequiresFlag`
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement. Add `MELVIN_AGENTS` to the `install.bootstrap.sh` re-exec propagation.
- [ ] **Step 4:** Run `go test ./...`, `golangci-lint run`, and `bash tests/*.sh` (each alone). Expected: PASS.
- [ ] **Step 5:** Update `AGENTS.md` (Bootstrap flow, Env vars + flags, Go packages, Claude Code config sync). Commit: `feat(agents): agents sync command and MELVIN_AGENTS setup knob`.
