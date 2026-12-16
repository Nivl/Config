# Steps 3 and 4: loop control and the Final Report

SKILL.md's step list points here. The rules on this page hold on every agent. Where a call
differs, the page names the verb and your agent's `references/` page names the call.

## Step 3: Loop Control

Re-running all three passes every iteration is wasteful when the iteration only touched
comments, formatting, or tests, so the next iteration's active set depends on what the last one
actually committed. The rows below carry that in full. in-depth-review roles are rerun
individually via its `--roles` flag, and `gh-style-review` is one indivisible unit, rerun whole or
not at all. An iteration that skips every finding stops on row 2, which is the intended outcome
of that rule and not a malfunction.

After processing all of the iteration's findings, evaluate these conditions **in order.**
The first that matches wins:

| # | Condition                                                                  | Action                                                        |
| - | -------------------------------------------------------------------------- | ------------------------------------------------------------- |
| 0 | No fan-out. Three triggers, and any one fires this row. Step 0 found it could not run the `review-roles` batch or delegate to a sub-agent, every Step 1 launch that was attempted failed because that capability was unavailable so no reviewer started, or an active reviewer instance returned `coverage: "impossible"`, OR the `REVIEW_UNAVAILABLE_NO_FANOUT` line instead of parseable JSON | **Abort the run.** Not a stop, not `partial` coverage, and no Final Report claiming a review happened. Surface the `REVIEW_UNAVAILABLE_NO_FANOUT` line verbatim, reason included, and tell the caller to re-run from the main thread. No `batch_clean` is computed and no per-iteration summary is emitted for that iteration, because the abort message is the whole record |
| 1 | Findings list empty, every reviewer **launched this iteration** reported, **`reviewer_unavailable` is empty**, **and the unioned `roles_missing` is empty** | **Stop.** Clean. Proceed to Final Report |
| 1b | Findings list empty BUT a reviewer launched this iteration is missing and still has retry budget | **Not clean.** Relaunch it next iteration; go to Step 1 |
| 1c | Every reviewer launched this iteration either reported or is `unavailable`, **and EITHER `reviewer_unavailable` is non-empty OR the unioned `roles_missing` is non-empty**. The findings list may be empty or not | **Stop.** Coverage is `partial`, not clean. Use the incomplete-coverage outcome, and list any surviving findings under Remaining Issues |
| 2 | `any_commit == false` (findings existed but nothing was committed)         | **Stop.** Proceed to Final Report                            |
| 2b | Every surviving finding is `suggestion` severity, AND none is in category `bug`, `db`, `security`, or `error-handling` | **Stop.** Severity floor reached. Proceed to Final Report and list them under Remaining Issues |
| 4 | `any_logic_change == true`                                                 | **Full rerun**: set active set to ALL reviewers; go to Step 1 |
| 5 | Otherwise (committed, but no logic change)                                 | **Pruned rerun**: set active set to `productive_reviewers`, plus role 9 when `any_test_change`; go to Step 1 |

A role-level shortfall is deliberately NOT retried. It blocks the clean exit and surfaces in
Coverage as `partial`, which is why row 1 requires an empty unioned `roles_missing`.

**This skill sets no iteration cap of its own, and the number column is a label column, not an
index.** Rows 1, 1c, 2 and 2b are the only rows that stop. Rows 1b, 4 and 5 are the only rows that
go back to Step 1, and row 1b is bounded at one retry per reviewer kind per run. The user-directed
stop below ends a run without being a row, the `<REVIEW_LIMIT>` cap below ends one without being a
row, and an interrupt ends one without reaching Step 4 at all.

Row 0 is an abort rather than a stop, so the run ends there without a Final Report. Its Step 0
trigger aborts before any launch. Its other two triggers fire in Step 1, as soon as the last launch
has failed or an impossible result is aggregated, and in both cases before Step 2 applies a single
fix.

This table is not a termination proof. One iteration's fixes can introduce a defect the next
iteration finds, and that cycle can sustain itself. Row 2b bounds how long it can run on polish,
and nothing bounds it on substance. A run that is going nowhere on substance is stopped by the
user, which is why every iteration that reaches Step 3 emits a per-iteration summary.
`iteration` is a label for the announce line, that summary, and the Final Report header. The
`<REVIEW_LIMIT>` check below is the one rule that reads it. Do not add a cap row, a cap this skill
chose for itself at any size, a periodic check-in, or an oscillation detector, and do not renumber
the rows that remain.

