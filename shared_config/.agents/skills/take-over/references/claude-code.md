# Claude

How Claude Code carries out the steps of [SKILL.md](../SKILL.md) that differ per agent. The verbs
are in `~/.melvin/config/shared_config/.agents/agent-tools/claude-code.md`. Claude's text here is
the baseline skill's text, so a Claude run behaves as it did before the port. Everything else, the
scratch directory, asking the user and where the run executes, is on
`../work-on/references/claude-code.md`.

## Step 0: the PR lookup

`<scratch>` is `/tmp/claude`. The sweep, as Claude runs it:

## Moved to the Claude workflow

```
gh pr list --state open --search <KEY> --limit 100 --json number,title,url,headRefName,author,isDraft,isCrossRepository > /tmp/claude/take-over-<KEY>-prs.json
gh pr list --state open --limit 300 --json number,title,url,headRefName,author,isDraft,isCrossRepository > /tmp/claude/take-over-<KEY>-open.json
```

The PR read in Step 9 is `gh pr view <PR> --json title,body,isDraft > /tmp/claude/take-over-<KEY>-pr.json`.
The edited body is written to `/tmp/claude/take-over-<KEY>-pr-body.md`.

## Asking the user

Every question is `AskUserQuestion`. The baseline wording at the two places this skill names it:

- Step 0, several entries: "ask which one with `AskUserQuestion`".
- B3: "put the pick to the user in one `AskUserQuestion`", two options, approve and change.

## B2: the fresh checker

Launch one fresh `general-purpose` subagent with the `Agent` tool, from the main thread. Pass
`subagent_type: general-purpose` and the brief SKILL.md lists.
