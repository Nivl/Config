# Gemini

How Gemini (Antigravity) carries out the steps of [SKILL.md](../SKILL.md) that differ per agent.
The verbs are in `~/.melvin/config/shared_config/.agents/agent-tools/gemini-cli.md`. The rules in
SKILL.md and its step pages hold on Gemini unchanged, and so do the run-log line shapes, because
the `require-case-list` and `require-run-log-complete` hooks read them on Gemini too. This page
names only the mechanism.

## Tools for GitHub and Jira

Gemini has no tool search. Check the available tools for a GitHub MCP and an Atlassian MCP
directly. When none is available, use `gh` and `acli` as SETUP.md says.

## Asking the user

Ask with `ask_question` and wait for the answer. If `ask_question` errors or returns no answer,
that is not an answer. Do not act on the question's subject. A question that blocks the loop then
ends the run as the user-directed stop, and the Final Report names the question.

## Step 0 item 3b: the orchestrator model

Gemini accepts the model the user has set for the session, per row U1 of `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`, so the
model check does not ask on Gemini. Still write the `orchestrator agent=gemini model=<id>` line. The ask for a
session resumed from an earlier day holds on Gemini too.

## Step 0 item 4: fan-out capabilities

- **Running the `review-roles` batch** is `run_workflow` with `ScriptPath` =
  `~/.melvin/config/shared_config/.gemini/workflows/review_roles.py`.
- **Delegating** is `invoke_subagent`, with the agent's persona from
  `~/.melvin/config/shared_config/.gemini/personas/<type>.md` prepended to the prompt. The gh-style
  finder and the scorer are delegated.

The Step 0 item 4 abort fires when any of these holds:

- `run_workflow` is not among your tools, or the script is missing.
- `invoke_subagent` is not among your tools.
- You are running inside a `run_workflow` script or as a subagent. The `deny-review-in-workflow`
  hook denies a workflow that names this skill, and a subagent that runs the batch nests the
  dispatch STEP-0-AND-1.md forbids.

`agent-tools/gemini-cli.md` names no signal that marks a subagent. Treat yourself as one when your
task came from another agent's prompt rather than from the user, or when a persona from
`~/.melvin/config/shared_config/.gemini/personas/` was prepended to it. When you cannot tell, abort.

The abort line is the shared one, with `run the review-roles batch` or `delegate to a sub-agent` in
the angle brackets. Do not fall back to spawning `in-depth-review` or its roles one by one with
`invoke_subagent`. The reason in STEP-0-AND-1.md applies here too.

## Step 0 item 7: the run marker, and SETUP.md's fallback home

The fallback log home on Gemini is `/tmp/agy/review-and-fix-logs`. The session id is this
conversation's id, from your environment context. When you cannot find that id in your context,
do not guess one. The hooks would find no marker, so the case-list and run-log gates would not run.
Write no marker, ask the user whether to continue without the gates or to stop, and log the answer
as `user-decision iter=0 locus=gates chose=<continue-ungated|stop>`. An `ask_question` with no
answer ends the run as the user-directed stop, per "Asking the user" above. On
`chose=continue-ungated`, say that the gates are off in the iteration 1 announce line and in the
Final Report's Coverage section. Otherwise the marker goes in the directory that became the log's
home:

```
printf '%s' <run_log_path> > <home>/.active-<conversation-id>
```

The hooks look in `~/.melvin/config/logs/review-and-fix` first and `/tmp/agy/review-and-fix-logs`
second. They read a marker in the second only when that directory is yours and not group or world
writable, so create it with `mkdir -p` and do not loosen its mode.

## Step 1: the in-depth roles

Call `run_workflow` with the script path above, a short `Description`, `Cwd` set to the repo, and
the STEP-0-AND-1.md `args` as `Args`. Pass `role_prompts` and `common_fragment` built from the
fenced blocks in `in-depth-review/roles/`. The script puts the common fragment ahead of each role
prompt, so do not prepend it yourself as well. Start the gh-style `invoke_subagent` in the same
turn. `Args` as an object is what "structured data, not a string holding JSON" means here.

