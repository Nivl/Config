#!/usr/bin/env bash
# Skill coverage test. A ported skill must not lose content from its baseline.
#
# Usage:
#   tests/skills_coverage_test.sh <skill>   compare one skill
#   tests/skills_coverage_test.sh --self-test
#
# Roots (env overrides, used by the self-test fixtures):
#   BASELINE_ROOT  holds the frozen skills (default shared_config/.claude/skills)
#   NEW_ROOT       holds the ported skills (default shared_config/.agents/skills)
#   REPORT_DIR     where the sentence report goes (default future/audit)
#   REGISTRY       hook registry (default shared_config/.agents/hooks/registry.json)
#   TOOLS_DIR      vocabulary pages (default shared_config/.agents/agent-tools)
#
# Only .md files are read. Text inside YAML frontmatter is skipped.
#
# Rule 1, headings. The text of each baseline heading (any level, trailing
# hashes and extra spaces ignored) must appear as a heading in some .md file of
# the new skill directory. A "#" line inside a fenced block is not a heading.
#
# Rule 2, code blocks. A fenced block is the opening fence line, the content
# and the closing fence line. Each baseline block must appear verbatim as a
# block in some .md file of the new skill directory. Repeated copies are not
# counted, so a block that appears twice in the baseline needs one copy.
# A block that moved out of the skill text into a Claude-only workflow script
# is declared in references/claude.md under the heading
# "## Moved to the Claude workflow". The section runs to the next heading.
# Each moved block is one bullet line:
#
#   - moved: <fence info> :: <first content line of the block>
#
# The fence info is the text after the opening backticks, such as "js" or
# "bash". It is empty for a bare fence, which is written as "- moved: :: <line>".
# The info must not contain "::". The first content line is the line right after
# the opening fence. Both sides are compared after trimming spaces. A baseline
# block that is not verbatim in the new directory is covered when one entry has
# its info and first line. A bullet that matches no baseline block fails the
# test, and so does a "- moved:" bullet with no "::".
#
# Rule 3, sentences. This rule writes a report and never fails.
# The report is REPORT_DIR/skills-coverage-<skill>.txt. It lists the baseline
# sentences that have no exact match in the new directory. A reviewer reads it.
# A sentence is prose split after ". ", "? " and "! " (or at the end of a
# paragraph). Prose excludes code blocks, tables, headings and frontmatter.
# Markdown is stripped first: backticks, "*" marks, link targets, list
# markers and ">" quotes. Lines of one paragraph or list item are joined.
# A reworded sentence shows up in the report. The split is simple on purpose,
# so "e.g. " also splits.
#
# Vocabulary pages. --self-test also checks shared_config/.agents/agent-tools:
# each page has the five verb rows, and its "## Registered hooks" list equals
# the registry entries that carry that agent's key.
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck source=tests/test_helpers.sh
source "$SCRIPT_DIR/tests/test_helpers.sh"

SELF="$SCRIPT_DIR/tests/skills_coverage_test.sh"
BASELINE_ROOT="${BASELINE_ROOT:-$SCRIPT_DIR/shared_config/.claude/skills}"
NEW_ROOT="${NEW_ROOT:-$SCRIPT_DIR/shared_config/.agents/skills}"
REPORT_DIR="${REPORT_DIR:-$SCRIPT_DIR/future/audit}"
REGISTRY="${REGISTRY:-$SCRIPT_DIR/shared_config/.agents/hooks/registry.json}"
TOOLS_DIR="${TOOLS_DIR:-$SCRIPT_DIR/shared_config/.agents/agent-tools}"
export LC_ALL=C
US=$'\037'

# AWK_LIB holds the fence helpers shared by every awk program below.
AWK_LIB='
function trim(s) { gsub(/^[ \t]+|[ \t]+$/, "", s); return s }
function fence_start(line,   s, ch, n, rest) {
  s = line; sub(/^ +/, "", s); ch = substr(s, 1, 1)
  if (ch != "`" && ch != "~") return 0
  n = 0; while (substr(s, n + 1, 1) == ch) n++
  if (n < 3) return 0
  rest = substr(s, n + 1)
  if (ch == "`" && index(rest, "`") > 0) return 0
  F_CH = ch; F_N = n; F_INFO = trim(rest)
  return 1
}
function fence_end(line,   s, n) {
  s = line; sub(/^ +/, "", s)
  if (substr(s, 1, 1) != F_CH) return 0
  n = 0; while (substr(s, n + 1, 1) == F_CH) n++
  if (n < F_N) return 0
  return trim(substr(s, n + 1)) == ""
}
'

