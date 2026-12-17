# Gemini

How Gemini (Antigravity) carries out the steps of [SKILL.md](../SKILL.md) that differ per agent.
The verbs are in `~/.melvin/config/shared_config/.agents/agent-tools/gemini-cli.md`. The rules in
SKILL.md and CONSTRAINTS.md hold on Gemini unchanged. This page names only the mechanism.

## Tools for GitHub and Jira

Gemini has no tool search. Check the available tools for a GitHub MCP and an Atlassian MCP
directly. When none is available, use `gh` and `acli` as SKILL.md says.

## Step 0 item 4: fan-out capabilities

- **Running the `review-roles` batch** is `run_workflow` with `ScriptPath` =
  `~/.melvin/config/shared_config/.gemini/workflows/review_roles.py`.
- **Delegating** is `invoke_subagent`, with the agent's persona from
  `~/.melvin/config/shared_config/.gemini/personas/<type>.md` prepended to the prompt. The gh-style
  finder, the scorer, the proposer and the judge are all delegated.

The Step 0 item 4 abort fires, before item 7 can post a comment, when any of these holds:

- `run_workflow` is not among your tools, or the script is missing.
- `invoke_subagent` is not among your tools.
- You are running inside a `run_workflow` script or as a subagent. The `deny-review-in-workflow`
  hook denies a workflow that names this skill, and a subagent that runs the batch nests the
  dispatch SKILL.md forbids.

`agent-tools/gemini-cli.md` names no signal that marks a subagent. Treat yourself as one when your
task came from another agent's prompt rather than from the user, or when a persona from
`~/.melvin/config/shared_config/.gemini/personas/` was prepended to it. When you cannot tell, abort.

In each case run nothing and post nothing. Tell the user to re-run from the main session. Do not
fall back to spawning `in-depth-review` or its roles one by one with `invoke_subagent`. The reason
in STEP-1-LAUNCH.md applies here too.

## Step 1: the in-depth roles

Call `run_workflow` with the script path above, a short `Description`, `Cwd` set to the repo, and
the STEP-1-LAUNCH.md `args` as `Args`. Pass `role_prompts` and `common_fragment` built from the
fenced blocks in `in-depth-review/roles/`. The script puts the common fragment ahead of each role
prompt, so do not prepend it yourself as well. Start the gh-style `invoke_subagent` in the same
turn.

The script puts the `in-depth-review-role` persona on the line after the stamp for roles 4 and 10,
and the `in-depth-review-role-lite` persona for the rest. Roles run on `pro`, the Gemini split in row
U1 of `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`. Pass no `model` and no `effort` in `args`. The script gives each role
attempt a 600-second time limit and counts a timeout as a dead attempt, so a role that times out
twice comes back `findings: null`. A role with no entry in `role_prompts` is not launched and
comes back `findings: null` too.

## Step 1: the gh-style sub-agent

`invoke_subagent` with the `pr-review-finder-ghstyle` persona prepended, `Model="pro"` (U1), and
the prompt in PROMPT-GH-STYLE.md. Its instruction to invoke the `gh-style-review` skill means
following `~/.melvin/config/shared_config/.agents/skills/gh-style-review/SKILL.md` in sub-agent mode.

If the persona file is missing, send the same prompt without it, and say in the Step 4 report that
the tier could not be pinned.

## Step 2: collecting results

Antigravity delivers each subagent's result to you when it finishes. Keep the `conversationId`
each spawn returns and match every result to one. A subagent that ends with no result has
reported nothing. Record the gh-style finder in `reviewers_missing`, or move the scorer to the next
rung of the AGGREGATING.md ladder. To stop a subagent use `manage_subagents` with `Action="kill"`.

## Step 2: the scorer

`invoke_subagent` with the `review-scorer` persona on `flash` (U1). The rubric is
`~/.melvin/config/shared_config/.agents/skills/in-depth-review/SCORING.md`. Rung 2's nudge is
`send_message` to the scorer's `conversationId`.

## Step 2.7: the approach pair

The proposer runs with the `pr-review-approach-proposer` persona on `flash`, and the judge with the
`pr-review-nuanced-judge` persona on `pro` (U1). The judge is the higher tier, as APPROACH.md
requires. Each rebut round re-spawns both agents with the stamped prompt, as APPROACH.md says.

Gemini has no per-agent tool allowlist, so the pair keeps write tools (row G18 of
`docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`). Their read-only rule is the prose in their personas and prompts, not an
enforced restriction. Watch for a write and abort the orchestration if either appears about to
make one.

The shell working directory does not persist between `run_command` calls. Pass `Cwd` on each call.

## Step 3c.7: the approval stop

The file is `/tmp/agy/pr-review-<PR>-comments.md`. Ask with `ask_question`, giving the path and
the tally, and wait for the answer. Post nothing until it arrives. A run with no user to answer
ends at the file with nothing posted. If `ask_question` errors or returns no answer, treat it as
decline.

## Step 4: the Spend block

Gemini has no transcript pricer for this skill. Report `spend: not recorded`.
