# Claude

How Claude Code carries out the steps of [SKILL.md](../SKILL.md) that differ per agent. Claude's
text here is the baseline skill's text, so a Claude run behaves as it did before the port. The
verbs are in `~/.melvin/config/shared_config/.agents/agent-tools/claude-code.md`.

## Tools for GitHub and Jira

To find the GitHub MCP tools, use `ToolSearch "github pull request"`. For the Jira preflight in
Step 0 item 6, use `ToolSearch "atlassian jira"`.

## Step 0 item 4: the fan-out tools

The batch is the `Workflow` tool. Delegation is the `Agent` tool.

**Confirm the `Agent` tool is available too, and abort here if it is not.** Check your own tool
list. The three finders are sub-agents and Step 2.7's pair is two more, so without that tool
none of them can launch and there is nothing to merge or post. A workflow agent is the usual
context that lacks it. Tell the user to re-run from the main thread. This abort belongs on the
same side of the line as the two above it, since item 7 posts the optional in-progress comment
only after every check here has passed. Discovering the missing tool later would leave a
"review in progress" comment on the PR that no review will ever follow.

A sub-agent typically has no `Workflow` tool, and a workflow agent has neither. Check both before
item 7.

## Where the tiers sit

**Where the tiers sit.** There is one layer now. The agents that read the diff are the
`in-depth-review-role` and `in-depth-review-role-lite` leaves inside the workflow, pinned to Opus at
effort `medium` by their agent files, and the gh-style sub-agent, pinned to the same by its own.
The Sonnet wrapper tier that used to sit between this orchestrator and the roles is gone with the
wrappers. The measured "1x Opus beat
3x Sonnet on hard diffs" result in
`~/.melvin/config/docs/research/pr-review-cost-efficiency/RESULTS.md` is about the tier of the
agents doing the reading, and those are on Opus here. One run of each role plus a second run of
roles 11, 9 and 2 is the roster `review-and-fix` runs, for the reason Step 1 gives.

## Step 1: the in-depth roles

Issue the workflow call and the gh-style launch **in a single message** (concurrent tool-use
blocks). Sequential launches defeat the purpose. Never serialize.

Invoke the `Workflow` call quoted under "Moved to the Claude workflow" below. For roles 1, 4 and
10 and for the common fragment, send the baseline copies quoted in
`in-depth-review/references/claude-code.md`. Take every other role's prompt from its file in
`in-depth-review/roles/`.

Pass no `model` and no `effort`. The workflow spawns roles 4 and 10 by
`agentType: 'in-depth-review-role'` and the rest by `'in-depth-review-role-lite'`, and both agent
files pin `opus` at `medium`. That is where the
reviewing happens, and it is the tier the cost-efficiency study measured for the agents that read
the diff. There is no wrapper tier any more, because there is no wrapper. `tag` goes into the first
line of every role's prompt so the usage accounting can find this run's transcripts, per
[USAGE.md](../../review-and-fix/USAGE.md).

The workflow's `parallel()` is the barrier. This thread is the session root, so the gh-style
sub-agent's one notification arrives here.

**If the `Workflow` tool is absent from your tool list**, the in-depth roles cannot run at all. Do
not fall back to Agent-tool spawns of `in-depth-review`, because that nesting is where the defect
lives. Treat it as the no-fan-out abort in Step 2 and stop.

## Step 1: the gh-style sub-agent

Spawn one, by `subagent_type: pr-review-finder-ghstyle`, which pins `opus` at `medium`. Pass no
`model` and no `effort`. See [PROMPT-GH-STYLE.md](../PROMPT-GH-STYLE.md) for the exact prompt.

**If that `subagent_type` does not resolve** (the agent file has not been synced to
`~/.claude/agents/` yet, or was renamed), do not abort the review. Fall back to a plain Agent call
with `model: opus`, and state plainly in the Step 4 report that effort could not be pinned and
therefore inherited the session value. A review that runs at the wrong effort is recoverable; a
review that fails to launch is not.

## Step 2: collecting the gh-style result

**The gh-style result arrives in the sub-agent's own final text, on a later turn than the launch.**
The Agent tool launches asynchronously. Its result carries launch metadata and an `agentId`, and never
the sub-agent's findings, so there is nothing to read at launch. Record its `agentId` when you launch
it. Then take a turn, harvest every `<task-notification>` in front of you, match its `<task-id>` to
that `agentId`, and keep its `<result>` body. Keep taking turns until it is accounted for, OR until
THREE CONSECUTIVE COLLECTING TURNS have brought zero new arrivals. A collecting turn is ONE substantive tool call that names the sub-agent it checked on, so
re-read the diff for a sub-agent you are still waiting on. Three repeats of the same no-op are not
three turns.
Do NOT start the zero-arrival counter until you have taken at least as many collecting turns as you
launched sub-agents, with a floor of five, whether or not anything has arrived. The three zero-arrival
turns are counted FRESH from the moment the counter arms, so turns taken before arming never count
toward them. Sub-agents take minutes, not seconds, so a counter armed at launch measures your own
polling speed rather than a failure. If you reach the bound and have not yet re-armed the counter,
re-arm it EXACTLY ONCE and keep collecting. After that, honor the bound. Never end your turn with a
recorded `agentId` unaccounted for unless you have already used your single re-arm and are recording it
in `reviewers_missing` on that same turn. If you stop while one is outstanding you will not receive it
at all. A notification that arrives after the bound is still that sub-agent's
report. Fold it into the pool and remove it from `reviewers_missing`. The accounting is final only
when you emit your report. Do not go hunting for a result in any other channel, and do not treat the
absence of a launch value as a failure. A sub-agent that reported, but whose returned text is empty,
has reported nothing and belongs in `reviewers_missing`.

