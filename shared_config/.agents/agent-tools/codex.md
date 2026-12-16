# Tool vocabulary for Codex

Skills under `~/.melvin/config/shared_config/.agents/skills` describe actions as verbs.
This page says how to carry out each verb in Codex.
Your agent name is `codex`, so this page is `codex.md`, and per-skill pages are `references/codex.md`.

## Verbs

| Verb in skills | How to do it in Codex |
|---|---|
| delegate to the `<type>` agent | spawn the `<type>` agent from `~/.codex/agents/<type>.toml` |
| run the `<name>` batch | `node ~/.codex/workflows/run.mjs <name> --args <json-file> --out <json-file>` |
| ask the user | ask in the reply and stop |
| track tasks | the plan tool |
| open a worktree | `wt <branch>`, then use absolute paths |
| find the tools for `<topic>` | Codex has no tool search, so check the configured tools for `<topic>` directly |
| scratch directory | `/tmp/codex/` |

## Shell working directory

Treat the working directory as not persisting. Use absolute paths, or pass the working directory argument on each command.

This is unverified.
The Codex port's own `~/.codex/AGENTS.md` tells the model to use the working directory argument for commands.
The port's audit row C58 in `future/AUDIT.md` also uses an absolute path as the command working directory.
No Codex session has run `cd /tmp` followed by `pwd` as two calls.
That check is listed in `future/08-cutover.md`, Phase 8 Task 2 Step 1a.
After it runs, update this section with the answer.

## Registered hooks

The source of truth is `~/.melvin/config/shared_config/.agents/hooks/registry.json`, the entries with a `codex` key.
`tests/skills_coverage_test.sh --self-test` checks that this list matches it.

- `deny-git-init-in-repo`
- `ask-prose-claims`
- `require-case-list`
- `check-staged-code`
- `require-run-log-complete`
- `session` (SessionStart)

The registry has no `codex` key for `deny-review-in-workflow`, so it is not registered for Codex.
