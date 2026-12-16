# Work On: preflight, ground truth and validation (Steps 0 to 2)

Part of [SKILL.md](SKILL.md). The rules here hold on every agent. Where a step needs an agent
mechanism, such as entering the worktree, the tool search or the Step 2 batch, your references page
names the call.

## Assume nothing

This is the rule the rest of the skill serves. A validation phase that accepts the ticket's
framing has done nothing, because the framing is the thing most likely to be stale.

**This whole section governs Steps 1 through 4, so a `--no-assess` run has nothing for it to govern.**
The three rules below are not relaxed on that path, they are unreachable, and the difference matters
for how the run talks afterwards. A `--no-assess` run accepts the ticket's framing wholesale, which is the
thing the paragraph above calls doing nothing. So it may never report a claim as checked, may never
say a bug reproduces, and may never say one does not. Every claim in the ticket is unverified for the
whole run, and "Argument" requires the announcement to say so.

- Every factual claim in the ticket gets checked one at a time against the tree at HEAD. A
  claim you cannot land on a `file:line` is unverified, and unverified is reported as
  unverified, never as true.
- "The code looks like it would do X" is not evidence. Evidence is a path, a line number, a
  test that fails, a commit sha, a PR number, a Datadog query with its result.
- Absence of evidence gets stated as absence. If nobody could find the reported behavior, the
  finding is "could not reproduce, here is where I looked", not "the ticket is wrong".

## Earn every question

Asking is the fallback, not the first move. A question whose answer is sitting in the repo wastes
a round trip and tells the user you did not look, and once that happens they stop trusting that
the questions you do ask are worth their attention.

**Go find it first.** In rough order of how often it works:

| Question shape | Where the answer already is |
|---|---|
| Where is X, does Y exist, is Z still called | `rg`, `git --no-pager grep`, read the file |
| Why is it written this way, when did it change | `git blame`, `git log -S '<symbol>'`, `git log -p <path>` |
| What did the author actually mean | The ticket's own comment thread. Read all of it. |
| Has someone already done this | `gh pr list --search`, the merged and open PRs from Step 1 |
| What does this default to | Read the config, the schema, the flag definition |
| Does this really happen in production, how often | A Datadog probe subagent |
| Do users actually hit this path, how many | An Amplitude probe subagent |
| How many rows, accounts, or records are affected | A query skill if one works, else the user, per [DB-QUERIES.md](DB-QUERIES.md) |
| Is this bug or security issue worth fixing at all | The triage agents in Step 2, then a priority call to the user |

**On a flag run the last four rows have no producer, and the ban below still holds.** The Datadog
probe, the Amplitude probe, the warehouse handoff, and the triage agents all live in Steps 2 and 3.
That does not promote their questions to askable. It means the question does not get asked and does
not get answered either, so whatever it would have settled stays unsettled for the whole run and gets
reported that way. The first five rows are unaffected, since `rg`, `git`, the ticket's own comment
thread, and the config are all still right there, and Step 6 leans on them harder than usual because
nothing else looked at the code first. Row 4 is the mixed one. Its Step 1 half is gone, so
"has someone already done this" falls back to running `gh pr list --search` yourself, and that keeps
the question off the user where the ban below already puts it.

**These are never questions for the user.** Each one is a search you skipped:

- "Where is the tax calculation?" / "Does `applyTax` still exist?" / "Is this function used?"
- "What does `BILLING_RETRY_LIMIT` default to?"
- "Why does this branch check for null twice?"
- "Is anyone working on this already?"
- "Does this error actually fire in prod?" / "How many users are affected?"

**These are legitimately for the user**, because nothing in the repo can answer them:

- A product or intent decision. "Should this apply to trial accounts too?"
- A scope or priority call. "The batch path has the same bug. In scope, or a separate ticket?"
- Context that only exists in someone's head or a meeting.
- A judgement between two approaches where both work and the trade-off is a preference.
- A contested finding where the skeptics split and the evidence genuinely does not settle it.

**A warehouse number is never a question in prose.** Try a query skill first, and if none works it
becomes a file of numbered queries and one absolute path. Never a paragraph asking the user to go look
something up. [DB-QUERIES.md](DB-QUERIES.md) has the skill check, the two rules every query obeys, the
file format, and the follow-up protocol that keeps the request from getting lost.

