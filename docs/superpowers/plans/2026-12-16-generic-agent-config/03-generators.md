# Phase 3: Generators for rules, custom agents, permissions and hook registration

Read `docs/superpowers/plans/2026-12-16-generic-agent-config/README.md` (Global Constraints, Review Focus 5).

Everything this phase writes is committed under `shared_config/{claude_new,.codex,.gemini}`. Nothing is installed into a home dir yet.

**Package layout:**
- `internal/agents/permset`: the `permissions.json` schema
- `internal/agents/gen`: pure generators, `[]byte` in and `[]byte` out
- `internal/cmd/agents.go`: `melvin-config agents generate [--check]`

Generated files start with no header comment, because JSON can't carry one and Claude parity needs exact bytes. The drift test is the guard instead.

**Hook command paths** in generated files are written as `$HOME/.melvin/config/shared_config/...`. The same literal works on every machine and in CI, which keeps `--check` stable.

### Task 1: `permset` schema seeded from today's Claude settings

**Files:**
- Create: `internal/agents/permset/permset.go`, `permset_test.go`
- Create: `shared_config/.agents/permissions.json`

**Interfaces:**
- Produces:
  ```go
  type Agent string // "claude" | "codex" | "gemini"
  type Lists struct { Allow, Ask, Deny []string } // Claude rule syntax: Bash(...), Read(...), WebFetch(domain:...), Skill(...)
  type File struct {
      Shared Lists
      PerAgent map[Agent]Lists // JSON keys "claude", "codex", "gemini"
      AdditionalDirectories []string
  }
  func Load(path string) (*File, error)
  func (f *File) Save(path string) error            // sorted, deduped, 2-space indent, trailing newline (same as perms.Settings.Save)
  func (f *File) Effective(a Agent) Lists           // Shared ∪ PerAgent[a], per list, sorted, deduped
  ```
- Seeding rule: every rule from today's `settings.json` is seeded into `claude`. `additionalDirectories` is copied too. Task 3 Step 5 moves the rules every agent can express into `shared`, once the translators exist.

- [ ] **Step 1: Write failing tests:**
  - `TestEffective_UnionsSharedAndAgent` (shared allow `Bash(ls *)` + claude allow `Skill(x)` gives `[Bash(ls *), Skill(x)]`)
  - `TestSave_RoundTripIsStable`
  - `TestSeed_EffectiveClaudeEqualsBaselineSettings`, which loads `shared_config/.claude/settings.json` and asserts `Effective("claude")` equals its allow, ask and deny lists exactly
- [ ] **Step 2:** Run `go test ./internal/agents/permset/...`. Expected: FAIL.
- [ ] **Step 3:** Implement. Write `permissions.json` with a one-off `go test -run TestSeed -update` flag. That flag is a test-only helper and stays out of the binary.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(agents): permissions.json shared schema seeded from Claude settings`.

### Task 2: Rules and custom-agent generators

**Files:**
- Create: `internal/agents/gen/rules.go`, `rules_test.go`
- Create: `internal/agents/gen/agents.go`, `agents_test.go`
- Create: `shared_config/.agents/AGENTS.md` (core), `shared_config/claude_new/AGENTS.fragment.md`, `shared_config/.codex/AGENTS.fragment.md`, `shared_config/.gemini/AGENTS.fragment.md`
- Create: `shared_config/.agents/agents/<name>.md` for the six baseline agents in `shared_config/.claude/agents/`
- Create: `shared_config/claude_new/CLAUDE.md` (copy of the baseline, `@AGENTS.md`)

**Interfaces:**
- Produces:
  ```go
  // Rules renders a fragment. Each line `<!-- agents:section "<H2 title>" -->` is replaced by
  // that `## <H2 title>` section of core, verbatim. Core sections the fragment doesn't reference
  // are appended in core order. An unknown title is an error.
  func Rules(core, fragment []byte) ([]byte, error)
  type AgentDef struct { Name, Description string; Claude map[string]any; Codex map[string]any; Body string }
  func ParseAgentDef(src []byte) (AgentDef, error)   // frontmatter: name, description, claude:{...}, codex:{...}
  func ClaudeAgent(d AgentDef) []byte                 // Claude .md: frontmatter name, description, then d.Claude keys in source order
  func CodexAgent(d AgentDef) []byte                  // .toml in the Codex port's field set
  func GeminiPersona(d AgentDef) []byte               // the Gemini port's references/<name>.md shape
  ```
- Split rule for the rules files:
  - A baseline `AGENTS.md` section that names a Claude-only mechanism goes in `claude_new/AGENTS.fragment.md` verbatim: `No redundant cd`, `No reasoning or code snippets inside Bash commands`, `Redirects go at the end of a command`.
  - Everything else goes in the core.
  - The Codex and Gemini fragments get their port's rewritten versions (fresh-shell CWD for Gemini) per the `adapt` rows in `AUDIT.md`.

- [ ] **Step 1: Write failing tests:**
  - `TestRules_ClaudeParity`: `Rules(core, claudeFragment)` is byte-equal to `shared_config/.claude/AGENTS.md`
  - `TestRules_UnknownSectionErrors`
  - `TestRules_UnreferencedAppended`
  - `TestClaudeAgent_Parity`: for each of the six agents, `ClaudeAgent(ParseAgentDef(.agents/agents/x.md))` is byte-equal to `shared_config/.claude/agents/x.md`
  - `TestCodexAgent_FieldSet`: the toml parses and has the keys the Codex port's file has, with the same values except where `AUDIT.md` says `fix`
- [ ] **Step 2:** Run `go test ./internal/agents/gen/...`. Expected: FAIL.
- [ ] **Step 3:** Implement. Use `gopkg.in/yaml.v3` only if `go.mod` already has a YAML library. Otherwise parse the small frontmatter by hand and say so in a `ponytail:` comment.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(agents): generate rules files and custom agents per agent`.

