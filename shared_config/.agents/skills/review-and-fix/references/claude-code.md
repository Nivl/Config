# Claude

How Claude Code carries out the steps of [SKILL.md](../SKILL.md) that differ per agent. Claude's
text here is the baseline skill's text, so a Claude run behaves as it did before the port. The
verbs are in `~/.melvin/config/shared_config/.agents/agent-tools/claude-code.md`. Where this page
quotes a baseline passage, follow the quote in place of the neutral passage it replaces.

## Tools for GitHub and Jira

SETUP.md item 3 on Claude: "Discover its tools with `ToolSearch "github pull request"` and use a
get-pull-request or list-pull-requests tool." SETUP.md's Jira probe on Claude: "Search available
tools, for example `ToolSearch "atlassian jira"`."

## Progress checklist

Copy this at Step 0, in place of the checklist in SKILL.md. Copy the iteration block again for each
iteration.

```
Run setup, once:
- [ ] Tree clean, or the user chose stash or include
- [ ] <RANGE> set, commit count above zero
- [ ] <RANGE_BASE>, <FORCE_BRANCH>, <HAS_PR>, <PR>, <TARGET_ARG>, <SKIP_TICKET>, <REVIEW_LIMIT>, <FULL>, <AB_MODEL> set
- [ ] Workflow and Agent tools confirmed, else abort with REVIEW_UNAVAILABLE_NO_FANOUT
- [ ] Jira reader ready, or the user chose (a), (b) or (c)
- [ ] <ACTIVE_ROLES> (roles 1-11, less 10 with --skip-ticket), <INSTANCE_2_ROLES> and <ACTIVE_GH_STYLE> (true only with --gh-style) set for iteration 1
- [ ] run_log_path opened, header written, active-run marker written
- [ ] `orchestrator agent= model=` line written, and the user asked when it is not a 5.5 model or the session was resumed from an earlier day

Iteration N:
- [ ] Tree re-checked immediately before the launch
- [ ] t0 plus range and file counts appended
- [ ] Active reviewers launched in ONE message
- [ ] Each instance's arrival stamped as its result was read
- [ ] Findings pooled, deduped, filtered to >=50, and a `pattern iter=` line for each kept finding that carries one
- [ ] Discussion Context taken or carried forward (PR mode)
- [ ] Seven accumulators reset
- [ ] Content probed after the fan-out returned, not git status alone
- [ ] Every launched reviewer reported or resolved, none still RUNNING
- [ ] t_fix appended
- [ ] Step 3 ask: when a trigger fires, `AskUserQuestion` with the four facts, or under `<FULL>` an `ask-suppressed iter=` line and no question
- [ ] Per finding: blame checked (`self-inflicted iter=` line with the blamed sha when it hits, then a `rootcause iter=` line before any approach), `reopened` line before the edit when the fix changes a run commit's behaviour and a second reopen of the locus asked rather than fixed, `prose-locus` line before a self-inflicted prose fix and that fix a deletion or a pointer only, `outside-branch` line and no edit when the fix is in a file the branch had not changed (call sites excepted), approach settled
- [ ] `<PRE_BATCH>` recorded, then per class group, written here per IMPLEMENTER.md with the arms of each added branch tested and checked at sub-step 5: `cases` lines before any logic edit (`invariant=` and every exit in `reaches=` when the edit touches paired state), `quantifier-scan` and `negative-control` lines before the commit, one commit holding one class, its `commit iter=` line in the sub-step 7 shape (class is logic|test|prose only, origin its own field, `findings=` the group's members)
- [ ] After the last group, sub-step 5: commit lines read back, each class spot-checked against the diff's files and corrected in place when wrong, a commit with no line given one, accumulators set
- [ ] t2 appended, then the stamps: line
- [ ] One `usage kind=` line per role agent confirmed in the log (the hook appends them); usage.jq run by hand only if short
- [ ] One `merged iter=` line per merged finding, kept or dropped, right after the `scored` line
- [ ] One `attribution iter=` line per instance appended, after merge and threshold
- [ ] One line appended in exactly this shape, all twelve buckets present: `severity iter=<N> kept: critical=<a> major=<b> minor=<c> suggestion=<d> | dropped: critical=<a> major=<b> minor=<c> suggestion=<d> | fixed: critical=<a> major=<b> minor=<c> suggestion=<d>`
- [ ] Row picked, next active set computed (union, then subtract)
- [ ] Summary emitted to chat and appended to the log
```

