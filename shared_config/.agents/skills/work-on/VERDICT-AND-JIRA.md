# Work On: questions, verdict gate and Jira rewrite (Steps 3 to 5)

Part of [SKILL.md](SKILL.md). Every question here waits for the user, per SKILL.md, and the
rules hold on every agent. Your references page names the ask and the main-thread mechanics.

## Step 3: Ask what investigation could not settle

**Skipped entirely by `--no-assess` and `--fast`.** No investigation ran, so there is nothing this step
could be asking about, and its questions are not reassigned to Step 6. See "Argument". A genuine
product decision that surfaces later in Step 6 still goes to the user, through whichever process
skill Step 6 picked and under that skill's own rules, never as a revival of this step.

Read "Earn every question" above before asking anything. Every question here has already survived
a search of the codebase, the git history, the ticket comments, the PRs, and Datadog or Amplitude
where the claim was about production.

Ask conversationally. If a couple of genuine decisions came out of validation, put them in a
message. Ask the user with options when the choices are discrete enough to be worth them, at most
four per call, each with its real consequence and your recommendation first. Batch related ones so
the user answers a theme rather than a trickle.

**A triage question is a priority call, not a request for a number.** "How many users are
affected?" is a search somebody else owns and this skill forbids asking it. What reaches the user
is the decision. Here is what is reachable, here is what it costs, do we fix it, defer it, or run
a query first. If it carries SQL, it goes down the warehouse path below like any other query, and
the priority call is what remains after the query comes back. **Suppress the question entirely when
the answer could not change the decision**, such as an S-sized fix that gets done regardless of who
is affected, and treat that as a rule for whoever composes the question, on the workflow path and
the inline one alike.

**The defer option must say what it does.** Offer it as posting a comment carrying the impact and
cost evidence, so the ticket can be deprioritized on the tracker itself. Stating that up front is
what makes the write authorized once the user picks it, the same way option (a) is authorized by
its own wording at Step 4.

