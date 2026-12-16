# Step 2: Confidence scoring

Used by Step 2 of [SKILL.md](SKILL.md). Step 1 has returned, and every role result is in hand.

### Step 2.0: Account for every launched role BEFORE pooling anything

Build `roles_launched` = `roles_by_instance["1"]` from the workflow's return (after the gates and any
`--roles` subset). Then, for each entry of `results`, classify it:

- **Reported** — `findings` is an array. An empty array is a role that ran and found nothing, and
  it is reported, not missing.
- **Missing** — `findings` is `null`. The workflow already retried that role once, so `null` means it
  returned nothing twice.

Record every missing one in `roles_missing` as `{ role, reason: "returned nothing after one retry" }`.
There is no "no notification received" cause any more, and no "launch failed" cause either. The
barrier resolves every role before the call returns, so nothing is still running when you read the
result, and a role that could not be dispatched at all is the no-fanout abort in Step 1 rather than a
`roles_missing` entry. If every role is `null` at once, say in the report that the agent type likely
did not resolve, because eleven independent deaths is not the plausible reading of that pattern.

**NEVER FABRICATE A MISSING ROLE'S OUTPUT.** This is the sharpest rule in this step. When a role
does not report, the correct output is a hole, explicitly labelled. Do not:

- write findings you think that role *would* have found;
- infer its verdict from the other roles' results;
- run its lens yourself in the parent and present the result as that role's report;
- reuse a previous iteration's output for it.

A hole is a fact about the run. Filling it in converts "we did not check" into "we checked and it
was fine", which is the single most damaging thing this skill can emit. If you catch yourself
reasoning about what the missing role would have said, stop and record it as missing.

**A missing role is NOT a clean role.** Never treat a non-response as `NO_ISSUES_FOUND`, and never
describe coverage you did not get. Concretely:

- If `roles_missing` is non-empty, the review is **partial**. Say so in the output, name the roles,
  and never emit a bare "no issues found" that implies the full set ran.
- Do not assert or imply a conclusion that depends on a role that did not report. If Role #7 never
  returned, the review has NOT cleared the diff on security. It is silent on security.
- Report the partial result anyway. A review missing one role is still useful. A review that
  silently claims completeness it does not have is worse than no review. Three honest roles beat
  eleven invented ones.

**There is a floor under partial.** Some roles missing is **partial**, a degraded review that is
still a real one, and it belongs in the output exactly as above. Zero roles launchable because a
fan-out capability is absent (the Fan-out prerequisite in [SKILL.md](SKILL.md)) is not **partial**. It is **impossible**, it aborts per Step 1, and it never
reports through this channel, because a run that launched nothing has no coverage to be honest
about. Every role launched and every one missing is still **partial**, because the launch itself
worked. Zero roles launched for any other reason is not **complete** either. Record every role you
could not launch in `roles_missing` with the launch failure as its reason, which makes the run
**partial**.

`roles_missing` is a required field of the Step 4 output even when empty.

### Step 2.1: Pool and score

Once the workflow has returned, with every role classified in Step 2.0:

1. Before pooling, scan every reviewer response: if a response begins with
   `TICKET_REVIEW_UNAVAILABLE:` or `TICKET_REVIEW_SKIPPED:`, set it aside to populate
   `ticket_review` (Step 4). It is NOT a finding, so do not pool it or send it to a scorer.
   Then pool every remaining non-clean response (each is a list of findings). `NO_ISSUES_FOUND`
   from any role is an empty (clean) response.
2. **Pre-score deduplication** — group findings that look like duplicates (same file +
   overlapping line range + substantially the same problem). For each group, keep one canonical
   entry and record **`role_agreement`** (how many of the role outputs raised it).
   Highest severity in the group wins. **`citation_verified` merges downward**: if ANY member of
   the group has `citation_verified: false`, the canonical entry carries `false`. Never let a
   verified member's `true` overwrite an unverified member's `false`. Merging is not verification.
   The pessimistic direction is the only safe one here, because callers exclude
   `citation_verified: false` outright and an upward merge would silently smuggle an unverified
   citation past that exclusion.