### Task 3: Permission and hook-registration translators

**Files:**
- Create: `internal/agents/gen/perms_codex.go`, `perms_gemini.go`, `perms_claude.go` and their tests
- Create: `internal/agents/gen/hooks.go`, `hooks_test.go`
- Create: `shared_config/.agents/hooks/registry.json`
- Create: `shared_config/claude_new/settings.base.json`

**Interfaces:**
- `registry.json`: `[{"hook": "ask-prose-claims", "file": ".agents/hooks/ask-prose-claims.py", "claude": {"event":"PreToolUse","matcher":"Bash"}, "codex": {"event":"PreToolUse","matcher":"^Bash$"}, "gemini": {"event":"PreToolUse","matcher":"run_command"}}, ...]`. Order equals today's `settings.json` order for Claude. An agent key is missing when that agent doesn't register the hook. The Claude-only hooks use `"file": "claude_new/hooks/<h>.py"`.
- Produces:
  ```go
  type Gap struct { Rule, List, Reason string }
  func ClaudeSettings(base []byte, eff permset.Lists, addDirs []string, reg []HookEntry) ([]byte, error)
  func CodexRules(eff permset.Lists) (rules []byte, gaps []Gap)   // prefix_rule(pattern=[...], decision="allow"|"prompt"|"forbidden")
  func CodexProfile(eff permset.Lists) (toml []byte, gaps []Gap)  // top-level keys only, written as TOML dotted keys so the block is safe at the top of config.toml:
                                                                  // approval_policy = "on-request", default_permissions = "migration-pilot", sandbox_mode = "workspace-write",
                                                                  // permissions.migration-pilot.extends = ":workspace", and permissions.migration-pilot.filesystem."<path>" = "deny" for each
                                                                  // Read(...) deny rule plus the baseline sandbox.filesystem.denyRead. Also the :workspace_roots denies and
                                                                  // network.enabled = false, matching today's ~/.codex/config.toml profile.
  func GeminiPermissions(eff permset.Lists) (allow []string, gaps []Gap) // command(...), read_file(...), write_file(...), read_url(...)
  func CodexHooks(reg []HookEntry) []byte
  func GeminiHooks(reg []HookEntry) []byte                        // the melvin-dev-kit hooks.json shape, keyed by hook name
  func GapsMarkdown(agent string, gaps []Gap) []byte
  ```
- Translation table:
  - `Bash(<tokens> *)` and `Bash(<tokens>)` become Codex `prefix_rule` patterns, with the trailing `*` dropped, and Gemini `command(<tokens>)`.
  - A `Bash(...)` with `*` anywhere but the end is a gap for both.
  - `Read(<path>)` deny becomes a Codex profile deny, and is a gap for Gemini.
  - `WebFetch(domain:<h>)` allow becomes Gemini `read_url(<h>)`, and is a Codex gap (its network is disabled).
  - `Skill(...)` is a gap for both.
  - Decision map: allow is `allow`, ask is `prompt` for Codex (Gemini has no ask, so ask is a gap), deny is `forbidden`.
