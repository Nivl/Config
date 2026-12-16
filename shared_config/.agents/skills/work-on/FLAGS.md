# Work On: argument and modifier flags

Part of [SKILL.md](SKILL.md). Read this before Step 0. The rules here hold on every agent, and the
one example that names a model is on your references page.

## Argument

One positional argument, the ticket key, plus optional modifier flags in any order.

**Strip the flags before resolving the key.** Step 0 validates what is left against
`^[A-Z][A-Z0-9]+-[0-9]+$` and stops when it does not match, so a flag still sitting in the argument
either fails that check or gets mistaken for a missing key. Order does not matter once they are
stripped, and `work-on --no-assess WMP-837` is the same invocation as `work-on WMP-837 --no-assess`.

**`--review-limit` and `--ab-model` take a value.** `--ab-model` takes a model name your
agent accepts, in the spaced or the `=` form, and your references page gives examples. Strip both tokens of the spaced form, pass
the name through unchecked, and treat a missing value or one starting with `--` as malformed. The
numeric rules below are `--review-limit`'s alone. Both `--review-limit 3` and
`--review-limit=3` are the same invocation, so the space-separated form means the token after it is
the value and never the ticket key. Strip both tokens. A `--review-limit` with nothing after it, or
with a non-numeric value, is a malformed invocation. Say which and stop, rather than falling back to
a number of your own.

**Match `--no-assess` before `--assess`.** The shorter flag is a prefix of the longer one, so a scan
that tests for `--assess` first reads `--no-assess` as `--assess` plus leftover text, and the run
then does the opposite of what was asked. Compare whole tokens, longest first.

**The run never picks a flag on its own.** Every flag removes a control, and which controls a ticket
can afford to lose is the user's judgement rather than this skill's. A long validation phase is not
a reason to reach for one. Neither is a ticket that looks obviously true, because looking obviously
true is exactly what a stale ticket does.

### Modifier flags

- **`--no-assess` skips the validation phase.** Steps 2, 3, and 4 do not run at all. Step 1 reduces to
  the ticket read and the repo conventions. Step 5 reduces to the three board writes. Steps 6 through 9 run,
  `review-and-fix` included, with the two carve-outs named under "What still runs" below.
- **`--fast` skips everything `--no-assess` skips, and Step 8 as well.** `review-and-fix` does not run.
  Step 9 still pushes and still opens the draft PR.
- **`--assess` judges the ticket and builds nothing.** Steps 0 through 4 run in full. Step 5 posts
  the validation comment and makes no other write. Steps 6 through 9 do not run, so no code is
  written, nothing is committed or pushed, and no PR opens.
- **`--review-limit X` caps how many iterations Step 8's `review-and-fix` may run.** `X` is an
  integer. A value of 0 or below means no limit, which is what an unflagged run already does. A
  value of 1 means one iteration and then stop. Any higher value is a ceiling the loop stops at if
  it has not already stopped on its own. The flag is passed straight down to `review-and-fix`, which
  owns the cap and reports it, and Step 8 says what that ending may and may not claim.
- **`--ab-model <model>` makes Step 8's first iteration an A/B.** It takes a value, like
  `--review-limit`, and is passed straight down to `review-and-fix`, whose SETUP.md and Step 1 say
  what it does. With `--fast` or `--assess` there is no Step 8, so it is an error the same way.
- **`--full` tells Step 8 not to ask whether to stop early.** It takes no value. `review-and-fix`
  normally stops to ask when its own fixes dominate the findings or when iterations stop producing
  logic changes. Under `--full` it logs those signals and keeps going, so the loop ends only on one
  of its stop rows, on `--review-limit`, or on an interrupt. It changes no cap. The flag is passed
  straight down, like `--review-limit`, and like that flag it is neither a flag run nor in the
  Pipeline table's `Cut by` column.

`--fast` implies `--no-assess`. Passing both is not an error and gets no warning, because `--fast` is a
superset of it and the wider skip wins.

**No mode sets a review cap.** `--no-assess` reviews uncapped, like an unflagged run. The only cap
is one the user typed with `--review-limit`.

**"A flag run" in this file means `--no-assess` or `--fast`.** The phrase was coined for the two flags that
cut the validation phase and it keeps that meaning everywhere it appears. `--assess` cuts the opposite
end, so almost nothing true of those two is true of it, and it is always named explicitly rather than
folded into the general phrase. Read an unqualified "flag run" as excluding `--assess`. Where
`--assess` needs its own statement it has one at that line.

