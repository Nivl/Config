#!/usr/bin/env bash
# Size and shape limits for the shared agent config trees.
# AGENTS_ROOT points at the tree to check (default: shared_config).
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck source=tests/test_helpers.sh
source "$SCRIPT_DIR/tests/test_helpers.sh"

SKILL_MAX=24000
PAGE_MAX=46080
PAGE_LINES=800
DESC_MAX=1024
RULES_MAX=24000

# check_tree <root> prints one "FAIL: ..." line per violation.
check_tree() {
  local root="$1" skill dir f size lines name dname desc rules
  for skill in "$root"/.agents/skills/*/; do
    [[ -d "$skill" ]] || continue
    dir="${skill%/}"
    dname="$(basename "$dir")"
    if [[ -f "$dir/SKILL.md" ]]; then
      size="$(wc -c <"$dir/SKILL.md" | tr -d ' ')"
      if ((size > SKILL_MAX)); then
        echo "FAIL: $dir/SKILL.md is $size bytes (max $SKILL_MAX)"
      fi
      name="$(awk '/^---[[:space:]]*$/{n++; next} n==1 && /^name:/{sub(/^name:[[:space:]]*/,""); gsub(/^["'\'']|["'\'']$/,""); print; exit}' "$dir/SKILL.md")"
      if ! [[ "$name" =~ ^[a-z0-9-]{1,64}$ ]]; then
        echo "FAIL: $dir/SKILL.md name '$name' does not match ^[a-z0-9-]{1,64}\$"
      elif [[ "$name" != "$dname" ]]; then
        echo "FAIL: $dir/SKILL.md name '$name' does not equal directory '$dname'"
      fi
      desc="$(awk '
        /^---[[:space:]]*$/ {n++; if (n==2) exit; next}
        n==1 && /^description:/ {
          sub(/^description:[[:space:]]*/, "")
          if ($0 ~ /^[>|][-+]?[[:space:]]*$/) {block=1; next}
          gsub(/^["'\'']|["'\'']$/, ""); printf "%s", $0; block=0; infield=1; next
        }
        n==1 && block && /^[[:space:]]+/ {sub(/^[[:space:]]+/, ""); printf "%s%s", (started?" ":""), $0; started=1; next}
        n==1 && block {block=0}
      ' "$dir/SKILL.md")"
      if ((${#desc} > DESC_MAX)); then
        echo "FAIL: $dir/SKILL.md description is ${#desc} chars (max $DESC_MAX)"
      fi
    fi
    while IFS= read -r f; do
      [[ "$(basename "$f")" == "SKILL.md" && "$(dirname "$f")" == "$dir" ]] && continue
      size="$(wc -c <"$f" | tr -d ' ')"
      lines="$(wc -l <"$f" | tr -d ' ')"
      if ((size > PAGE_MAX)); then
        echo "FAIL: $f is $size bytes (max $PAGE_MAX)"
      fi
      if ((lines > PAGE_LINES)); then
        echo "FAIL: $f is $lines lines (max $PAGE_LINES)"
      fi
    done < <(find "$dir" -type f -name '*.md' | sort)
  done
  for rules in "$root/claude_new/AGENTS.md" "$root/.codex/AGENTS.md" "$root/.gemini/plugins/melvin/rules/AGENTS.md"; do
    [[ -f "$rules" ]] || continue
    size="$(wc -c <"$rules" | tr -d ' ')"
    if ((size > RULES_MAX)); then
      echo "FAIL: $rules is $size bytes (max $RULES_MAX)"
    fi
  done
}

# expect_fail / expect_pass run check_tree on a fixture root.
expect_fail() {
  local label="$1" root="$2" needle="$3" out
  out="$(check_tree "$root")"
  [[ -n "$out" ]] || {
    echo "[$label] expected a FAIL, got none" >&2
    exit 1
  }
  assert_contains "$label" "$needle" "$out"
}
expect_pass() {
  local label="$1" root="$2" out
  out="$(check_tree "$root")"
  assert_eq "$label" "" "$out"
}

# mkskill <root> <name> [dir]: writes a valid SKILL.md.
mkskill() {
  local root="$1" name="$2" dir="${3:-$2}"
  mkdir -p "$root/.agents/skills/$dir"
  printf -- '---\nname: %s\ndescription: A skill.\n---\nbody\n' "$name" >"$root/.agents/skills/$dir/SKILL.md"
}

# pad <file> <total bytes>: appends filler so the file is exactly that size.
pad() {
  local file="$1" total="$2" cur
  cur="$(wc -c <"$file" | tr -d ' ')"
  head -c "$((total - cur))" /dev/zero | tr '\0' 'x' >>"$file"
}

# Fixtures
if [[ -z "${AGENTS_LIMITS_NO_FIXTURES:-}" ]]; then
  mkdir -p /tmp/claude
  FIX="$(mktemp -d /tmp/claude/agents_limits.XXXXXX)"
  trap 'rm -rf "$FIX"' EXIT

  r="$FIX/big"
  mkskill "$r" ok
  pad "$r/.agents/skills/ok/SKILL.md" 24001
  expect_fail "skill 24001 bytes fails" "$r" "SKILL.md is 24001 bytes"

  r="$FIX/edge"
  mkskill "$r" ok
  pad "$r/.agents/skills/ok/SKILL.md" 24000
  expect_pass "skill 24000 bytes passes" "$r"

  r="$FIX/lines"
  mkskill "$r" ok
  seq 1 801 >"$r/.agents/skills/ok/page.md"
  expect_fail "801-line page fails" "$r" "page.md is 801 lines"

  r="$FIX/lines-ok"
  mkskill "$r" ok
  seq 1 800 >"$r/.agents/skills/ok/page.md"
  expect_pass "800-line page passes" "$r"

  r="$FIX/pagebytes"
  mkskill "$r" ok
  : >"$r/.agents/skills/ok/page.md"
  pad "$r/.agents/skills/ok/page.md" 46081
  expect_fail "46081-byte page fails" "$r" "page.md is 46081 bytes"

  r="$FIX/badname"
  mkskill "$r" Bad_Name bad-dir
  expect_fail "Bad_Name fails" "$r" "name 'Bad_Name'"

  r="$FIX/mismatch"
  mkskill "$r" other-name some-dir
  expect_fail "name != dir fails" "$r" "does not equal directory"

  r="$FIX/desc"
  mkskill "$r" ok
  printf -- '---\nname: ok\ndescription: %s\n---\n' "$(head -c 1025 /dev/zero | tr '\0' 'd')" >"$r/.agents/skills/ok/SKILL.md"
  expect_fail "1025-char description fails" "$r" "description is 1025 chars"

  r="$FIX/rules"
  mkdir -p "$r/.codex"
  : >"$r/.codex/AGENTS.md"
  pad "$r/.codex/AGENTS.md" 24001
  expect_fail "rules 24001 bytes fails" "$r" ".codex/AGENTS.md is 24001 bytes"
fi

# Real tree: vacuous when shared_config/.agents and the rules files don't exist.
ROOT="${AGENTS_ROOT:-$SCRIPT_DIR/shared_config}"
out="$(check_tree "$ROOT")"
if [[ -n "$out" ]]; then
  echo "$out" >&2
  exit 1
fi
echo "agents_limits_test: PASS"
