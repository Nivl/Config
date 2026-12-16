# Claude

How Claude Code carries out the steps of [SKILL.md](../SKILL.md) that differ per agent. Claude's
text here is the baseline skill's text, so a Claude run behaves as it did before the port. The
verbs are in `~/.melvin/config/shared_config/.agents/agent-tools/claude-code.md`. Where this page
quotes a baseline passage, follow the quote in place of the neutral passage it replaces.

## Scratch directory

`<scratch>` is `/tmp/claude`, so every scratch file is `/tmp/claude/work-on-<KEY>-*`. The baseline
Step 1 commands, as Claude runs them:

```
git rev-list --count origin/<default>..HEAD
git --no-pager log origin/<default>..HEAD --oneline > /tmp/claude/work-on-<KEY>-branch-commits.txt
```

```
git --no-pager log HEAD..origin/<default> --oneline > /tmp/claude/work-on-<KEY>-missing-commits.txt
git --no-pager diff --stat HEAD...origin/<default> > /tmp/claude/work-on-<KEY>-missing-stat.txt
```

```
gh pr list --state open --limit 100 --json number,title,url,headRefName,author,updatedAt,files > /tmp/claude/work-on-<KEY>-open-prs.json
```

JIRA-FORMAT.md's `acli` example, as Claude runs it:

```
acli jira workitem edit --key WMP-837 --description-file /tmp/claude/work-on-WMP-837-new.adf.json --yes
acli jira workitem comment create --key WMP-837 --body-file /tmp/claude/work-on-WMP-837-comment.adf.json
```

## Asking the user

Every question is `AskUserQuestion`, or a plain message where the step says to ask
conversationally. The baseline wording at the three places the shared text names the ask:

- Pipeline row 6: "Brainstorming's design is approved through one `AskUserQuestion` before the
  first edit."
- Step 3: "Use `AskUserQuestion` when the choices are discrete enough to be worth options, at most
  four per call, each with its real consequence and your recommendation first."
- Step 6, the brainstorming gate: "Before the first `Edit` or `Write` in Step 6, three things happen
  in this order" and item 3, "Put it to the user with `AskUserQuestion`, two options, approve and
  change, with the design's summary as the question. The answer is the gate. Code is written after
  it and not before."

A question that gets no answer in this run ends it only when it gates one of the writes SKILL.md
lists. A question that gates no write does not end the run.

## `--ab-model` examples

FLAGS.md's "Argument" on Claude: "`--ab-model` takes a model name, as `--ab-model sonnet` or
`--ab-model=claude-sonnet-5-5`." The baseline example block:

```
/work-on WMP-837                                # full pipeline
/work-on WMP-837 --no-assess                    # no validation phase. review-and-fix runs uncapped
/work-on WMP-837 --fast                         # no validation phase and no review-and-fix
/work-on WMP-837 --assess                       # validate, report, comment, stop. No code, no PR
/work-on --assess WMP-837                       # flags in any position
/work-on WMP-837 --no-assess --fast             # --fast wins, no error
/work-on WMP-837 --assess --no-assess           # contradictory, stop and ask which one
/work-on WMP-837 --review-limit 3               # full pipeline, Step 8 stops after 3 iterations at most
/work-on WMP-837 --review-limit=3               # same thing
/work-on WMP-837 --review-limit 0               # full pipeline, no cap. Same as omitting the flag
/work-on WMP-837 --no-assess --review-limit 5   # no validation phase, Step 8 stops after 5 iterations at most
/work-on WMP-837 --fast --review-limit 3        # nothing to cap, stop and say so
/work-on WMP-837 --full                         # full pipeline, Step 8 never asks to stop early
/work-on WMP-837 --ab-model sonnet              # Step 8 iteration 1 also runs every role on Sonnet
/work-on WMP-837 --no-assess --full             # no validation phase, uncapped, no asks
/work-on WMP-837 --assess --full                # no review to run, stop and say so
```

## Step 0 item 5: moving the session into the worktree

The baseline item, which uses `EnterWorktree`:

5. **Move the whole session into the worktree** with the `EnterWorktree` tool, using the path
   `git worktree list --porcelain` shows for `refs/heads/<target>`. A `cd` in the Bash tool moves
   the main thread only, and the Step 2 lenses and Step 8's reviewers would read the original
   checkout. If `EnterWorktree` cannot enter that path, stop and tell the user to relaunch Claude
   Code in it.

## Step 0 items 5 and 6: finding the Jira and GitHub tools

Item 5 on Claude: "Search for it (`ToolSearch "atlassian jira"`)." Item 6 on Claude: "Prefer a
GitHub MCP when connected (`ToolSearch "github pull request"`), fall back to `gh`."

## Step 2: delegating the telemetry probes and triage agents

Delegation is the `Agent` tool. "Datadog and Amplitude go to subagents" on Claude: "Both paths
dispatch the same text, the workflow as two more entries in its parallel Investigate batch, the
inline path as two concurrent `Agent` calls." The inline path's telemetry paragraph:

**Telemetry still goes to subagents on this path.** Skipping the workflow does not mean querying
Datadog or Amplitude yourself. If the Step 1 flags turned either on, dispatch those probes as
`Agent` calls in a single message so they run concurrently with your own reading, using the briefs
from [VALIDATION.md](VALIDATION.md)'s `TELEMETRY` array. Their digests come back while you are still
in the code, which is the point.