**The `<REVIEW_LIMIT>` cap is a terminal state and it is not a row.** When `<REVIEW_LIMIT>` is 1 or
more and the table above picked a row that goes back to Step 1, and the iteration just finished is
the `<REVIEW_LIMIT>`th, stop instead. Reach Step 4 and write the Final Report. The check runs after
the table, never instead of it, so a run that was going to stop on row 1, 1c, 2 or 2b still stops
there and reports that ending rather than this one. A cap of 1 therefore ends the run after one
iteration whatever the table said, which is the cap doing exactly what the number asks.

That value comes from the invocation, and this skill never picks it. The ban in the paragraph above
is on a cap nobody asked for, because a run cut short by its own arithmetic reports less coverage
than it had reason to and nothing tells the user why. A cap the user typed is the user spending less
on purpose, which is theirs to decide and gets disclosed on the Outcome line. Those are opposite
situations and the second one does not reopen the first.

**A run the cap stopped is never clean.** It stopped while the loop still had somewhere to go, and
what it would have found in the iteration it did not run is unknown rather than absent. A run that
carried a cap and stopped on row 1 before reaching it is a different run, and it reports row 1.
[FINAL-REPORT.md](FINAL-REPORT.md) carries the Outcome line, which is its own line and not the
user-directed stop's. The two endings are both the user choosing to spend less, and they are not
interchangeable. One was decided before the run started, and the other after seeing where it went.

Remaining Issues stays gated on its own content, which is a surviving finding that did not become a
commit. A capped run whose last iteration committed every finding it kept has nothing for that
section and omits it, the same as any other run would. The cap is reported on the Outcome line and
not by an empty section, because a section listing nothing says the run found nothing left, and what
this ending actually knows is that it stopped before looking again.

**The user-directed stop is a terminal state and it is not a row.** The user is shown where the run
is going and says to stop, in band, and that run does reach Step 4, which is the operative
distinction from an interrupt. [FINAL-REPORT.md](FINAL-REPORT.md) carries its Outcome line. Use
that rather than bending row 1c or row 2 to fit, and rather than naming a stop of your own. The
nine logged runs behind this rule are in the run-log notes.

**Ask, do not decide.** Two triggers, and either one fires the ask. When `self_inflicted_count`
has been the majority of the kept findings for three consecutive iterations, or when
`any_logic_change` has been false for two consecutive iterations, put that in front of the user
before launching the next one, and let them choose. Neither trigger waits for the other, and the
first does not wait for `any_logic_change` and `any_test_change` to go false.

The second trigger is the prose lane's exit. Two iterations that committed prose and tests and no
logic mean roles 1, 5, 9 and 11 are reading what this run wrote, and the rootcause lines of the
run that motivated the trigger say what that reading produces: a rewrite of a rewrite. That run
went nine iterations with no logic commit after iteration 1, at about $55 of roles each plus the
orchestrator, with five loci rewritten four to six times, and the first trigger did not fire
until iteration 9 because the majority dipped below half in iterations 5 and 6 while the absolute
self-inflicted count kept rising, 6, 6, 8, 9, 9, 8. The second trigger would have asked after
iteration 3. Read `any_logic_change` from the iterations' own `any_logic_change=` lines, so the
count survives a compaction.

The ask carries four things, so the decision is made on yield rather than on a percentage alone:
the per-iteration self-inflicted counts, the spend so far, the last three iterations' `severity`
lines verbatim, and the number of `origin=branch` commits with `class=logic` since the previous ask
(or since iteration 1 on the first ask), with their titles. That last number is what the run is
still finding in the branch as opposed to in its own output. Measured on a twelve-iteration run
that asked after iterations 4, 7, 9 and 12, the windows between asks held 2, 2 and 4 such commits
at $73, $54 and $148 of spend, most of them role 11 naming call sites the fix's intent implied. The
yield was real and its price varied threefold, and both numbers are the user's to weigh.

Log a continue or stop answer as `user-decision iter=<N> locus=run chose=<continue|stop>`, right
after the answer. The `require-review-ask` hook denies the next `review-roles` launch until a
`locus=run` or `locus=loop` decision, or an `ask-suppressed` line, follows the trigger.

The ask also lists the commits no reviewer has read yet, every class, with their sha and title. When
that list is not empty, the ask offers three choices, with the first as the recommendation: one
last pass with the next iteration's pruned set and then stop whatever it finds, continue, or stop
now. Log the choice as `user-decision iter=<N> locus=loop chose=last-pass`. The last pass is
iteration N+1 and runs Step 1 as usual, the scorer included, then skips Step 2, so it fixes
nothing. It still writes every line an iteration writes, `stamps:` with `t_fix` equal to `t2`, the
`scored` and `severity` lines and the summary block, because the run-log gate checks each one at the
marker delete. Each finding it keeps gets
`not-fixed iter=<N+1> finding=<id> reason=last-pass` and goes to Remaining Issues, and then the run
ends as the user-directed stop. Why: GRO-19299's first run stopped after iteration 2 on the
recommendation that everything so far was minor, which was true of what had been reviewed. Its
iteration 2 commits were prose and tests that no role read, and the `pr-review` after the run found
two defects in exactly those lines.