## Step 0 item 3b: the orchestrator model

The accepted orchestrator models on Claude are `claude-opus-5-5` and `claude-sonnet-5-5`. The
baseline item:

3b. **Check the orchestrator's own model before anything is launched.** Your system prompt names
   the model you run on. Write it to the run log as `orchestrator agent=claude model=<id>` once the log is open in
   item 7. When it is not `claude-opus-5-5` or `claude-sonnet-5-5`, stop and ask with
   `AskUserQuestion` whether to continue on it or restart the session on a 5.5 model, and log the
   answer as a `user-decision`. Ask too when this session already holds a long history, meaning
   this skill was invoked in a session resumed from an earlier day, since every orchestrator call
   re-reads that history. One run resumed a session that had started on Fable three weeks earlier:
   priced at each response's own model its orchestrator was $207 across the session's life and $46
   for its three review iterations, against $13 to $34 for fresh sessions that week.

## Step 0 item 4: the fan-out tools

The batch is the `Workflow` tool, running the saved `review-roles` workflow. Delegation is the
`Agent` tool. A sub-agent typically has no `Workflow` tool, and a workflow agent has neither. The
baseline item, with the abort line Claude prints:

4. **Confirm both the `Workflow` and the `Agent` tool are available, and abort here if either is
   not.** Check your own tool list. The in-depth roles run inside the `review-roles` workflow, so
   without `Workflow` no role runs. gh-style and the scorer are Agent-tool sub-agents, so without
   `Agent` nothing scores and there is no second reviewer kind. Either absence leaves nothing to
   merge or fix. A sub-agent context is the usual cause of the first, a workflow agent of both. If a
   tool is listed but every launch in Step 1 fails because it is unavailable, so that no reviewer
   starts, abort the same way. A launch that failed for any other reason is not this trigger, and
   neither is an iteration that deliberately launches nothing. Abort with this line, and tell the
   user to re-run from the main thread:

   ```
   REVIEW_UNAVAILABLE_NO_FANOUT: this skill runs its roles through a workflow and its other reviewers as sub-agents, and this context lacks the <Workflow | Agent> tool, so no review could run. Re-run it from the main thread. A sub-agent or workflow-agent context is the usual cause.
   ```

   Do not fall back to spawning the roles as Agent-tool sub-agents when `Workflow` is absent. That
   nesting lost role results, and it is the dispatch the workflow replaced.

   Emit no Final Report, and do not read the diff yourself. That line is the whole output. This
   abort runs before the Jira preflight below, and that order matters. Why: [RATIONALE.md](../RATIONALE.md).

## Step 0 item 7: the run marker, and SETUP.md's fallback home

On Claude the marker sits in `~/.melvin/config/logs/review-and-fix/`, whichever home the run log
used, because that is the directory the hooks read for Claude. The baseline text:

   **Then write the active-run marker**, so the `usage-lines` hook can find this log:

   ```
   printf '%s' <run_log_path> > ~/.melvin/config/logs/review-and-fix/.active-<session-id>
   ```

   `<session-id>` is the directory name in this session's scratchpad path, the same id
   [USAGE.md](../USAGE.md) uses to locate the transcripts. While the marker exists, the hook appends
   the priced `usage` lines to the log on the Bash calls after each workflow finishes, per Step 1,
   with no turn spent here. Step 4 deletes it. A marker left behind by an interrupted run points at a
   finished log, and the hook's id dedupe makes a stale append harmless, but delete it anyway.