### Datadog and Amplitude go to subagents

**Never query either one from the main thread, and never from a code lens.** Dispatch a probe per
source and run them concurrently, in one message.

**A flag run dispatches neither probe, and the prohibition outlives them.** The dispatch instruction
belongs to Step 2 and the flags that gate it belong to Step 1, so under `--no-assess` there is nothing to
launch. The first sentence above is not conditional on that. It bans querying Datadog or Amplitude
from the main thread, and a run with no probes must read that as "no telemetry read happens" rather
than as "the main thread may do it itself now". A production claim in the ticket therefore stays
unmeasured for the whole run.

Three reasons this is not optional:

- **Discovery is per-source, not per-caller.** Both servers want a discovery sequence before the
  first query, Datadog for its skill guides and Amplitude to find real event names. Anything that
  queries directly pays that again. Seven lenses each doing it is seven redundant sequences for one
  answer.
- **Raw telemetry does not belong in a reasoning context.** Log lines, event rows, and chart
  payloads are large and almost entirely noise. A probe reads them and returns numbers, so the
  volume stays inside the subagent that needed it.
- **The two sources are independent, so they overlap for free.** Datadog answers "does this happen"
  while Amplitude answers "to how many". Neither needs the other's output, and neither needs the
  code lenses.

**Use the briefs in `~/.melvin/config/shared_config/.agents/workflows/work-on-validate/telemetry/`, one file per probe.** They are the neutral copy of the batch's `TELEMETRY` briefs.
Both paths dispatch the same text, the workflow as two more entries in its parallel Investigate
batch, the inline path as two concurrent delegated sub-agents.

A brief on its own is not the whole prompt. The workflow pairs each one with three more things, and
the inline path has to supply all three itself or the probe comes back unusable:

- **`telemetryRules()`**, which carries the never-paste-raw-rows rule, the ground-every-number rule,
  the `verdict_critical` calibration, and the rule that a warehouse question goes back as SQL rather
  than being queried in place.
- **The context block** you gathered in Step 1, since the briefs reference `repo.missing_commits`,
  and `merged_prs` by name.
- **`TELEMETRY_SCHEMA`** as the output shape. This is the one people drop, and dropping it is the
  worst of the three, because `available` and `unavailable_reason` live there. Without them a probe
  has no way to say it could not reach its source, and an unreachable source silently reads as
  "found nothing".

**Only launch a probe with something to ask.** Datadog when the ticket asserts something about
production, such as an error occurring, a rate, or a regression. Amplitude when it asserts something
about users, such as how many are affected, a segment, or a funnel. Both off for a refactor or an
internal cleanup, which is the common case. A probe with nothing to ask burns a discovery sequence
and returns nothing. **A `bug` or `security` kind, decided in Step 1, turns Datadog on regardless
of what the ticket asserts**, and turns Amplitude on too when the path is user-facing. This is the
one case where the flags are not set from the ticket's own claims, because the triage pass makes a
production claim the ticket never made. It asks whether anybody is actually affected, and that
question has exactly one honest source. Without the flags the triage block comes back unmeasured
on the tickets it exists for, and an unmeasured impact reads as a small one.

**A probe that cannot reach its source reports that**, and every production claim in the ticket
stays unverified. Carry that into Step 4 and into the rewritten ticket. Unchecked is not the same as
false, and the usual cause is an unauthenticated MCP, which the user can fix.

One thing a probe finds that nothing else can: **the shape of the signal over time.** If the error
rate dropped to zero on the day a PR in `HEAD..origin/<default>` merged, the ticket is superseded
and no amount of reading the code at HEAD would have told you, because the code at HEAD is already
fixed. The Datadog brief asks for that correlation explicitly.

## Step 0: Preflight

**1. Resolve the ticket key.** **Strip the modifier flags first**, per "Argument", and record the
mode. The flags are `--no-assess`, `--fast`, `--assess`, `--review-limit`, `--ab-model` and `--full`, they may sit anywhere
in the argument, and what is left after removing them is the key. `--review-limit` carries a value,
so strip its value with it per "Argument", whichever of the two spellings was used. A flag left in
place either fails the regex below or reads as a missing key, and both failures look like a
malformed invocation rather than a stripping bug. A `--review-limit` value left in place looks worst
of all, since a bare number passes neither check and reads as a mistyped key.