## Step 2: the scorer

Spawn `subagent_type: review-scorer` and pass no `model` override, so its agent file stays the
source of truth for its tier. The stamp lets the usage accounting in
[USAGE.md](../../review-and-fix/USAGE.md) find its transcript. The rubric is
`~/.claude/skills/in-depth-review/SCORING.md`. Rung 2's nudge is `SendMessage` to the scorer's
`agentId`. Collect the scorer with the same protocol as the gh-style result above.

## Step 2.7: the approach pair

**Model and effort: split the pair by role, pinned in agent definitions.** Spawn the proposer as
`subagent_type: pr-review-approach-proposer` (Sonnet, effort `medium`) and the judge as
`subagent_type: pr-review-nuanced-judge` (Opus, effort `high`). Pass no `model` override; both
knobs live in `.claude/agents/`. The judge is deliberately the one stage held at the top tier and
at high effort.

**If either `subagent_type` does not resolve**, apply the same fallback Step 1 uses for the
finders. Fall back to a plain Agent call with the matching model, Sonnet for the proposer and Opus
for the judge, and state in the Step 4 report that effort could not be pinned for that role and
therefore inherited the session value.

The proposer runs on Sonnet, the judge on Opus at effort `high` (the debate is genuine judgment;
proposing is recall, and measured recall was identical across tiers).

The proposer's job is recall over design issues, and measured approach-finding recall was
**identical on Sonnet and Opus** (50% on one fixture, 100% on the other, for both tiers). A
general Sonnet reviewer had already caught the same design issues unaided, so Opus was paying
1.67x for nothing at the proposing step. The judge stays on Opus because the debate IS the
filter, and that is genuine judgment rather than recall. Note this specific split is
**untested**. The experiments measured the proposer's recall, never the debate's convergence
quality, so if agreed-but-wrong findings start appearing, promote the proposer back to Opus and
say so here.

Their agent definitions pin `tools` to `Bash, Read, Grep, Glob`
so `Edit` and `Write` are not merely forbidden but absent. `Bash` stays because grounding a
finding needs git reads, so the prose rule still carries the rest.

The stamps on the pair's prompts are how the usage accounting in
[USAGE.md](../../review-and-fix/USAGE.md) joins each agent's token counts back to this run and
this round. The same holds for the gh-style stamp in PROMPT-GH-STYLE.md.

## Step 3c.7: the approval stop

The file is `/tmp/claude/pr-review-<PR>-comments.md`. Tell the user the path and the tally, then
end your turn. Their next message is the answer. Post nothing until it arrives.

## Step 4: the Spend block

**Add a Spend block, on both paths.** Run the recipe in
[USAGE.md](../../review-and-fix/USAGE.md) over the session's transcripts, keep the lines whose stamp
carries `tag=pr<PR>`, and sum them by kind and by model. Report agent count, turn count and the
priced estimate per kind, the run total, and the single most expensive agent by its stamp. Say that
`$` is the estimate at the rates and date USAGE.md records, that it is a floor
(USAGE.md, "Sub-agent output is a floor"), and that the orchestrator's own spend is
not included. A run whose transcripts carry no stamp reports `spend: not recorded` rather than a
guess. The block is what turns a question about whether instance 2's three roles earn their cost
into a number beside the attribution ledger rather than an argument about it.

## Constraints: model and effort

- **Model and effort policy (cost): pinned in agent definitions, never inherited.** Every agent
  this skill spawns is addressed by `subagent_type`, and its tier and effort come from its file
  in `.claude/agents/`. Pass no `model` or `effort` to the workflow or to any launch from this
  skill. The roles run as `in-depth-review-role` (roles 4 and 10) and `in-depth-review-role-lite`
  (the rest), both on Opus at `medium`, the gh-style sub-agent on Opus at `medium`, the scorer
  per `review-scorer`, and the debate pair splits, the approach proposer on Sonnet (its recall
  measured identical to Opus) and the nuanced judge on Opus at effort `high`
  (judging is judgment; proposing is recall). **Never let any of these inherit the session model
  or the session effort.** Inheritance is what let a `/effort
  xhigh` session silently run the whole fan-out at `xhigh`. What protects quality is the >=60
  triangulation and the converge stage, not a bigger model or more
  thinking on every agent.
- **Approach stage: one pair, agreement is the gate, split tiers.** Run exactly one approach
  reviewer (proposer, **Sonnet**) + one nuanced agent (judge, **Opus**), once (not once per
  finder).
- **The roles run once, with roles 11, 9 and 2 run a second time, inside the `review-roles`
  workflow, plus one gh-style sub-agent.** Issue the workflow call and the gh-style launch in a
  single message. Do not nest the roles inside an
  Agent-tool sub-agent again, because a nested agent's results go to the session root and the wrapper
  never sees them, which is the measured defect the workflow exists to fix.

## Moved to the Claude workflow

The `Workflow` call Step 1 makes on Claude.

```
Workflow({
  name: 'review-roles',
  args: {
    target: '<PR>',
    mode: 'pr',
    instances: 2,
    active_roles: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11],
    instance_roles: { '2': [11, 9, 2] },
    role_prompts: { '1': '<contents of roles/01-agents-md.md>', ... },
    common_fragment: '<contents of roles/_common-fragment.md>',
    skip_ticket: <SKIP_TICKET>,
    tag: 'pr<PR>',
  },
})
```