The fallback home on Claude is `/tmp/claude-skills-logs/review-and-fix`. SETUP.md's two commands,
as Claude runs them:

```
mkdir -p ~/.melvin/config/logs/review-and-fix
mkdir -p /tmp/claude-skills-logs/review-and-fix
```

SETUP.md item 5c's examples on Claude: "Both `--ab-model sonnet` and `--ab-model=claude-sonnet-5-5`
work, and the value is passed to the workflow as given."

## Step 1: the in-depth roles

Issue the workflow call and the gh-style launch **in a single message** (concurrent tool-use
blocks). Sequential launches defeat the purpose. Never serialize.

Invoke the `Workflow` call quoted under "Moved to the Claude workflow" below. For roles 1, 4 and
10 and for the common fragment, send the baseline copies quoted in
`in-depth-review/references/claude-code.md`. Take every other role's prompt from its file in
`in-depth-review/roles/`. The examined file is `/tmp/claude/rf-examined-<run log basename>.md`.

The workflow's `parallel()` is the barrier. This thread is the session root, so the gh-style
sub-agent's one notification arrives here. The baseline paragraphs that follow the call:

Pass `args` as a JSON object, not as a string holding JSON. The workflow reads either, so a string
does not fail loudly, and one run passed a string for four iterations while the `usage-lines` hook,
which reads `args.tag`, appended no lines the whole run.

Pass no `model` and no `effort`. The workflow spawns roles 4 and 10 by
`agentType: 'in-depth-review-role'` and the rest by `'in-depth-review-role-lite'`, and both agent
files pin `opus` at `medium`. `tag` is the
iteration number, and the workflow writes it into the first line of every role's prompt so the
usage accounting below can tell this iteration's transcripts from the last iteration's on the same
target. See [USAGE.md](../USAGE.md).

The call returns `{ results, instances, roles_by_instance }`. Each `results` entry is
`{ instance, role, findings, tickets_examined }`, with `findings: null` for a role that returned
nothing twice. That return IS the in-depth kind's report. It cannot fall short as a kind, because the
barrier resolves every role before the call returns. A null role is a missing role, recorded in that
instance's `roles_missing`, and it is not a kind that failed to report.

**If the `Workflow` tool is absent from your tool list**, the in-depth kind cannot run at all. Do not
fall back to Agent-tool spawns of `in-depth-review`, because that is the nesting the defect lives in.
Treat it as row 0's no-fan-out abort.

## Step 1: the gh-style sub-agent

Launched only when `<ACTIVE_GH_STYLE>` is true, by `subagent_type: pr-review-finder-ghstyle`, which
pins `opus` at `medium`. Pass no `model` and no `effort`. gh-style-review has no roles, so it is rerun
as a whole unit or skipped entirely. See [PROMPT-GH-STYLE.md](../PROMPT-GH-STYLE.md) for the exact
prompt.

**If that `subagent_type` does not resolve** (the agent file has not been synced to
`~/.claude/agents/` yet, or was renamed), do not abort the iteration. Fall back to a plain Agent
call with `model: opus`, and note in the per-iteration summary that effort could not be pinned and
therefore inherited the session value.

## Step 1: the usage lines

On Claude the `usage-lines` hook writes them while the marker exists, and
[USAGE.md](../USAGE.md) is the method. The baseline paragraphs:

**Then check the usage lines landed, before anything else in this iteration.** The `usage-lines`
hook runs after every Bash call while the marker from Step 0 exists, and appends a line for each
stamped transcript that changed since its last pass, so the first Bash call after the workflow's
notification is where this iteration's lines land. Its `additionalContext` says how many it
appended. It also runs on the `Workflow` return, which is too early to see anything now that the
tool returns at launch. Read the log's tail and confirm one `usage kind=review-roles` line per role agent
dispatched. If the count is short, or the hook reported nothing, run the filter yourself over the
session's transcripts, where `<session>` is the directory holding this session's `.jsonl`:

