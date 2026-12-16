# Workflow engine contract

The skills run two batches by name, `review-roles` and `work-on-validate`. Each agent has its own
engine for them. Claude's engines are the saved workflows in `shared_config/claude_new/workflows/`,
byte copies of the baseline (`tests/claude_workflows_parity_test.sh` checks this). This page states
what any engine takes and returns, read off those two scripts. The Gemini and Codex engines are
built against it. Gemini's are `shared_config/.gemini/workflows/review_roles.py` and
`work_on_validate.py`, which `tests/gemini_workflows_test.sh` checks against this page. Codex's
are `shared_config/.codex/workflows/{review-roles,work-on-validate}.mjs`, started by `run.mjs`
there, which `tests/codex_workflows_test.sh` checks. The Codex `--out` file adds one top-level key,
`usage`, with a row per leaf attempt. Where this page and a Claude script disagree, the script is
right and this page is the bug.

The agent-neutral data of each batch lives in `shared_config/.agents/workflows/review-roles/` and
`shared_config/.agents/workflows/work-on-validate/`: the schemas, the caps and constants, the lens
`ask` strings, the `TELEMETRY` and `TRIAGE` briefs, the rules blocks and every stage prompt, with
`{{PLACEHOLDER}}`s where the Claude scripts interpolate. Each folder's README.md lists its files and
placeholders. The neutral pages and the Codex and Gemini references pages point there. Non-Claude
engines read those files and keep no copy of their own. `tests/workflow_data_parity_test.sh` checks
the files against the Claude scripts, so the scripts stay the source.

Key names below are exact. "Absent" means the key is not in the object. "null" means the key is
present with a null value. An engine keeps that difference, because callers test for it.

## Shared rules

- **Leaves only.** Every agent an engine starts is a leaf. It reads, reasons and returns. It never
  starts agents of its own and never runs a skill.
- **One barrier per stage.** A stage starts all of its agents at once and waits for all of them. A
  later stage reads every result of the stage before it.
- **A dead agent is null.** An agent that crashes, times out or returns output that fails its
  schema yields null. Engines never invent a value in its place.
- **Schemas are enforced.** Each agent call names the schema its output must match. The schemas are
  the `const` objects in the Claude scripts (`FINDING`, `ROLE_OUTPUT` in `review-roles.js`, and
  `FINDING_SCHEMA`, `TELEMETRY_SCHEMA`, `TRIAGE_SCHEMA`, `REFUTE_BATCH_SCHEMA`, `VERDICT_SCHEMA` in
  `work-on-validate.js`). Port them field for field, enums and `required` lists included.
- **Prompts are not condensed.** An engine sends the prompt text the Claude script builds, with the
  same sections in the same order.
- **Progress lines** go to the engine's log, the way `log()` does in the Claude scripts. The lines
  that report a missing or retried agent are part of the contract, because callers and humans read
  them to judge coverage.

## `review-roles`

### Input (`args`)

| Key | Type | Meaning |
|---|---|---|
| `target` | string | PR number or commit range. Goes into every prompt and the stamp. |
| `mode` | `"pr"` or `"branch"` | Goes into every prompt. |
| `instances` | integer >= 1 | How many independent instances run. |
| `active_roles` | array of role numbers (1 to 11) | The roles each instance runs, unless `instance_roles` overrides it. |
| `instance_roles` | object, optional | Keys are instance numbers as strings, values are role arrays. Example `{ "2": [11, 9, 2] }`. |
| `role_prompts` | object | Keys are role numbers as strings, values are the role's prompt text. |
| `common_fragment` | string | Sent ahead of each role prompt. |
| `skip_ticket` | boolean, optional | When true, role 10 is removed from every instance's set, after `instance_roles` is applied. |
| `tag` | string, optional | Tells this run apart from the last one on the same target, such as `iter2`. The stamp uses `args.tag ?? 'none'`, so `none` appears only when `tag` is absent or null. An empty-string tag stamps `tag=`. |
| `examined` | string, optional | Findings earlier iterations dropped or the user decided. Appended as the `## Already examined in this run` section when set. |
| `instance_models` | object, optional | Keys are instance numbers as strings, values are model names. Overrides the role agent's pinned model for that instance only. Effort stays pinned. |

