#!/usr/bin/env bash
# Fails when shared_config/.claude differs from the commit in future/BASELINE.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

BASE="$(cat future/BASELINE)"

if ! git diff --quiet "$BASE" -- shared_config/.claude ':!shared_config/.claude/.sync-state'; then
  echo "shared_config/.claude changed since baseline" >&2
  git diff --stat "$BASE" -- shared_config/.claude ':!shared_config/.claude/.sync-state' >&2
  exit 1
fi
echo "claude_frozen_test: PASS"
