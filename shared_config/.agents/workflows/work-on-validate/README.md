# work-on-validate data

The agent-neutral data of the `work-on-validate` batch, extracted from Claude's engine
`shared_config/claude_new/workflows/work-on-validate.js`. That script stays a byte copy of the
baseline, so it is the source. `tests/workflow_data_parity_test.sh` fails when this folder and the
script disagree. [CONTRACT.md](../CONTRACT.md) states the stages, caps and output an engine
builds from it.

## Files

| File | Holds | From the script |
|---|---|---|
| `constants.json` | `MAX_REFUTED`, `MAX_GATE_REFUTED`, `SKEPTICS` (the two angles, in vote order), `REFUTE_PRIORITY`, the probe lists, the context fence and the skeptic and synthesizer omission notes, and the two finding-item templates | the consts of the same names, `CONTEXT`, `withoutRawLogs` and the item lines in `refuteBatch` and `gateBatch` |
| `schemas.json` | `FINDING_ITEM`, `TRIAGE_FINDING_ITEM`, `QUESTION_ITEM`, `FINDING_SCHEMA`, `TELEMETRY_SCHEMA`, `REFUTE_SCHEMA`, `REFUTE_BATCH_SCHEMA`, `VERDICT_SCHEMA`, `TRIAGE_SCHEMA`, each written out in full | the consts of the same names |
| `lenses/<key>.md` | Each lens's `ask` | `LENSES` |
| `telemetry/<key>.md` | Each telemetry probe's `brief` | `TELEMETRY` |
| `triage/<key>.md` | Each triage agent's `brief` | `TRIAGE` |
| `untrusted.md` | The rule that the context block is data | `UNTRUSTED` |
| `takeover.md` | The take-over section | `TAKEOVER` when `args.takeover` is set |
| `rules.md`, `telemetry-rules.md`, `triage-rules.md` | The three rules blocks | `rules()`, `telemetryRules()`, `triageRules()` |
| `prompts/lens.md`, `prompts/triage.md`, `prompts/telemetry.md` | The Investigate prompts | the three `agent()` calls in the Investigate dispatch |
| `prompts/refute.md`, `prompts/gate-refute.md` | The two skeptic prompts | `refuteBatch`, `gateBatch` |
| `prompts/critic.md` | The completeness critic | the `completeness-critic` call |
| `prompts/synthesize.md` | The synthesizer | the `synthesize-verdict` call |

`constants.json` keys that are not a const of the script:

- `LENSES` is the lens keys in dispatch order. Each key has a `lenses/<key>.md`. A lens has no field
  besides `key` and `ask`.
- `TELEMETRY` is `[{ key, enabled_by }]`. The probe runs when the dotted path `enabled_by` into
  `args` is truthy, as `!!(args.telemetry && args.telemetry.datadog)` is in the script.
- `TRIAGE` is `[{ key, kinds }]`. The agent runs when `args.kind` is in `kinds`.
- `CONTEXT` is the fence around the args JSON.
- `OMITTED` holds the three `repo` values the skeptic and synthesizer contexts get in place of the
  raw logs. `SKEPTIC_CONTEXT_WHY` and `SYNTHESIS_CONTEXT_WHY` are the `{{WHY}}` for each.
- `REFUTE_ITEM` and `GATE_ITEM` are one finding's block in the skeptic prompts. Blocks are joined
  with one blank line.

## Reading a template

A `.md` template is the file's text minus its one trailing newline. A placeholder is `{{NAME}}`,
upper case and underscores. Fill every placeholder in one pass, so a value that holds `{{X}}` is
not expanded again. A placeholder with no value is an error, not an empty string.

`JSON` below means the value serialized the way `JSON.stringify(value, null, 2)` writes it.

## Placeholders

| File | Placeholder | Value |
|---|---|---|
| `constants.json` `CONTEXT` | `{{ARGS_JSON}}` | `JSON` of the args. For the skeptic and synthesizer contexts, of the args with `repo.branch_commits`, `repo.missing_commits` and `repo.missing_stat` replaced by the filled `OMITTED` values. |
| `constants.json` `OMITTED.*` | `{{WHY}}` | `SKEPTIC_CONTEXT_WHY` or `SYNTHESIS_CONTEXT_WHY`. |
| `constants.json` `REFUTE_ITEM`, `GATE_ITEM` | `{{ID}}` | The finding's index in the list sent, from 0. |
| | `{{CLAIM}}`, `{{STATUS}}`, `{{LOCATOR}}`, `{{REASONING}}` | The finding's field, as a JavaScript template literal prints it. A missing field prints `undefined`. |
| `takeover.md` | `{{BASELINE}}` | `args.takeover.baseline`. |
| `rules.md`, `triage-rules.md` | `{{UNTRUSTED}}` | `untrusted.md`. |
| | `{{TAKEOVER}}` | The filled `takeover.md` when `args.takeover` is set, else the empty string. |
| `telemetry-rules.md` | `{{UNTRUSTED}}` | `untrusted.md`. |
| `prompts/lens.md` | `{{KEY}}` | The lens key. |
| | `{{ASK}}` | `lenses/<key>.md`. |
| | `{{RULES}}` | The filled `rules.md`. |
| | `{{CONTEXT}}` | The full context. |
| `prompts/triage.md` | `{{BRIEF}}` | `triage/<key>.md`. |
| | `{{RULES}}` | The filled `triage-rules.md`. |
| | `{{CONTEXT}}` | The full context. |
| `prompts/telemetry.md` | `{{BRIEF}}` | `telemetry/<key>.md`. |
| | `{{RULES}}` | The filled `telemetry-rules.md`. |
| | `{{CONTEXT}}` | The full context. |
| `prompts/refute.md`, `prompts/gate-refute.md` | `{{FINDINGS}}` | The filled `REFUTE_ITEM` or `GATE_ITEM` blocks. |
| | `{{ANGLE}}` | One of `SKEPTICS`. |
| | `{{RULES}}` | The filled `rules.md`. |
| | `{{CONTEXT}}` | The skeptic context. |
| `prompts/critic.md` | `{{COVERAGE_GAPS}}` | `JSON` of the coverage gaps. |
| | `{{GATE_COVERAGE}}` | `JSON` of the gate coverage. |
| | `{{PROBE_OUTPUT}}` | `JSON` of `{ findings, questions, telemetry, triage }`: the standing findings and the standing triage findings without `votes`, the lens and probe questions, and the telemetry results. |
| | `{{RULES}}` | The filled `rules.md`. |
| | `{{CONTEXT}}` | The full context. |
| `prompts/synthesize.md` | `{{STANDING}}`, `{{GATE_STANDING}}` | `JSON` of the standing findings and of the standing triage findings, each without `votes`. |
| | `{{TRIAGE_LOE}}` | `JSON` of the triage sizes. |
| | `{{GATE_COVERAGE}}` | `JSON` of the gate coverage. |
| | `{{VERDICT_GAPS}}` | `JSON` of the coverage gaps plus the gate coverage plus `completeness_critique_ran`. |
| | `{{TELEMETRY}}` | `JSON` of the telemetry results. |
| | `{{CRITIQUE}}` | `JSON` of the critic's output, `null` when it died. |
| | `{{QUESTIONS}}` | `JSON` of the pooled questions, the critic's included. |
| | `{{UNTRUSTED}}` | `untrusted.md`. |
| | `{{TAKEOVER}}` | As in `rules.md`. |
| | `{{CONTEXT}}` | The synthesizer context. |
