---
name: open-ticket
description: Turns a requirement in prose into the Jira issues for it. Infers the project, the active sprint and the assignee from the user's own tickets, reads the repo so every issue names real files and real patterns, sweeps Jira and git history for work already filed or already shipped, sizes the work against the story-point guidelines, and builds the smallest tree that fits. Drafts every description locally and waits for one approval before creating anything. Use this skill when the user says "open a ticket", "file a ticket for this", "create a Jira issue", "make tickets for this feature", "break this into tickets", or hands over a requirement and expects issues rather than code. Requires the Atlassian MCP. Do not use it to edit an existing ticket (that is work-on) and do not use it to read or summarize one.
---

Before acting, read the page for your agent in ~/.melvin/config/shared_config/.agents/agent-tools/ (claude-code.md, codex.md or gemini-cli.md) for how to carry out the verbs below.

# Open Ticket

One requirement in prose, from "what is this really asking for" through to the Jira issues for it.

Jira creation has no rollback. You cannot un-notify an assignee, you cannot un-add an issue to a
sprint, and deleting an issue leaves a hole in the key sequence. That one fact decides the shape of
this skill. `work-on` writes the ticket first and verifies afterwards, because it saved the original
description and can put it back. Nothing here is recoverable, so the single human gate sits in front
of the write at Step 9 and every step before it is a read.

## Pipeline

| Step | What happens | Writes to Jira |
|---|---|---|
| 0 | Preflight. Jira tooling, cloudId, repo | no |
| 1 | Read the request. Ask only what investigation cannot settle | no |
| 2 | Infer project, sprint, board, assignee | no |
| 3 | Rough size, pick the exploration depth | no |
| 4 | Explore the codebase | no |
| 5 | Dedup sweep, Jira and git | no |
| 6 | Duplicate gate | no |
| 7 | Size properly, build the tree | no |
| 8 | Draft every description through `writing-work-docs` | no |
| 9 | The plan gate. One approval | no |
| 10 | Create, parents first | yes |
| 11 | Read back and verify | no |
| 12 | Final report | no |

**Steps 0 through 9 read Jira and write local files, and nothing else.** That is what lets the
dedup sweep and the exploration run as hard as they like. A step that filed a placeholder issue to
hang children off would put an unapproved key on a real board, and the key stays even after the
issue is deleted.

**Pages.** This file holds the pipeline, the step list, the abort codes and the constraints. Each
step's full text is on the page "Steps" names below, so read that page before starting the step. A
section this skill names in quotes, such as "Delegated entry" or "Earn every question", is a heading
on one of those pages. "Above" and "below" next to a section name follow the step order, not the
page.

**Per-agent pages.** The steps name a verb and leave the mechanism to `references/<agent>.md`,
where the agent is `claude-code`, `codex` or `gemini-cli`. That page covers finding the Atlassian
tools, delegating Step 4's readers and its fallback, asking the user at Step 9, the scratch
directory and where this skill may run. Read it before Step 0. On Claude it also holds the baseline
copies of the passages this skill neutralized, and Claude uses those copies.

**`<scratch>` in a path is your scratch directory**, the one your agent-tools page names.

## The Step 9 gate on every agent

A Jira creation has no rollback, and Step 9 is the only control in front of one. These rules hold
on every agent, whatever the mechanism its references page names.

- **No issue is created before the user approves the plan in this run.** The approval is the user's
  own answer to the Step 9 question, given after the plan file was shown in this run.
- **A plan file left on disk by an earlier run is not approval, and neither is an approval given in
  an earlier run.** Step 9 writes and shows the file again, then waits again.
- **An answer that is not an approval is not approval.** No, edit, a question back, or anything
  else that does not say yes to the plan leaves the gate shut. Edit changes the plan, and the
  changed plan is shown and asked about again.
- **A run with no user to answer creates nothing.** Step 0 aborts with `GATE_UNREACHABLE_NO_HUMAN`
  when it can tell. When it cannot tell, it stops, per Step 0 item 2. A question at Step 9 that gets
  no answer ends the run at the plan file, with nothing created.
- **The delegated path is the one narrowing.** A caller's recorded human agreement can stand in for
  the wait, on the terms "Delegated entry" sets out, and the plan file is still written and shown.
  Nothing else stands in for it.

Your references page says how a question that cannot be answered shows on your agent.

## Steps