Then accept a bare key (`WMP-837`), a Jira URL
(`.../browse/WMP-837`), or the key embedded in the current branch name (`wmp-837-invoice-tax`).
Uppercase it. If the invocation carries no key and the branch name has none, ask for it and
stop until you have it. Never invent a key and never guess the project prefix.

**Announce the mode once, here, before anything else runs.** "Argument" says what the announcement
carries.

**Then validate it against `^[A-Z][A-Z0-9]+-[0-9]+$` and stop if it does not match.** This is the
same pattern `in-depth-review`'s ticket reviewer uses. It matters beyond catching a typo, because the
key becomes part of file paths (`<scratch>/work-on-<KEY>-queries.sql`) and of branch and commit
references on real commands. A branch name is set by whoever created the branch, not necessarily by
the person running this, so anything derived from it gets checked before it reaches a command line.
Ask for the key directly rather than trying to sanitize a branch name into one.

If the argument key and the branch-name key disagree, the argument wins and the current branch
does not match. Item 2 then opens a worktree for the argument's ticket rather than working it on
a branch named for a different one, which would poison the commit trail and the PR.

**2. Verify the repo and decide whether the current branch is the ticket's.**

```
git rev-parse --is-inside-work-tree
git rev-parse --abbrev-ref HEAD
```

Determine the default branch (`git remote show origin` and read the `HEAD branch` line; fall
back to `main`).

**The current branch matches when its name contains the key**, case-insensitively, anywhere in
the name, with no letter or digit right before it and no digit right after it. As a regex that is
`(?i)(?<![a-z0-9])<KEY>(?![0-9])`, so `GRO-12` matches `fix/gro-12-tax` and does not match
`gro-123-foo` or `xgro-12-foo`. A match means the run works here.

**No match, whatever the current branch is, means the run opens a worktree** with the
"Worktree preflight" below, as item 6b, once Jira access is confirmed and the ticket's summary can
name the branch. That covers the default branch, a detached HEAD, a branch named for another
ticket, and an unrelated feature branch. Item 3 then does not
run, since the dirty tree belongs to a checkout this run leaves alone. Step 1 onward runs in the
new worktree. `--assess` is the exception, and item 6b says why.

#### Worktree preflight

`take-over` runs this subsection too, by name, with its own target and base. Inputs are the
target branch and the base it starts from.

- **`work-on`'s target** is `<key-lower>-<summary-slug>`, such as
  `wmp-837-invoice-tax-double-add`, from the ticket key and a few words of its summary. Its base
  is `origin/<default>`.
- **`take-over`'s target** is the head branch of the PR it takes over. Its base is
  `origin/<target>`, which makes it a tracking target.

Run these in order, each `git` command alone.

1. `git fetch origin`.
2. **Create the local branch before calling `wt`.** `wt` reuses a local branch that already has
   the name and otherwise creates one from wherever HEAD is (`shared_config/config.zshrc`, the
   `wt` function). Creating it first is what puts the right commits under it.
   - `work-on`: `git branch <target> origin/<default>`.
   - A tracking target: `git branch --track <target> origin/<target>`.
3. **If `refs/heads/<target>` already exists, check it instead of creating it.** For `work-on`,
   reuse it as it is. For a tracking target, read its upstream with
   `git rev-parse --abbrev-ref <target>@{upstream}`. When that is not `origin/<target>`, fix it with
   `git branch --set-upstream-to=origin/<target> <target>`. Then run
   `git rev-list origin/<target>..<target>`. A non-empty list is commits that are neither the
   teammate's nor this run's. Stop, list them, and let the user decide, since pushing them would
   put them on someone else's PR.
4. **`wt <target>`.** On the first failure, ask the user to run `! wt <target>` themselves, and do
   not retry it. Do not reimplement `wt`, since the user keeps using it by hand.
5. **Move the whole session into the worktree**, using the path `git worktree list --porcelain`
   shows for `refs/heads/<target>`, the way your references page says. Everything after this item
   reads and writes there, the Step 2 lenses and Step 8's reviewers included. A move that reaches
   only the main thread's shell leaves those reading the original checkout. If the session cannot
   be moved into that path, stop and tell the user to relaunch the agent in it.
