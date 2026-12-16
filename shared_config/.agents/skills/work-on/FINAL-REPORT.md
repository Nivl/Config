# Work On: final report

Part of [SKILL.md](SKILL.md). The rules hold on every agent.

## Final report

**The run ends with this report, and it is its own message.** Nothing else in it. Not a preamble, not
a next-steps offer, and not an outstanding SQL request, which gets its own separate message per
[DB-QUERIES.md](DB-QUERIES.md). The report is where a run with no preview gates accounts for
everything it wrote while nobody was looking, so it is the one output that must not be skimmable
past.

**The `Mode` line is part of the report, not something else in it.** "Nothing else in it" bans a
preamble and an unrelated request. It does not ban a field. On a flag run the `Mode` line is the only
place the run discloses that it did less, and under `--fast` it is the only place in the world that
records that nothing reviewed the code, since the PR body carries no such note. Read the rule as
protecting the report from padding rather than as fixing its field list.

```
Mode          full | --no-assess | --fast | --assess   (steps cut: <list>)
PR            <url>  (draft) | not opened (--assess: nothing was built)
Ticket        <url>  (description: rewritten | write failed | skipped (<flag>); comment: posted | not posted | skipped (<flag>))
Status        moved to <name> | already <name> | no matching transition | write failed | not moved (--assess)
Assignee      assigned | assigned (was <display name>) | already assigned | write failed | not assigned (--assess)
Sprint        scheduled: <name> | sprint kept: <name> | not scheduled (<issue type>) | left in backlog (user's choice) | write failed | not scheduled (--assess)
Follow-ups (<n>)
  - <key>  filed from the Step 4 scope cut  <one-line summary>
  - <key>  filed from a Step 8 leftover  <one-line summary>
  - could not file  <Step 4 scope cut | Step 8 leftover>  <why>
  - not filed  Step 8 leftover  no Step 4 scope was agreed (--no-assess)  <one-line summary>
Branch        <name> | none created (--assess)
Jira write    verified | could not read it back to verify | failed | nothing to verify (<flag>)
TODOs (<n>)
  - <artifact> <locator>  <the line's text>  -> <what would resolve it>
Validation    <what it changed about the ticket> | <the verdict, on --assess> | skipped (<flag>)
Iterations    <n> review-and-fix passes [capped at <X>] | 0 | skipped (--fast) | not reached (--assess)
Stash         restored | still stashed at <sha> | none
```

**`Mode` goes first, because it governs how every line under it reads.** A `Validation` line saying
`skipped` is a flag working as asked when `Mode` says `--no-assess`, and a bug when `Mode` says `full`. A
`PR not opened` line is correct under `--assess` and a failure under every other mode. Name the steps
cut explicitly rather than leaving the reader to look up what the flag does: `2, 3, 4` for `--no-assess`,
`2, 3, 4, 8` for `--fast`, and `6, 7, 8, 9` for `--assess`. Write `Mode full` on an unflagged run
rather than omitting the line, for the same reason zero TODOs is stated below. A missing `Mode` line
and a `full` one are not distinguishable to a reader, and the whole point of the field is that a
reduced run looks different from a complete one.

**An `--assess` report is the run's entire product, so it carries the verdict rather than pointing at
it.** Every other mode reports on writes and hands the reader a PR to go read. This one has no PR and
no branch, so the `Validation` line is the deliverable and gets the verdict, the evidence with its
locators, the triage block on a bug or security ticket, and whatever the phase could not establish.
One line is the skeleton's shape and not a length limit here.

**`Iterations` distinguishes three states and never conflates them.** A count is a review that ran.
`0` is the `REVIEW_UNAVAILABLE_NO_FANOUT` abort, where the review was supposed to run and could not,
and it always appears with the sentinel in the `PR` field. `skipped (--fast)` is a review the user
removed, and it appears with a real PR URL. The last two are both zero passes and they mean opposite
things about whether the run did what was asked.

**The cap note is part of the count.** Add `capped at <X>` when the user set a cap. Add the note
whether or not the cap is what stopped the loop, since a run that finished early under a cap and a
run that had no cap at all are not the same run. Whether the cap did the stopping is
`review-and-fix`'s own report to make, on its Outcome line, and this line does not restate it.
Never write the note on the `0`, `skipped (--fast)` or `not reached (--assess)` values. A cap
alongside any of those three is the error "Argument" already rejects, or a review that never
launched, and in both cases there was no loop for it to bound.

**`Jira write` has four values and each is exact.** `nothing to verify (<flag>)` is the one for a flag
run, where the board writes are the only writes and each is confirmed by its own read-back in Step 5,
so there is no authored content to read back. Do not print `verified` there. That word reports a read-back that
did not happen, and the other three values all assert one did.

**Every `TODO(user):` line that shipped gets its own line, wherever it landed.** The Jira
description, the validation comment, the option (a) comment, the PR body. Read them off the running
list, which Step 5 starts on a full run and Step 0 starts on a flag run, so it exists either way. On
a flag run only the PR body is among those four landing places, and the roll-call matters at least as
much there, since it is the only control left on that write. Never summarize them as a count, never
fold two into one line, and
never write "some open questions remain". The whole point is that a human who never saw these
artifacts before they went out can see, in one place, exactly what went out unverified and where to
find it.

