---
name: pr-review
description: >
  Reviews a pull request with the eleven in-depth reviewer roles, plus a second read of roles 11, 9 and 2, behind a
  workflow barrier plus one `gh-style-review` sub-agent, the same roster `review-and-fix` uses,
  merges and deduplicates their findings, and posts a SINGLE PR review combining global
  findings, a names-only list of inline findings (also left as inline diff comments), and any
  prior discussion the diff still leaves unaddressed. A separate approach-vs-nuanced reviewer
  pair debates design/architecture findings and adds only what they converge on. Nothing is
  posted for a clean PR; posting is gated on human approval of a local draft file first.
  Use this skill when the user asks to "review this PR", "pr review", "triple code review",
  "ensemble code review", "consensus review", a "thorough review of this PR", or wants
  higher-confidence PR feedback than a single `/in-depth-review` run would produce.
---

Before acting, read the page for your agent in ~/.melvin/config/shared_config/.agents/agent-tools/ (claude-code.md, codex.md or gemini-cli.md) for how to carry out the verbs below.

# PR Review (roles + a narrow second instance + gh-style)

This skill runs two kinds of reviewer against a single PR. **The in-depth roles**, nine to eleven
depending on what the diff contains and one fewer with `--skip-ticket`, run once as leaf agents
inside the `review-roles` workflow, behind one barrier, and come back unscored. A **second
instance** runs roles 11, 9 and 2 only (motivation, test coverage, bug scan) inside the same
barrier. **One
`gh-style-review` sub-agent** (the `@claude review` GitHub Action prompt replicated locally, which
adds Discussion Context — prior-human-comment cross-referencing — on top of standard findings) runs
with `--raw` and scores itself. The orchestrator merges and deduplicates everything into one flat
pool, scores each unique finding once, applies a final **score >= 60** filter,
classifies each surviving finding as INLINE (local) or GLOBAL, aggregates the still-unaddressed
`discussion_context` from the gh-style instance, and posts a single PR review whose body
carries the global findings in full, a names-only list of the local findings, and the
still-unaddressed prior concerns. Inline comments are attached to the diff lines they refer to.
Sections with no content are never emitted.

On top of those reviewers, a single **approach reviewer** debates a single
**more-nuanced counterpart agent** over the issues it raises (Step 2.7). This reviewer judges
one thing only — is this the right way to build it (design, architecture, code placement,
over/under-engineering) — not bugs. Only the findings the pair *converges* on as genuinely
needing a code change survive, and only if no other reviewer already proposed the same thing
with confidence > 50. Survivors join the same posting pipeline, tagged `approach`. This pair
runs once (not once per finder), and its findings post on agreement alone.
They do not have to clear the >= 60 confidence bar the other findings do.

The point: independent passes from two different prompt structures (specialized-role vs.
GitHub-Action mirror), with the three highest-yield roles run twice, catch different issues AND converge on the real
ones. One review entry, plus an explicit "what humans already raised that the diff still hasn't
addressed" section.

**Where the tiers sit.** There is one layer now. The agents that read the diff are the
`in-depth-review-role` and `in-depth-review-role-lite` leaves inside the batch, and the gh-style
sub-agent. Each agent definition pins its own tier and effort. There is no wrapper tier between this
orchestrator and the roles. One run of each role plus a second run of roles 11, 9 and 2 is the
roster `review-and-fix` runs, for the reason Step 1 gives.

**Per-agent pages.** Steps 0, 1, 2, 2.7, 3c.7 and 4 name a verb and leave the mechanism (the batch
launch, agent types, tiers, collection, the approval stop, spend) to `references/<agent>.md`, where
the agent is `claude-code`, `codex` or `gemini-cli`. Read it before Step 0. The pages this skill
reads, in step order:

| Step | Page |
|---|---|
| 1 | [STEP-1-LAUNCH.md](STEP-1-LAUNCH.md), [PROMPT-GH-STYLE.md](PROMPT-GH-STYLE.md) |
| 2 | [AGGREGATING.md](AGGREGATING.md) |
| 2.7 | [APPROACH.md](APPROACH.md) |
| 3a to 3d | [STEP-3-CLASSIFY.md](STEP-3-CLASSIFY.md), [POST-BODY.md](POST-BODY.md) |
| 4 | [FINAL-REPORT.md](FINAL-REPORT.md) |
| every step | [CONSTRAINTS.md](CONSTRAINTS.md) |

