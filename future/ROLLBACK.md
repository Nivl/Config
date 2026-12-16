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
