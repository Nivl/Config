# Claude

How Claude Code carries out the steps of [SKILL.md](../SKILL.md) that differ per agent. This page
quotes the baseline where it replaced a passage, so a Claude run follows the baseline text there.
The verbs are in `~/.melvin/config/shared_config/.agents/agent-tools/claude-code.md`. Where this page
quotes a baseline passage, follow the quote in place of the neutral passage it replaces.

## Scratch directory

`<scratch>` is `/tmp/claude`, so every scratch file is `/tmp/claude/open-ticket-<slug>-*`. The
baseline paths, as Claude writes them.

"Delegated entry":

> Write `/tmp/claude/open-ticket-<slug>-plan.md` with everything Step 9 lists, show it, and proceed
> on the caller's recorded agreement.

Step 4's impact count:

> The handoff file on this path is `/tmp/claude/open-ticket-<slug>-queries.sql`, keyed by the same
> slug as the plan file.

Step 9:

> Write `/tmp/claude/open-ticket-<slug>-plan.md`.

DEDUP-QUERIES.md's git half:

> Each command writes to a file under `/tmp/claude/`, read back in a separate call.

## Moved to the Claude workflow

DEDUP-QUERIES.md's git commands, as Claude runs them.

```
git log -G'<pattern>' --all --oneline > /tmp/claude/open-ticket-<slug>-git-code.txt
git log --grep='<noun>' --all --oneline > /tmp/claude/open-ticket-<slug>-git-msg.txt
git log --oneline --all -- <path> > /tmp/claude/open-ticket-<slug>-git-path.txt
```

## Step 0 item 1: finding the Atlassian MCP

The baseline sentence:

> Search for it with `ToolSearch "atlassian jira"`.

## Step 0 item 2: the hook and the backstop

The `deny-review-in-workflow` hook is registered for Claude. The baseline sentences:

> **The primary control is the hook, not this check.** `open-ticket` sits in `DENIED_SKILLS` in
> `shared_config/.claude/hooks/deny-review-in-workflow.py`, so a `Workflow` whose text names this
> skill is denied before it starts.

> **There is no probe for this, so the check is weaker than it looks.** `in-depth-review` keys on an
> absent `Agent` tool, which is a signal it can test for.

## Step 4: the five readers and the inline fallback

Delegation is the `Agent` tool. The baseline sentences:

> On the fan-out path, launch these concurrently in one message.

> **Take the inline path when the `Agent` tool is absent, and say so in the plan file.**

The fallback holds as written. With no `Agent` tool, the main thread reads inline and the plan file
says so.

## Step 9: asking the user

The baseline says "Show it and wait." Show the plan file and wait for the user's own reply in this
run. `AskUserQuestion` is the ask verb on Claude, and the baseline names no tool for this gate, so
either a plain message or `AskUserQuestion` carries it. Only the user's answer opens the gate, per
"The Step 9 gate on every agent" in SKILL.md.

## Where you run, and telling

A workflow agent has neither `Agent` nor `Workflow`, and it has no human to reach. The hook denies a
`Workflow` whose script names this skill. A workflow agent that reaches this skill without naming it
aborts at Step 0 item 2 with `GATE_UNREACHABLE_NO_HUMAN`, before any create.

A sub-agent launched with the `Agent` tool usually has no user to answer Step 9 either. Treat
yourself as one when your task came from another agent's prompt rather than from the user. Then
Step 0 item 2 aborts with `GATE_UNREACHABLE_NO_HUMAN`. A delegated call from `work-on` runs in the
main thread, not in a sub-agent, so it reaches the user. When you cannot tell, Step 0 item 2 says
to stop.

Check your own tool list for Step 4. `Agent` absent means the inline path.