**Warehouse queries get run before they get asked.** If any probe returned a `sql` field, pool those
queries and check whether a skill that runs SQL is installed and working. Judge a candidate by what it
declares it does, not its name, and try it once. See
[DB-QUERIES.md](DB-QUERIES.md#try-to-run-them-first). Anything it answers never reaches the user, and
one failure on its environment sends everything remaining to the handoff without a retry.

**A SQL handoff is the one thing that never gets batched.** For whatever is left, pool every query into
one file and ask for it in its own message, with nothing else in it. Then re-ask on every turn until it
resolves, because a request bundled with three other questions is the request that gets skipped, and a
skipped query either stalls the run or turns into a number nobody actually has. Assume it was missed,
not refused, unless the user says so outright.
[DB-QUERIES.md](DB-QUERIES.md#keep-asking) has the exact protocol, including what counts as a decline
and what does not.

**When an answer opens a new line of inquiry, go investigate it.** Do not re-run the workflow.
Seven lenses re-reading the same tree to absorb one answer is waste, and the answer usually points
at one specific thing to go read. Re-run a single lens only when an answer invalidates that lens's
premise outright, and pass the answer in.

Questions that turn out not to matter get dropped rather than asked for completeness. Anything
still open but not blocking rides to Step 5 as a `TODO(user):` line in the ticket, and onto the
running list that "Final report" reads out.

## Step 4: Verdict gate

**Skipped entirely by `--no-assess` and `--fast`.** No verdict value exists on that path, so none of the
four below is available and neither is the a/b/c option list. The run cannot conclude the ticket is
dead, and it cannot conclude the ticket is valid either. It proceeds on the ticket as filed. See
"Argument".

**`--assess` runs this step in full and then ends the run, on every verdict.** This is the step it
exists to reach. Two things about it change on that path.

The a/b/c list on a dead ticket collapses to (a). Options (b) and (c) both continue into Step 5 and
onward to a build, and `--assess` has no build to continue into, so neither is offerable. Do not
present a choice the flag has already removed. And (a) itself is not a question here either, because
`--assess` posts the validation comment on every verdict, which is what (a) asks permission to do.
Post it and say so.

A `valid` verdict ends the run too. That is the whole point of the flag and it is the one ending the
unflagged pipeline does not have, because "then go to Step 5" below means something different when
Steps 6 through 9 are not going to run. Report where it reproduces, post the comment, and stop.

**Two things inside this step are needed elsewhere, so find them before skipping it.** The stash
settlement rule under "Valid" applies to every early exit the run can have, including ones a flag
run reaches, and it is restated at its own line below. The "### Filing the follow-up" subsection is
the machinery Step 8 reuses by name, and `--no-assess` disables that reuse rather than borrowing it.

Validation returns one of four verdict values, `valid`, `invalid`, `superseded`, or `partial`, which
fall into the three response paths below. Present the evidence for whichever it is, in chat, before
doing anything. On a bug or security ticket the triage block goes out with that evidence, in the
same message, ahead of any option list.

**Valid.** The problem reproduces at HEAD, no merged commit fixed it, no open PR covers it. State
where it reproduces, present the triage block below alongside that evidence on a bug or security
ticket, then go to Step 5. **Under `--assess`, Step 5 is where the run ends**, so this path posts the
comment and stops rather than continuing into the work.

**The triage block, on a bug or security ticket.** It rides with the verdict evidence, in the same
message, whatever the verdict is, and always ahead of the (a)/(b)/(c) list that follows Invalid and
Superseded below. Four lines: whether anybody is affected now and how that was measured, whether the
path is live and at which `path:line`, what a fix costs and why, and the recommendation with its
confidence. On a security ticket the second line is the precondition chain instead, including how
long each precondition stays valid, because a value that expires in a minute and a sequential id
are different tickets.

Name what was not established. An unattacked dismissal, an unreachable telemetry source, or a cost
estimate that never named a file all bound what this block can claim. On the workflow path, every
one of them is in the workflow's `gate_coverage`. On the inline path, where that field does not
exist, name the gap directly, the same way "You have no skeptics here" above already requires. A
confident recommendation over thin evidence is the worst thing this pass can produce, and it is
worse than no recommendation because it looks like one.

**This is not a verdict and it does not stop the run on its own.** A `worth_fixing` of `no` or
`unclear` reaches the user earlier, as one blocking question at Step 3, so by the time this gate
runs the answer is already in hand. Present the triage block together with that answer, and act on
it here. Do not ask it again. A defect that reproduces is still a defect that reproduces, and
whether it is worth the money is the user's call and not this skill's.

**Map the Step 3 answer to what happens next.** Fixing it continues to Step 5 on the ticket as it
stands. Deferring it ends the run the way option (a) below does for a dead ticket, so post the
comment carrying the impact and cost evidence, and let the stash rule's (a) branch apply. A query
that had to run first resolves through the warehouse handoff, and its answer then decides between
the other two. A query the user declined or waived leaves the call unanswered. Treat that the same
as the case below where Step 3 asked nothing. Present the block and continue, because an unmeasured
impact is never evidence of no impact.

**On an `invalid` or `superseded` verdict, this mapping does not apply.** There is nothing to fix,
so the priority call is moot. Present the triage block for context, then take the Invalid or
Superseded path below as usual. That path's own comment carries the evidence, and the two endings
never merge or double up.

**When Step 3 asked nothing, there is nothing to decide here either.** Step 3 suppresses the
priority question when the answer could not change the decision, such as an S-sized fix that gets
done regardless of who is affected. Present the block and continue.

**If `worth_fixing` is `yes`, say so in one line and move on.** The block still gets presented,
because the cost is worth knowing before Step 6, but a recommendation to proceed does not need a
decision from anybody.

**Superseded.** Something already handles it. The two causes need different evidence, and asking for
the wrong one produces a report that cannot be assembled.

- **A merged fix.** Name the PR or commit, its merge date, and the `file:line` at HEAD showing the
  behavior no longer holds. The problem is genuinely gone from the tree.
- **An open PR.** Name the PR, its author, and the files it touches, and say whether it covers the
  whole ticket or only part. **The behavior still reproduces at HEAD here**, because nothing has
  merged, so there is no `file:line` proving otherwise and you should not go looking for one. Saying
  the work is already in flight elsewhere is the whole finding. Duplicated effort and a merge
  conflict are what this catches, not a fixed bug.
- **Another ticket.** Name the key, its status, its assignee, and whether it covers the whole thing or
  part. Say how it was found, because a `duplicates` link somebody created and a text-search hit are
  not the same claim, and the user is about to close a ticket on this. If that ticket is resolved,
  treat it exactly like a merged fix and go find the `file:line` at HEAD. A Done status is not evidence
  the code changed. If it is still open, the behavior does still reproduce here, so do not go hunting
  a `file:line`, and the finding is the duplicated effort.

**Invalid.** It never reproduced, or the ticket's premise is refuted. The evidence here has a
different shape, and asking for a commit that fixed it is the wrong question, because there may be
no such commit and nothing may ever have been broken. Show instead where you looked, at
`file:line`, what the code does there rather than what the ticket claims, and which of the ticket's
specific claims the claim-audit refuted. An existing passing test over that path is strong evidence
and worth naming.

**Both stop the run. Write nothing on your own initiative.** No Jira write, no code, no commit.

Present the evidence, then offer:

- (a) post a comment carrying this evidence so the user can close the ticket themselves,
- (b) narrow the ticket to whatever still reproduces and continue from Step 5 on that,
- (c) proceed anyway, because the user disagrees with the finding.

This (a)/(b)/(c) list belongs to a dead ticket. A triage priority call is a different question,
asked once at Step 3 and never re-asked here, per the triage block above. Only the a/b/c choice
itself does not carry over, since that choice already happened at Step 3. Everything else option
(a) requires of its comment still applies to a deferral, including the drafting and read-back path,
the authorization rule, the stash rule's (a) branch just below, and the TODO roll-call.

Closing or rewriting someone else's ticket on an automated verdict is not this skill's call to
make. Option (c) is a real option. Take it at face value, note the disagreement in one line,
and continue.

If the user picks (a), post that comment. Writing nothing is the default, not a prohibition on
carrying out what the user just chose.

**Settle a Step 0 stash only once the user has chosen, and only if the run is actually ending.**
Options (b) and (c) continue into Step 5 and beyond, so restoring before they choose would put the
run back on a dirty tree, which Step 0 refused to validate against, and Step 7 would then commit the
user's unrelated changes into the ticket's commits and push them. So:

- (a), or the user stopping here: the run is over. Restore the stash, or say it is still stashed and
  where. Do not end on a dead-ticket verdict with the user's own work unmentioned.
- (b) or (c): the run continues. Leave the stash alone and let Step 7 handle it as usual.

**That comment takes the same path as Step 5's, all of it.** It is the only Jira write this skill
makes outside Step 5, which makes it the easiest one to post raw. Draft it with `writing-work-docs`,
write it per [JIRA-FORMAT.md](JIRA-FORMAT.md), and read it back to verify. Skipping any of that is how
a comment lands with literal `##` and `**` in it on the `acli` path, which is exactly the failure
JIRA-FORMAT.md exists to prevent.

**The (a) pick is the authorization. Do not ask again about the wording.** The user chose to post a
comment carrying this evidence, having read the evidence. A second confirmation on the rendered text
would be asking them to approve prose they already asked for, which is the one kind of question this
skill does not ask. Post it.

**If that comment ships a `TODO(user):` line, this ending owes the roll-call.** Option (a) ends the
run before Step 9, so the report at Step 9 never happens on this path. Emit the TODO roll-call from
"Final report" here instead, naming the comment as where each line landed. No run ends with a
published `TODO(user):` line unmentioned.

**Partially valid.** Some of it reproduces. Present the split, the evidence on both sides, and
the scope you propose to keep. Get explicit agreement on the reduced scope before Step 5,
because that scope becomes the ticket, the branch, and the PR.

**A follow-up ticket that already carved part of this one out lands here, not in `superseded`.** The
ticket is still real, it is just narrower than it reads, and the half that moved belongs to whoever owns
the follow-up. Name that key alongside the scope you propose to keep, so the user can see the work is
not being dropped. This case is easy to miss because the description still describes the whole
original problem.

**Propose filing the cut scope as its own follow-up, in this same presentation.** Show four
things and nothing else, in the same compact block shape "Final report" below uses.

```
Type      <Story, Task, or Bug>
Summary   <one line>
Points    <n>
Parent    <key, or none>
```

Showing more than these four turns the agreement into a review of drafted prose, and that is the
one wording gate this skill does not have anywhere else in the run.

**The agreement to the reduced scope is the agreement to file this.** State that plainly, or a
reader who does not see it stated will read the create as missing its own approval. Step 5 below
already rewrites the parent ticket's whole description with no preview, on this skill's stated
rule that it asks about decisions and never about wording. Whether to file a follow-up for cut
scope is a decision, and the user is making it right here, in the same answer that sets the
reduced scope. The follow-up's prose, once drafted, is wording, and a second prompt just for the
create would ask about a decision already made, which is the redundant round trip that teaches a
user their answers do not stick.

**Agreeing to the reduced scope and declining the follow-up are two different answers, and both
stay available.** Say so, or a reader cannot tell whether declining the create also reopens the
scope question. When the user takes the smaller scope and declines the follow-up, Step 5
describes the cut work in prose with no key, exactly as it does today.

### Filing the follow-up

This runs only on the agreement described above. A decline skips it, and Step 5 proceeds as it
does today.

**It runs after the agreement and before Step 5.** Step 5's "Out of scope" section names the new
key, and it cannot name a key that does not exist yet. This is what makes the line about the work
not being dropped true here, the same as it already is for a follow-up somebody else filed.

**Check the proposal's points before invoking anything.** If the `Points` value from the
proposal above is over 5, do not invoke `open-ticket` at all. Say instead that the split proposed
at Step 4 was too coarse, and ask the user to narrow the cut further until the follow-up sizes at
5 or under. This is the cheap check and it is not the only one. `open-ticket` sizes a delegated
requirement itself at its own Step 3, and a delegated call whose sizing lands over 5 aborts with
`DELEGATED_TOO_LARGE` rather than splitting into a tree. So skipping this check costs a round trip
and may come back with a number somebody still has to act on. The check sits here because this is
where the user can still narrow the cut, and `open-ticket` only has the abort.

**It invokes `open-ticket` through its Delegated entry section.** Supply the six values that
section names, mapped from what this run already has rather than restated here. The project key
comes from the originating ticket's own key, so a cut carved out of `GRO-1234` files under project
`GRO`. The requirement text is the cut scope as just agreed. The issue type is the `Type` line from
the proposal above, and it is the type that gets filed, because a delegated call takes the type from
its caller rather than deriving its own. Send it, or the user approves one type and a different one
lands. The files are what Step 2's validation already read. The originating ticket's key is
`GRO-1234` itself, this run's own ticket. The parent is that ticket's own `parent`, read from Jira,
or none when it has none.

**The recorded agreement from above is what satisfies `open-ticket`'s Step 9.** Pass it as the
delegated approval, and say plainly that this run is doing so. A run that somehow reaches this
subsection with no such agreement on record goes through `open-ticket`'s normal Step 9 gate
instead, because an issue created on nobody's authority is the one outcome that gate exists to
prevent.

**It runs in the main thread, never inside a batch or a delegated sub-agent.** `open-ticket` sits in
`DENIED_SKILLS` in `deny-review-in-workflow.py`, so on an agent where that hook is registered a
batch naming it is denied before it can run. Your references page says whether yours has it. An
agent running inside a batch could not host this gate even where nothing denies it, because putting
Step 9's approval in front of a human is exactly what such an agent cannot do. Step 2's validation
lenses are a contrast here too, but not for Step 8's reason. Step 8's reason is fan-out loss,
because `review-and-fix` inside a batch cannot launch its reviewers. This one is the gate. The repo `AGENTS.md` in `~/.melvin/config` names it as the one exception to the
fan-out reason the rest of `DENIED_SKILLS` carries.

**A failed create never blocks Step 5.** If `open-ticket` cannot file the follow-up, Step 5 still
runs and describes the cut work in prose with no key, and the final report says the follow-up
could not be filed and why. The parent ticket's rewrite is this run's main deliverable, and a
follow-up is an addition to it, not a precondition for it.

## Step 5: Rewrite the ticket

Five writes. Three board writes, which move the status to In Progress, assign the ticket to the user
and put it in the user's active sprint. Then the description gets replaced in place, and a comment
gets appended. The board writes go first, because they are mechanical and the other two need drafting.

**Under `--no-assess` and `--fast` there are three writes, the board writes.** The description rewrite and
the validation comment are both dropped, because both exist to record what validation found and
nothing found anything. There is no "other two" and no "rest of Step 5" on that path. See "Argument".

**Under `--assess` there is one write, and it is the validation comment.** No board write and no
description rewrite. The comment is drafted exactly as it is on a full run, because the phase that
produces its content ran in full. Then the run ends here. "Argument" has the per-mode table of which
of the five writes each mode keeps.

**Four things in this step are declared for the whole run and are not dropped with those two
writes.** Read them even on a flag run, because Step 7 and Step 9 both depend on them and neither
step restates them:

- **`writing-work-docs` authors every human-facing artifact**, which on a flag run means the commit
  messages and the PR title and body.
- **"### The publish override, declared once for the whole run"**, which is what permits this skill to
  publish at all. Drop it and `writing-work-docs` refuses to publish, so Step 7 cannot author a commit
  message and Step 9 cannot author a PR body. Its own heading says it is declared for the whole run.
- **"No confirmation on wording, at any step"**, which governs the commits and the PR body too.
- **The running `TODO(user):` list**, whose own paragraph says the list belongs to the run rather than
  to this write.

What a flag run does skip is the drafting spec for each dropped write, the rendered-description
rules, the comment's Evidence trail, and the write-then-verify read-back, since there is no authored
content to read back.

### Move, assign, and schedule the ticket

Three board writes, in this order. Status, then assignee, then sprint. The sprint goes last because it
is the one that can stop to ask a question, and a run that stops there has already claimed the ticket
for the user, so skipping the question leaves nothing half done.

**Reaching this step means work is going to happen, and that is the whole condition.** No verdict
check. A `valid` or `partial` verdict arrives here directly, and a dead-ticket verdict arrives here
only when the user chose Step 4's option (b) to narrow the ticket or option (c) to proceed anyway,
which are the user saying continue in plainer terms than a verdict can. Option (a) stops the run
before this step, so a ticket this run concluded should be closed never gets parked on the active
board.

**`--assess` fails that condition, so it makes no board write.** Work is not going to happen. The
flag is the user asking whether it should, and answering a question is not starting the work. Moving
the ticket to In Progress here would put a ticket on the active board because somebody asked about
it, which is the same defect as parking a dead ticket and arrives from a different direction.
Assigning it or scheduling it has the same defect. Skip all three, do not report them as no-ops, and
say `not moved (--assess)`, `not assigned (--assess)` and `not scheduled (--assess)` in the report.

**A flag run reaches this step by a fourth route and the whole condition is the same one.** No
verdict arrives, because Step 4 did not run, and the sentence above already says no verdict check
happens. What makes the move correct is unchanged: the user invoked this skill on this key, so work
is going to happen. The move is also the reason a flag run cannot skip Step 5 outright. A ticket
somebody is building against belongs on the active board whether or not anything validated it.

Fetch the ticket's available transitions rather than writing a status directly. Then:

- **Already in a work-started status.** No-op. Say so in one line.
- **Match on a transition's TARGET status, not on its name.** A transition named `Start Progress`
  leads to the status `In Progress`, and the target is the field carrying the meaning. When the tool
  exposes only transition names, match those instead.
- **Match case-insensitively against `In Progress`, `In Development`, and `Doing`**, preferring an
  exact `In Progress`. Do not hardcode one string. Projects rename this status, and a hardcoded
  match turns a renamed workflow into a silent no-op that reads like a broken skill.
- **No match, or the transition needs fields this run does not hold.** No-op. Say so in one line and
  carry on.

**A failed transition never blocks the rest of Step 5 and never ends the run.** It is a board
update. Letting it abort would give the cheapest write in this skill the power to kill the work the
run exists to do. Report the outcome in the final report either way, so a reader can tell a no-op
from a move.

This write carries no gate of its own. It rides on Step 4, and invoking this skill on a key is
already the intent to work on that key. It also carries no authored prose, so there is nothing to
mangle in conversion and nothing to read back, which is why it skips the rollback artifact and the
read-back the description write gets below. The transition either took or it did not, and the
transition list you matched against says which.

**On a flag run only the second half of that first sentence is available, and it is enough alone.**
Step 4 did not run, so nothing rides on it. The invocation is the authorization, which is the same
warrant "Argument" gives every other ungated write on that path. Everything else in the paragraph
above holds unchanged, and the no-prose half of it is why this write needs no read-back in any mode.

#### Assign the ticket to the user

Get the user's `account_id` from `atlassianUserInfo`, once, and set `assignee` on the ticket with
`editJiraIssue`. Do this whether or not someone else holds it. Invoking this skill on a key is the
claim, and a ticket somebody is building against but that shows another name on the board sends the
next question about it to the wrong person.

- **Already assigned to the user.** No-op. Say so in one line.
- **Assigned to someone else.** Overwrite, and report `assigned (was <display name>)`, so the
  previous owner is visible to whoever reads the report and can be told.
- **Unassigned.** Assign, and report `assigned`.

Read the assignee back with `getJiraIssue` after the write. This write carries no authored prose, so
that read-back is the whole verification, and a failed one reports `write failed` like the status
move does. It never blocks the rest of Step 5 and never ends the run, for the reason the status move
gives above.

#### Put the ticket in the user's active sprint

Only when the ticket is not already in an active sprint. The ticket's `customfield_10021` from the
Step 1 read is the sprint history, and if any entry in it has `state == "active"` the ticket is
scheduled already. Leave it and report `sprint kept: <name>`. A planner put it there and the run has
no better information than they had.

Skip this write for an `Epic` and for any subtask type, and report `not scheduled (<issue type>)`.
Those issue types do not carry a sprint on the tested project. `open-ticket`'s CREATE-FIELDS.md is the
record of which types do.

Otherwise infer the sprint the way `open-ticket` Step 2 does, and reuse its findings rather than
re-deriving them:

- one `searchJiraIssuesUsingJql` over `assignee = currentUser() AND sprint in openSprints()`, asking
  for `customfield_10021` by that id and not by the name `sprint`,
- filter each issue's sprint array on `state == "active"` rather than taking a position in it,
- **no active sprint found.** Ask the user which sprint, or whether to leave the ticket in the
  backlog. Do not guess.
- **two or more distinct active `boardId`s.** Ask which board. Picking silently puts the ticket on a
  board its owner does not watch.

Write `customfield_10021` through `editJiraIssue`, in the shape CREATE-FIELDS.md's sprint entry
proves, and read it back the same way as the assignee. Report `scheduled: <sprint name>`. A failed
write reports `write failed` and never blocks the rest of Step 5, same as the other two board writes.

**Draft with `writing-work-docs`.** Invoke it for both pieces. It carries the voice rules, the
banned words, the invent-nothing rule, and the no-hard-wrapping rule that keeps text from
arriving in Jira with ragged line breaks. Do not restate its rules here.

**`writing-work-docs` authors every human-facing artifact this run produces.** Not just the ticket.
The Jira description, the validation comment, the Step 4 option (a) comment, the commit messages, and
the PR title and body all go through it. There is no write path in this skill that drafts prose
without it. When an artifact has a template, hand it the template so it fills that rather than
inventing a shape.

### The publish override, declared once for the whole run

`writing-work-docs` refuses to publish, in three separate places, and a run that overrides one and
not the others gets blocked by whichever copy survived. All three are overridden here, for every step
of this skill, not just this one:

- its **Publishing** section, which says never publish anything,
- its **Hard rules** bullet `**Draft only.** Produce paste-ready text and stop.`,
- the **enumerated command list** under Publishing, which names `acli jira workitem edit` and
  `gh pr create` as writes it does not perform. `work-on` performs both.

Take everything else it says verbatim. This override is about who presses the button, not about its
prose rules, and its `TODO(user):` behavior in particular stays exactly as written.

**No confirmation on wording, at any step.** This skill does not show drafted prose and wait. The
distinction to hold: **`work-on` asks about decisions and never about wording.** Step 3's questions
and Step 4's a/b/c pick are decisions and they stay. A rendered description, a comment, a commit
message, and a PR body are wording, and none of them gets a gate.

The risk that confirmation used to carry is real and does not disappear: the ticket may not be the
user's, and the description outlives the conversation. Three things cover it now, and all three are
load-bearing rather than decorative. The Step 1 rollback artifact means the original description is
recoverable. The read-back below means a mangled write is detected rather than assumed. The "Final
report" means the user learns what was written, where, and whether it verified, without having to
ask.

**Description structure.** Use the ticket's own template if the project has one. Otherwise:

```
Problem            what is wrong now, in the reader's terms
Evidence           file:line, commit shas, PR links. one line each
Scope              what this ticket covers
Out of scope       what it does not, especially anything Step 4 cut, plus the follow-up's key
                   when one was filed
Proposed solution  the approach, and why not the alternatives
Open questions     only when non-blocking questions survived Step 3
```

Cut scope with no key reads as dropped instead of moved, and the key is what tells a reader
otherwise.

Drop any section the work does not touch rather than padding it. A rollout-percentage bump does
not need six headings.

**Comment structure.** The validation trail, so the next reader does not redo it.

```
Validated <date> against <sha> on branch <branch>.

- still reproduces at src/billing/tax.ts:88
- PR #812 (merged 2026-08-04) is not on this branch and changed adjacent code, not this path
- PR #830 (open) overlaps on the same file, so scope narrowed to the tax path only
- could not verify the claim about the nightly job. No such job exists in this repo.
```

On a bug or security ticket the trail gains the triage facts, in the same shape as every other line
here, each with its locator:

```
- path is live at src/billing/retry.ts:88, behind FLAG_RETRY_V2, and the flag is on in prod since 2026-07-02
- the error fires 340 times a day, from the Datadog query in this run
- a fix is size M, in src/billing/retry.ts, src/billing/retryQueue.ts, and src/billing/retryWorker.ts, plus a backfill over billing_invoice, which has no index on the filter column
```

**The recommendation itself is not published.** It has no locator of any accepted kind, and nothing
previews this write, so a judgement about somebody else's ticket would ship with no human having read
it. The facts belong in the trail because the next reader would otherwise redo them. The conclusion
belongs in the conversation at Step 4, where a human is present to disagree with it.

**A triage number nobody ran is a `TODO(user):` line**, exactly like any other unrun query. Do not
soften it into prose instead. `writing-work-docs` forbids hedging qualifiers, so there is no register
between a locator and a TODO line, and reaching for one produces a claim that reads as measured.

**Never a table.** A triage assessment is the natural table and a table is the single most common way
a ticket arrives mangled. One bullet per row, per [JIRA-FORMAT.md](JIRA-FORMAT.md).

Preserve the reporter's facts and links even when they read awkwardly. Say in one line what you
cut. Flag anything that looks wrong rather than silently fixing it.

**A number nobody ran is not evidence.** If a warehouse query was declined, skipped, or never
answered, the claim resting on it goes in as a `TODO(user):` line, not into Evidence. Paste the
query into that line so the next reader can run it. This is the step where an unresolved SQL handoff
would quietly become a fact on a public ticket, so check the handoff status before drafting Evidence.

**Record every `TODO(user):` line as you draft it.** Keep a running list from here to the end of the
run, each entry carrying the artifact it landed in, its locator, its text, and what would resolve it.
"Final report" reads that list out. Build it as you go rather than reconstructing it at Step 9 from
memory, because the ticket write and the report are four steps apart and a line drafted here is
exactly the kind of thing that goes missing in between. With no preview in front of this write, the
report is the only place a shipped `TODO(user):` line becomes visible to a human.

**The list belongs to the run, not to this write.** A flag run drops this write and still keeps the
list, because a `TODO(user):` line can be drafted later by Step 6, by a `--no-assess` Step 8's leftovers,
or into the PR body at Step 9, and Step 9's override of `open-pr` names the report as the single
compensating control for shipping one there unpreviewed. So a flag run starts the list empty at
Step 0 and appends to it from wherever its first entry actually comes. What the flag removes is this
step's contribution to the list, never the list.

**Write, then verify.** Write it. Then read the ticket back and confirm the formatting actually
landed, because a markdown-to-ADF conversion that half-worked leaves literal `##` and `**` sitting in
the ticket where everyone can see them. [JIRA-FORMAT.md](JIRA-FORMAT.md) has the write paths,
what survives conversion, the read-back check, the unverified-read case, and the hand-built ADF
fallback. Read it before the write, not after the check fails.

**The read-back is now the only control on this write, so its outcome is a reported fact.** It has
three outcomes and they are not two. Verified, could not read it back to verify, or failed. Carry
whichever one it was to "Final report" and put it there in those words. An unverified write is the
single thing the user most needs told, because nobody saw this text before it went out and a
half-converted description sitting on a public ticket looks exactly like a verified one from here.

**Because nothing was previewed, an automated restore is more dangerous than it used to be, not
less.** [JIRA-FORMAT.md](JIRA-FORMAT.md) bans restoring and bans hand-built ADF on a maybe. Its
reason is that a restore discards a rewrite. Do not read the absence of a preview as making that
cheap. No human has seen either version now, so a false-positive read-back that triggers a restore
destroys the new description while nobody is in a position to notice what was lost. The ban is
stronger here, not weaker. Leave the rollback artifact in place, report the check as unverified, and
stop.

**Description first, comment second, and treat them as two writes rather than one step.** The
description is the risky one, since it replaces content that already existed and is the only one
with a rollback artifact. Write it, verify it, and only then post the comment. That ordering means a
failure on the comment cannot leave you holding an unverified description at the same time.

If the description write succeeds and the comment write then errors outright, the description is not
at risk. Retry the comment on its own. Do not restore the description and do not redo the whole step,
which would revert a description that already passed its own read-back over a failure that never
touched it. That read-back is what makes the description trustworthy here, and the comment failing
says nothing about it. If the comment cannot be posted at all, say so and hand the user the drafted
text. The validation trail living in chat instead of on the ticket is a small loss. A reverted
description is not.

