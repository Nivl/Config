## Shell working directory does not persist

Each `run_command` call starts in a fresh shell session. Working directory changes (`cd`) and environment variables do not persist across calls. When running commands against another directory (such as a worktree or monorepo package), use per-command flags (`git -C <path>`, `make -C <path>`, `npm --prefix <path>`, `pytest --rootdir=<path>`), pass `Cwd` to `run_workflow`, or combine `cd <path> && <cmd>` in the same call.

## No `git init` or identity change inside an existing repo

The `deny-git-init-in-repo.py` hook denies `git init` and `git config user.name` / `user.email` (local scope) when the command's cwd sits inside a repository, meaning a `.git` exists in that directory or one above it. A fixture repo belongs under `/tmp/agy`, in a directory with nothing above it, and both commands run there untouched. `--global` and `--system` config writes are not this hook's concern. The case it stops is a sub-agent whose `cd` into its fixture did not carry to the next call, so the setup ran against the real repo. One review agent did that: the `git init` was a no-op, `git config user.email a@a.com` rewrote the repo's identity, and `git commit -qm init` landed a stray commit under it. The commit was reverted by hand, and the identity would have signed every later commit until someone read `git log`. The hook runs on every shell command, since it has to see `mkdir x && git init`, and it returns early on a command with no git in it. Tests in `tests/deny_git_init_in_repo_test.sh`.

## Review skills never run inside a workflow

Never run `in-depth-review`, `review-and-fix`, `pr-review`, `work-on`, `take-over`, or `open-ticket` inside a `run_workflow` script. A workflow agent cannot run nested `run_workflow` calls, and `open-ticket`'s approval gate has no human to reach. `hooks/deny-review-in-workflow.py` denies such a workflow. A leaf agent that spawns nothing, such as an individual review role, is fine inside one. A sub-agent usually lacks `run_workflow` too, so check your tool list rather than assuming it is there. The design and history are in `~/.melvin/config/AGENTS.md`.

<!-- agents:section "Code comments" -->

<!-- agents:section "Claims in authored prose" -->

<!-- agents:section "Commit-time checks" -->

<!-- agents:section "TypeScript: narrow with type guards, don't cast" -->

<!-- agents:section "Logging levels" -->

<!-- agents:section "Don't log at error and throw the same failure" -->

<!-- agents:section "Emitting metrics" -->

<!-- agents:section "Plain ASCII in authored prose" -->

## Reading large files without skipping truncated lines

`read_file` caps each response at 800 lines or 46,080 bytes, whichever hits first. When a call returns
`Partial read ... truncated at the 46080-byte limit`, lines between the last printed line and your
requested `EndLine` were omitted.

Do not advance `StartLine` past `EndLine` after a byte-truncated read. Follow up with `ByteOffset` on
the same line range, or re-read starting right after the last line actually printed, in chunks of at
most 500 lines. This matters most for skill files and rule files, where a skipped tail can hide a
mandatory gate.

<!-- agents:section "Installed CLI tools" -->