Role numbers in `active_roles` and `instance_roles` must be JSON numbers, not strings.
`skip_ticket` filters with `r !== 10`, so a string `"10"` would survive it. The keys of
`role_prompts`, `instance_roles` and `instance_models` are strings, because the script looks them
up with `String(...)`.

### Jobs

One job per (instance, role), for instance 1 to `instances`, over that instance's role set. Every
job runs behind one barrier.

### Prompt and stamp

Each prompt's first line is this stamp, with no other text on the line:

```
<!-- review-roles inst=<instance> role=<role> attempt=<1 or 2> tag=<tag or none> target=<target> -->
```

Usage accounting reads it from the first record of each agent transcript, to tie the tokens back to a
role. An engine for an agent with no named agent types may put a persona block on the lines after
the stamp, as Gemini's does. Then, separated by blank lines: `common_fragment`, the role prompt, a
`## Target` section naming the target, mode, instance number and instance count, the instructions
to leave `confidence` null and on when to set `pattern`, and the `examined` section when set.

### Leaf split

Roles 4 and 10 read GitHub, Jira and Datadog through MCP servers, so they run on the full-tools
role agent (`in-depth-review-role` on Claude). Every other role runs on the read-only agent
(`in-depth-review-role-lite` on Claude), restricted to shell, read and search tools. The model and
effort pins live in those agent definitions, not in `args`.

### Retry and null rule

A job whose agent returns nothing (null) is launched once more with `attempt=2`. If the second
attempt also returns nothing, the job's result is final with `findings: null` and
`tickets_examined: null`. No job is launched a third time.

### Output

```
{
  results: [
    { instance: <int>, role: <int>, findings: <array of FINDING, or null>, tickets_examined: <array, or null> },
    ...
  ],
  instances: <args.instances>,
  roles_by_instance: { "<instance>": [<roles that instance ran>], ... }
}
```

- `results` has one entry per job. `findings: null` means the role is missing. An empty array means
  the role ran and found nothing. `tickets_examined` is null when the role did not return one.
- `roles_by_instance` is the set each instance actually ran, after `instance_roles` and
  `skip_ticket`. Callers compute missing roles against it.
- Each finding has `id`, `title`, `file`, `line_range`, `severity` (`critical`, `major`, `minor`,
  `suggestion`), `category`, `description`, `suggested_fix` and `role_agreement`, plus the optional
  `ticket_id`, `confidence` (always null here), `citation_verified`, `permalink` and `pattern`.
  Each `tickets_examined` entry has `id`, `gaps` and `status`.
- The engine adds no field to a finding. A finding is the role's output as the schema validated
  it. The instance and role it came from are on its `results` entry, as `instance` and `role`.

## `work-on-validate`

### Input (`args`)

The object VALIDATION.md's "What the main thread passes as `args`" builds. The whole object goes
into the prompts as JSON between `<<<UNTRUSTED_INPUT_BEGIN>>>` and `<<<UNTRUSTED_INPUT_END>>>`.
Top-level keys: `ticket`, `repo`, `merged_prs`, `open_prs`, `related_tickets`, `coverage_notes`,
`known`, `telemetry`, `kind`, `kind_because`, and `takeover` on a take-over run only.

The engine itself reads these:

| Key | Effect |
|---|---|
| `telemetry.datadog`, `telemetry.amplitude` | Truthy turns on that telemetry probe. |
| `kind` | `"bug"` turns on the `reachability` and `fix-cost` triage agents. `"security"` turns on `exploit-realism` and `fix-cost`. |
| `takeover` | When present, the take-over section, which judges the ticket against `takeover.baseline`, is interpolated at three sites: `triageRules()` (the triage agents), `rules()` (the lenses, both skeptic passes and the critic) and the synthesizer prompt. The telemetry probes' `telemetryRules()` does not carry it. When absent, the section is the empty string. |
| `repo.branch_commits`, `repo.missing_commits`, `repo.missing_stat` | Replaced by an `<omitted: ...>` note in the skeptic and synthesizer context. The lenses and the critic get them in full. |

### Stages

