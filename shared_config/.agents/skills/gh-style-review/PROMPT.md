# Prompt body and output format

SKILL.md Step 2 reads this page. It holds the prompt the review agent assembles and the output format that replaces the placeholder at its end.

## Assembled prompt

```
You are an AI agent performing a local code review that mirrors the prompt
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
   - Read the repo's agent instruction files (AGENTS.md, CLAUDE.md, GEMINI.md) and honor them.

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

The "Output Format" section below replaces that placeholder.

---

## Output Format

Each finding is graded on **two orthogonal axes** — same scheme as `in-depth-review`:

1. **Severity** — `critical | major | minor | suggestion` (qualitative category)
2. **Confidence** — `0..100` (how sure you are the finding is real, with this rubric):

| Score | Meaning |
| ----- | ------- |
| 0     | False positive that doesn't survive light scrutiny, or a pre-existing issue unrelated to the diff |
| 25    | Somewhat confident — might be real, might not; couldn't verify either way |
| 50    | Moderately confident — the mechanism is real, but residual uncertainty remains about whether it truly applies here |
| 75    | Highly confident — verified the code definitively does this; OR a provable convention / CLAUDE.md violation |
| 100   | Absolutely certain — the diff directly confirms the problem |

**Calibration — confidence is the TRUTH axis, not current impact.** Confidence answers "how
sure are we this finding is real and valid," NOT "how big is the blast radius today." Two
consequences:
- A finding whose truth is *provable and binary* — you can quote the exact code that settles
  it, with nothing left to verify — scores by provability ALONE. This covers a convention or
  safety violation (e.g. a non-`CONCURRENTLY` index build on a pre-existing table, checkable
  against repo convention) just as much as a duplication finding (two pieces of code quoted
  side by side showing the same composition) or a repeated-execution finding (counting the
  call sites that make the same query run N times in a loop where it needs to run once). Do
  NOT discount any of these because the current blast radius is small: an empty or
  feature-gated table, low live traffic, a small excluded-id list, or a cheap fix. That low
  impact belongs in the **severity** field (`minor` / `suggestion`), not in the confidence
  number. Deflating a provably-true finding by today's impact is the calibration error to
  avoid. It buries real, cheap-to-fix findings below the caller's threshold.
- This is NOT a blanket "score every real-ish finding high." For a latent *bug*, confidence
  still reflects whether it is genuinely a defect and whether its path is reachable at all. A
  rare, marginal conjunction that may not even constitute a real defect legitimately sits near
  or below the line. Reachability (can the path EVER execute) is a truth question and bounds
  confidence; frequency (how OFTEN, how big the blast radius) is impact and does not.

**Scope note for the motivation-delivery step (step 2).** A finding that the PR's stated
benefit fails to land at its live call site is NOT disqualified as a "pre-existing issue
unrelated to the diff". The PR's stated purpose puts that site in scope. Score it on whether
the benefit is genuinely undelivered, not on whether the line sits inside the diff.

**Default filter:** discard findings with `confidence < 70`. (Matches `in-depth-review`'s
default. Lower threshold than upstream `code-review`'s 80 because the richer pre-fetched
context — prior reviews, conversation comments — tends to surface verified-but-modest
findings that score in the 70–79 band.)

**When invoked with `--raw`:** skip the filter entirely. Print every scored finding,
regardless of confidence. The `[confidence X]` tag stays on each finding so the reader
can still see the score. Section headers and ordering rules are unchanged.

Print to terminal as GitHub-flavored markdown, in **this exact structure**:

```
## Verdict
<APPROVE | REQUEST CHANGES | COMMENT> — <one-sentence justification, <=25 words>.

## Summary
2–4 sentences describing what the PR actually does. Plain prose, no bullets.
Do NOT restate the PR title or body verbatim; this is your interpretation of the diff.

## Findings

### Critical
- `path/to/file.ext:LINE` — <one-line problem statement> `[confidence 85]`
  <2–4 sentence explanation: why it's wrong, what it'll do at runtime>
  **Fix:** <concrete suggested change — code block if non-trivial, sentence otherwise>

### Major
Same per-finding shape as Critical. Design issues, missing edge cases,
project-convention violations (per CLAUDE.md), test gaps for risky changes.

### Minor
Same per-finding shape. Local issues that don't block merge but should be addressed.

### Suggestion
Optional improvements. One-liner per finding — no multi-paragraph explanations.
Format: `- \`file:line\` — <suggestion> \`[confidence X]\``

Within each section, order findings by **confidence descending**.
Omit any severity section that has zero surviving findings (the active filter is `<70`
by default, none under `--raw`). Do not print empty headers.

## Discussion Context           <!-- PR mode only; omit entire section in branch mode -->
Use the pre-fetched <comments>, <review_comments>, and <prior_reviews>.

- **Resolved by this PR** — concerns raised by humans that the diff addresses.
  Format: `> <quote or paraphrase> — @<author>` followed by `✅ <how the diff resolves it>`.
- **Still unaddressed** — concerns raised by humans that the diff does NOT address.
  Format: `> <quote or paraphrase> — @<author>` followed by `⚠️ <what's still missing>`.

Omit either subsection if it's empty. Omit the whole `## Discussion Context` heading
if both are empty (e.g. brand-new PR with no comments yet, or branch mode).

## Footer
End with one line. The wording depends on whether `--raw` was passed:
- Default mode: `Findings: N total, M after the confidence >= 70 filter.`
- `--raw` mode:  `Findings: N total (no filter applied; --raw).`

## Empty-case override
Trigger condition depends on mode:
- Default mode: zero findings AFTER the `<70` filter AND no unresolved discussion items.
- `--raw` mode: zero findings AT ALL (no filter to fall back on) AND no unresolved
  discussion items.

When the trigger condition holds, replace the entire output above with exactly:

    ✅ Clean — nothing to flag <at confidence >= 70 | in raw mode>.
    <one sentence on what the PR does, for confirmation>

(Pick the bracketed phrase that matches the mode.) …and stop. Don't print empty
headers, don't print the verdict, don't pad.
```

**Notes on style:**
- Keep `file:line` citations tight — single backticks, no full URLs.
- For ranged findings (e.g. a whole function), use `file:LINE_START-LINE_END`.
- Code blocks in fixes: use the file's actual language, not pseudo-code.
- Never invent line numbers. If you can't pin a finding to specific lines, classify it
  one severity bucket lower, drop the `:LINE` suffix, and explain in prose where it lives.
- The `[confidence X]` tag is mandatory on every finding (including Suggestions).
  Don't omit it because you're "pretty sure". Pick a rubric number.
- Severity headings are plain words (`### Critical`, etc.) — no emoji, no bold, no colons.
