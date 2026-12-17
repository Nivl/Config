# Phase 2: Shared hook cores and per-agent adapters

Read `docs/superpowers/plans/2026-12-16-generic-agent-config/README.md` (Global Constraints, Review Focus 3) and the `adapt` and `fix` rows for hooks in `docs/superpowers/plans/2026-12-16-generic-agent-config/AUDIT.md`.

The shape: each hook's decision logic is a pure function over a normalized request. Thin adapters translate each agent's stdin payload into that request, and translate the decision back into the agent's stdout format. The old hooks in `shared_config/.claude/hooks/` stay registered for Claude until Phase 8.

### Task 1: Request/decision types and the three adapters

**Files:**
- Create: `shared_config/.agents/hooks/hooklib/__init__.py`
- Create: `shared_config/.agents/hooks/hooklib/model.py`
- Create: `shared_config/.agents/hooks/hooklib/adapters/{__init__,claude,codex,gemini}.py`
- Create: `shared_config/.agents/hooks/hooklib/run.py`
- Test: `tests/hook_adapters_test.sh`

**Interfaces:**
- Produces, in `hooklib/model.py`:
  ```python
  Agent = Literal["claude", "codex", "gemini"]
  ToolKind = Literal["shell", "workflow", "read", "write", "other"]
  CAPABILITIES: dict[Agent, frozenset[str]] = {
      "claude": frozenset({"transcript", "usage_lines", "workflow_tool"}),
      "codex": frozenset(),
      "gemini": frozenset({"workflow_tool"}),
  }
  @dataclass(frozen=True)
  class Request:
      agent: Agent; event: str; tool: ToolKind
      command: str; path: str; workflow: dict
      cwd: str; session_id: str; transcript_path: str | None
      raw: dict
      def has(self, capability: str) -> bool
  @dataclass(frozen=True)
  class Decision:
      kind: Literal["none", "allow", "ask", "deny", "context"]
      reason: str = ""
  ```
- Produces, in each `hooklib/adapters/<agent>.py`: `parse(raw: dict) -> Request | None` (None when the payload isn't this agent's shape), and `emit(decision: Decision, req: Request) -> str` (stdout text, "" for `none`).
- Produces, in `hooklib/run.py`: `main(logic: Callable[[Request], Decision], argv: list[str]) -> int`. It reads stdin and parses `--agent {claude,codex,gemini}` (default `claude`). It calls the adapter, writes `emit(...)`, and returns 0. Any exception or `parse() is None` returns 0 with no output (fail open).
- Payload mapping, from the ports and from today's Claude hooks:
  - **claude:** `tool_name` `Bash`, `Workflow`, `Read`, `Write|Edit|NotebookEdit` map to `shell/workflow/read/write`. The command is `tool_input.command`. Emit is `{"hookSpecificOutput":{"hookEventName":<event>,"permissionDecision":...,"permissionDecisionReason":...}}`. `context` emits `additionalContext`. The output must match today's hooks byte-for-byte: `json.dump` defaults, no trailing newline unless today's hook writes one.
  - **codex:** `tool_name` `Bash` maps to `shell`. The command is `tool_input.command`. `session_id` and `cwd` come from the payload. Emit the format the Codex port's `git_commands.py` and hooks write.
  - **gemini:** `toolCall.name` `run_command` maps to `shell` and `run_workflow` to `workflow`. The command is `toolCall.args.CommandLine`. The session is `conversationId`, and the transcript is `transcriptPath`. Emit is `{"decision":"deny","reason":...}`, from `_agy_hook.py`.

- [ ] **Step 1: Write the failing test.** `tests/hook_adapters_test.sh` drives a tiny logic module `/tmp/claude/hook_adapters.XXXXXX/echo_hook.py`, which denies with reason `X` when the command contains `deny-me`. Assertions:
  - claude `Bash` payload: stdout equals `{"hookSpecificOutput": {"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": "X"}}`
  - gemini `run_command` payload with `--agent gemini`: stdout equals `{"decision": "deny", "reason": "X"}`
  - codex payload with `--agent codex`: the Codex port's deny shape
  - a gemini payload sent with `--agent claude`: empty stdout, exit 0
  - `not json` on stdin: empty stdout, exit 0
  - `Request.has("transcript")`: true for claude, false for codex