The script puts the `in-depth-review-role` persona on the line after the stamp for roles 4 and 10,
and the `in-depth-review-role-lite` persona for the rest. Roles run on `pro`, the Gemini split in row
U1 of `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`. Pass no `model` and no `effort` in `args`. The script gives each role
attempt a 600-second time limit and counts a timeout as a dead attempt, so a role that times out
twice comes back `findings: null`. A role with no entry in `role_prompts` is not launched and
comes back `findings: null` too.

**`--ab-model`.** The value is a Gemini model name, such as `flash` or `flash_lite`. Iteration 1
then runs instance 2 on it and instance 1 on `pro`.

Gemini has no per-agent tool allowlist, so the lite roles keep write tools (row G18 of
`docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`). The working-tree policy in SKILL.md is what keeps a role from editing the
checkout.

The shell working directory does not persist between `run_command` calls. Pass `Cwd` on each call.

**A worktree whose parent `.git` the roles cannot reach.** Antigravity's sandbox can hide it. When
it does, export the diff before the launch with
`git diff <RANGE_BASE>...HEAD > /tmp/agy/<run log basename>-iter<N>-diff.txt` and pass that path as
`diff_file` in `Args`. The script adds a line to each role prompt that points the role at that
file.

## Step 1: the gh-style sub-agent

`invoke_subagent` with the `pr-review-finder-ghstyle` persona prepended, `Model="pro"` (U1), and
the prompt in PROMPT-GH-STYLE.md. Its instruction to invoke the `gh-style-review` skill means
following `~/.melvin/config/shared_config/.agents/skills/gh-style-review/SKILL.md` in sub-agent mode.

If the persona file is missing, send the same prompt without it, and note in the per-iteration
summary that the tier could not be pinned.

## Step 1: collecting results, nudging and stopping

Antigravity delivers each subagent's result to you when it finishes. Keep the `conversationId`
each spawn returns and match every result to one. A subagent that ends with no result has reported
nothing. Record the gh-style finder in `reviewers_missing`, or move the scorer to the next rung of
the AGGREGATING.md ladder.

A nudge is `send_message` to the subagent's `conversationId`. To stop one, use `manage_subagents`
with `Action="kill"`. A subagent whose result has not arrived is still running or has died. Before
`t_fix`, wait for it or kill it. Do not start the fix phase with one still running.

## Step 1: the scorer

`invoke_subagent` with the `review-scorer` persona on `flash` (U1). The rubric is
`~/.melvin/config/shared_config/.agents/skills/in-depth-review/SCORING.md`.

## Step 1: the usage lines

Gemini has no `usage-lines` hook and no transcript pricer. The `require-run-log-complete` hook still
needs `usage kind=review-roles ... tag=iter<N>` lines for every iteration that launched roles, so
write them yourself, one per role the `run_workflow` return lists for this iteration:

```
usage kind=review-roles inst=<i> role=<r> attempt=<a> tag=iter<N> target=<TARGET_ARG> model=pro tokens=not-recorded
```

Write a `kind=gh-style` or `kind=review-scorer` line, with `tokens=not-recorded`, only for an agent
that was spawned. The scorer line is never a substitute for the `scored iter=<N> by=` line
AGGREGATING.md requires.

The hooks cannot check stamps against a transcript on Gemini, and their deny reasons say so. The
stamps still come from `date -u` output, never typed.

## Step 4: the marker delete

`rm -f <home>/.active-<conversation-id>`, the same path Step 0 wrote. There is no `.seen` file on
Gemini.

## Final Report: the Spend block

Gemini has no transcript pricer for this skill. Write `spend: not recorded` under `### Spend`,
with the agent count by kind from the `usage` lines beside it.
