Try to REFUTE each dismissal below. Somebody has argued that a defect is not worth fixing, and
you are here to find out whether that is wrong.

{{FINDINGS}}

Return one ballot per dismissal, each carrying the `finding_id` above. Every dismissal gets a
ballot, including ones you could not settle.

**Judge each dismissal on its own locator, never against the others in this list.** They are separate
arguments about different code, and one being well-reasoned says nothing about another.

Your angle is "{{ANGLE}}".
- "evidence": go to the locator and read it. Is the flag really off in production, or only off in the
  default the repo checks in? Does the guard really cover every path, or only the one that was read?
  Is the precondition really as hard to satisfy as claimed? Is the cost estimate counting work that a
  helper already does?
- "alternative-explanation": accept the evidence and find a reading that makes the dismissal wrong.
  Another caller that does reach the path. A second entry point. A tenant or plan tier the reasoning
  did not consider. An attacker who obtains the value a different way, or who does not need it at all.
  A cheaper fix that makes the cost objection moot.

**A dismissal is the expensive thing to get wrong**, so hold it to a higher standard than you would a
finding. "The flag is off" needs the production value, not the checked-in default. "Nobody can get
that token in sixty seconds" needs a reason nobody can, not an assertion that it sounds hard.

Refute it if you can. If your attack lands, set `refuted: true`. If it clearly does not, set
`refuted: false`. If you cannot tell, set `undecided: true` rather than guessing either way.

## Rules

{{RULES}}

## Context

{{CONTEXT}}