```
jq -r -n -f ~/.claude/skills/review-and-fix/usage.jq \
  <session>/subagents/agent-*.jsonl \
  <session>/subagents/workflows/*/agent-*.jsonl
```

Keep the lines whose stamp carries this iteration's `tag` and whose `id=` the log does not already
hold, and append them to `run_log_path`. The gh-style and scorer lines arrive this way too, because
those agents finish after the workflow returns, so the hook catches them on the next iteration's
return and the last iteration's on nothing. Run the filter once more at the Final Report for those.
The rates and the filter's rules are in [USAGE.md](../USAGE.md), and the command is here because two
of three logged runs skipped it and wrote a token total from the Workflow tool's return instead, one
of them saying it had no rates to price with. A token total is not this line. It carries no
per-agent stamp and no price, so nothing downstream can read it. One line per agent, each
naming its kind, instance, role, attempt, model, turn count, token sums, and a priced estimate. This
is a record of what the fan-out just cost, taken at the moment the cost is knowable and before the
fix phase spends anything, so an interrupted run still has it. The per-iteration summary rolls these
lines up and never replaces them.

## Step 1: collecting the gh-style result

The give-up bound and the protocol AGGREGATING.md's collection rules point at, as the baseline
gives them:

**The gh-style instance is the one Agent-tool sub-agent left, and it is what the async protocol
below is for.** Classify it as *reported* or *missing* (nothing returned, errored, unparseable output
that is not the no-fanout sentinel, or never notified before the give-up bound), and record a miss
in `reviewers_missing` under the gh-style kind. The in-depth kind never appears in
`reviewers_missing`, because the barrier cannot fail to return. It reports its holes per role instead.

The gh-style result arrives in the sub-agent's own final text, on a later turn than the launch,
never in the Agent tool's launch result. Record its `agentId` at launch, then take turns and harvest
each `<task-notification>`, matching its `<task-id>` to that `agentId`. Keep taking turns until it
is accounted for, OR until THREE CONSECUTIVE
COLLECTING TURNS have brought zero new arrivals. A collecting turn is ONE substantive tool call
naming the sub-agent it checked on, so re-read the diff for a sub-agent you are still waiting on.
Three repeats of the same no-op are not three turns.
Do NOT start the zero-arrival counter until you have taken at least as many collecting turns as you
launched sub-agents, with a floor of five, whether or not anything has arrived. The three zero-arrival
turns are counted FRESH from the moment the counter arms, so turns taken before arming never count
toward them. Sub-agents take minutes, not seconds, so a counter armed at launch measures your own
polling speed rather than a failure. If you reach the bound and have not yet re-armed the counter,
re-arm it EXACTLY ONCE and keep collecting. After that, honor the bound. If you have no other work,
re-read the diff for a sub-agent you are still waiting on. Never end your turn with a recorded
`agentId` unaccounted for unless the give-up bound's single re-arm has already been used and you are
recording it in `reviewers_missing` on that same turn. If you stop while one is outstanding you will
not receive it at all. A notification that arrives after the bound is still
that sub-agent's report. Fold it into the pool and remove it from `reviewers_missing`. The
accounting is final only when you emit your report. A sub-agent that reported, but whose returned
text is empty, has reported nothing, whatever it may have sent over any other channel.

## Step 1: the scorer, AGGREGATING.md step 4

