# Codex

How Codex carries out the steps of [SKILL.md](../SKILL.md) that differ per agent. The verbs are in
`~/.melvin/config/shared_config/.agents/agent-tools/codex.md`. The rules in SKILL.md and
CONSTRAINTS.md hold on Codex unchanged. This page names only the mechanism.

## Tools for GitHub and Jira

Codex has no tool search. Check the configured tools for a GitHub MCP and an Atlassian MCP
directly. When none is configured, use `gh` and `acli` as SKILL.md says.

## Step 0 item 4: fan-out capabilities

- **Running the `review-roles` batch** is the Codex workflow runner,
  `node ~/.codex/workflows/run.mjs review-roles --args <request.json> --out <result.json>`. Run it
  from the primary session.
- **Delegating** is spawning a Codex subagent from `~/.codex/agents/<type>.toml`. The gh-style
  finder, the scorer, the proposer and the judge are all delegated.

The Step 0 item 4 abort fires in any of these cases, before item 7 can post a comment:

- The runner is not installed, or Node is missing.
- You are a Codex subagent rather than the primary session. A subagent usually has Node and the
  runner too, so having them does not mean the batch may run. Running it from a subagent nests the
  dispatch that SKILL.md forbids, and Codex has no hook that denies it.
- You cannot spawn a subagent from `~/.codex/agents/`, so the gh-style finder, the scorer and the
  approach pair could not launch.

`agent-tools/codex.md` names no signal that marks a subagent. Treat yourself as one when your task
came from another agent's spawn prompt rather than from the user, or when you run under a
`~/.codex/agents/<type>.toml` definition. When you cannot tell, abort.

In each case run nothing and post nothing. Tell the user to re-run from the primary session. Do not
fall back to spawning `in-depth-review` or its roles one by one as subagents. The reason in
STEP-1-LAUNCH.md applies here too.

## Step 1: the in-depth roles

Write the STEP-1-LAUNCH.md `args` as strict JSON to a request file under `/tmp/codex/`, then run
the runner on it. Pass `role_prompts` and `common_fragment` built from the fenced blocks in
`in-depth-review/roles/`. The runner puts the common fragment ahead of each role prompt, so do not
prepend it yourself as well. Start the gh-style spawn in the same turn as the runner.

The runner spawns roles 4 and 10 as `in-depth-review-role` and the rest as
`in-depth-review-role-lite`, from `~/.codex/agents/`. Both run on `gpt-6.2-sol` at medium reasoning
effort, the user's choice in row U1 of `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`. Pass no `model` and no `effort`.

**Network for roles 4 and 10.** No leaf has network or a credential read (row C108 of
`docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`). Fill a fresh `prefetch_dir` and pass it in `args`, as the "Network for roles 4
and 10" paragraph of `in-depth-review/references/codex.md` says. Without it the runner records both
roles as missing without a launch, and coverage counts them missing.

## Step 1: the gh-style sub-agent

Spawn `pr-review-finder-ghstyle` from `~/.codex/agents/`, on `gpt-6.2-sol` at medium effort (U1),
with the prompt in PROMPT-GH-STYLE.md. Its instruction to invoke the `gh-style-review` skill means
following `~/.melvin/config/shared_config/.agents/skills/gh-style-review/SKILL.md` in sub-agent mode.

If `~/.codex/agents/pr-review-finder-ghstyle.toml` is missing, fall back to a plain Codex subagent
with the same prompt and say in the Step 4 report that effort could not be pinned.

## Step 2: collecting results

Keep the handle each spawn returns, and wait on the outstanding handles. A wait call that returns
with no new result counts as one empty round. After three consecutive empty rounds, give up on the
gh-style finder and record it in `reviewers_missing`, or move the scorer to the next rung of the
AGGREGATING.md ladder. A late result still counts until you emit your report. A subagent that ends
without returning text, or whose wait fails, has reported nothing at once.

## Step 2: the scorer

Spawn `review-scorer` from `~/.codex/agents/`, on `gpt-6.2-sol` at low effort (U1). The rubric is
`~/.melvin/config/shared_config/.agents/skills/in-depth-review/SCORING.md`. Rung 2's nudge is a
follow-up message to the same subagent handle. When your Codex build cannot message a running
subagent, skip rung 2 and go to rung 3.

## Step 2.7: the approach pair

Spawn `pr-review-approach-proposer` at low effort and `pr-review-nuanced-judge` at high effort, both
on `gpt-6.2-sol` (U1). The judge is the higher effort, as APPROACH.md requires. If either agent
file is missing, fall back to a plain Codex subagent on `gpt-6.2-sol` with that role's prompt, and
say so in the Step 4 report.

A Codex agent file has no tool allowlist (row C80 of `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`). The pair's read-only rule
is a prose line in its body and the forbidden-write lines in its prompt, not an enforced
restriction. Watch for a write and abort the orchestration if either appears about to make one.

## Step 3c.7: the approval stop

The file is `/tmp/codex/pr-review-<PR>-comments.md`. Ask the user in the reply, give the path and
the tally, and stop. Do not post in the same turn. The user's next message is the answer. In
`codex exec` or any run with no user to answer, the run ends at the file with nothing posted.

## Step 4: the Spend block

Codex has no transcript pricer for this skill. Report `spend: not recorded`, unless the runner
returned usage rows for this run's tag. Then report agent count and token counts from those rows,
with no dollar figure.
