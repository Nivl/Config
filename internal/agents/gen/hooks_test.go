package gen

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// repoPath returns the absolute-ish path of a repo-relative file.
func repoPath(rel string) string {
	return filepath.Join("..", "..", "..", filepath.FromSlash(rel))
}

// loadRegistry reads the committed hook registry.
func loadRegistry(t *testing.T) []HookEntry {
	t.Helper()
	data, err := os.ReadFile(repoPath("shared_config/.agents/hooks/registry.json"))
	require.NoError(t, err)
	reg, err := ParseRegistry(data)
	require.NoError(t, err)
	return reg
}

// portHooks is the shape shared by the Codex and Gemini port hook files.
type portCmd struct {
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

// portGroup is one matcher block of a port hooks file.
type portGroup struct {
	Matcher string    `json:"matcher"`
	Hooks   []portCmd `json:"hooks"`
}

// TestParseRegistry_RejectsBadJSON checks a malformed registry is an error.
func TestParseRegistry_RejectsBadJSON(t *testing.T) {
	_, err := ParseRegistry([]byte("{"))
	require.Error(t, err)
}

// TestRegistry_ClaudeOrderAndFiles checks the registry's Claude hooks match the
// baseline order and that every file exists.
func TestRegistry_ClaudeOrderAndFiles(t *testing.T) {
	var claude []string
	for _, e := range loadRegistry(t) {
		assert.FileExists(t, repoPath("shared_config/"+e.File), e.Hook)
		if e.Claude != nil {
			claude = append(claude, e.Hook)
		}
	}
	assert.Equal(t, []string{
		"deny-git-init-in-repo", "write-under-roots", "read-guard", "deny-review-in-workflow",
		"ask-prose-claims", "require-case-list", "check-staged-code", "require-run-log-complete", "require-review-ask", "usage-lines",
	}, claude)
}

// TestGeminiHooks_MatchesPortShape checks GeminiHooks reproduces the port's hook
// names, events, matchers and timeouts.
func TestGeminiHooks_MatchesPortShape(t *testing.T) {
	var port map[string]map[string][]portGroup
	data, err := os.ReadFile("testdata/gemini-port/hooks.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &port))

	var got map[string]map[string][]portGroup
	require.NoError(t, json.Unmarshal(GeminiHooks(loadRegistry(t)), &got))
	require.Len(t, got, len(port))
	for name, events := range port {
		require.Contains(t, got, name)
		for event, groups := range events {
			require.Len(t, got[name][event], 1, name)
			assert.Equal(t, groups[0].Matcher, got[name][event][0].Matcher, name)
			assert.Equal(t, groups[0].Hooks[0].Timeout, got[name][event][0].Hooks[0].Timeout, name)
			assert.Equal(t,
				"python3 $HOME/.melvin/config/shared_config/.agents/hooks/"+name+".py --agent gemini",
				got[name][event][0].Hooks[0].Command)
		}
	}
}

// TestCodexHooks_MatchesPortRegistrations checks CodexHooks registers the same
// hooks, events and matchers as the port, less the user's own herdr hook and
// checkout-root, which the audit drops, plus require-review-ask, which the port
// did not have.
func TestCodexHooks_MatchesPortRegistrations(t *testing.T) {
	collect := func(data []byte) []string {
		var f struct {
			Hooks map[string][]portGroup `json:"hooks"`
		}
		require.NoError(t, json.Unmarshal(data, &f))
		var out []string
		for event, groups := range f.Hooks {
			for _, g := range groups {
				for _, h := range g.Hooks {
					fields := strings.Fields(h.Command)
					if len(fields) < 2 || fields[0] == "bash" {
						continue
					}
					base := filepath.Base(fields[1])
					if base == "checkout-root.py" {
						continue
					}
					assert.Equal(t, 10, h.Timeout)
					out = append(out, event+"|"+g.Matcher+"|"+strings.TrimSuffix(base, ".py"))
				}
			}
		}
		sort.Strings(out)
		return out
	}
	port, err := os.ReadFile("testdata/codex-port/hooks.json")
	require.NoError(t, err)
	want := append(collect(port), "PreToolUse|^Bash$|require-review-ask")
	sort.Strings(want)
	assert.Equal(t, want, collect(CodexHooks(loadRegistry(t))))
}

// TestCodexHooks_ExactSessionAndBashCommand checks the exact command strings.
func TestCodexHooks_ExactSessionAndBashCommand(t *testing.T) {
	var f struct {
		Hooks map[string][]portGroup `json:"hooks"`
	}
	require.NoError(t, json.Unmarshal(CodexHooks(loadRegistry(t)), &f))
	assert.Equal(t,
		"python3 $HOME/.melvin/config/shared_config/.codex/hooks/session.py --agent codex",
		f.Hooks["SessionStart"][0].Hooks[0].Command)
	assert.Equal(t, "^Bash$", f.Hooks["PreToolUse"][0].Matcher)
	assert.Equal(t,
		"python3 $HOME/.melvin/config/shared_config/.agents/hooks/deny-git-init-in-repo.py --agent codex",
		f.Hooks["PreToolUse"][0].Hooks[0].Command)
}

// TestRegistry_OmitsUserHooks checks the user's herdr hook is not registered
// anywhere and Codex gets no Workflow hook.
func TestRegistry_OmitsUserHooks(t *testing.T) {
	for _, e := range loadRegistry(t) {
		assert.NotContains(t, e.File, "herdr")
	}
	assert.NotContains(t, string(CodexHooks(loadRegistry(t))), "herdr")
	assert.NotContains(t, string(CodexHooks(loadRegistry(t))), "deny-review-in-workflow")
}