- [ ] **Step 2:** Run `bash tests/hook_adapters_test.sh`. Expected: FAIL (module missing).
- [ ] **Step 3:** Implement `model.py`, the three adapters and `run.py` to the interfaces above.
- [ ] **Step 4:** Run again. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(agents,hooks): normalized hook request and per-agent adapters`.

### Task 2: Port each shared hook onto `hooklib`

The hooks to port into `shared_config/.agents/hooks/<name>.py` are: `deny-git-init-in-repo`, `deny-review-in-workflow`, `ask-prose-claims`, `check-staged-code`, `require-case-list`, `require-run-log-complete`. `read-guard`, `write-under-roots` and `usage-lines` are Claude-only and move to `shared_config/claude_new/hooks/` unchanged, using `hooklib` with `--agent claude` only.

**Files:**
- Create: `shared_config/.agents/hooks/<name>.py` for the six shared hooks
- Create: `shared_config/claude_new/hooks/{read-guard,write-under-roots,usage-lines}.py`
- Modify: every `tests/*_test.sh` that sets `HOOK=` (listed by `rg -l '^HOOK=' tests`)
- Modify: `.github/workflows/tests.yml`

**Interfaces:**
- Consumes: `hooklib.run.main`, `Request`, `Decision`, `CAPABILITIES` (Task 1).
- Produces: per hook, `def decide(req: Request) -> Decision` plus `if __name__ == "__main__": sys.exit(main(decide, sys.argv[1:]))`. `check-staged-code` still loads `ask-prose-claims.py` by path, now the sibling in `.agents/hooks`.
- Capability rule: a check that needs `transcript` or `usage_lines` is skipped when `not req.has(...)`. When it's skipped and the hook denies for another reason, the reason gets one extra sentence: `Not checked on <agent>: <check name>.` For Claude, nothing changes.

- [ ] **Step 1: Make the suites target either tree.** In each suite, change `HOOK="$SCRIPT_DIR/shared_config/.claude/hooks/<h>.py"` to `HOOK="${HOOK_ROOT:-$SCRIPT_DIR/shared_config/.claude/hooks}/<h>.py"`, and the same for any `skills/` path, using `SKILLS_ROOT` (`tests/work_on_validation_test.sh`, `tests/usage_lines_test.sh`, `tests/deny_review_in_workflow_test.sh`, `tests/open_ticket_contract_test.sh`). Run every suite unchanged. Expected: PASS.
- [ ] **Step 2:** Run every hook suite with `HOOK_ROOT=$PWD/shared_config/.agents/hooks`, using `$PWD/shared_config/claude_new/hooks` for the three Claude-only suites. Expected: FAIL (files missing).
- [ ] **Step 3:** Port the hooks one at a time. Keep the baseline logic byte-for-byte. Replace only the stdin parsing and the `json.dump` blocks with `decide()` plus `main()`. Apply the `fix` rows from `AUDIT.md` for that hook, and nothing else.
- [ ] **Step 4:** Run every suite against both roots after each hook. Expected: PASS on both, with identical stdout. Add a CI matrix (`hook_root: [old, new]`) to each hook job.
- [ ] **Step 5:** Commit each hook separately: `feat(agents,hooks): port <name> onto hooklib`.

### Task 3: Codex and Gemini cases for the shared hooks

**Files:**
- Create: `tests/hooks_codex_test.sh`
- Create: `tests/hooks_gemini_test.sh`
- Create: `shared_config/.codex/hooks/session.py` (from the Codex port, with `hooklib`)

**Interfaces:**
- Consumes: the six `.agents/hooks/*.py` entry points with `--agent codex|gemini`.

- [ ] **Step 1: Write the failing tests.** For each of the six hooks, take the first deny case and the first allow case from its Claude suite. Rewrite the payload in the agent's shape and assert:
  - the deny case emits that agent's deny shape, with the same reason text plus any `Not checked on <agent>:` sentence
  - the allow case emits nothing
  - `require-run-log-complete` and `require-case-list` on codex: a log that fails only the transcript-provenance check is allowed
- [ ] **Step 2:** Run. Expected: FAIL only where a port behavior is missing.
- [ ] **Step 3:** Fix in the adapter, or in the capability branch of the hook core. Never in a Claude code path.
- [ ] **Step 4:** Run the codex, gemini and every Claude suite (both roots). Expected: PASS.
- [ ] **Step 5:** Add the CI jobs and `AGENTS.md` rows (Tests & CI, and the hooks section). Commit: `test(agents,hooks): Codex and Gemini payload suites`.
