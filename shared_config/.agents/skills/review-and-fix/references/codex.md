# Codex

How Codex carries out the steps of [SKILL.md](../SKILL.md) that differ per agent. The verbs are in
`~/.melvin/config/shared_config/.agents/agent-tools/codex.md`. The rules in SKILL.md and its step
pages hold on Codex unchanged, and so do the run-log line shapes, because the `require-case-list`
and `require-run-log-complete` hooks read them on Codex too. This page names only the mechanism.

## Tools for GitHub and Jira

Codex has no tool search. Check the configured tools for a GitHub MCP and an Atlassian MCP
directly. When none is configured, use `gh` and `acli` as SETUP.md says.

## Asking the user

Ask in the reply and stop. Do not act on the question's subject in the same turn. The user's next
message is the answer. In `codex exec`, or any run with no user to answer, a question that blocks
the loop ends the run as the user-directed stop, and the Final Report names the question.

## Step 0 item 3b: the orchestrator model

The accepted orchestrator model on Codex is `gpt-6.2-sol`, per row U1 of `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`. The
ask for a session resumed from an earlier day holds on Codex too. Write the Step 0 line as
`orchestrator agent=codex model=<id>`.

## Step 0 item 4: fan-out capabilities

- **Running the `review-roles` batch** is the Codex workflow runner,
  `node ~/.codex/workflows/run.mjs review-roles --args <request.json> --out <result.json>`. Run it
  from the primary session.
- **Delegating** is spawning a Codex subagent from `~/.codex/agents/<type>.toml`. The gh-style
  finder and the scorer are delegated.

The Step 0 item 4 abort fires in any of these cases:

- The runner is not installed, or Node is missing.
- You are a Codex subagent rather than the primary session. A subagent usually has Node and the
  runner too, so having them does not mean the batch may run. Running it from a subagent nests the
  dispatch that STEP-0-AND-1.md forbids, and Codex has no hook that denies it. The
  `deny-review-in-workflow` hook is not registered for Codex.
- You cannot spawn a subagent from `~/.codex/agents/`, so the gh-style finder and the scorer could
  not launch.

`agent-tools/codex.md` names no signal that marks a subagent. Treat yourself as one when your task
came from another agent's spawn prompt rather than from the user, or when you run under a
`~/.codex/agents/<type>.toml` definition. When you cannot tell, abort.

The abort line is the shared one, with `run the review-roles batch` or `delegate to a sub-agent` in
the angle brackets. Do not fall back to spawning `in-depth-review` or its roles one by one as
subagents. The reason in STEP-0-AND-1.md applies here too.

## Step 0 item 7: the run marker, and SETUP.md's fallback home

The Codex SessionStart hook (`shared_config/.codex/hooks/session.py`) adds a line to your context
that reads `review-and-fix active marker for this session: <path>. Write a new marker only when
starting review-and-fix.` The path ends before that period, and that path is the marker. Write
it with `printf '%s' <run_log_path> > <path>`, and delete that same path at Step 4. It sits in a
private `codex-review-<uid>` temp directory, since Codex session ids are not in any path you can
see. Do not build the path yourself.

When no such line is in your context, the hooks cannot find a marker for this session, so the
case-list and run-log gates will not run. Treat it as item 3b treats a model that is not
accepted. Write no marker, then ask the user whether to continue without the gates or to stop.
Log the answer in the run log as `user-decision iter=0 locus=gates chose=<continue-ungated|stop>`.
A run with no user to answer ends as the user-directed stop, per "Asking the user" above. On
`chose=continue-ungated`, say that the gates are off in the iteration 1 announce line and in the
Final Report's Coverage section.

The fallback log home on Codex is `/tmp/codex/review-and-fix-logs`. The Codex sandbox may refuse
the write to `~/.melvin/config/logs/review-and-fix`, which is the case the fallback is for.

## Step 1: the in-depth roles

Write the STEP-0-AND-1.md `args` as strict JSON to a request file under `/tmp/codex/`, then run
the runner on it. Pass `role_prompts` and `common_fragment` built from the fenced blocks in
`in-depth-review/roles/`. The runner puts the common fragment ahead of each role prompt, so do not
prepend it yourself as well. Start the gh-style spawn in the same turn as the runner. Strict JSON
is what "structured data, not a string holding JSON" means here.

