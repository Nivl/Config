# Step 2: fix the findings and commit them

SKILL.md's step list points here. The rules on this page hold on every agent. Where a call
differs, the page names the verb and your agent's `references/` page names the call.

## Step 2: Fix

At the start of the iteration's fix phase, reset these seven per-iteration accumulators. Sub-step 7
fills the first five. `attribution` is carried from the merge rather than zeroed here, and
`self_inflicted_count` comes from sub-step 1. [STATE.md](STATE.md) carries each one's exact
definition and its readers, except `attribution`, which
[AGGREGATING.md](AGGREGATING.md)'s attribution ledger defines:
- `any_commit` = false. Set true the moment any fix is committed.
- `any_logic_change` = false. Set true if any committed fix classifies `logic`.
- `any_test_change` = false. Set true if any committed fix classifies `test`. This is what adds
  role 9 back to a pruned rerun.
- `productive_reviewers` = empty. The reviewers whose findings were fixed AND committed this
  iteration. This is the base of the pruned set a non-logic iteration reruns.
- `iteration_commits` = empty. One `(short sha, finding title)` pair per committed fix, in commit
  order. Step 3's commit table is this list.
- `attribution` = the ledger [AGGREGATING.md](AGGREGATING.md) built at merge time, one entry per
  active instance. Sub-step 7 completes it by marking which of an instance's `unique_kept` findings
  a commit fixed. Step 3's attribution table is this ledger.
- `self_inflicted_count` = 0. How many of this iteration's findings target a line an earlier commit
  of this same run wrote (sub-step 1).

**Stamp `t_fix` before the first finding**, with `date -u +%FT%TZ`, appending it on its own line as
you take it. This is the fix phase's real start and it is what waiting and fixing time are measured
against. `t_fix` minus `t0` is waiting. `t2` minus `t_fix` is fixing.

Do not measure either duration against `t1`. `t1` is the last arrival, and a straggler can report
after fixing began, so `t1` is a coverage record and not a duration boundary.

**No reviewer may still be RUNNING when `t_fix` is stamped.** This is about the agent, not its
notification, and the two come apart. A reviewer that has reported is finished, so a notification
still in transit from it is harmless and is exactly the straggler case above. A reviewer that has
not reported and is still working will read the tree while the fix phase edits it, and that is the
hazard. Before stamping `t_fix`, every launched reviewer must be reported or resolved. Resolve one
by messaging it, asking it to finalize with only what it genuinely received, or by stopping it when
a later full rerun supersedes it. Your references page names both calls. Never begin fixing with one left spinning. The run where this was
skipped is in the run-log notes, under "A fix applied while a
reviewer was still reading". Coverage
was `complete` on every other axis, so a caveat in the Final Report was the only trace.

Recording an instance in `reviewers_missing` at [AGGREGATING.md](AGGREGATING.md)'s give-up bound is
the coverage half and it does not satisfy this (why: [RATIONALE.md](RATIONALE.md)). Both halves are owed, so record the shortfall and
resolve the agent.

To see whether a spawned reviewer is alive, use the liveness check your references page names.
Nudge before stopping. Stopping discards whatever roles had already finished inside it.

Process each finding from the ordered work list (Step 1) one at a time. Skip any
`ticket`-category finding already recorded in `resolved_ticket_findings` (deferred or
dismissed in a prior iteration), and any finding of any category recorded in
`skipped_findings` (examined, but no test was possible, see sub-step 3). Do not re-prompt for
either. Both are carried to the Final Report.

### For each finding, sub-steps 1 and 2. Then sub-step 3 writes the groups, and sub-step 5 reads them back.

This orchestrator does sub-steps 1 and 2, every question to the user, and the grouping, then
writes each group per [IMPLEMENTER.md](IMPLEMENTER.md) in sub-step 3. Sub-step 3 says why the
writing is not handed to a sub-agent.

