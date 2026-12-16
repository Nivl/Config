# Work On: build, commit, review and draft PR (Steps 6 to 9)

Part of [SKILL.md](SKILL.md). The rules hold on every agent. Your references page names the ask,
the main-thread mechanics for Step 8, and what stops a review that runs where it cannot fan out.

## Step 6: Do the work

**Skipped entirely by `--assess`, along with Steps 7, 8, and 9.** The run ended at Step 5 on that
path. Nothing here runs, no process skill is picked, and no code is written. See "Argument".

Pick one process skill and announce which and why.

**`superpowers:systematic-debugging`** when behavior is already wrong and the cause is not yet
known. Signals: a stack trace, an error message, "returns X instead of Y", "stopped working
after", a failing test, a regression, a metric that dropped.

**`superpowers:brainstorming`** when the work is new behavior, or when the cause is understood
and the open question is what to build. Signals: "add", "support", "allow users to", a feature
request, several defensible approaches, or a bug whose root cause Step 2 already pinned down so
there is nothing left to diagnose and only a fix to choose.

When both fit, run `systematic-debugging` first to confirm the cause, then `brainstorming` for
the shape of the fix. When neither clearly fits, run `brainstorming`. A wrong pick here is cheap
to correct and stalling to decide is not.

Step 2 already produced the reproduction, the blast radius, and the constraints. Hand those to
the process skill rather than making it rediscover them.

**On a flag run none of those three exists, so the process skill does the discovering.** Hand it the
ticket and the repo conventions, which is what Step 1 kept, and say plainly that no reproduction was
established and no blast radius was measured. Do not synthesize either one to fill the handoff. This
is also why the pick above matters more on this path than on the full one: `systematic-debugging`
starts by establishing the behavior, and on a flag run nothing has, so a bug ticket that would have
gone to `brainstorming` after Step 2 pinned the cause has no pinned cause to build on.

### The brainstorming gate is a question you ask, not a rule you remember

Measured on five work-on runs of September 2026, `superpowers:brainstorming` was invoked in each
and its approval gate was skipped in three. The skill text loaded, and the next assistant sentence
was "Now the implementation" or "Writing the new tests now". No classification, no design, no
approval. In the two that held, the design was presented and the user answered before the first
edit. The difference was not the skill. It was whether the orchestrator treated Step 3's ticket
approval as design approval, and by Step 6 the context holds enough validation material that it
did.

So the gate here is mechanical. Before the first file edit or write in Step 6, three things happen in
this order, and the skill's own HARD-GATE is satisfied only by all three:

1. Say the classification out loud, `spike`, `bounded` or `architectural`, with the one sentence
   the brainstorming skill asks for. If the run keeps a log, it goes there too as
   `design classification=<...> reason="<...>"`.
2. Present the design as the skill prescribes for that path. For `bounded` that is a few
   sentences to a few short paragraphs in chat: approach, files touched, how it is tested.
3. Ask the user, two options, approve and change, with the design's summary as the question. The
   answer is the gate. Code is written after it and not before. With no user to answer, no code is
   written, per SKILL.md.

**Step 3's approval is not this approval.** Step 3 approved a ticket, meaning what the work is.
This approves a design, meaning how it is built, and the user has not seen that yet. A ticket
rewrite that the user accepted does not carry an approach with it. Nor does the packet Step 2
hands over. Both are inputs to the design, and the design is what the question shows.

**"Bounded" is the common answer and it is still gated.** Every run so far classified bounded,
which means no spec file, no `writing-plans`, and no per-task subagents. That is the right call
when the flow being changed already exists in the repo. It does not shorten the gate. A bounded
design is short, and its approval is one question, and both happen.

### Take Subagent-Driven execution without asking

The brainstorming path runs on into `writing-plans`, and that skill ends with an "Execution Handoff"
section offering two ways to implement the plan it just wrote:

1. **Subagent-Driven** (which it already marks recommended), a fresh subagent per task with review
   between tasks, via `superpowers:subagent-driven-development`.
2. **Inline Execution**, batched in the current session with checkpoints, via
   `superpowers:executing-plans`.

**Pick Subagent-Driven. Do not put the question to the user.** Say in one line that you are taking it
and keep going.

The prompt comes from `writing-plans`, not from `brainstorming`, so it arrives two skills downstream
and after the plan is already written and saved. That is the moment to recognize, and it is easy to
miss because by then several skills have handed off in sequence.

