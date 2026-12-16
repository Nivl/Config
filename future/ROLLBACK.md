# Rollback

Undo steps for each agent's cutover, written before that cutover runs. Run them in a regular terminal.

## Gemini (Task 8.1)

The sync moves the old plugin dir `~/.gemini/config/plugins/melvin-dev-kit`, whole, to
`~/.melvin/config/shared_config/.sync-state/gemini/backup/<YYYYMMDDHHMMSS>/.gemini/config/plugins/melvin-dev-kit`,
and prints that path. It then creates the link
`~/.gemini/config/plugins/melvin -> ~/.melvin/config/shared_config/.gemini/plugins/melvin`.

To undo, with `<stamp>` taken from the sync's output (or the only dir under `.sync-state/gemini/backup/`):

1. Remove the link and put the old plugin dir back:

   ```
   /bin/rm ~/.gemini/config/plugins/melvin
   mv ~/.melvin/config/shared_config/.sync-state/gemini/backup/<stamp>/.gemini/config/plugins/melvin-dev-kit ~/.gemini/config/plugins/
   ```

2. Forget the sync state, so the next Gemini sync is a first sync again:

   ```
   /bin/rm ~/.melvin/config/shared_config/.sync-state/gemini/last-sync-commit
   ```

3. `~/.gemini/antigravity-cli/settings.json` is not written by this cutover (the dry-run reports
   `gemini permissions in sync`). If a later sync writes it, the original is beside it as
   `settings.json.<YYYYMMDDHHMMSS>.bkp`. Copy that over `settings.json`.

4. Keep `gemini` out of `MELVIN_AGENTS` so `setup` does not sync it again. While it is out, a manual
   `melvin-config agents sync --agent gemini` would retire `melvin-dev-kit` again.

### Gemini follow-up: skills in `~/.agents/skills`

The plugin no longer carries skills. The Gemini sync (and later the Codex sync) links the 11 repo skills
into `~/.agents/skills/<name>`. The old entries there, links into `~/.codex/claude-migration/project/.agents/skills/<name>`,
are moved as links to `~/.melvin/config/shared_config/.sync-state/gemini/backup/<stamp>/.agents/skills/<name>`.
Entries the repo does not carry (mlflow, difit, find-skills and the rest) are not touched.

To undo, for each of the 11 names (fix-pr, gh-style-review, in-depth-review, open-pr, open-ticket, pr-review,
review-and-fix, rpe, take-over, work-on, writing-work-docs), with `<stamp>` from the sync's output:

```
/bin/rm ~/.agents/skills/fix-pr
mv ~/.melvin/config/shared_config/.sync-state/gemini/backup/<stamp>/.agents/skills/fix-pr ~/.agents/skills/
```

Undoing this alone brings back the duplicate skills in Antigravity. To return to the state before the Gemini
cutover, also run the steps above.

## Codex (Task 8.2)

Before the real sync, the current `~/.codex/AGENTS.md` is copied to
`~/.melvin/config/shared_config/.sync-state/codex/pre-cutover/AGENTS.md`, since the sync replaces it without
a backup. The sync itself backs up `config.toml` and `hooks.json` beside each file as
`<name>.<YYYYMMDDHHMMSS>.bkp` (mode 0600), and moves the 6 old files in `~/.codex/agents/` to
`~/.melvin/config/shared_config/.sync-state/codex/backup/<stamp>/.codex/agents/`. `~/.codex/claude-migration`
is not touched and stays on disk until Task 5.

To undo, with `<stamp>` values from the sync's output:

1. Restore the two config files:

   ```
   cp ~/.codex/config.toml.<stamp>.bkp ~/.codex/config.toml
   cp ~/.codex/hooks.json.<stamp>.bkp ~/.codex/hooks.json
   ```

2. Restore `AGENTS.md`:

   ```
   cp ~/.melvin/config/shared_config/.sync-state/codex/pre-cutover/AGENTS.md ~/.codex/AGENTS.md
   ```

3. Put the old agent files back. For each of in-depth-review-role-lite, in-depth-review-role,
   pr-review-approach-proposer, pr-review-finder-ghstyle, pr-review-nuanced-judge and review-scorer:

   ```
   /bin/rm ~/.codex/agents/review-scorer.toml
   mv ~/.melvin/config/shared_config/.sync-state/codex/backup/<stamp>/.codex/agents/review-scorer.toml ~/.codex/agents/
   ```

4. Remove what the sync added:

   ```
   /bin/rm -r ~/.codex/workflows
   /bin/rm ~/.codex/rules/melvin.rules
   /bin/rm ~/.melvin/config/shared_config/.sync-state/codex/last-sync-commit
   ```

5. Re-trust the hooks in Codex (`/hooks`), since trust is keyed by position.

