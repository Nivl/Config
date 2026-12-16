---
name: work-on
description: >
  Takes a Jira ticket key and drives it end to end. Validates the ticket against the code at HEAD
  and against merged work, open PRs and related tickets, sizes impact and fix on a bug or security
  ticket, rewrites the ticket from what it found, then builds, commits, reviews and opens a draft
  PR. Opens a `wt` worktree when the branch name lacks the key.
  Use it when the user says "work on WMP-837", "/work-on ABC-123", "pick up this ticket", "start
  on this ticket", or hands over a Jira key expecting the whole loop.
  Use `--assess` when they want the ticket judged and nothing built ("is this ticket still
  valid", "is this bug worth fixing", "how bad is this security issue really", "does this still
  reproduce"), which validates, reports, comments and stops. `--no-assess` skips validation and
  `--fast` also skips the review, so never answer a staleness or worth-fixing question with either.
  `--review-limit X` caps the review loop. `--full` stops its asks to end early.
  Not for only reading a ticket, or fixing a PR (fix-pr).
---

Before acting, read the page for your agent in ~/.melvin/config/shared_config/.agents/agent-tools/ (claude-code.md, codex.md or gemini-cli.md) for how to carry out the verbs below.


# Work On

One Jira ticket, from "is this still true?" through to a draft PR.

The ticket is the least trustworthy input in the whole run. It was written at some past moment,
against a tree that has since moved, by someone who may have been guessing. Everything before
Step 5 exists to find out what is still true. Everything after Step 5 is ordinary development on
a premise that has been checked.

**Both flags in "Argument" below cut into that first half, so on a flag run the premise is not
checked.** The second half proceeds anyway, on the ticket exactly as filed. That is the trade the
flags exist to make, and every sentence in this file that justifies a later step by pointing at the
validation phase is qualified by it.

**Pages.** This file holds the pipeline, the step list and the constraints. Each step's full text
is on the page "## Steps" names, so read that page before starting the step. A section this skill
names in quotes, such as "Argument", "Final report" or "Worktree preflight", is a heading on one of
those pages. "Above" and "below" next to a section name follow the step order, not the page.

**Per-agent pages.** The steps name a verb and leave the mechanism to `references/<agent>.md`,
where the agent is `claude-code`, `codex` or `gemini-cli`. That page covers moving the session into
the worktree, finding the Jira and GitHub tools, running the `work-on-validate` batch and its
fallback, delegating the telemetry probes and triage agents, asking the user, the `--ab-model`
values, and the main-thread rule for Step 4's follow-up filing and Step 8. Read it before Step 0.
On Claude it also holds the baseline copies of the blocks this skill neutralized, and Claude uses
those copies.

**`<scratch>` in a path is your scratch directory**, the one your agent-tools page names.

**Every question waits for the user's own answer, on every agent.** A step that asks the user stops
there until the user answers in this run. The write a question gates happens only after that
answer. Those writes are Step 4's option (a) comment, the defer comment from Step 3's priority
call, the follow-up create, the Step 5 sprint or board pick, the first edit after Step 6's design
question, and the Step 8 follow-up batch. When nothing can answer, such as a run with no user
attached, an unanswered question that gates one of those writes ends the run. Make none of the
writes it gates, settle a Step 0 stash as Step 0 requires, and name the open question in the
report. A question that gates no write does not end the run. Your references page says how
a question looks on your agent and how an unanswerable one shows.

## Pipeline

| Step | What happens | Writes anything? | Cut by |
|---|---|---|---|
| 0 | Preflight. Ticket key, branch, tooling, and a `wt` worktree when the branch lacks the key. | a local branch and worktree, skipped under `--assess` | never |
| 1 | Gather ground truth once, in the main thread. | no | reduced by `--no-assess` |
| 2 | Validate. Inline when the surface is small, seven parallel lenses plus the telemetry probes and the triage agents when it is not. | no | `--no-assess` |
| 3 | Ask only what investigation could not settle. | no | `--no-assess` |
| 4 | Verdict gate. Valid, invalid, superseded, or partial. | only if the user picks option (a) | `--no-assess` |
| 5 | Rewrite the ticket. Status to In Progress, assignee to the user, sprint to the user's active one, description in place, plus a validation comment. | **Jira** | reduced, see "Argument" |
| 6 | Do the work via brainstorming or systematic-debugging. Brainstorming's design is approved through one question to the user before the first edit. | local files | `--assess` |
| 7 | Commit everything, push. No PR yet. | **remote** | `--assess` |
| 8 | `review-and-fix`, every iteration up to `--review-limit`, no early stop of this run's own, and no ask to stop early under `--full`. | local commits | `--fast`, `--assess` |
| 9 | Push, then `open-pr --draft`. Always a draft, never a question. No PR opens at all when Step 8 could not run, which is a Step 8 that broke and never a Step 8 the user skipped. | **remote** | `--assess` |
| end | "Final report". PR URL, write verification, one line per shipped `TODO(user):`. | no | never |

**The two flag families cut from opposite ends.** `--no-assess` and `--fast` remove the front, so the run
builds on an unchecked ticket. `--assess` removes the back, so the run judges the ticket and stops.
`--fast` cuts everything `--no-assess` cuts plus Step 8, and where both apply the column names the
narrower one, so a row reading `--no-assess` is cut by both. Step 5 is reduced by each of those three
and each reduction keeps a different write, which is why its cell points at "Argument" instead of
naming one. `--review-limit` is in neither family, cuts neither end, and leaves Step 5 alone.

This column is the per-step map, and it is what wins if anything else in the file describes a step
differently. What each flag means, why, and what it costs is "Argument" below.

**Nothing writes anything a human reads before Step 5.** No Jira edit, no commit, no push, no PR. That is
what lets the validation phase be paranoid, and Step 4's option (a) is the single exception, a comment the
user explicitly asks for after seeing the evidence. Under `--no-assess` and `--fast` the property holds
trivially, since the phase it protects does not run and option (a) can never be offered. Under
`--assess` it holds the ordinary way, because that mode runs the phase in full and the property is
what the phase was always protected by.

**From Step 5 on, writes do not stop to ask.** The ticket, the commits, and the PR all go out without a
preview, because the validation phase in front of them is what earns that. The rule is that this skill
**asks about decisions and never about wording**. Step 3's questions and Step 4's a/b/c pick are
decisions and both stay. A rendered description, a comment, a commit message, and a PR body are
wording, and each is written, verified after the fact, and accounted for in "Final report".

**On a flag run the thing that earns those ungated writes is the flag itself, and nothing else.** The
paragraph above points at the validation phase, and a `--no-assess` run does not have one, so the
authorization has to come from somewhere. It comes from the user having asked for this mode on this
ticket, which is a narrower warrant than a validation phase and covers exactly the same writes.
Two consequences follow and neither is optional. Every one of those writes still happens without a
preview, because a flag that skipped the checking does not get to also start asking. And "Final
report" becomes the run's only account of what went out, so the reporting rules there tighten rather
than relax. A `--no-assess` run also asks the user nothing at all between Step 0 and Step 6, because both
surviving decisions named above live in steps it skips.

The "no" column above is about those artifacts, not about every remote call. Step 2 reads Datadog and
Amplitude when the ticket claims something about production, which is a read against live telemetry.
The warehouse depends on what is installed. This skill has no connection of its own, so it looks for a
skill that runs SQL and asks the user when there is none. See [DB-QUERIES.md](DB-QUERIES.md). A query
that does run is a read, and it is bounded and `SELECT`-only either way. All of that belongs to Step 2
and Step 3, so a flag run makes no telemetry read and no warehouse request of any kind.

## Steps

Read [FLAGS.md](FLAGS.md) before Step 0. Step 0 item 1 strips the flags and announces the mode from
it.

| Step | Page |
|---|---|
| "Argument", "Modifier flags" and what each flag cuts and costs | [FLAGS.md](FLAGS.md) |
| "Assume nothing", "Earn every question", "Datadog and Amplitude go to subagents", Step 0 (with "Worktree preflight"), Step 1, Step 2 | [PREFLIGHT-AND-VALIDATE.md](PREFLIGHT-AND-VALIDATE.md) |
| Step 2's wide-surface workflow: `args`, model tiers, the script, reading the result | [VALIDATION.md](VALIDATION.md), with the script in [work-on-validate.js](../../../claude_new/workflows/work-on-validate.js) |
| Step 3, Step 4 (with "Filing the follow-up"), Step 5 | [VERDICT-AND-JIRA.md](VERDICT-AND-JIRA.md) |
| Steps 6 to 9 | [BUILD-AND-SHIP.md](BUILD-AND-SHIP.md) |
| "Final report" | [FINAL-REPORT.md](FINAL-REPORT.md) |
| Every Jira write | [JIRA-FORMAT.md](JIRA-FORMAT.md) |
| Warehouse queries | [DB-QUERIES.md](DB-QUERIES.md) |

## Constraints

- **The three flags cut work and never cut disclosure.** What each one cuts is "Argument" and the
  Pipeline table's `Cut by` column, and this bullet deliberately does not restate it. What belongs
  here is the reading rule. `--no-assess` and `--fast` cut the front, so every bullet below that names a
  validation product is qualified by them, and where a bullet justifies itself by pointing at the
  validation phase, such a run keeps the rule and loses the justification. `--assess` cuts the back,
  so every bullet naming a commit, a branch, a review or a PR is qualified by it instead, and every
  bullet about validation applies to it in full. No flag adds a gate back and none removes one beyond
  what "Argument" names.
- **`--assess` and the two skip flags are mutually exclusive.** One runs the validation phase and the
  others delete it. Passing `--assess` with either stops the run and asks which was meant. Never
  resolve it by picking a winner.
- **No run ends with its mode unmentioned.** On every ending, including the ones that never reach
  "Final report" in full. The skip leaves no trace on the ticket, the board, or the PR, so the report
  is the only place it is visible at all.
- **Nothing writes before Step 5 unless the user asks for it.** Steps 0 through 4 are read-only
  against Jira, GitHub, and the working tree on their own initiative, which is what makes the
  validation phase safe to run aggressively. There are three exceptions. Step 0's worktree
  preflight is local. It creates a branch and a worktree from `origin`, writes nothing remote, and
  leaves the user's checkout alone, so it runs without asking. The other two do not move without
  an answer from the user first. Step 4's option (a) posts a comment, and it happens only after the
  user has seen the evidence and chosen it. "Filing the follow-up" creates a Jira issue between
  Step 4 and Step 5, and it happens only on the agreement to the reduced scope. Leave that second
  one off this list and a later reader treats the Step 4 filing as a bug, which is a bad way to
  discover a create that has no rollback.
- **Decisions get asked about. Wording never does.** Step 3's questions, Step 4's a/b/c pick, the
  follow-up proposal Step 4 presents alongside the reduced scope, and the one yes over Step 8's
  batch of leftover follow-ups are decisions and they stay. The Jira description, the Jira comment,
  the commit messages, the PR body, and every follow-up's drafted prose are wording. None of them
  gets a preview, a confirmation, or an "does this look right?". Both follow-up decisions belong on
  this list because each one authorizes a Jira create, and a create nobody was asked about is the
  one thing the wording rule must never be read to allow. **On a flag run all four named decisions
  are gone**, the first three with the steps that hold them and the fourth by rule, so a `--no-assess` run
  asks the user nothing from Step 0 to Step 6. That does not promote wording to askable. It means the
  run makes no decisions, which is what the flag traded for. **`--assess` keeps the first two and
  drops the last two.** Step 3's questions and Step 4's pick both run, since the phase they belong to
  runs. The two follow-up decisions are gone because nothing gets built and so no scope is agreed.
- **Every write is verified after the fact, since none is approved before it.** Read the Jira ticket
  back, fetch the PR body back. Report the Jira read-back's outcome in "Final report" using its three
  exact words. Verification replaces the preview, so skipping it leaves a write with no control on it
  at all. **A flag run has no authored Jira content to read back**, since the board writes are its only
  Jira writes and Step 5 confirmed each on its own read-back, so `Jira write` takes its fourth value and
  the PR body fetch still happens. **`--assess` is the opposite case and gets the full read-back.**
  Its comment is authored prose going onto a public ticket with no preview, and it is the run's only
  artifact, so the read-back is the only control on the only thing the run produced. Report one of the
  three exact words. Never `nothing to verify` there.
- **Nothing that shipped unverified stays unmentioned.** Every `TODO(user):` line that reached Jira or
  a PR body gets its own line in "Final report", on every ending the run can have. These artifacts
  outlive the conversation and the user did not read them before they went out, so the report is their
  only view of what went out.
- **An invalid or superseded ticket stops the run.** Step 4 writes nothing on its own initiative. It
  never closes the ticket, and it does not comment or start a branch until the user picks one of
  Step 4's three options. Executing option (a) afterwards is the user's decision being carried out,
  not this rule being broken. **A `--no-assess` or `--fast` run cannot reach this rule and does not get to
  claim its protection.** Nothing produced a verdict, so no ticket is found invalid or superseded and
  none stops the run. This is those two flags' central cost rather than a gap to patch. A `--no-assess` run
  works a dead ticket through to a PR and never notices. Say so in the announcement, and never report
  such a run's ticket as valid on the grounds that nothing stopped it. **Under `--assess` every
  verdict stops the run, `valid` included**, so this bullet names the rule too narrowly there. What
  stops an `--assess` run is the flag and not the verdict.
- **Every claim carries a locator.** `file:line`, a commit sha, a PR number, a Jira key, or a Datadog
  or Amplitude query with its result. A claim without one is reported as unverified.
- **A related ticket found by text search is not a duplicate until somebody reads it.** A Jira link
  type is a person's judgement and carries weight. A `"search"` hit is two tickets sharing a word.
  Never close, narrow, or supersede a ticket on the strength of a search hit alone.
- **Search before you ask.** A question answerable by `rg`, `git log`, `git blame`, the ticket's
  comment thread, an existing PR, a related Jira ticket, Datadog, or Amplitude is not a question. See
  "Earn every question".
- **Try a query skill before asking, then never improvise past it.** An installed skill that declares
  it runs SQL is the one sanctioned way to run a query here. No database client, no connection string,
  no credentials from a file or the environment. See [DB-QUERIES.md](DB-QUERIES.md).
- **A warehouse ask is a file, not a paragraph.** Numbered queries plus an absolute path plus a
  follow-up on every turn until it resolves. Silence is never a decline.
- **Every warehouse query is `SELECT` only, and always bounded.** No statement that mutates data or
  schema. A date filter, an id range, or a `LIMIT` on every query, aggregates included. Assume nothing
  checks this for you, and note the bound matters most when a skill runs it, because then no human
  reads it first. See [DB-QUERIES.md](DB-QUERIES.md).
- **Never guess a number.** Not from a query that could not run, not from one the user declined,
  not from reasoning about table sizes. An unrun query leaves an unverified claim, and unverified is
  what the ticket says.
- **Never assume to avoid asking either.** The two failure modes are asking what you could have
  looked up and guessing what you could only have asked. Investigation separates them.
- **The workflow is optional.** Small surface, investigate inline. Wide surface, fan out. It
  runs once either way, never in a loop, and it is for Step 2's validation lenses only, never for
  Step 8's reviewers. **A flag run takes neither path.** "Optional" here is a choice between two ways
  of validating, and a flag run does not validate, so it is not the inline path with the ceremony
  removed. The inline path is a real pass over the code that reports what it found. **`--assess` takes
  one of the two paths normally**, chosen by surface size exactly as an unflagged run chooses.
- **Never invent** a ticket key, a PR number, a dashboard link, a date, a metric, or a test
  result. Unknown becomes a `TODO(user):` line, and every one of those reaches "Final report".
- **A triage recommendation never gets published.** The facts go into the Jira comment with their
  locators. The recommendation stays in the conversation at Step 4. Step 5 explains why. **This bites
  hardest under `--assess`**, because "is this bug worth fixing" is the question that flag exists to
  answer and the recommendation is the answer. It still does not go in the comment. The comment
  carries the impact, the reachability and the fix cost with their locators, and the recommendation
  goes to the user in the report. A recommendation on a public ticket reads as a decision somebody
  made, and under `--assess` nobody has made one yet.
- **`worth_fixing: 'no'` requires evidence that reaches.** A query with a result, a flag state at a
  `file:line`, or a precondition chain read out of the code. An unmeasured impact is `unclear`, never
  `no`. "No telemetry covers this path" and "nobody is affected" are opposite conclusions and only one
  of them stops work.
- **A flag run produces no triage at all, so the two bullets above have no subject.** No `kind` was
  recorded, no triage agent ran, and no `worth_fixing` value exists in any state, including `unclear`.
  A flag run therefore never reports whether the work was worth doing, in the conversation or on the
  ticket. It is not that the impact came back unmeasured. Nobody asked. **`--assess` produces the
  triage in full and both bullets above bind it**, which matters more there than anywhere else, since
  "is this bug worth fixing" is a request that routes straight to that flag.
- **Verify the Jira formatting by reading it back.** Do not trust that the markdown converted. A
  flag run writes no markdown to Jira, so there is nothing to convert and nothing to distrust.
- **Execution mode is not a question.** When `writing-plans` offers its Execution Handoff choice,
  take Subagent-Driven (`superpowers:subagent-driven-development`) and say so in one line. Every other
  question that skill asks still goes to the user. Honor an explicit request for inline execution.
- **The PR is not a question either.** On any run that reaches Step 9 it always opens, always as a
  draft, unless Step 8 could not run at all. **`--assess` never reaches Step 9 and opens no PR**, and
  that is the rule working rather than an exception to it. **"Could not run at all" means Step 8
  broke, never `--fast`.** A `--fast` run has no Step 8 by instruction and still opens the draft, so
  that exception does not reach it. Both distinctions have to be here rather than only in Step 9,
  because a short absolute in Constraints is the copy most likely to win a conflict, and a run that
  read only this bullet would either refuse the PR `--fast` requires or invent one `--assess` has
  nothing to build from. Step 9 suspends four of `open-pr`'s gates by name, on every mode, and lets
  its `TODO(user):` lines ship. Every other question `open-pr` asks, including which template to use,
  still goes to the user.
- **`writing-work-docs` writes every human-facing artifact here.** Ticket description, validation
  comment, option (a) comment, commit messages, PR title and body. Its three refusals to publish are
  overridden for this whole run, and nothing else it says is. **A `--no-assess` or `--fast` run has two of
  those five**, the commit messages and the PR title and body, and routes both through that skill
  exactly as usual. The other three belong to writes those flags dropped. **An `--assess` run has
  exactly one**, the validation comment, and it is the whole product of the run, so it is the one
  artifact in this skill where that routing carries the most weight.
- **One ticket per invocation.** A run that discovers the work spans two tickets stops and says
  so.
- **Never force-push and never rewrite pushed history.** Step 8 adds commits on top.
- **No agent branding in the ticket, the comment, or the PR body.** No generated-with footer, no
  `Co-Authored-By` there. Those are human-facing prose and the branding reads as noise in them.
  **Commits are the exception**: follow whatever trailer convention the repo already uses, which in this
  one means keeping the `Co-Authored-By` trailer. A commit trailer is metadata rather than prose, git
  has a standard field for it, and a skill that told a run to drop it would be instructing it to break
  the convention every other commit in the history follows.