**Commits are grouped by class, not one per finding.** Run sub-steps 1 and 2 for every finding
first. Then sort the findings whose approach is settled into groups: every `prose` fix in one
group, every `test` fix in one group, and `logic` fixes one group per locus, meaning the same
function or the same block, the same sense of locus the reopen rule uses. A finding the reopen
rule sent to the user is in no group until the user has answered, and then in the group its
answer implies. The expected class is the one sub-step 2's approach implies, and
sub-step 7 still classifies the landed commit from its diff, and the diff wins. When the two
disagree, a `prose` or `test` group that landed as `logic` because one member's fix touched code,
record the commit as what it is, add `class_expected=<prose|test>` to its commit line, and for the
rest of the iteration put that member's kind of fix in its own group. Do not stage a group whose
edits you can already see span classes. Split it before the commit, because a mixed commit is the
failure this rule exists to prevent and it fires row 4 for the whole group. Each group is one pass
through sub-step 3 and one commit. The reason is measured twice over. One commit per finding made 22
commits in one iteration where bundling made 4 or 5, and each commit carries a test run, the
seven checks, a negative control, the hook, and four log lines, so that iteration's fix phase
cost $121 and an hour against about $26 before. Bundling across classes, the other way round, put
one logic hunk in with six prose fixes, made the whole commit `logic`, fired row 4 every time
and never let row 5 prune. Grouping by class keeps `class` pure per commit and lands 3 to 5
commits an iteration.

1. **Read the relevant file(s)** to understand the context.

   Then decide whether this finding is one the run created. Run
   `git blame -L <line_range> -- <file>` and check every sha it returns against `run_commits`. A
   hit means an earlier commit of this same run wrote the line now being reported, so increment
   `self_inflicted_count`, note it on the finding, and append
   `self-inflicted iter=<N> finding=<id> blamed=<sha>` to the run log, one line per blamed run
   commit. Do this BEFORE the fix,
   because afterwards blame shows the fix instead. Skip it when `run_commits` is empty, which is
   every finding in iteration 1.

   **A self-inflicted finding gets a root cause before sub-step 2 chooses anything.** Read the
   blamed commit's diff and the `cases`, `invariant` and `reopened` lines its iteration wrote for
   that locus. Then append `rootcause iter=<N> finding=<id> blamed=<sha> because="<why the
   previous fix was wrong>"`. "It released on the normal return and not on the throw at the
   hydration await" is a root cause. "It should release in finally" is a plan, and it goes in
   sub-step 2's approach instead. When the blamed commit wrote no `invariant=` line and the code
   pairs state, the root cause is that the property was never stated, and the fix starts by
   stating it in this iteration's case list. The point is that the second fix on a locus starts
   from the property and the reason the first one missed it. On the run that motivates this, one
   claim/release region written in iteration 1 was fixed in iterations 2, 3 and 4, each fix closing
   the exit the finding named, and none of the four said what the region had to guarantee. Nothing
   downstream reads the `rootcause` line. It exists for the writer, the way the case list does, and
   for a reader of the log tracing how a chain of fixes reasoned.

   **This changes nothing about how the finding is handled.** Fix it exactly as you would any
   other, and never dismiss or deprioritise a finding for carrying the mark. No stop rule reads
   this count. It exists so the run log can say how much of a long run was spent on its own output.

