---
name: in-depth-review
description: >
  Performs one in-depth, multi-perspective code review of a pull request or commit range using
  up to eleven specialized parallel reviewer roles (AGENTS.md compliance, bug scan, git history,
  prior PR feedback, in-file comments, database, OWASP security, error handling, test coverage,
  ticket-intent compliance, motivation delivery). Scores findings for
  confidence, filters, and deduplicates. Never writes to GitHub. Use for "in-depth review", "deep
  review", "thorough review", or "code review without fixing" -- standalone or as a building
  block for `pr-review` and `review-and-fix`.
---

Before acting, read the page for your agent in ~/.melvin/config/shared_config/.agents/agent-tools/ (claude-code.md, codex.md or gemini-cli.md) for how to carry out the verbs below.

# In-Depth Review

This skill performs ONE complete review pass over a target scope (a PR or a commit range)
using eight to eleven specialized reviewer roles, then scores, filters, and deduplicates findings. It
returns the result. It does NOT post anywhere, fix anything, or loop.

The multi-role specialization gives **cross-domain coverage** (style/standards, raw bugs, history,
prior PR feedback, in-file guidance, DB, security, error handling, tests, ticket intent). Within-role
triangulation (running the same role multiple times) is the **caller's** responsibility, not
this skill's. `pr-review` runs every role twice through the `review-roles` workflow, and
`review-and-fix` runs a full instance plus a narrow second one, both through the same workflow.

**Per-agent pages.** Steps 1 and 2 name a verb and leave the mechanism (the batch launch, role
agent types, tiers, scorer collection) to `references/<your agent>.md`, where the agent is
`claude-code`, `codex` or `gemini-cli`. Read it before Step 1. Each step names the other pages it reads.

## Argument

Accepts a positional arg plus optional modifier flags (`--raw`, `--skip-ticket`, `--roles`), in any order. Auto-detects mode from the positional arg:

- **PR mode** — arg looks like `123`, `#123`, or a GitHub PR URL. Diff source = `gh pr diff`.
  Prerequisites: open PR (draft PRs are accepted) + `gh` authenticated.
- **Branch mode** — arg is a git revision range (e.g. `origin/main..HEAD`, `HEAD~5..HEAD`).
  Diff source = `git diff` from the merge base (see Step 0 note on two-dot vs three-dot). No PR
  required.

If no arg is supplied: default to branch mode with range `origin/<default-branch>..HEAD`
(default branch detected via `git remote show origin | grep 'HEAD branch' | awk '{print $NF}'`,
fallback `main`).

### Modifier flags

- `--raw` — skip the internal `< 70` confidence filter. Return ALL scored findings (0–100).
  A caller that wants to apply its own threshold to scores this skill produced passes this flag.
  The multi-instance orchestrators no longer invoke this skill at all. They drive the same
  `review-roles` workflow directly and score after their own merge, so this flag is for a user or
  a tool that wants this skill's scores without its filter.
- `--skip-ticket` — disable Reviewer Role #10 (ticket intent compliance). By default that
  role runs: it reads the Jira tickets referenced by the change and checks the code against
  them. Pass this to skip all ticket reading (no `acli` / Datadog calls, no related prompts).
  The orchestrators forward this flag from their own `--skip-ticket`.
- `--roles <csv>` — run ONLY the listed roles instead of all of them. Accepts role numbers
  (`1`..`11`) and/or their category names, comma-separated, e.g. `--roles 1,5` or
  `--roles "AGENTS.md,comment guidance"`. The number/name mapping is the table in Step 1.
  When the flag is **absent, all roles run** (the normal, complete review), so this flag is
  purely additive and existing callers are unaffected. It exists for iterative callers
  (`review-and-fix`) that rerun only the reviewers that were productive in the previous
  iteration. `--skip-ticket` still wins: it removes Role #10 from whatever set `--roles`
  selects. If `--roles` resolves to an empty set, abort with a clear reason (a caller bug).

Example invocations:

```
/in-depth-review 1234              # PR mode, default filter (>= 70)
/in-depth-review #1234 --raw       # PR mode, no filter (return all scored)
/in-depth-review 1234 --skip-ticket # PR mode, skip the ticket-intent role
/in-depth-review origin/main..HEAD # branch mode, default filter
/in-depth-review origin/main..HEAD --raw --roles 1,5  # only AGENTS.md + comment roles
/in-depth-review                   # branch mode, range = origin/<default-branch>..HEAD
```

## GitHub side-effect policy

