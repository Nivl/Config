# Claude

How Claude Code carries out the steps of [SKILL.md](../SKILL.md) that differ per agent. Claude's
text here is the baseline skill's text, so a Claude run behaves as it did before the port.

## Fan-out tools

**This skill requires two tools, and aborts without either.** The `Workflow` tool runs the reviewer
roles, through the saved `review-roles` workflow in Step 1. The `Agent` tool runs the scorers in
Step 2. Check for both before Step 1. When `Workflow` is missing, dispatch nothing and emit Step 1's
`REVIEW_UNAVAILABLE_NO_FANOUT` abort. When `Agent` is missing, the roles could run but nothing could
score them, so abort the same way rather than returning unscored findings as a review.

A sub-agent context is the usual cause. A sub-agent typically has no `Workflow` tool, and a workflow
agent has neither. The fix is to re-run this skill from the main thread, where both are present.
Do not fall back to spawning the roles through the `Agent` tool when `Workflow` is absent.
That nesting is the dispatch that lost role results, and it is why the workflow exists.

## Running the review-roles batch

The roles run as leaf agents inside the saved `review-roles` workflow, not as Agent-tool spawns from
here. `parallel()` inside the workflow is the barrier. A workflow script cannot read files, so the
prompts travel in `args`.

Invoke the workflow with the `Workflow` call quoted under "Moved to the Claude workflow" below.
Build `role_prompts` and `common_fragment` from the fenced blocks in `roles/`, with four
exceptions. For roles 1, 4 and 10 and for the common fragment, send the copies quoted below. They
are the baseline prompts, and the shared files carry agent-neutral wording in their place.

Pass no `model` and no `effort`. The `in-depth-review-role` and `in-depth-review-role-lite` agent
files pin `opus` at `medium`, and the workflow spawns by those `agentType`s.

To find GitHub MCP tools on Claude, use `ToolSearch "github pull request"`. For the Jira read in
role 10, use `ToolSearch "atlassian jira"`.

**No fan-out, no review.** If the `Workflow` tool is not among your available tools, you cannot run
the roles at all. Do not fall back to Agent-tool spawns, because that is the dispatch the measured
defect lives in. Print the `REVIEW_UNAVAILABLE_NO_FANOUT` line quoted below when invoked directly
by the user. Invoked as a sub-agent, return the no-fanout payload quoted below.

The workflow script puts `common_fragment` ahead of each role's prompt, so passing it in `args` is
how the fragment gets prepended on Claude.

## Agent types and tier

**Model and effort: the workflow spawns roles 4 and 10 by `agentType: 'in-depth-review-role'` and
the rest by `'in-depth-review-role-lite'`, and this skill passes no `model` and no `effort` in
`args`.** Both files under `.claude/agents/` pin Opus at effort `medium`. The lite one restricts its
tools to Bash, Read, Grep and Glob, which keeps the MCP tool and skill listings out of each role's
prompt, and roles 4 and 10 are the two that read through MCP servers. Never let a reviewer inherit
the session model or the session effort.

The pin lives in the agent file rather than in the workflow script so it has one owner. The script
could set `model` and `effort` on each `agent()` call, and if `agentType` turns out not to apply
the agent file's pins that is the fix, made in the script and noted in the agent file. Until that
is measured, the agent file is the single source of truth and the script names it.

**If either role agent type does not resolve** (the agent files have not been
synced to `~/.claude/agents/` yet, or were renamed), the workflow's `agent()` calls for that type
fail and every role it serves comes back `null`. Coverage is `partial`, and the report has to say
which agent type did not resolve rather than that each of those roles independently died. When
role 4 or 10 ran and returned output while every other role in the set is null, the lite agent is
the one that did not resolve. An absent `Workflow` tool is a different failure. That one aborts
under the no-fanout rule above rather than reporting partial coverage.

