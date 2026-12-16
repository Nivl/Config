# Draft and create

Steps 7 to 12 of [SKILL.md](SKILL.md). Step 9 is the gate, and Step 10 is the first step that writes
to Jira. "Above" and "below" next to a section name follow the step order, so a section named
"above", such as "Delegated entry" or "Earn every question", may be on
[DISCOVER-AND-SWEEP.md](DISCOVER-AND-SWEEP.md).

## Step 7: Size properly, build the tree

The points rule, applied mechanically so the plan file carries a number the user can argue with.

| Total | Shape |
|---|---|
| under 5 | one issue, no epic, no subtasks |
| 5 to 13 | flat stories and tasks, no epic |
| over 13 | an epic at the root |

A delegated call files exactly one issue whatever this table says, per "Delegated entry" above.

A total under 5 points gets one issue, and a total over 13 points gets an epic at the root. Both
boundaries are numbers so the shape does not move with the run's mood. Size a tree by feel and the
same amount of work becomes an epic over three stories one day and six flat tasks the next.

**Any leaf estimated over 5 splits until every leaf is 5 or under.** A leaf nobody can finish inside
a sprint sits half done at the end of it, and the board then shows one stalled item where three real
pieces of work are hiding.

**A leaf that cannot be split below 8 without producing halves that neither ships alone is a signal
the request is not understood yet.** Say so in the plan file. A bad split files two tickets that have
to be worked together, which is worse than one honest large ticket, because two people can now pick
up half of it each.

**Issue type by intent.** `Story` for user-facing work. `Task` for technical work with no direct user
impact. `Bug` for a defect. `Epic` for the root once the total clears 13. `Bug Subtask` for a
breakdown inside a leaf. A wrong type puts the work outside the board filters and the reports written
for that type, so it goes missing from the views the team actually reads.

**Epic carries no story points.** `customfield_10028` is not on the Epic create screen. Epic has
`customfield_10503`, Eng Weeks, in its place. Derive Eng Weeks from the total points and label it as
derived in the plan file. An unlabeled derived number reads as an estimate somebody stands behind,
and then a roadmap rests on arithmetic nobody checked.

**The subtask type is `Bug Subtask`, id 10032.** `Subtask`, id 10014, is the canonical type and it
has one issue in all of GRO against 2334 for `Bug Subtask`. Filing `Subtask` would run against the
grain of the project and would likely fall outside board filters written for `Bug Subtask`, so the
subtask would exist and nobody would see it on a board. The cost is a thinner create screen, and
Step 10 handles that.

## Step 8: Draft every description

`writing-work-docs` authors every description, every summary and every comment this run produces. Do
not restate its rules here. Two copies of a voice rule drift apart, and the run then follows
whichever copy it happened to read last.

[TEMPLATES.md](TEMPLATES.md) carries the five templates, the shared rules and the rendered-length
cap. Read it before drafting, since picking the template from the issue type and the intent is the
first decision in this step. Hand the template to `writing-work-docs`. Let it invent a shape and the
tree arrives with five different section orders in it, so no reader can skim two tickets the same
way.

[JIRA-FORMAT.md](../work-on/JIRA-FORMAT.md) holds the two format rules that bind while the text is
being written, the no-hard-wrapping rule and the rule that headings start at `##`. Read it here and
not at Step 11. Both rules govern how the text is composed, so the Step 9 gate locks in whichever
way they were followed, Step 10 sends exactly that, and Step 11 then finds a mangled description it
is forbidden to restore. There is no saved original to put back on this path, because the issue is
new.

Three of the five templates came from the request. Those are the feature story, the bug and security
shape with its Stats block and its 1-to-5 likelihood rating, and the technical debt shape. Two more
exist because the request did not specify them, the Epic shape and the Bug Subtask shape.

**A number nobody ran is a `TODO(user):` line carrying the query.** Record every such line as it is
drafted, with the issue it will land in and what would resolve it. Step 12 reads that list out.
Written as prose the same number reads as a measured claim, and the next reader treats it as
evidence.

**That line is where a number ends up and never the first place it lands.** Every number owes an
attempt before it becomes one. The probes owe the odds rating theirs, and
[../work-on/DB-QUERIES.md](../work-on/DB-QUERIES.md) owes every number a query would answer both a
check for a skill that runs SQL and an ask. Only the two endings that file names resolve a number to
a `TODO(user):` line, meaning an explicit decline or an explicit proceed-without, and silence is
neither one. Reaching for the line first ships a triage block whose numbers nobody tried to get, and
to the assignee reading it that is indistinguishable from one somebody tried and could not.

### The publish override, declared once for the whole run

`writing-work-docs` refuses to publish in three separate places, and a run that overrides one and
not the others gets blocked by whichever copy survived. This publish override covers all three, for
every step of this skill:

- its **Publishing** section, which says never publish anything,
- its **Hard rules** bullet `**Draft only.** Produce paste-ready text and stop.`,
- the **enumerated command list** under Publishing, which names `acli jira workitem create` as a
  distinct entry from `edit`. `open-ticket` performs the create.

Take everything else it says verbatim. This override is about who presses the button and not about
its prose rules, and its `TODO(user):` behavior in particular stays exactly as written. Read it
wider than those three and the run loses the voice rules that make a ticket readable, which is the
reason `writing-work-docs` is in the pipeline at all.

## Step 9: The plan gate

Write `<scratch>/open-ticket-<slug>-plan.md`.

The slug is two or three lowercase words from the requirement, joined by hyphens, matching
`^[a-z0-9][a-z0-9-]{0,48}$`. Derive it once in Step 1 and reuse it for every file the run writes.
Validate it against that pattern before it reaches a path, because it becomes part of one and the
requirement is text somebody else wrote.