**`--review-limit` is not a flag run either, and it changes no step's skip condition.** It cuts
nothing from the front and nothing from the back. Every step that runs without it runs with it, Step
8 included, and the only thing it changes is how long Step 8's loop may keep going. So it never
appears in the Pipeline table's `Cut by` column, and row 8 names it in its description instead.
Read an unqualified "flag run" as excluding it too.

**`--assess` with `--no-assess` or `--fast` is an error. Stop and say so.** The combination has no
coherent reading. `--assess` exists to run the validation phase and report it, and the other two
exist to delete that phase, so the pair asks for a report on an investigation that was skipped.
Do not resolve it by picking a winner. A silent resolution of contradictory flags is how a run ends
up doing something nobody asked for, and here both readings are wrong. Ask which one they meant.

**`--review-limit`, `--ab-model` or `--full` with `--fast` or `--assess` is an error. Stop and say so.** Neither
mode runs Step 8, so there is no loop for a cap to bound or an ask to suppress, and the user has
asked to shape something they also asked to delete. This is the same shape as the contradiction above and it gets the same treatment. Do not
pick a winner, and in particular do not silently drop the cap or `--full` on the grounds that it
would have had no effect. A run that quietly ignores a flag the user typed teaches them the flag
works.

**This section is the single copy of what the flags mean, and the Pipeline table's `Cut by` column is
the per-step map.** The two bullets above summarize that map in prose, and where the summary and the
table ever disagree the table wins, since it is the one that goes step by step. Every step below
carries a one-line guard pointing back here rather than restating its own skip condition, since a
second copy is what this file says gets half-overridden. The one thing a guard may add is a carve-out
belonging to that step alone, and there are exactly two, both in "What still runs".

#### Step 5 is the only place this skill writes to Jira on its own initiative, in every mode

Each mode keeps a different subset of Step 5's five writes. Three of them are board writes, the status
move, the assignee and the sprint, and they travel together in the table below because they share one
condition, which "Move, assign, and schedule the ticket" states. No flag moves a write out of this step or
adds one outside it, which is what keeps "Nothing writes anything a human reads before Step 5" true
under all three rather than approximately true.

**Two Jira writes do sit earlier, and both predate the flags and need a human answer first.** Step 4's
option (a) posts a comment, and "Filing the follow-up" creates an issue between Step 4 and Step 5.
Neither is an exception to the sentence above, because neither happens on this skill's own initiative.
Both are already listed as the two exceptions in Constraints. What the table below governs is the
unprompted writes, which are the ones a flag changes.

| mode | board writes (status, assignee, sprint) | description rewrite | validation comment |
|---|---|---|---|
| full | yes | yes | yes |
| `--no-assess` and `--fast` | yes | no | no |
| `--assess` | **no** | no | **yes** |

**`--assess` makes no board write**, because Step 5's own condition for those three is that reaching
the step means work is going to happen, and under `--assess` it is not going to happen. Parking a
ticket on the active board, or on the user's name, because somebody asked whether it was still valid
is the exact wrong answer to that question.

**`--assess` keeps the comment because the comment is the deliverable.** A verdict that lives only in
one terminal session is a verdict the next person pays for again. The comment is what makes the
assessment outlive the conversation.

**On a dead ticket this converges with Step 4's option (a), and that is one comment rather than two.**
Option (a) already is "post the validation trail and stop". Under `--assess` that is what happens on
every verdict, so when the verdict is dead the two describe the same write. Post it once. Do not offer
option (a) as a choice on this path, since the choice it offers has already been made by the flag.

**Announce the mode before Step 0 does anything.** Name the flag, the steps it cuts, and its
costs under "What the flags cost" below. Keep it short, but do not compress it into one line at the
expense of the costs, since those are the whole point of announcing. On `--no-assess` and `--fast` the user
is about to watch a run that asks nothing and writes to Jira anyway, and this is what tells them that
is the flag working rather than the validation phase failing silently. A cap the user set
with `--review-limit` is announced here too, and Step 8 announces it again where it takes effect. On
`--assess` say that no code will be written, so nobody waits for a PR that is never coming.

**The duplicate-link note under "What Step 1 keeps" is a second, later disclosure, not part of this
one.** Its input does not exist yet here. Step 1 has not read the ticket when the announcement goes
out, so that note goes out when the read lands.

#### Step 0 is never reduced

Nothing in Step 0 is validation. The branch check, the worktree preflight, the dirty-tree stash, the
stash ownership rule, `git fetch`, and the Jira and GitHub access checks are damage control, and a
flag run needs them more rather than less. `--fast` commits, pushes, and opens a PR with nothing
having reviewed the code, so the checks that keep it off the default branch and away from somebody
else's uncommitted work are the last ones standing.