Why this tier. A replicated A/B measured Opus at `low` against Sonnet at `xhigh` over ten roles
and three passes per arm, on a diff about Postgres transaction semantics. Opus at `low` found four
keyed defects that Sonnet never found in any pass, Sonnet found none that Opus missed, and it cost
56% as much per pass. Turn count is the reason, not token price. Sonnet at `xhigh` took 2.1x the
assistant turns, and every turn re-reads the cached context, so cache reads dominate the bill.
Per-token price favors Sonnet. Per-task cost does not. That was one diff in one domain, so
re-measure before assuming it holds for a very different shape of change.

The pin moved from `low` to `medium` on 2026-09-24, when the `opus` alias started resolving to
Opus 5.5. At `low` on Opus 5 a role averaged 17 to 56 turns and none took 4 or fewer. At `low` on
Opus 5.5, over the first three logged runs, roles 2, 6 and 8 averaged about 4 turns and did so 80
to 85 percent of the time, which is reading the diff and returning without opening the function
around it. A human review then caught a silent early return whose sibling returns in the same
handler all logged, the error-handling lens's own ground, in a run where role 8 took 3 turns. Watch
the `turns=` field on the `usage` lines, since a role that returns in 4 turns or fewer is the sign
the tier is too low again.

## Scorers

**Spawn each scorer on Haiku** (Agent-tool `model: haiku`). Do not let it inherit the session
model either. Scoring one finding against the rubric is a small, structured judgment
with the diff and AGENTS.md handed in, not open-ended reasoning; Haiku is ~15–20x cheaper
than Opus for it.

A scoring stage that cannot spawn anything at all looks like Step 1's no-fanout abort. It is not
one. Step 1 launched its roles, so the `Agent` tool is present and the real reason lies elsewhere.

## Collecting scorer results

Scorers are still Agent-tool spawns from this skill's own context, and the protocol below is how
their results arrive.

This works for scorers because the skill runs standalone, in the session root, which is where an
agent's completion notification is delivered. It stopped working for roles the moment the skill was
nested inside another agent, because the notifications kept going to the root while the skill sat one
level down waiting for them. That is why the roles moved and the scorers did not.

**Agents send nothing anywhere.** Never instruct an agent to use `SendMessage`, agent teams, or a
shared file. An agent TYPE is not an agent id, so an
attempt fails every time with `no reachable agent named <your agent type>`.

**How that returned text actually reaches you.** The Agent tool here launches ASYNCHRONOUSLY. Read
this before deciding what to do after launching, because the intuitive reading is wrong:

- The Agent tool result gives you launch metadata and an `agentId`. It does NOT contain the
  agent's output. There is nothing to read at launch. Do not wait on a launch-time return value,
  and do not treat its absence as a failure.
- An agent's output arrives LATER, inside a `<task-notification>` block, usually several batched
  into one turn. That block's `<result>` body holds the agent's final text, and its `<task-id>` is
  byte-identical to the `agentId` you recorded at launch.
- **You receive notifications only while you keep taking turns.** Any tool call is a turn.
- **A parent that ends its turn is FINALIZED and stops receiving.** Its outstanding agents'
  results then surface in the session root, where you cannot see them. This is the one behaviour
  that loses agents. It is why "wait for the results" is not an instruction anyone can follow, and
  why a progress note is not a safe thing to emit. Emitting one ends your turn.

**The collection protocol.** Follow it exactly.

1. Record every `agentId` the launch returned.
2. Take a turn. Harvest every `<task-notification>` in front of you, match each `<task-id>` to a
   recorded `agentId`, and keep its `<result>` body.
3. If any recorded `agentId` is still unaccounted for, take another turn. If you have no
   productive work, re-read the diff for an agent you are still waiting on. An unproductive turn
   still collects.
4. Repeat until every recorded `agentId` is accounted for, OR until THREE CONSECUTIVE COLLECTING
   TURNS have brought zero new arrivals. A collecting turn is ONE substantive tool call that names
   the artifact it read, so re-read the diff, a changed file, or the finding being scored. Three
   repeats of the same no-op are not three turns.
   Do NOT start the zero-arrival counter until you have taken at least as many collecting turns as
   you launched agents, with a floor of five, whether or not anything has arrived. The three
   zero-arrival turns are counted FRESH from the moment the counter arms, so turns taken before
   arming never count toward them. Agents take minutes, not seconds, so a counter armed at launch
   measures your own polling speed rather than a failure. If you reach the bound and have not yet
   re-armed the counter, re-arm it EXACTLY ONCE and keep collecting. After that, honor the bound.
