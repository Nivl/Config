#!/usr/bin/env bash
# Checks the saved Claude workflows against the frozen baseline, byte for byte.
#
# review-roles.js must equal shared_config/.claude/workflows/review-roles.js.
# work-on-validate.js must equal the body of the one javascript fence in the baseline
# work-on/VALIDATION.md, meaning the lines between its two fence lines, each ending in a newline.
#
# Roots (env overrides):
#   WORKFLOWS_ROOT  the new workflows (default shared_config/claude_new/workflows)
#   BASELINE_ROOT   the frozen Claude tree (default shared_config/.claude)
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck source=tests/test_helpers.sh
source "$SCRIPT_DIR/tests/test_helpers.sh"

WORKFLOWS_ROOT="${WORKFLOWS_ROOT:-$SCRIPT_DIR/shared_config/claude_new/workflows}"
BASELINE_ROOT="${BASELINE_ROOT:-$SCRIPT_DIR/shared_config/.claude}"
WORK=/tmp/claude/claude-workflows-parity
rm -rf "$WORK"
mkdir -p "$WORK"

fail=0

# same <label> <expected file> <actual file> reports a missing or differing file.
same() {
  if [[ ! -f "$3" ]]; then
    echo "FAIL $1: missing $3"
    fail=1
  elif ! cmp -s "$2" "$3"; then
    echo "FAIL $1: $3 differs from $2"
    fail=1
  fi
}

same review-roles "$BASELINE_ROOT/workflows/review-roles.js" "$WORKFLOWS_ROOT/review-roles.js"

VALIDATION_MD="$BASELINE_ROOT/skills/work-on/VALIDATION.md"
assert_eq "one javascript fence in the baseline" 1 "$(grep -c '^```javascript$' "$VALIDATION_MD")"
sed -n '/^```javascript$/,/^```$/p' "$VALIDATION_MD" | sed '1d;$d' >"$WORK/work-on-validate.js"
if [[ ! -s "$WORK/work-on-validate.js" ]]; then
  echo "FAIL work-on-validate: the baseline fence body is empty"
  fail=1
fi
same work-on-validate "$WORK/work-on-validate.js" "$WORKFLOWS_ROOT/work-on-validate.js"

if ((fail)); then
  exit 1
fi
echo "claude_workflows_parity_test: PASS"