Keying the file by slug is what keeps two runs apart. Share a filename and the second run silently
reads the first run's plan, then files somebody else's tree under the current user's name.

The file carries everything.

- the tree, with type, summary, points and parent for every node
- the resolved project, sprint, board and assignee, each labeled with how it was inferred
- the runner-up project from Step 2
- every dedup query that ran and what it returned, including Q0's control hit
- the full drafted description for every node
- every `TODO(user):` line
- every query handed over and not yet run, with the absolute path of the file holding it
- anything Step 4 could not find a real path for
- the odds-of-triggering rating on every defect node, with the reader's rationale behind it, the
  probe digests when the probes ran, the reason they were gated off when they did not, and whichever
  half lost the disagreement

Show it and wait. **One yes covers the whole run.** Nothing is created before it, and after it
creation proceeds with no further prompts. A second gate partway through creation would ask a human
to approve a tree that half exists, and the half already filed cannot be taken back, so the approval
would be about nothing.

**What counts as that yes is "The Step 9 gate on every agent" in [SKILL.md](SKILL.md).** Show the
plan file and ask the user. Your references page says how the question looks on your agent and how
a question nobody can answer shows.

**Offer edit as a response, not only yes or no.** A wrong split or a wrong assignee is cheap to fix
here and expensive afterwards, because a filed issue keeps its key, its notification and its sprint
placement whatever happens to it next.

**A still-open query makes the number itself one of the gate's answers.** The four responses are yes,
no, edit, or the result of a query the plan file lists as unrun. A yes taken while one of those is
still open is `DB-QUERIES.md`'s explicit proceed-without, so say that is what the yes will mean
before taking it, and the `TODO(user):` line then ships because somebody chose it. Read a yes as
silent consent to an unmeasured Stats block instead, and the run files exactly the untriaged ticket
the ask existed to prevent.

The one-line nag from that file keeps its own message. This is the gate listing what is still open,
which the plan file does for everything else too. It is not the ask riding along on the gate.

## Step 10: Create

[CREATE-FIELDS.md](CREATE-FIELDS.md) carries the complete parameter list, the create-screen table,
the per-type recipes, the exact field ids and the two never-write ids. Read it before the first
create, not after one fails. None of the field shapes is restated here.

The logic that stays in this file.

**Parents first, top down.** Epic, then stories and tasks, then subtasks. A child needs its parent's
key, so a bottom-up order reaches the subtask with no parent to point at and files it unparented,
where the epic's board never counts it.

**Partial failure stops the run.** Record every key created so far, report them, and do not retry
blind. A half-built tree that a retry duplicates is worse than a half-built tree that is reported,
because the duplicates carry real keys and somebody has to work out by hand which half is which.

**A refused write aborts with `JIRA_WRITE_DENIED`**, never with `JIRA_UNAVAILABLE_NO_TOOLING`. The
tooling is present here and the write was refused, so the remedy is a permission or a project
setting. The two codes are kept apart because reporting the wrong one sends the user to
re-authenticate a connection that was working.

## Step 11: Read back and verify

Read every created issue back. Confirm the description rendered, and confirm every field that type
actually carries landed. A conversion that half worked leaves literal `##` and `**` sitting on a
ticket where everyone can see them.

[JIRA-FORMAT.md](../work-on/JIRA-FORMAT.md) carries what survives the markdown-to-ADF conversion and
the read-back check itself. It is the single copy of the conversion table and of the read-back
procedure, and neither is restated here.

**Scope the check to the issue type.** An `Epic` has no points and no sprint to check, so reporting
them as missing would send the user hunting a field that never existed on that screen. A
`Bug Subtask` has neither a sprint nor a create-screen assignee. Read the set for each issue off that
type's column in the create-screen table in [CREATE-FIELDS.md](CREATE-FIELDS.md). The two-call table
in the same file has rows for `Bug`, `Epic` and `Bug Subtask` alone, so a `Story` or a `Task` has no
row there, and looking for one sends the check back to one fixed list for every type, which is the
thing this scoping exists to prevent.

**Three outcomes, never two.** Verified, could not read it back to verify, or failed.
Unverified is its own outcome and it never folds into either of the other two. Carry whichever one
it was into Step 12 in those words. An unverified write is the thing the user most needs told,
because nothing previewed the rendered result and a half-converted description looks exactly like a
verified one from here.

**Do not restore or delete anything on a failed check.** Report it and stop. `JIRA-FORMAT.md` bans
restoring on a maybe, and the reason is stronger on this path, because a false-positive read-back
would destroy work no human has ever seen.

## Step 12: Final report

**The run ends with this report and it is its own message.** Folded into a next-steps offer it gets
skimmed past, and it is the only place a run with one gate accounts for everything it wrote after
that gate.

- every key created, with its type, its summary, its points and its parent
- the browser link for each
- the resolved project, sprint, board and assignee, and how each was inferred
- the verification outcome per issue, in the three words from Step 11
- every `TODO(user):` line that shipped, with the issue it landed in
- the two knowingly unproven writes, and whether each held this run. They are the sprint write shape
  and the `Bug Subtask` assignee. [CREATE-FIELDS.md](CREATE-FIELDS.md) is the single copy of why each
  one is unproven and of what to do about it.
- the plan file path, since it stays on disk

**Zero shipped `TODO(user):` lines is stated and never omitted.** Say there were none. A missing
section reads identically to a forgotten one, and the reader cannot tell which one they have.

