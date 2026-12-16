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