6. **Confirm** that `git rev-parse --show-toplevel` prints that path. A reused tracking target can
   still be behind `origin/<target>` here. `take-over`'s "Branch sync" fast-forwards it and checks
   the tip, so do not stop on that.

A new worktree starts clean, so Step 0's stash has nothing to take there and Step 7 has nothing to
pop.

**3. Working tree.** `git status --porcelain`. If it is dirty, ask whether to stash or to commit
first. Do not decide this silently, and do not offer to validate against a dirty tree. Every lens is
pinned to "the tree at HEAD", and nothing in the workflow's `args` describes uncommitted changes, so
a lens that happened to read one would be contradicting its own brief rather than honoring the
choice. Stash or commit makes the tree and HEAD agree, which is what the whole validation phase
assumes.

**Stash with `-u`, and record the stash's commit sha, not `stash@{0}`.**

```
git rev-parse -q --verify stash@{0}        # before: what was already on top, if anything
git stash push -u -m "work-on <KEY> preflight"
git rev-parse -q --verify stash@{0}        # after: must differ from before
```

**Compare the two shas and only record yours if they differ.** `git stash push` can create no entry at
all: it refuses on unmerged paths, and it prints "No local changes to save" when there is nothing it will
take. `git rev-parse stash@{0}` still resolves in that case, to whatever stash the user already had. Record
that and Step 7 will apply and then drop the user's unrelated work. If the shas match, no stash was
created: say so and treat the tree as still dirty rather than proceeding as if it were clean.

`-u` because `git status --porcelain` counts untracked files (`??`) as dirty, and a stash without `-u`
leaves them sitting in the tree. It can even create no stash entry at all when untracked files are the
only difference, so the run would believe it had cleaned the tree, every lens pinned to "the tree at
HEAD" could read a file nothing in `args` describes, and Step 7 would sweep those files into the ticket's
commits and push them.

The sha because `stash@{0}` is positional, not a handle. It means "top of the stack", so it is the same
thing a bare `git stash pop` takes, and any stash created later by the user, by Step 6, or by Step 8
shifts your entry to `stash@{1}` while `stash@{0}` now names someone else's. The sha survives any
reordering.

**If you stash, you own restoring it.** Tell the user in Step 9's report either that you popped it or that
it is still there and how to get it back. A run that stashes and never pops ends by handing the user a PR
while their own uncommitted work sits invisible in the stash stack, missing from the diff they are about
to review.

Pop it once the work is committed, which is after Step 7. Do not pop before then, since a conflict
against freshly written code is worse than a late restore. If the pop conflicts, stop and say so
rather than resolving it yourself. Those are the user's changes and they know what is in them.

**Pop it on every early exit too, not just the happy path.** Step 4 stops the run outright on an
invalid or superseded verdict, and that is the most common early exit there is. Steps 7 and 9 never
execute on that path, so the pop and the disclosure both have to happen wherever the run actually
ends. The rule is: no turn ends with work stashed and unmentioned. If you stashed and you are about
to stop for any reason, restore it first, or say plainly that it is still stashed and how to get it
back. Handing someone a dead-ticket verdict while their own changes sit invisible in the stash stack
is exactly the failure this paragraph exists to prevent.

**`--no-assess` and `--fast` lose that most common early exit and keep the rule.** Step 4 does not run, so
the dead-ticket ending cannot happen, and Step 4's own settlement block is unreachable. The endings
that remain are a Step 0 abort, a Step 6 that stops or hands back, a `--no-assess` run whose Step 8 aborts
twice, and an `open-pr` failure. Every one of them is a turn that ends, so every one of them settles
the stash and says so. Read "no turn ends with work stashed and unmentioned" as the whole rule and
the Step 4 sentence above as one example of it.

**`--assess` always ends early, so it always settles the stash.** It stops after Step 5 by design,
which means Step 7's pop never runs on that path. It still needs the stash, because Step 2's lenses
are pinned to the tree at HEAD exactly as they are on a full run, so a dirty tree still has to be
resolved at Step 0. The settlement happens at the `--assess` ending itself, alongside the report.
This is the one mode where the early exit is the normal outcome rather than a failure, and it is the
easiest place in the file to leave somebody's work stashed and never mention it.

