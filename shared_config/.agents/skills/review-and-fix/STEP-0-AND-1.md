# Steps 0, 1 and 1.5: setup, the review fan-out, and Discussion Context

SKILL.md's step list points here. Your agent's `references/` page gives the exact call for the
batch, each delegation, the run marker and the usage lines. The rules on this page hold on every
agent.

## Step 0: Setup

1. Confirm the working tree is clean (`git status --porcelain`). If there are uncommitted
   changes, warn the user and ask whether to stash first or include them in the review.
2. Resolve the target per [SETUP.md](SETUP.md), and return with `<RANGE>`, `<RANGE_BASE>`,
   `<FORCE_BRANCH>`, `<HAS_PR>`, `<PR>`, `<TARGET_ARG>`, `<SKIP_TICKET>`, `<REVIEW_LIMIT>`, `<FULL>`
   and `<AB_MODEL>` set. Do not proceed with any of them unset. `--branch` and `--range` are the
   flags behind `<FORCE_BRANCH>` and `<RANGE>`, and both are flags this skill accepts, the same as
   `--gh-style`. When `--range` was given, name the range in the announce line. When `<REVIEW_LIMIT>` is 1 or more, say so in the announce line, so the cap is
   visible from the start rather than only at the ending it produces. When `<FULL>` is true, say
   that too, and say the run will not ask to stop early.
3. Count how many commits the range holds:
   ```
   git rev-list --count <RANGE>
   ```
   If 0, inform the user there are no new commits to review and stop.
3b. **Check the orchestrator's own model before anything is launched.** Your system prompt names
   the model you run on. Write it to the run log as `orchestrator agent=<agent> model=<id>` once the log is open in
   item 7. `<agent>` is `claude`, `codex` or `gemini`, and the end-of-run gate checks it against the
   agent its hook runs under. When the model is not one of the orchestrator models your references page accepts, stop and
   ask the user whether to continue on it or restart the session on an accepted model, and log the
   answer as a `user-decision`. Ask too when this session already holds a long history, meaning
   this skill was invoked in a session resumed from an earlier day, since every orchestrator call
   re-reads that history. One run resumed a session that had started on Fable three weeks earlier:
   priced at each response's own model its orchestrator was $207 across the session's life and $46
   for its three review iterations, against $13 to $34 for fresh sessions that week.

4. **Confirm you can both run the `review-roles` batch and delegate to a sub-agent, and abort here
   if either fails.** Your references page names both capabilities and the cases where each is
   missing, the nested-sub-agent case included. The in-depth roles run inside the `review-roles`
   batch, so without it no role runs. gh-style and the scorer are delegated sub-agents, so without
   delegation nothing scores and there is no second reviewer kind. Either absence leaves nothing to
   merge or fix. A sub-agent context is the usual cause of the first, a workflow agent of both. If a
   capability is listed but every launch in Step 1 fails because it is unavailable, so that no
   reviewer starts, abort the same way. A launch that failed for any other reason is not this
   trigger, and neither is an iteration that deliberately launches nothing. Abort with this line,
   and tell the user to re-run from the main thread:

   ```
   REVIEW_UNAVAILABLE_NO_FANOUT: this skill runs its roles through a batch and its other reviewers as sub-agents, and this context cannot <run the review-roles batch | delegate to a sub-agent>, so no review could run. Re-run it from the main thread. A sub-agent or workflow-agent context is the usual cause.
   ```

   Do not fall back to delegating the roles one by one as sub-agents when the batch cannot run.
   That nesting lost role results, and it is the dispatch the workflow replaced.

   Emit no Final Report, and do not read the diff yourself. That line is the whole output. This
   abort runs before the Jira preflight below, and that order matters. Why: [RATIONALE.md](RATIONALE.md).

5. **Jira-tooling preflight** (skip this step entirely if `<SKIP_TICKET>` is true). Before the
   first review iteration, probe for a ready Jira reader per [SETUP.md](SETUP.md). A reader
   counts only if it is available AND authenticated.
   If neither is ready, ASK the user to choose:
     (a) install/authenticate acli or the Atlassian MCP, then continue. Re-check after they confirm;
     (b) proceed now with `--skip-ticket`. Set `<SKIP_TICKET> = true` and run the other
         reviewers without the ticket check;
     (c) abort.
   Do not start iteration 1 until this is resolved. If a re-check after choice (a) still
   fails, present the three choices again rather than proceeding.

