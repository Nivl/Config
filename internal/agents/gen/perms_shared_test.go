package gen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/agents/permset"
)

// loadPerms reads the committed permissions.json.
func loadPerms(t *testing.T) *permset.File {
	t.Helper()
	pf, err := permset.Load(repoPath("shared_config/.agents/permissions.json"))
	require.NoError(t, err)
	return pf
}

// TestPermissionsFile_SharedRulesFailClosedOnGemini checks shared holds rules
// every agent should honor, and that Gemini grants none of the Bash ones.
func TestPermissionsFile_SharedRulesFailClosedOnGemini(t *testing.T) {
	pf := loadPerms(t)
	require.NotEmpty(t, pf.Shared.Allow)
	allow, gaps := GeminiPermissions(pf.Shared)
	assert.Empty(t, allow)
	assert.Len(t, gaps, len(pf.Shared.Allow))
}

// TestPermissionsFile_GeminiAllowsOnlyItsReadRules checks the Gemini allow
// list is exactly the two read rules the linked skills need.
func TestPermissionsFile_GeminiAllowsOnlyItsReadRules(t *testing.T) {
	pf := loadPerms(t)
	allow, _ := GeminiPermissions(pf.Effective(permset.Gemini))
	assert.Equal(t, []string{
		"read_file(/Users/melvin/.melvin/config/shared_config/.agents)",
		"read_file(/Users/melvin/.melvin/config/shared_config/.gemini)",
	}, allow)
}

// TestPermissionsFile_SharedRulesFailClosedOnCodex checks Codex never allows a
// command that a Claude ask or deny narrows without Codex enforcing it, and
// never translates the always-gap prefixes.
func TestPermissionsFile_SharedRulesFailClosedOnCodex(t *testing.T) {
	pf := loadPerms(t)
	rules, _ := CodexRules(pf.Effective(permset.Codex))
	for line := range strings.SplitSeq(strings.TrimSpace(string(rules)), "\n") {
		allowed := strings.HasSuffix(line, `decision="allow")`)
		if allowed {
			for _, narrowed := range []string{`pattern=["go"`, `pattern=["/opt/homebrew/bin/go"`, `pattern=["find"`, `pattern=["/usr/bin/find"`} {
				assert.NotContains(t, line, narrowed, "narrowed command must not be a plain allow")
			}
		}
		assert.NotContains(t, line, `"melvin-config"`)
		assert.NotContains(t, line, `"auth"`)
	}
	assert.Contains(t, string(rules), `prefix_rule(pattern=["go", "test"], decision="prompt")`)
	assert.Contains(t, string(rules), `prefix_rule(pattern=["curl"], decision="prompt")`)
}

// TestPermissionsFile_CodexKeepsReadDeniesAndAsks checks Codex carries the
// Claude denies and asks, since its fail-closed translation reads them.
func TestPermissionsFile_CodexKeepsReadDeniesAndAsks(t *testing.T) {
	pf := loadPerms(t)
	claude, codex := pf.PerAgent[permset.Claude], pf.PerAgent[permset.Codex]
	for _, r := range claude.Deny {
		assert.Contains(t, codex.Deny, r)
	}
	for _, r := range claude.Ask {
		assert.Contains(t, codex.Ask, r)
	}
}

// TestPermissionsFile_IsInSaveForm checks permissions.json is what Save writes.
func TestPermissionsFile_IsInSaveForm(t *testing.T) {
	path := repoPath("shared_config/.agents/permissions.json")
	pf, err := permset.Load(path)
	require.NoError(t, err)
	out := filepath.Join(t.TempDir(), "p.json")
	require.NoError(t, pf.Save(out))
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	got, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
}

// TestPermissionsFile_GapCounts pins the gap totals per agent so a rule change
// shows up in review. Each count is over that agent's committed effective lists.
func TestPermissionsFile_GapCounts(t *testing.T) {
	pf := loadPerms(t)
	_, cg := CodexRules(pf.Effective(permset.Codex))
	_, pg := CodexProfile(pf.Effective(permset.Codex))
	_, gg := GeminiPermissions(pf.Effective(permset.Gemini))
	t.Logf("codex rules gaps=%d profile gaps=%d gemini gaps=%d", len(cg), len(pg), len(gg))
	assert.Equal(t, [3]int{245, 0, 223}, [3]int{len(cg), len(pg), len(gg)})
}
