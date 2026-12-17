# Codex

How Codex carries out the steps of [SKILL.md](../SKILL.md) that differ per agent. The verbs are in
`~/.melvin/config/shared_config/.agents/agent-tools/codex.md`. The rules in SKILL.md and its step
pages hold on Codex unchanged, every user gate among them. This page names only the mechanism.

## Scratch directory

`<scratch>` is `/tmp/codex`, so every scratch file is `/tmp/codex/work-on-<KEY>-*`.

## Asking the user

Ask in the reply and stop. Do not act on the question's subject in the same turn. The user's next
message is the answer. Where a step offers options, number them in the reply, at most four, each
with its consequence and your recommendation first. In `codex exec`, or any run with no user to
answer, the question ends the run. Make none of the writes it gates, settle a Step 0 stash, and
name the open question in the report, per SKILL.md. Step 4's option (a) comment, the follow-up
create, Step 5's sprint pick, Step 6's first edit and Step 8's follow-up batch never go out on a
guessed answer.

## Invoking another skill

`review-and-fix`, `open-ticket`, `open-pr` and `writing-work-docs` are invoked by following
`~/.melvin/config/shared_config/.agents/skills/<name>/SKILL.md` and its own `references/codex.md`,
in the primary session.

## `--ab-model` examples

The value is a Codex model slug, passed to `review-and-fix` as given. FLAGS.md's example line on
Codex reads `/work-on WMP-837 --ab-model <slug>`.

## Step 0 item 5: moving the session into the worktree

Codex has no tool that moves a session (row C58 of `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`). After `wt <target>`, read the
worktree's path from `git worktree list --porcelain` and use it for the rest of the run:

- as the working directory argument of every command, or an absolute path in it,
- as the absolute path of every file you read or edit,
- as `repo.root` in the Step 2 `args`, and in every delegated prompt and runner request, so the
  lenses, probes and `review-and-fix`'s reviewers read the worktree and not the original checkout.

Item 6's check runs with that working directory. If you cannot keep every later command and
delegation on that path, stop and tell the user to relaunch Codex there with `codex -C <path>`.

## Step 0 items 5 and 6: finding the Jira and GitHub tools

Codex has no tool search. Check the configured tools for an Atlassian MCP and a GitHub MCP
directly. When none is configured, use `acli` and `gh` as items 5 and 6 say.

## Step 2: the `work-on-validate` batch

Write the `args` object as strict JSON to `/tmp/codex/work-on-<KEY>-validate-request.json`, then
run this from the primary session, in the checkout the ticket is about:

```
node ~/.codex/workflows/run.mjs work-on-validate --args /tmp/codex/work-on-<KEY>-validate-request.json --out /tmp/codex/work-on-<KEY>-validate-result.json
```

The result file holds the output VALIDATION.md's "Reading the result" describes, plus a `usage`
array with one row per agent. The runner takes its stages, briefs and schemas from
`~/.melvin/config/shared_config/.agents/workflows/work-on-validate/` and does not condense them (row G44's rule, which holds for every runner).
Each agent has a time limit, `agent_timeout_s` in `args` (900 by default), and a timeout is a dead
agent. A refute pass with nothing to attack starts no skeptics. When the runner is not installed,
or Node is missing, you cannot run the batch, so take PREFLIGHT-AND-VALIDATE.md's fallback: one
spawned Codex subagent per lens, then the refute and synthesize passes the same way.

Every stage runs on `gpt-6.2-sol` (row U1 of `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`). Keep the effort split VALIDATION.md
gives each stage: lenses medium, probes low, triage agents and the critic high, skeptics medium,
the synthesizer xhigh.

## Step 2: delegating the telemetry probes and triage agents

Delegation is spawning a Codex subagent. Spawn the probes and the triage agents in one turn, each
with the full prompt PREFLIGHT-AND-VALIDATE.md lists: the brief, its rules function, the context
block and its schema.

Codex workers run with network off unless their agent grants it (row U2 of `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`), so a
probe may not reach Datadog or Amplitude. Such a probe returns `available: false` with its reason,
and every production claim it covered stays unverified, as "Datadog and Amplitude go to subagents"
says. Do not query either source from the primary session instead. That section's ban holds here.

## Main-thread rules and where you run

Codex has no `deny-review-in-workflow` hook (it is not registered for Codex in
`hooks/registry.json`), so nothing denies a fan-out skill inside a runner worker or a subagent. You
hold the rule yourself:

- **Inside a runner worker**, meaning your task came from a `run.mjs` request, do not run this
  skill. Say that `work-on` runs from the primary session and stop. That is the case the hook
  denies on Claude.
- **As a Codex subagent**, Step 2 does not run the batch, since running it from a subagent nests
  the dispatch. Take the spawn fallback if you can spawn. A subagent usually has no user to answer,
  so the first question ends the run, per "Asking the user" above. If Step 8 is reached,
  `review-and-fix`'s own Codex page aborts with `REVIEW_UNAVAILABLE_NO_FANOUT` in a subagent, and
  BUILD-AND-SHIP.md's two moves apply. A re-invocation from a subagent aborts again, so the run
  stops with no PR.

`agent-tools/codex.md` names no signal that marks a subagent. Treat yourself as one when your task
came from another agent's spawn prompt rather than from the user, or when you run under a
`~/.codex/agents/<type>.toml` definition. When you cannot tell, treat yourself as one.
