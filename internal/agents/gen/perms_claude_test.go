package gen

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/agents/permset"
)

// TestClaudeSettings_Parity checks the generated settings equal the frozen
// baseline settings once hook commands are mapped to the registry's commands.
// Permission lists compare as sets and every other key compares exactly.
func TestClaudeSettings_Parity(t *testing.T) {
	baseline, err := os.ReadFile(repoPath("shared_config/.claude/settings.json"))
	require.NoError(t, err)
	base, err := os.ReadFile(repoPath("shared_config/claude_new/settings.base.json"))
	require.NoError(t, err)
	pf, err := permset.Load(repoPath("shared_config/.agents/permissions.json"))
	require.NoError(t, err)

	got, err := ClaudeSettings(base, pf.Effective(permset.Claude), pf.AdditionalDirectories, loadRegistry(t))
	require.NoError(t, err)

	// Rewrite the baseline's hook commands to the registry's spelling.
	mapped := strings.ReplaceAll(string(baseline),
		"/Users/melvin/.melvin/config/shared_config/.claude/hooks/", "")
	var want, have map[string]any
	require.NoError(t, json.Unmarshal([]byte(mapped), &want))
	require.NoError(t, json.Unmarshal(got, &have))

	wantHooks := want["hooks"].(map[string]any)
	haveHooks := have["hooks"].(map[string]any)
	require.Len(t, haveHooks, len(wantHooks))
	for event, groups := range wantHooks {
		wantGroups := groups.([]any)
		haveGroups := haveHooks[event].([]any)
		require.Len(t, haveGroups, len(wantGroups), event)
		for i := range wantGroups {
			w := wantGroups[i].(map[string]any)
			h := haveGroups[i].(map[string]any)
			assert.Equal(t, w["matcher"], h["matcher"], event)
			wc := w["hooks"].([]any)[0].(map[string]any)
			hc := h["hooks"].([]any)[0].(map[string]any)
			name := wc["command"].(string)
			assert.Equal(t, "$HOME/.melvin/config/shared_config/", hc["command"].(string)[:len("$HOME/.melvin/config/shared_config/")])
			assert.True(t, strings.HasSuffix(hc["command"].(string), "/"+name), "%s vs %s", hc["command"], name)
			assert.Equal(t, wc["type"], hc["type"])
			assert.NotContains(t, hc, "timeout")
		}
	}

	wantPerms := want["permissions"].(map[string]any)
	havePerms := have["permissions"].(map[string]any)
	require.Len(t, havePerms, len(wantPerms))
	for key, list := range wantPerms {
		assert.ElementsMatch(t, list, havePerms[key], key)
	}

	delete(want, "hooks")
	delete(have, "hooks")
	delete(want, "permissions")
	delete(have, "permissions")
	assert.Equal(t, want, have)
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