**This skill never writes to GitHub.** Forbidden: `gh pr comment`, `gh pr review`,
`gh pr edit`, `gh pr close`, `gh pr merge`, `gh issue create`, `gh issue comment`, or any
other write command — even transitively through other skills.

Permitted read-only `gh` calls: `gh pr list`, `gh pr view`, `gh pr diff`, `gh search pulls`,
`gh search issues`.

If a sub-agent appears about to issue any write command, abort and surface the attempt to the
caller.

## Working-tree side-effect policy

This is a SECOND policy, not a restatement of the one above, and it is the one that has been
broken. "Read-only" has been read as "read-only with respect to GitHub" by the reviewer agents,
and the local tree went unnamed.

**This skill and every role it spawns leave the working tree alone.** Forbidden:
`git checkout -- <path>`, `git checkout .`, `git restore`, `git reset --hard`, `git clean`, `rm`,
`git push`, and any edit, creation, or deletion of a file. This holds however the skill was
invoked, and it holds hardest when it runs as a sub-agent, because then one checkout is shared
with the orchestrator and with every other reviewer in that run.

Two runs lost work before this policy was written down. One discarded a user's uncommitted edits
with no stash entry to recover from. Another reverted a file mid-review, and concurrent roles read
the reverted state and reported on it.

**A negative control is not this skill's to run.** Reverting a fix to watch its test fail is a
good check, and it needs the tree, which a reviewer does not own. Report the finding and say a
negative control would confirm it. The caller owns the tree and can run one.

To read content at another revision, use `git show <ref>:<path>`. It writes nothing, so it is
always the right way to see a pre-change state.

If a sub-agent appears about to change tracked content, abort and surface the attempt to the
caller, the same way you would for a GitHub write.

## GitHub access (GitHub MCP with `gh` fallback)