Two things inside Step 0 differ on a flag run, and both are marked at their own line. Item 1 strips
the flags, per the rule above. And the GitHub-access fallback question is not asked at all, because
everything it offers to trade away is Step 2 evidence a flag run was never going to gather. That is
the one question Step 0 drops. Every other check in it still runs. `--assess` is a separate case.
It skips item 6b, for the reason item 6b gives.

#### What Step 1 keeps, and why those two

**This subsection is about `--no-assess` and `--fast` only. `--assess` runs Step 1 in full**, because the
validation phase is what it exists to run and Step 1 is that phase's entire input. The one artifact
`--assess` gathers and never uses is the raw `adf` rollback save, which exists for a description
rewrite it does not perform. Leave the read in place rather than carving an exception around it. It
costs one call, and a Step 1 with no mode-specific branches is worth more than the call.

Two things survive under `--no-assess`, and each has a consumer that still runs.

- **The markdown ticket read**, description and comments both. It is the specification for Step 6.
  Read the comment thread even here, because a ticket narrowed or abandoned in its comments while the
  description still says the original thing is a difference Step 6 has to build against.
- **The repo conventions**, the root and nearest sub-project `AGENTS.md` and `CLAUDE.md`. Step 6
  writes code against them, and under `--no-assess` Step 8 reviews it against them too.

Everything else in Step 1 exists to feed a step that no longer runs, so it is dropped rather than
gathered and discarded:

| Dropped | Its only consumer |
|---|---|
| the `adf` read and the `-original.adf.json` rollback save | Step 5's description rewrite, which no longer happens |
| the branch-commit list | Step 2 |
| the missing-commit list, the stat, the commit-to-PR mapping | Step 2 |
| the open-PR sweep | Step 2, and Step 4's superseded path |
| the related tickets, both the linked half and the JQL half | Step 2, and Step 4's duplicate path |
| `{ kind, kind_because }` | Step 2's triage agents |
| `{ datadog, amplitude }` | Step 2's telemetry probes |

The rollback artifact is the one worth naming out loud. It exists so a botched description rewrite on
someone else's ticket can be put back, and under both flags there is no description rewrite to botch.
The board writes need no rollback, since each either took or it did not and the read-back says which.

**The dropped rows are dropped as work, not as facts.** Nothing here licenses claiming that no open
PR overlaps or that no ticket duplicates this one. Nobody looked.

**One exception, because it costs nothing.** The surviving ticket read already uses
`fields: ["*all"]`, so `issuelinks` arrives in the payload whether or not anything asks for it. If a
link of type `duplicates` or `is duplicated by` is sitting in it, **say so in one line the moment that
read lands**, naming the key. Not in the mode announcement, which has already gone out by then and
could not have known this. That is a disclosure and not a gate. It does not stop the run, it does not
become a question, and nothing downstream reads it. It exists because working a ticket somebody has
already marked a duplicate is the worst thing a `--no-assess` run can do, and the evidence for it is
already in hand.

#### What still runs, with three carve-outs

Under `--no-assess` and `--fast`, Steps 6, 7, and 9 run unchanged, and Step 8 runs unchanged under `--no-assess`
and not at all under `--fast`. Under `--assess` none of those four runs. Three things that normally
happen inside a surviving step do not, and each is a control that lost its producer rather than work
a flag meant to skip.

**`--assess` agrees no scope, so it files no follow-up either.** Step 4's "### Filing the follow-up"
subsection runs on the agreement to a reduced scope, and a reduced scope is an agreement about what
will get built. Nothing gets built here, so there is nothing to agree and no follow-up to file. A
`partial` verdict under `--assess` reports which parts are still real and stops there. This is the
same reasoning that turns Step 8's filing off under `--no-assess`, arriving from the other direction.

**Step 8 does not file follow-up tickets under `--no-assess`.** Its "Follow-ups from what review-and-fix
left" subsection classifies a leftover against the scope agreed at Step 4, and under `--no-assess` no scope
was ever agreed, so the predicate that decides what is out of scope has no value at all. Its filing
path is also a by-name reuse of a subsection that lives inside Step 4, which carries the points gate
and the approval. A Jira create has no rollback, so an undefined predicate reaching it would produce
an unapproved write rather than merely stale prose. That is one of two places these flags could make
a run less safe instead of less thorough. The other is the `TODO(user):` list under "The flags skip
work, never disclosure" below.
Report every leftover in "Final report" instead, unfiled, with the reason. Do not substitute your own
scope judgement for the agreement that never happened.

