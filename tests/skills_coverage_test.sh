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
# Only .md files are read. Frontmatter is skipped in SKILL.md files only.
# Table rows and link targets are invisible to all three rules, so a reviewer
# must compare tables and links by hand.
#
# Rule 1, headings. The text of each baseline heading (any level, trailing
# hashes and extra spaces ignored, at most 3 leading spaces) must appear as a
# heading in some .md file of the new skill directory. A "#" line inside a
# fenced block is not a heading.
#
# Rule 2, code blocks. A fenced block is the opening fence line, the content
# and the closing fence line. Blocks are counted. Each baseline block must
# appear verbatim in the new skill's .md files at least as many times as it
# appears in the baseline. Copies inside the moved section (below) count too.
# A block that moved out of the skill text into a Claude-only workflow script
# is declared in references/claude-code.md under the heading
# "## Moved to the Claude workflow". The section runs to the next heading.
# Each moved block is quoted in full, verbatim and fenced, in that section.
# An optional one-line note may precede each one. A fenced block in the
# section that matches no baseline block fails the test. The quoted copy is
# what accounts for the moved block, so two blocks that share a first line are
# told apart by their whole text.
# A block also counts as present once for each file anywhere in the new skill
# directory whose whole content is the block's body, meaning the lines between
# its two fence lines. A trailing newline at the end of the file is optional.
# This is how a fenced script moves out of a page into a file of its own, such
# as work-on/validate.js.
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
# claude-code.md, codex.md and gemini-cli.md for the registry keys claude,
# codex and gemini. Each page names its own file in its first five lines, has
# the five verb rows, and its "## Registered hooks" list equals the registry
# entries that carry that agent's key. Per-skill pages use the same names under
# references/, so neither loads as a CLAUDE.md or GEMINI.md memory file.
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
# In blocks mode each record is "section flag", a separator and the block with
# newlines replaced by SEP. The flag is 1 inside the moved section.
AWK_BODY='
function flush_block() {
  if (cur != "") print insec US cur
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
function heading_text(line,   h, t) {
  h = line; sub(/^ +/, "", h); sub(/[^#].*$/, "", h)
  HLEVEL = length(h)
  t = substr(line, RLENGTH + 1)
  sub(/[ \t]+#+[ \t]*$/, "", t); gsub(/[ \t]+/, " ", t)
  return trim(t)
}
FNR == 1 {
  if (infence && mode == "blocks") flush_block()
  if (mode == "sentences") flush_para()
  infence = 0; insec = 0
  infm = ($0 == "---" && FILENAME ~ /\/SKILL\.md$/)
  if (infm) next
}
infm { if ($0 == "---") infm = 0; next }
infence {
  if (mode == "blocks") cur = cur SEP $0
  if (fence_end($0)) { infence = 0; if (mode == "blocks") flush_block() }
  next
}
fence_start($0) {
  infence = 1
  if (mode == "sentences") flush_para()
  if (mode == "blocks") cur = $0
  next
}
mode == "headings" {
  if (match($0, /^ ? ? ?#+ +/)) {
    t = heading_text($0)
    if (HLEVEL <= 6 && t != "") print t
  }
  next
}
mode == "blocks" {
  if (match($0, /^ ? ? ?#+ +/)) {
    t = heading_text($0)
    insec = (HLEVEL == 2 && t == "Moved to the Claude workflow" && FILENAME ~ /references\/claude-code\.md$/) ? 1 : 0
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

# file_bodies <dir> prints one record per non-empty non-markdown file under a directory, its lines
# joined by SEP, the same encoding a block record uses. Markdown pages are left out so a prose page
# cannot pass for a moved code block. awk drops one final newline, which is what makes a trailing
# newline optional for the match.
file_bodies() {
  local files
  files="$(find "$1" -type f ! -name '*.md' | sort)"
  [[ -n "$files" ]] || return 0
  # shellcheck disable=SC2086
  awk -v SEP=$'\001' '
    FNR == 1 && NR > 1 && started { print body }
    FNR == 1 { body = $0; started = 1; next }
    { body = body SEP $0 }
    END { if (started) print body }
  ' $files
}

# check_skill <skill> prints the verdict and returns 0 (pass), 1 (fail) or 2 (usage).
check_skill() {
  local skill="$1" base="$BASELINE_ROOT/$1" new="$NEW_ROOT/$1" work fail=0
  local out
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

  extract blocks "$base" | awk -F"$US" '{ print $2 }' >"$work/base-blocks"
  extract blocks "$new" >"$work/new-records"
  awk -F"$US" '{ print $2 }' "$work/new-records" >"$work/new-blocks"
  awk -F"$US" '$1 == 1 { print $2 }' "$work/new-records" >"$work/new-moved"
  file_bodies "$new" >"$work/new-files"
  awk -v SEP=$'\001' '
    FILENAME == ARGV[1] { nb[$0]++; next }
    FILENAME == ARGV[2] { nn[$0]++; next }
    { nf[$0]++ }
    END {
      for (k in nb) {
        n = split(k, p, SEP)
        if (n >= 3) {
          body = p[2]
          for (i = 3; i < n; i++) body = body SEP p[i]
          # One file excuses one baseline block, so a file already spent cannot excuse another.
          need = nb[k] - nn[k]
          if (need > 0 && nf[body] > 0) {
            use = (need < nf[body]) ? need : nf[body]
            nn[k] += use
            nf[body] -= use
          }
        }
        if (nn[k] < nb[k]) {
          printf "  - %s / %s / %s  (baseline has %d, new has %d)\n", p[1], p[2], p[3], nb[k], nn[k]
        }
      }
    }' "$work/base-blocks" "$work/new-blocks" "$work/new-files" | sort >"$work/missing"
  if [[ -s "$work/missing" ]]; then
    fail=1
    echo "FAIL $skill: code blocks missing from the new skill. Keep each verbatim, or quote it in full under '## Moved to the Claude workflow' in references/claude-code.md:"
    cat "$work/missing"
  fi
  awk -v SEP=$'\001' '
    NR == FNR { nb[$0]++; next }
    !($0 in nb) { split($0, p, SEP); printf "  - %s / %s / %s\n", p[1], p[2], p[3] }
  ' "$work/base-blocks" "$work/new-moved" | sort >"$work/stale"
  if [[ -s "$work/stale" ]]; then
    fail=1
    echo "FAIL $skill: blocks under '## Moved to the Claude workflow' that match no baseline block:"
    cat "$work/stale"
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
  local pair agent name page expected actual row fail=0
  # Registry key, then page name. The page names avoid CLAUDE.md and GEMINI.md, which
  # a case-insensitive filesystem would load as memory files.
  for pair in claude:claude-code codex:codex gemini:gemini-cli; do
    agent="${pair%%:*}"
    name="${pair#*:}"
    page="$TOOLS_DIR/$name.md"
    if [[ ! -f "$page" ]]; then
      echo "FAIL vocab: missing $page"
      fail=1
      continue
    fi
    if ! head -n 5 "$page" | grep -Fq "\`$name.md\`"; then
      echo "FAIL vocab: $name.md does not name its own file in its first lines"
      fail=1
    fi
    for row in 'delegate to the' 'run the' 'ask the user' 'track tasks' 'open a worktree'; do
      if ! grep -Eq "^\| $row" "$page"; then
        echo "FAIL vocab: $name.md has no verb row starting '$row'"
        fail=1
      fi
    done
    if ! grep -Eq '^## Shell working directory' "$page"; then
      echo "FAIL vocab: $name.md has no '## Shell working directory' section"
      fail=1
    fi
    expected="$(jq -r --arg a "$agent" '.[] | select(has($a)) | .hook' "$REGISTRY" | sort)"
    actual="$(awk '/^## /{ s = ($0 == "## Registered hooks") } s && /^- `/ { sub(/^- `/, ""); sub(/`.*$/, ""); print }' "$page" | sort)"
    if [[ "$expected" != "$actual" ]]; then
      echo "FAIL vocab: $name.md hook list differs from the registry"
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

# replace_in <file> <sed pattern> <replacement> edits a fixture file in place.
replace_in() {
  sed -i.bak "s/$2/$3/" "$1"
  rm -f "$1.bak"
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

  # A fenced "#" line is not a heading. Dropping its block fails the block rule only.
  reset_new
  awk '/^```bash$/ { skip = 1; next } skip && /^```$/ { skip = 0; next } !skip { print }' "$FIX/base/demo/SKILL.md" >"$FIX/new/demo/SKILL.md"
  run_case demo
  assert_eq "fence hash rc" 1 "$RC"
  assert_contains "fence hash block failure" "code blocks missing" "$OUT"
  assert_contains "fence hash names block" "# not a heading" "$OUT"
  if [[ "$OUT" == *"headings missing"* ]]; then
    echo "[fence hash] a fenced # line was counted as a heading" >&2
    exit 1
  fi

  # An indented code line that starts with "#" (4 spaces) is not a heading.
  mkdir -p "$FIX/base/indent" "$FIX/new/indent"
  printf '# Indent\n\n    # not a heading either\n' >"$FIX/base/indent/SKILL.md"
  printf '# Indent\n' >"$FIX/new/indent/SKILL.md"
  run_case indent
  assert_eq "indented hash rc" 0 "$RC"

  # A "---" first line is frontmatter in SKILL.md only.
  mkdir -p "$FIX/base/fm" "$FIX/new/fm"
  printf -- '---\nname: fm\n---\n# Fm\n' >"$FIX/base/fm/SKILL.md"
  printf '# Fm\n' >"$FIX/new/fm/SKILL.md"
  printf -- '---\n\n# Hidden heading\n' >"$FIX/base/fm/OTHER.md"
  printf '# Fm\n' >"$FIX/new/fm/OTHER.md"
  run_case fm
  assert_eq "non-skill frontmatter rc" 1 "$RC"
  assert_contains "non-skill frontmatter heading counted" "Hidden heading" "$OUT"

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

  # A dropped code block fails and shows its fence and first lines.
  reset_new
  awk '/^```js$/ { skip = 1; next } skip && /^```$/ { skip = 0; next } !skip { print }' "$FIX/base/demo/SKILL.md" >"$FIX/new/demo/SKILL.md"
  run_case demo
  assert_eq "dropped block rc" 1 "$RC"
  assert_contains "dropped block names it" "const meta" "$OUT"

  # An edited code block is a different block and fails.
  reset_new
  replace_in "$FIX/new/demo/SKILL.md" 'echo setup' 'echo setup2'
  run_case demo
  assert_eq "edited block rc" 1 "$RC"
  assert_contains "edited block names it" "# not a heading" "$OUT"

  # A block quoted in full under the moved heading passes.
  reset_new
  awk '/^```js$/ { skip = 1; next } skip && /^```$/ { skip = 0; next } !skip { print }' "$FIX/base/demo/SKILL.md" >"$FIX/new/demo/SKILL.md"
  mkdir -p "$FIX/new/demo/references"
  printf '# Claude\n\n## Moved to the Claude workflow\n\nThe meta block.\n\n```js\nconst meta = { name: '"'demo'"' }\n```\n' >"$FIX/new/demo/references/claude-code.md"
  run_case demo
  assert_eq "moved block rc" 0 "$RC"

  # A moved quote that differs from the baseline block fails twice, as missing and as stale.
  replace_in "$FIX/new/demo/references/claude-code.md" 'name:' 'title:'
  run_case demo
  assert_eq "moved edited rc" 1 "$RC"
  assert_contains "moved edited missing" "code blocks missing" "$OUT"
  assert_contains "moved edited stale" "match no baseline block" "$OUT"

  # A quote outside the moved section does not count as moved, but it still counts as a kept block.
  reset_new
  awk '/^```js$/ { skip = 1; next } skip && /^```$/ { skip = 0; next } !skip { print }' "$FIX/base/demo/SKILL.md" >"$FIX/new/demo/SKILL.md"
  mkdir -p "$FIX/new/demo/references"
  printf '# Claude\n\n## Other\n\n```js\nconst meta = { name: '"'demo'"' }\n```\n' >"$FIX/new/demo/references/claude-code.md"
  run_case demo
  assert_eq "quote outside section is a kept block rc" 0 "$RC"

  # Two baseline blocks share a first line. One is moved, the other is dropped. The test must fail.
  mkdir -p "$FIX/base/dup" "$FIX/new/dup/references"
  printf '# Dup\n\n```js\nfoo({\n  a: 1\n})\n```\n\n```js\nfoo({\n  b: 2\n})\n```\n' >"$FIX/base/dup/SKILL.md"
  printf '# Dup\n' >"$FIX/new/dup/SKILL.md"
  printf '# Claude\n\n## Moved to the Claude workflow\n\n```js\nfoo({\n  a: 1\n})\n```\n' >"$FIX/new/dup/references/claude-code.md"
  run_case dup
  assert_eq "collision rc" 1 "$RC"
  assert_contains "collision names the dropped block" "b: 2" "$OUT"
  if [[ "$OUT" == *"a: 1"* ]]; then
    echo "[collision] the moved block was reported as missing" >&2
    exit 1
  fi
  # Quoting both blocks passes.
  printf '# Claude\n\n## Moved to the Claude workflow\n\n```js\nfoo({\n  a: 1\n})\n```\n\n```js\nfoo({\n  b: 2\n})\n```\n' >"$FIX/new/dup/references/claude-code.md"
  run_case dup
  assert_eq "collision both moved rc" 0 "$RC"

  # A block that appears twice in the baseline needs two copies.
  mkdir -p "$FIX/base/twice" "$FIX/new/twice/references"
  printf '# Twice\n\n```sh\nmake\n```\n\nText.\n\n```sh\nmake\n```\n' >"$FIX/base/twice/SKILL.md"
  printf '# Twice\n\n```sh\nmake\n```\n' >"$FIX/new/twice/SKILL.md"
  run_case twice
  assert_eq "one copy of two rc" 1 "$RC"
  assert_contains "one copy of two counts" "baseline has 2, new has 1" "$OUT"
  printf '# Twice\n\n```sh\nmake\n```\n\n```sh\nmake\n```\n' >"$FIX/new/twice/SKILL.md"
  run_case twice
  assert_eq "two copies rc" 0 "$RC"
  printf '# Twice\n\n```sh\nmake\n```\n' >"$FIX/new/twice/SKILL.md"
  printf '## Moved to the Claude workflow\n\n```sh\nmake\n```\n' >"$FIX/new/twice/references/claude-code.md"
  run_case twice
  assert_eq "one kept and one moved rc" 0 "$RC"

  # A block whose body moved into a file of its own passes, with or without a trailing newline.
  mkdir -p "$FIX/base/script" "$FIX/new/script"
  printf '# Script\n\n```javascript\nconst a = 1\n\nrun(a)\n```\n' >"$FIX/base/script/SKILL.md"
  printf '# Script\n\nRun [the script](run.js).\n' >"$FIX/new/script/SKILL.md"
  printf 'const a = 1\n\nrun(a)\n' >"$FIX/new/script/run.js"
  run_case script
  assert_eq "script file rc" 0 "$RC"
  printf 'const a = 1\n\nrun(a)' >"$FIX/new/script/run.js"
  run_case script
  assert_eq "script file without trailing newline rc" 0 "$RC"
  # A file that differs from the body by one line does not count.
  printf 'const a = 2\n\nrun(a)\n' >"$FIX/new/script/run.js"
  run_case script
  assert_eq "edited script file rc" 1 "$RC"
  assert_contains "edited script file names the block" "const a = 1" "$OUT"
  # The file carries the body only, so a copy that keeps the fence lines does not count.
  printf '```javascript\nconst a = 1\n\nrun(a)\n```\n' >"$FIX/new/script/run.js"
  run_case script
  assert_eq "script file with fences rc" 1 "$RC"

  # A markdown file that carries a block body does not excuse the block.
  mkdir -p "$FIX/base/mdbody" "$FIX/new/mdbody"
  printf '# Md\n\n```sh\nmake all\n```\n' >"$FIX/base/mdbody/SKILL.md"
  printf '# Md\n' >"$FIX/new/mdbody/SKILL.md"
  printf 'make all\n' >"$FIX/new/mdbody/NOTES.md"
  run_case mdbody
  assert_eq "markdown body file rc" 1 "$RC"
  assert_contains "markdown body file names the block" "make all" "$OUT"
  # The same body in a non-markdown file excuses it.
  rm "$FIX/new/mdbody/NOTES.md"
  printf 'make all\n' >"$FIX/new/mdbody/run.sh"
  run_case mdbody
  assert_eq "non-markdown body file rc" 0 "$RC"

  # One file excuses one baseline block. Two identical blocks need two files.
  mkdir -p "$FIX/base/onefile" "$FIX/new/onefile"
  printf '# One\n\n```sh\nmake all\n```\n\nText.\n\n```sh\nmake all\n```\n' >"$FIX/base/onefile/SKILL.md"
  printf '# One\n' >"$FIX/new/onefile/SKILL.md"
  printf 'make all\n' >"$FIX/new/onefile/a.sh"
  run_case onefile
  assert_eq "one file for two blocks rc" 1 "$RC"
  assert_contains "one file for two blocks counts" "baseline has 2, new has 1" "$OUT"
  printf 'make all\n' >"$FIX/new/onefile/b.sh"
  run_case onefile
  assert_eq "two files for two blocks rc" 0 "$RC"

  # A reworded sentence passes and lands in the report. A kept sentence does not.
  reset_new
  replace_in "$FIX/new/demo/SKILL.md" 'It takes a minute\.' 'This takes about one minute.'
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
  replace_in "$FIX/new/demo/SKILL.md" 'Run the setup first\.' 'Run the setup first, please.'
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
  grep -v '`usage-lines`$' "$FIX/tools/claude-code.md" >"$FIX/tools/claude.new"
  mv "$FIX/tools/claude.new" "$FIX/tools/claude-code.md"
  RC=0
  OUT="$(TOOLS_DIR="$FIX/tools" bash "$SELF" --check-vocab 2>&1)" || RC=$?
  assert_eq "vocab drift rc" 1 "$RC"
  assert_contains "vocab drift names agent" "claude-code.md hook list differs" "$OUT"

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
