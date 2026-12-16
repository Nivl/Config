# Rollback

Undo steps for each agent's cutover, written before that cutover runs. Run them in a regular terminal.

## Gemini (Task 8.1)

Before the real sync, the whole plugin dir is copied to
`~/.melvin/config/shared_config/.sync-state/gemini/pre-cutover/melvin-dev-kit`. The copy sits outside
`~/.gemini/config/plugins/` because Antigravity loads any dir there as a plugin, a backup included.

To undo:

1. Put the old plugin dir back:

   ```
   /bin/rm -rf ~/.gemini/config/plugins/melvin-dev-kit
   cp -R ~/.melvin/config/shared_config/.sync-state/gemini/pre-cutover/melvin-dev-kit ~/.gemini/config/plugins/
   ```

2. Forget the sync state, so the next Gemini sync is a first sync again:

   ```
   /bin/rm ~/.melvin/config/shared_config/.sync-state/gemini/last-sync-commit
   ```

3. `~/.gemini/antigravity-cli/settings.json` is not written by this cutover (the dry-run reports
   `gemini permissions in sync`). If a later sync writes it, the original is beside it as
   `settings.json.<YYYYMMDDHHMMSS>.bkp`. Copy that over `settings.json`.

4. Keep `gemini` out of `MELVIN_AGENTS` so `setup` does not sync it again.

The sync also moves each old skill dir to
`~/.melvin/config/shared_config/.sync-state/gemini/backup/<stamp>/.gemini/config/plugins/melvin-dev-kit/skills/`.
Step 1 already restores them, so those moves need no separate undo.
