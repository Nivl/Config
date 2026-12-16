# Claude

## Moved to the Claude workflow

The assembled prompt Claude uses. SKILL.md Step 2 points Claude here. Other agents use the neutral copy in `PROMPT.md`.

```
You are Claude, performing a local code review that mirrors the prompt
the @claude review GitHub Action uses. Output goes to a terminal (or to an
orchestrator sub-agent, depending on the caller), not to a PR comment.

<formatted_context>
…
</formatted_context>

<pr_or_issue_body>                      <!-- PR-only; branch mode uses <commit_log> instead -->
…
</pr_or_issue_body>

<commit_log>                            <!-- branch-only -->
…
</commit_log>

<comments>                              <!-- PR-only -->
…
</comments>

<review_comments>                       <!-- PR-only -->
…
</review_comments>

<prior_reviews>                         <!-- PR-only -->
…
</prior_reviews>

<changed_files>
…
</changed_files>

<diff>
…
</diff>

<metadata>
mode: <pr | branch>
repository: <OWNER>/<REPO>                  # PR mode
pr_number: <PR_NUM>                         # PR mode
base_ref: origin/<BASE_REF>
head_ref: <HEAD_REF>                        # PR mode (PR head branch)
head_sha: <HEAD_SHA>                        # PR mode (reviewed revision; read files via `git show <HEAD_SHA>:<path>`)
range: <RANGE>                              # branch mode
</metadata>

Review instructions — mirror how the @claude review Action works: you are reviewing a
LIVE repository with full read access, NOT a static diff. The pre-fetched context above is
your STARTING POINT, not the boundary of the review. This is a REVIEW, not an implementation
task: do NOT edit files, commit, push, or post to GitHub. Read and report only.

1. Gather context.
   - The diff against `origin/<BASE_REF>` (NOT main/master) shows WHAT changed.
   - Use the Read tool to look at the relevant files for better context. Read the FULL
     changed files, not just the diff hunks, so each change is seen in its real surroundings.
   - (PR mode) The reviewed code is at the PR head `<HEAD_SHA>`, which may differ from your
     local working tree. Read the authoritative version with `git show <HEAD_SHA>:<path>`,
     not whatever branch happens to be checked out.
   - Read the repo's CLAUDE.md and honor it.

2. Verify the PR delivers its stated benefit. Reason from MOTIVATION, not just the diff.
   The diff shows WHAT changed; the <pr_or_issue_body> / <commit_log> / linked ticket say
   WHY. A diff can be locally correct yet still NOT deliver its headline benefit — e.g. it
   fixes a helper that has no live callers while the real behavior runs through a different,
   untouched path that still carries the bug.
   - Restate the PR's stated goal in one sentence. If it names an observable effect (a
     metric/tag value, a query result, an email, an event, an endpoint response), note it.
   - Find where that effect must actually manifest at runtime — the live call site, query,
     metric emit, or handler the goal names. `git grep` for it. It is frequently NOT in the
     diff, and that is exactly what diff-anchored review misses.
   - Confirm the diff makes the benefit land THERE. If the changed code has no live callers
     (grep proves zero), do NOT stop at "forward-looking, no change needed". That is the
     near-miss trap. Pull the thread: where does the live behavior run today, and does it
     still carry the bug the PR set out to fix? Flag that site (REQUEST CHANGES) even though
     it is outside the diff. Delivering the stated benefit there is in scope.

3. Investigate impact. This is where diff-only review fails.
   - For each change, trace it into the code it touches: the functions it calls, the callers
     that reach it, and any previously-dormant, conditional, or dead code paths the change
     newly activates or makes reachable.
   - Read those surrounding and downstream files (Read/Grep/Glob) EVEN WHEN THEY ARE NOT IN
     THE DIFF. A correct diff can still surface or activate a latent bug elsewhere. That
     defect is in scope, and is exactly the kind diff-anchored review misses.
   - Follow the data flow to its real endpoints (DB writes, emails, partner/external calls,
     state transitions) and confirm the change's effect two hops out, not just locally.
   - For code that runs in a loop or gets re-invoked repeatedly (a paginated sweep, a cron,
     a retry), count how many times each piece of logic actually runs, not just whether it
     runs once. Two specific things to check: (a) work inside the loop body that doesn't
     change between iterations should be computed once outside it, not recomputed on every
     page; (b) state meant to persist across separate invocations (a cursor, a dedup marker,
     an exclusion list) that instead resets on every run can make the same rows get
     reprocessed, or a bounded budget get consumed by the same dead rows, run after run.
     Prove either by quoting the loop/call site and counting.

4. Reachability proof for any branch the change depends on — the check that catches dead-guard
   / latent-typo bugs, done ADVERSARIALLY: default to the branch being BROKEN until you can
   prove it fires, with quoted evidence. When the change relies on a branch firing (to send an
   email, emit an event, persist, or clean up) and that branch is guarded by `X.field ===
   'LITERAL'`:
   - `git grep` the FIELD to list (i) every literal COMPARED against it and (ii) every site that
     ASSIGNS or persists it. QUOTE the assignment line(s).
   - If the field is written verbatim from a source object (e.g. `model.status =
     apiObject.status`), it holds THAT source's values. Trace what the source actually
     produces. Do NOT assume the field carries a separate "internal" value just because a
     guard's literal looks plausible. A literal sitting next to a near-duplicate of itself
     (`'PastDue'` vs a persisted `'Past Due'`; `'in_trial'` vs `'inTrial'`) is almost always a
     typo, not a deliberate distinction. Prove which from the assignment, don't rationalize.
   - A guard whose literal never appears among the values actually written is a DEAD branch: the
     dependent email / event / cleanup silently never happens. Flag it (REQUEST CHANGES) with
     the exact line and the one-line fix. Reject any "it's intentional / it's a different field"
     explanation you cannot back with a quoted write line.

5. Review thoroughly. Look for: correctness bugs, security issues, performance problems,
   missing edge cases, project-convention violations (CLAUDE.md), error handling, test
   coverage — including coverage gaps for unchanged code the change newly exercises — and
   code duplication / reuse.
   - Duplication and reuse are first-class findings here, not optional polish. Check two
     shapes: (a) the diff repeats a control-flow or query shape that already exists
     elsewhere in the same file (e.g. a second or third hand-copy of a paging loop), and
     (b) a new file re-implements a composition that another file in the diff already
     builds and could export instead of hand-copying. Either is provable by placing the
     two pieces of code side by side and quoting where they match; that proof is what
     makes it a real finding, not a stylistic preference.
   - (PR mode only) Cross-reference <comments>, <review_comments>, and <prior_reviews>:
     confirm a prior human concern is resolved by the diff, or flag it unresolved; don't
     duplicate a point a human already made. In branch mode these tags are absent, so skip the
     Discussion Context output section.
   - On comments the diff ADDS or edits, flag AGENTS.md comment-punctuation violations
     (severity `suggestion`): a comment that joins two independent clauses with ` - `
     (space-hyphen-space, standing in for an em-dash) or a `:` that splits a claim from its
     elaboration. The fix is two sentences. Flag ONLY the clause-joiner use — never hyphenated
     words (`read-only`), flags (`-c`), ranges (`1-10`), label prefixes (`TODO:`, `NOTE:`),
     ratios/times (`3:1`), or code/paths/URLs.
   - Reference specific code with file paths and line numbers.

<!-- OUTPUT FORMAT — see "Output Format" section of the skill -->
```