6. **Initialize the active reviewer set** used by Step 1. Three variables, and they are not
   symmetric:
   - `<ACTIVE_ROLES>` = the roles instance 1 runs. Iteration 1: in-depth-review roles `1..11`.
     Role 10 runs in iteration 1 only, per the note below, and `<SKIP_TICKET>` removes it.
   - `<INSTANCE_2_ROLES>` = the roles instance 2 runs. Iteration 1: `{11, 9, 2}`, motivation, test
     coverage and bug scan. Not the full set. With `--ab-model`, iteration 1's set is
     `<ACTIVE_ROLES>` instead, so the two instances are comparable, per Step 1. From iteration 2 the
     default is `{}`, per Step 3.
   - `<ACTIVE_GH_STYLE>` = false, unless the invocation carried `--gh-style`, in which case true
     in iteration 1 only.
   Step 3 recomputes all three before each subsequent iteration.

   **Why instance 2 is narrow.** Measured across 45 attributed fixes in three runs, 41 were raised
   by two or more roles, so a second full instance mostly re-finds what the first instance already
   found, and it costs half the fan-out. The three roles it keeps are the ones the data singled
   out. Role 9 had the most sole-raiser fixes of any role. Role 11 is the highest-contributing role
   and the one whose findings can go either way, prose or logic, so a second read of it is worth
   having. Role 2 is the bug scan, which is the lens a second opinion on a fix is for. The
   cross-instance signal, `cross_instance_agreement` and the ledger's `shared` column, now exists
   only for those three roles, and every other role's findings are single-instance by construction.
   That is expected and [SUMMARY.md](SUMMARY.md) says how to read it.

   **Why instance 2 runs in iteration 1 only by default.** Measured after the narrowing. In the one
   run that wrote attribution lines, six iterations, instance 2's `unique_kept` was 1 in iteration 1
   and 0 in iterations 2 through 6. In the other run, four iterations logged in prose, instance 2 at
   `{11, 9, 2}` raised nothing unshared in iterations 1 through 3, and its one unshared finding in
   iteration 4 came from role 5, a set the orchestrator chose with a reason. So on the nine
   iterations after an iteration 1, the default set contributed no finding instance 1 lacked. It cost
   three of fourteen agents, about $8 to $10 an iteration, and bought ordering signal. So from iteration 2 the default is no instance 2, and the discretion rule in Step
   3 is how the orchestrator adds one back when the iteration gives it a reason.

   **Why gh-style is off by default.** Across the priced runs it cost $178 over 36 launches and was
   the sole raiser of one committed fix, in 50 it contributed to. Its distinct product is Discussion
   Context, the PR's prior human comments read against the diff, and every logged run of this skill
   was in branch mode, where there is none. `--gh-style` turns it on for iteration 1, for a PR whose
   discussion is worth reading in.

   **Why role 10 runs in iteration 1.** It was dropped on $184 over 77 launches and zero
   sole-raiser fixes, on the theory that work-on's validation had already read the ticket. That
   validation checks the ticket against the code before the build. It does not check the built code
   against the ticket's acceptance criteria. On GRO-19499 a `pr-review` after this skill's six
   iterations raised four findings tagged with the ticket, two of them plain acceptance-criteria
   gaps no other role reads for, and an earlier `details_id` finding was "fixed" by deleting a
   docstring sentence the acceptance criteria contradicted. One launch per run is about $2.40.
   Later iterations do not rerun it, because a fix rarely changes which criteria the branch meets.

   **Why role 7 runs in every full iteration.** At Opus 5 prices it cost $173 over 131 launches for
   two sole-raiser fixes, the worst ratio of any lens, and it ran in iteration 1 only. On Opus 5.5 a
   role-7 launch priced at $0.37 in the first runs, about a quarter of its old $1.32, and the
   security lens on payment code misses in a different shape from the others, so it is back in row
   4's set from 2026-09-23 on the user's decision. Row 5 keeps it only when it was productive, like
   any role.

7. **Open the run log.** Resolve `run_log_path` per [SETUP.md](SETUP.md), trying the preferred
   home before the fallback rather than assuming it is unavailable (why: [RATIONALE.md](RATIONALE.md)). **Write the header now**,
   naming the target, the mode, `<RANGE>`, `HEAD`'s short sha, the initial active set, and the
   start time as its own line, `start=<date -u +%FT%TZ>`. It is UTC because the Final Report
   compares it against transcript timestamps, which are UTC.

   **Append to this file as the run goes, never assemble it at the end.** Step 3 appends each
   per-iteration block as it emits it, and Step 4 appends the Final Report. Why live rather than at
   the end: [RATIONALE.md](RATIONALE.md).

   **Then write the active-run marker**, so the hooks can find this log. The marker is a file named
   `.active-<session_id>` that holds `run_log_path` and nothing else, written with
   `printf '%s' <run_log_path> > <marker>`. Its directory and the session id are per agent, and
   your references page names both. The `require-case-list` and `require-run-log-complete` hooks
   read it on every agent, and on an agent that has the `usage-lines` hook that hook reads it too.
   Step 4 deletes it. A marker left behind by an interrupted run points at a finished log, so
   delete it anyway.

   When the repo under review IS `~/.melvin/config`, its `.gitignore` entry for `logs/` is what
   keeps a log out of a fix commit, so do not write the log anywhere else in that repo.