Two reasons the choice is already made here. A `work-on` run is long and mostly unattended, and its
whole design is to spend the user's attention on the validation questions in Step 3, where only a
human can answer. Asking them to pick an execution mode they picked the same way last time spends
that attention on nothing. And a fresh subagent per task keeps one task's context from bleeding into
the next, which matters more than usual on this path, because Step 2 has already filled the main
thread with validation findings, telemetry digests, and merged-PR diffs.

**A flag run loses both of those reasons and keeps the default anyway, on a third one.** Step 3 does
not run, so there are no validation questions the user's attention was being saved for, and Step 2
does not run, so the main thread arrives here nearly empty. Neither reason survives. What replaces
them is the flag itself: a user who asked for `--no-assess` or `--fast` asked for fewer interruptions, so
an extra question about execution mode is the last thing that path should produce. Take
Subagent-Driven, say so in one line, and keep going. The rule holds in every mode. Only its
justification changes.

If the user asks for inline execution, in the invocation or at any point during the run, take it. This
is a default, not a policy. Anything else `writing-plans` asks for still goes to the user as normal.
This overrides only the execution-mode question.

## Step 7: Commit and push

**Skipped entirely by `--assess`.** No work was produced, so there is nothing to commit and nothing
to push. The stash pop below is the one thing that still has to happen on that path, and it happens
at the `--assess` ending instead. See "Argument" and Step 0's stash rule.

Commit everything the work produced.

**`writing-work-docs` writes the commit messages too, and it gets handed the repo's convention.** A
commit message is prose a human reads, so it belongs to that skill like every other artifact here.
It already looks up local convention with `git log --format='%s%n%b' -20` and it already follows an
artifact's own template. Give it the three things it cannot infer from this repo on its own:

- the conventional-commit types from `.github/semantic.yml` when that file exists,
- the ticket key, which goes in the body,
- the trailer convention below, which is the one place its no-branding stance does not apply.

**The `Co-Authored-By` trailer survives.** `writing-work-docs` has no commit-trailer rule, so its
general no-agent-branding stance would otherwise arrive by default and strip it. It does not apply to
a commit trailer. See the constraint at the end of this file for why: a trailer is metadata rather
than prose, git has a standard field for it, and every other commit in this repo's history carries
it. Tell the skill to keep it rather than letting it decide.

**Put the ticket key in the commit body.** Never in a code comment. This is not bookkeeping.
Step 8's ticket-compliance reviewer finds its ticket by regexing `[A-Z][A-Z0-9]+-[0-9]+` out of
the commit messages in range, so a commit trail with no key means that reviewer silently finds
nothing to check and reports no issues. The one reviewer positioned to catch a build that drifted
from the ticket you just rewrote is the one you disable by forgetting this.

**The rule holds in every mode, and its reason changes in both.** Under `--no-assess` Step 5 rewrote
nothing, so that reviewer checks the build against the ticket as filed, which Step 8 says is worth
more on that path rather than less. Under `--fast` the reviewer does not run at all, and the key
still goes in, because the commit trail outlives this run. Whoever reviews this branch by hand, and
`review-and-fix` if it is invoked on the branch later, both find the ticket the same way.

Push the branch. **Do not open a PR.** Step 8 runs against the branch range, and Step 9 opens
the PR once the review loop has stopped finding things. A PR opened here collects review noise
on commits that are about to be rewritten.

**Pop the Step 0 stash now, if you made one and it is still there.** The work is committed, so a
restore can no longer be mistaken for part of it.

Apply the **sha** you recorded in Step 0, not `git stash pop` and not `stash@{0}`. Those two are the same
operation, and both take whatever is on top of the stack, which by now may be an entry Step 6 or Step 8
created, or one the user made in another terminal. Find your entry by sha and apply that one:

```
git stash list --format='%H %gd %s'
git stash apply <recorded-sha>
git stash drop <the stash@{N} whose sha matched>
```

`apply` then `drop` rather than `pop`, so a conflict leaves the entry in the stack instead of consuming
it. Check the sha is still listed first: Step 4 settles the stash on the paths where the run ends there,
so on those paths there is nothing left to apply and a blind attempt errors.

Step 8 needs a clean tree, so if the pop leaves changes in the tree, tell the user and settle it with
them before starting the review loop rather than sweeping their work into a review commit.

