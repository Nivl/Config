# Gemini (Antigravity) spike findings

Run on 2026-12-16 against the real `~/.gemini`, with the user's approval. `agy` has no option that points it at another plugin dir or home, so the spike used a throwaway plugin `melvin-spike` and a dummy `melvin-spike.bkp` folder under `~/.gemini/config/plugins/`. It also used one throwaway skill link in each of `~/.agents/skills` and `~/.gemini/skills`. All of them were removed afterwards, and `agy plugin list` was back to its four plugins. No settings file or credential file was read or changed.

The checks used `agy plugin list` and `agy -p ... --sandbox` prompts that asked for the skill names and the rule word, and ran `true` once.

## Answers

| Question | Answer | Evidence |
|---|---|---|
| (a) Does a skill load when `skills/<x>` is a symlink? | Yes, at runtime. | A skill linked at `plugins/melvin-spike/skills/spike-linked`, pointing at a dir under `/tmp`, is listed by the model. `agy plugin list` does not count symlinked skills, so it is not evidence either way. It showed 0 skills for the plugin while the skill loaded. A whole `skills` dir symlink was checked only with `agy plugin list`, so it is unverified at runtime. |
| (b) Do `rules/AGENTS.md` and `hooks.json` load when they are symlinks? | Yes. | `agy plugin list` counted 1 rule and 1 hook. The model answered with the word only the linked rule held, and the linked hook ran. |
| (c) Does a hook `command` run through a shell, so `$HOME` expands? | Yes. | The hook `printf '%s\n' "$HOME" > /tmp/claude/gemini-spike-out/home.txt` wrote the real home path. The redirect also worked, which needs a shell. |
| (d) With `~/.gemini/skills -> ~/.agents/skills` present, does a skill appear twice? | No. | `find-skills` is a real dir in `~/.agents/skills` and a link in `~/.gemini/skills`, and it is listed once. Skill names shared by the `melvin-dev-kit` plugin and `~/.agents/skills`, such as `fix-pr` and `rpe`, are also listed once. Which copy wins on a name clash was not tested. |
| (e) Does a `*.bkp` directory under `plugins/` load as a plugin? | Yes. | `melvin-spike.bkp`, with a `plugin.json` and one skill, was listed as an enabled plugin, and its skill was available to the model. |

## Other findings

- Antigravity reads `~/.agents/skills` itself. The mlflow skills, which exist only there, are listed. Symlinked entries there load too, as `spike-agents-link` showed. Symlinked entries in `~/.gemini/skills` also load (`spike-gemini-link`).
- So the Codex target's per-entry links in `~/.agents/skills` also reach Gemini. A skill linked from both the plugin and `~/.agents/skills` appears once.

## What this means for `GeminiTarget`

- `skills` can be a linked dir, linked per entry (`LinkEntries`), because (a) is yes.
- `hooks.json` and `rules/AGENTS.md` can be symlinks, because (b) is yes.
- `GeminiHooks` keeps `$HOME` in hook commands, because (c) is yes. Ruling 2's expansion at install time is still harmless.
- Backups never go under `plugins/`, because (e) is yes. A `.bkp` copy of the plugin dir would load as a second plugin with the same skills and hooks. Every backup goes to the target `StateDir`.
- Before Phase 8 Task 1, decide which copy should win on a name clash between the plugin and `~/.agents/skills`. The old `~/.agents/skills` links point into `~/.codex/claude-migration`.

## Second spike: the whole plugin dir as a link

Run on 2026-12-16 with the user's approval. A throwaway plugin `melvin-spike2` was linked at `~/.gemini/config/plugins/melvin-spike2`, pointing at a dir under `/tmp`. Inside it, `skills` was a relative link to a sibling dir holding one skill. `rules/AGENTS.md` held a unique word, and `hooks.json` held one `run_command` hook that touched a marker file. The link and the dir were removed afterwards, and `agy plugin list` was back to its four plugins.

| Question | Answer | Evidence |
|---|---|---|
| Does a plugin load when its dir under `plugins/` is a link? | Yes. | `agy plugin list` listed it as enabled with 1 rule and 1 hook. |
| Does a skill load through a whole `skills` dir link? | Yes, at runtime. | The model listed `spike2-dirlink` under `plugins/melvin-spike2/skills/`. This settles what (a) left open. |
| Do the rule and hook load through the linked plugin? | Yes. | The model answered with the rule's word, and the hook's marker file appeared after it ran `true`. |
| Does Antigravity write into a plugin dir? | Not in this run. | A file listing of the linked tree before and after the run was identical. |

So the Gemini target can link the whole plugin dir into the repo, with `skills` and `hooks` as links committed in git.