2. **Assess confidence:**
   - If the fix is clear and unambiguous -> implement it directly.
   - If the fix is ambiguous or has multiple valid approaches -> ask the user with
     the options and wait for a decision before proceeding.
   - If the finding is about which of several cases wins at one spot (arm order, precedence,
     which reason a member gets), ask for the whole order at once. List every case that spot can
     reach, with the current order and the cases no decision has placed yet, and ask for a full
     ranking. Record it as `user-decision iter=<N> locus=<file:range> chose=order:<a>,<b>,<c>,...`.
     A later finding that only re-argues a pair that ranking already places is not fixed. Log
     `not-fixed iter=<N> finding=<id> reason=user-decision (order)` and add it to
     `skipped_findings`. It stays a kept finding in the severity line, not a score drop, so it
     blocks row 1 and an iteration whose kept findings are all of this kind ends on row 2. Tied
     cases are written `a=b` in the ranking. A case the ranking missed is the one new question. GRO-19108 asked about one pair per iteration in iterations 3 to 5,
     four answers for one spot, and 7 of its 15 self-inflicted findings came from those fixes.
   - If the finding's `category` is `ticket` -> ALWAYS ask the user, regardless of how
     clear the fix looks. Ticket gaps are intent decisions, not mechanical fixes. Present the
     ticket ID with the requirement it states, then the gap, meaning what the diff does against
     what the ticket asks. Offer three choices:
       (a) implement the missing intent (then proceed to implement + commit as usual),
       (b) defer, meaning surface only and make no change this run,
       (c) dismiss, meaning the gap is a false positive or out of scope.
     Only implement and commit when the user picks (a). Never auto-commit a ticket finding.
     When the user picks (b) or (c), record the finding in `resolved_ticket_findings` (keyed
     by `ticket_id` + title) so later iterations do not re-prompt for it.

   **When a finding names both a claim and the code the claim describes, either one can be the
   thing that is wrong.** Correcting the claim is a `prose` fix. Making the site match the claim is
   a `logic` fix, and it is frequently the right one. Decide which before you edit, because the
   two land in different commit classes in sub-step 7.

   **Once an approach is chosen, it is settled for this finding.** Relitigating it after code
   exists leaves the tree in a third state that is neither approach, which `git add -A` then
   commits.

   New information reopens the choice and rereading the same information does not. New information
   is a test that fails, a type error, a call site that makes the chosen approach impossible, or an
   answer from the user. Your own second thoughts on the same facts are not. If the doubt is real,
   finish the approach you chose, run its checks, and let the result decide. The next iteration
   reviews it anyway, so a genuinely worse approach gets caught by the loop rather than here.

   When you do reopen a choice, say which new fact reopened it, in one line, before writing code.
   If you cannot name the fact, that is the answer.

   **The same rule holds across iterations, and it is logged.** When blame in sub-step 1 marked
   this finding self-inflicted and the fix you are about to write changes the behaviour that
   blamed commit introduced at the same locus, rather than a defect in how it was written, that is
   a reopen. Append `reopened iter=<N> finding=<id> locus=<file:range> prior=<sha> fact=<the new
   fact>` before editing, which means before sub-step 3 starts the group. The hook can
   only read what the log already holds, and GRO-19251 logged its second reopen after the commit
   it should have stopped. A behaviour change is one the blamed commit's own test would have to
   change to pass. Fixing an unreleased lock, a wrong log level, or a stale comment in that commit
   is not a reopen. Replacing its retry with a release, or its release with a report, is.

   **The second reopen of the same locus goes to the user, not to the tree.** Grep the run log for
   `reopened` lines with the same `locus`, and read the earlier ones in the same file too. Code an
   earlier reopen moved into a new function is still its locus, so write the earlier line's
   `locus` on yours. In GRO-19251 `updateSubs` became `reassignB2bSubscriptions` between two
   reopens, and an exact match missed it. If one exists, do not edit. Put both decisions, the
   fact each claimed, and the finding in front of the user as a question, and record their
   answer as `user-decision iter=<N> locus=<file:range> chose=<...>`. Measured on one ten-iteration
   run, the fix phase changed its mind about one delivery's retry semantics three times, in
   iterations 5, 7 and 10, each as a logic commit that drew 13 findings against the previous
   decision, and that was about $240 of a $385 run. Two decisions on one locus is a design
   question, and a design question is the user's. The `require-case-list` hook enforces it: a code
   commit is denied while this iteration's `reopened` line names a locus an earlier one did and no
   `user-decision iter=<N> locus=<that locus>` line exists. A general "keep reviewing" answer does
   not carry the locus and does not count, which is the gap one run's third reopen went through.

   **A fix outside the branch's files is a follow-up by default.** Before editing a file, check it
   is one the branch changed before this run started:
   `git diff --name-only <RANGE_BASE>...<the HEAD sha in the log header> -- <file>`. Empty output
   means it is outside. Under `--range` that means outside the range, so a file only older commits
   on the branch changed is outside too. Two cases may still edit it: a call site or test the branch's own change
   makes wrong, per IMPLEMENTER.md's call-site bullet, and a file this run already had to edit under
   that same exception. For anything else, do not edit. List the finding under Remaining Issues as
   a follow-up and append `outside-branch iter=<N> finding=<id> file=<path> action=followup`. When
   the finding is critical or major, ask instead, with "Leave it as a follow-up (Recommended)" as
   the first option, and log `action=asked` plus the `user-decision` line. Measured on GRO-18007:
   the branch changed two controllers, a pre-commit hit in iteration 2 led into the shared `libraries/promises` helper,
   iterations 3 to 8 each redesigned that helper's error message on a role 8 or role 11 finding, and
   iteration 8 restored it to master. Six of nine iterations went to a file the ticket never touched.

   **A self-inflicted prose finding has its own version of this rule, in IMPLEMENTER.md section
   2.** The fix is a deletion or a pointer, the second finding on the same sentence is a deletion,
   and each is logged as a `prose-locus` line. The reopen rule above is for behaviour and does not
   cover a sentence, and the run that motivated the prose rule rewrote five sentences four to six
   times each without a single `reopened` line, because none of the rewrites changed behaviour.

   **Settle that rule here.** `nth=` is 1 or 2 and nothing higher. A
   finding on a sentence that already had two is `nth=2` again. The approach for an `nth=2`
   finding is `delete the sentence`, and for `nth=1` it is a deletion or a pointer to a symbol the
   file's code names. Never settle a rewrite, a narrowing or an added line for either one, and
   never offer one as an option when you ask the user about that locus. GRO-19198 packet-settled
   an `@throws` line at `nth=2`, a pointer at a made-up `nth=3`, and a narrowing at `nth=2`, and
   each was written as settled. Those three commits drew 3 of that run's 11
   self-inflicted findings.