- Claude hook command: `$HOME/.melvin/config/shared_config/<file>`. Codex: `python3 $HOME/.melvin/config/shared_config/<file> --agent codex`. Gemini: `python3 $HOME/.melvin/config/shared_config/<file> --agent gemini`. Phase 6 Task 4 confirms Antigravity runs this through a shell. If it doesn't, only `GeminiHooks` changes.

- [ ] **Step 1: Write failing tests:**
  - `TestClaudeSettings_Parity`: the generated settings JSON equals `shared_config/.claude/settings.json` semantically, after mapping each hook command `/Users/melvin/.melvin/config/shared_config/.claude/hooks/<h>.py` to the registry's new command. Permission lists are compared as sets, and every other key must match exactly.
  - one table test per translator row above, with exact output strings
  - `TestCodexRules_LeadingWildcardIsGap` (`Bash(* .env *)`)
  - `TestGeminiHooks_MatchesPortShape` against the port's `hooks.json` structure
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement. `settings.base.json` is the baseline `settings.json` minus `permissions.allow`, `permissions.ask`, `permissions.deny`, `permissions.additionalDirectories` and `hooks`.
- [ ] **Step 4:** Run. Expected: PASS.
- [ ] **Step 5:** Move every `claude` allow rule that is a Bash prefix rule (no leading or inner wildcard) into `shared`. `shared` means rules every agent should honor, and each agent translation fails closed, so a shared rule may be a gap or a prompt for an agent. Copy the Claude ask and deny lists into `codex`, because the Codex translation reads them. Then re-run `TestSeed_EffectiveClaudeEqualsBaselineSettings` and `TestClaudeSettings_Parity`. Expected: PASS, because Claude's effective lists are unchanged.
- [ ] **Step 6:** Commit: `feat(agents): translate permissions and hook registration per agent`.

### Task 4: `melvin-config agents generate [--check]` and the drift test

**Files:**
- Create: `internal/cmd/agents.go`, `agents_test.go`
- Modify: `internal/cmd/root.go` (register `newAgentsCmd`)
- Create (generated, committed):
  - `shared_config/claude_new/{settings.json,AGENTS.md,agents/*.md}`
  - `shared_config/.codex/{AGENTS.md,agents/*.toml,rules/melvin.rules,config.managed.toml,hooks.managed.json,PERMISSION-GAPS.md}`
  - `shared_config/.gemini/{rules/AGENTS.md,personas/*.md,settings.managed.json,hooks.json,PERMISSION-GAPS.md}`
- Modify: `.github/workflows/tests.yml` (job `agents-generated`), `tests/settings_schema_test.sh` (also check `claude_new/settings.json` hook paths, expanding `$HOME`)

**Interfaces:**
- Produces: `func agentsGenerate(ctx context.Context, cfg *appConfig, p agentsGenerateParams) error`, with `agentsGenerateParams{ Check bool }`. It writes the files listed above. With `Check`, it writes nothing, prints a unified diff (via `dryrun.NewReporter`) per stale file, and returns `errGeneratedStale`.

- [ ] **Step 1: Write failing tests:**
  - `TestAgentsGenerate_WritesAllOutputs` (temp config dir)
  - `TestAgentsGenerate_CheckCleanIsNil`
  - `TestAgentsGenerate_CheckDetectsHandEdit`: append a byte to a generated `settings.json` and get `errGeneratedStale` with that path in stderr
- [ ] **Step 2:** Run `go test ./internal/cmd/ -run AgentsGenerate`. Expected: FAIL.
- [ ] **Step 3:** Implement, then run `go run ./cmd/melvin-config agents generate` and commit the outputs.
- [ ] **Step 4:** Run `go test ./...`, `golangci-lint run`, `bash tests/settings_schema_test.sh`, `bash tests/agents_no_secrets_test.sh`, and `go run ./cmd/melvin-config agents generate --check`. Expected: all PASS.
- [ ] **Step 5:** Update `AGENTS.md` (Go packages, Layout, Tests & CI, internal/cmd row). Commit: `feat(agents): agents generate command with drift check`.
