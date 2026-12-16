# Codex

How Codex carries out the steps of [SKILL.md](../SKILL.md) that differ per agent. The verbs are in
`~/.melvin/config/shared_config/.agents/agent-tools/codex.md`. The rules in SKILL.md hold on Codex
unchanged. This page names only the mechanism.

## Fan-out capabilities

- **Running the `review-roles` batch** is the Codex workflow runner,
  `node ~/.codex/workflows/run.mjs review-roles <request.json>`. Run it from the primary session.
- **Delegating** is spawning a Codex subagent from `~/.codex/agents/<type>.toml`.

When the runner is not installed, or Node is missing, the batch cannot run. That is the no-fanout
abort in Step 1. Print the shared `REVIEW_UNAVAILABLE_NO_FANOUT` line, or return the shared payload
in OUTPUT-JSON.md. Do not fall back to spawning the roles one by one as subagents. The reason in
SKILL.md applies here too.

## Running the review-roles batch

Write the Step 1 `args` as strict JSON to a request file under `/tmp/codex/`, then run the runner
on it. Pass `role_prompts` and `common_fragment` built from the fenced blocks in `roles/`, as Step 1
says. The runner can read the role files itself when `args` omits them, but passing them keeps one
contract across agents. The runner puts the common fragment ahead of each role prompt, so do not
prepend it yourself as well.

The return has the shape Step 1 item 3 describes. Read `roles_launched`, `roles_missing` and
`coverage` from it as Step 1 item 4 says.

## Agent types and tier

The runner spawns roles 4 and 10 as `in-depth-review-role` and the rest as
`in-depth-review-role-lite`, from `~/.codex/agents/`. Both run on `gpt-6.2-sol` at medium
reasoning effort, the user's choice in row U1 of `future/AUDIT.md`. The tier lives in each agent
file, so pass no `model` and no `effort`.

A Codex agent file has no tool allowlist. The lite agent's read-only rule is a prose line in its
body, not an enforced restriction. The working-tree policy in SKILL.md is what keeps a role from
editing the checkout.

If an agent file is missing from `~/.codex/agents/`, every role that type serves comes back `null`.
Report it as SKILL.md's "If either role agent type does not resolve" paragraph says.

**Network for roles 4 and 10.** Codex workers run with network off by default. Role 4 needs GitHub
and role 10 needs Jira, and the decision in row U2 of `future/AUDIT.md` gives the
`in-depth-review-role` agent network plus a read exception for `~/.config/gh`. Until that setting
is in place, role 4 reports its citations unverified and role 10 returns
`TICKET_REVIEW_UNAVAILABLE`, per their own prompts. Treat both as the prompts say. Neither is a
clean result.

## Scorers

Delegate each scorer batch to a Codex subagent on `gpt-6.2-sol` at low reasoning effort, the
scorer tier in row U1. Do not let a scorer inherit the session's effort.

## Collecting scorer results

Keep the handle each spawn returns, and wait for every outstanding handle before you pool scores.
A subagent that ends without returning text, or whose wait fails, has reported nothing. Mark every
finding in its batch `unscored` per COLLECTING.md. Do not wait on a handle past the point where the
wait call itself reports it finished or failed.
