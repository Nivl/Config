# Phase 4: Agent-neutral skills within Gemini's limits

Read `docs/superpowers/plans/2026-12-16-generic-agent-config/README.md` (Global Constraints) and the skill rows of `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`.

The source for every skill is the frozen baseline in `shared_config/.claude/skills/<name>/`. The Gemini port's split is the starting layout where it exists. Its wording changes are kept only where `AUDIT.md` marks them `adapt` or `fix`.

### Task 1: Tool vocabulary pages and the coverage test

**Files:**
- Create: `shared_config/.agents/agent-tools/{claude-code,codex,gemini-cli}.md`
- Create: `tests/skills_coverage_test.sh`
- Modify: `.github/workflows/tests.yml` (job `skills-coverage`)

**Interfaces:**
- Produces the neutral vocabulary skills use. Each page maps every verb to that agent's mechanism, in a table:

  | Verb in skills | Claude | Codex | Gemini |
  |---|---|---|---|
  | delegate to the `<type>` agent | `Agent` tool, `subagent_type: <type>` | spawn the `<type>` agent from `~/.codex/agents/<type>.toml` | follow `~/.melvin/config/shared_config/.gemini/personas/<type>.md` in a sub-agent |
  | run the `<name>` batch | `Workflow` tool, saved workflow `<name>` | `node ~/.codex/workflows/run.mjs <name>` | `run_workflow` with `ScriptPath` = `~/.melvin/config/shared_config/.gemini/workflows/<name>.py` |
  | ask the user | `AskUserQuestion` | ask in the reply and stop | `ask_question` |
  | track tasks | `TodoWrite` | the plan tool | the task list tool |
  | open a worktree | `EnterWorktree` | `wt <branch>`, then use absolute paths | `wt <branch>`, then `Cwd` on each call |

  Each page also states whether the shell CWD persists (Claude: yes. Gemini: no. Codex: check it in this step by running `cd /tmp` and then `pwd` as two separate calls in a Codex session, and record the answer) and which hooks are registered for that agent.
- Each skill's `SKILL.md` carries this line right after its frontmatter: `Before acting, read the page for your agent in ~/.melvin/config/shared_config/.agents/agent-tools/ (claude-code.md, codex.md or gemini-cli.md) for how to carry out the verbs below.` The path is absolute because skill folders are symlinked, which breaks relative paths.
- `tests/skills_coverage_test.sh <skill>` compares the baseline skill directory to `shared_config/.agents/skills/<skill>/`:
  1. Every `#`-heading text in the baseline appears as a heading in the new directory. Fail lists the missing ones.
  2. Every fenced code block in the baseline appears verbatim in the new directory, unless it's listed in the new skill's `references/claude-code.md` under `## Moved to the Claude workflow`.
  3. It writes `docs/superpowers/plans/2026-12-16-generic-agent-config/audit/skills-coverage-<skill>.txt`, listing the baseline sentences with no exact match in the new directory. The reviewer reads this file, and it doesn't fail the test.

- [ ] **Step 1:** Write the three vocabulary pages.
- [ ] **Step 2:** Write the coverage test. Fixture cases under `/tmp/claude`: a dropped heading fails, a dropped code block fails, and a reworded sentence passes and appears in the report.
- [ ] **Step 3:** Run `bash tests/skills_coverage_test.sh --self-test`. Expected: PASS.
- [ ] **Step 4:** Commit: `feat(agents,skills): neutral tool vocabulary and skill coverage test`.

### Tasks 2 to 9: One task per skill group

Use the same steps for each group. A group is done when its rows pass `tests/agents_limits_test.sh`, `tests/skills_coverage_test.sh <skill>`, and every existing suite run with `SKILLS_ROOT=$PWD/shared_config/.agents/skills`.

| Task | Skills | Baseline SKILL.md bytes | Split starting point |
|---|---|---|---|
| 2 | `rpe`, `writing-work-docs`, `open-pr`, `fix-pr` | 2,244 / 9,219 / 15,259 / 10,067 | none needed, wording only |
| 3 | `gh-style-review` | 32,523 | new split. Move the prompt body to `PROMPT.md` |
| 4 | `in-depth-review` | 38,078 | Gemini port, still 36,803, split further |
| 5 | `pr-review` | 37,507 | Gemini port, still 34,878, split further |
| 6 | `review-and-fix` | 89,406 | Gemini port: `STEP-0-AND-1.md`, `STEP-2-FIX.md`, `STEP-3-AND-4.md` |
| 7 | `work-on` (incl. `VALIDATION.md` 103,493) | 162,460 | Gemini port: `PREFLIGHT-AND-VALIDATE.md`, `BUILD-AND-SHIP.md`, `VERDICT-AND-JIRA.md`, `FINAL-REPORT.md`, `FLAGS.md` |
| 8 | `take-over` | 17,210 | wording only. Drop the ports' `RECORD.md` and `classify-commits.py` (`extra`) |
| 9 | `open-ticket` | 47,589 | Gemini port: `DISCOVER-AND-SWEEP.md`, `DRAFT-AND-CREATE.md` |

**Files (per group):**
- Create: `shared_config/.agents/skills/<skill>/**`
- Create: `shared_config/.agents/skills/<skill>/references/{claude-code,codex,gemini-cli}.md` only when the skill has a step that differs per agent beyond the shared verbs (for example `in-depth-review`'s role launch, or `review-and-fix`'s usage lines that only Claude records).

- [ ] **Step 1:** Copy the baseline skill directory into `shared_config/.agents/skills/<skill>/`.
- [ ] **Step 2:** Run `bash tests/skills_coverage_test.sh <skill>`. Expected: PASS (identical copy). Run `bash tests/agents_limits_test.sh`. Expected: FAIL for any oversized file.
- [ ] **Step 3:** Replace each tool name with its verb from Task 1. Agent names are `Agent`, `Workflow`, `AskUserQuestion`, `TodoWrite`, `EnterWorktree`, `Skill`, and Claude-only paths such as `~/.claude/workflows`. Find them with `rg -n 'Agent tool|Workflow|AskUserQuestion|TodoWrite|EnterWorktree|subagent_type|~/.claude' shared_config/.agents/skills/<skill>`. Add the vocabulary line after the frontmatter.
- [ ] **Step 4:** Split oversized files along the starting point in the table. `SKILL.md` keeps the step list and names the page each step reads. Apply the `fix` and `regression` rows from `AUDIT.md` for this skill. Then fill the per-agent `references/` pages from the `adapt` rows.
- [ ] **Step 5:** Run the limits test, `tests/skills_coverage_test.sh <skill>`, and every existing suite with `SKILLS_ROOT` pointed at the new tree. Expected: PASS. Then read `docs/superpowers/plans/2026-12-16-generic-agent-config/audit/skills-coverage-<skill>.txt` and confirm that each unmatched sentence is a verb replacement, a moved sentence, or an `AUDIT.md` row.
- [ ] **Step 6:** Commit: `feat(agents,skills): port <skill> to the shared tree`.

### Task 10: Point tests at both trees in CI

**Files:**
- Modify: `.github/workflows/tests.yml` (`skills_root: [old, new]` matrix on `work-on-validation`, `open-ticket-contract`, `usage-lines-hook`, `deny-review-in-workflow-hook`)

- [ ] **Step 1:** Add the matrix and run the workflow locally with each root. Expected: PASS for both.
- [ ] **Step 2:** Update `AGENTS.md` Layout (`shared_config/.agents`) and Tests & CI. Commit: `ci(agents): run skill suites against the shared tree`.