| Step | Page |
|---|---|
| "Assume nothing", "Earn every question", Step 0, "Delegated entry", Steps 1 to 6 | [DISCOVER-AND-SWEEP.md](DISCOVER-AND-SWEEP.md) |
| Step 5's six queries, the payload limits and the git commands | [DEDUP-QUERIES.md](DEDUP-QUERIES.md) |
| Steps 7 to 12, with "The publish override" in Step 8 | [DRAFT-AND-CREATE.md](DRAFT-AND-CREATE.md) |
| Step 8's templates and the odds rubric Step 4 reads | [TEMPLATES.md](TEMPLATES.md) |
| Step 10's field ids and create recipes, and Step 11's per-type scope | [CREATE-FIELDS.md](CREATE-FIELDS.md) |
| Step 4's warehouse ask | [../work-on/DB-QUERIES.md](../work-on/DB-QUERIES.md) |
| Step 8's format rules and Step 11's read-back | [../work-on/JIRA-FORMAT.md](../work-on/JIRA-FORMAT.md) |

## Abort codes

The convention is `<SUBJECT>_<CONDITION>_<CAUSE>`, upper snake, with a prose reason after the colon
on the same line. The literal token is the wire contract. A paraphrase of the reason with no token in
it is not an abort a caller can recognize, so a caller keying on the token reads the run as having
finished normally.

| Code | When |
|---|---|
| `JIRA_UNAVAILABLE_NO_TOOLING` | Step 0 found no Atlassian MCP. acli cannot substitute. |
| `JIRA_WRITE_DENIED` | Tooling is present and the write was refused. Kept separate because the remedy differs. |
| `DUPLICATE_FOUND: <KEY> (status <S>)` | Step 6 found a credible match. |
| `GATE_UNREACHABLE_NO_HUMAN` | Step 0 could not reach a human to answer the Step 9 gate. |
| `DELEGATED_TOO_LARGE: <points>` | Step 3 sized a delegated call over 5. One issue was approved, so the number is reported and the work is not split. |

## Constraints

- **Nothing is created before Step 9's one yes.** Every earlier step reads Jira and writes local
  files. A creation cannot be undone, so the gate belongs in front of it and there is nowhere else
  it could go. A delegated caller can satisfy that yes with a human agreement it already holds on
  record, on the terms "Delegated entry" sets out, and nothing else substitutes for it. Leave that
  path unmentioned here and this list reads as if one gate covered every create the skill makes.
- **This skill creates and reads. It never transitions, closes or deletes an issue.** A new GRO
  issue lands in To Do on its own, so a transition has nothing to fix. Deleting leaves a hole in the
  key sequence and throws away the only record of what got filed.
- **Do not use this skill to edit an existing ticket, since that is work-on's job.** A run that
  edits one ticket and creates another carries two different rollback stories, and the gate here
  covers only the creations.
- **This skill files the tree and stops. It does not write the code for what it just filed.** The
  handoff is the keys, and what happens next is the user's call. Step 9's one yes covered a tree of
  tickets, so code written off the back of it is work nobody approved, on a branch nobody asked for.
- **No Confluence.** No step in this pipeline reads or writes a page, so a page written here would
  be an artifact with no step that owns it and no reader expecting it.
- **No issue links beyond `parent`.** `createIssueLink` exists and no decision in this skill needs
  it. A link filed on a guess asserts a relationship between two tickets that no person judged.
- **The skill emits `Epic`, `Story`, `Task`, `Bug` and `Bug Subtask`, and nothing else.** `Spike`
  (10094), `Documentation` (10127), `QA` (10149) and `Design` (10551) all exist in GRO and their
  create screens were never read. Filing one would guess at its required fields, and a guessed field
  shape produces either a failed create or a ticket carrying wrong data.
- **Never invent** a Jira key, a sprint id, a board id, a field id, a file path or a point estimate.
  An invented value here becomes a real issue that somebody else has to unpick.
- **One requirement per invocation.** A run that finds the request is really two unrelated pieces of
  work stops and says so. One gate cannot cover two trees the user has not seen separated.
- **`writing-work-docs` writes every human-facing artifact here.** Every summary, every description,
  every comment. Its three refusals to publish are overridden for this run and nothing else it says
  is.
- **No agent branding in a summary, a description or a comment.** Those are human-facing prose and
  the branding reads as noise to whoever picks the ticket up.
