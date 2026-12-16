# Constraints

These bind every step of SKILL.md. Your agent's `references/` page names the tiers and tools
behind them. It never relaxes one.

- **At most one PR review per run.** The orchestrator posts a single `POST .../pulls/<PR>/reviews`
  call (which atomically carries the global body AND all inline comments), only when there is
  at least one surviving finding >= 60, at least one surviving approach finding (Step 2.7), OR
  at least one unaddressed prior concern. When all of those are empty, the orchestrator posts
  no review (a sub-threshold ticket note alone is not enough to post). A run that aborted for no
  fan-out posts nothing regardless of how many findings the instances that did work returned. The
  only other writes the orchestrator may make are the opt-in in-progress comment (Step 0.7) and its
  later deletion (Step 3e). Beyond those: no `gh pr edit`, no other comments, no second review.
- **Posting is gated on human approval (Step 3c.7).** Whenever there is something to post, the
  assembled findings are first written to `pr-review-<PR>-comments.md` in your scratch directory, one block
  per finding split by `=============` dividers, and the run pauses. Only the findings the user
  approves are posted; a declined gate posts nothing. This makes the skill interactive. A
  headless run stops at the file with nothing posted, which is the intended safe default. A run
  that aborted for no fan-out writes no file and does not pause. There is nothing it could offer
  for approval. The clean-PR path (nothing to post) does not write a file or pause.
- **The review event MUST be `COMMENT`.** Never `APPROVE`, never `REQUEST_CHANGES`. This skill
  comments; it does not gate merges.
- **Sub-agents are read-only with respect to GitHub.** They invoke `in-depth-review` or
  `gh-style-review` (both write-free) and just relay scored findings back. If any sub-agent
  appears about to issue a GitHub write, abort the entire orchestration and surface to the
  user. Do not proceed to post the merged review, since the inner skill could have posted
  from a sub-agent. **The approach and nuanced agents (Step 2.7) are read-only too,** with the same
  forbidden-write list; abort the orchestration if either appears about to write to GitHub.
- **Sub-agents are read-only in the WORKING TREE as well.** Separate rule, separate failure. Every
  sub-agent shares this checkout, so none of them may edit a file or run `git checkout -- <path>`,
  `git checkout .`, `git restore`, `git reset --hard`, `git clean`, `rm`, or `git push`. Two runs
  lost work before this was written down, and both times the agent was trying to run a negative
  control. Negative controls belong here, at the orchestrator, because it owns the tree.
  `git status` is not enough to detect a violation. A revert-and-restore reads clean before and
  after, dirty only in the window between, so a status check that runs when the fan-out returns
  sees nothing. Probe content instead, for something the diff deleted.
- **The roles run once, with roles 11, 9 and 2 run a second time, inside the `review-roles`
  workflow, plus one gh-style sub-agent.** Start the batch and the gh-style delegation at the
  same time. Do not drop instance 2 for "speed", and do not widen it back to the full set. The
  set is the measured one, per Step 1. Do not nest the roles inside a
  delegated sub-agent again, because a nested agent's results went to the session root and the wrapper
  never saw them, which is the measured defect the workflow exists to fix.
  Do not use only one source. Both prompt structures contribute, and dropping gh-style also
  drops Discussion Context. The pool is deliberately asymmetric in SOURCE, uniform in tier. Do
  not "balance" the sources back to 2 + 2, and do not add a third in-depth instance (see
  [STEP-1-LAUNCH.md](STEP-1-LAUNCH.md)).
- **Comment-punctuation findings are in scope but low priority.** The sub-skills flag comments
  the diff adds or edits that join clauses with ` - ` (space-hyphen-space) or a sentence-splitting
  `:`, per AGENTS.md. These are `suggestion`-severity: keep them if they survive the threshold,
  but never let them displace correctness findings in the posted review.
- **Model and effort policy (cost): pinned in agent definitions, never inherited.** Every agent
  this skill delegates to is addressed by its agent type, and its tier and effort come from its
  definition. Pass no `model` or `effort` to the batch or to any delegation from this
  skill. The roles run as `in-depth-review-role` (roles 4 and 10) and `in-depth-review-role-lite`
  (the rest), the gh-style sub-agent as `pr-review-finder-ghstyle`, the scorer as `review-scorer`,
  and the debate pair splits, the approach proposer below the nuanced judge
  (judging is judgment; proposing is recall). Your references page names each tier.
  **Never let any of these inherit the session model or the session effort.** Inheritance is what
  once let a session at a raised effort silently run the whole fan-out at that effort. What
  protects quality is the >=60
  triangulation and the converge stage, not a bigger model or more
  thinking on every agent.
- **Threshold is 60.** Do not raise or lower it on the fly. This applies to the three reviewers'
  findings only. Approach findings (Step 2.7) do NOT use this threshold. They are gated on
  the two agents *converging* on "needs a code change," not on a confidence score.
- **Approach stage: one pair, agreement is the gate, split tiers.** Run exactly one approach
  reviewer (proposer) + one nuanced agent (judge), once (not once per
  finder), with the judge on the higher tier or effort your references page names. The
  approach reviewer judges design, architecture, and
  code placement only, not bugs, and explores the wider codebase to do so. A finding posts
  only if (a) the pair converges to both "needs change" within the 3-round cap AND (b) it does
  not duplicate a `merged_all` finding with confidence > 50. Approach findings carry
  `source = "approach"` and the `[approach, …]` tag, bypass the >=60 filter, and otherwise post
  through the same single review as everything else. The approach stage runs **regardless of
  `--skip-ticket`.** It is independent of the ticket logic.
- **Flat-pool merging.** Findings from in-depth-review and gh-style-review are merged into
  one pool, dedup'd by file+line+description regardless of source, then filtered. Do not
  keep the two sources separate in the final output (they're attributed via `sources` on
  each finding, but ranking/filtering treats them as one pool).
- **Discussion Context comes only from gh-style-review.** in-depth-review has no equivalent
  block. Do not attempt to synthesize Discussion Context from in-depth-review findings.
- **One PR per run.** This skill targets a single PR; do not iterate across multiple PRs in one
  invocation.
- **No fix application.** This skill posts feedback only. For the iterate-and-fix flow, use
  the `review-and-fix` skill instead.
- **Always produce a non-empty global body when posting.** If every surviving finding is
  inline-eligible (no global findings), the `body` still carries the disclosure line +
  `### Code review` + `Found <N> issue(s):` + the `#### local issue(s)` name list + "I left
  <N> comment(s) directly in the diff for those." If the only thing to post is an unaddressed
  prior concern (no findings at all), the `body` carries the disclosure line + the
  `### Still unaddressed in this PR` section. Never send a review with an empty `body`, and
  never emit a section header with nothing under it.