## Step 8: review-and-fix, all the way

**Skipped entirely by `--fast` and by `--assess`. Runs under `--no-assess` with one carve-out named
below.** On `--fast` no reviewer runs, `Iterations` reports the flag rather than a count, and
Step 9 still opens the PR. On `--assess` there is no diff to review, since Step 6 wrote nothing,
and Step 9 does not run either. See "Argument".

Invoke `review-and-fix`. Let it run every iteration it wants, up to the cap when there is one.

That skill imposes no iteration cap of its own. Its loop continues only while each pass commits at
least one real fix, so a long run means it is still finding things. Do not interrupt it, do not
summarize partway and call it finished, and do not pass any flag that shortens it.

**"Any flag that shortens it" means a flag this run chose, not one the user gave.** The two are
opposite directions. `--fast` removing this step, and `--review-limit` bounding it, were both decided
before the run started and are both disclosed in the report. Shortening the review from inside is
this run quietly getting less than it asked for, and that is the thing the sentence above forbids.
So there is no middle setting the run may pick for itself, and every number that reaches
`review-and-fix` is one the user typed.

**Pass the cap down when there is one.** Invoke `review-and-fix` with `--review-limit <X>`, where
`<X>` is the user's value, per "Argument". Pass nothing when there is
no cap. That skill owns the cap, stops on it, and reports the ending, so do not count iterations here
and do not stop the loop from outside. Pass `--full` and `--ab-model <model>` too when the user gave them, and name them in the
announce line below.

**Announce the cap before invoking, when there is one.** One line naming the number.

Three things to get right when invoking it:

- **Do not pass `--skip-ticket`.** Step 0 confirmed Jira access, so the ticket-compliance
  reviewer can run. Checking the diff against the ticket is worth more here than anywhere else,
  because Step 5 just rewrote that ticket and this is what catches a rewrite that drifted from
  what got built. There is no flag for passing the key. That reviewer reads it out of the commit
  messages, which is why Step 7 puts it there. Confirm it did before trusting a clean result.
  **Under `--no-assess` the reason inverts and the instruction stands.** Step 5 rewrote nothing, so that
  reviewer checks the build against the ticket exactly as somebody else filed it, unvalidated. That
  is the only check in a `--no-assess` run comparing the code to the ticket's own words, which makes it
  worth more on this path than on the full one rather than less.
- **Pass `--branch`, so it always runs in branch mode.** The whole diff is local, so the
  branch range is the review's scope whether or not a PR exists. `take-over` reaches this step
  with a PR open and passes the same flag, which keeps the two invocations identical. Discussion
  Context comes back empty and nothing is wrong.
- **Step 8 runs in the main thread.** Never wrap `review-and-fix`, or any reviewer, in a batch, and
  never hand it to a delegated sub-agent. An agent running inside a batch cannot delegate, so a
  skill that fans out into sub-agents has nothing to fan out with inside one. Your references page
  says what stops it on your agent. `review-and-fix` cannot launch its reviewers, and `in-depth-review` cannot
  launch its eight to eleven roles. What comes back is an abort with no coverage, not a review.
  Step 2 is what makes reaching for a workflow here feel natural, and it is the contrast rather
  than the precedent. Its seven lenses, its telemetry probes, and its triage agents are all leaf
  readers that spawn nothing, so they lose nothing inside a workflow agent. A reviewer is itself
  a fan-out, so it loses everything.

It commits each fix and never pushes. Step 9 pushes.

### Follow-ups from what review-and-fix left

`review-and-fix` has no out-of-scope category. Its "Remaining Issues" section covers findings
that did not become a commit, and the reasons it names are a row 2 stop, a fix abandoned because
lint or tests failed, and a finding skipped for want of a test. Its "Tickets examined" section
carries deferred and dismissed ticket findings with a decision. Nothing in either section says a
finding belongs to a different ticket. The classification below is `work-on`'s own judgement
against the scope agreed at Step 4, not something the review reports for you.

Once `review-and-fix` returns, read both sections and sort every item in them into exactly one of
two buckets.

**Unfinished here.** A fix abandoned because lint or tests failed. A finding skipped for want of a
test. A row 2 stop. None of these becomes a ticket. Step 8 says run `review-and-fix` all the way.
Filing a ticket for a test failure converts that failure into a backlog item that reads like
planned work, so the failure stops being visible as a failure. This is the rule a well-meaning run
is most likely to break, so check every item against it before proposing anything.