## Step 1: Review, with the in-depth roles behind a barrier and gh-style as a sub-agent

Launch the iteration's **active** reviewers only:
- If `<ACTIVE_ROLES>` or `<INSTANCE_2_ROLES>` is non-empty, run the `review-roles` batch
  with `instances: 2`, `active_roles: <ACTIVE_ROLES>`, and
  `instance_roles: { '2': <INSTANCE_2_ROLES> }`. Instance 1 runs the active set. Instance 2 runs its
  own, narrower set, and when `<INSTANCE_2_ROLES>` is empty pass `instances: 1` instead so no agent
  is dispatched for it. The two instances are asymmetric on purpose, per Step 0.
- **With `--ab-model <model>`, iteration 1 is an A/B instead.** Instance 2 runs the same set as
  instance 1, roles 1-11, and the call adds `instance_models: { '2': '<AB_MODEL>' }`, so the
  same roles read the same diff on the pinned model and on the one named. Append
  `ab iter=1 model_a=<instance 1's model from its usage lines> model_b=<instance 2's model from its usage lines> requested=<AB_MODEL>`, so a pin that silently won shows as model_a equal to model_b to the run log.
  Merge both instances as usual, so the fix phase works from the union. From iteration 2 the run
  is unchanged and instance 2 follows Step 3 as always. The Final Report's A/B block in
  FINAL-REPORT.md says what to compare.
- If `<ACTIVE_GH_STYLE>` is true, launch **1 gh-style-review** instance as a delegated sub-agent.
  It is true only in iteration 1 of an invocation that passed `--gh-style`.

**Why the two kinds are dispatched differently.** Nesting the in-depth roles inside a wrapper
sub-agent lost their results. A nested agent's completion notification is delivered to the session
root, not to the wrapper that spawned it. Measured on one run: two wrappers launched 24 roles between
them, every role finished, and the wrappers received 5 and 7 of their 12 results while one ran
`bash true` 111 times waiting. The `review-roles` batch runner is a barrier in code and has no
notification to route. gh-style spawns nothing, so it never had the problem, and this thread is the
session root, so its one notification arrives here.
**Why gh-style is opt-in and one pass.** Measured on fixtures
with planted issues, gh-style's findings were a strict SUBSET of in-depth's. Measured since on seven
real runs, it has been the sole raiser of a committed fix zero times. Every finding of its that became
a commit was also raised by an in-depth role. Its distinct contribution is Discussion Context, the
PR's prior human comments cross-referenced against the diff, which in-depth cannot produce and which
does not change while a run is in flight, so one pass captures all of it. In branch mode there is no
Discussion Context and the one pass is a corroborator. Across the priced runs it was the sole raiser
of one fix for $178, so it is off unless `--gh-style` asks for the PR-mode read, and then it gets
one iteration and not a second, because a corroborator paid every pass costs about $5.50 an
iteration.
Measured basis: `~/.melvin/config/docs/research/pr-review-cost-efficiency/RESULTS.md` for the
fixtures, `~/.melvin/config/docs/research/review-and-fix-run-log/NOTES.md` for the runs.

Announce at iteration start, reflecting the ACTUAL active set, e.g.:

> Iter 1: roles 1-11 (instance 1) + roles 11,9,2 (instance 2); gh-style off (no --gh-style).
> Target: PR #<PR> [draft]  <-  or  Target: branch range <RANGE>

> Iter 4: roles 1-9,11 (instance 1, full) + roles 2,9 (instance 2: new SQL rewritten, per the log line); gh-style off.

> Iter 5: roles 1,5,9 (instance 1, pruned) + none (instance 2: default); gh-style off.

Name both instances' sets every time, because they differ and the difference is the cost story.

**Stamp `t0` before the launch**, with `date -u +%FT%TZ`, and append it to `run_log_path` on its
own line the moment you take it. Every stamp in this skill goes to the file when taken, never held
back for the end-of-iteration block, because a stamp that lived only in memory is gone when the run
is interrupted.

