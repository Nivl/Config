# review-roles data

The agent-neutral data of the `review-roles` batch, extracted from Claude's engine
`shared_config/claude_new/workflows/review-roles.js`. That script stays a byte copy of the baseline,
so it is the source. `tests/workflow_data_parity_test.sh` fails when this folder and the script
disagree. [CONTRACT.md](../CONTRACT.md) states what an engine does with it.

## Files

| File | Holds | From the script |
|---|---|---|
| `schemas.json` | `FINDING` and `ROLE_OUTPUT`, with `FINDING` written out in full inside `ROLE_OUTPUT` | the `FINDING` and `ROLE_OUTPUT` consts |
| `constants.json` | `STAMP` (the first prompt line), `MCP_ROLES`, `MCP_LEAF` (the leaf for those roles) and `LITE_LEAF` (the leaf for the rest) | `stamp`, `MCP_ROLES`, `agentTypeFor` |
| `prompt.md` | The whole role prompt | the template in `run` |
| `examined.md` | The `## Already examined in this run` section, starting with its two leading newlines | `examinedBlock` |

## Reading a template

A `.md` template is the file's text minus its one trailing newline. A placeholder is `{{NAME}}`,
upper case and underscores. Fill every placeholder in one pass, so a value that holds `{{X}}` is
not expanded again. A placeholder with no value is an error, not an empty string.

## Placeholders

`STAMP` in `constants.json`:

| Placeholder | Value |
|---|---|
| `{{INSTANCE}}` | The instance number. |
| `{{ROLE}}` | The role number. |
| `{{ATTEMPT}}` | `1`, or `2` on the retry. |
| `{{TAG}}` | `args.tag`, or `none` when it is absent or null. An empty string stays empty. |
| `{{TARGET}}` | `args.target`. |

`prompt.md`:

| Placeholder | Value |
|---|---|
| `{{STAMP}}` | The filled `STAMP`. It is the first line. |
| `{{COMMON_FRAGMENT}}` | `args.common_fragment`. |
| `{{ROLE_PROMPT}}` | `args.role_prompts["<role>"]`. |
| `{{TARGET}}` | `args.target`. |
| `{{MODE}}` | `args.mode`. |
| `{{INSTANCE}}` | The instance number. |
| `{{INSTANCES}}` | `args.instances`. |
| `{{EXAMINED_BLOCK}}` | The filled `examined.md` when `args.examined` is set and not empty, else the empty string. |

`examined.md`:

| Placeholder | Value |
|---|---|
| `{{EXAMINED}}` | `args.examined`. |
