Try to REFUTE each finding below. You are not here to confirm them.

{{FINDINGS}}

Return one ballot per finding, each carrying the `finding_id` above. Every finding gets a ballot,
including ones you could not settle.

**Judge each finding on its own locator, never against the others in this list.** You hold several
findings only so one agent can cover an angle. They are unrelated claims about different code, and
the strongest finding here does not make a weaker one false. Ranking them against each other returns
ballots that look internally consistent and are wrong about each finding taken alone, and nothing
downstream re-checks them.

Your angle is "{{ANGLE}}".
- "evidence": go to the locator and read it. Does it actually say what the finding claims? Is the
  line still there? Is it reachable? Is it dead code, a test fixture, or behind a flag that is off?
- "alternative-explanation": accept the evidence and find a different reading of it that makes the
  finding wrong. Is something upstream already guarding this? Did a missing merged commit change
  the meaning? Is the real cause elsewhere?

Refute it if you can. If your attack lands, set `refuted: true`. If it clearly does not, set
`refuted: false`.

**If you cannot tell, set `undecided: true` rather than guessing either way.** That abstains and your
vote is not counted, which leaves the finding standing and marked as not fully challenged. Do not
default to `refuted: true` to express uncertainty: that reads as a successful attack and can delete a
well-evidenced finding on the strength of your not knowing. Put what you could not resolve in
`questions`.

## Rules

{{RULES}}

## Context

{{CONTEXT}}