1. **Investigate**, one barrier. Seven lenses (`reproduce`, `merged-delta`, `open-pr-overlap`,
   `ticket-overlap`, `blast-radius`, `solution-feasibility`, `claim-audit`), the enabled telemetry
   probes (`datadog`, `amplitude`) and the enabled triage agents (`reachability`,
   `exploit-realism`, `fix-cost`). Results are keyed by the probe the engine dispatched, never by a
   name the agent reports about itself.
2. **Refute.** The verdict-critical findings, deduplicated on claim, locator and status, are ranked
   by source priority (`datadog`, `amplitude`, `ticket-overlap`, `open-pr-overlap`, `merged-delta`,
   `reproduce`, `claim-audit`, `solution-feasibility`, `blast-radius`) and taken round-robin, up to
   `MAX_REFUTED` = 6. Two skeptics run, one per angle (`evidence`, `alternative-explanation`). Each
   returns one ballot per finding, keyed by `finding_id`, the index the engine assigned. Then the gate
   pass. Triage findings with `gate_critical: true` are taken round-robin by source, up to
   `MAX_GATE_REFUTED` = 2, and attacked by the same two angles. The Claude engine launches both
   skeptic agents in each pass even when `toRefute` or `gateToRefute` is empty. Another engine may
   skip a pass whose list is empty, since its outputs are the same either way.
3. **Critique.** One completeness critic, with the coverage gaps, the triage coverage and the
   standing findings.
4. **Synthesize.** One synthesizer returns the verdict.

Triage findings never enter the refute pass and never reach `findings`. They go to `triage`.

`tallyVotes(finding, votes, expectedPanel)` decides each attacked finding. An undecided or null
ballot is not a vote. A finding dies only when the panel is full and every live vote refutes it.
Engines port this function as written (`tests/work_on_validation_test.sh` tests the Claude copy).

### Models and effort

Each stage pins its own. Lenses: `opus` at `medium`. Telemetry probes: `sonnet` at `low`. Triage
agents: `opus` at `high`. Skeptics, both passes: `opus` at `medium`. Critic: `opus` at `high`.
Synthesizer: `opus` at `xhigh`. These are Claude tiers. Other agents map each tier per their
references page.

### Leaf split

No call sets an agent type, so on Claude every agent is the default type with the session's tools.
The telemetry probes are the stage that reads Datadog and Amplitude through MCP servers. Every
other agent is told not to query them, nor any warehouse, and to put SQL it wants run into a
question's `sql` field. An engine that splits tool sets gives the MCP tools to the telemetry
probes.

### Retry and null rule

- Investigate, Critique and Synthesize agents are not retried. A null probe is listed in
  `probes_missing` and in the coverage gaps. A null critic sets `critique_ran: false`. A null
  synthesizer leaves `verdict: null`, which the caller treats as "re-run before acting".
- In each refute pass, an angle whose agent died or returned fewer ballots than findings is
  retried exactly once, for the missing findings only. The retry numbers its subset from 0, and the
  engine maps those ids back to the original positions. What is still missing after the retry
  stays missing and reads as a short panel.

### Output

| Key | Value |
|---|---|
| `verdict` | The `VERDICT_SCHEMA` object, or null when synthesis died. |
| `findings` | Standing verdict findings, from the lenses and the telemetry probes. Each carries the fields in "Fields an engine adds to each finding" below. |
| `telemetry` | Each telemetry probe's result that came back, with `probeKey` and `probeKind` added. |
| `telemetry_unavailable` | `[{ source, reason }]` for each probe that reported `available: false`. |
| `refuted` | `[{ claim, votes }]` killed by a full panel. |
| `contested` | `[{ claim, votes }]` with a split full panel. |
| `kept_unchallenged` | `[{ claim, lens, votes }]` kept with a short panel. |
| `probes_missing` | `["<kind>:<key>", ...]` for each Investigate agent that returned nothing. |
| `unrefuted_critical` | `[{ claim, lens }]` the refute cap left out. |
| `refute_duplicates_collapsed` | `[{ claim, lens }]` deduplicated before refuting. |
| `unearned_questions` | `[{ from, question }]` asked with an empty `searched`. |
| `coverage_gaps` | `probes_that_returned_nothing`, `telemetry_unavailable`, `critical_findings_never_refuted`, `findings_kept_without_a_full_challenge`, the four `gate_coverage` keys, and `completeness_critique_ran`. |
| `triage` | Standing triage findings. Each carries the fields in "Fields an engine adds to each finding" below. |
| `triage_loe` | `[{ agent, loe: { size, because } }]` from the agents that returned a size. |
| `dismissals_refuted` | `[{ claim, votes }]`. |
| `dismissals_contested` | `[{ claim, votes }]`. |
| `dismissals_unattacked` | `[{ claim, lens }]` the gate cap left out. |
| `gate_coverage` | `triage_agents_enabled`, `triage_agents_that_returned_nothing`, `dismissals_never_attacked`, `dismissals_kept_without_a_full_challenge`. |
| `critique_ran` | Boolean. |