5. At that bound, once you have already used your single re-arm, record every still-unaccounted
   agent in the caller's missing bookkeeping, close the accounting, and continue. Do not wait
   longer. Do not treat a give-up as clean.

A notification that arrives AFTER the bound is still that agent's report. Fold it into the pool and
clear it from the missing bookkeeping. The accounting is final only at the moment the caller
emits its own final output, not at the moment the bound fires.

**Never end your turn while a recorded `agentId` is unaccounted for**, unless you are declaring it
in the missing bookkeeping on that same turn.

**Your final output is the report, never a status update.** If agents are still unaccounted for
when you hit the bound, emit the report with them marked missing. Never return a progress note
saying you are still waiting, because that ends your turn and finalizes you with less than you
could have collected.

`TaskOutput` appears in the deferred-tool listing and looks like exactly the right tool for this.
It is NOT available to a nested agent. `ToolSearch select:TaskOutput` returns no match from inside
an agent's parent, though the same query resolves at the session root. Do not build on it. The
protocol above is the mechanism.

## Moved to the Claude workflow

The `Workflow` call Step 1 item 2 makes on Claude.

   ```
   Workflow({
     name: 'review-roles',
     args: {
       target: '<PR number or commit range>',
       mode: '<pr | branch>',
       instances: 1,
       active_roles: <ROLE_SET as an array of numbers>,
       role_prompts: { '1': '<contents of roles/01-agents-md.md>', ... },
       common_fragment: '<contents of roles/_common-fragment.md>',
       skip_ticket: <true when --skip-ticket was passed>,
     },
   })
   ```

Fill the placeholders for roles 1, 4, 10 and the fragment from the copies below.

The line Step 1 prints on Claude when invoked directly by the user and the `Workflow` tool is absent.

```
REVIEW_UNAVAILABLE_NO_FANOUT: this skill runs its reviewer roles inside a workflow, and this context has no Workflow tool, so no role could run. Re-run it from the main thread. A sub-agent context is the usual cause.
```

The no-fanout payload Claude returns as a sub-agent. OUTPUT-JSON.md gives the field rules.

```json
{
  "coverage": "impossible",
  "roles_launched": [],
  "roles_missing": [],
  "findings": [],
  "skipped_reason": "no fanout: the Workflow tool is unavailable in this context, so no reviewer role could be dispatched"
}
```

Role 1 prompt, the baseline copy of the block in roles/01-agents-md.md.

```
Your job: audit the changes for compliance with the relevant AGENTS.md / CLAUDE.md files
(root + any sub-project AGENTS.md whose directory the diff touches). Read each one in full.

Note that AGENTS.md is guidance for Claude as it WRITES code, so not every rule is a review
criterion. Ignore any that clearly only apply at authoring time (e.g. "use TodoWrite for tasks").
Focus on rules about what the resulting code must look like, contain, or avoid.

When flagging, cite the specific AGENTS.md file and the rule text.

Discount pre-existing violations on lines the diff did not touch. A violation the diff moved or
reindented without otherwise changing is pre-existing, not new. This applies to every AGENTS.md
section, not just one, and it is what keeps a compliance sweep from reporting the age of a file as
though the branch had introduced it.

Say what compliance would look like, concretely, for each finding. Name the construct that
replaces the violating one. A finding that only cites the rule leaves the reader to design the fix,
and a rule that has no obvious compliant form is a finding worth dropping rather than filing.
```

Role 4 prompt, the baseline copy of the block in roles/04-prior-pr.md.

