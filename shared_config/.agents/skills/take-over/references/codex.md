# Codex

How Codex carries out the steps of [SKILL.md](../SKILL.md) that differ per agent. The verbs are in
`~/.melvin/config/shared_config/.agents/agent-tools/codex.md`. The rules in SKILL.md hold on Codex
unchanged, every user gate among them. The scratch directory (`/tmp/codex`), asking the user and
where the run executes are on `../work-on/references/codex.md`.

## Asking the user

Ask in the reply and stop, as that page says. The several-PRs question and B3's approval each end
the run when nothing can answer. In `codex exec` no edit, filing or push waits on a guessed answer.

## B2: the fresh checker

Spawn one fresh Codex subagent from the primary session, with no prior context, and give it the
brief SKILL.md lists. When you cannot spawn one, run the check yourself in the primary session from
the same range and brief, and say in the report that no fresh reader ran. Where you run is the
"Main-thread rules" section of `../work-on/references/codex.md`.
