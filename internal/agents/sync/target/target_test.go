package target

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMatchGlob checks the protected-path patterns at the top level, at
// depth, and against names that only look alike.
func TestMatchGlob(t *testing.T) {
	cases := []struct {
		pattern string
		rel     string
		want    bool
	}{
		{"auth.json", "auth.json", true},
		{"auth.json", "skills/x/auth.json", true},
		{"auth.json", "auth.json/inner", false},
		{"auth.json", "auth.json.bak", false},
		{"auth.json", "myauth.json", false},
		{".credentials*", ".credentials.json", true},
		{".credentials*", "agents/.credentials", true},
		{".credentials*", "credentials.json", false},
		{"**/mcp_oauth_tokens.json*", "mcp_oauth_tokens.json", true},
		{"**/mcp_oauth_tokens.json*", "antigravity-cli/mcp_oauth_tokens.json.lock", true},
		{"**/mcp_config.json", "a/b/mcp_config.json", true},
		{"**/mcp_config.json", "mcp_config.json.example", false},
		{"[", "[", false},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, MatchGlob(tc.pattern, tc.rel), "MatchGlob(%q, %q)", tc.pattern, tc.rel)
	}
}

// TestCheckProtected_IgnoresCase refuses protected names in any case,
// since APFS opens Auth.json and auth.json as the same file.
func TestCheckProtected_IgnoresCase(t *testing.T) {
	tg := ClaudeLegacy("/c", "/h")
	for _, rel := range []string{"skills/Auth.json", "MCP_Config.json", "agents/.Credentials.json"} {
		require.ErrorIs(t, tg.CheckProtected(rel), ErrProtectedPath, rel)
	}
	assert.NoError(t, tg.CheckProtected("skills/Author.json"))
}

// TestIsProtected_CoversParents treats a path under a protected name as
// protected.
func TestIsProtected_CoversParents(t *testing.T) {
	tg := ClaudeLegacy("/c", "/h")
	assert.True(t, tg.IsProtected("agents/.credentials/key"))
	assert.True(t, tg.IsProtected("auth.json/inner"))
	assert.False(t, tg.IsProtected("agents/credentials/key"))
}

// TestValidate_RejectsIncompleteTarget refuses the zero value and each
// missing field, and accepts the legacy target.
func TestValidate_RejectsIncompleteTarget(t *testing.T) {
	require.ErrorIs(t, Target{}.Validate(), ErrInvalidTarget) //nolint:exhaustruct // the zero value is the case under test

	full := ClaudeLegacy("/c", "/h")
	require.NoError(t, full.Validate())
	for name, edit := range map[string]func(*Target){
		"no items":    func(tg *Target) { tg.Items = nil },
		"no config":   func(tg *Target) { tg.ConfigDir = "" },
		"no home dir": func(tg *Target) { tg.HomeDir = "" },
		"no state":    func(tg *Target) { tg.StateDir = "" },
	} {
		tg := ClaudeLegacy("/c", "/h")
		edit(&tg)
		require.ErrorIs(t, tg.Validate(), ErrInvalidTarget, name)
	}
}

// TestValidate_RejectsBadRetired refuses a Retired path that names
// HomeDir itself, leaves it, or is an item's home path, and accepts
// Gemini's own.
func TestValidate_RejectsBadRetired(t *testing.T) {
	require.NoError(t, Gemini("/c", "/h").Validate())
	for _, r := range []string{".", "", "x/..", "../other", "/abs", "melvin", "./melvin"} {
		tg := Gemini("/c", "/h")
		tg.Retired = []string{r}
		require.ErrorIs(t, tg.Validate(), ErrInvalidTarget, r)
	}
}

// TestDefaultProtected_OnEveryTarget pins each constructor's target to
// the default protected list.
func TestDefaultProtected_OnEveryTarget(t *testing.T) {
	want := []string{"auth.json", ".credentials*", "**/mcp_oauth_tokens.json*", "**/mcp_config.json"}
	for _, build := range []func(string, string) Target{ClaudeLegacy, Claude, Codex, Gemini} {
		tg := build("/c", "/h")
		assert.Equal(t, want, tg.Protected, tg.Name)
	}
}

// TestLegacy_OnlyOnClaudeLegacy pins Legacy and the progress label:
// claude_setup for the legacy target, the target name for the rest.
func TestLegacy_OnlyOnClaudeLegacy(t *testing.T) {
	legacy := ClaudeLegacy("/c", "/h")
	assert.True(t, legacy.Legacy)
	assert.Equal(t, "claude_setup", legacy.Label())
	for _, build := range []func(string, string) Target{Claude, Codex, Gemini} {
		tg := build("/c", "/h")
		assert.False(t, tg.Legacy, tg.Name)
		assert.Equal(t, tg.Name, tg.Label())
	}
}

// TestItemFor maps a home path to its item and the part below it.
func TestItemFor(t *testing.T) {
	tg := ClaudeLegacy("/c", "/h")
	item, rest, ok := tg.ItemFor("agents/x/y.md")
	assert.True(t, ok)
	assert.Equal(t, "shared_config/.claude/agents", item.RepoRel)
	assert.Equal(t, "x/y.md", rest)

	item, rest, ok = tg.ItemFor("settings.json")
	assert.True(t, ok)
	assert.Equal(t, KindSettings, item.Kind)
	assert.Empty(t, rest)

	_, _, ok = tg.ItemFor("agentsfoo/x.md")
	assert.False(t, ok, "a name sharing an item's prefix is not inside the item")
}