Step 8 (`review-and-fix`) will ask the same question again if it finds a dirty tree, so resolving it
now avoids that interruption later. Step 7 commits everything anyway, so by Step 8 the tree is
normally clean regardless.

**4. `git fetch origin`.** Every "what changed since the ticket was filed" question in Step 1
reads remote refs. A stale `origin/<default>` makes the merged-PR analysis quietly wrong, which
is the single worst failure mode of this skill.

**5. Jira access.** Confirm a Jira reader AND writer is available before anything else, because
Step 5 is a write and discovering the block after validation wastes the whole phase.

- **Atlassian MCP (preferred).** Search for it (find the tools for `atlassian jira`). If the only
  tool exposed is an `authenticate` tool, it is connected but not authed. Get the `cloudId`
  once via `getAccessibleAtlassianResources` and reuse it for every later call. This path is
  preferred because it converts markdown for you. See [JIRA-FORMAT.md](JIRA-FORMAT.md).
- **`acli` (fallback).** `command -v acli`, then one lightweight authenticated read.

If neither is ready, ask the user to authenticate one, then re-check. Do not offer to proceed
without Jira. A run that cannot read the ticket has nothing to validate, and a run that cannot
write it silently drops Step 5.

**6. GitHub access.** Prefer a GitHub MCP when connected (find the tools for `github pull request`),
fall back to `gh`. If neither is available, say so and ask whether to continue with git-only
evidence. You can still diff `HEAD...origin/<default>` (three dots, as in Step 1), so merged-commit
analysis survives, but you lose PR numbers, PR discussion, and every open PR. That is a real gap in
the validation and the user should get to weigh it, not find out afterward.

**On a flag run, do not ask that question.** Everything it offers to trade away is Step 2 evidence a
`--no-assess` run was never going to gather, so putting it to the user asks them to weigh a loss the flag
already took. State that GitHub is unavailable in one line and carry on. Step 9 still needs `gh` to
open the PR, so say that too, since that consequence is real on this path and the validation gap is
not.

**Under `--assess`, ask it, and weight the answer higher than an unflagged run would.** That mode is
the one that wants this evidence most. The open PRs and the PR discussion are two of the four ways it
establishes a ticket is dead, and losing them bounds the verdict it can reach. Step 9 never runs here,
so the PR consequence named above does not apply and the validation gap is the whole of it.

**6b. Open the worktree when item 2 found no match.** Read the ticket's summary (one Jira read,
`fields: ["summary"]`), then run "Worktree preflight" with `work-on`'s target and base. Skip this
item when item 2 matched.

**Skip it under `--assess` too.** That mode builds nothing, so a branch, a worktree and the editor
window `wt` opens would all be side effects of a yes-or-no question. The run validates from the
current checkout instead, and when that checkout is not the default branch, say in one line that
the lenses read its HEAD. Item 3 runs as usual on that path.

**7. Warehouse access. Nothing to do here, deliberately.** This skill has no database connection of
its own. When a warehouse number is actually wanted, Step 3 checks whether a skill that runs SQL is
installed and falls back to asking the user. That check is deferred rather than done here because most
tickets need no warehouse query at all, so probing in Step 0 spends effort on the common case that
never uses it.

Note the scratch-file key now, though. Every file this run writes is keyed by ticket, and the query
handoff is `<scratch>/work-on-<KEY>-queries.sql`. See [DB-QUERIES.md](DB-QUERIES.md).

## Step 1: Ground truth

Collect this once here, not inside the workflow. Seven agents each re-fetching the same ticket is
six chances to read a different version of it, and the workflow's job is to reason, not to
gather.

**On a flag run this step reduces to two things**, the markdown ticket read and the repo
conventions. "Argument" has the full list of what is dropped and which step was its only consumer.
Read that before reading on, because most of this step is addressed to a Step 2 that will not run,
including the reason above.

**`--assess` runs this step in full**, since the validation phase it exists to run takes this step as
its whole input. Read the whole step on that path, including the reason above. The one artifact it
gathers and never uses is the raw `adf` rollback save, which belongs to a description rewrite
`--assess` does not perform.