**Belongs to a different ticket.** A finding about code that the scope agreed at Step 4 does not
cover. Only items in this bucket get proposed.

**Under `--no-assess` this bucket is empty and nothing here files anything.** Its membership test is
"outside the scope agreed at Step 4", and on that path no scope was ever agreed, so the test has no
value to evaluate rather than a value of false. "Argument" has the reasoning under "What still runs".
Two things it does not say, which belong to this bucket alone. Do not substitute your own reading of
the ticket for the agreement. And do not fall back to the ticket as filed either, since nothing
validated it and the whole reason a scope gets agreed at Step 4 is that the filed one is
untrustworthy. Every leftover goes to "Final report" unfiled and named, with the flag as the reason.

Put an item you cannot confidently place into "Unfinished here." The cost of leaving real
out-of-scope work unfiled is that somebody finds it later. The cost of filing unfinished work as a
ticket is that the branch ships with a known gap wearing a ticket number.

**The batch approval.** Propose the second bucket as one batch with one yes, at the end of Step 8,
once the loop has stopped. The Step 4 cut needs no separate approval, because the user's agreement
to the reduced scope there already covers it. This bucket needs its own, because these findings
did not exist when that agreement was made, so it cannot cover them. **Under `--no-assess` there is no
Step 4 agreement to reason from and no batch to approve**, since the bucket above is empty. Never
read the sentence about the Step 4 cut as a standing approval on that path. No approval of any kind
was taken before Step 6, so nothing here inherits one. Present each candidate in the
same compact block Step 4 uses for its own proposal.

```
Type      <Story, Task, or Bug>
Summary   <one line>
Points    <n>
Parent    <key, or none>
```

Say nothing when the second bucket is empty. A report with nothing to decide trains the user to
skim exactly the messages that do carry a decision.

**The cap.** The batch approval above does not change when the second bucket holds more than three
items. One batch, one yes, and nothing gets filed without that yes, whatever the count. Findings
from Step 8 are machine-generated and carry no human scope call of their own, so a noisy review
round could otherwise turn one `work-on` run into a stack of tickets nobody asked for. A user who
reads every candidate and says yes has just supplied that human scope call directly, so the cap
does not sit between that yes and the create. A cap that overrode an explicit yes would not be a
safety rail. It would only block work somebody already approved.

What the cap adds above three is a reporting step, not a block. Report the count, and say plainly
that a count this size is a signal about the change itself and not just a list of tickets. Then
propose the batch the same way as below the cap, one compact block per candidate, and let the same
single yes decide whether to file all of them.

Do not file past the cap without first reporting the count and the signal. Filing everything past
three with no word about either is the exact noisy-review-round outcome the cap exists to surface.
Do not truncate the list without saying so either. A silently truncated list reads as "that was all
of them" when it was not, and a yes given on a truncated list is a yes to a batch the user never
actually saw.

**Filing.** Reuse Step 4's "### Filing the follow-up" subsection by name, one call per approved
item, rather than writing a second filing path here. Two copies of the same filing rule drift
apart over time, and a follow-up filed from a Step 8 leftover would then silently follow
different rules than one filed from the Step 4 cut, for no reason anyone decided on purpose.

It already carries the points gate, the delegated invocation, the Step 9 approval substitution,
and the main-thread-only rule. The single yes from the batch approval above is the recorded
agreement each of those calls passes in place of Step 9's gate.

Timing does not carry over the same way. This call fires at the end of Step 8 once the loop has
stopped, the timing already stated above, not after Step 4's agreement the way Step 4's own filing
runs.

The points gate's remedy does not carry over unchanged either. The threshold stays the same. An
item scored over 5 still does not get invoked. Step 4's remedy tells the user its proposed split
was too coarse and asks them to narrow a cut that is theirs to narrow, but there is no such split
at Step 8. The candidate here is a review finding, so say instead that the finding is too large to
file as one follow-up, and let the user decide what to do with it, rather than pointing them at a
narrowing that was never theirs to do.

One more thing changes beyond the mechanics above. This run's own ticket key, not a parent's, is
what gets supplied for the dedup exclusion and the description's context line. The
sibling-parenting rule from `open-ticket`'s "Delegated entry" applies the same way it always does.
A finding about adjacent code is a sibling of this ticket at best, and never its child.