## Prerequisites

- The current branch (or the PR specified as the skill argument) must have an **open PR**.
  Draft PRs are accepted. Reviewing a draft is a valid workflow (you get feedback before
  marking the PR ready). Both `in-depth-review` and `gh-style-review` accept drafts.
- Both the `in-depth-review` and `gh-style-review` skills must be installed and available
  (they live alongside this skill in the same `skills/` directory).
- A GitHub MCP server must be connected and authenticated — OR `gh` must be installed and
  authenticated, which the skill falls back to when no GitHub MCP is available (see **GitHub access**).

**Flag:** pass `--skip-ticket` to disable ticket intent compliance (Role #10) across both
`in-depth-review` instances and skip the Jira-tooling preflight.

**Flag:** `--announce` / `--no-announce` control the optional "review in progress" comment
(Step 0.7). With neither flag the skill prompts once; the flag pre-answers and skips the
prompt (`--announce` = post it, `--no-announce` = do not). Announcing needs GitHub write
access — the same access posting the review needs. In a headless run pass one of these flags,
since the interactive prompt would otherwise block.

## GitHub access (GitHub MCP with `gh` fallback)

Every GitHub call below is written as a `gh` command for reference. **Prefer the GitHub MCP
server when it is connected; use the `gh` command only as a fallback when no GitHub MCP is
available (or its tools don't cover the call).** Find the tools for "github pull request" and
call the operation matching the `gh` call:

| `gh` call used here | GitHub MCP equivalent (confirm the exact name when you find the tools) |
|---|---|
| `gh pr view <N> --json …` | get pull request (metadata, headRefOid) |
| `gh pr diff <N> --name-only` | get pull request files (changed files) |
| `gh repo view --json owner,name` | get repository (owner/name) |
| `gh api -X POST …/pulls/<N>/reviews` | **create-and-submit pull request review** (or the pending-review + add-review-comment + submit trio for inline comments) — the review write |
| `gh pr comment <N> --body …` | add issue comment — the opt-in in-progress comment (Step 0.7) |
| `gh api -X DELETE …/issues/comments/<id>` | delete issue comment — removes the in-progress comment at the end of the run (Step 3e) |

Prefer the GitHub MCP when connected; fall back to `gh` only when no MCP is available. If NEITHER
a GitHub MCP nor `gh` is available, abort in Step 0 and tell the user. This skill cannot
resolve or post to the PR without one. The reviewer sub-agents (`in-depth-review`,
`gh-style-review`) carry their own identical fallback for the reads they do. Local `git` calls
need no `gh`.

## Step 0: Resolve the PR

1. If the skill received an argument that looks like a PR number (e.g. `123` or `#123`), use it
   directly.
2. Otherwise, detect the PR for the current branch:
   ```
   gh pr view --json number,state,isDraft,url
   ```
   If exit is non-zero or `state != "OPEN"`, abort and tell the user why. **Draft PRs are
   accepted**; note `isDraft = true` so the final-report step (Step 4) can mention "PR is in
   draft" alongside the review URL.
3. Save the resolved PR number as `<PR>` and the draft flag as `<IS_DRAFT>`.
4. Re-confirm that **both** `in-depth-review` AND `gh-style-review` are available. Check the
   available-skills list for both entries. If either is missing, abort the orchestration
   and tell the user which one to install.

   **Confirm you can run the `review-roles` batch and delegate to agents, and abort here if
   either is missing.** Your references page names the tool behind each and the contexts that lack
   them. The roles need the batch. The gh-style finder, the scorer and Step 2.7's pair are
   delegated agents, so without delegation none of them can launch and there is nothing to merge or
   post. Tell the user to re-run from the main thread. This abort belongs on the
   same side of the line as the two above it, since item 7 posts the optional in-progress comment
   only after every check here has passed. Discovering the missing tool later would leave a
   "review in progress" comment on the PR that no review will ever follow.
5. If the invocation included `--skip-ticket`, set `<SKIP_TICKET> = true` (default `false`).
   When `true`, every in-depth-review sub-agent is invoked with `--skip-ticket`, so Role #10
   never runs. When `false`, instance 1 runs Role #10 (one ticket reviewer). `gh-style-review` is unaffected either way. It has no ticket role.
6. **Jira-tooling preflight** (skip this step entirely if `<SKIP_TICKET>` is true). Before
   launching any reviewers, confirm a Jira reader is available AND authenticated:
   - acli: installed (`command -v acli`) and able to read Jira. Run a lightweight
     authenticated acli call; if it fails with an auth/login error, treat acli as
     unauthenticated; OR
   - a Jira/Atlassian MCP: connected and authenticated. Find the tools for "atlassian jira".
     If the only exposed tool is an `authenticate` tool, it is
     connected but not yet authed.
     If neither is ready, ASK the user to choose:
     (a) install/authenticate acli or the Atlassian MCP, then continue. Re-check after they confirm;
     (b) proceed now with `--skip-ticket` — set `<SKIP_TICKET> = true` and run the other
     reviewers without the ticket check;
     (c) abort the review.
     Do not launch any reviewers until this is resolved. If a re-check after choice (a) still
     fails, present the three choices again rather than proceeding.
7. **Announcement decision.** Do this last, once every check above has passed and the
   reviewers are about to launch, so a preflight abort never leaves a stray comment. Resolve
   whether to post a "review in progress" comment:
   - `--announce` -> yes; `--no-announce` -> no; neither flag -> ask the user one yes/no
     question ("Post a 'review in progress' comment to the PR?").
   - If **no**, leave `<ANNOUNCE_COMMENT_ID>` empty and continue. Nothing else changes.
   - If **yes**, post ONE PR conversation comment (a GitHub issue comment, not a review) with
     exactly this body:

     > I've started an automated review of this PR. It usually takes about 30 minutes to complete.

     Prefer the GitHub MCP add-issue-comment tool; fall back to `gh pr comment <PR> --body "..."`.
     Save the created comment's numeric id as `<ANNOUNCE_COMMENT_ID>` for deletion in Step 3e.
     The MCP response returns the id directly. The `gh pr comment` fallback returns only the
     comment URL, so take the numeric id from its `#issuecomment-<id>` fragment.
     If the post fails (e.g. no write access), warn the user in chat, leave
     `<ANNOUNCE_COMMENT_ID>` empty, and run the review anyway. The review is the deliverable and
     the comment is best-effort.

## Step 1: Run the in-depth roles behind a barrier, and gh-style as a sub-agent

Start the `review-roles` batch and the gh-style delegation **at the same time**. Sequential
launches defeat the purpose. Never serialize. Read [STEP-1-LAUNCH.md](STEP-1-LAUNCH.md) and follow
it. It holds the batch `args` (two instances, the second running roles 11, 9 and 2), the return
shape and how `roles_missing` is computed, why instance 2 is narrow, the gh-style prompt in
[PROMPT-GH-STYLE.md](PROMPT-GH-STYLE.md), and why gh-style takes `--raw` while the roles take
nothing. Your references page gives the exact calls.

**If you cannot run the `review-roles` batch**, the in-depth roles cannot run at all. Do not fall
back to delegating `in-depth-review` or its roles one by one, because that nesting is where the
defect lives. Treat it as the no-fan-out abort in Step 2 and stop.

## Step 2: Merge and deduplicate (findings)

Account for the batch return and the gh-style sub-agent, pool their findings, deduplicate across roles, instances and sources in one pass, merge each
duplicate group, filter to `confidence >= 60` (dropping any unverified-citation or unscored
finding regardless of score), and order the survivors. Follow
[AGGREGATING.md](AGGREGATING.md) exactly — four rules from it matter enough to repeat here:
results arrive in each sub-agent's own final text (never in the launch result), a missing reviewer is reported immediately rather than retried (this skill is
one-shot, unlike `review-and-fix`), a missing reviewer's findings are never fabricated or
inferred, and an instance that comes back `coverage: "impossible"` aborts the run during that
accounting, before anything is pooled. Snapshot the full merged set as `merged_all` before
filtering — Step 2.7's dedup needs it.

## Step 2.5: Aggregate Discussion Context (from the gh-style sub-agent only)

The single `gh-style-review` sub-agent returns a `discussion_context` block with `resolved` and
`unaddressed` arrays. `in-depth-review` returns no such block, so it contributes nothing here.
Only the **unaddressed** concerns are rendered (the "Addressed by this PR" section was dropped
as noise, because listing what the diff already fixed is not actionable). The `resolved` entries are
not rendered at all.

Because exactly ONE instance produces this block, there is no cross-instance dedup, no
disagreement detection, and no agreement count. This is the deliberate trade of the asymmetric
split. Discussion Context is now a single-reviewer judgement. Treat its entries as leads
grounded in a real comment URL, not as triangulated findings.

1. **Take the instance's `unaddressed` array** as `unaddressed_pool` directly. Each entry
   carries `quote`, `author`, `url`, and `gap`.

2. **Deduplicate by `url`** within that array (the GitHub comment URL is the canonical identity
   of a discussion item). A single instance can still list the same comment twice; collapse those.

3. **Retain all entries.** There's no confidence threshold here because every entry is
   grounded in a real human comment URL. Order `unaddressed_pool` by the comment's `created_at`
   ascending (oldest unresolved concern first).

4. **If `unaddressed_pool` is empty after dedup, the "Still unaddressed" section is skipped.**
   If it is empty AND the findings list from Step 2 is also empty, Step 3 still applies. No
   review is posted.

## Step 2.7: Approach review stage (one pair, run once)

A single **approach reviewer** and a single **more-nuanced counterpart agent** debate the
issues the approach reviewer raises. This stage judges one thing only: is this the right way to
build it — not bugs, edge cases, security, or error handling, which the three reviewers already
cover. Only issues the two *converge* on (both say "needs a code change," within a 3-round cap)
survive, and only if no other reviewer already raised the same thing in `merged_all` with
confidence > 50. Survivors are tagged `source = "approach"` and folded into the Step 2 findings
pool, bypassing the >=60 filter — agreement is the gate for this stage, not the score. A missing
proposer or judge means the stage did NOT run (report `approach stage did not run: <reason>`);
never treat silence as "no approach findings" or post an unjudged proposal. A run that aborted
in Step 2 for no fan-out never reaches this stage. Launch neither agent.

The judge runs at a higher tier or effort than the proposer, because the debate is genuine judgment and
proposing is recall. Your references page names both tiers. See [APPROACH.md](APPROACH.md)
for the full debate protocol (up to 3 rounds, a worked example), the dedup rule against
`merged_all`, the tagging rule, and both sub-agents' exact prompts.

## Step 3: Post the review (only if there is something worth posting)

**If the run aborted because a finder came back `coverage: "impossible"`, nothing is posted, and
this is NOT the clean-PR path.** See [AGGREGATING.md](AGGREGATING.md) for that abort. The two paths
share exactly one thing, which is that GitHub ends up with nothing on it. The clean-PR path also
tells the user the PR looks clean, and three reviewers reading the diff and finding nothing is what
earns that sentence. After a no-fanout abort no reviewer read the diff at all, so the same sentence
would be false. Do not use the clean-PR chat line, do not write a clean-PR Step 4 summary, and do
not report coverage of any kind. Report the abort and the reason the finder carried instead. That
reason is the `skipped_reason` field on a JSON return, and the `REVIEW_UNAVAILABLE_NO_FANOUT` line
itself on a text-form one. Step 3e still deletes the in-progress comment if Step 0.7 posted one, because that cleanup
runs on every path.

**If the findings list AND `unaddressed_pool` are BOTH EMPTY, do NOT post anything to GitHub.**
The findings list here is the Step 2 filtered findings PLUS any approach survivors folded in
by Step 2.7c, so a single agreed approach finding is on its own enough to post a review.
When both pools are empty, skip to Step 3e (which deletes the in-progress comment if one was
posted) and then Step 4, and tell the user in chat that the PR looks clean. No review is
posted and no PR state changes. Deleting the opt-in in-progress comment leaves the PR with
nothing on it, so silence on GitHub stays the success signal. A
sub-threshold ticket note on its own is NOT enough to post. If there are no findings and
nothing unaddressed, there is nothing worth saying on GitHub (the note is reported only in the
Step 4 chat summary).

**If at least one of {findings, unaddressed_pool} is non-empty**, post a single PR review
that combines a global body with any inline comments. This is a single atomic write to
GitHub. A run that aborted for no fan-out is not this case. It posts nothing regardless of
how many findings the instances that did work returned.

Steps 3a (classify each finding as INLINE or GLOBAL), 3a.5 (ticket notes), 3b/3c (the global
body and each inline comment) and 3d (the one API call) are in
[STEP-3-CLASSIFY.md](STEP-3-CLASSIFY.md), with the templates in [POST-BODY.md](POST-BODY.md). Run
them in that order, with the Step 3c.7 gate below between 3c and 3d.

### Step 3c.7: Human-review gate (before posting)

Before any GitHub write, dump every finding to a local file, pause, and post only what the
user approves. **This is a hard gate.** Do not post to GitHub until the user says to.

This step runs **only when Step 3 has something to post** (at least one finding or at least
one unaddressed concern). A run that aborted for no fan-out never reaches this gate, whatever
the instances that did work returned. No file is written and nothing is offered for approval.
The clean-PR path is unchanged: when there is nothing to post, skip straight to Step 3e as
before. No file is written and there is no pause.

Write `pr-review-<PR>-comments.md` in your scratch directory, tell the user the path plus a one-line tally,
and ask the user to approve all, keep a subset, or decline all. Then stop and wait for their answer. Your
references page says how your agent stops. Approval is the user's answer in this run, given after
this run wrote the file. A file left by an earlier run, or an answer that is not approve / subset /
decline, is not approval. Ask again. See
[POST-BODY.md](POST-BODY.md)'s "Step 3c.7 file format" section for the exact block format, the
divider, and how each response is handled.

When `held_majors` from Step 2 is not empty, list each one after the tally with its title,
severity, score and the scorer's reason, and ask whether to add any to the review. An added one is
posted as a GLOBAL finding with the confidence label its score maps to. When Step 3 has nothing
else to post, ask the same question before taking the clean-PR path, and write the file only if
the user adds one.

This gate makes the skill interactive by design. In a headless run there is no one to approve,
so the run stops at this file with nothing posted. That is the intended safe default.

## Step 3e: Delete the in-progress comment

If `<ANNOUNCE_COMMENT_ID>` is set (an in-progress comment was posted in Step 0.7), delete it
now, on every path, whether or not a review was posted. The clean-PR path and a no-fanout abort
both route here, so do not assume Step 3d ran or that `OWNER_REPO` is set. Prefer the GitHub MCP
delete-issue-comment tool (pass owner/repo plus the comment id). Fall back to
`gh api -X DELETE "/repos/<owner>/<repo>/issues/comments/<ANNOUNCE_COMMENT_ID>"`, resolving
owner/repo with `gh repo view --json owner,name` if not already known. If deletion fails, note
it in the Step 4 report and continue. The review is already delivered, so a failed cleanup
never fails the run. If `<ANNOUNCE_COMMENT_ID>` is empty, do nothing here.

## Step 4: Final report (to the user, not GitHub)

Summarize to the user in chat, on the posted-review path and on the clean-PR path alike. See
[FINAL-REPORT.md](FINAL-REPORT.md) for exactly what to cover on the posted-review path and the
clean-PR path — both need the pre-merge finding counts by source/tier, the approach stage's
outcome, `skipped_reason` vs. silent-miss attribution, and the `complete`/`partial` Coverage
line, which must never be omitted. Neither path covers a no-fanout abort. That run has no
coverage to report, so it emits the abort and its reason in place of the whole report, and the
Coverage line is absent because there is nothing it could honestly say. See
[FINAL-REPORT.md](FINAL-REPORT.md)'s no-fanout section for what that abort report covers.

**Add a Spend block, on both paths.** Your references page says how your agent prices the run's
agents. Report agent count, turn count and the priced estimate per kind, the run total, and the
single most expensive agent by its stamp, as far as your agent records them. A run whose agents
carry no usage record reports `spend: not recorded` rather than a guess. The block is what turns a
question about whether instance 2's three roles earn their cost into a number beside the attribution
ledger rather than an argument about it.

## Constraints

[CONSTRAINTS.md](CONSTRAINTS.md) holds the constraints. They bind every step. Read it before
Step 1. The four that most often matter are restated here, and CONSTRAINTS.md has their reasons.

- **At most one PR review per run**, with event `COMMENT`, never `APPROVE` or `REQUEST_CHANGES`.
- **Posting is gated on human approval (Step 3c.7).** Nothing reaches GitHub before the user
  approves the local file, and a headless run stops at the file with nothing posted.
- **Sub-agents are read-only**, with respect to GitHub and in the working tree.
- **Threshold is 60**, for the three reviewers' findings only. Approach findings post on agreement.