**The ticket.** Read it twice, in two formats, for two different reasons. **On a flag run read it
once, in markdown only.** The `adf` half exists solely to make the rollback artifact for a
description rewrite that no longer happens.

- `responseContentFormat: "markdown"` with `fields: ["*all"]` plus `"comment"`. This is what
  you reason over. Comments matter as much as the description. A ticket is often corrected,
  narrowed, or quietly abandoned in its comment thread while the description still says the
  original thing.
- `responseContentFormat: "adf"`. Save the raw ADF to
  `<scratch>/work-on-<KEY>-original.adf.json` before any write happens. This is the rollback
  artifact for Step 5. Jira's history is not a convenient restore path, and a botched
  description rewrite on someone else's ticket is the kind of damage that is hard to undo from
  memory.

**The branch.**

**Key every scratch file by ticket.** `<scratch>/work-on-<KEY>-*` throughout, never a bare
`work-on-*`. Two runs in two repos, or one run after another, otherwise share these filenames, and the
second run silently reads the first run's merged-commit list into `args`. Every lens then reasons
about merged work from the wrong repository, which is the failure Step 0's `git fetch` note calls the
single worst one this skill has.

```
git rev-list --count origin/<default>..HEAD
git --no-pager log origin/<default>..HEAD --oneline > <scratch>/work-on-<KEY>-branch-commits.txt
```

**The merged work this branch does not have.** This is the reverse range and it is the one
people get backwards. `origin/<default>..HEAD` is your commits. `HEAD..origin/<default>` is
everything merged that you are missing, which is where a ticket goes stale.

```
git --no-pager log HEAD..origin/<default> --oneline > <scratch>/work-on-<KEY>-missing-commits.txt
git --no-pager diff --stat HEAD...origin/<default> > <scratch>/work-on-<KEY>-missing-stat.txt
```

Then map those commits to PRs so the workflow can read intent rather than infer it. Per commit
sha, `gh api repos/{owner}/{repo}/commits/<sha>/pulls`. If the list is long, resolve PRs only
for commits that touch files the ticket implicates, and **say in the Step 2 handoff how many
commits you skipped and why.** A cap nobody mentions reads as full coverage.

**The open PRs.**

```
gh pr list --state open --limit 100 --json number,title,url,headRefName,author,updatedAt,files > <scratch>/work-on-<KEY>-open-prs.json
```

Keep the ones whose `files` intersect the paths the ticket implicates, plus any whose title or
branch name carries the ticket key. Carry `author` through to `args`, because Step 4's superseded path
has to name it. An open PR that already does the work is the second most common reason a ticket is
dead.

**If the list comes back at the limit, say so in a `coverage_notes` entry.** A truncated sweep and a
repo with no overlapping PR look identical from the result, and the wrong reading produces a `valid`
verdict on work somebody else is already doing. Count the returned PRs, and when the count equals the
limit, either raise it and re-run or record what you could not see. This is the same rule the
merged-commit cap above follows, and it applies here for the same reason.

**The related tickets.** The tracker is the one source the code cannot show you. A duplicate somebody
filed last month, a follow-up already carved out of this ticket, or a sibling that shipped the fix under
another key are all invisible to every other lens here.

Two halves, and the first is free.

**Linked tickets cost nothing.** The ticket fetch above already uses `fields: ["*all"]`, so
`issuelinks` and `parent` are in the payload you have. Read them. Each link carries a type
(`duplicates`, `blocks`, `relates to`) and that type is somebody's deliberate judgement, which makes it
the strongest signal in this whole block. `parent` gives you the epic, whose other children are the
most likely place for an overlapping ticket to be sitting.

**Then search, because most related tickets were never linked.** One JQL, scoped to the project:

```
project = <PROJ> AND key != <KEY>
  AND (statusCategory != Done OR resolutiondate >= -90d)
  AND text ~ "<terms>"
ORDER BY updated DESC
```

Take `<terms>` from the ticket's own summary and the paths it implicates, not from its whole
description. Cap at 50. Closed tickets are included within 90 days because "already shipped under
another key" is a real and common cause of a dead ticket, and excluding Done would hide exactly that.
Older than that and a resolved ticket is history rather than a duplicate.

Screen the results here, in the main thread, against each summary. Drop the obvious misses rather than
passing 50 rows into `args` for seven lenses to each re-read.

