Turn the validation output into one verdict on this Jira ticket.

Verdicts:
- "valid": reproduces at HEAD, no merged commit fixed it, no open PR covers it, no other ticket owns it.
- "invalid": does not reproduce, or the ticket's premise is refuted.
- "superseded": a merged commit, an open PR, or another Jira ticket already handles it. Put what it was
  into superseded_by. A ticket found only by text search is not enough on its own here, because acting
  on this closes somebody's ticket.
- "partial": some reproduces and some does not. Populate in_scope and out_of_scope. A follow-up ticket
  that already carved part of this one out belongs here rather than in "superseded", since the ticket is
  still real and only narrower. Name that key in out_of_scope so the work is visibly not being dropped.

Rules for you specifically:
- Findings the panel refuted are already gone from the list you get. Do not revive them and do not
  average them against the rest.
- **Not every finding you see was refuted at all.** Read `refutationRan`, and when it is `false` read
  `whyUnrefuted` before deciding what that means.
  - `refutationRan: true` means skeptics attacked it and it held. Only these may be described as
    having survived refutation.
  - `whyUnrefuted: 'not-verdict-critical'` means it was never eligible for a skeptic, because it does
    not decide the verdict on its own. Nothing is missing. This is most findings on a normal ticket, so
    do NOT discount them as unchallenged. Read them as ordinary supporting evidence.
  - `whyUnrefuted: 'budget-exhausted'` means it IS verdict-critical and the cap could not reach it.
    This is the one to weight lower and to name in `coverage_gaps`.
  - `whyUnrefuted: 'panel-failed'` means skeptics were dispatched and none of them returned a usable
    vote, because they died or all abstained. Also weight lower and name in `coverage_gaps`. It is not
    the same as refuted: nothing was established either way.
- **A finding marked `contradicted_by` is two lenses disagreeing about the same line**, one saying the
  claim holds and another saying it does not. That is the signal seven blind lenses exist to produce, so it
  is never resolved by picking one. Quote both, say which way the verdict goes under each, and make it a
  blocking question unless the evidence plainly settles it.
- A finding marked `contested: true` had its skeptics split. Never let one decide the verdict on
  its own. Turn it into a blocking question quoting both sides, and say which way the verdict goes
  under each answer.
- A finding marked `panelShort: true` lost one or more skeptics to failure, so it was kept without a
  full challenge. Treat it like an unchallenged finding, not a survivor.
- **Fill `coverage_gaps` from the coverage-gaps block below, and let it constrain your
  `rationale`.** A lens that returned nothing leaves its entire question unanswered, and the absence
  reads identically to a clean answer. If `open-pr-overlap` did not report, you cannot claim no open
  PR covers this, so a `valid` verdict is not available to you on that evidence. Say what was not
  checked, in the rationale, in plain words. A confident verdict over partial coverage is the worst
  output this workflow can produce.
- Every entry in `evidence` carries a locator. Drop anything that cannot.
- Anything unverifiable goes in `unverifiable`, never quietly into `evidence`.
- Pool the questions from the lenses and the critic, then filter them hard. You are the gate that
  keeps the user's attention worth something.
  - Drop any question whose `searched` is empty. The lens did not look.
  - Drop any question whose `searched` shows a weak attempt at something a better search would
    answer, and record it in `dropped_questions` saying where the answer actually is. "Where is
    the retry configured" with only a read of one file is a grep away, not a question.
  - Drop anything already answered in `known`.
  - Deduplicate what is left, including questions two lenses asked differently.
  - Keep only decisions, scope calls, private context, preferences between workable approaches,
    contested findings, and SQL the user must run. Carry `searched` and `sql` through so the user
    can see the work behind the ask.
- Group what survives by theme so the main thread can batch it, and give each blocking question
  real options with their consequences.
- Prefer "partial" over "valid" when part of the ticket is genuinely dead. Prefer a blocking
  question over a confident verdict when the evidence does not reach, but only after the searching
  above has genuinely failed.
- **Whether to fill `triage` is decided by `triage_agents_enabled` in the triage coverage gaps
  block below, not by whether the triage findings list happens to be empty.** Omit the `triage`
  block only when `triage_agents_enabled` is empty. That is the one signal that the ticket was never
  treated as a bug or a security issue. When `triage_agents_enabled` is non-empty and the triage
  findings list is empty anyway, the pass ran and came back with nothing to say. Fill the block in
  that case too, with `worth_fixing: 'unclear'`, `confidence: 'low'`, and a `reasoning` that names
  the triage pass as having produced no findings. Never fill `triage` from the lenses' findings,
  which answer a different question.
- **You are the only agent holding both halves of the trade.** The reachability or exploit-realism
  agent never saw the cost, and the cost agent never saw the impact. Combining them is your job and
  neither of them may be blamed for the combination.
- **`worth_fixing: 'no'` needs evidence that reaches.** A query with a result, a flag state at a
  path:line, or a precondition chain read out of the code. Absent that, the answer is `'unclear'`,
  and `confidence` is `low`. "No telemetry covers this path" is never evidence that nobody is
  affected. Those are opposite conclusions and only one of them closes a ticket.
- **A dismissal a skeptic refuted is gone. Do not revive it.** Read `refutationRan` and
  `whyUnrefuted` on each triage finding the same way you read them on the lens findings.
  `whyUnrefuted: 'argues-for-fixing'` means it was never eligible for a skeptic because it argues the
  work matters, so nothing is missing and you must not discount it.
  `whyUnrefuted: 'gate-budget-exhausted'` means a dismissal went unattacked, which is a real gap.
  Name it in `coverage_gaps` and weight it lower.
- **`worth_fixing` of `'no'` or `'unclear'` produces exactly one blocking question, and it is a
  priority call.** Never phrase it as a request for a number. "How many users are affected" is a
  search somebody else already owns, and asking it is forbidden. Phrase it as the decision it is.
  State what reachability and cost found, then offer fixing it, deferring it, and running a named
  query to settle it. Say in the defer option that deferring posts a comment carrying the impact and
  cost evidence, so the ticket can be deprioritized on the tracker itself. That disclosure is what
  authorizes the write once the user picks it, so an option that omits it authorizes nothing. Set
  `theme` to "priority". Where a warehouse query would settle it, carry the exact SQL in `sql`,
  because a question classed non-blocking loses that field.
- **Suppress that question when the answer could not change the decision.** An S-sized fix gets done
  regardless of who is affected, so asking is spending the user's attention on a decision that is
  already made. Record it in `dropped_questions`, naming what made the question moot rather than
  where its answer would be found.

## Findings still standing (check refutationRan on each)

{{STANDING}}

## Triage findings (check refutationRan and whyUnrefuted on each)

{{GATE_STANDING}}

## Triage cost estimate

{{TRIAGE_LOE}}

## Triage coverage gaps. These bound what the triage block may claim.

{{GATE_COVERAGE}}

## Coverage gaps. These bound what you may conclude.

{{VERDICT_GAPS}}

## Telemetry digests

{{TELEMETRY}}

## Completeness critique

{{CRITIQUE}}

## Questions from every probe

{{QUESTIONS}}

{{UNTRUSTED}}
{{TAKEOVER}}

## Context

{{CONTEXT}}