The runner spawns roles 4 and 10 as `in-depth-review-role` and the rest as
`in-depth-review-role-lite`, from `~/.codex/agents/`. Both run on `gpt-6.2-sol` at medium reasoning
effort, the user's choice in row U1 of `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`. Pass no `model` and no `effort`.

**Network for roles 4 and 10.** No leaf has network or a credential read (row C108 of
`docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`). Before each run of the runner, fill a fresh `prefetch_dir` and pass it in
`args`, as the "Network for roles 4 and 10" paragraph of `in-depth-review/references/codex.md`
says. Without it the runner records both roles as missing without a launch, and coverage counts
them missing.

**`--ab-model`.** The value is a Codex model slug. Iteration 1 then runs instance 2 on that slug
and instance 1 on the agents' `gpt-6.2-sol`.

A Codex agent file has no tool allowlist (row C80 of `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`). The lite roles' read-only
rule is a prose line in their body, not an enforced restriction. The working-tree policy in
SKILL.md is what keeps a role from editing the checkout.

## Step 1: the gh-style sub-agent

Spawn `pr-review-finder-ghstyle` from `~/.codex/agents/`, on `gpt-6.2-sol` at medium effort (U1),
with the prompt in PROMPT-GH-STYLE.md. Its instruction to invoke the `gh-style-review` skill means
following `~/.melvin/config/shared_config/.agents/skills/gh-style-review/SKILL.md` in sub-agent mode.

If `~/.codex/agents/pr-review-finder-ghstyle.toml` is missing, fall back to a plain Codex subagent
with the same prompt and note in the per-iteration summary that effort could not be pinned.

## Step 1: collecting results, nudging and stopping

Keep the handle each spawn returns, and wait on the outstanding handles. A wait call that returns
with no new result counts as one empty round. After three consecutive empty rounds, give up on the
gh-style finder and record it in `reviewers_missing`, or move the scorer to the next rung of the
AGGREGATING.md ladder. A late result still counts until you emit your report. A subagent that ends
without returning text, or whose wait fails, has reported nothing at once.

A nudge is a follow-up message to the same subagent handle. When your Codex build cannot message a
running subagent, skip the scorer ladder's rung 2 and go to rung 3. A subagent whose handle you are
still waiting on is the one that is alive. Before `t_fix`, wait every outstanding handle out or
close it, if your Codex build has a call that closes a subagent. Do not start the fix phase with
one still running.

## Step 1: the scorer

Spawn `review-scorer` from `~/.codex/agents/`, on `gpt-6.2-sol` at low effort (U1). The rubric is
`~/.melvin/config/shared_config/.agents/skills/in-depth-review/SCORING.md`.

## Step 1: the usage lines

Codex has no `usage-lines` hook and no transcript pricer. The `require-run-log-complete` hook still
needs `usage kind=review-roles ... tag=iter<N>` lines for every iteration that launched roles, so
write them yourself, one per role attempt, from the usage rows the runner returns for this tag.
Those are the `usage` array of the `--out` file. Each row has `inst`, `role`, `attempt`, `tag`,
`model`, `thread_id`, `input_tokens`, `cached_input_tokens` and `output_tokens`, and a count is
null when the leaf reported none:

```
usage kind=review-roles inst=<i> role=<r> attempt=<a> tag=iter<N> target=<TARGET_ARG> id=<thread id> model=<model> in=<K> cached_in=<K> out=<K>
```

Cached input is a subset of input. Put no `est_usd` on the line unless the model's rates were
verified. A role attempt with no usage row still gets its line, with `tokens=not-recorded` in place
of the three counts. Write a `kind=gh-style` or `kind=review-scorer` line only for an agent that was
spawned, from the usage its handle reported, or with `tokens=not-recorded`. The scorer line is
never a substitute for the `scored iter=<N> by=` line AGGREGATING.md requires.

The hooks cannot check stamps against a transcript on Codex, and their deny reasons say so. The
stamps still come from `date -u` output, never typed.

## Step 4: the marker delete

`rm -f <path>`, with the path the SessionStart line named. There is no `.seen` file on Codex.

## Final Report: the Spend block

Report agent count and the token counts from the `usage` lines, by kind and by model, with no dollar
figure unless the rates were verified. The `orchestrator` row is `not recorded`. A run whose
`usage` lines all carry `tokens=not-recorded` reports `spend: not recorded`. When only some carry
it, mark each total that sums the counted lines as a `floor`, as the Claude Spend block does, and
give the number of `tokens=not-recorded` lines beside it.
