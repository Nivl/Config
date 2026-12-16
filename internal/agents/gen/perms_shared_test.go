package gen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/agents/permset"
)

// TestPermissionsFile_SharedRulesTranslateEverywhere checks every shared rule
// is a gap for no agent, and that no Claude-only allow rule is translatable by
// both Codex and Gemini.
func TestPermissionsFile_SharedRulesTranslateEverywhere(t *testing.T) {
	pf, err := permset.Load(repoPath("shared_config/.agents/permissions.json"))
	require.NoError(t, err)
	require.NotEmpty(t, pf.Shared.Allow)

	_, codexGaps := CodexRules(pf.Shared)
	_, geminiGaps := GeminiPermissions(pf.Shared)
	assert.Empty(t, codexGaps)
	assert.Empty(t, geminiGaps)

	only := lists(pf.PerAgent[permset.Claude].Allow, nil)
	_, codexOnly := CodexRules(only)
	_, geminiOnly := GeminiPermissions(only)
	codexGapSet := map[string]bool{}
	for _, g := range codexOnly {
		codexGapSet[g.Rule] = true
	}
	geminiGapSet := map[string]bool{}
	for _, g := range geminiOnly {
		geminiGapSet[g.Rule] = true
	}
	for _, r := range only.Allow {
		assert.True(t, codexGapSet[r] || geminiGapSet[r], "%s should be shared", r)
	}
}

// TestPermissionsFile_CodexKeepsReadDenies checks Codex carries the Read
// denies, since Gemini cannot express them and they stay per-agent.
func TestPermissionsFile_CodexKeepsReadDenies(t *testing.T) {
	pf, err := permset.Load(repoPath("shared_config/.agents/permissions.json"))
	require.NoError(t, err)
	for _, r := range pf.PerAgent[permset.Claude].Deny {
		if len(r) > 5 && r[:5] == "Read(" {
			assert.Contains(t, pf.PerAgent[permset.Codex].Deny, r)
		}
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
// shows up in review.
func TestPermissionsFile_GapCounts(t *testing.T) {
	pf, err := permset.Load(repoPath("shared_config/.agents/permissions.json"))
	require.NoError(t, err)
	cr, cg := CodexRules(pf.Effective(permset.Claude))
	_, pg := CodexProfile(pf.Effective(permset.Claude))
	_, gg := GeminiPermissions(pf.Effective(permset.Claude))
	t.Logf("codex rules gaps=%d profile gaps=%d gemini gaps=%d rules bytes=%d", len(cg), len(pg), len(gg), len(cr))
	assert.Equal(t, [3]int{37, 0, 38}, [3]int{len(cg), len(pg), len(gg)})
}
