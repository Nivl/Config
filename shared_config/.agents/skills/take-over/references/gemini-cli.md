# Gemini

How Gemini (Antigravity) carries out the steps of [SKILL.md](../SKILL.md) that differ per agent.
The verbs are in `~/.melvin/config/shared_config/.agents/agent-tools/gemini-cli.md`. The rules in
SKILL.md hold on Gemini unchanged, every user gate among them. The scratch directory (`/tmp/agy`),
asking the user with `ask_question`, the worktree path rule and where the run executes are on
`../work-on/references/gemini-cli.md`.

## Asking the user

The several-PRs question and B3's approval go through `ask_question`. If it errors or returns no
answer, that is not an answer. The question ends the run, and no edit, filing or push follows it.

## B2: the fresh checker

Delegate with `invoke_subagent`, giving it the role Implementation Checker, `Model="pro"` (row U1 of
`docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`) and the brief SKILL.md lists. Pass `<WORKTREE_PATH>` as the repo root when the run
uses one. Gemini has no persona file for this role, so the brief carries the role. When
`invoke_subagent` fails or is unavailable, run the check yourself in the main session from the same
range and brief, and say in the report that no fresh reader ran.