3. **Write each group per [IMPLEMENTER.md](IMPLEMENTER.md), here.** Record
   `git rev-parse --short HEAD` as `<PRE_BATCH>`, then work the groups in order, one commit each.
   IMPLEMENTER.md holds the red test, the edit, the seven staged-diff checks and the commit, and it
   appends the `cases`, `quantifier-scan`, `negative-control`, `prose-locus` and `commit iter=`
   lines as each step happens. When it stops a group on a fact, act on the fact before that group's
   edit lands. Untestable goes to the user as a question, fix without a test or skip, and a
   skip lands in `skipped_findings` keyed by `file` plus `title`. A fact that defeats the approach
   chosen in sub-step 2 reopens it, once. Say the fact in one line and choose again. A file outside
   the branch follows the outside-branch rule in sub-step 2. A hook deny whose hits are all
   carve-outs is committed with that hook's prefix per IMPLEMENTER.md's top. The carve-outs are the
   four in AGENTS.md "Claims in authored prose" for the prose hook, and a doc that records history
   or a test whose point is that nothing is called for the code hook.

   **Why the writing stays in this context.** From 2026-10-18 to 2026-10-29 a `fix-implementer`
   sub-agent at this session's tier wrote the fixes from a packet, to stop each fix-phase turn
   re-reading a context that began the review at 545K tokens on GRO-19165. Self-inflicted findings
   per iteration after the first went from 1.81 in the Opus 5.5 runs before it to 2.71 over the 91
   such iterations from 2026-10-22 to 2026-10-29. The September 2026 trial of the same hand-off,
   with a cheaper writer, ended the same way. The cost is the one GRO-19165 measured, $31 of a $43
   orchestrator in its fix phases.

4. Reserved.