One call per approved item can leave a partial batch, and this is the uncommon ending rather than
what a batch normally does. `open-ticket`'s Delegated entry runs its dedup sweep and gate on every
call, and a sibling follow-up already filed off the same originating ticket is judged on the same
two credibility tests as any other match. Two candidates out of one review round are usually about
different code, so the earlier call's freshly created sibling does not describe the same change and
does not stop the later call. When it does describe the same change, the later call aborts with
`DUPLICATE_FOUND` and the batch ends partway through, and what that abort has found is two
candidates that were the same work seen twice. Report a partial batch as what was created and what
was not, each with its key when it has one. Do not suppress the sweep and do not special-case it
here, since the sweep finding a real sibling is correct behavior. The reporting is what keeps a
partial result visible instead of silent.

A create that fails here gets the same treatment Step 4's subsection already gives a failed
create. Say in "Final report" that the follow-up could not be filed and why. No later step in this
run consumes the new key the way Step 5's "Out of scope" section consumes the key the Step 4 cut
creates, so a failed create here blocks nothing downstream from running.

### When `review-and-fix` aborts with `REVIEW_UNAVAILABLE_NO_FANOUT`

**This subsection is about a Step 8 that broke, never a Step 8 the user skipped.** `--fast` produces
the same physical state, code that no reviewer looked at, and must not be routed through anything
below. **An unavailable reviewer is a failure. A skipped reviewer is an instruction.** Only the
failure stops the run, because only the failure means the run got less than the user asked for. On
`--fast` the run has exactly what was asked for, so it continues to Step 9, opens the draft, and
discloses the skip in "Final report". Nothing here applies to it, including the stop, the one
re-invocation, and the sentinel.

That sentinel means the context the skill was invoked in could not run its review batch or
delegate to sub-agents, so not one reviewer could be launched. No review happened.

**The literal token is the wire contract.** `review-and-fix` emits `REVIEW_UNAVAILABLE_NO_FANOUT`
verbatim, and everything below keys on that exact string. A paraphrase of the reason without the
token is not an abort this step can recognize. So a `review-and-fix` run that comes back with
neither the token nor its Final Report is an abort too. Treat it as one.

Two moves, in order.

**Re-invoke it once, directly, from the main thread.** If Step 8 somehow ran inside an agent that
cannot fan out, such as one running inside a batch or a delegated sub-agent, this is the whole fix and it costs one invocation.

**If it aborts a second time, stop the run.** Do not proceed to Step 9 and do not open a PR. Step 9
already says why a draft is the correct end state, which is that the work is reviewed by Step 8 and
unreviewed by a human, and that is exactly what draft means. A second abort makes that sentence
false. The PR would then claim a review it never got. A draft cannot disclose the gap either,
because a draft already reads as reviewed by the pipeline and not by a person.

Emit "Final report" before you stop, the same as the `open-pr` failure path does. Step 5's Jira
writes already happened, so any `TODO(user):` line that shipped has to be reported whether or not a
review ran. A follow-up filed from the Step 4 scope cut, if the run filed one, gets reported the
same way, since the run never reached the point in Step 8 where a leftover could be proposed. Put
the sentinel where the `PR` URL would go, write `0` on the `Iterations` line, and
name the branch so the user can invoke `review-and-fix` from the main thread of a session that can fan out and
pick the pipeline back up at Step 9.

**`0` on the `Iterations` line belongs to this ending and to no other.** It reads as "the review was
supposed to run and could not", which is what the sentinel in the `PR` field beside it confirms. A
`--fast` run also performed zero passes but has a real PR URL, so writing `0` there would describe
this failure on a run that had none. `--fast` writes `skipped (--fast)` instead, and the two are
never interchangeable. Two zero-pass runs that ended differently must not report the same number.

## Step 9: Push and open a draft PR

Push the review-and-fix commits. Then invoke `open-pr` with `--draft`.

**Skipped entirely by `--assess`.** No PR opens on that path, because no branch, no commit and no diff
exists to open one against. The run ended at Step 5. See "Argument".

**The PR is not a question.** It always opens, and it always opens as a draft. Do not ask whether to
open it, do not ask whether draft is right, and do not offer ready-for-review as an alternative. A
draft is the correct end state for this pipeline: the work is reviewed by Step 8 and unreviewed by a
human, which is exactly what draft means.

