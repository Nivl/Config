# Gemini

How Gemini (Antigravity) carries out the steps of [SKILL.md](../SKILL.md) that differ per agent.
The verbs are in `~/.melvin/config/shared_config/.agents/agent-tools/gemini-cli.md`. The rules in
SKILL.md and its step pages hold on Gemini unchanged, every user gate among them. This page names
only the mechanism.

## Scratch directory

`<scratch>` is `/tmp/agy`, so every scratch file is `/tmp/agy/work-on-<KEY>-*`.

## Asking the user

Ask with `ask_question` and wait for the answer. Where a step offers options, pass at most four,
each with its consequence and your recommendation first. If `ask_question` errors or returns no
answer, that is not an answer. Do not act on the question's subject. The question then ends the
run. Make none of the writes it gates, settle a Step 0 stash, and name the open question in the
report, per SKILL.md. Step 4's option (a) comment, the follow-up create, Step 5's sprint pick, Step
6's first edit and Step 8's follow-up batch never go out on a guessed answer.

## Invoking another skill

`review-and-fix`, `open-ticket`, `open-pr` and `writing-work-docs` are invoked by following
`~/.melvin/config/shared_config/.agents/skills/<name>/SKILL.md` and its own
`references/gemini-cli.md`, in the main conversation.

## `--ab-model` examples

FLAGS.md's "Argument" on Gemini: `--ab-model flash` or `--ab-model=flash_lite` (row G08 of
`docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`). Its example line reads `/work-on WMP-837 --ab-model flash`.

## Step 0 item 5: moving the session into the worktree

Gemini has no tool that moves a session, and each `run_command` starts in a fresh shell (row G40 of
`docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`). Record the path `git worktree list --porcelain` shows for `refs/heads/<target>`
as `<WORKTREE_PATH>`, then for the rest of the run:

- pass `Cwd="<WORKTREE_PATH>"` to every `run_command` and every `run_workflow`, or start the command
  with `cd "<WORKTREE_PATH>" &&`,
- use absolute paths under `<WORKTREE_PATH>` for every file read and edit,
- pass `<WORKTREE_PATH>` as `repo.root` in the Step 2 `args` and in every delegated prompt, so the
  lenses, probes and `review-and-fix`'s reviewers read the worktree.

Item 6 is `git -C "<WORKTREE_PATH>" rev-parse --show-toplevel`. If you cannot keep every later call
on that path, stop and tell the user to relaunch Antigravity in it.

## Step 0 items 5 and 6: finding the Jira and GitHub tools

Gemini has no tool search. Check the available tools for an Atlassian MCP and a GitHub MCP directly.
When none is available, use `acli` and `gh` as items 5 and 6 say.

## Atlassian MCP call shapes

Gemini's Atlassian MCP takes a different schema from the one JIRA-FORMAT.md and Steps 1 and 5 show
(row G26 of `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`). Use these shapes in their place. The `acli` path is unchanged.

- **Step 1 read.** `getJiraIssue` with `responseContentFormat: "markdown"` and `view: "full"` (or
  `fields: ["*all"]`), plus `listJiraIssueComments` for the thread, since `getJiraIssue` reports only
  the comment count. The server does not take `responseContentFormat: "adf"`, so the rollback save
  is the `responseContentFormat: "html"` payload, written to `/tmp/agy/work-on-<KEY>-original.html`.
- **Rollback restore.** JIRA-FORMAT.md's restore step on Gemini is `editJiraIssue` with
  `contentFormat: "html"`, `responseContentFormat: "html"` and
  `fields: [{ id: "description", value: "<the saved html>" }]`.
- **Description and comment writes.** `editJiraIssue` with `contentFormat: "markdown"`,
  `responseContentFormat: "html"` and `fields: [{ id: "description", value: "<the drafted markdown>" }]`.
  Comments go through `addOrEditJiraIssueComment`, which also edits a comment in place when given its
  `commentId`.
- **Verification.** Read back with `responseContentFormat: "html"` and check the tags (`<h2>`, `<ul>`,
  `<ol>`, `<code>`, `<a href=...>`) for structure and for literal markdown left in prose.
- **Sprint.** Step 5 reads the sprint history at `fields.customFields.Sprint.value` on the full
  view, and writes `{ id: "customfield_10021", value: <sprintId> }` through `editJiraIssue`.

## Step 2: the `work-on-validate` batch

Run `run_workflow` with `ScriptPath` = `~/.melvin/config/shared_config/.gemini/workflows/work_on_validate.py`,
`Cwd` = the repo root or `<WORKTREE_PATH>`, a short `Description`, and the `args` object as `Args`
(row G43). The runner takes its stages, briefs and schemas from
`~/.melvin/config/shared_config/.agents/workflows/work-on-validate/` and does not condense them
(row G44). When the script is missing or `run_workflow` is not among your tools, take
PREFLIGHT-AND-VALIDATE.md's fallback: one `invoke_subagent` per lens, then the refute and
synthesize passes the same way.

Models follow row U1: `pro` for the lenses, triage agents, skeptics, critic and synthesizer, and
`flash` for the telemetry probes. Each agent gets 900 seconds unless `agent_timeout_s` in `args`
says otherwise, and a timeout counts as an agent that returned nothing. A refute pass with no
finding to attack starts no skeptics.

## Step 2: delegating the telemetry probes and triage agents

Delegation is `invoke_subagent`. Start the probes and the triage agents in one turn, each with the
full prompt PREFLIGHT-AND-VALIDATE.md lists: the brief, its rules function, the context block and its
schema.

## Main-thread rules and where you run

The `deny-review-in-workflow` hook is registered for Gemini. It reads `run_workflow`'s `Script` and
`ScriptPath` and denies a workflow that names a skill in its `DENIED_SKILLS`, `work-on`,
`review-and-fix` and `open-ticket` among them. The rules in BUILD-AND-SHIP.md and VERDICT-AND-JIRA.md
still hold where the hook does not reach:

- **Inside a `run_workflow` script**, do not run this skill. Say that `work-on` runs from the main
  conversation and stop.
- **As a subagent**, Step 2 does not run the batch, since a nested `run_workflow` nests the
  dispatch. Take the `invoke_subagent` fallback if you have it. A subagent usually has no user to
  answer `ask_question`, so the first question ends the run, per "Asking the user" above. If Step 8 is
  reached, `review-and-fix`'s own Gemini page aborts with `REVIEW_UNAVAILABLE_NO_FANOUT`, and
  BUILD-AND-SHIP.md's two moves apply. A re-invocation from a subagent aborts again, so the run
  stops with no PR.

`agent-tools/gemini-cli.md` names no signal that marks a subagent. Treat yourself as one when your
task came from another agent's prompt rather than from the user, or when a persona from
`~/.melvin/config/shared_config/.gemini/personas/` was prepended to it. When you cannot tell, treat
yourself as one.