Write the survivors to `<scratch>/work-on-<KEY>-related-tickets.json` and pass them as
`related_tickets`. Every entry carries `key`, `summary`, `status`, `resolution`, `resolutiondate`,
`assignee`, `url`, and **`relation`**: the Jira link type when a person linked it, or `"search"` when
only the query found it. **Do not flatten those two into one field.** A `duplicates` link and a shared
word are wildly different evidence, and the `ticket-overlap` lens is told to weight them apart.

**If the search hits the cap or cannot run, say so in `coverage_notes`.** This is the same rule the
merged-commit and open-PR blocks above follow. An empty `related_tickets` has to mean "looked, found
nothing", because a lens reading an empty array otherwise concludes the tracker is clear when nobody
actually asked it.

**Repo conventions.** Read the root `AGENTS.md` / `CLAUDE.md` and the nearest sub-project one.
Step 6 writes code and Step 8 reviews it against these, so load them before either.

**Decide what kind of ticket this is.** You have read it and nothing downstream has, so this call is
yours, exactly like the telemetry flags below. The ticket fetch already used `fields: ["*all"]`, so
`issuetype`, `labels`, `components`, and `priority` are in the payload you have. Read those and the
description, then record `{ kind, kind_because }` where `kind` is `bug`, `security`, or `other`.
Step 2 passes it to the workflow as `args.kind` or dispatches the triage agents directly on the
inline path.

Judge it, do not read it off one field. Bugs get filed as Tasks and Stories constantly, and a scanner
finding pasted into a Story with no label is exactly the ticket where this matters most. A `security`
kind is anything about authorization, authentication, tokens, secrets, tenant isolation, or data
exposure, however it was filed.

**A ticket that qualifies as both takes `security`.** The two mistakes are not symmetric.
`exploit-realism` is the one assessment nothing else supplies. A security issue labelled `bug`
loses it silently, and the `triage` block still looks complete, because `fix-cost` runs either
way. A bug labelled `security` gets `exploit-realism` instead of `reachability`, and it reports
that no attacker model applies. That is a cheap and visible wrong answer, not a missing one. The
gate pass weighs findings by this same asymmetry when deciding which ones get skeptics, so this
rule is consistent with the rest of the design rather than a new principle.

**In doubt between a `bug` and `other`, record `bug`.** Two extra agents is cheap. A skipped
assessment is silent, and silence here reads as "nobody thought this was worth checking".

**Say which kind you chose in the Step 2 handoff**, with the reason. An `other` on an obvious bug is
the failure mode, and it is invisible unless the choice is stated.

**Decide which telemetry probes to launch.** You have read the ticket and nothing downstream has,
so this call is yours. Datadog on when the ticket asserts something about production behavior.
Amplitude on when it asserts something about users. Both off for a refactor or internal cleanup.
A `bug` or `security` kind from the kind decision above overrides that. Datadog goes on
regardless of what the ticket asserts. Amplitude goes on too when the path is user-facing. The
triage pass makes a production claim the ticket never made, so the flags cannot come from the
ticket's own claims alone. See "Datadog and Amplitude go to subagents" above for the full
reasoning. Record it as
`{ datadog: bool, amplitude: bool }`. Step 2 passes it to the workflow as `args.telemetry` or
dispatches the probes directly on the inline path.

## Step 2: Validate

**Skipped entirely by `--no-assess` and `--fast`.** Not reduced, not run inline, not collapsed to a single
reader. Nothing in this step happens and nothing downstream receives its output. Go to Step 5. See
"Argument".

The one thing a workflow buys here is resistance to anchoring. A single reader reads the ticket,
absorbs the ticket's view of the problem, and then goes looking for support, and it finds some,
because it stopped looking where things fit. Seven lenses each pinned to one question and blind to
each other cannot converge that way. When six say the problem is real and the seventh finds the
open PR that already fixed it, that disagreement is the finding.

That is worth real money on a wide ticket and worth nothing on a narrow one.

**Do it inline, in the main thread, when the surface is small.** All of:

- the branch is behind by a handful of commits, not hundreds
- no open PR touches the paths the ticket implicates
- no related ticket looks like a duplicate or a carve-out
- the ticket makes a few checkable claims rather than a page of them
- one or two files are implicated