3. **Launch the scoring sub-agents in parallel, in BATCHES of about ten findings each**, all in
   a single message. **Delegate each scorer on the scoring tier your references page names.** Do
   not let it inherit the session model either.

   **Batch, rather than one agent per finding.** A measured instance raised 54 unique findings,
   which under the old one-to-one shape meant 54 concurrent scorers, and 53 of them never
   reported. That instance's findings were all `unscored`, which is below every caller threshold,
   so a complete review was thrown away by its own scoring stage. [COLLECTING.md](COLLECTING.md)
   also owes at least as many collecting turns as agents launched before its give-up counter may
   arm, so 54 scorers bought 54 turns of polling in the orchestrator that then had to aggregate.
   Ten per batch turns both numbers into single digits.

   **Group a batch by file where the findings allow it**, so one diff excerpt serves several
   findings rather than being pasted once per finding.

   What batching must not change is that a different model scores than proposed. That is the
   invariant below, and the batch size has nothing to do with it. Nothing here or in
   [SCORING.md](SCORING.md) ever asked for one agent per finding.

**Collect the scorers exactly per [COLLECTING.md](COLLECTING.md)**: here, the "agent" is the
scorer you just launched, and a scorer that never reports leaves its finding `unscored: true`
with `confidence: null` (see below) instead of any `roles_missing`-style list.

   Scoring one finding against the rubric is a small, structured judgment
   with the diff and AGENTS.md handed in, not open-ended reasoning, so a cheap tier is enough
   for it. Give each scorer, per finding in its batch:
   - The finding (file, line, severity, description, suggested fix)
   - The path of every AGENTS.md / CLAUDE.md file referenced by any reviewer that raised it
   - The diff for the relevant lines
   - The `role_agreement` count

   **Tell the batch to score each finding against the rubric alone, never against its
   batch-mates.** This is the one risk batching adds and it does not announce itself. A scorer
   holding ten findings can rank them, scoring the worst of the ten low and the best high, and
   return ten numbers that are internally sensible and wrong against
   [SCORING.md](SCORING.md)'s bands. The bands are absolute. A batch of ten weak findings scores
   ten low numbers, and a batch of ten strong ones scores ten high numbers, and neither outcome
   is evidence the scorer erred. Say so in the prompt, and require one score per finding with the
   finding's own identifier beside it rather than a ranked list.

   **The scoring stage is MANDATORY and is not yours to perform.** Confidence is a second-stage
   judgment by a different model than the one that proposed the finding. That two-stage split is
   the whole reason a confidence number means anything here.

   - **Never self-assign a confidence value.** If you find yourself writing a score without
     having spawned a scorer for that finding, you have collapsed the two stages into one model
     grading its own work, and the number is worthless.
   - **A reviewer-authored confidence value is not a score.** Roles emit `severity`, which is
     theirs to judge. If a role also emits a confidence number, DISCARD it and score the finding
     properly. Never pass a role's own number through as the score.
   - **Count findings scored, not agents spawned.** Record `findings_scored` and compare it to the
     number of unique findings after dedup. They must be equal. Under batching `scorers_spawned`
     is roughly a tenth of that and says nothing about coverage, because one batch that returns
     eight scores for the ten findings it was given leaves two findings unscored while the agent
     itself reported. Keep recording `scorers_spawned` for the run log, and never compare it to
     the finding count.
   - **A finding with no score is `unscored`, not confident.** Set its confidence to `null`,
     mark it `unscored`, and treat it as BELOW every caller threshold. It must never be posted
     or reported as a finding. List it separately as unscored so the gap is visible. This is
     per finding rather than per agent, so a batch that comes back short leaves exactly the
     findings it omitted unscored and the rest of its batch keeps its scores.
   - If `findings_scored` is 0 while unique findings exist, the run is **degraded, not clean**:
     emit `scoring.complete: false`, report every finding as unscored, and say plainly that no
     confidence filtering happened. A scoring stage that cannot spawn anything at all looks like
     Step 1's no-fanout abort. It is not one. Step 1 checked for delegation before it launched
     its roles, so delegation is present and the real reason lies elsewhere.

   Skipping this stage is not a shortcut, it is a correctness failure. It has already produced a
   fabricated finding that scored 100 and survived the filter, because the model that invented the
   precedent was also the model that graded it.

Score each finding against the rubric in [SCORING.md](SCORING.md), including the citation
hard-cap and the ticket/motivation scoring specifics there.

