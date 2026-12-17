# Multi-agent config: design

Status: approved by the user on 2026-12-15. The step-by-step plan comes after this is approved, in `docs/superpowers/plans/2026-12-16-generic-agent-config/`.

## Intent

The repo holds one curated Claude Code config (`shared_config/.claude`). Two ports of it exist outside the repo, one for Gemini (Antigravity) and one for Codex. Keeping three copies by hand means every fix is made three times, or isn't. The goal is one source of skills, rules, hooks and permissions that each agent reads in its own way. The Go app (`melvin-config`) installs it the way it installs the Claude config today (symlink on a personal computer, copy and 3-way merge otherwise).

A fix to a skill is made once and is live in every agent.

## Goals

- One copy of each skill, under `shared_config/.agents/skills`, used by Claude, Codex and Gemini.
- One copy of the global rules (today's `shared_config/.claude/AGENTS.md`).
- One copy of each hook's logic, with a thin per-agent input/output layer.
- One permission list. `melvin-config` writes it into each agent's native format, so adding a permission once adds it everywhere.
- Per-agent folders hold only what can't be shared: `shared_config/.codex`, `shared_config/.gemini`, `shared_config/claude_new`.
- The setup flow (symlink or copy/merge, dry-run, flags and env vars) works for all three agents.

## Non-goals

- Changing what any skill does. This is a port, not a rewrite. Restructuring is only the splitting Gemini's size limit forces.
- Touching `shared_config/.claude` or the live `~/.claude` before the cutover step. Both keep working unchanged until then.
- Making the Codex or Gemini workflow engines behave identically to Claude's `Workflow` tool. Each one only has to give the skill the same barrier and the same result shape.
- Supporting agents other than these three.

## Anti-goals (a failure even if it works)

- Any Claude behavior lost: a hook that stops firing, a gate that stops denying, a skill step that disappears, or a permission that changes.
- Three copies again under a new name, for example generated skill copies that someone edits by hand.
- A sync step that writes into `~/.claude`, `~/.codex` or `~/.gemini` without the same backup and dry-run guarantees the Claude sync has.

## Constraint: no auth in the repo

- Nothing auth-related goes into `shared_config/` or into any generated file. That covers MCP server configs and their OAuth state, API keys, tokens, and login files.
- MCP server definitions stay outside the managed set for every agent. Examples: `[mcp_servers.*]` in `~/.codex/config.toml`, and Gemini's `mcp_config.json` and plugin `mcp_config.json` files. The Go app neither reads nor writes them.
- Auth files are never read, copied, linked or backed up by the sync. Examples: `~/.codex/auth.json`, `~/.gemini/antigravity-cli/mcp_oauth_tokens.json` and its lock files, and `~/.claude/.credentials*`. The Gemini port folder on the Desktop contains such files, so the regression check reads only its `skills/`, `hooks/`, `rules/`, `hooks.json` and `plugin.json`.
- If a future setting needs a secret, it's referenced at runtime through 1Password (`op run` with an `op://` reference), never stored.
- A test fails if a committed file under `shared_config/.agents`, `.codex`, `.gemini` or `claude_new` matches a secret-shaped pattern or contains an `mcp_servers` table or `mcp_config` file.

- **Baseline.** This branch's `shared_config/.claude` is the reference. The ports were made from it. Content in a port that isn't on this branch (for example `take-over/RECORD.md` and `take-over/classify-commits.py`, which exist only on the `20261020` branch) is dropped.
- **Gemini port** (`~/Desktop/gemini_conf/config/plugins/melvin-dev-kit`, tested by the user):
  - It's an Antigravity plugin: `plugin.json`, `hooks.json`, `rules/AGENTS.md`, `skills/`.
  - Hooks use the `run_command` and `run_workflow` matchers and a camelCase payload (`toolCall.args.CommandLine`, `conversationId`). They emit `{"decision":"deny","reason":...}`. `hooks/_agy_hook.py` is the shared adapter.
  - `run_command` starts a fresh shell on every call. The CWD does not persist.
  - The workflows were rewritten as Python `run_workflow` scripts: `in-depth-review/scripts/review_roles.py` and `work-on/scripts/work_on_validate.py`.
  - Custom agents became reference personas under `skills/*/references/`.
  - It dropped `read-guard`, `write-under-roots` and `usage-lines`. It added `require-review-ask.py`, a new Step 3 gate.
  - Large skills were split, but `pr-review` (35 KB), `in-depth-review` (37 KB) and `gh-style-review` (32 KB) are still over Gemini's 24,000-byte inline limit.
- **Codex port** (`~/.codex/claude-migration/project`, symlinked from `~/.agents/skills` and `~/.codex/agents`, untested):
  - Skills are mostly verbatim. Some files lost content. `in-depth-review/COLLECTING.md` went from 5,960 to 427 bytes, `roles/10-ticket.md` from 3,713 to 1,035, and `roles/04-prior-pr.md` from 2,508 to 1,023.
  - Agents are `.toml` files. Workflows are Node runners (`.codex/workflows/*.mjs`) that start CLI worker processes.
  - Hooks live in `~/.codex/hooks.json`, with matcher `^Bash$`, plus a SessionStart `session.py`.
  - `~/.codex/config.toml` puts `sandbox_mode`, `approval_policy` and `default_permissions` under `[plugins."warp@codex-warp"]`. There they don't act as top-level settings, and `approval_policy` is also set at the top with a different value.
- **Gemini limits:**
  - Inline SKILL.md and rule-file ceiling: 24,000 bytes.
  - One read call returns at most 800 lines or 46,080 bytes.
  - Skill names allow up to 64 characters of `a-z 0-9 -`. Descriptions are around 1,024 characters.
  - A shared 20,000-token startup metadata budget.
- **This machine** runs copy mode (`PERSONAL_COMPUTER=false`). `~/.claude` has already drifted from the repo. It still holds `agents/fix-implementer.md`, which was deleted in the repo, and its `AGENTS.md` is 33 KB against 19 KB in the repo.
- **Claude sync today** (`internal/claude/sync`) has a curated set hardcoded around `state.RepoSubdir = "shared_config/.claude"`, with `linkedDirs` and `mergedDirs` lists, and sync state in `shared_config/.claude/.sync-state/`.
- **Claude hook registration** in `shared_config/.claude/settings.json` uses absolute paths into `shared_config/.claude/hooks/`.

## Approaches considered

- **A. Shared neutral skills plus a per-agent tools page.** One live copy, symlinked into every home. Skills name actions ("run the review-roles batch"). A per-agent page maps each action to that agent's tool. The superpowers plugin uses this pattern across Claude, Codex and Gemini. Weakness: it does nothing for config files, which are genuinely different formats.
- **B. Templates rendered into per-agent copies by the Go app.** Each agent sees native wording. Weakness: edits need a sync to go live, the prose lives inside a template language, and the generated copies can drift if edited.
- **C. A for skills, with the Go app generating config from one source.** Chosen by the user. Skills and hook logic are shared and live. Permissions, hook registration and custom-agent definitions are generated per agent from one source. Workflow engines are per-agent code.

## Design (decided)

### Layout

```
shared_config/.agents/            # shared, agent-neutral
  AGENTS.md                       # global rules (from shared_config/.claude/AGENTS.md)
  skills/<name>/
    SKILL.md                      # <= 24,000 bytes, neutral wording
    *.md                          # on-demand pages, each <= 46,080 bytes and 800 lines
    references/{claude-code,codex,gemini-cli}.md   # tool mapping for that agent
  hooks/
    <hook>.py                     # one logic core per hook
    adapters/{claude,codex,gemini}.py     # parse input, emit decision
  agents/<name>.md                # custom-agent source: neutral body plus per-agent frontmatter fields
  permissions.json                # one permission list, agent-neutral
shared_config/claude_new/         # Claude-only: settings.json base, workflows/*.js, anything Claude-specific
shared_config/.codex/             # Codex-only: config.toml base, rules, workflows/*.mjs, hooks.json is generated
shared_config/.gemini/            # Gemini-only: plugin.json, run_workflow scripts, hooks.json is generated
```

### Skills

- Neutral verbs replace tool names. Each skill states once, near the top, "read `references/<your agent>.md` for how to do these actions". The mapping pages cover the delegated work: sub-agent, workflow barrier, ask the user, worktree, task list, and shell CWD persistence.
- Each `SKILL.md` stays under 24,000 bytes. Steps move into on-demand pages, and every page stays under Gemini's per-read ceiling. The Gemini port's split is the starting point where it exists.
- Frontmatter has only `name` and `description` (within the Gemini limits), so it reads the same in all three agents.

### Hooks

- Each hook is one Python core that takes a normalized request: tool kind (shell / workflow / read / write), command or path, cwd, session id, transcript path. It returns allow / deny(reason) / ask(reason).
- Adapters translate each agent's payload and decision format. The Claude adapter's output must be byte-for-byte what today's Claude hooks emit.
- `require-review-ask.py` (added by Gemini) is adopted for all agents only if the user says so. It's listed as an open item.
- A hook an agent can't support is not registered for that agent, and the gap is written down. Examples: Codex has no workflow tool to match, and Gemini has no transcript format the provenance checks can read.

### Generated config (Go app)

- `melvin-config` reads `permissions.json` plus each per-agent base file and writes:
  - Claude: the `permissions` block and `hooks` block of `settings.json`
  - Codex: `config.toml` permission profile, `rules/default.rules`, `hooks.json`
  - Gemini: plugin `hooks.json` and the settings it reads
- `melvin-config claude perms ...` keeps working. A new `melvin-config agents perms ...` writes `permissions.json` and regenerates all three.
- Custom agents are generated from `.agents/agents/*.md` into Claude `.md` and Codex `.toml`, and for Gemini into skill reference personas.

### Sync

- The Claude sync is generalized into one sync for every agent, with a list of targets (home dir, curated items, linked vs merged). The current symlink and copy/merge semantics are unchanged.
- Each target keeps its own sync-state directory and its own `last-sync-commit`. Codex and Gemini start with no base, so the first run treats existing home content as local and asks on conflict. It never overwrites silently.
- Every write keeps today's guarantees: dry-run diffs, `.bkp` backups, and the conflict prompts with `--merge-resolution`.

### Safety and cutover

- Build the new trees beside the old one. `shared_config/.claude` and `~/.claude` are untouched until the last step.
- Parity checks before cutover:
  - a byte comparison of each generated Claude file against today's `settings.json`, with permissions and hooks equal as sets
  - the existing `tests/*.sh` hook tests run against the new hook cores through the Claude adapter
  - a content check that every section of each original skill still appears in the split version
- Cutover per agent, Claude last: point the agent's home at the new tree, run it, and keep the old tree for rollback until the user says it can go.
- Per-agent rollback is a single command, documented in `docs/superpowers/plans/2026-12-16-generic-agent-config/`.

## Calls made after the builder check (Claude's, open to correction)

- **Generated files are committed.** Claude `settings.json`, Codex `config.toml` and `hooks.json`, Gemini `hooks.json`, and the per-agent rules files are all generated into the per-agent folders and committed. This keeps the existing `git show <sha>:...` merge base and `last-sync-commit` working. A test regenerates them and fails on any diff, so a hand edit can't survive CI. That guards against the "three copies again" anti-goal.
- **Permissions have a shared list plus per-agent overlays.** `permissions.json` holds `shared` plus `claude`, `codex` and `gemini` sections. `melvin-config agents perms ...` edits `shared`. `melvin-config claude perms ...` keeps its flags and edits only the `claude` overlay, so its behavior is unchanged. Cross-list conflict rules apply within the merged view for each agent. `shared` holds rules every agent should honor, and each agent's translation fails closed (an allow it cannot narrow becomes a gap or a prompt). Today's Claude allow rules that Codex can express as prefixes start in `shared`, and the rest stay in `claude`. The Codex overlay also carries a copy of Claude's ask and deny lists, because the Codex translation reads them. See AUDIT.md, "Permission translation".
- **Managed keys only in other homes.** In `~/.codex/config.toml` the Go app owns only the tables it writes (the permission profile, and the top-level keys it lists), using a `managedblock`-style fence. Trust state, MCP servers, plugins, marketplaces and `hooks.state` are left alone. In `hooks.json` files it owns only its own entries, and others (such as the herdr hook) are kept. Skill folders get per-entry links, as `linkedDirs` does today, so skills from other sources stay. Changing hook order invalidates Codex `hooks.state` trust hashes, so the plan tells the user to re-trust.
- **Gemini symlinks get checked first.** The plan's first Gemini step tests whether Antigravity follows symlinks inside a plugin and where `./` resolves. If links aren't followed, Gemini uses copy mode on every machine, and the plan says so. The same step checks whether `~/.gemini/skills -> ~/.agents/skills` makes skills load twice.
- **Rules are a shared core plus an agent fragment.** `.agents/AGENTS.md` holds the rules that read the same for every agent. `claude_new/AGENTS.md`, `.codex/AGENTS.md` and `.gemini/AGENTS.md` hold that agent's rules (CWD persistence, its own hooks). The Go app concatenates them into each agent's rules file, and the result is committed. The generated Claude file must match today's `shared_config/.claude/AGENTS.md` text, so parity covers what Claude is told.
- **Gates have capability switches.** The hook core takes the agent's capabilities: transcript format, usage lines, workflow tool. A check whose input an agent can't produce is skipped for that agent and reported in the deny reason as "not checked on <agent>". Claude has every capability, so its behavior is unchanged. This follows what the Codex port already did for provenance checks.

## Left to the builder (the plan)

- The order of steps, and how to keep each step shippable with Claude still working.
- How to regression-check each Gemini and Codex port file against this branch, sorting each difference into keep (a needed adaptation), revert (a regression) or decide (the user).
- The exact `permissions.json` schema and how each agent's permission model is mapped. Some Claude rules have no Codex or Gemini equivalent, and those gaps get listed.
- Go package boundaries for the generalized sync and the generators, following this repo's conventions (`iox.Streams`, resolve helpers, `<pkg>test` fakes).
- AGENTS.md "Keep this file fresh" updates for every changed area.

## Decisions by the user

- **`shared_config/.claude` is frozen** during the migration. The baseline is this branch's head when the plan's first step starts, recorded by SHA in `docs/superpowers/plans/2026-12-16-generic-agent-config/`. Nothing gets carried forward.
- **`require-review-ask.py` is adopted for every agent**, on the condition that it's better. Claude's call is that it is, on this repo's own record: the Step 3 ask is already required by `review-and-fix`, and AGENTS.md documents repeated runs where a reading instruction was skipped and a hook was not. To keep the Claude parity check clean, it's added as its own step after Claude parity is proven. It gets its own tests, and its Claude matcher is the `Workflow` call for `review-roles`.
- **Codex `config.toml` (Claude's pick, as the user asked):** keep the top-level `approval_policy = "on-request"` and `default_permissions = "migration-pilot"`. Move `sandbox_mode = "workspace-write"` to the top level. Delete the three misplaced keys from `[plugins."warp@codex-warp"]`.