VALIDATION.md's "Reading the result" says how the caller reads these.

### Fields an engine adds to each finding

An entry of `findings` or `triage` is the agent's `FINDING_ITEM` or `TRIAGE_FINDING_ITEM` plus the
fields below. An entry of `telemetry` is the probe's `TELEMETRY_SCHEMA` object plus `probeKey` and
`probeKind`. Callers read these, `panelShort` and `also_reported_by` among them, so an engine sets
each one under the same condition.

| Field | On | Set by | Meaning |
|---|---|---|---|
| `lens` | every `findings` and `triage` entry | the Investigate fan-in | The probe key the engine dispatched, such as `reproduce`, `datadog` or `fix-cost`. Taken from the dispatch, never from the agent's own `lens` or `source` field. |
| `probeKey`, `probeKind` | every `telemetry` entry | the Investigate fan-in | The dispatched key (`datadog` or `amplitude`) and the kind (`telemetry`). |
| `also_reported_by` | verdict-critical `findings` entries | `selectForRefutation` | Array of lens keys whose critical findings had the same claim, locator and status, compared trimmed and lowercased. Those duplicates are dropped from `findings` and listed in `refute_duplicates_collapsed`. Absent when there were none. |
| `contradicted_by` | verdict-critical `findings` entries | `selectForRefutation` | `[{ lens, status }]` for each other kept critical finding with the same claim and locator but a different status. Absent when there is no such finding. |
| `refutationRan` | every `findings` and `triage` entry | `composeStanding`, `composeGateStanding`, `tallyVotes` | True when at least one skeptic cast a live vote on it. False for a finding no skeptic was sent, and for one whose whole panel died or abstained. |
| `whyUnrefuted` | entries with `refutationRan: false` | as below | For `findings`: `not-verdict-critical`, `budget-exhausted` or `unaccounted` from `composeStanding`. For `triage`: `argues-for-fixing`, `gate-budget-exhausted` or `unaccounted` from `composeGateStanding`. `panel-failed` from `tallyVotes` in both. |
| `survived` | entries a skeptic panel judged | `tallyVotes` | False only when the full panel voted and every live vote refuted. Only survivors reach `findings` and `triage`, so there it is true. |
| `contested` | entries a skeptic panel judged | `tallyVotes` | True when the panel was full and the live votes split. |
| `panelShort` | entries a skeptic panel judged | `tallyVotes` | True when fewer live votes came back than the panel size, which is 2. |
| `votes` | entries a skeptic panel judged | `tallyVotes` | The live ballots, each a `REFUTE_SCHEMA` object with `finding_id`. Undecided and null ballots are not in it. |
| `voteSummary` | entries a skeptic panel judged | `tallyVotes` | `[{ refuted, counter_locator }]`, one per live ballot. Prompts carry this in place of `votes`. |

Two rules hold for every entry:

- A `refutationRan: true` entry carries no `whyUnrefuted`.
- `whyUnrefuted: 'panel-failed'` comes from `tallyVotes`, when no live vote came back for a finding
  a skeptic panel was sent. `composeStanding` and `composeGateStanding` never set it.

This batch has no prompt stamp. Its agents are labelled `lens:<key>`, `triage:<key>`,
`telemetry:<key>`, `refute:<angle>`, `refute-retry:<angle>`, `gate-refute:<angle>`,
`gate-refute-retry:<angle>`, `completeness-critic` and `synthesize-verdict`.