```
Your job: for each file in the diff (get the list via `<FILES_COMMAND>`),
search for past PRs that touched the same files:

  gh pr list --search "<file-path>" --state merged --limit 10 --json number,title,url

For the top few hits, read review comments:

  gh pr view <pr-number> --comments

**Bound the fan-out, and say when you did.** Four roles make remote calls, being this one, #3, #10
and #11, and this is the one whose call count scales with the diff. #3 and #11 call once per run and
#10 scales with the ticket count. Here it is one search per changed file plus a comment read per
hit. Search the **10 files
with the most lines changed** and stop. Read comments on at most **3 PRs per file**. Any finding
you emit after truncating says so in one clause, naming what was skipped, such as "searched the 10
largest of 34 changed files". A truncation nobody can see reads as an exhaustive search that found
nothing, which is the one outcome this role must never produce silently.

Surface any past feedback that applies to the current change. Past reviewers may have already
flagged the same class of issue, or there may be agreed-upon conventions documented in the
discussion.

VERIFY EVERY PR YOU CITE, BEFORE YOU EMIT THE FINDING. `gh pr list --search` is a fuzzy match, so
it is easy to end up citing a PR number that does not exist or does not touch these files. For
each PR you intend to reference:

  gh pr view <N> --json number,title,url    # non-zero exit means it does not exist

Do not emit a finding citing a PR that fails this check, and do not soften it into a vaguer claim
to keep it. Quote the specific past comment you are relying on rather than summarizing "reviewers
previously said". An unquotable comment is one you should not be citing. If you cannot verify at
all (no `gh`, no MCP), you may still report, but you MUST state "citation unverified" in the
finding text.

Report `citation_verified: true` on findings whose PR you checked and resolved, and
`citation_verified: false` on findings you are reporting unverified.

You are READ-ONLY. Do not run `gh pr comment`, `gh pr review`, or any write command. If the
GitHub MCP read tools (find them with ToolSearch "github pull request") are preferred for
listing past PRs and reading their comments; fall back to read-only `gh` only when no MCP is
connected. Only if NEITHER a GitHub MCP nor `gh` is available, respond with "NO_ISSUES_FOUND"
and note the limitation.
```

Role 10 prompt, the baseline copy of the block in roles/10-ticket.md.

```
Your job: check whether the change implements the work its ticket(s) describe. You compare
each ticket's stated intent against what the diff actually does.

1. Collect ticket IDs from the change:
   - Commit messages in scope:
     - Branch mode: git --no-pager log <RANGE> --format='%s%n%b'
     - PR mode:     gh pr view <PR> --json commits
   - PR title and body (PR mode): gh pr view <PR> --json title,body
   Extract Jira-style IDs matching the regex [A-Z][A-Z0-9]+-[0-9]+ and deduplicate them.
   Discard obvious non-ticket matches such as encoding or version strings (e.g. UTF-8).

2. If you find NO ticket IDs, respond with exactly "NO_ISSUES_FOUND" and stop. Do NOT call
   acli. Do NOT trigger any permission prompt. The role is silent when there is nothing to
   check.

3. Read each ticket, preferring acli: acli jira workitem view <ID>
   If acli is not installed or errors because it is not authenticated, fall back to a
   Jira/Atlassian MCP. Search the available tools (e.g. ToolSearch
   "atlassian jira") for an issue-read tool and use it. Pull the title, description, and
   acceptance criteria.

   If NEITHER acli (installed + authenticated) NOR a Jira/Atlassian MCP (connected +
   authenticated) is available, you cannot perform this review. Stop and return exactly:
   TICKET_REVIEW_UNAVAILABLE: <one-line reason>
   This is NOT "no issues". It tells the caller the ticket check did not run, so the caller
   can warn the user.

   If one specific ticket cannot be read while the tooling works (bad ID, no access), mark
   just that ticket as unread and continue with the rest.

4. If a ticket references Datadog (a trace ID, a trace or dashboard URL, or a log query),
   investigate it through the Datadog MCP to understand the actual failure and whether the
   diff addresses it. Load the relevant Datadog skill first, per that MCP's own instructions.
   Keep this bounded to what the ticket explicitly references. Do NOT go fishing.

5. Compare intent against implementation. Flag places where the diff does not implement,
   only partially implements, or contradicts the ticket's stated requirements or acceptance
   criteria. For each finding, set category to "ticket" and ticket_id to the relevant ID.
   Anchor the finding to the file and line(s) where the gap shows up (or the file that
   should have changed but did not).

6. Regardless of whether you found gaps, end your response with one line listing every ticket
   you examined and its status:
   TICKETS_EXAMINED: <ID>=ok, <ID>=gaps, <ID>=unread
   (ok = read, no gaps; gaps = you raised at least one finding for it; unread = tooling worked
   but this ticket could not be read.) Omit this line only in the no-ticket-IDs case (step 2).

ABORT ON DENIAL: Running acli, MCP, or Datadog tools may prompt the user for permission. If
any such permission is denied, immediately stop and return exactly:
TICKET_REVIEW_SKIPPED: access denied
Do not retry and do not work around it. A denial is the user's signal to ignore this
reviewer.

DO NOT MASK FAILURE AS SUCCESS: never return NO_ISSUES_FOUND because you could not read the
tickets. NO_ISSUES_FOUND means "tickets read, code matches" or "no ticket IDs to check".
Inability to read tickets at all is TICKET_REVIEW_UNAVAILABLE (see step 3).

You are READ-ONLY everywhere: Jira (view only), Datadog (read only), GitHub (read only).
Never comment on, transition, or otherwise write to a ticket.
```

