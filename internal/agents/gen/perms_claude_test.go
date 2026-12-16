package gen

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestClaudeSettings_RegistersReviewAsk checks the adopted require-review-ask
// hook is the last Claude PreToolUse group, on Workflow.
func TestClaudeSettings_RegistersReviewAsk(t *testing.T) {
	base, err := os.ReadFile(repoPath("shared_config/claude_new/settings.base.json"))
	require.NoError(t, err)
	got, err := ClaudeSettings(base, lists(nil, nil), nil, loadRegistry(t))
	require.NoError(t, err)
	var have struct {
		Hooks map[string][]portGroup `json:"hooks"`
	}
	require.NoError(t, json.Unmarshal(got, &have))
	pre := have.Hooks["PreToolUse"]
	require.NotEmpty(t, pre)
	last := pre[len(pre)-1]
	assert.Equal(t, "Workflow", last.Matcher)
	assert.Equal(t, "$HOME/.melvin/config/shared_config/.agents/hooks/require-review-ask.py", last.Hooks[0].Command)
}

// TestClaudeSettings_PermissionsAndHooksReplaceBase checks the lists and hooks
// come from the arguments and other keys pass through.
func TestClaudeSettings_PermissionsAndHooksReplaceBase(t *testing.T) {
	base := []byte(`{"model":"m","permissions":{"defaultMode":"x"}}`)
	reg := []HookEntry{{Hook: "h", File: ".agents/hooks/h.py", Claude: &HookReg{Event: "PreToolUse", Matcher: "Bash", Timeout: 0}, Codex: nil, Gemini: nil}}
	out, err := ClaudeSettings(base, lists([]string{"Bash(ls *)"}, nil), nil, reg)
	require.NoError(t, err)
	assert.JSONEq(t, `{
	  "model": "m",
	  "permissions": {"defaultMode": "x", "allow": ["Bash(ls *)"], "ask": [], "deny": [], "additionalDirectories": []},
	  "hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "$HOME/.melvin/config/shared_config/.agents/hooks/h.py"}]}]}
	}`, string(out))
}

// TestClaudeSettings_BadBaseErrors checks malformed base JSON is an error.
func TestClaudeSettings_BadBaseErrors(t *testing.T) {
	_, err := ClaudeSettings([]byte("{"), lists(nil, nil), nil, nil)
	require.Error(t, err)
	_, err = ClaudeSettings([]byte(`{"permissions":1}`), lists(nil, nil), nil, nil)
	require.Error(t, err)
}

// TestSettingsBase_HoldsNoAuth checks the base settings keep only model names
// in env and define no MCP servers.
func TestSettingsBase_HoldsNoAuth(t *testing.T) {
	data, err := os.ReadFile(repoPath("shared_config/claude_new/settings.base.json"))
	require.NoError(t, err)
	var m map[string]any
	require.NoError(t, json.Unmarshal(data, &m))
	assert.NotContains(t, m, "mcpServers")
	assert.NotContains(t, m, "hooks")
	assert.Empty(t, m["permissions"])
	env := m["env"].(map[string]any)
	assert.Equal(t, map[string]any{
		"SECURITY_REVIEW_MODEL":                        "claude-opus-5-5",
		"CLAUDE_CODE_DISABLE_AGENT_PROGRESS_SUMMARIES": "1",
	}, env)
}
