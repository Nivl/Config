# Gemini

How Gemini (Antigravity) carries out the steps of [SKILL.md](../SKILL.md) that differ per agent.
The verbs are in `~/.melvin/config/shared_config/.agents/agent-tools/gemini-cli.md`. The rules in
SKILL.md hold on Gemini unchanged. This page names only the mechanism.

## Fan-out capabilities

- **Running the `review-roles` batch** is `run_workflow` with `ScriptPath` =
  `~/.melvin/config/shared_config/.gemini/workflows/review_roles.py`.
- **Delegating** is `invoke_subagent`, with the agent's persona from
  `~/.melvin/config/shared_config/.gemini/personas/<type>.md` prepended to the prompt.

When `run_workflow` is not among your tools, or the script is missing, the batch cannot run. That
is the no-fanout abort in Step 1. Print the shared `REVIEW_UNAVAILABLE_NO_FANOUT` line, or return
the shared payload in OUTPUT-JSON.md. Do not fall back to spawning the roles one by one with
`invoke_subagent`. The reason in SKILL.md applies here too.

## Running the review-roles batch

Call `run_workflow` with the script path above, a short `Description`, `Cwd` set to the repo, and
the Step 1 `args` as `Args`. Pass `role_prompts` and `common_fragment` built from the fenced blocks
in `roles/`, as Step 1 says. The script needs both. A role with no entry in `role_prompts` is not
launched. It comes back `findings: null` and `tickets_examined: null`, the log says
`inst<N> role<R> has no prompt, recorded as missing`, and it goes in `roles_missing` like any
other. The script puts the common fragment ahead of each role prompt, so do not prepend it yourself
as well.

The script gives each role attempt a time limit, 600 seconds unless `role_timeout_s` in `args`
says otherwise, and counts a timeout as a dead attempt. A role that times out twice comes back
`findings: null` and goes in `roles_missing` like any other.

The return has the shape Step 1 item 3 describes.

## Agent types and tier

Gemini has no named agent types. The script puts the `in-depth-review-role` persona on the line
after the stamp for roles 4 and 10, and the `in-depth-review-role-lite` persona for the rest, so the
stamp stays the first line. Roles run on `pro`, the Gemini
split in row U1 of `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`. Pass no `model` and no `effort` in `args`, as SKILL.md
Step 1 says.

Gemini has no per-agent tool allowlist, so the lite roles keep write tools. The working-tree policy
in SKILL.md is what keeps a role from editing the checkout.

The shell working directory does not persist between `run_command` calls. A role passes `Cwd` on
each call or uses absolute paths.

If a persona file is missing, every role it serves comes back `null`. Report it as SKILL.md's "If
either role agent type does not resolve" paragraph says.

## Scorers

Delegate each scorer batch with `invoke_subagent` on `flash`, the scorer tier in row U1.

## Collecting scorer results

Antigravity delivers each subagent's result to you when it finishes. Keep the `conversationId`
each spawn returns and match every result to one. To nudge a subagent use `send_message`, and to
stop one use `manage_subagents` with `Action="kill"`. A subagent that ends with no result has
reported nothing. Mark every finding in its batch `unscored` per COLLECTING.md.