**Nothing under `--fast` may claim the code was reviewed.** Step 8 is the only reviewer in this
pipeline and it did not run. Per an explicit decision the PR body carries no disclosure of that, so
the `Mode` and `Iterations` lines in "Final report" are the entire disclosure the run produces. That
makes those two lines a control and not a formatting nicety, which is why the reporting rules name
them as mandatory on every ending.

#### What the flags cost

Say this in the announcement, and do not soften it later.

- **`--no-assess` takes every claim in the ticket on trust.** Nothing checked whether the bug still
  reproduces, whether a merged commit already fixed it, whether an open PR is already doing the work,
  or whether another ticket has carved the scope out from under it. Those are the four ways a ticket
  is dead and a `--no-assess` run detects none of them. It will work a dead ticket all the way to a PR.
- **`--review-limit` costs whatever the passes it cut would have found.** The loop stops while it is
  still finding things, which is the one ending `review-and-fix` otherwise does not have. Its
  Remaining Issues section is where any unfixed findings are, so point the reader at it rather than
  summarizing it here. A run the cap stopped is not a clean run, and nothing in this report may read
  as one.
- **`--fast` also ships code that nothing reviewed.** Not `review-and-fix`, not a human.
- **`--assess` costs the opposite thing. It answers and leaves the work undone.** The ticket is
  judged, the comment is posted, and no branch, no commit and no PR exists at the end. Say that in
  the announcement so nobody waits for a PR. Its other cost is that a `valid` verdict is the most
  expensive way to learn the ticket was fine, since the full validation phase ran to produce it.

**Never describe a `--no-assess` or `--fast` run's output as validated.** No verdict was reached, so there
is nothing to report as `valid`, and `invalid` and `superseded` are equally unavailable. The
`Validation` line in "Final report" says the phase was skipped and names the flag, which is the only
honest value it can carry.

**`--assess` is the one flag whose `Validation` line carries a real verdict**, because it is the one
flag that runs the phase. Report it exactly as an unflagged run would, with the evidence and the
locators, and with whatever the phase could not establish named as a coverage gap.

#### The flags skip work, never disclosure

Every step a flag cut is named in "Final report", and its `Mode` line names the flag. A run that
quietly did less has to look different on the way out from a run that did everything, because the
Jira ticket and the PR carry no record of which mode wrote them and the conversation is the only
place that record exists.

**Keep the running `TODO(user):` list from Step 0, in every mode.** Step 5 is where the full run
establishes it, and a flag run skips or reduces the write that paragraph sits in, so start it empty
here instead. Under `--no-assess` and `--fast` a line can still ship from Step 6, from a `--no-assess` Step 8's
leftovers, or into the PR body at Step 9, and Step 9 suspends four of `open-pr`'s human gates with
this report named as the only thing standing in their place. Dropping the list would remove that
control while leaving the four suspensions in force. That is the second of the two places these flags
could make a run less safe instead of less thorough, the first being the Jira create named under
"What still runs" above.

**Under `--assess` the list has exactly one landing place, and it is a Jira comment.** Steps 6
through 9 do not run, so no PR body and no commit can carry a line. The validation comment can, and
it goes onto a public ticket with no preview in front of it, so the roll-call is the only thing
disclosing what went out unverified. An `--assess` run with an unresolved SQL handoff is the case to
watch, since a number nobody ran becomes a `TODO(user):` line in the very comment that is this run's
whole product.

```
/work-on WMP-837                                # full pipeline
/work-on WMP-837 --no-assess                    # no validation phase. review-and-fix runs uncapped
/work-on WMP-837 --fast                         # no validation phase and no review-and-fix
/work-on WMP-837 --assess                       # validate, report, comment, stop. No code, no PR
/work-on --assess WMP-837                       # flags in any position
/work-on WMP-837 --no-assess --fast             # --fast wins, no error
/work-on WMP-837 --assess --no-assess           # contradictory, stop and ask which one
/work-on WMP-837 --review-limit 3               # full pipeline, Step 8 stops after 3 iterations at most
/work-on WMP-837 --review-limit=3               # same thing
/work-on WMP-837 --review-limit 0               # full pipeline, no cap. Same as omitting the flag
/work-on WMP-837 --no-assess --review-limit 5   # no validation phase, Step 8 stops after 5 iterations at most
/work-on WMP-837 --fast --review-limit 3        # nothing to cap, stop and say so
/work-on WMP-837 --full                         # full pipeline, Step 8 never asks to stop early
/work-on WMP-837 --ab-model <model>            # Step 8 iteration 1 also runs every role on <model>
/work-on WMP-837 --no-assess --full             # no validation phase, uncapped, no asks
/work-on WMP-837 --assess --full                # no review to run, stop and say so
```

