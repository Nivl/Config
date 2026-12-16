---
name: gh-style-review
description: >
  Locally mirrors the prompt sent by `@claude review` (the `anthropics/claude-code-action`
  GitHub Action). Two modes. PR mode (arg is a PR number / URL, or auto-detected from the
  current branch) pre-fetches the same PR context the Action injects (body, conversation
  comments, inline review-thread comments, prior reviews, changed files, the diff) into the
  same XML-tagged structure. Branch mode (arg is a git range like `origin/main..HEAD`) drops
  the comment-derived sections and reviews the diff, commit log and changed files. Prints the
  review to the terminal, or returns a structured JSON shape when invoked as a sub-agent by
  `pr-review` or `review-and-fix`. Output stays local: never posts to GitHub. Used as a
  parallel reviewer alongside `in-depth-review` by `pr-review` (1 instance) and
  `review-and-fix` (1 instance in iteration 1, only with `--gh-style`). Use when the user asks
  for "gh-style review", "@claude review locally", or the Action's prompt without GitHub.
---

Before acting, read the page for your agent in ~/.melvin/config/shared_config/.agents/agent-tools/ (claude-code.md, codex.md or gemini-cli.md) for how to carry out the verbs below.

# GitHub-Style Local PR Review

A local fidelity-replica of `@claude review`. Builds the same prompt the
[anthropics/claude-code-action](https://github.com/anthropics/claude-code-action/blob/main/src/create-prompt/index.ts)
sends to Claude when a comment matches the trigger phrase, then runs that prompt in **this**
session and prints the review.

## Why this exists vs. the built-in `/review`

| | built-in `/review` | this skill (`gh-style-review`) | `@claude review` on GitHub |
|---|---|---|---|
| Prompt body | ~20 lines, generic checklist | Same as right column (locally assembled) | ~150 lines, structured XML context |
| PR conversation comments | ❌ | ✅ | ✅ |
| Inline review-thread comments | ❌ | ✅ | ✅ |
| Prior submitted reviews | ❌ | ✅ | ✅ |
| Changed-files list with SHAs | ❌ | ✅ | ✅ |
| Image attachments | ❌ | ❌ (deliberately dropped) | ✅ |
| CLAUDE.md compliance directive | implicit | ✅ explicit | ✅ explicit |
| Output destination | terminal | terminal | GitHub PR comment (via MCP) |

## Argument

Single positional arg, optional. Auto-detects mode:

- **PR mode** — arg looks like `123`, `#123`, or a GitHub PR URL. Diff source = `gh pr diff`.
  Pre-fetches the full PR conversation context (comments, review threads, prior reviews) so
  the review can cross-reference what humans have already raised. **Draft PRs are accepted.**
  Reviewing a draft is a valid workflow.
- **Branch mode** — arg is a git revision range (e.g. `origin/main..HEAD`, `HEAD~5..HEAD`).
  Diff source = `git diff` from the merge base (see the two-dot vs three-dot note below). No PR
  required. The comment-derived XML sections
  (`<comments>`, `<review_comments>`, `<prior_reviews>`) and the `## Discussion Context`
  output section are **omitted** in this mode. There's nothing to fetch.

If no arg is supplied:
1. First try PR mode by detecting an open PR for the current branch via
   `gh pr view --json number,state,isDraft,url`. If one exists (any state OPEN), use it.
2. Otherwise fall back to branch mode with range `origin/<default-branch>..HEAD`
   (default branch detected via `git remote show origin | grep 'HEAD branch' | awk '{print $NF}'`,
   fallback `main`).

### Modifier flags

- `--raw` — skip the default `< 70` confidence filter. Print every scored finding (0–100)
  with its confidence tag. Useful when you want to see the moderate-confidence stuff the
  filter would normally hide, or when sanity-checking why a review came back "Clean".
  Callers that apply their own threshold (`pr-review` uses 60, `review-and-fix` uses 50)
  pass this flag.

Example invocations:

```
/gh-style-review                       # auto-detect: PR if branch has one, else branch mode
/gh-style-review 1234                  # PR mode, default filter (>= 70)
/gh-style-review #1234 --raw           # PR mode, no filter (every scored finding shown)
/gh-style-review origin/main..HEAD     # branch mode, default filter
/gh-style-review HEAD~5..HEAD --raw    # branch mode, no filter
```

## GitHub access (GitHub MCP with `gh` fallback)

Every GitHub call below is written as a `gh` command for reference. **Prefer the GitHub MCP
server when it is connected; use the `gh` command only as a fallback when no GitHub MCP is
available (or its tools don't cover the call).**
Find the tools for "github pull request" and call the operation matching the `gh` call:

| `gh` call used here | GitHub MCP equivalent (confirm the exact name when you find the tools) |
|---|---|
| `gh auth status` | n/a — instead confirm a GitHub PR tool is exposed and authenticated (not just an `authenticate` stub) |
| `gh pr view <N> --json …` | get pull request (metadata) |
| `gh pr diff <N>` | get pull request diff |
| `gh pr view <N> --json files` | get pull request files (changed files) |
| `gh api …/issues/<N>/comments` | get issue comments (PR conversation) |
| `gh api …/pulls/<N>/comments` | get pull request review comments (inline threads) |
| `gh api …/pulls/<N>/reviews` | get pull request reviews (prior reviews) |
| `gh api …/contents/<path>?ref=<SHA>` | get file contents at a ref |

Prefer the GitHub MCP when connected; fall back to `gh` only when no MCP is available. Both
paths are **read-only** here. Read calls map to read tools, so the "never writes to GitHub"
constraint is unchanged. If NEITHER a GitHub MCP nor `gh` is available, surface that and stop:
PR mode cannot proceed without PR context. Local `git` calls (`git show`, `git fetch`,
`git diff`, `git log`) need no `gh` and are unaffected.

## Step 0: Setup

1. Confirm GitHub access: prefer a GitHub MCP PR tool (per the **GitHub access** section above);
   if no MCP is connected, fall back to `gh auth status`. If neither is available, surface the
   failure and stop.
2. Resolve the repo root with `git rev-parse --show-toplevel` (everything below assumes the
   shell CWD is somewhere inside it).
3. Determine `<MODE>` (`pr` or `branch`) per the Argument rules above. Resolve mode-specific
   variables:

   **PR mode:**
   ```
   gh pr view <PR_NUM> --json number,baseRefName,headRefName,headRefOid,url,author,title,body,state,isDraft,createdAt
   ```
   Save `<OWNER>`, `<REPO>`, `<PR_NUM>`, `<BASE_REF>`, `<HEAD_REF>`, `<HEAD_SHA>` (= `headRefOid`), `<IS_DRAFT>`.

   Make the reviewed code readable locally **without disturbing the working tree.** The PR
   head may not be the branch you're on, and parallel sub-agents share one checkout, so do
   NOT `gh pr checkout`. Best-effort fetch the head commit (idempotent; ignore a failure from
   a concurrent run):
   ```
   git fetch origin pull/<PR_NUM>/head
   ```
   Files at the reviewed revision are then read with `git show <HEAD_SHA>:<path>`. If the
   object is missing, fall back to
   `gh api repos/<OWNER>/<REPO>/contents/<path>?ref=<HEAD_SHA> -H "Accept: application/vnd.github.raw"`.

   - If `state != "OPEN"`, **abort early** and (if invoked as a sub-agent) return a
     `skipped_reason` of `"PR <N> is <state>; gh-style-review requires an open PR."`.
   - If exit non-zero (no PR found despite an arg pointing at one), abort with
     `skipped_reason` `"could not resolve PR <arg>"`.

   **Branch mode:**
   ```
   git rev-list --count <RANGE>
   ```
   If the count is 0, abort early with `skipped_reason` `"empty range <RANGE>"`.
   Save `<RANGE>` and `<BASE_REF>` = the left side of the range (`origin/main` in
   `origin/main..HEAD`).

4. Read the repo's agent instruction files (`AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, whichever exist) so the review honors project-specific guidance.
   The GitHub Action enforces this and so should we.

## Step 1: Pre-fetch context

Fetch the sections relevant to the active `<MODE>` in parallel (single Bash message with
multiple calls), then format into the matching XML section. **Drop any section whose fetch
returns empty.** Don't inject `<comments></comments>` when there are no comments. Just
omit the tag. When a GitHub MCP is connected (the preferred path), each `gh`/`gh api` call in the tables below uses its
GitHub MCP equivalent (see **GitHub access**); the MCP returns JSON, so format from that
instead of the `gh` output.

### PR mode fetches

| XML section | gh call | Notes |
|---|---|---|
| `<formatted_context>` | from the `gh pr view` JSON in Step 0 | title, author, base->head, state, createdAt |
| `<pr_or_issue_body>` | `.body` from the same JSON | render markdown verbatim |
| `<comments>` | `gh api repos/<O>/<R>/issues/<N>/comments` | issue-thread comments on the PR |
| `<review_comments>` | `gh api repos/<O>/<R>/pulls/<N>/comments` | inline diff-thread comments |
| `<prior_reviews>` | `gh api repos/<O>/<R>/pulls/<N>/reviews` | already-submitted formal reviews |
| `<changed_files>` | `gh pr view <N> --json files` | path + sha + +/- counts |
| `<diff>` | `gh pr diff <N>` | the full diff |
| `<metadata>` | constructed locally | repo, pr_number, base_ref, head_ref |

### Branch mode fetches

| XML section | command | Notes |
|---|---|---|
| `<formatted_context>` | constructed locally | range, base_ref, current_branch, commit_count |
| `<commit_log>` | `git log --pretty=format:'%h %s%n%b' <RANGE>` | replaces `<pr_or_issue_body>`; one entry per commit |
| `<changed_files>` | `git diff --name-status <BASE>...<HEAD>` | status + path; no SHAs (range-relative) |
| `<diff>` | `git diff <BASE>...<HEAD>` | the full diff |
| `<metadata>` | constructed locally | range, base_ref, head_ref |

For the two `git diff` rows, convert `<RANGE>`'s two dots to three (`<BASE>..<HEAD>` becomes
`<BASE>...<HEAD>`) — do not pass the literal `<RANGE>` string through to `git diff`. Unlike
`git log`/`git rev-list`, where two dots already means "commits in HEAD not in BASE" (merge-base
aware), `git diff`'s two-dot form is a literal comparison of the two commits' trees with no
merge-base logic at all. If `<BASE>` has advanced independently since the branch diverged (an
ordinary state for any feature branch that has sat for a while), a two-dot `git diff` shows every
one of those independent `<BASE>`-side commits reverted, on top of the branch's real changes.
Three-dot diffs from the merge-base instead, which is what "what did this branch change" means,
and is a no-op change when there's no divergence to begin with. `git rev-list --count <RANGE>` in
Step 0 and `git log <RANGE>` above are unaffected; their two-dot form was already correct.

**Branch mode deliberately omits** `<comments>`, `<review_comments>`, and `<prior_reviews>`.
There's no PR to fetch them from. The reviewer is told (in Step 2) that these tags are
absent so it won't search for a Discussion Context to surface.

### Common formatting

Each comment-list section should be a flat sequence like:

```xml
<comments>
  <comment author="…" created_at="…" url="…">
  …body…
  </comment>
  …
</comments>
```

`<review_comments>` additionally carries `path`, `line` (or `start_line`+`line` for ranged
comments), and `diff_hunk`. `<prior_reviews>` carries `state` (APPROVED / CHANGES_REQUESTED
/ COMMENTED) and the review body.

**Skip image downloading.** The Action saves attached images to disk and inlines paths;
locally that's expensive plumbing for limited gain. If the user explicitly needs vision,
they can re-run with `--with-images` (not implemented in v1; punt to a future iteration).

## Step 2: Assemble the prompt

Claude reads the assembled prompt from `references/claude-code.md`. Every other agent reads it from `PROMPT.md`. `PROMPT.md` also holds the Output Format section for all agents, which says how findings are graded and printed. Concatenate the sections in the order the prompt shows. The order mirrors `create-prompt/index.ts` and matters because the trailing instructions reference earlier tags by name. Then run the review instructions against the result. Sections marked "PR-only" are omitted in branch mode.

## If invoked as a sub-agent (by `pr-review` or `review-and-fix`)

When the caller's prompt asks for structured JSON output (typically alongside `--raw`),
**skip the terminal-formatted output in `PROMPT.md`** and return this exact JSON shape:

```json
{
  "scope": "<SCOPE_DESCRIPTION>",
  "mode": "pr" | "branch",
  "pr_number": <int or null>,
  "pr_head_sha": "<sha or null>",
  "range": "<range or null>",
  "raw": <true if --raw was set, else false>,
  "summary": "<short summary of what changed (mirrors the 'Summary' section above)>",
  "verdict": "APPROVE | REQUEST CHANGES | COMMENT",
  "findings": [
    {
      "id": "<file:line-range>",
      "title": "<one-line description>",
      "file": "<path>",
      "line_range": "<L<start>-L<end> or single L<N>; null if not pinnable>",
      "severity": "critical | major | minor | suggestion",
      "category": "<bug | CLAUDE.md | history | prior PR | discussion | security | error-handling | test coverage | style>",
      "description": "<full text>",
      "suggested_fix": "<text or code snippet>",
      "confidence": <0..100>,
      "permalink": "<github blob URL with full SHA, if PR mode and available; null otherwise>"
    }
  ],
  "discussion_context": {
    "resolved": [
      {
        "quote": "<verbatim or paraphrase of the human comment>",
        "author": "<github_login>",
        "url": "<github comment URL>",
        "resolution": "<how the diff resolves it>"
      }
    ],
    "unaddressed": [
      {
        "quote": "<verbatim or paraphrase>",
        "author": "<github_login>",
        "url": "<github comment URL>",
        "gap": "<what's still missing>"
      }
    ]
  },
  "skipped_reason": "<if the skill bailed out early per Step 0, why; otherwise omit>"
}
```

Notes on the JSON contract:

- **Order of `findings`:** same as terminal mode — severity desc (critical -> major ->
  minor -> suggestion), then confidence desc within each severity.
- **`--raw` semantics:** when `raw=true`, include every scored finding (no filter applied).
  When `raw=false`, only findings with `confidence >= 70` appear in the array. The caller
  (`pr-review` at >=60, `review-and-fix` at >=50) will apply its own threshold post-merge.
- **`discussion_context` in branch mode:** both arrays are always empty `[]` (no PR comments
  to fetch). Don't omit the key. Orchestrators expect a stable shape.
- **`verdict` in branch mode:** still computed (`APPROVE` / `REQUEST CHANGES` / `COMMENT`),
  treating the commit range as if it were a hypothetical PR. Orchestrators may ignore it
  and roll their own per-iteration verdict.
- **No terminal output** when returning JSON. Don't print the markdown report and the JSON;
  the caller will be confused.
- **`skipped_reason`** is present iff Step 0 aborted (closed PR, empty range, etc.). When
  present, `findings` and `discussion_context` may be omitted entirely.

## Constraints

- **No GitHub writes.** `gh pr comment`, `gh pr review`, `gh pr edit`, `gh pr merge`,
  `gh pr close`, `gh issue create`, `gh issue comment` are all forbidden. Only read-only
  `gh` calls (the ones in Step 1) are permitted. The GitHub MCP path is read-only too.
  Use only its PR-read tools, never a review-create / comment / merge / edit tool.
- **No working-tree writes either.** This is a separate rule and it has been broken. When this
  skill runs as a sub-agent it shares one checkout with the orchestrator and with every other
  reviewer in that run. Never edit, create, or delete a file, and never run
  `git checkout -- <path>`, `git checkout .`, `git restore`, `git reset --hard`, `git clean`,
  `rm`, or `git push`. On 2026-08-26 a run of this skill reverted a source file to run a negative
  control and three concurrent roles read the reverted state. A negative control needs the tree,
  which this skill does not own, so report that one would confirm the finding and leave the tree
  alone. To read content at another revision, use `git show <ref>:<path>`, which writes nothing.
- **Compare against `origin/<BASE_REF>`**, never `main`/`master` directly. The PR may be
  targeting a non-default branch (release branch, stacked PR, etc.).
- **Always follow the target repo's agent instruction files** (`AGENTS.md`, `CLAUDE.md`, `GEMINI.md`) if present.
- **Print to the terminal only.** Do not write the review to a file unless the user asks.
- **Single review pass.** This skill is not iterative. For the iterate-and-fix loop see
  `review-and-fix`; for cross-instance triangulation see `pr-review` or `in-depth-review`.
- **Model policy (cost):** this skill spawns no sub-agents. It runs in one agent, and that is
  what makes its tier different from the in-depth wrappers'. Their tier governs orchestration
  while their findings come from role agents at the tier those agent definitions pin, so a
  cheap wrapper costs them nothing. Here the tier IS the review, because this agent does the
  reading and the judging itself. `pr-review` and `review-and-fix` therefore delegate to the
  `pr-review-finder-ghstyle` agent, whose definition pins the same tier as the role agents, so a
  comparison between the two reviewer kinds is not a comparison of tiers. That agent file is the
  single source of truth. Do not set a `model` override at the call site, and do not read this
  bullet as naming a tier of its own. Run directly by a user, it just uses the session model.
- **Sub-agent mode contract.** When invoked as a sub-agent and asked for JSON, return the
  exact shape in "If invoked as a sub-agent" — including `discussion_context` (with empty
  arrays in branch mode). Don't drop fields the orchestrator depends on.