It used to. The first version of this rule required the majority AND both booleans false, and one
measured run then went fourteen iterations at about $57 each with self-inflicted findings at 70 to
95 percent from iteration 2 onward, and the ask never fired. Every iteration committed one small
change the classifier correctly called `logic`, a moved statement, a helper extraction, a
`deleted_at` clause, a counter tag's position, so `any_logic_change` was true every time and the
gate stayed shut while the orchestrator wrote "self-inflicted findings were the majority from
iteration 3 onward" into its own Final Report. The passage below already says `self_inflicted_count`
is the direct signal and the booleans only corroborate it. Requiring the corroboration inverted that,
and it cost roughly $500 of the run.

**Under `<FULL>`, neither trigger asks.** The user said up front that the run ends on a stop row,
the cap, or an interrupt, and that answer covers every ask this section would make. When a trigger
fires, append `ask-suppressed iter=<N> trigger=<majority|no-logic> self_inflicted=<counts> spend=<so far> branch_logic_commits=<n>`
and launch the next iteration without asking the user. The four facts the ask would carry still
go in the per-iteration summary, so the signal is on record for the Final Report, and the counter
restarts as it does after a "continue". This covers these two asks and nothing else. Step 0's
dirty-tree question, a missing Jira reader, an untestable finding and the second reopen of a locus
still go to the user, because each asks what to do with this iteration's work and none asks
whether to stop. `<FULL>` also rules out the sentence "A recommendation to stop" below describes,
while the loop runs.

If the user says continue, the signal keeps showing, and the ask fires again after three more
consecutive majority iterations, or two more with no logic commit. That is gated on the signal and not on a schedule, so it is not the
periodic check-in the paragraph above forbids.

Presenting a signal is not one of the four forbidden things. It counts no iterations, fires on no
schedule, and stops nothing by itself, and the paragraph above already makes the user the exit for
this case. What is forbidden is ending the run on that signal yourself. A plausible stop nobody
authorized is harder to argue with than a bad one.

The finding count is not the signal, because it falls monotonically the whole time this lane runs,
so a run can look like it is converging while it eats its own output. The lane's only exits are
row 1 once roles 1, 5 and 11 accept what the run wrote, row 2 once an iteration commits nothing,
and the user, by the no-logic ask above, by direction or by interrupt.

**Row 2b is a severity floor, and it is none of the four things banned above.** It reads only the
severity and category of the findings in hand. It does not count iterations, does not compare an
iteration to an earlier one, does not fire on a schedule, and does not detect a cycle. An unwritten
stop varies per run, has no Outcome line, and cannot be audited. A written one can be argued with.
Measured basis: the run-log notes.

**A recommendation to stop is held to the same standard.** Row 2b covers the findings in hand. It
does not cover a sentence to the user saying nothing substantive is left. **Before writing one,
every commit in the range the next iteration would review needs a class derived in sub-step 7, and
none of them may be `logic`.** If a class is missing, derive it from the commit's diff first. If any
is `logic`, that sentence is not available, and the honest report is that unreviewed logic remains
and here is what it touches. A per-class count for the iteration satisfies this, such as
`commits=9 logic=5 test=3 prose=1`, since the gate asks only whether any commit in the range is
`logic`. A range of prose and test commits passes this gate, and the recommendation still names
those commits as unreviewed and offers the last pass the no-logic ask above describes. The run
this gate would have caught is in
`~/.melvin/config/docs/research/review-and-fix-run-log/NOTES.md`.

The floor is deliberately narrow. `suggestion` severity only, and it never fires while a `bug`,
`db`, `security`, or `error-handling` finding survives at any severity, because those are
the categories where a miss ships rather than costing a pass. A run that reaches row 2b is not a
clean result. See [FINAL-REPORT.md](FINAL-REPORT.md) for how it reports.

Computing the next active set, for every row that goes back to Step 1 (1b, 4, and 5):
- **Row 1b (retry):** the active set is the short kind ONLY. `<ACTIVE_ROLES>` = the roles this
  iteration ran if the `in-depth-review` kind fell short, otherwise empty. `<ACTIVE_GH_STYLE>` =
  true iff the `gh-style-review` kind fell short. The short kind relaunches at full multiplicity,
  and why the reviewers that did report are not relaunched is in [RATIONALE.md](RATIONALE.md).