Then investigate directly. Read the code, read the missing commits, read the ticket's comments, read
the related tickets Step 1 found. Ask as you go. This is the common case for a small bug and the
workflow would be ceremony.

**Telemetry still goes to subagents on this path.** Skipping the workflow does not mean querying
Datadog or Amplitude yourself. If the Step 1 flags turned either on, delegate those probes at
the same time, in one turn, so they run concurrently with your own reading, using the briefs
in `~/.melvin/config/shared_config/.agents/workflows/work-on-validate/telemetry/`. Their digests come back while you are still
in the code, which is the point.

**Triage goes to subagents on this path too.** If Step 1 recorded a `bug` or `security` kind,
dispatch the triage agents in one message, alongside the telemetry probes, using the brief of each
agent in the `TRIAGE` list of `~/.melvin/config/shared_config/.agents/workflows/work-on-validate/constants.json`
whose `kinds` holds that kind. The brief is `triage/<key>.md` in that folder. A brief is not the
whole prompt. Pair each one with `triageRules()`, which is that folder's `triage-rules.md`, the
context block including its `<<<UNTRUSTED_INPUT_BEGIN>>>` and `<<<UNTRUSTED_INPUT_END>>>` markers,
and `TRIAGE_SCHEMA` from its `schemas.json`. Dropping the schema is the worst of the three, because
`gate_critical` lives there and without it nothing separates an argument against the work from an
argument for it.

**Keep the cost agent blind to the impact answer, and the impact agent blind to the cost.** On this
path you are holding both, which makes it your job not to leak either. Dispatching them in one message
is what enforces it.

**You have no skeptics here, so say so.** The workflow path attacks every dismissal before it reaches
a verdict. Inline, nothing does. A `worth_fixing` of `no` from this path is a dismissal nobody tested,
and it goes to Step 4 marked that way, as a coverage gap. Presenting it as settled would be the silent
degradation this skill refuses everywhere else.

**Run the workflow when the surface is real.** Any of: the branch is far behind, several open PRs
overlap, the ticket makes many claims, the blast radius spans services, several related tickets
suggest scope has already moved out of this one, or the inline pass has already turned up two findings
that contradict each other.

[VALIDATION.md](VALIDATION.md) and the batch data in `~/.melvin/config/shared_config/.agents/workflows/work-on-validate/` have the seven lens
prompts, the two telemetry probe briefs, the three triage briefs, and the schemas. It runs once, not in a loop. Seven lenses,
whichever telemetry probes Step 1 enabled, and the triage agents on a bug or security ticket all go
out in one parallel batch, then skeptics attack any finding that could flip the verdict, then one
synthesizer produces the verdict. Pass the Step 1 artifacts via `args` so no agent re-fetches,
including `kind` and `kind_because` from the classification above, `telemetry` with the probe flags,
and `related_tickets` with the tracker results.

**Check that you can run the `work-on-validate` batch before routing a wide ticket to it.** Your
references page names the call and the contexts that lack it, and a sub-agent typically cannot run
it at all. If you cannot, fan out with concurrent delegated sub-agents instead: one per lens, each
getting its lens `ask` plus `rules()`, the context block, and `FINDING_SCHEMA`, then do the refute
and synthesize passes the same way. That is what the sibling review skills do, and it costs the run
only the script's bookkeeping, not its structure. A denied run takes the same fallback. On an agent
with the `deny-review-in-workflow` hook, a batch whose script body names a fan-out review skill is
denied, so a script that mentions one by name never runs. Fan out with concurrent delegated
sub-agents instead. Never edit the ticket text down to get a call through, because the lenses
reason over exactly that text.
The loss runs the other way too. Nothing that fans out into sub-agents may run inside a batch, and
Step 2's lenses are safe there precisely because each is a leaf that spawns nothing.

What it must not collapse to is the inline single-reader pass. The inline path is chosen for a
*small* surface, so falling back to it on a wide ticket is the anchored single-reader read that this
whole phase exists to prevent, and it would be silent about having done so. Say which path you took
and why.

Either way the output is the same shape and Step 4 reads it identically: a verdict, evidence with
locators, the questions investigation could not settle, and on a bug or security ticket the triage
block, with whatever the path could not establish named as a coverage gap.

