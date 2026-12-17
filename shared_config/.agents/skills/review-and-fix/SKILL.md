---
name: review-and-fix
description: >
  Iteratively reviews recent code changes (the branch's open PR, else its commit range) and
  fixes what the reviews find. Runs `in-depth-review` roles behind a barrier each iteration
  (gh-style-review too, in iteration 1, with `--gh-style`), merges and deduplicates their
  findings, and commits the fixes. The loop stops when a pass finds nothing, when coverage is
  short, when only low-severity findings survive, when an iteration commits nothing, when the
  user says stop, or at the `--review-limit X` cap. `--full` turns off the mid-run asks to stop
  early. `--branch` reviews the commit range even when the branch has an open PR.
  `--range <base>..HEAD` reviews only the commits after `<base>`, in branch mode. It aborts when
  no reviewer can run at all. No GitHub writes. Produces a final summary report.
  Use this skill when the user asks to "review and fix", "review my changes", "clean up my
  code", "improve my recent commits", or similar requests to audit and improve uncommitted or
  branch-local changes.
---

Before acting, read the page for your agent in ~/.melvin/config/shared_config/.agents/agent-tools/ (claude-code.md, codex.md or gemini-cli.md) for how to carry out the verbs below.

# Review and Fix

This skill wraps `in-depth-review` AND `gh-style-review` with an iterate-and-fix loop. The
per-iteration flow is the progress checklist below.

The triangulation lives **here**, not inside the sub-skills. Each `in-depth-review` pass is
itself a multi-role review, and three of its roles are gated on what the diff contains:
data-layer, security, and TypeScript. Each `gh-style-review` pass is the @claude review GitHub
Action prompt with full PR context (when in PR mode).

**This skill never writes to GitHub.** The full prohibition, the permitted read-only calls, and
the abort action are in Constraints at the end of this file.

**Every act-time field this file records is specified inline at the moment of the act.** The
run-log notes at `~/.melvin/config/docs/research/review-and-fix-run-log/NOTES.md` carry the
seven-run measurement of what happens to a field specified elsewhere for later assembly. Treat that
as a constraint on editing this file. Later references to "the run-log notes" mean that file.

**Per-agent pages.** The steps name a verb and leave the mechanism to `references/<agent>.md`,
where the agent is `claude-code`, `codex` or `gemini-cli`. That covers the batch launch, agent
types, collecting results, the run marker, the usage lines, the accepted orchestrator models and
spend. Read it before Step 0. On Claude, that page also holds the baseline copies of the blocks
this skill neutralized, the progress checklist among them, and Claude uses those copies.

**Write the run log in batches, one shell call per sub-step, never one per line.** Each call
re-reads the whole cached context, so a one-line append costs as much as a code edit. On GRO-17317,
76 of the orchestrator's 380 turns were single-line appends. Recording at the moment of the act
still holds. What changes is that the lines one moment produces go out together, as one `printf`
with one argument per line:

```
printf '%s\n' 'self-inflicted iter=2 finding=G1 blamed=3abda7ecf0' 'rootcause iter=2 finding=G1 blamed=3abda7ecf0 because="..."' 'cases iter=2 findings=G1 changes="..."' 'cases iter=2 findings=G1 keeps="..."' 'cases iter=2 findings=G1 reaches="..."' >> <run_log_path>
```

Use single quotes around each line, since the lines carry double-quoted values. A line that holds a
single quote gets `'\''` in its place.

The natural batches are these. Before a group's edit: its `self-inflicted`,
`rootcause`, `reopened`, `prose-locus`, `outside-branch` and `cases` lines. After the staged-diff checks and
before the commit: its `quantifier-scan` and `negative-control` lines, which IMPLEMENTER.md
section 3 requires before the commit lands. After the commit: its `commit` line. At the end of
Step 3: `stamps:`, `severity`, `any_logic_change=` and the attribution lines. The summary block is
one append already, written as it is emitted, per SUMMARY.md.

Some lines keep their own moment because something reads them then, or because an interrupted run
needs them. The stamps `t0`, each `arrival` and `t2` go out as they are taken, per STATE.md. A
`user-decision` goes out right after the answer, since the case-list hook reads it at the next
commit. The Final Report goes out before the marker delete. Flush a pending batch before a commit,
a launch or a question to the user, and never hold one across them, because the hooks read these
lines at the first two and a wait on the user can end the session.

## Working-tree side-effect policy

**Only this orchestrator touches the working tree, in the fix phase.** Forbidden inside
every reviewer, scorer and checker sub-agent: `git checkout -- <path>`, `git checkout .`,
`git restore`, `git reset --hard`, `git clean`, `rm`, `git push`, and any edit, creation, or
deletion of a file.

A **negative control** is a good check that needs the tree, and it belongs to that writer, in the
fix phase, where the edit it controls for was just made. Two runs lost work to a reviewer that
ran one itself, recorded in the run-log notes.

**Re-check the tree before every reviewer launch, not only at Step 0.** A run can last hours and
the user can edit files while it is in flight, which is how the uncommitted edits in that record
were lost. If `git status --porcelain` is non-empty before a launch, stop and tell the user what
is uncommitted rather than launching agents over it.

**After every fan-out returns, and before staging anything, probe content rather than status.**
`git status` cannot detect a revert-and-restore. It reads clean before and after, and dirty only
in the window between, so a status check timed to the fan-out's return sees nothing. Probe for
something the diff deleted, for example `grep -c <removed-symbol> <file>` expecting 0. Do this
before every `git add`, because a reviewer killed between its revert and its restore leaves the
tree holding a revert of the change under review, and the next fix commit would silently include
it.

## Progress checklist

Copy this at Step 0. Copy the iteration block again for each iteration.

```
Run setup, once:
- [ ] Tree clean, or the user chose stash or include
- [ ] <RANGE> set, commit count above zero
- [ ] <RANGE_BASE>, <FORCE_BRANCH>, <HAS_PR>, <PR>, <TARGET_ARG>, <SKIP_TICKET>, <REVIEW_LIMIT>, <FULL>, <AB_MODEL> set
- [ ] review-roles batch and delegation confirmed per the references page, else abort with REVIEW_UNAVAILABLE_NO_FANOUT
- [ ] Jira reader ready, or the user chose (a), (b) or (c)
- [ ] <ACTIVE_ROLES> (roles 1-11, less 10 with --skip-ticket), <INSTANCE_2_ROLES> and <ACTIVE_GH_STYLE> (true only with --gh-style) set for iteration 1
- [ ] run_log_path opened, header written, active-run marker written
- [ ] `orchestrator agent= model=` line written, and the user asked when it is not a model the references page accepts or the session was resumed from an earlier day

Iteration N:
- [ ] Tree re-checked immediately before the launch
- [ ] t0 plus range and file counts appended
- [ ] Active reviewers launched at the same time, in one turn
- [ ] Each instance's arrival stamped as its result was read
- [ ] Findings pooled, deduped, filtered to >=50, and a `pattern iter=` line for each kept finding that carries one
- [ ] Discussion Context taken or carried forward (PR mode)
- [ ] Seven accumulators reset
- [ ] Content probed after the fan-out returned, not git status alone
- [ ] Every launched reviewer reported or resolved, none still RUNNING
- [ ] t_fix appended
- [ ] Step 3 ask: when a trigger fires, ask the user with the four facts, or under `<FULL>` an `ask-suppressed iter=` line and no question
- [ ] Per finding: blame checked (`self-inflicted iter=` line with the blamed sha when it hits, then a `rootcause iter=` line before any approach), `reopened` line before the edit when the fix changes a run commit's behaviour and a second reopen of the locus asked rather than fixed, `prose-locus` line before a self-inflicted prose fix and that fix a deletion or a pointer only, `outside-branch` line and no edit when the fix is in a file the branch had not changed (call sites excepted), approach settled
- [ ] `<PRE_BATCH>` recorded, then per class group, written here per IMPLEMENTER.md with the arms of each added branch tested and checked at sub-step 5: `cases` lines before any logic edit (`invariant=` and every exit in `reaches=` when the edit touches paired state), `quantifier-scan` and `negative-control` lines before the commit, one commit holding one class, its `commit iter=` line in the sub-step 7 shape (class is logic|test|prose only, origin its own field, `findings=` the group's members)
- [ ] After the last group, sub-step 5: commit lines read back, each class spot-checked against the diff's files and corrected in place when wrong, a commit with no line given one, accumulators set
- [ ] t2 appended, then the stamps: line
- [ ] One `usage kind=` line per role agent confirmed in the log, by the route the references page names
- [ ] One `merged iter=` line per merged finding, kept or dropped, right after the `scored` line
- [ ] One `attribution iter=` line per instance appended, after merge and threshold
- [ ] One line appended in exactly this shape, all twelve buckets present: `severity iter=<N> kept: critical=<a> major=<b> minor=<c> suggestion=<d> | dropped: critical=<a> major=<b> minor=<c> suggestion=<d> | fixed: critical=<a> major=<b> minor=<c> suggestion=<d>`
- [ ] Row picked, next active set computed (union, then subtract)
- [ ] Summary emitted to chat and appended to the log
```

## Steps

Run the steps in order. Each step's full text is on the page named here. Read that page when the
step starts, and follow it exactly.

| Step | What it does | Page |
|---|---|---|
| 0 | Setup: the tree, the target, the orchestrator model, the fan-out check, the Jira preflight, the first active set, the run log and the marker | [STEP-0-AND-1.md](STEP-0-AND-1.md), [SETUP.md](SETUP.md) |
| 1 | Review: the in-depth roles behind a barrier, gh-style as a sub-agent, the arrival stamps, the usage lines, the merge | [STEP-0-AND-1.md](STEP-0-AND-1.md), [PROMPT-GH-STYLE.md](PROMPT-GH-STYLE.md), [AGGREGATING.md](AGGREGATING.md) |
| 1.5 | Discussion Context, PR mode only | [STEP-0-AND-1.md](STEP-0-AND-1.md) |
| 2 | Fix: blame, approach, groups by class, the writing, the commit lines, `t2` and `stamps:` | [STEP-2-FIX.md](STEP-2-FIX.md), [IMPLEMENTER.md](IMPLEMENTER.md), [CLASSIFIER.md](CLASSIFIER.md) |
| 3 | Loop control: the row table, the asks, the next active set, the per-iteration summary | [STEP-3-AND-4.md](STEP-3-AND-4.md), [SUMMARY.md](SUMMARY.md), [PRUNING.md](PRUNING.md), [EXAMPLES.md](EXAMPLES.md) |
| 4 | Final Report, then the marker delete the `require-run-log-complete` hook checks | [STEP-3-AND-4.md](STEP-3-AND-4.md), [FINAL-REPORT.md](FINAL-REPORT.md) |
| every step | The variables and their readers, the reasons behind the rules, the usage accounting | [STATE.md](STATE.md), [RATIONALE.md](RATIONALE.md), [USAGE.md](USAGE.md) on Claude |

## Constraints

- **No GitHub writes, ever.** Forbidden: `gh pr comment`, `gh pr review`, `gh pr edit`,
  `gh pr close`, `gh issue create`, `gh issue comment`, or invoking any skill that does, notably
  the upstream `code-review` skill, whose terminal step posts a PR comment. Permitted read-only
  `gh` calls: `gh pr list`, `gh pr view`, `gh pr diff`, `gh search pulls`, `gh search issues`,
  plus the `gh api` reads gh-style-review uses to pull PR comments, review threads and prior
  reviews. The `gh pr view` this orchestrator runs during Step 0 target resolution is one of the
  permitted reads. If a sub-agent appears about to issue a write command, abort and surface the
  attempt to the user.
- **Iteration 1 runs the full set**, launched at the same time, with concurrent tool calls in one turn. Do
  not fall back to fewer instances for speed on the first pass. The cross-source triangulation is
  the point.
- **Later iterations use the adaptive active set (Step 3), never an arbitrary reduction.** Step 3
  has exactly three reasons to run fewer reviewers: the pruned-rerun rule, the row-1b retry, and
  the `reviewer_unavailable` subtraction. Never drop a reviewer for speed outside those three.
- **Multiplicity is fixed while a kind is active.** in-depth-review at two instances, the second
  narrow per Step 0, and gh-style-review at one pass in iteration 1 when `--gh-style` turned it on.
  An `unavailable` kind is not launched at all, so the rule binds only while the kind is active.
  There is no reduced-multiplicity path. A kind either relaunches in full or does not relaunch.
- **The two reviewer kinds are dispatched differently, and the asymmetry is the point.** The
  in-depth roles run inside the `review-roles` batch, two instances behind one barrier, and come
  back unscored so this orchestrator scores each unique finding once after the merge.
  `gh-style-review` runs as one delegated sub-agent with `--raw` and scores its own findings,
  because exactly one instance runs and it spawns nothing. Do not unify these. The dispatch follows
  the multiplicity, and the nesting that the workflow replaced is the one that lost role results.
- **Confidence threshold is 50.** Do not raise or lower it on the fly.
- **Comment-punctuation findings are in scope but low priority.** The shape is a ` - ` or a
  clause-splitting `:` in a comment the diff adds or edits, per AGENTS.md. They are `suggestion`
  severity. Fix them when the iteration surfaces nothing more important, and never spend a fix
  iteration on punctuation while real bugs are outstanding.
- **One commit per class group.** Never squash or amend. Prose fixes share one commit, test fixes
  share one, and logic fixes share one per locus, as Step 2 says. A commit that mixes classes has
  one `class`, and one logic hunk among six prose fixes makes the whole commit `logic`, which fires
  row 4 and hides the prose and test work from row 5. One run bundled that way in every iteration
  and row 5 never pruned once in ten. One commit per finding, the opposite extreme, made 22
  commits in an iteration and cost $121 of orchestrator time for it.
- **Never commit broken code.** Lint and tests must pass before committing.
- **Never push.** Only local commits, and the user decides when to push.
- **Ask before acting on ambiguous findings**, by asking the user.
- **Respect project AGENTS.md rules.** Read the mandatory checklists before committing.
