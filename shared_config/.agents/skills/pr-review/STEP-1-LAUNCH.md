# Step 1: Run the in-depth roles behind a barrier, and gh-style as a sub-agent

SKILL.md Step 1 points here. Your agent's `references/` page gives the exact call for the batch
and for each delegation. The rules on this page hold on every agent.

## Contents
- Why the two kinds are dispatched differently, and why the source split is asymmetric
- The in-depth roles
- The gh-style sub-agent
- Why gh-style takes `--raw` and the roles take nothing

Start the batch and the gh-style delegation **at the same time** (concurrent tool calls in one
turn). Sequential launches defeat the purpose. Never serialize.

**Why the two kinds are dispatched differently.** Nesting the in-depth roles inside wrapper
sub-agents lost their results. A nested agent's completion notification is delivered to the session
root, not to the wrapper that spawned it. Measured in session `0304256d` on PR #15892: two wrappers
launched 24 roles between them, every role finished, and the wrappers received 5 and 7 of their 12
results while one ran `bash true` 111 times waiting for a mailbox that was not receiving its mail.
The `review-roles` batch runner is a barrier in code and has no notification to route.
gh-style spawns nothing, so it never had the problem, and this skill runs in the main thread, so its
one result arrives here.

**Why the source split is asymmetric (2 in-depth, 1 gh-style).** Measured on fixtures with planted
issues, `gh-style-review`'s findings were a strict SUBSET of `in-depth-review`'s on every
fixture. It surfaced nothing in-depth missed, and skipped test-coverage findings entirely.
So a second gh-style instance buys no incremental finding recall. It stays at **one** instance
because its real contribution is **Discussion Context**: cross-referencing prior human comments
against the diff, which `in-depth-review` cannot do at all and which the fixtures could not
measure. Spend the finder budget on in-depth; keep exactly one gh-style for the discussion
pass. Do not drop gh-style to zero, and do not raise it back to parity.

## The in-depth roles

Read `in-depth-review/roles/_common-fragment.md` and every `in-depth-review/roles/NN-<name>.md`,
then run the `review-roles` batch with these `args`:

```
target: '<PR>'
mode: 'pr'
instances: 2
active_roles: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11]
instance_roles: { '2': [11, 9, 2] }
role_prompts: { '1': '<role 1 prompt>', ... }
common_fragment: '<the common fragment prompt>'
skip_ticket: <SKIP_TICKET>
tag: 'pr<PR>'
```

Each role's prompt is the fenced block in its file. Claude takes the prompts for roles 1, 4 and 10
and the common fragment from `in-depth-review/references/claude-code.md`, per that page.

Pass no `model` and no `effort`. The batch spawns roles 4 and 10 as the `in-depth-review-role`
agent and the rest as the `in-depth-review-role-lite` agent, and both agent definitions pin the
tier. That is where the reviewing happens. There is no wrapper tier any more, because there is no
wrapper. `tag` goes into the first line of every role's prompt so the usage accounting can find this
run's transcripts, on the agents that keep one. Your references page says whether yours does.

The call returns `{ results, instances, roles_by_instance }`. Each `results` entry is
`{ instance, role, findings, tickets_examined }`, with `findings: null` for a role that returned
nothing twice. The workflow already applied the conditional gates' inputs you passed via
`active_roles`, and it already retried each dead role once. `roles_missing` for instance N is every
entry with that instance and a null `findings`, compared against `roles_by_instance[N]` and not
against `active_roles`, or instance 2 reads as having lost eight roles it was never asked to run.

**Why instance 2 is narrow.** Measured across 45 attributed fixes in three `review-and-fix` runs,
41 were raised by two or more roles, so a second full instance mostly re-finds what the first found
and costs half the fan-out. Role 9 had the most sole-raiser fixes of any role, role 11 is the
highest-contributing role, and role 2 is the bug scan, which is what a second opinion is for. Every
other role's findings are single-instance by construction, so a `cross_instance_agreement` of 1 on
them is expected and says nothing about the finding. Measured basis:
`~/.melvin/config/docs/research/review-and-fix-run-log/NOTES.md`.

**If you cannot run the `review-roles` batch**, the in-depth roles cannot run at all. Do
not fall back to delegating `in-depth-review` or its roles one by one, because that nesting is where
the defect lives. Treat it as the no-fan-out abort in Step 2 and stop.

## The gh-style sub-agent

Delegate one to the `pr-review-finder-ghstyle` agent. Its definition pins the tier. Pass no
`model` and no `effort`. See [PROMPT-GH-STYLE.md](PROMPT-GH-STYLE.md) for the exact prompt.

**If that agent type does not resolve** (its definition has not been synced yet, or was renamed),
do not abort the review. Fall back to the plain delegation your references page names, and state
plainly in the Step 4 report that effort could not be pinned and therefore inherited the session
value. A review that runs at the wrong effort is recoverable; a
review that fails to launch is not.

## Why gh-style takes `--raw` and the roles take nothing

Both `in-depth-review` and `gh-style-review` default to discarding anything `< 70` when run
standalone. This orchestrator's threshold is **60** (lower because the cross-instance triangulation,
two runs of each role plus the GitHub-Action mirror, raises confidence in 60-69 findings), applied in
Step 2 after merging.

- **The in-depth roles come back from the workflow unscored.** The workflow has no filter and no
  scorer. Both instances scoring their own findings, which is what the old wrapper design did, meant
  a finding both raised was scored twice and one number was thrown away, and the merge's old `max`
  rule then kept the larger of two noisy draws. Step 2 scores each unique finding once instead.
- **The one `gh-style-review` instance gets `--raw`** and still scores its own findings. One
  instance means its findings are already scored exactly once, so there is nothing to deduplicate and
  no reason to move the work. It also spawns no roles of its own, so there is no second layer.