The common fragment, the baseline copy of the block in roles/_common-fragment.md.

```
Scope: <SCOPE_DESCRIPTION>

Run `<DIFF_COMMAND>` to see all changes.
Run `<FILES_COMMAND>` if you need just the list of changed files.

[PR mode only] Also run `gh pr view <PR> --json title,body,baseRefName` for PR context.
[Branch mode] Run `git --no-pager log <RANGE> --oneline` for commit context.

Also read the project AGENTS.md and CLAUDE.md files (root + sub-project) relevant to the
changed files. They contain mandatory quality standards and coding conventions.

Discount or downscore findings that look like:
- Pre-existing issues (on lines the diff didn't touch)
- Things that look like bugs but aren't on closer inspection
- Pedantic nitpicks a senior engineer wouldn't raise
- Issues a linter / typechecker / compiler would catch (assume CI runs these, so don't run them)
- General code-quality complaints (test coverage, generic security advice, doc) unless explicitly
  required by AGENTS.md (these have dedicated roles below; don't generalize from them)
- Issues called out in AGENTS.md but explicitly silenced in code (e.g. a lint-ignore comment)
- Changes in functionality that are obviously intentional or directly related to the broader change

Return a structured list of findings. For each finding include:
- File path and line number(s)
- Severity: critical | major | minor | suggestion
- Clear description of the issue or improvement
- Suggested fix (code snippet or approach)

If you find NO issues, respond with exactly: "NO_ISSUES_FOUND"

You are one of the reviewers running concurrently (up to 11; fewer when the caller
restricted the set via `--roles`). Do NOT coordinate with the others.

IMPORTANT: Do not run `gh pr comment`, `gh pr review`, `gh pr edit`, or any command that
writes to GitHub. Read-only gh commands (gh pr list / view / diff / search) are permitted
only if your role below explicitly requires them. Prefer the GitHub MCP read tools (find them with
ToolSearch "github pull request"); fall back to those read-only `gh` commands only when no MCP
is connected. Both are equally read-only. Never use a write tool.

IMPORTANT: read-only covers the WORKING TREE as well, and that is a separate rule from the GitHub
one above. You share one checkout with the orchestrator and with every other agent in this run.
Never edit, create, or delete a file. Never run a command that changes tracked content, meaning
`git checkout -- <path>`, `git checkout .`, `git restore`, `git reset --hard`, `git clean`, `rm`,
or `git push`. Two runs have already lost work this way. One discarded a user's uncommitted edits
with no stash entry to recover from. Another reverted a file mid-review, and other roles read the
reverted state and reported on it.

A negative control is not yours to run. Reverting a fix to watch its test fail is a good check,
and it needs the tree, which you do not own. Report the finding and say that a negative control
would confirm it. The orchestrator owns the tree and runs controls in its own fix phase. When you
need to see pre-change content, use `git show <ref>:<path>`, which writes nothing.
```
