# Tool vocabulary for Claude Code

Skills under `~/.melvin/config/shared_config/.agents/skills` describe actions as verbs.
This page says how to carry out each verb in Claude Code.
Your agent name is `claude-code`, so this page is `claude-code.md`, and per-skill pages are `references/claude-code.md`.

## Verbs

| Verb in skills | How to do it in Claude Code |
|---|---|
| delegate to the `<type>` agent | `Agent` tool, `subagent_type: <type>` |
| run the `<name>` batch | `Workflow` tool, saved workflow `<name>` |
| ask the user | `AskUserQuestion` |
| track tasks | `TodoWrite` |
| open a worktree | `EnterWorktree` |
| find the tools for `<topic>` | `ToolSearch` with a query for `<topic>` |
| scratch directory | `/tmp/claude/` |

## Shell working directory

In the main session, the shell working directory persists between `Bash` calls when the `cd` succeeds and ends inside the working directories.
Run `cd` as its own call, then run the command that needs the directory.
Sub-agent threads, including the review roles, do not get that guarantee.
In a sub-agent, use absolute paths and do not rely on a `cd` from an earlier call.

## Registered hooks

The source of truth is `~/.melvin/config/shared_config/.agents/hooks/registry.json`, the entries with a `claude` key.
`tests/skills_coverage_test.sh --self-test` checks that this list matches it.

- `deny-git-init-in-repo`
- `write-under-roots`
- `read-guard`
- `deny-review-in-workflow`
- `ask-prose-claims`
- `require-case-list`
- `check-staged-code`
- `require-run-log-complete`
- `require-review-ask`
- `usage-lines`
