# Step 3a to 3d: Classify, build and post the review

SKILL.md Step 3 points here. It decides whether there is anything to post, and it holds the
Step 3c.7 human-review gate, which runs between Step 3c and Step 3d. Never reach Step 3d without
that gate's approval.

## Contents
- Step 3a: Classify each surviving finding as INLINE or GLOBAL
- Step 3a.5: Identify ticket notes worth surfacing
- Step 3b/3c: Build the global body and each inline comment
- Step 3d: Post the review (one API call)

### Step 3a: Classify each surviving finding as INLINE or GLOBAL

A finding is **INLINE-eligible** if ALL of these hold:

- `file` is a single, valid path that is in the PR's changed files. Verify with:
  ```
  gh pr diff <PR> --name-only
  ```
- `line_range` parses to a `<start>..<end>` (or single line) range with `start <= end`.
- The lines lie inside an actual diff hunk on the **RIGHT side** (i.e. added or context lines
  in the new revision). If a finding's lines are not in the diff hunks at all, the GitHub API
  will reject the inline comment, so demote to GLOBAL.
- The finding describes a defect at that specific location, not a cross-cutting / architectural
  concern that happens to be visible there.

A finding is **GLOBAL** if any of those checks fails — typical reasons:

- No file or no usable line range
- Lines aren't in the diff hunks
- Concern spans multiple files
- It's architectural ("split this into a separate module"), about missing tests, missing docs,
  or otherwise too broad to anchor at one location

Don't be overly aggressive demoting to GLOBAL: the whole point of inline comments is reviewer
ergonomics. When in doubt, prefer INLINE if a single line range is identifiable.

### Step 3a.5: Identify ticket notes worth surfacing (no "all clear" roll-call)

Build `tickets_examined` = union by `id` of the `tickets_examined` arrays returned by the two
in-depth-review sub-agents (each entry has `id` and `status` ∈ {`ok`, `gaps`, `unread`}). For
each `id`, `status` is `gaps` if any instance reported gaps, else `unread` if any reported
unread, else `ok`.

From that, derive ONLY the notes worth showing a human. Never emit a roll-call of what passed:

- **Above-threshold ticket gaps** are already Code review findings (category `ticket`, prefixed
  `[<ticket_id>]`). Do NOT repeat them in the Tickets examined section.
- **Sub-threshold ticket observations** = the `sub_threshold_ticket_notes` retained in Step 2
  (ticket findings that scored < 60) — an AC a reviewer flagged that did not clear the >=60 bar.
- **Unread/unverified tickets** = any `id` whose aggregated `status` is `unread` (no instance
  could read it).

Set `ticket_notes_present` = true if there is at least one sub-threshold observation OR at
least one unread ticket. Tickets with `status: ok` and no sub-threshold note contribute
nothing and are never named.

### Step 3b/3c: Build the global body and each inline comment

The global body must start with the disclosure line verbatim, never repeats internal mechanics
(confidence numbers, agreement counts, source skills, or the convention-file name a finding
cites), and never emits a section with nothing in it. See [POST-BODY.md](POST-BODY.md) for the
exact template, the confidence-label mapping, the rule-attribution rule, and the formatting
rules (pluralization, the bold-marker rule, section order, ticket/approach tagging) that both
the global body and each inline comment follow.

### Step 3d: Post the review (one API call)

Reached only after the Step 3c.7 gate has approved (all findings, or the kept subset). Fetches
the PR head SHA, builds the single JSON payload (`event=COMMENT`, never `APPROVE` or
`REQUEST_CHANGES`), posts it as one atomic write, and demotes any inline comment GitHub rejects
with a 422 to GLOBAL rather than dropping it. See [POST-BODY.md](POST-BODY.md) for the exact
commands and payload. This is the only PR review this skill writes — see [CONSTRAINTS.md](CONSTRAINTS.md) for
the exact posting conditions.