**Record `git rev-list --count <RANGE>` and `git diff --name-only <RANGE> | wc -l` beside `t0`.**
Two numbers, same line. Commits measure how deep the run went and files measure how wide the
reviewers had to read, which is what tells you whether a rerun was expensive because the diff grew
or because it spread.

Start the batch and the gh-style delegation **at the same time** (concurrent tool calls in one
turn). Sequential launches defeat the purpose. Never serialize.

### The in-depth roles

Invoked only when `<ACTIVE_ROLES>` is non-empty. Read `in-depth-review/roles/_common-fragment.md`
and every `in-depth-review/roles/NN-<name>.md` in `<ACTIVE_ROLES>`, then run the `review-roles`
batch with these `args`:

```
target: '<TARGET_ARG>'
mode: '<pr | branch>'
instances: 2
active_roles: <ACTIVE_ROLES>
instance_roles: { '2': <INSTANCE_2_ROLES> }   # with --ab-model, iteration 1 passes <ACTIVE_ROLES>
instance_models: { '2': '<AB_MODEL>' }   # iteration 1 with --ab-model only, else omit
role_prompts: { '<n>': '<role n prompt>', ... }
common_fragment: '<the common fragment prompt>'
skip_ticket: <SKIP_TICKET>
tag: 'iter<N>'
examined: '<contents of the examined file>'   # iteration 2 on, when the file is non-empty
```

Each role's prompt is the fenced block in its file. Claude takes the prompts for roles 1, 4 and 10
and the common fragment from `in-depth-review/references/claude-code.md`, per that page. Your
references page gives the exact call.

**The examined file** is `rf-examined-<run log basename>.md` in your scratch directory, and it holds one line per
finding this run has already settled without a fix. Append to it after each iteration's scoring and
user decisions, before the next launch. A finding dropped below 50 is written as
`- <file>:<line_range> <title> -- dropped in iteration <N>`. A finding the user decided, or one
logged `not-fixed`, is written as
`- <file>:<line_range> <title> -- user decided in iteration <N>: <what they chose>`, with the
`not-fixed` reason in place of the choice when no user decided it. A `skipped_findings` entry is
written as `- <file>:<line_range> <title> -- skipped in iteration <N>: no test possible`. No score
goes in the line. Fixed findings stay out, because a role raising one again is a reopen and the
run needs to see it. The batch appends the list to every role's prompt with an instruction to raise an entry
again only on new evidence. GRO-19165's fifth iteration raised 15 findings, and 10 were repeats of
drops or user decisions from iterations 1 to 4.

Pass `args` as structured data, not as a string holding JSON. Your references page says what that
means on your agent.

Pass no `model` and no `effort`. The batch spawns roles 4 and 10 as the `in-depth-review-role`
agent and the rest as the `in-depth-review-role-lite` agent, and both agent definitions pin the
tier. `tag` is the iteration number, and the batch writes it into the first line of every role's
prompt so the usage accounting below can tell this iteration's agents from the last iteration's on
the same target.

The call returns `{ results, instances, roles_by_instance }`. Each `results` entry is
`{ instance, role, findings, tickets_examined }`, with `findings: null` for a role that returned
nothing twice. That return IS the in-depth kind's report. It cannot fall short as a kind, because the
barrier resolves every role before the call returns. A null role is a missing role, recorded in that
instance's `roles_missing`, and it is not a kind that failed to report.

**If you cannot run the `review-roles` batch**, the in-depth kind cannot run at all. Do not
fall back to delegating `in-depth-review` or its roles one by one, because that is the nesting the
defect lives in. Treat it as row 0's no-fan-out abort.

### The gh-style sub-agent

Launched only when `<ACTIVE_GH_STYLE>` is true, by delegating to the `pr-review-finder-ghstyle`
agent, whose definition pins the tier. Pass no `model` and no `effort`. gh-style-review has no roles, so it is rerun
as a whole unit or skipped entirely. See [PROMPT-GH-STYLE.md](PROMPT-GH-STYLE.md) for the exact
prompt.

**If that agent type does not resolve** (its definition has not been synced yet, or was renamed),
do not abort the iteration. Fall back to the plain delegation your references page names, and note
in the per-iteration summary that effort could not be pinned and therefore inherited the session
value.

The fix step (Step 2) stays on the **session model**, since applying and committing code is where
the strong model earns its cost.

### gh-style-review sub-agent prompt

