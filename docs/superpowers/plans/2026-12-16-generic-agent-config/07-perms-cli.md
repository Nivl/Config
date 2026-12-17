# Phase 7: Permission commands for every agent

Read `docs/superpowers/plans/2026-12-16-generic-agent-config/README.md` (Global Constraints) and `README.md` "Managing Claude permissions".

### Task 1: `melvin-config agents perms`

**Files:**
- Create: `internal/cmd/agents_perms.go`, `agents_perms_test.go`
- Create: `internal/agents/permset/apply.go`, `apply_test.go`

**Interfaces:**
- Consumes: `permset.File`, `File.Effective` (Phase 3 Task 1), `perms.Variants` and `perms.Op` (existing), and `agentsGenerate` (Phase 3 Task 4).
- Produces:
  ```go
  type Scope string // "shared" | "claude" | "codex" | "gemini"
  func Add(f *File, scope Scope, list perms.ListName, ops []perms.Op, force bool) (perms.Diff, error)
  func Remove(f *File, scope Scope, list perms.ListName, ops []perms.Op) (perms.Diff, error)
  ```
  - Conflicts are checked in the effective view of every agent the scope reaches: `shared` reaches all three, and an agent scope reaches that agent. The same `*perms.ConflictError` type is returned. `--force` removes the rule from the other lists in that scope.
- CLI: `melvin-config agents perms {allow|ask|deny} {add|remove} [--scope shared|claude|codex|gemini] [--bash X] [--read X] [--fetch X] [--skill X] [--force] [--dry-run]`. The default scope is `shared`.
- After a change, it writes `permissions.json` and runs `agentsGenerate`, and commits `permissions.json` plus every generated file that changed in one commit. The subject is built by `buildCommitSubject` with the scope prefixed (`agents(perms): shared allow add 2 bash rules`). Personal computer only, as today.
- When a `shared` add produces a gap for an agent, the command prints `Not expressible for <agent>: <rule> (<reason>)`, and the rule still applies to the agents that can express it.

- [ ] **Step 1: Write failing tests**, mirroring `claude_perms_test.go`:
  - `TestAgentsPerms_SharedAddRegeneratesAllThree` (`--bash 'rg *'` lands in `claude_new/settings.json`, `.codex/rules/melvin.rules` and `.gemini/settings.managed.json`, in one commit)
  - `TestAgentsPerms_ClaudeScopeOnlyTouchesClaude`
  - `TestAgentsPerms_CrossScopeConflict` (a shared allow and a claude ask on the same rule errors without `--force`)
  - `TestAgentsPerms_GapPrinted` (`--bash '* --foo'`)
  - `TestAgentsPerms_DryRunWritesNothing`
- [ ] **Step 2:** Run `go test ./internal/... -run AgentsPerms`. Expected: FAIL.
- [ ] **Step 3:** Implement. Reuse `permsFlags`, `applyDryRunFromFlags`, `requirePersonalComputer` and `runGit` from `claude_perms.go`.
- [ ] **Step 4:** Run `go test ./...` and `golangci-lint run`. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(agents): agents perms command over permissions.json`.

### Task 2: Retarget `melvin-config claude perms`

**Files:**
- Modify: `internal/cmd/claude_perms.go`, `claude_perms_test.go`
- Modify: `README.md` ("Managing Claude permissions", Commands table)

**Interfaces:**
- `claude perms ...` keeps every flag and output line. It now calls the Task 1 code with `Scope("claude")`, so it writes `permissions.json` and regenerates instead of editing `shared_config/.claude/settings.json`. That satisfies the Phase 1 freeze.

- [ ] **Step 1:** Change the existing `claude_perms_test.go` fixtures to read the effective Claude list from `permissions.json` and `claude_new/settings.json`. Keep every assertion on output text and commit subject. Run. Expected: FAIL.
- [ ] **Step 2:** Implement the delegation.
- [ ] **Step 3:** Run `go test ./...` and `bash tests/claude_frozen_test.sh`. Expected: PASS.
- [ ] **Step 4:** Update `README.md` and `AGENTS.md` (internal/cmd and internal/claude/perms rows). Commit: `feat(claude,perms): claude perms writes the Claude scope of permissions.json`.
