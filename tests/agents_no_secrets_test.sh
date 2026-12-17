#!/usr/bin/env bash
# Fails when the new agent config trees hold anything that looks like a credential.
# Real mode scans `git ls-files`. AGENTS_ROOT, when set, scans every file under a directory instead.
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck source=tests/test_helpers.sh
source "$SCRIPT_DIR/tests/test_helpers.sh"

SECRET_RE='(api[_-]?key|secret|token|password|bearer)["'\'']?[[:space:]]*[:=][[:space:]]*["'\'']?[A-Za-z0-9_-]{16,}'
BEARER_RE='bearer[[:space:]]+[A-Za-z0-9._~+/-]{16,}'
KEY_RE='-----BEGIN [A-Z ]*PRIVATE KEY-----'
MCP_RE='^[[:space:]]*\[+mcp_servers'

# scan_files <base> reads relative paths on stdin and prints one FAIL line per hit.
scan_files() {
  local base="$1" f
  while IFS= read -r f; do
    [[ -n "$f" ]] || continue
    case "$(basename "$f")" in
    mcp_config.json | auth.json | mcp_oauth_tokens.json)
      echo "FAIL: $f is a credential or MCP file name"
      ;;
    esac
    [[ -f "$base/$f" ]] || continue
    grep -nEi -e "$SECRET_RE" -- "$base/$f" | sed "s|^|FAIL: $f: secret-like assignment, line |" || true
    grep -nEi -e "$BEARER_RE" -- "$base/$f" | sed "s|^|FAIL: $f: bearer token, line |" || true
    grep -nE -e "$KEY_RE" -- "$base/$f" | sed "s|^|FAIL: $f: private key block, line |" || true
    grep -nE -e "$MCP_RE" -- "$base/$f" | sed "s|^|FAIL: $f: TOML mcp_servers table, line |" || true
  done
}

expect_fail() {
  local label="$1" root="$2" needle="$3" out
  out="$(cd "$root" && find . -type f | sed 's|^\./||' | scan_files "$root")"
  [[ -n "$out" ]] || {
    echo "[$label] expected a FAIL, got none" >&2
    exit 1
  }
  assert_contains "$label" "$needle" "$out"
}
expect_pass() {
  local label="$1" root="$2" out
  out="$(cd "$root" && find . -type f | sed 's|^\./||' | scan_files "$root")"
  assert_eq "$label" "" "$out"
}

if [[ -z "${SECRETS_NO_FIXTURES:-}" ]]; then
  mkdir -p /tmp/claude
  FIX="$(mktemp -d /tmp/claude/agents_no_secrets.XXXXXX)"
  trap 'rm -rf "$FIX"' EXIT

  mkdir "$FIX/key" && printf 'api_key = "%s"\n' "abcdefghij0123456789" >"$FIX/key/a.toml"
  expect_fail "api key assignment" "$FIX/key" "secret-like assignment"

  mkdir "$FIX/bearer" && printf 'Authorization: Bearer: %s\n' "abcdefghij0123456789" >"$FIX/bearer/a.md"
  expect_fail "bearer token" "$FIX/bearer" "secret-like assignment"

  mkdir "$FIX/jsonkey" && printf '{"api_key": "%s"}\n' "abcdefghij0123456789" >"$FIX/jsonkey/a.json"
  expect_fail "json quoted key" "$FIX/jsonkey" "secret-like assignment"

  mkdir "$FIX/bearernocolon" && printf 'curl -H "Authorization: Bearer %s"\n' "abcdefghij0123456789" >"$FIX/bearernocolon/a.md"
  expect_fail "bearer without colon" "$FIX/bearernocolon" "bearer token"

  mkdir "$FIX/pem" && printf '%s\n' "-----BEGIN RSA PRIVATE KEY-----" >"$FIX/pem/k.txt"
  expect_fail "private key" "$FIX/pem" "private key block"

  mkdir "$FIX/toml" && printf '[mcp_servers.foo]\ncommand = "x"\n' >"$FIX/toml/config.toml"
  expect_fail "mcp_servers table" "$FIX/toml" "mcp_servers"

  for n in mcp_config.json auth.json mcp_oauth_tokens.json; do
    mkdir "$FIX/name-$n" && echo '{}' >"$FIX/name-$n/$n"
    expect_fail "file name $n" "$FIX/name-$n" "credential or MCP file name"
  done

  mkdir "$FIX/op" && printf 'api_key = op://vault/item/field\nTOKEN=op://vault/item/field\n' >"$FIX/op/a.env"
  expect_pass "op reference passes" "$FIX/op"

  mkdir "$FIX/opjson" && printf '{"api_key": "op://vault/item/field"}\nAuthorization: Bearer ***\n' >"$FIX/opjson/a.json"
  expect_pass "op reference in json and masked bearer pass" "$FIX/opjson"
fi

cd "$SCRIPT_DIR"
if [[ -n "${AGENTS_ROOT:-}" ]]; then
  out="$(cd "$AGENTS_ROOT" && find . -type f | sed 's|^\./||' | scan_files "$AGENTS_ROOT")"
else
  out="$(git ls-files shared_config/.agents shared_config/.codex shared_config/.gemini shared_config/.claude docs/superpowers/plans/2026-12-16-generic-agent-config | scan_files "$SCRIPT_DIR")"
fi
if [[ -n "$out" ]]; then
  echo "$out" >&2
  exit 1
fi
echo "agents_no_secrets_test: PASS"