- **Row 4 (full):** `<ACTIVE_ROLES>` = roles `1..9` and `11`, the iteration-1 set less role 10.
  `<INSTANCE_2_ROLES>` = `{}` by default, or the orchestrator's choice per the discretion rule below.
  `<ACTIVE_GH_STYLE>` = **false**. A full rerun is a full run of instance 1. It is not a return to
  the iteration-1 roster, and gh-style is not part of it.
- **Row 5 (pruned):** `<ACTIVE_ROLES>` = the in-depth role numbers in `productive_reviewers`,
  unioned with `{9}` when `any_test_change` is true. `<INSTANCE_2_ROLES>` = the orchestrator's
  choice per the discretion rule below, default `{}`. `<ACTIVE_GH_STYLE>` = **false**.

  **The floor: when `<ACTIVE_ROLES>` would otherwise be empty, set it to `{2}` and run instance 1
  alone.** An empty active set finds nothing, and an empty findings list with `reviewer_unavailable`
  and `roles_missing` both empty is row 1, so the run would stop and report `complete` coverage with
  no reviewer having read the final tree. The bug scan is the cheapest lens that reads the whole diff
  for behaviour, which is what a final-tree check is for. gh-style used to be the floor. It is not
  any more, because it runs in iteration 1 only and a row-5 iteration is never iteration 1.
  **Compute the role-9 union HERE**, so the retry union below can still add a short kind back and the
  `reviewer_unavailable` subtraction below can still remove role 9 along with the rest of an
  unavailable `in-depth-review` kind.

- **Role 10 never runs after iteration 1, except as a row 1b retry of iteration 1.** Remove it from
  every other set this step builds, row 4's full set included.

- **Instance 2's discretion rule, from iteration 2 on.** `instance_models` is omitted from
  iteration 2 on, so an `--ab-model` run's later instance 2 uses the pinned model. `<INSTANCE_2_ROLES>` defaults to `{}`,
  so no second instance runs. The orchestrator may replace that with any set, and the only
  constraint is that the set and a one-line reason go in the run log before the launch, as
  `instance2 iter=<N> roles=[...] because <reason>`. A reason names something observed this
  iteration, such as "role 2 raised the only sole-instance logic fix and the new commit rewrites
  that SQL, second read on 2 and 9" for adding roles. Keeping the default needs no reason beyond
  `default`, and the line is still written, so a reader can tell a considered `{}` from a forgotten
  one. "Default" is not a reason for a non-empty set. On nine logged iterations after an
  iteration 1, a `{11, 9, 2}` kept by default added nothing instance 1 had not raised, which is why
  the default moved. The
  discretion is real and the record is mandatory. An unrecorded choice is the same defect as an
  unrecorded stop, and the ask rule above exists because of how that went.

**First union in any kind still owed a retry, whichever row fired.** Before launching, add back every
kind that fell short this iteration and still has retry budget, even when the row that fired computed
a set without it. The retry is keyed on a kind having fallen short with budget left, never on whether
the row's set already mentions it. A kind still owed a retry is added back at full multiplicity,
which supersedes a lone role 9. The union gives a shortfall the same one-retry treatment on every
path back to Step 1, which is what makes the retry rule's "at most once per run" a real guarantee
rather than "only when row 1b happened to fire". The worked case that motivates this union, and the
coverage hole without it, is in [PRUNING.md](PRUNING.md).

**Then subtract `reviewer_unavailable`, whichever row fired.** This runs after the union, so a kind
that just used its last retry cannot be added back. Before launching, drop every kind in
`reviewer_unavailable` from the set the row computed. If the `gh-style-review` kind is unavailable,
`<ACTIVE_GH_STYLE>` = false no matter which row set it. If the `in-depth-review` kind is
unavailable, `<ACTIVE_ROLES>` is empty and no in-depth instance launches. This subtraction is the
only enforcement point for the table's "never relaunch it this run", so it runs on every path back
to Step 1, not just rows 4 and 5. If the subtraction empties the set entirely, launch nothing,
append `roles iter=<N> none`, and evaluate Step 3 as usual. Row 1c is then the row that fires, and
the run stops with partial coverage. That line is what tells the run-log gate the iteration has no
usage lines to find.

Track state explicitly. See [STATE.md](STATE.md) for every variable's exact definition,
including the per-run vs. per-iteration distinction that the retry and dedup rules above depend
on.

**A single clean iteration ends the loop**, and do not require two consecutive clean ones. The
independent reviewers already triangulate strongly.