**Zero TODOs is stated, not omitted.** Write `TODOs (0)  none`. A missing section reads identically
to a forgotten one, and the reader cannot tell which they are looking at.

**Every follow-up this run created or attempted gets its own line, naming its key and which case
created it, or naming why a create failed.** The Step 4 scope cut and a Step 8 leftover are the
two cases, and each filed key says which one filed it. `<n>` counts every line in the list, filed
keys and failed creates together, never successful creates alone. A run that creates a Jira ticket
and never says so hands the user a ticket they do not know exists, and the whole point of
reporting a create is that nothing previewed it before it went out.

**A follow-up that could not be filed gets its own line too, naming why.** Step 4's "### Filing the
follow-up" subsection, and the "### Follow-ups from what review-and-fix left" subsection that
reuses it, both say a failed create never blocks the rest of the run. This line is where that
failure becomes visible to a human instead of disappearing into a step that just moved on. A run
with one failed create and no successful ones still shows that one line, because the count above
already includes it.

**Zero follow-ups is stated, not omitted, for the same reason as zero TODOs above.** Write
`Follow-ups (0)  none` only when neither trigger produced any candidate at all, filed or failed. A
missing section reads identically to a forgotten one here too.

**On a flag run neither trigger exists, and that is a different state from producing nothing.** The
Step 4 cut cannot happen because Step 4 did not run, and under `--no-assess` the Step 8 bucket is empty by
rule rather than by outcome. Write `Follow-ups (0)  no trigger ran (<flag>)` rather than a bare
`none`, so a reader can tell a run that looked and found nothing from a run that never looked. A
`--no-assess` Step 8 that did produce leftovers reports each one on a `not filed` line, and those count
toward `<n>` exactly as failed creates do.

**`Jira write` uses those exact words.** `could not read it back to verify` is the phrase
[JIRA-FORMAT.md](JIRA-FORMAT.md) requires for that outcome. Unverified is its own result. Do not fold
it into either verified or failed, and do not soften it, because it is the outcome the reader most
needs to act on.

**Every field is filled from what happened, never printed as written.** The skeleton above is a
shape, not a sentence to copy. This matters most on the `Ticket` line, because Step 5 is two
independent writes and either can fail on its own. Fill each half separately. `comment: not posted`
is the right value whenever the comment errored out per Step 5, or was deleted rather than left
half-converted per [JIRA-FORMAT.md](JIRA-FORMAT.md), and on that value say again where the drafted
comment text was handed over, since the validation trail then exists only in chat. Never print
`posted` for a comment that is not on the ticket. `Jira write` does not cover this: it reports the
read-back on content that did land, so it can honestly read `verified` on a run whose comment never
posted at all.

**`skipped` and `not posted` are different values and a flag run uses the first.** `not posted` means
the write was attempted or drafted and did not land, which is why it carries the extra duty of saying
where the drafted text went. On a flag run nothing was drafted, so there is no handover to point at
and nothing was attempted. Print `skipped (<flag>)` on both halves and add no handover note. Reading
`not posted` there would send the user looking in the conversation for a comment that was never
written.

**`--assess` splits the two halves.** Its description half is `skipped (--assess)`, since no rewrite
was drafted. Its comment half takes the ordinary values, `posted` or `not posted`, because the comment
really was drafted and really was attempted. A `not posted` there carries the full handover duty and
matters more than usual, since that comment is the whole product of the run and the conversation is
then the only place it exists.

**No run ends with a published `TODO(user):` line unmentioned.** This holds on every ending, not just
the one that reaches this step. The Step 4 option (a) exit, the Step 8 no-fanout abort, and the
`open-pr` failure path all emit the roll-call too. Same rule as the stash disclosure, for the same
reason: it is the user's problem now, and they cannot see it from where they are sitting.

**No run ends with a filed follow-up unmentioned either.** A follow-up can reach Jira well before
this step runs, since a Step 4 cut files before Step 5 and a Step 8 leftover files before Step 9.
The Step 8 no-fanout abort and the `open-pr` failure path both name every follow-up filed by that
point, the same way each already names its `TODO(user):` lines. The Step 4 option (a) exit does not
carry this risk. That exit belongs to a dead ticket and a Step 4 follow-up belongs to a partially
valid one, so the two never happen in the same run.

**No run ends with its mode unmentioned.** This is the same rule as the two above and the stash
disclosure, applied to the thing the flags introduce, and it binds on every ending rather than only
the one that reaches this step. A Step 0 abort, a Step 6 that hands back, a `--no-assess` Step 8 that
aborts twice, and an `open-pr` failure all state the mode. The reason is sharper here than for the
others. A `TODO(user):` line and a filed follow-up both leave a trace somebody can find later, on
the ticket or the board. A skipped validation phase leaves no trace at all, and under `--fast`
neither does a skipped review, since the PR body is silent by decision. So the report is not the
best record of what the flags did. It is the only one, and a run that omits it has made the skip
undetectable rather than merely undocumented.