# AWK_BODY walks markdown. mode is headings, blocks or sentences.
AWK_BODY='
function flush_block() {
  if (cur != "") print info US first US cur
  cur = ""
}
function flush_para(   s, sent) {
  s = trim(para); para = ""
  while (match(s, /[.?!] +/)) {
    sent = trim(substr(s, 1, RSTART))
    s = substr(s, RSTART + RLENGTH)
    if (sent != "") print sent
  }
  s = trim(s)
  if (s != "") print s
}
function strip_inline(s) {
  gsub(/`/, "", s); gsub(/\*/, "", s)
  while (match(s, /\[[^]]*\]\([^)]*\)/)) {
    t = substr(s, RSTART, RLENGTH); sub(/\]\(.*$/, "", t); sub(/^\[/, "", t)
    s = substr(s, 1, RSTART - 1) t substr(s, RSTART + RLENGTH)
  }
  gsub(/[ \t]+/, " ", s)
  return s
}
FNR == 1 {
  if (infence && mode == "blocks") flush_block()
  if (mode == "sentences") flush_para()
  infence = 0; infm = ($0 == "---")
  if (infm) next
}
infm { if ($0 == "---") infm = 0; next }
infence {
  if (mode == "blocks") cur = cur SEP $0
  if (fence_end($0)) { infence = 0; if (mode == "blocks") flush_block() }
  else if (mode == "blocks" && !havefirst) { first = trim($0); havefirst = 1 }
  next
}
fence_start($0) {
  infence = 1
  if (mode == "sentences") flush_para()
  if (mode == "blocks") { cur = $0; info = F_INFO; first = ""; havefirst = 0 }
  next
}
mode == "headings" {
  if (match($0, /^ *#+ +/)) {
    hashes = $0; sub(/^ +/, "", hashes); sub(/[^#].*$/, "", hashes)
    if (length(hashes) <= 6) {
      t = substr($0, RLENGTH + 1)
      sub(/[ \t]+#+[ \t]*$/, "", t); gsub(/[ \t]+/, " ", t); t = trim(t)
      if (t != "") print t
    }
  }
  next
}
mode == "sentences" {
  if ($0 ~ /^ *#/ || $0 ~ /^ *\|/) { flush_para(); next }
  if (trim($0) == "") { flush_para(); next }
  line = $0
  if (line ~ /^ *([-*+]|[0-9]+[.)]) +/) { flush_para(); sub(/^ *([-*+]|[0-9]+[.)]) +/, "", line) }
  sub(/^ *> ?/, "", line)
  para = para " " strip_inline(line)
}
END {
  if (infence && mode == "blocks") flush_block()
  if (mode == "sentences") flush_para()
}
'

# md_files <dir> lists the .md files under a directory, sorted.
md_files() {
  find "$1" -type f -name '*.md' | sort
}

# extract <mode> <dir> runs the awk walker over every .md file of a directory.
extract() {
  local mode="$1" dir="$2" files
  files="$(md_files "$dir")"
  [[ -n "$files" ]] || return 0
  # shellcheck disable=SC2086
  awk -v mode="$mode" -v US="$US" -v SEP=$'\001' "$AWK_LIB$AWK_BODY" $files
}

# parse_moved <file> prints "info US first" per declared moved block, or
# "ERR US <line>" for a malformed bullet.
parse_moved() {
  [[ -f "$1" ]] || return 0
  awk -v US="$US" "$AWK_LIB"'
    /^## +Moved to the Claude workflow[ \t]*$/ { insec = 1; next }
    insec && /^#+ / { insec = 0 }
    insec && /^- moved:/ {
      rest = substr($0, 9); i = index(rest, "::")
      if (i == 0) print "ERR" US $0
      else print trim(substr(rest, 1, i - 1)) US trim(substr(rest, i + 2))
    }' "$1"
}

# check_skill <skill> prints the verdict and returns 0 (pass), 1 (fail) or 2 (usage).
check_skill() {
  local skill="$1" base="$BASELINE_ROOT/$1" new="$NEW_ROOT/$1" work fail=0
  local info first full key out
  if [[ ! -d "$base" ]]; then
    echo "ERROR: baseline skill directory not found: $base" >&2
    return 2
  fi
  if [[ ! -d "$new" ]]; then
    echo "ERROR: new skill directory not found: $new" >&2
    return 2
  fi
  mkdir -p /tmp/claude
  work="$(mktemp -d /tmp/claude/skills-coverage-work.XXXXXX)"

  extract headings "$base" >"$work/base-headings"
  extract headings "$new" | sort -u >"$work/new-headings"
  out="$(grep -Fxvf "$work/new-headings" "$work/base-headings" | sort -u || true)"
  if [[ -n "$out" ]]; then
    fail=1
    echo "FAIL $skill: headings missing from the new skill:"
    sed 's/^/  - /' <<<"$out"
  fi

  extract blocks "$base" >"$work/base-blocks"
  extract blocks "$new" | awk -F"$US" '{ print $3 }' | sort -u >"$work/new-blocks"
  parse_moved "$new/references/claude.md" >"$work/moved"
  : >"$work/used"
  if grep -q "^ERR$US" "$work/moved"; then
    fail=1
    echo "FAIL $skill: malformed '- moved:' bullets in references/claude.md (need '- moved: <info> :: <first line>'):"
    grep "^ERR$US" "$work/moved" | sed "s/^ERR$US/  - /"
  fi
  : >"$work/missing"
  while IFS="$US" read -r info first full || [[ -n "$info$first$full" ]]; do
    [[ -n "$full" ]] || continue
    if grep -Fxq -- "$full" "$work/new-blocks"; then
      continue
    fi
    key="$info$US$first"
    if grep -Fxq -- "$key" "$work/moved"; then
      printf '%s\n' "$key" >>"$work/used"
      continue
    fi
    printf '  - ```%s  (first line: %s)\n' "$info" "$first" >>"$work/missing"
  done <"$work/base-blocks"
  if [[ -s "$work/missing" ]]; then
    fail=1
    echo "FAIL $skill: code blocks missing from the new skill. Keep each verbatim, or list it under '## Moved to the Claude workflow' in references/claude.md:"
    cat "$work/missing"
  fi
  out="$(grep -v "^ERR$US" "$work/moved" | grep -Fxvf "$work/used" || true)"
  if [[ -n "$out" ]]; then
    fail=1
    echo "FAIL $skill: '- moved:' entries that match no baseline block:"
    sed "s/$US/ :: /; s/^/  - /" <<<"$out"
  fi

  mkdir -p "$REPORT_DIR"
  extract sentences "$base" >"$work/base-sent"
  extract sentences "$new" | sort -u >"$work/new-sent"
  grep -Fxvf "$work/new-sent" "$work/base-sent" >"$work/unmatched" || true
  {
    printf '# %s: baseline sentences with no exact match in the new skill\n' "$skill"
    printf '# %s of %s sentences\n' "$(wc -l <"$work/unmatched" | tr -d ' ')" "$(wc -l <"$work/base-sent" | tr -d ' ')"
    cat "$work/unmatched"
  } >"$REPORT_DIR/skills-coverage-$skill.txt"
  echo "report: $REPORT_DIR/skills-coverage-$skill.txt"

  rm -rf "$work"
  if ((fail)); then
    return 1
  fi
  echo "PASS $skill"
}

# check_vocab verifies the vocabulary pages against the hook registry.
check_vocab() {
  local agent page expected actual row fail=0
  for agent in claude codex gemini; do
    page="$TOOLS_DIR/$agent.md"
    if [[ ! -f "$page" ]]; then
      echo "FAIL vocab: missing $page"
      fail=1
      continue
    fi
    for row in 'delegate to the' 'run the' 'ask the user' 'track tasks' 'open a worktree'; do
      if ! grep -Eq "^\| $row" "$page"; then
        echo "FAIL vocab: $agent.md has no verb row starting '$row'"
        fail=1
      fi
    done
    if ! grep -Eq '^## Shell working directory' "$page"; then
      echo "FAIL vocab: $agent.md has no '## Shell working directory' section"
      fail=1
    fi
    expected="$(jq -r --arg a "$agent" '.[] | select(has($a)) | .hook' "$REGISTRY" | sort)"
    actual="$(awk '/^## /{ s = ($0 == "## Registered hooks") } s && /^- `/ { sub(/^- `/, ""); sub(/`.*$/, ""); print }' "$page" | sort)"
    if [[ "$expected" != "$actual" ]]; then
      echo "FAIL vocab: $agent.md hook list differs from the registry"
      echo "  registry: $(tr '\n' ' ' <<<"$expected")"
      echo "  page:     $(tr '\n' ' ' <<<"$actual")"
      fail=1
    fi
  done
  if ((fail)); then
    return 1
  fi
  echo "PASS vocab"
}

# run_case runs the script against the fixtures, saving output in $OUT and the exit code in $RC.
run_case() {
  RC=0
  OUT="$(BASELINE_ROOT="$FIX/base" NEW_ROOT="$FIX/new" REPORT_DIR="$FIX/report" bash "$SELF" "$@" 2>&1)" || RC=$?
}

# write_baseline writes the baseline skill used by the cases.
write_baseline() {
  mkdir -p "$FIX/base/demo"
  cat >"$FIX/base/demo/SKILL.md" <<'EOF'
---
name: demo
# frontmatter comment, not a heading
---
# Demo skill

Use this to demo things. It runs a script. Do you like it? Yes!

## Setup

Run the setup first.
It takes a minute.

```bash
# not a heading
echo setup
```

## Reference

| a | b |
|---|---|
| table cell. Not a sentence. | x |

- First item here. With a second sentence.
- Second item.

```js
const meta = { name: 'demo' }
```
EOF
}

# reset_new copies the baseline into the new tree.
reset_new() {
  rm -rf "$FIX/new" "$FIX/report"
  mkdir -p "$FIX/new"
  cp -R "$FIX/base/demo" "$FIX/new/demo"
}

# self_test drives the script over fixtures under /tmp/claude/skills-coverage.
self_test() {
  FIX=/tmp/claude/skills-coverage
  rm -rf "$FIX"
  mkdir -p "$FIX"
  write_baseline

  # An identical copy passes and the report is empty.
  reset_new
  run_case demo
  assert_eq "identical rc" 0 "$RC"
  assert_contains "identical verdict" "PASS demo" "$OUT"
  assert_contains "identical report empty" "# 0 of" "$(cat "$FIX/report/skills-coverage-demo.txt")"

  # A "#" line inside a fence and in frontmatter is not a heading.
  run_case demo
  assert_eq "fence hash rc" 0 "$RC"

  # A dropped heading fails and is named.
  reset_new
  grep -v '^## Reference$' "$FIX/base/demo/SKILL.md" >"$FIX/new/demo/SKILL.md"
  run_case demo
  assert_eq "dropped heading rc" 1 "$RC"
  assert_contains "dropped heading names it" "  - Reference" "$OUT"

  # A heading moved into another file still counts.
  reset_new
  awk '/^## Reference$/ { skip = 1 } !skip { print }' "$FIX/base/demo/SKILL.md" >"$FIX/new/demo/SKILL.md"
  mkdir -p "$FIX/new/demo/references"
  printf '## Reference\n\n```js\nconst meta = { name: '"'demo'"' }\n```\n' >"$FIX/new/demo/references/ref.md"
  run_case demo
  assert_eq "heading moved to other file rc" 0 "$RC"

  # A dropped code block fails and shows its info and first line.
  reset_new
  awk '/^```js$/ { skip = 1 } !skip { print }' "$FIX/base/demo/SKILL.md" >"$FIX/new/demo/SKILL.md"
  run_case demo
  assert_eq "dropped block rc" 1 "$RC"
  assert_contains "dropped block names it" "const meta" "$OUT"

  # An edited code block is a different block and fails.
  reset_new
  sd 'echo setup' 'echo setup2' "$FIX/new/demo/SKILL.md"
  run_case demo
  assert_eq "edited block rc" 1 "$RC"
  assert_contains "edited block names it" "first line: # not a heading" "$OUT"

  # A block listed as moved passes.
  reset_new
  awk '/^```js$/ { skip = 1 } !skip { print }' "$FIX/base/demo/SKILL.md" >"$FIX/new/demo/SKILL.md"
  mkdir -p "$FIX/new/demo/references"
  printf '# Claude\n\n## Moved to the Claude workflow\n\n- moved: js :: const meta = { name: '"'demo'"' }\n' >"$FIX/new/demo/references/claude.md"
  run_case demo
  assert_eq "moved block rc" 0 "$RC"

  # A moved entry with the wrong info does not cover the block.
  sd 'moved: js ::' 'moved: ts ::' "$FIX/new/demo/references/claude.md"
  run_case demo
  assert_eq "moved wrong info rc" 1 "$RC"
  assert_contains "moved wrong info stale entry" "match no baseline block" "$OUT"

  # A moved bullet with no "::" is malformed.
  printf '# Claude\n\n## Moved to the Claude workflow\n\n- moved: js const meta\n' >"$FIX/new/demo/references/claude.md"
  run_case demo
  assert_eq "malformed moved rc" 1 "$RC"
  assert_contains "malformed moved msg" "malformed" "$OUT"

  # A moved entry outside the section is ignored.
  printf '# Claude\n\n## Other\n\n- moved: js :: const meta = { name: '"'demo'"' }\n' >"$FIX/new/demo/references/claude.md"
  run_case demo
  assert_eq "moved outside section rc" 1 "$RC"

  # A reworded sentence passes and lands in the report. A kept sentence does not.
  reset_new
  sd 'It takes a minute\.' 'This takes about one minute.' "$FIX/new/demo/SKILL.md"
  run_case demo
  assert_eq "reworded rc" 0 "$RC"
  assert_contains "reworded in report" "It takes a minute." "$(cat "$FIX/report/skills-coverage-demo.txt")"
  if grep -qF 'It runs a script.' "$FIX/report/skills-coverage-demo.txt"; then
    echo "[kept sentence] must not be in the report" >&2
    exit 1
  fi

  # Tables and code are not sentences.
  if grep -qF 'table cell' "$FIX/report/skills-coverage-demo.txt" || grep -qF 'echo setup' "$FIX/report/skills-coverage-demo.txt"; then
    echo "[table or code] must not be in the report" >&2
    exit 1
  fi

  # Joined paragraph lines and list items are split the documented way.
  reset_new
  sd 'Run the setup first\.' 'Run the setup first, please.' "$FIX/new/demo/SKILL.md"
  run_case demo
  assert_contains "split report line" "Run the setup first." "$(cat "$FIX/report/skills-coverage-demo.txt")"
  assert_contains "split report unaffected" "# 1 of" "$(cat "$FIX/report/skills-coverage-demo.txt")"

  # A missing new directory is a usage error, not a pass.
  rm -rf "$FIX/new"
  run_case demo
  assert_eq "missing new rc" 2 "$RC"
  run_case nosuch
  assert_eq "missing baseline rc" 2 "$RC"

  # Vocabulary pages match the registry.
  RC=0
  OUT="$(bash "$SELF" --check-vocab 2>&1)" || RC=$?
  assert_eq "vocab rc" 0 "$RC"
  assert_contains "vocab verdict" "PASS vocab" "$OUT"

  # A page whose hook list drifts from the registry fails.
  mkdir -p "$FIX/tools"
  cp "$SCRIPT_DIR"/shared_config/.agents/agent-tools/*.md "$FIX/tools/"
  grep -v '`usage-lines`$' "$FIX/tools/claude.md" >"$FIX/tools/claude.new"
  mv "$FIX/tools/claude.new" "$FIX/tools/claude.md"
  RC=0
  OUT="$(TOOLS_DIR="$FIX/tools" bash "$SELF" --check-vocab 2>&1)" || RC=$?
  assert_eq "vocab drift rc" 1 "$RC"
  assert_contains "vocab drift names agent" "claude.md hook list differs" "$OUT"

  echo "PASS skills coverage self-test"
}

case "${1:-}" in
--self-test)
  self_test
  ;;
--check-vocab)
  check_vocab
  ;;
"" | -*)
  echo "usage: $0 <skill> | --self-test | --check-vocab" >&2
  exit 2
  ;;
*)
  rc=0
  check_skill "$1" || rc=$?
  exit "$rc"
  ;;
esac