The baseline spawn paragraph and ladder rung 2. Collect the scorer with the same protocol as the
gh-style result above.

   Spawn `subagent_type: review-scorer` and pass no `model` override, so its agent file stays the
   source of truth for its tier. Begin its prompt with the stamp
   `<!-- review-scorer batch=<B> tag=iter<N> target=<TARGET_ARG> -->`, one line, so the usage
   accounting in [USAGE.md](../USAGE.md) can find its transcript. Then give it, per finding: the
   finding's identifier, `title`,
   `description`, `suggested_fix`, `severity`, `role_agreement`, `cross_instance_agreement`,
   **`citation_verified`**, the diff for its lines, and the paths of any AGENTS.md or CLAUDE.md a
   reviewer cited for it. Name the rubric's path in the prompt, which is
   `~/.claude/skills/in-depth-review/SCORING.md`.

   2. Nothing came back at all. Nudge it once with `SendMessage`, asking it to finalize with
      whatever it genuinely has.

## Step 2: resolving a reviewer before `t_fix`

On Claude: "Resolve one by `SendMessage`, asking it to finalize with only what it genuinely
received, or by `TaskStop` when a later full rerun supersedes it." The liveness check, as the
baseline gives it:

Spawned reviewer agents do not show up in the session's task list. To see whether one is alive,
`find` its transcript under the session's `subagents` directory with `-mmin`, or `wc -c` its
`tasks/<id>.output`. Never `Read` or `tail` that file, which overflows context. Rising bytes prove
it is alive, and identical repeated increments do not prove a poll loop, so nudge before stopping.
Stopping discards whatever roles had already finished inside it.

## Step 4: the last usage pass and the marker delete

Before the Spend block, run the usage filter from Step 3 one last time and append the lines the
hook could not have seen, the final iteration's gh-style and scorer, skipping any `id=` already in
the log. Append the report to `run_log_path`, then delete the marker:

```
rm -f ~/.melvin/config/logs/review-and-fix/.active-<session-id> ~/.melvin/config/logs/review-and-fix/.active-<session-id>.seen
```

## Final Report: the Spend block

Claude writes the Spend section FINAL-REPORT.md gives, priced per [USAGE.md](../USAGE.md).

## Why the Agent-tool abort precedes the Jira preflight

The baseline RATIONALE.md section behind Step 0 item 4's ordering, in Claude's terms. RATIONALE.md
holds the neutral copy under "Why the fan-out abort precedes the Jira preflight".

The preflight asks the user a question that a context with no `Agent` tool cannot usefully answer.
Offering someone the choice to authenticate a Jira reader, when nothing downstream can run either
way, spends their attention for nothing. So the tool check goes first, and the abort ends the run
before the question is asked.

## Constraints on Claude

The baseline wording of the two bullets SKILL.md's Constraints neutralized:

- **The two reviewer kinds are dispatched differently, and the asymmetry is the point.** The
  in-depth roles run inside the `review-roles` workflow, two instances behind one barrier, and come
  back unscored so this orchestrator scores each unique finding once after the merge.
  `gh-style-review` runs as one Agent-tool sub-agent with `--raw` and scores its own findings,
  because exactly one instance runs and it spawns nothing. Do not unify these. The dispatch follows
  the multiplicity, and the nesting that the workflow replaced is the one that lost role results.
- **Ask before acting on ambiguous findings**, with `AskUserQuestion`.

Every other ask in the shared pages is `AskUserQuestion` on Claude.

## Moved to the Claude workflow

The `Workflow` call Step 1 makes on Claude.

```
Workflow({
  name: 'review-roles',
  args: {
    target: '<TARGET_ARG>',
    mode: '<pr | branch>',
    instances: 2,
    active_roles: <ACTIVE_ROLES>,
    instance_roles: { '2': <INSTANCE_2_ROLES> },   // with --ab-model, iteration 1 passes <ACTIVE_ROLES>
    instance_models: { '2': '<AB_MODEL>' },   // iteration 1 with --ab-model only, else omit
    role_prompts: { '<n>': '<contents of that role file>', ... },
    common_fragment: '<contents of _common-fragment.md>',
    skip_ticket: <SKIP_TICKET>,
    tag: 'iter<N>',
    examined: '<contents of the examined file>',   // iteration 2 on, when the file is non-empty
  },
})
```