Launched only when `<ACTIVE_GH_STYLE>` is true. gh-style-review has no roles, so it is rerun as
a whole unit (or skipped entirely). See [PROMPT-GH-STYLE.md](PROMPT-GH-STYLE.md) for the exact
prompt the sub-agent receives.

### Aggregating across the active instances

**Stamp each instance's arrival as you read its result**, with `date -u +%FT%TZ`, appending one
line per instance that names the instance. `t1` is the last of them. `t1` minus `t0` is the
iteration's waiting time, and on a pruned iteration that number is most of the wall clock.

**Then check the usage lines landed, before anything else in this iteration.** Your references
page says how this iteration's `usage kind=...` lines reach `run_log_path` on your agent, and what
to do when the count is short. Read the log's tail and confirm one `usage kind=review-roles` line
per role agent dispatched. The gh-style and scorer agents finish after the batch returns, so their
lines can land an iteration late, and the last iteration's need one more pass at the Final Report.
A token total is not this line. It carries no per-agent stamp, so nothing downstream can read it.
One line per agent, each naming its kind, instance, role, attempt, model, turn count and token
sums where your references page's line format has them, plus a priced estimate when your agent can price one. This is a record of what the fan-out
just cost, taken at the moment the cost is knowable and before the fix phase spends anything, so an
interrupted run still has it. The per-iteration summary rolls these lines up and never replaces
them. The `require-run-log-complete` hook checks for them at Step 4, per iteration.

Note in the same breath if any line came back `kind=unstamped`. That is an agent this iteration did
not launch, or a prompt that lost its stamp, and either is worth a sentence.

**Do not try to stamp the moment collection ended**, because there is no such moment to observe.
Results arrive asynchronously on later turns, and you learn collection is over minutes after the
last arrival. Per-instance arrivals also record what a single `t1` cannot say, which is whether
every instance ran long or one straggler held up two that finished early. See
[STATE.md](STATE.md) for the measurement behind this.

Collect every active sub-agent's result, pool them, deduplicate, and merge into one flat list
filtered to `confidence >= 50`, less the held findings AGGREGATING.md step 5 sends to the user.
Follow [AGGREGATING.md](AGGREGATING.md) exactly. Four rules
from it matter enough to repeat here: results arrive asynchronously in each sub-agent's own
final text (never in the launch result), a reviewer that falls short is retried once
per run before being marked `unavailable`, a missing reviewer's findings are never fabricated
or inferred, and an instance returning `coverage: "impossible"` aborts the run rather than
counting as `unavailable`. AGGREGATING.md also covers aggregating `tickets_examined`.

## Step 1.5: Aggregate Discussion Context (PR mode only)

If `<HAS_PR>` is false, **skip this step entirely.** gh-style-review returned empty
`discussion_context.resolved` and `discussion_context.unaddressed` arrays in branch mode.

If `<GH_STYLE>` is false, skip this step too: no gh-style pass ran, so there is no Discussion
Context in this run at all, and the Final Report's section says so in one line.

If `<HAS_PR>` is true and `<GH_STYLE>` is true (and `<ACTIVE_GH_STYLE>` is true this iteration.
When gh-style-review was not active this iteration there is no new Discussion Context, so carry
forward the previous snapshot):

Because exactly ONE instance produces this block, there is no cross-instance dedup, no
disagreement detection, and no agreement count. That is the deliberate trade of the 1x gh-style
split. Discussion Context is a single-reviewer judgement. Treat entries as leads grounded in a
real comment URL, not as triangulated findings.

1. **Take the instance's blocks directly** as `resolved_pool` and `unaddressed_pool`.
   (in-depth-review has no equivalent and contributes nothing here.)
2. **Deduplicate by `url`** within each list (the GitHub comment URL is canonical). A single
   instance can still list the same comment twice; collapse those. If a URL somehow appears in
   both lists, keep it in `unaddressed_pool` (be conservative and surface anything the reviewer is
   uncertain about).
3. **Retain all entries.** There is no confidence filter here. Every entry is grounded in a real
   human comment URL.

This block does NOT trigger fix actions in Step 2 (resolved items are already addressed;
unaddressed items will be picked up by the next iteration's findings if they're actionable
in the current diff, or persist until the user adds work that addresses them). It surfaces in the
per-iteration summary and the Final Report so the user can see the diff's effect on the PR's
discussion thread evolving across iterations.

**Do not synthesize Discussion Context from in-depth-review findings.** Only gh-style-review
produces it, and only in PR mode. **Do not fail an iteration because Discussion Context is
empty.** That is expected in branch mode, and an empty block is never a reviewer shortfall, so it
must not be counted as one when Step 3 evaluates coverage.