The triage agents go out in the same message as the probes, as `Agent` calls.

## Step 2: the `work-on-validate` workflow

The batch is the `Workflow` tool. The baseline embedded the script in VALIDATION.md and said
"Paste this into `Workflow`" and:

> Build this from Step 1 and pass it as the `Workflow` tool's `args`. Pass it as a real JSON
> object, not a string.
>
> Invoke with `Workflow({ script: <this>, args: <the object above> })`. Every invocation persists
> the script and returns a path, so later rounds re-run it with `{ scriptPath, args }` rather than
> re-sending the body.

The script is now the saved workflow `work-on-validate`, the file named under "Moved to the Claude
workflow" below, byte for byte the baseline fence. Run it by name, the same way the review skills
run `review-roles`: `Workflow({ name: 'work-on-validate', args: <the object> })`, with `args` as a
real JSON object, not a string. Later rounds re-run it by the same name. The
`deny-review-in-workflow` hook reads the saved file the name resolves to, and
`tests/deny_review_in_workflow_test.sh` feeds it this file, by path and by name, and expects no
deny. The model and effort pins in VALIDATION.md are this script's and apply on Claude as written.

The baseline paragraph on checking the tool, in place of PREFLIGHT-AND-VALIDATE.md's neutral one:

**Check the `Workflow` tool is actually available before routing a wide ticket to it.** It is a
harness capability, not something this repo ships, so it is present in some contexts and absent in
others, and a subagent typically does not have it at all. If it is missing, fan out with plain
concurrent `Agent` calls instead: one per lens, each getting its lens `ask` plus `rules()`, the context
block, and `FINDING_SCHEMA`, then do the refute and synthesize passes the same way. That is what the
sibling review skills do, and it costs the run only the script's bookkeeping, not its structure. A
denied call takes the same fallback. A hook denies the `Workflow` when the script body names a
fan-out review skill, so a script that mentions one by name never runs. Fan out with plain
concurrent `Agent` calls instead. Never edit the ticket text down to get a call through, because
the lenses reason over exactly that text.
The loss runs the other way too. A workflow agent has no `Agent` tool, so nothing that fans out into
sub-agents can go inside one, and Step 2's lenses are safe there precisely because each is a leaf
that spawns nothing.

## Step 4: filing the follow-up in the main thread

The baseline paragraph:

**It runs in the main thread, never inside a `Workflow`.** `open-ticket` sits in `DENIED_SKILLS`
in `deny-review-in-workflow.py`, so a workflow naming it is denied before it can run. A workflow
agent could not host this gate even if the deny were lifted, because putting Step 9's approval in
front of a human is exactly what a workflow agent cannot do. Step 2's validation lenses are a
contrast here too, but not for Step 8's reason. Step 8's reason is fan-out loss, because
`review-and-fix` inside a workflow has no `Agent` tool to launch its reviewers with. This one is
the gate. The repo `AGENTS.md` in `~/.melvin/config` names it as the one exception to the
fan-out reason the rest of `DENIED_SKILLS` carries.


## Step 8: the main thread, and the `REVIEW_UNAVAILABLE_NO_FANOUT` abort

On Claude a workflow agent has neither `Workflow` nor `Agent`, and a sub-agent usually lacks
`Workflow`. `review-and-fix` aborts with `REVIEW_UNAVAILABLE_NO_FANOUT` in either, per its own
`references/claude-code.md` Step 0 item 4. The `deny-review-in-workflow` hook denies a `Workflow`
whose script names a skill in its `DENIED_SKILLS`, `work-on`, `review-and-fix` and `open-ticket`
among them. The baseline bullet:

- **Step 8 runs in the main thread.** Never wrap `review-and-fix`, or any reviewer, in a `Workflow`.
  A workflow agent has no `Agent` tool, so a skill that fans out into sub-agents has nothing to fan
  out with inside one. `review-and-fix` cannot launch its reviewers, and `in-depth-review` cannot
  launch its eight to eleven roles. What comes back is an abort with no coverage, not a review.
  Step 2 is what makes reaching for a workflow here feel natural, and it is the contrast rather
  than the precedent. Its seven lenses, its telemetry probes, and its triage agents are all leaf
  readers that spawn nothing, so they lose nothing inside a workflow agent. A reviewer is itself
  a fan-out, so it loses everything.

The baseline sentences in "When `review-and-fix` aborts with `REVIEW_UNAVAILABLE_NO_FANOUT`":

- "That sentinel means the `Agent` tool was absent where the skill was invoked, so not one reviewer
  could be launched."
- "If Step 8 somehow ran inside an agent that has no `Agent` tool, such as a workflow agent, this
  is the whole fix and it costs one invocation."
- The report "name[s] the branch so the user can invoke `review-and-fix` from a context that has
  the `Agent` tool and pick the pipeline back up at Step 9."

## Telling where you run

Check your own tool list. `Workflow` absent means Step 2 takes the `Agent` fallback above, and Step
8's `review-and-fix` will abort and take the two moves BUILD-AND-SHIP.md names. `Agent` absent as
well is a workflow agent, which the hook keeps this skill out of.

## Moved to the Claude workflow

The baseline VALIDATION.md's `javascript` fence, the body of the `work-on-validate` workflow. Its
body is this file, byte for byte.

File: shared_config/claude_new/workflows/work-on-validate.js
