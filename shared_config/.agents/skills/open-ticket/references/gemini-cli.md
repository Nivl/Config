# Gemini

How Gemini (Antigravity) carries out the steps of [SKILL.md](../SKILL.md) that differ per agent.
The verbs are in `~/.melvin/config/shared_config/.agents/agent-tools/gemini-cli.md`. The rules in
SKILL.md and its step pages hold on Gemini unchanged, "The Step 9 gate on every agent" among them.
This page names only the mechanism.

## Scratch directory

`<scratch>` is `/tmp/agy`, so every scratch file is `/tmp/agy/open-ticket-<slug>-*`. The plan file
is `/tmp/agy/open-ticket-<slug>-plan.md` and the warehouse handoff file is
`/tmp/agy/open-ticket-<slug>-queries.sql`. The shell working directory does not persist, so pass
`Cwd` set to the repo root on each `run_command`, DEDUP-QUERIES.md's git commands included.

## Step 0 item 1: finding the Atlassian MCP

Gemini has no tool search. Check the available tools for an Atlassian MCP directly. If none is
available, or the only one is an `authenticate` tool, abort with `JIRA_UNAVAILABLE_NO_TOOLING` as
Step 0 says. `acli` is not a fallback here either.

## Atlassian MCP call shapes

Gemini's Atlassian MCP takes a different schema from the one CREATE-FIELDS.md shows (row G26 of
`docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`). The field ids, the two never-write ids, the per-type split into two calls and
every rule in CREATE-FIELDS.md still hold. Only the call shape changes.

- **Create.** `createJiraIssue` takes `issueType` in place of `issueTypeName`, `assignee` as
  `{ id: "<accountId>" }` in place of `assignee_account_id`, and custom fields as `fields`, a list
  of `{ id, value }` entries, in place of `additional_fields`. Story points are
  `{ id: "customfield_10028", value: 3 }`. The sprint goes through `assignToSprint` with the numeric
  sprint id as a string. `contentFormat` takes `"markdown"` or `"html"`. Pass `"markdown"`.
- **Edit, the second call.** `editJiraIssue` takes `fields` as a list of `{ id, value }` entries, such
  as `[{ id: "description", value: "..." }, { id: "customfield_10028", value: 5 }]`. An object map
  fails the call.
- **Step 2's sprint read.** When the search returns no `customfield_10021`, re-read one returned
  issue with `getJiraIssue` and `view: "full"`, and apply Step 2's `state == "active"` filter to
  `fields.customFields.Sprint.value`, the shape G26 records for this server. Do that before
  concluding the user has no active sprint. This fallback is unverified on a real Gemini run.
- **Step 11's read-back.** Follow the Gemini shapes in `../work-on/references/gemini-cli.md`,
  "Atlassian MCP call shapes", for reading a description back.

## Step 4: the five readers and the inline fallback

Delegation is `invoke_subagent`. Start the five readers in one turn, each with its question from the
table and the request. Each reader reads and reports, and spawns nothing. When `invoke_subagent` is
not among your tools or fails, take the inline path and say so in the plan file, as Step 4 says.

## Step 9: asking the user

Write the plan file, then ask with `ask_question`, giving the plan file's path and the four
responses Step 9 offers. Create nothing until the answer arrives, and only a yes to the plan shown
in this run opens the gate. If `ask_question` errors or returns no answer, that is a decline. The
run ends at the plan file with nothing created.

## Where you run, and telling

The `deny-review-in-workflow` hook is registered for Gemini. It reads `run_workflow`'s `Script` and
`ScriptPath` and denies a workflow that names a skill in its `DENIED_SKILLS`, `open-ticket` among
them. Step 0 item 2 still holds where the hook does not reach:

- **Inside a `run_workflow` script**, there is no human to reach. Abort with
  `GATE_UNREACHABLE_NO_HUMAN` and create nothing.
- **As a subagent**, there is usually no user to answer `ask_question`. Abort with
  `GATE_UNREACHABLE_NO_HUMAN` and create nothing. A delegated call from `work-on` runs in the main
  conversation, not in a subagent, so it reaches the user.

`agent-tools/gemini-cli.md` names no signal that marks a subagent. Treat yourself as one when your
task came from another agent's prompt rather than from the user, or when a persona from
`~/.melvin/config/shared_config/.gemini/personas/` was prepended to it. When you cannot tell, treat
yourself as one, which is Step 0 item 2's rule that a run that cannot tell stops.
