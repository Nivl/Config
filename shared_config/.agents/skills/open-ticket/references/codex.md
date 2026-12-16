# Codex

How Codex carries out the steps of [SKILL.md](../SKILL.md) that differ per agent. The verbs are in
`~/.melvin/config/shared_config/.agents/agent-tools/codex.md`. The rules in SKILL.md and its step
pages hold on Codex unchanged, "The Step 9 gate on every agent" among them. This page names only the
mechanism.

## Scratch directory

`<scratch>` is `/tmp/codex`, so every scratch file is `/tmp/codex/open-ticket-<slug>-*`. The plan
file is `/tmp/codex/open-ticket-<slug>-plan.md` and the warehouse handoff file is
`/tmp/codex/open-ticket-<slug>-queries.sql`.

## Step 0 item 1: finding the Atlassian MCP

Codex has no tool search. Check the configured tools for an Atlassian MCP directly. If none is
configured, or the only one is an `authenticate` tool, abort with `JIRA_UNAVAILABLE_NO_TOOLING` as
Step 0 says. `acli` is not a fallback here either.

## Step 4: the five readers and the inline fallback

Delegation is spawning a Codex subagent. Spawn the five readers in one turn, each with its question
from the table and the request. Each reader reads and reports, and spawns nothing. When you cannot
spawn a subagent, take the inline path and say so in the plan file, as Step 4 says.

## Step 9: asking the user

Write the plan file, then ask in the reply and stop. Give the plan file's path and the four
responses Step 9 offers. Do not create anything in the same turn. The user's next message is the
answer, and only a yes to the plan shown in this run opens the gate. In `codex exec`, or any run
with no user to answer, the run ends at the plan file with nothing created.

## Where you run, and telling

Codex has no `deny-review-in-workflow` hook (it is not registered for Codex in
`hooks/registry.json`), so nothing denies this skill inside a runner worker or a subagent. Step 0
item 2 is the only control, and you hold the rule yourself:

- **Inside a runner worker**, meaning your task came from a `run.mjs` request, there is no human to
  reach. Abort with `GATE_UNREACHABLE_NO_HUMAN` and create nothing.
- **As a Codex subagent**, there is usually no user to answer Step 9. Abort with
  `GATE_UNREACHABLE_NO_HUMAN` and create nothing. A delegated call from `work-on` runs in the
  primary session, not in a subagent, so it reaches the user.

`agent-tools/codex.md` names no signal that marks a subagent. Treat yourself as one when your task
came from another agent's spawn prompt rather than from the user, or when you run under a
`~/.codex/agents/<type>.toml` definition. When you cannot tell, treat yourself as one, which is
Step 0 item 2's rule that a run that cannot tell stops.
