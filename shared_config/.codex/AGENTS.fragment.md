## No `git init` or identity change inside an existing repo

The `deny-git-init-in-repo.py` hook denies `git init` and `git config user.name` / `user.email` (local scope) when the command's cwd sits inside a repository, meaning a `.git` exists in that directory or one above it. Run fixture initialization from a disposable directory outside an existing checkout, with nothing above it, and both commands run there untouched. `--global` and `--system` config writes are not this hook's concern. The case it stops is a sub-agent whose fixture setup ran against the real repo. One review agent did that: the `git init` was a no-op, `git config user.email a@a.com` rewrote the repo's identity, and `git commit -qm init` landed a stray commit under it. The commit was reverted by hand, and the identity would have signed every later commit until someone read `git log`. The hook runs on every shell command, since it has to see `mkdir x && git init`, and it returns early on a command with no git in it. Tests in `tests/deny_git_init_in_repo_test.sh`.

<!-- agents:section "Code comments" -->

<!-- agents:section "Claims in authored prose" -->

<!-- agents:section "Commit-time checks" -->

<!-- agents:section "TypeScript: narrow with type guards, don't cast" -->

<!-- agents:section "Logging levels" -->

<!-- agents:section "Don't log at error and throw the same failure" -->

<!-- agents:section "Emitting metrics" -->

<!-- agents:section "Plain ASCII in authored prose" -->

<!-- agents:section "Installed CLI tools" -->