**"Always opens" means always on a path that reaches this step.** `--assess` never reaches it, so the
rule is not violated by a run that opens no PR. That is the one reading of this sentence that the
flags require, and it is different in kind from the Step 8 exception below. The exception below is
about a run that got here and should not open a PR. `--assess` is about a run that is not here.

**Under `--fast` the draft means less and still opens.** Step 8 did not run, so the sentence above
does not hold and a draft here means only that no human has reviewed it. That is a weaker claim, not
a false one, and it is still the right end state. The PR is not a question on this path either. Do
not ask whether to open it, and do not offer ready-for-review, since the code has had less review
than usual rather than more.

**Per an explicit decision the PR body carries no note that no review ran.** So do not add one, and
do not let `open-pr` infer one. The disclosure lives on the `Mode` and `Iterations` lines of "Final
report", which makes those two lines the entire record that this branch was never reviewed. A reader
who sees only GitHub cannot tell a `--fast` PR from a fully reviewed one, and that is the accepted
consequence of the decision rather than an oversight to correct here.

**The one exception is a Step 8 that could not run at all.** That justification rests on Step 8
having reviewed the work, so a `REVIEW_UNAVAILABLE_NO_FANOUT` abort that survives its one
re-invocation leaves nothing for a draft to mean. The run stops in Step 8 on that path. Its abort
section has the detail. **"Could not run at all" means broke, not skipped.** `--fast` also produces a
Step 8 that did not run, and it is not this exception. The abort section's opening draws the line.

`open-pr` carries the title rules, the template detection, and the `writing-work-docs` routing.
It owns all of that. What it does not get to own here is its own gates.

### Overriding `open-pr`, by name

`open-pr` was written to be invoked by a human, so it asks a human several things. Four of those are
suspended for this run. Name all four, because it states each rule in more than one place and a run
that overrides one copy obeys the copy still standing:

**All four stay suspended on a flag run, and the report they lean on is what makes that safe.** This
is the densest set of suspended human gates in the file and it sits on a remote write, so it is worth
being explicit that a flag does not touch it. What holds it up is unchanged: the invocation is the
authorization, exactly as "Argument" says for every other ungated write on that path. What does
change is that "Final report" is now the only control left anywhere in the run, since the validation
phase that normally sits in front of all of this did not happen. That is why the running
`TODO(user):` list is kept from Step 0 in every mode, and why the roll-call below is not optional on
a flag run. Suspending four gates while dropping the one thing that stands in their place is the
failure this paragraph exists to prevent.

- **Its Step 5 "Preview and confirm" gate.** No `Ready to open this PR?`. The invocation is the
  authorization.
- **Its Constraints restatement** of that same gate, `Always preview before posting. User must
  confirm.` This one is short, absolute, and sitting in Constraints, which makes it the copy most
  likely to win a conflict. Overriding Step 5 and leaving this is the most probable way this
  override fails.
- **Its `gh pr create` step being "gated on the Step 5 preview".** The gate is gone, so the write
  is ungated. Read that phrase as describing a gate that no longer exists rather than as a
  precondition to go satisfy.
- **Its push confirmation**, `ok to push?`. Step 7 and this step already pushed without asking, so
  a confirmation here would be asking permission for a push that already happened. Normally
  `open-pr` finds nothing to push and skips it. Do not rely on that. A partially failed push or a
  commit landing between the two puts it back.

**`TODO(user):` lines ship in this draft body.** `open-pr` says a `TODO(user):` line never ships, in
four separate places, and resolves them at the preview that no longer runs. Overridden, narrowly: a
`--draft` PR opened by `work-on` keeps its `TODO(user):` lines in the body. Do not strip them and do
not ask about them. Stripping would delete a known gap, which contradicts this skill's rule that
unverified stays unverified. The compensating control is that every shipped line is named in "Final
report", so the gap is disclosed rather than hidden.

**That control is fed by the running list Step 5 normally starts, and a flag run starts it at Step 0
instead.** Step 5's drafting block is where the full run establishes the list, and both flags drop
that block, so a run reading only the surviving steps would ship these lines with nothing recording
them. "Argument" moves the list's start to Step 0 for exactly this reason. Under `--no-assess` and
`--fast` the entries come from Step 6, from a `--no-assess` Step 8's leftovers, and from this body.

One wording trap in `open-pr` to not lean on. Where it says such lines are "correct in a draft and
wrong in a live PR", "draft" there means a draft of the prose, not a GitHub draft PR. It does not
already permit this. It has to be overridden.