5. **Read the iteration's commit lines back, after the last group.** `rg 'commit iter=<N> ' <run_log_path>` and, for each
   new line, run the accumulator bullets of sub-step 7 from its fields. Check each line's `class`
   against `git show --stat --format= <sha>`, which is enough to catch a test or logic file in a
   commit marked `prose`. When the class is wrong, correct that line in place with
   `sd -F 'sha=<sha> class=<logged>' 'sha=<sha> class=<corrected> class_was=<logged>' <run_log_path>`,
   so every reader of the line sees the corrected class, and set the accumulators from it. A
   commit in `<PRE_BATCH>..HEAD` with no `commit iter=` line gets one written here from its diff
   per sub-step 7.

6. Reserved.

7. **Record what the commit was**, once per commit, for Step 3's
   next-active-set decision and its commit table. IMPLEMENTER.md section 5 writes the commit line
   from the classification bullet and the line shape below, and sub-step 5 runs the accumulator
   bullets from it.
   The bullets below collect the fields. The commit line at the end of this sub-step is the one
   place they are written to the run log, as a single line per commit.
   - Set `any_commit = true`.
   - Append the commit's short sha plus every closed finding's `title` to `iteration_commits`.
     Take each title verbatim from the merged finding. They are the `Fix` cell in both tables,
     joined with `; `, and the count cell is their number.
   - Add the fixed finding's reviewer(s) to `productive_reviewers`: map its `category`(ies)
     to in-depth role number(s) via the role table in
     [in-depth-review's Step 1](../in-depth-review/SKILL.md), and add the
     `gh-style-review` unit if the finding came (also) from that source. A finding merged
     across both sources adds both.
   - **Record the finding's `raised_by` set too.** It answers a different question and the two are
     easy to conflate. `productive_reviewers` says which ROLE found it, and drives row 5's pruned
     set. `raised_by` says which INSTANCE found it, and is what turns
     [AGGREGATING.md](AGGREGATING.md)'s ledger entry for a `unique` finding into a
     `unique_actionable` one.

     **When `raised_by` has exactly one member, the commit line carries
     `actionable_unique=<sub_agent> conf=<confidence>`.** A commit here is the only evidence that
     a finding one instance raised alone was worth having. It goes on the commit line as the commit
     lands rather than being assembled later, for the reason [AGGREGATING.md](AGGREGATING.md) gives
     under the ledger.

     **The category and the role numbers it mapped to go on the same commit line.** You are holding
     both here and nowhere else, and the next pruned set is not a usable proxy for per-role yield.

     **Three gh-style categories need an alias, because its vocabulary and in-depth's differ.**
     Without these a gh-style AGENTS-compliance finding attributes to no in-depth role, so the
     reviewer that would catch it again is not in the next pruned set.

     | gh-style category | maps to |
     |---|---|
     | `CLAUDE.md` | role 1 |
     | `style` | role 1, never role 5, which is in-file comments and narrower |
     | `discussion` | no role. Discussion Context is the one lens in-depth cannot produce |
   - **Classify the commit (diff-based).** Inspect the commit's own diff
     (`git show --format= <sha>`). **Match every changed path against the test-file patterns and
     the never-logic list in [CLASSIFIER.md](CLASSIFIER.md) before you classify.** Then put the
     commit in exactly ONE of three classes, evaluating them in this order and taking the first
     that matches:
     - **`prose`** if every changed hunk is confined to comments, docstrings / block comments,
       blank-line or whitespace-only edits, or a file on the never-logic list. This is a HUNK
       test rather than a file test. A commit that rewrites only the comments inside a live
       source file is `prose`, because nothing executable changed.
     - **`test`** if at least one changed file is a test file, and every other changed file is
       either a test file, on the never-logic list, or changed only in hunks that `prose` would
       accept, meaning comments, docstrings, and whitespace. That last clause is the hunk principle
       `prose` already uses, applied to the files a `test` commit carries alongside its tests. A
       production file whose only change is a rewritten comment leaves production behaviour
       byte-identical, which is the whole reason `test` is safe to prune on, so it cannot be the
       thing that disqualifies the class. Measured: one commit added 20 executable lines to a test
       file and rewrote comments in two production files, was classified `logic` on the file-level
       reading, and forced a full rerun of 24 roles for a commit that changed no behaviour. The user
       caught it. One shape still does not qualify. A file under a test path that is not itself a
       test, such as a shared helper or fixture module, is NOT a test file and IS `logic`, because
       non-test code may import it.
     - **`logic`** otherwise. Any change to executable code lands here, including a
       string/number literal that logic reads, a moved statement, an import, application
       configuration, and a code path behind a flag that is currently off. `tsconfig*.json` and
       `package.json` are `logic` despite the `*.json` entry on the never-logic list, because one
       decides what the compiler emits and the other decides which code is installed. A behavior
       fix is `logic` too, because its red test (IMPLEMENTER.md section 1) and the change to the code under
       test share one commit.

     Test-runner configuration is deliberately on the never-logic list, so do not classify it up.

     Then set the flags: `test` -> `any_test_change = true`; `logic` ->
     `any_logic_change = true`. `prose` sets neither. **First match governs.** A comment-only
     edit to a test file matches both `prose` and `test`, and it is `prose`, because nothing
     executable changed. **When you are genuinely unsure which class the facts put a commit in,
     classify UP** (`prose` -> `test` -> `logic`). That breaks ties in your knowledge, not ties in
     the order, so a commit that cleanly matches an earlier class is not a tie. Why up is the safe
     direction: [RATIONALE.md](RATIONALE.md).

     **Append the commit line to the run log now, as the commit lands, in this exact shape.** IMPLEMENTER.md
     section 5 writes it, and sub-step 5 writes it for a commit that has none:

     ```
     commit iter=<N> sha=<short sha> class=<logic|test|prose> origin=<self-inflicted|branch> findings=<ids> category=<...> roles=<...> raised_by=<...> title="<title>"
     ```

     `class` takes one of the three values above and nothing else. It is what rows 4 and 5 read,
     and one run wrote `class=self-inflicted` and `class=new-from-branch` on twelve commits, which
     left the classifier's input unreadable for those. Whether the fix targets the run's own earlier
     commits is `origin`, a separate field. It is `branch` when any finding the commit closes did
     not count toward `self_inflicted_count`, and `self-inflicted` when every one of them did. A
     commit that touches the branch's own work at all is branch work, whatever else it tidies.
     `findings` names the merged ids the commit closed. Add `actionable_unique=<id>:<sub_agent>:<conf>` once per closed finding the rule above
     applies to, comma-separated when there are several. Not later in
     the per-iteration summary, which is a rollup of what this step already wrote. A run that stops
     emitting summaries mid-way still has to leave a derived class behind, because the next
     iteration's stop decision reads it. See [SUMMARY.md](SUMMARY.md)'s note under the commit table
     for the run where that failed.

     If the log has compressed to one line per iteration, the per-class counts are the floor that
     must survive, as in `commits=9 logic=5 test=3 prose=1`. The counts are enough for rows 4 and 5
     and enough for the stop gate in Step 3. Emitting nothing for an iteration is what is banned.

8. After the bookkeeping, stamp `t2` below.

**Stamp `t2` when the fix phase ends**, after the last finding is processed, appending it on its own
line as you take it. `t2` minus `t_fix` is the iteration's fixing time. An iteration whose findings
were all deferred or skipped still gets a `t2`, and a near-zero fixing time next to a long wait is
itself the finding.

Then append one line carrying the iteration's raw stamps, in this shape:

```
stamps: iter=<n> t0=<...> t_fix=<...> t1=<...> t2=<...> range=<commits> files=<count>
```

Raw values, no subtraction, no derived duration. A reader who wants a timeline greps for `stamps:`
and does the arithmetic.