**Why pruning is safe without a final full sweep.** Row 5 fires only after an iteration whose
fixes left program logic identical to what the logic reviewers last cleared, and sub-step 7's
classifier forces row 4 the instant a fix touches logic. So by the time the loop stops on row 1,
row 1c or row 2, every logic reviewer that was still available has validated the final logic. An
interrupted run carries no such guarantee, because an interrupt can land right after a logic-change
commit. A kind in `reviewer_unavailable` validated nothing, so a run that stops with one reports
`partial` coverage instead. Full argument: [PRUNING.md](PRUNING.md).

**Why a `test` commit is safe to prune on.** Nothing in production imports a test file or a
test-runner config, so production behavior is byte-identical to what the logic reviewers cleared.
What a `test` commit CAN introduce is a bad test, which is role 9's lens, and that is why row 5
unions role 9 in rather than trusting the productive set alone. See [PRUNING.md](PRUNING.md).

**What a pruned `test` iteration gives up.** Roles 1 and 5 are not unioned in, so a pruned
rerun judges new test code through role 9 alone. IMPLEMENTER.md's staged-diff scan is the partial
backstop for the mechanical subset and is not a substitute. The next `logic` commit forces row 4
and they see the accumulated test code then. Cost trade: [PRUNING.md](PRUNING.md).

**The pruned `prose` lane is absorbing.** A `prose` commit usually hands roles 1, 5 and 11 their
own output. Row 4 needs a `logic` commit and a prose-only iteration has none, so no rerun row can
end this lane. Its exits are the ones the signal above names, and the no-logic ask is the one
written for it. Full analysis:
[PRUNING.md](PRUNING.md).

**There is a second absorbing lane, and it runs at full cost.** An iteration that commits one small
`logic` change to the run's own earlier fix, a moved statement, an extracted helper, a reordered
guard arm, fires row 4 and reruns every role, and the roles then review that change and find the
next small thing. The classifier is right to call those `logic`. The lane is wrong to keep running.
One measured run did this for twelve iterations at about $57 each with self-inflicted findings at 70
to 95 percent throughout, and it never reached the prose lane because it never had a prose-only
iteration. `self_inflicted_count` is the signal for both lanes, which is why the ask above reads it
alone.

**Never call a commit or an iteration `prose`, `test`, or `logic` unless that word is the
classifier's verdict for it.** Those three are classes derived from a diff in sub-step 7. A
finding can be about prose while its fix is `logic`, so the lane a finding came from never names
the class of the commit that fixed it. When no class was derived, say that rather than supplying
one from the finding's subject matter.

**A non-empty `unaddressed_pool` does not block a stop row.** The fix loop is driven by the
findings list, and no row's condition reads that pool.

### Worked examples

See [EXAMPLES.md](EXAMPLES.md) for a normal full -> pruned -> clean run, and a run where a
reviewer flakes (tracing the retry union, row 1b, and row 1c).

### Per-iteration summary

Every iteration that reaches Step 3 ends by emitting one summary block to chat, closed by
that iteration's commit table, emitted last in Step 3 after the table has picked a row and the
next active set is computed. See [SUMMARY.md](SUMMARY.md) for exactly what to cover, in what
order, and the commit table format.

Append that same block to `run_log_path` as you emit it, byte for byte. Two destinations, one
text. Do not write a different version for the file, and do not hold blocks back to batch them,
because an interrupt between two iterations has to leave the earlier one on disk.

## Step 4: Final Report

Summarize the entire session in a report to the user. See [FINAL-REPORT.md](FINAL-REPORT.md)
for the exact template, how to select the Outcome line, and the per-section rules for Changes
Made, Remaining Issues, and Tickets examined.

Before the Spend block, take the usage lines one last time and append the ones that could not land
earlier, the final iteration's gh-style and scorer, skipping any `id=` already in the log. Your
references page says how. Append the report to `run_log_path`, then delete the marker Step 0 wrote,
with the delete command your references page gives.

**The delete is checked.** The `require-run-log-complete` hook denies it until the log holds, for
every iteration, the `stamps:` line, the `severity` line, a scoring record when the iteration kept
or dropped a finding, the `usage kind=review-roles` lines and the `### Iteration <N> summary`
block, plus the Final Report under `## Review and Fix Report` with its Coverage, Spend, Severity
and Outcome sections. Its deny lists what is missing. Write each gap from what the run did and
delete again. Findings that were never scored cannot get a scoring record after the fact, and the
Final Report says so instead.

Then tell the user where the log is. That path is the last line of the run, so it is there whether
they want to read the run back or hand several logs to another agent. A run that aborted on row 0
gets no report, because nothing was reviewed and the log holds only its header. It still deletes
the marker, and the hook lets that delete through.

