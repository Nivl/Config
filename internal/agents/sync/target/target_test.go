package target

import (
	"testing"

	"github.com/stretchr/testify/assert"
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

// TestDefaultProtected_OnEveryTarget pins the legacy target to the
// default protected list.
func TestDefaultProtected_OnEveryTarget(t *testing.T) {
	assert.Equal(t,
		[]string{"auth.json", ".credentials*", "**/mcp_oauth_tokens.json*", "**/mcp_config.json"},
		ClaudeLegacy("/c", "/h").Protected)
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