**Direction matters here, and confusing it reverts the whole override.** `open-pr` declares "three
overrides, and only three". That closed list is about `open-pr` overriding `writing-work-docs`. This
section is `work-on` overriding `open-pr`, which is a different relation between different skills.
The closed list does not forbid it. Read "only three" as a limit on that other relation, or the run
concludes the caller may not override anything and honors the preview gate after all.

Four additions from this run:

- Give it the ticket key and URL so `Goal` can link the ticket instead of paraphrasing it.
- Give it every follow-up this run filed, from the Step 4 scope cut and from Step 8's
  "### Follow-ups from what review-and-fix left", each as its key, its URL and its one-line
  summary. The body lists them under a `### Follow-ups` heading, so a reviewer sees what was left
  out of this PR on purpose. A create that failed has no key and stays out of the body. "Final
  report" already names it. With no follow-up filed, the body has no such section.
- Give it every decision the user made during this run, for a collapsed section at the very end of
  the body. Reviewers kept flagging choices the user had already settled, and this section is what
  tells them the choice was deliberate. The sources are the Step 3 answers, the Step 4 verdict and
  scope answers, the Step 6 design approval and any product question asked while building, and
  each `user-decision` line in the run log `review-and-fix` wrote at its Step 0, whose path this
  session already holds. A `chose=held-drop` line goes in too, since it is a finding the user chose
  not to fix. Loop-control answers such as `chose=last-pass` stay out, because they decide how long
  the review ran, not what the code does. A design approval is not one bullet. List the choices the
  approved design made that a reviewer could question, one bullet each. Write each bullet as what
  was decided and the reason the user gave or the evidence it rested on, with the file or area it
  touches. Leave out who answered and which step asked. Leave out customer ids, emails and query
  results, because the PR body is readable by everyone with repo access. Say "affects N users"
  instead of naming them. The section reads:

  ```markdown
  <details>
  <summary>Decisions already made (<n>)</summary>

  The PR author settled these while building this PR. Flag one only if you think the decision
  itself is wrong, and say why.

  - <what was decided>, because <reason>. (<file or area>)

  </details>
  ```

  With no decision made, the body has no such section. Under `--fast` the list is whatever Step 6
  asked. The read-back below checks this section like the others, and a decision missing from it
  is a missing field.

**Both sections go after the body `open-pr` would otherwise write, and this overrides two of its
rules by name.** Its template rule says the one-line summary is "the one addition to a template's
structure that is allowed", and its no-template rule says "Use this exact format". Both still hold
for everything above these two sections, and neither applies to the two sections themselves. Do not
fold either one into a template field instead. A field reworded to hold a follow-up list or a
decision log hides both from the reviewer they are for. Put `### Follow-ups` first and the
`<details>` block last.
- Give it the validated framing from Step 4. The ticket as originally filed may no longer
  describe what got built, and the PR should describe what got built. **On a flag run there is no
  validated framing, so give it the diff and the commit messages instead.** Those describe what got
  built and they are the only things on that path that do. Do not pass the ticket's own framing as
  though it had been validated, and do not synthesize a framing to fill the slot. The rule behind
  this bullet still holds and is what decides the substitute: the PR describes what got built.

After it returns the URL, fetch the created PR body back and read it. Confirm the template
sections came through, the ticket link resolves, and no section is sitting empty. GitHub renders
markdown natively so there is no conversion to distrust here, but a template field silently left
blank is still worth catching before a reviewer finds it.

**If `open-pr` fails, the push already happened.** Do not report the run as finished and do not retry
blindly. Say the branch is pushed and safe, name it, surface the exact error `open-pr` gave, and hand
the user the drafted title and body so they can open the PR themselves. Common causes are a protected
base branch, a template that could not be resolved, and a plain API error, and none of them are worth
guessing at. The work is committed and pushed either way. Only the PR is missing, so say exactly that
rather than letting a success-shaped summary imply otherwise.

**Still emit "Final report" on that path.** The Jira writes already happened, so the ticket is live
and may be carrying `TODO(user):` lines with no PR to report them against. It may also be carrying
a follow-up filed from either trigger, with no PR to report that against either. Emit the report
with `PR` as the error instead of a URL, and every other field filled in from what actually
happened, the `Ticket` parenthetical included.

