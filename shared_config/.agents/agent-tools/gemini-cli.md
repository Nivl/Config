# Tool vocabulary for Gemini (Antigravity)

Skills under `~/.melvin/config/shared_config/.agents/skills` describe actions as verbs.
This page says how to carry out each verb in Gemini.
Your agent name is `gemini-cli`, so this page is `gemini-cli.md`, and per-skill pages are `references/gemini-cli.md`.

## Verbs

| Verb in skills | How to do it in Gemini |
|---|---|
| delegate to the `<type>` agent | follow `~/.melvin/config/shared_config/.gemini/personas/<type>.md` in a sub-agent |
| run the `<name>` batch | `run_workflow` with `ScriptPath` = `~/.melvin/config/shared_config/.gemini/workflows/<name>.py`, the name's hyphens written as underscores (`review_roles.py`, `work_on_validate.py`) |
| ask the user | `ask_question` |
| track tasks | the task list tool |
| open a worktree | `wt <branch>`, then `Cwd` on each call |
| find the tools for `<topic>` | Gemini has no tool search, so check the available tools for `<topic>` directly |
| scratch directory | `/tmp/agy/` |

## Shell working directory

The shell working directory does not persist.
Each `run_command` call starts in a fresh shell.
Pass `Cwd` on each call, including `run_workflow`, or use absolute paths.

## Registered hooks

The source of truth is `~/.melvin/config/shared_config/.agents/hooks/registry.json`, the entries with a `gemini` key.
`tests/skills_coverage_test.sh --self-test` checks that this list matches it.

- `deny-git-init-in-repo`
- `deny-review-in-workflow`
- `ask-prose-claims`
- `require-case-list`
- `check-staged-code`
- `require-run-log-complete`
- `require-review-ask`
