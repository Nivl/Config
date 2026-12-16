# Codex

How Codex carries out the steps of [SKILL.md](../SKILL.md) that differ per agent. The verbs are in
`~/.melvin/config/shared_config/.agents/agent-tools/codex.md`. The rules in SKILL.md hold on Codex
unchanged. This page names only the mechanism.

## Fan-out capabilities

- **Running the `review-roles` batch** is the Codex workflow runner,
  `node ~/.codex/workflows/run.mjs review-roles --args <request.json> --out <result.json>`. Run it
  from the primary session.
- **Delegating** is spawning a Codex subagent from `~/.codex/agents/<type>.toml`.

The no-fanout abort in Step 1 fires in any of these cases:

- The runner is not installed, or Node is missing.
- You are a Codex subagent rather than the primary session. A subagent usually has Node and the
  runner too, so having them does not mean the batch may run. Running it from a subagent nests the
  dispatch that SKILL.md forbids, and Codex has no hook that denies it.
- You cannot spawn a subagent from `~/.codex/agents/`, so nothing could score the findings.

`agent-tools/codex.md` names no signal that marks a subagent. Treat yourself as one when your task
came from another agent's spawn prompt rather than from the user, or when you run under a
`~/.codex/agents/<type>.toml` definition. When you cannot tell, abort.

In each case the batch must not run. Print the shared `REVIEW_UNAVAILABLE_NO_FANOUT` line, or return the shared payload
in OUTPUT-JSON.md. Do not fall back to spawning the roles one by one as subagents. The reason in
SKILL.md applies here too.

## Running the review-roles batch

Write the Step 1 `args` as strict JSON to a request file under `/tmp/codex/`, then run the runner
from the checkout under review, which is where its leaves read:

```
node ~/.codex/workflows/run.mjs review-roles --args /tmp/codex/<name>-request.json --out /tmp/codex/<name>-result.json
```

Pass `role_prompts` and `common_fragment` built from the fenced blocks in `roles/`, as Step 1
says. The runner does not read the role files. A role with no entry in `role_prompts` is recorded
as missing without a launch, and the run log names it. The runner puts the common fragment ahead
of each role prompt, so do not prepend it yourself as well. Each attempt has a time limit,
`role_timeout_s` in `args` (600 by default), and a timeout is a dead attempt.

The result file has the shape Step 1 item 3 describes, plus a `usage` array with one row per
role attempt. Read `roles_launched`, `roles_missing` and `coverage` from it as Step 1 item 4 says.

## Agent types and tier

The runner runs roles 4 and 10 as `in-depth-review-role` and the rest as
`in-depth-review-role-lite`. `codex exec` has no named agent types, so the runner puts the
`developer_instructions` of `shared_config/.codex/agents/<type>.toml` on the line after each
prompt's stamp, and runs the leaf on that file's model and effort. Both are `gpt-6.2-sol` at medium
reasoning effort, the user's choice in row U1 of `future/AUDIT.md`. Pass no `model` and no
`effort`.

A Codex agent file has no tool allowlist. The lite agent's read-only rule is a prose line in its
body, not an enforced restriction. The working-tree policy in SKILL.md is what keeps a role from
editing the checkout.

If an agent file is missing from `shared_config/.codex/agents/`, every role that type serves comes
back `null`. Report it as SKILL.md's "If either role agent type does not resolve" paragraph says.

**Network for roles 4 and 10.** Codex workers run with network off by default. Role 4 needs GitHub
and role 10 needs Jira, and the decision in row U2 of `future/AUDIT.md` gives the
`in-depth-review-role` leaves network plus a read exception for `~/.config/gh`, which the runner
sets on their `codex exec` profile. Whether Codex lets that exception through the `~/.config` deny
is not yet verified. When it does not, role 4 reports its citations unverified and role 10 returns
`TICKET_REVIEW_UNAVAILABLE`, per their own prompts. Treat both as the prompts say. Neither is a
clean result.

## Scorers

Delegate each scorer batch to a Codex subagent on `gpt-6.2-sol` at low reasoning effort, the
scorer tier in row U1. Do not let a scorer inherit the session's effort.

## Collecting scorer results

Keep the handle each spawn returns, and wait on the outstanding handles before you pool scores. A
wait call that returns with no new result counts as one empty round. After three consecutive
empty rounds, give up per COLLECTING.md. Mark every finding in each still-outstanding batch
`unscored`, and keep collecting until your final output, since a late result still counts.

A subagent that ends without returning text, or whose wait fails, has reported nothing. Mark every
finding in its batch `unscored` at once. It does not need the three empty rounds.