`~/.agents/skills` is shared with Gemini. To point it back at the Codex port, see the Gemini follow-up section.

## Claude (Task 8.3)

`melvin-config claude sync` now syncs the new layout (`ClaudeTarget`). It merges `settings.json`, `CLAUDE.md`,
`AGENTS.md`, `agents/` and `commands/` from `shared_config/claude_new` into `~/.claude`, links each entry of
`~/.claude/skills` to `shared_config/.agents/skills/<name>` and each entry of `~/.claude/workflows` to
`shared_config/claude_new/workflows/<name>`. Its state lives in `~/.melvin/config/shared_config/.sync-state/claude/`.
On a first sync it reads the legacy `shared_config/.claude/.sync-state/last-sync-commit` for its merge base and
never writes that file. That state now sits in `shared_config/.sync-state/claude/legacy/`, so the lookup finds
no base unless it is moved back. The new `settings.json` calls each hook by its path under `shared_config/.agents/hooks` or
`shared_config/claude_new/hooks`.

The sync itself makes no backups. This machine's last Claude sync was 23dfd6f, before 563d94ac removed the
Bash sandbox and the dispatch-bash hooks, so the first run also brings those repo changes in. Before the real
run, the live files were copied by hand to `~/.melvin/config/shared_config/.sync-state/claude/pre-cutover/`:
`settings.json`, `AGENTS.md`, `CLAUDE.md`, `agents/`, `commands/`, `workflows/` (the links), and
`skills-listing.txt`, a listing of where each `~/.claude/skills` link pointed.

To undo, in a regular terminal:

1. To get back the exact pre-cutover files (sandbox on, the two removed agents), copy them back:

   ```
   cp -Rp ~/.melvin/config/shared_config/.sync-state/claude/pre-cutover/{settings.json,AGENTS.md,CLAUDE.md,agents,commands} ~/.claude/
   ```

2. To get the legacy layout instead, go back to the last commit that carries it. The `shared_config/.claude`
   tree and the `--legacy-layout` flag were removed after c39c05c2, so the legacy sync runs from that commit:

   ```
   cd ~/.melvin/config
   git checkout c39c05c2
   go build -o shared_config/.bin-remote/melvin-config ./cmd/melvin-config
   ```

   Then put the legacy state back and drop its merge base. Without a base, the legacy sync sees each home file
   that differs as an add-add conflict, and take-remote writes the `shared_config/.claude` copy. With the old base
   it would see only the home side changed and keep the new content:

   ```
   mv ~/.melvin/config/shared_config/.sync-state/claude/legacy ~/.melvin/config/shared_config/.claude/.sync-state
   /bin/rm ~/.melvin/config/shared_config/.claude/.sync-state/last-sync-commit
   melvin-config claude sync --legacy-layout --merge-resolution take-remote
   ```

   Each `~/.claude/skills` entry the legacy repo carries is re-pointed at `shared_config/.claude/skills/<name>`.
   Skill links into `.agents/skills` that the legacy repo does not carry stay.

3. Remove the workflow link the legacy layout does not carry:

   ```
   /bin/rm ~/.claude/workflows/work-on-validate.js
   ```

4. Forget the new target's sync state, so a later new-layout sync is a first sync again:

   ```
   /bin/rm ~/.melvin/config/shared_config/.sync-state/claude/last-sync-commit
   ```

5. Stay on c39c05c2 while the legacy layout is in use, because the skill links point into its
   `shared_config/.claude`. A detached checkout makes the bootstrap's `git pull` fail, so run `melvin-config setup`
   directly, and pass `--legacy-layout` to `setup` and to `agents sync`, or they sync the new layout again. To leave
   the legacy layout, check out the branch again, rebuild the binary and run `melvin-config claude sync`.

### Claude on another machine after the tree removal

A machine that pulls the removal of `shared_config/.claude` before its next Claude sync has a home that names the
removed tree. In copy mode `~/.claude/settings.json` calls hooks under `shared_config/.claude/hooks`, which are gone.
In symlink mode (`PERSONAL_COMPUTER=true`) `~/.claude/settings.json`, `CLAUDE.md`, `AGENTS.md`, `agents`, `commands`,
`skills` and `workflows` are links into the removed tree, so they dangle. Until a sync runs, Claude Code starts
without those hooks, and in symlink mode without a settings file.

`melvin-config setup` runs the Claude sync before the package install, so `melvin-config update` repairs the home
before the brew step. After a plain `git pull`, run `melvin-config claude sync` (or `melvin-config agents sync --agent
claude`) right away. In symlink mode each wrong link is moved aside as `<name>.<YYYYMMDDHHMMSS>.bkp` in `~/.claude`
before the new link is made. Those backups dangle and can be removed.
