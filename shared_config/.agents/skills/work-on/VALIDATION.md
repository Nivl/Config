# Validation workflow

Step 2 of [SKILL.md](SKILL.md), for the wide-surface case only. **Runs once.** There is no round
loop. When the ticket's surface is small, skip this file and investigate inline in the main
thread. SKILL.md Step 2 has the test for which.

- [Why it is shaped this way](#why-it-is-shaped-this-way)
- [What the main thread passes as `args`](#what-the-main-thread-passes-as-args). Build this from Step 1.
- [The script](#the-script). It lives in [work-on-validate.js](../../../claude_new/workflows/work-on-validate.js) and runs as the `work-on-validate` batch. Its `TELEMETRY` array, after the schemas, holds the two probe briefs that the inline path reuses.
- [Reading the result](#reading-the-result). The fields to check before trusting a verdict.
- [Afterwards](#afterwards). What to do with the questions it returns.

## Why it is shaped this way

One reader handed a ticket reads the ticket first, forms the ticket's view of the problem, and
then goes looking for support. Everything it finds fits, because it stopped looking at the point
where things fit. That is the failure this whole phase exists to prevent, and no amount of
"be skeptical" in a prompt fixes it, because the anchor is set before the skepticism applies.

Seven lenses, each pinned to exactly one question and each blind to the others, cannot converge
that way. When six lenses say the problem is real and the seventh finds the open PR that already
fixes it, the disagreement is the signal.

The refute stage is the second half of the same idea. A finding that changes the verdict is
expensive to get wrong in both directions, so it gets attacked by agents whose only job is to
break it, and it survives or it does not get reported as fact.

Anchoring resistance is the only thing this buys. It does not buy better searching, and it is not
a way to farm out questions. Every lens is told to exhaust the codebase before returning a
question, because a question is a round trip through a human and the lens is already sitting in
the repo.

## What the main thread passes as `args`

Build this from Step 1 and pass it as the batch's `args`. Pass it as a real JSON
object, not a string. Every lens gets it, so nothing re-fetches and every lens reasons over
identical inputs.

```json
{
  "ticket": {
    "key": "WMP-837",
    "url": "https://<site>/browse/WMP-837",
    "summary": "...",
    "status": "...",
    "reporter": "...",
    "created": "2026-05-02",
    "description_markdown": "...",
    "comments": [{ "author": "...", "created": "...", "body": "..." }]
  },
  "repo": {
    "root": "/Users/.../Dev/repos/...",
    "branch": "wmp-837-invoice-tax",
    "default_branch": "main",
    "head_sha": "...",
    "range": "origin/main..HEAD",
    "branch_commits": "<contents of work-on-<KEY>-branch-commits.txt>",
    "missing_commits": "<contents of work-on-<KEY>-missing-commits.txt>",
    "missing_stat": "<contents of work-on-<KEY>-missing-stat.txt>",
    "agents_md_paths": [".claude/AGENTS.md", "app/AGENTS.md"]
  },
  "merged_prs": [
    { "number": 812, "title": "...", "merged_at": "...", "url": "...", "files": ["..."] }
  ],
  "open_prs": [
    { "number": 830, "title": "...", "url": "...", "head": "...", "author": "...", "files": ["..."] }
  ],
  "related_tickets": [
    {
      "key": "WMP-901",
      "summary": "Split invoice tax rounding out of WMP-837",
      "status": "In Progress",
      "resolution": null,
      "resolutiondate": null,
      "assignee": "...",
      "url": "https://<site>/browse/WMP-901",
      "relation": "relates to"
    },
    {
      "key": "WMP-844",
      "summary": "Invoices taxed twice on retry",
      "status": "Done",
      "resolution": "Fixed",
      "resolutiondate": "2026-08-04",
      "assignee": "...",
      "url": "https://<site>/browse/WMP-844",
      "relation": "search"
    }
  ],
  "coverage_notes": [
    "resolved PRs for 40 of 137 missing commits; the other 97 touch no path the ticket implicates"
  ],
  "known": [
    { "question": "should this cover trial accounts?", "answer": "no, paid only", "source": "user" }
  ],
  "telemetry": { "datadog": true, "amplitude": false },
  "kind": "bug",
  "kind_because": "issuetype=Task but the description reports a double charge on retry",
  "takeover": { "pr": 830, "head": "wmp-837-invoice-tax", "author": "...", "baseline": "origin/main" }
}
```

`takeover` is absent on every `work-on` run and set only by `take-over`. When present, the caller has
already removed that PR from `open_prs`, and `repo.branch_commits` is the implementation being taken
over rather than evidence about the ticket. The `TAKEOVER` block in the script tells each agent that
reads the code to judge the ticket against `baseline`.

`open_prs` carries `author` because Step 4's superseded path has to name it. Dropping it there forces
a re-fetch after the workflow already returned, which is the re-fetching Step 1 exists to prevent.

`related_tickets` is the tracker's own view of this ticket, which no other source carries. `relation`
separates the two ways an entry got here, and the `ticket-overlap` lens is told to weight them very
differently. A Jira link type means a person connected the two on purpose. `"search"` means a text
query matched, which is mostly noise. Collapsing the two would let a shared word read as somebody's
considered judgement that these are the same bug.

An empty array is a real answer and means the search ran and found nothing worth passing on. If it was
capped or could not run, that belongs in `coverage_notes`, because a lens cannot otherwise tell an
empty result from a search nobody performed.

**No agent runs SQL, and none is told whether anything could.** A warehouse number an agent wants goes
into a question's `sql` field. The main thread pools every one of them and decides how to execute,
trying a SQL skill first and asking the user for the rest. Keeping that decision out of the workflow is
why nothing here needs a probe result passed in.

`telemetry` decides which probes launch. Set each flag from what the ticket actually claims, since
you have read it and the script has not. Datadog on when the ticket asserts something about
production behavior (an error occurs, a rate, a regression, a service failing). Amplitude on when it
asserts something about users (how many are affected, a segment, a funnel, whether a screen gets
reached). Both off for a pure refactor or an internal cleanup, which is the common case. A probe
launched with nothing to ask burns a discovery sequence and returns nothing.

`kind` decides whether the triage agents run and which benefit agent is chosen. `bug` runs
`reachability` and `fix-cost`. `security` runs `exploit-realism` and `fix-cost`. `other` runs neither
and the verdict's `triage` block is absent, which is not the same as empty. Set it from your own read
of the ticket rather than from `issuetype` alone, and in doubt set `bug`, because two extra agents is
cheaper than an assessment nobody notices was skipped. `kind_because` is a deliberate audit trail
rather than an input anything downstream reads programmatically. It lets every lens see that the
classification call was made and on what basis, since it rides in `args` next to `kind` and is what
Step 1 states in the handoff. Record the evidence that decided the call, especially when it
overrides what `issuetype` alone would suggest, which is what the example above models.

`coverage_notes` carries anything Step 1 capped, so a lens can flag when a skipped commit is the
one that mattered. `known` carries anything the user already settled, either earlier in the
conversation or during an inline pass that escalated to the workflow. It is usually empty. Its job
is to stop a lens asking something already answered.

## Every agent call pins its own model and effort

The model names in this section are the Claude tiers [work-on-validate.js](../../../claude_new/workflows/work-on-validate.js) pins. Codex and
Gemini run each stage on the model their references page maps that tier to, and the reasons below
for which stage gets more effort hold on every agent.

Both are pinned at each of the seven `agent()` calls in [work-on-validate.js](../../../claude_new/workflows/work-on-validate.js) rather than left
to inherit. An unset `model` or `effort` takes the session's, so validation cost would track
whatever the user last typed into `/effort`. That is what `docs/research/pr-review-cost-efficiency/EFFORT.md` found in the review
skills, and the fix there was a per-agent pin.

The tiers differ by what the stage does:

- **Lenses at `medium`.** A lens is a recall task. The measured effort sweep in that file scored
  recall 86.4-90.9% across low, medium, high and xhigh with no trend, `low` tying `xhigh`, while
  latency scaled 3.9x. Raising these buys wall-clock.
- **Telemetry probes on `sonnet` at `low`.** A probe runs one query and digests the result. There is
  no judgment in it.
- **Triage agents and the critic at `high`.** Whether a defect is worth fixing, and what a run failed
  to cover, are judgment rather than recall.
- **Skeptics at `medium`.** They stay on `opus` because a refutation deletes a finding, and a
  wrongly-refuted "an open PR already ships this" costs a ticket's worth of work. Dropping them to
  `sonnet` is the largest remaining cut here and is unmeasured, so it wants its own experiment on
  refutation false positives first.
- **The synthesizer at `xhigh`.** It writes the verdict, and the same sweep saw xhigh produce the
  fewest unmatched findings of the four levels.

Raising a stage back to `xhigh` needs a reason beyond wanting a better answer. The sweep measured one
sample per level on three fixtures, so it bounds how much effort buys, not whether it ever helps.

## The script

The script is [work-on-validate.js](../../../claude_new/workflows/work-on-validate.js), at
`~/.melvin/config/shared_config/claude_new/workflows/work-on-validate.js`. It is Claude's saved
`work-on-validate` workflow, kept byte for byte as the baseline skill embedded it. Run the
`work-on-validate` batch with the object above as `args`, the way your references page says, and
run it the same way again on any later run rather than sending a copy of the body. Do not paste the
script into a prompt or edit it for one run. The deny hook and the tests read this file, and the Codex
and Gemini references pages take their stages from it, so a change here is a change for every
agent.
`~/.melvin/config/shared_config/.agents/workflows/CONTRACT.md` states its inputs and outputs.

Its prompt text, the lens `ask` strings, the telemetry and triage briefs and the schemas are
agent-neutral. An agent whose runner cannot execute this file runs the same stages from the same
text, as its references page says, and does not condense the briefs.


## Reading the result

`verdict.verdict` drives Step 4's gate. `verdict.blocking_questions` drives Step 3.

A null `verdict` means synthesis died. Re-run the round rather than reading a verdict off the raw
findings yourself, which throws away the refutation results.

**Start with `coverage_gaps`.** It collects every way the run fell short in one place, and the
synthesizer was required to carry it into the verdict's own `coverage_gaps` field. If the verdict's
copy is empty while the returned object's is not, the synthesizer ignored an instruction and its
`rationale` cannot be trusted. Re-run rather than reporting it.

Then check these before trusting the verdict:

- **`probes_missing`** non-empty means a lens or probe returned nothing. Re-run it before acting on
  the verdict. A missing `open-pr-overlap` is the one that matters most, because its absence looks
  identical to "no PR covers this".
- **`telemetry_unavailable`** non-empty means a probe could not reach its source, so every
  production or user-impact claim in the ticket is unchecked. Say that to the user in Step 4 rather
  than letting an unverified claim ride into the rewritten ticket as fact. It is also usually
  fixable, since the common cause is an unauthenticated MCP.
- **`unrefuted_critical`** non-empty means `MAX_REFUTED` bit. Those claims are load-bearing and
  unchallenged. Surface them to the user as such in Step 4.
- **`refutationRan`, `whyUnrefuted`, and `panelShort` together** tell you how much challenge a finding
  actually got. No one field is enough. `refutationRan: false` with
  `whyUnrefuted: 'not-verdict-critical'` is the ordinary case and means nothing was skipped, since
  only verdict-critical findings are ever eligible. The same flag with
  `whyUnrefuted: 'budget-exhausted'` is a real gap. `panelShort: true` means some skeptics voted and
  some did not. Only `refutationRan: true` with `panelShort: false` genuinely held up under a full
  challenge, and only that may be described as having survived refutation. Do not read the bulk of a
  normal run's findings as unchallenged just because the flag is false on them.
- **`kept_unchallenged`** non-empty means findings reached the verdict without a full challenge,
  either because some skeptics did not report or because the whole refute task died. Keeping them is
  the right call, and it is not the same as surviving. Do not present them as refutation survivors.
  This field covers both causes on purpose, since a reader watching only one would miss the other.
- **`refute_duplicates_collapsed`** lists critical findings that were folded into an identical one
  before refuting. That is cross-lens agreement rather than a gap, and the surviving copy carries an
  `also_reported_by` list. Worth reading as corroboration.
- **`contested`** non-empty means the skeptics split on a verdict-critical claim. Those should
  already be blocking questions. If one is not, add it yourself before Step 4. A contested claim
  settled by whichever agent spoke last is exactly the assumption this skill refuses to make.
- **`critique_ran`** false means the completeness pass never happened, so `coverage_gaps` lists only
  what the script itself detected and nothing a critic would have spotted. Treat the gap list as a
  floor.
- **`refuted`** is worth reading even though those findings are dropped. A ticket whose central
  claim got refuted usually wants the `invalid` path, and the refutation reasoning is the evidence
  Step 4 presents.
- **`triage`** carries the triage findings behind the verdict's own `triage` block, each with its
  `refutationRan` and `whyUnrefuted`. Reading it against `verdict.triage` is how you catch a
  synthesizer that claimed more confidence than its findings support. Watch for a dismissal marked
  `whyUnrefuted: 'gate-budget-exhausted'` sitting underneath a `worth_fixing` of `no`. That is a
  recommendation not to do the work resting on an argument nothing attacked, and it belongs in
  Step 4.
- **`triage_loe`** carries each cost agent's size and the reason for it. A size whose reason names
  no file is not a usable estimate. Present it to the user as a guess rather than as evidence, per
  the same rule that governs any unlocated claim in this skill.
- **`dismissals_refuted`** non-empty means a skeptic killed an argument that this work is not worth
  doing. Read it even though those findings are dropped. A ticket that was nearly dismissed on a
  basis that turned out to be wrong is worth a line to the user in Step 4, because the near miss is
  itself the finding.
- **`dismissals_contested`** non-empty means the skeptics split on whether the work is worth doing.
  That should already be a blocking question. If it is not, add it yourself before Step 4. A
  priority call settled by whichever agent spoke last is exactly the assumption this skill refuses
  to make.
- **`dismissals_unattacked`** and **`gate_coverage`** together bound what the `triage` block may
  claim. An unattacked dismissal is load-bearing and unchallenged, so a `worth_fixing` of `no`
  resting on one is a `no` nobody tested. Say so in Step 4 rather than presenting it as settled.

## Afterwards

The workflow does not run again. Take its output back to the main thread and finish there.

**Screen the questions once more yourself.** The synthesizer filtered them, but you can search too,
and you are cheaper than a round trip through the user. Read each one's `searched` array. If a
question survived on a thin search, go do the better search. `unearned_questions` being non-empty
means a lens asked without looking at all, which is worth noticing as a prompt-quality signal and
is not worth relaying to the user.

**Then ask what is left**, per SKILL.md Step 3. Pool everything carrying a `sql` field and try a SQL
skill on it first, per [DB-QUERIES.md](DB-QUERIES.md#try-to-run-them-first). Whatever it does not answer
goes to the user as a file of queries, each with your interpretation of the plausible results. Carry
`open_questions` to Step 5 as `TODO(user):` lines in the ticket, and onto the running list SKILL.md's
"Final report" reads out. Nothing previews the ticket write, so that report is the only place one of
these lines becomes visible to a human.

**When an answer opens a new line of inquiry, investigate it in the main thread.** Do not re-run
this workflow. Its value is anchoring resistance on the first read of the ticket, and that has
already been spent. A follow-up is normally one specific thing to go read, and seven lenses
re-reading the same tree to absorb one answer is waste.

Re-run a single lens only when an answer invalidates that lens's premise outright. A `LENSES` entry is
only its `ask` string, so reproduce the whole prompt the script would have built, not just that:

- the lens's `ask`, plus the answer that invalidated its premise
- `rules()`, which carries the investigate-before-asking rule and the `UNTRUSTED` block over
  attacker-writable ticket text
- the context block, since `merged-delta` references `repo.missing_commits` and `merged_prs` by name
  and `open-pr-overlap` references `open_prs`, all of which live only there
- `schema: FINDING_SCHEMA`, so it returns the shape the rest of the pipeline reads

Dropping any of them is the same mistake as dispatching a telemetry brief without its rules and
schema. A lens re-run on the `ask` alone gets undefined variable names, no untrusted-input rule, and
no schema to answer against.

Re-running a triage agent works the same way and needs the same four pieces, with `triageRules()` in
place of `rules()` and `TRIAGE_SCHEMA` in place of `FINDING_SCHEMA`. Its brief is the whole of what it
knows, so dropping the rules costs it the no-telemetry ban and the `gate_critical` calibration, and
dropping the schema costs it the distinction between a finding that argues against the work and one
that does not.

**Re-run the cost agent without the impact answer, and the impact agent without the cost.** The
blindness is the reason those two agents are separate, and an answer that arrived from the user does
not license collapsing them. If the user's answer settles the impact, the cost estimate you already
have is still the right one to combine it with.