Every GitHub call below is written as a `gh` command for reference. **Prefer the GitHub MCP
server when it is connected; use the `gh` command only as a fallback when no GitHub MCP is
available (or its tools don't cover the call).** Find the tools for "github pull request" and
call the operation matching the `gh` call:

| `gh` call used here | GitHub MCP equivalent (confirm the exact name when you find the tools) |
|---|---|
| `gh pr view <N> --json …` | get pull request (metadata, title/body/baseRefName/commits) |
| `gh pr diff <N>` | get pull request diff |
| `gh pr diff <N> --name-only` | get pull request files (changed files) |
| `gh pr list --search …` | list / search pull requests |
| `gh pr view <N> --comments` | get pull request review comments + issue comments |

Prefer the GitHub MCP when connected; fall back to `gh` only when no MCP is available. Both
paths are **read-only** here. Read calls map to read tools, so the "never writes to GitHub"
constraint is unchanged. If NEITHER a GitHub MCP nor `gh` is available, PR mode cannot proceed:
abort Step 0 with that reason. Local `git` calls (`git diff`, `git log`, `git blame`,
`git rev-list`) need no `gh` and are unaffected. Branch mode works without GitHub entirely.

## Fan-out prerequisite

**This skill requires two capabilities, and aborts without either.** Running the `review-roles`
batch runs the reviewer roles in Step 1. Delegating to agents runs the scorers in Step 2. Check for
both before Step 1. Your agent's references page names the tool behind each one. When the batch
cannot run, dispatch nothing and emit Step 1's `REVIEW_UNAVAILABLE_NO_FANOUT` abort. When
delegation is missing, the roles could run but nothing could score them, so abort the same way
rather than returning unscored findings as a review.

A sub-agent context is the usual cause. A sub-agent typically cannot run a batch, and an agent
inside a batch can do neither. The fix is to re-run this skill from the main thread, where both are
present. This is a fact about the context, not about the target scope, so the re-run needs no
change to the argument. Do not fall back to delegating the roles one by one when the batch cannot
run. That nesting is the dispatch that lost role results, and it is why the workflow exists.

## Step 0: Resolve scope

1. Parse the argument. First split it on whitespace into tokens; classify each token, then apply mode detection to the lone non-flag token:
   - Matches `^#?[0-9]+$` or a GitHub PR URL -> **PR mode**; `<PR>` = the number.
   - Matches `^--raw$` -> flag (defer until Step 4).
   - Matches `^--skip-ticket$` -> flag; when set, Role #10 is omitted in Step 1.
   - Matches `^--roles$` (followed by its value) or `^--roles=...$` -> flag; parse the
     comma-separated value into `<ROLE_SET>` (role numbers 1..11 and/or category names via
     the Step 1 table). When the flag is absent, `<ROLE_SET>` = all roles. `--skip-ticket`
     removes Role #10 from `<ROLE_SET>` here, since that needs no diff data.
     **Do NOT evaluate the conditional gates (#6, #7) in Step 0, and do not run the
     empty-`<ROLE_SET>` abort check here.** Those gates read the changed-file list, which Step 0
     only records as `<FILES_COMMAND>` without running. Step 1 fetches the file list once,
     evaluates all three gates, narrows `<ROLE_SET>` further, and owns the abort. Step 0 records
     the caller's selection. Step 1 finalizes it.
   - Anything else -> **branch mode**; `<RANGE>` = the arg.
   - If no positional arg: branch mode with `<RANGE>` = `origin/<default-branch>..HEAD`.

2. **PR mode preflight:**

   ```
   gh pr view <PR> --json number,state,isDraft,headRefOid,url
   ```

   If exit non-zero or `state != "OPEN"`, abort with a clear reason. **Draft PRs are
   accepted.** Reviewing early is a valid workflow. Store `<PR_HEAD_SHA>` for downstream
   tooling (e.g. permalink construction); also note `isDraft` so callers that care (e.g.
   `pr-review`) can mention it in their output.

3. **Branch mode preflight:**
   - `git rev-list --count <RANGE>` — if 0, abort: "no commits in <RANGE>".
   - `<PR_HEAD_SHA>` is unset in branch mode; permalinks for findings are produced
     against `git rev-parse HEAD` as a best-effort fallback.
   - Convert `<RANGE>`'s two dots to three (`<BASE>..<HEAD>` becomes `<BASE>...<HEAD>`) before
     using it in a `git diff` command — do not pass the literal `<RANGE>` string through to
     `git diff`. Unlike `git log` / `git rev-list`, where two dots already means "commits in
     HEAD not in BASE" (merge-base aware), `git diff`'s two-dot form is a literal comparison of
     the two commits' trees with no merge-base logic at all. If `<BASE>` has advanced
     independently since the branch diverged, a two-dot `git diff` shows every one of those
     independent `<BASE>`-side commits reverted, on top of the branch's real changes. Three-dot
     diffs from the merge-base instead, which is what "what did this branch change" means, and
     is a no-op change when there's no divergence to begin with. The `git rev-list --count
     <RANGE>` call above keeps its two-dot form; it is unaffected.

4. Save:
   - `<SCOPE_DESCRIPTION>` — human-readable scope (e.g. `PR #1234` or `origin/main..HEAD`)
   - `<DIFF_COMMAND>` — `gh pr diff <PR>` (PR mode) or `git --no-pager diff <BASE>...<HEAD>` (branch)
   - `<FILES_COMMAND>` — `gh pr diff <PR> --name-only` or
     `git --no-pager diff --name-only <BASE>...<HEAD>` (branch)

## Step 1: Run the specialized reviewers behind one barrier

The roles run as leaf agents inside the saved `review-roles` workflow, not as delegated spawns from
here. The reason is a measured routing defect. A nested agent's completion notification is
delivered to the session root, not to the agent that spawned it, so any orchestrator that is not
itself the root loses results. In one run two wrapper agents launched 24 roles between them, every
role finished, and the wrappers received 5 and 7 of their 12 results while one of them ran
`bash true` 111 times waiting. This skill standalone IS the root, so the old dispatch worked here
and failed everywhere the skill was nested. One dispatch for every caller is what keeps that from
recurring, and the batch runner is a barrier in code that resolves every role to output or to
`null` before the call returns. Nothing is polled for, and no turn has to be kept alive.

Evaluate the gates below first, so `<ROLE_SET>` is final. Then:

1. Read `roles/_common-fragment.md` and, for every role in `<ROLE_SET>`, its `roles/NN-<name>.md`
   per the table below. Each role's prompt is the fenced block in its file. Claude takes the
   prompts from `references/claude-code.md` instead, per that page. A batch script may be unable to
   read files, so the prompts travel in `args`.
2. Run the `review-roles` batch with these `args`. Your references page gives the exact call.

   ```
   target: '<PR number or commit range>'
   mode: '<pr | branch>'
   instances: 1
   active_roles: <ROLE_SET as an array of numbers>
   role_prompts: { '1': '<role 1 prompt>', ... }
   common_fragment: '<the common fragment prompt>'
   skip_ticket: <true when --skip-ticket was passed>
   ```

   Pass no `model` and no `effort`. The `in-depth-review-role` and `in-depth-review-role-lite` agent
   definitions pin the tier, and the batch spawns by those agent types.
3. The call returns `{ results, instances, roles_by_instance }`. Each entry of `results` is
   `{ instance, role, findings, tickets_examined }`. `findings` is an array when the role ran and
   `null` when it returned nothing twice. An empty array is a role that ran and found nothing. The
   two are different and the accounting below reads them differently.
4. `roles_launched` is `roles_by_instance["1"]` from the return. `roles_missing` is every result whose
   `findings` is `null`, each as `{ role, reason: "returned nothing after one retry" }`.
   `coverage` is `partial` when `roles_missing` is non-empty and `complete` otherwise.
5. Pool every non-null `findings` array into one list, each finding tagged with its `role`, and
   continue to Step 2.

**No fan-out, no review.** If you cannot run the `review-roles` batch, you cannot run the roles at
all. Do not fall back to delegating the roles one by one, because that is the dispatch the measured
defect lives in. Emit the output below and STOP. Do not continue to Step 2, and do not read the diff
yourself.

Invoked directly by the user, the entire output is this one line. Claude prints the line quoted in
`references/claude-code.md` instead.

```
REVIEW_UNAVAILABLE_NO_FANOUT: this skill runs its reviewer roles inside a batch, and this context cannot run the review-roles batch, so no role could run. Re-run it from the main thread. A sub-agent context is the usual cause.
```

Invoked as a sub-agent, return the no-fanout payload in [OUTPUT-JSON.md](OUTPUT-JSON.md), which
carries `coverage: "impossible"`, an empty `roles_launched`, `roles_missing`, and `findings`, plus the
exact `skipped_reason` documented there.

**This is not the empty-`<ROLE_SET>` abort.** That one fires when the gates and a caller's `--roles`
leave no role selected, which is a caller bug in a context that could have hosted the review. This
one fires when the context cannot host the skill at all. Say which one happened. A caller that reads
a no-fanout abort as a caller bug will go and fix the wrong thing.

**Eight roles always run: #1, #2, #3, #4, #5, #8, #9, #11**, plus #10 unless `--skip-ticket`.
Two more are **conditional.** Evaluate each gate against the diff before launching, and skip
the role entirely (not counted in the total) when its gate is false:

| role | runs when | gate detail |
|---|---|---|
| #6 database / data-layer | the diff touches data-layer code | [GATES.md](GATES.md) |
| #7 OWASP security | almost always — skip only a provably no-surface diff | [GATES.md](GATES.md) |

So the launch count is **9 to 11** normally, and **8 to 10 with `--skip-ticket`**. Nine always run,
plus up to two gated, minus #10 when `--skip-ticket` drops it. Do not try to memorize a single
number. Evaluate the gates.

**This step owns gate evaluation and the abort.** Get the file list once
(`gh pr diff <PR> --name-only` in PR mode, `git --no-pager diff --name-only <BASE>...<HEAD>` in
branch mode — three dots, per the Step 0 note) and reuse it for all three gates rather than
re-running it per role. Then narrow `<ROLE_SET>` by the
gate results, and if that leaves it empty, abort with "no roles selected". Step 0 cannot do any of
this, because the file list does not exist yet when arguments are parsed.

Read [GATES.md](GATES.md) for the gate criteria. **The gated roles are conditional, not
optional.** When a gate is genuinely ambiguous, run the role.

### How a role's findings reach the parent

As the `review-roles` workflow's return value, and by no other route. There is no collection
protocol for roles. The barrier resolves every one before the call returns, and a role that
returned nothing twice arrives as `findings: null` rather than as silence you have to time out on.
[COLLECTING.md](COLLECTING.md) is for Step 2's scorers, which are still delegated from this
context, and it no longer describes roles.

When a caller passed `--roles`, `<ROLE_SET>` is that subset (e.g. two roles for `--roles 1,5`).
**A gate still wins over explicit selection.** `--roles 6` on a diff with no data-layer code skips
Role #6, and if that empties `<ROLE_SET>` the run aborts per Step 0. Naming a role does not
override its gate, because a gated-off role has nothing to review.

The role number ↔ category mapping used by `--roles` and by the `category` field of every
finding. Gate criteria for #6 and #7 are in [GATES.md](GATES.md); the `File`
column below holds the role's prompt text (the fenced block):

| # | Role | `category` | File |
|---|------|------------|------|
| 1 | AGENTS.md compliance | `AGENTS.md` | `roles/01-agents-md.md` |
| 2 | Shallow bug scan | `bug` | `roles/02-bug-scan.md` |
| 3 | Git history context | `history` | `roles/03-history.md` |
| 4 | Prior PR comments | `prior PR` | `roles/04-prior-pr.md` |
| 5 | In-file code comments | `comment guidance` | `roles/05-comment-guidance.md` |
| 6 | Database / data-layer | `db` | `roles/06-database.md` |
| 7 | OWASP Top 10 security | `security` | `roles/07-security.md` |
| 8 | Error handling | `error-handling` | `roles/08-error-handling.md` |
| 9 | Test coverage | `test coverage` | `roles/09-test-coverage.md` |
| 10 | Ticket intent compliance | `ticket` | `roles/10-ticket.md` |
| 11 | Headline-benefit / motivation | `motivation` | `roles/11-motivation.md` |

**Agent types and tier.** The batch spawns roles 4 and 10 as the `in-depth-review-role` agent and
the rest as the `in-depth-review-role-lite` agent, and this skill passes no `model` and no `effort`
in `args`. Roles 4 and 10 are the two that read through MCP servers. The lite agent keeps its
tools to read-only ones where your agent can restrict them. Never let a reviewer inherit the
session model or the session effort. Your references page names the tier each agent type pins and
why.

**If either role agent type does not resolve**, the batch's spawns for that type fail and every
role it serves comes back `null`. Coverage is `partial`, and the report has to say which agent type
did not resolve rather than that each of those roles independently died. When role 4 or 10 ran and
returned output while every other role in the set is null, the lite agent is the one that did not
resolve. A batch that cannot run at all is a different failure. That one aborts under the
no-fanout rule above rather than reporting partial coverage.

Confidence is recovered downstream by the cross-role agreement count and, for the orchestrators,
the triangulation and adversarial converge stage. It is not recovered by making each finder more
expensive.

### Common reviewer prompt fragment

Every reviewer prompt starts with the block in [roles/_common-fragment.md](roles/_common-fragment.md).
Read it once per run and prepend it to each launched role's prompt (from the File column in the
table above) before sending. Your references page says whether the batch prepends it for you.

## Step 2: Confidence scoring

Read [STEP-2-SCORE.md](STEP-2-SCORE.md) and follow it. It has two parts, and the order is fixed:

- **Step 2.0** accounts for every launched role BEFORE pooling anything, and fills
  `roles_missing`. Never fabricate a missing role's output.
- **Step 2.1** pools, deduplicates, and delegates the findings in batches of about ten to scorers.
  Collect them per [COLLECTING.md](COLLECTING.md) and score against [SCORING.md](SCORING.md).

The scoring stage is MANDATORY and is not yours to perform. Never self-assign a confidence value.

## Step 3: Filter and dedup

1. **Filter** — unless invoked with `--raw`, discard findings with `confidence < 70`. The
   70 threshold is slightly more permissive than upstream `code-review`'s default of 80. That is
   intentional, because the multi-role rubric here is wider than upstream's 5 roles and the extra
   roles (DB, security, error-handling, test coverage) tend to score in the 70-79 band even
   when they're genuinely useful.

   When `--raw` is in effect, **skip this step** and pass all findings (0–100) through to
   Step 4. Callers that apply their own threshold (`pr-review` uses 60, `review-and-fix`
   uses 50) use this mode.

2. **Post-score dedup** — re-check for duplicates one more time, in case scoring revealed two
   findings that scored identically and pointed at the same locus. Keep the highest severity,
   union of categories, and max `role_agreement`. `citation_verified` merges downward here too.
   Any `false` in the group makes the merged entry `false`.

   **Confidence is max, then re-capped.** Take the max confidence in the group, but if the merged
   entry ends up `citation_verified: false`, re-apply the 60 cap afterwards. Taking a verified
   member's higher score and keeping it would launder an unverified finding above its cap, which
   contradicts "never resolve an unverified citation upward". The cap applies to the merged entry,
   not just to the members.

   The order matters, so here it is concretely. A group holds member A scoring 60 with
   `citation_verified: false`, and member B scoring 85 with `citation_verified: true`. The field
   merges downward to `false`. Confidence takes the max, 85. The re-cap then applies because the
   merged entry is unverified, giving a final **60**, not 85. Do it in the other order and the
   finding ships at 85 with an unverified citation.

## Step 4: Return / report

Order surviving findings by:

1. Severity descending (critical -> major -> minor -> suggestion)
2. `role_agreement` descending (more roles raised it, higher priority)
3. Confidence descending

### If invoked as a sub-agent (by `review-and-fix` or `pr-review`)

See [OUTPUT-JSON.md](OUTPUT-JSON.md) for the exact JSON shape and field semantics.

### If invoked directly by the user

See [OUTPUT-CHAT.md](OUTPUT-CHAT.md) for the chat report template and formatting rules.
