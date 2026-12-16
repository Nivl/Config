package gen

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// agentNames lists the six baseline custom agents.
var agentNames = []string{
	"in-depth-review-role",
	"in-depth-review-role-lite",
	"pr-review-approach-proposer",
	"pr-review-finder-ghstyle",
	"pr-review-nuanced-judge",
	"review-scorer",
}

// codexEffort is the per-agent Codex reasoning effort the user chose (U1).
var codexEffort = map[string]string{
	"in-depth-review-role":        "medium",
	"in-depth-review-role-lite":   "medium",
	"pr-review-finder-ghstyle":    "medium",
	"pr-review-nuanced-judge":     "high",
	"review-scorer":               "low",
	"pr-review-approach-proposer": "low",
}

// codexModel is the model every Codex agent runs on (U1).
const codexModel = "gpt-6.2-sol"

// loadDef parses the shared source for one agent.
func loadDef(t *testing.T, name string) AgentDef {
	t.Helper()
	d, err := ParseAgentDef(readFile(t, sharedConfig, ".agents", "agents", name+".md"))
	require.NoError(t, err)
	return d
}

// TestClaudeAgent_Parity checks each generated Claude agent equals its frozen baseline.
func TestClaudeAgent_Parity(t *testing.T) {
	for _, name := range agentNames {
		t.Run(name, func(t *testing.T) {
			want := readFile(t, sharedConfig, ".claude", "agents", name+".md")
			assert.Equal(t, string(want), string(ClaudeAgent(loadDef(t, name))))
		})
	}
}

// paragraphs splits text into blank-line separated paragraphs.
func paragraphs(s string) []string {
	var out []string
	for p := range strings.SplitSeq(strings.ReplaceAll(s, "\r\n", "\n"), "\n\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// claudeTierWording matches the Claude-only pin and tier text that the Codex port kept by
// mistake (AUDIT rows C79b and C80), which the generated body replaces.
var claudeTierWording = regexp.MustCompile("^## Tier|`model` and `effort`|`tools` is|`tools` is limited|/effort|Sonnet|`opus`|~/.claude/")

// TestCodexAgent_FieldSet checks the generated toml parses and carries the port's keys.
// Differences from the port are the U1 model and effort, plus the adapted rows C79b, C80 and C81.
func TestCodexAgent_FieldSet(t *testing.T) {
	for _, name := range agentNames {
		t.Run(name, func(t *testing.T) {
			var port, got map[string]any
			require.NoError(t, toml.Unmarshal(readFile(t, "testdata", "codex-port", name+".toml"), &port))
			require.NoError(t, toml.Unmarshal(CodexAgent(loadDef(t, name)), &got))

			wantKeys := make([]string, 1, 1+len(port))
			wantKeys[0] = "model"
			for k := range port {
				wantKeys = append(wantKeys, k)
			}
			sort.Strings(wantKeys)
			gotKeys := make([]string, 0, len(got))
			for k := range got {
				gotKeys = append(gotKeys, k)
			}
			sort.Strings(gotKeys)
			assert.Equal(t, wantKeys, gotKeys, "port keys plus the U1 model key")

			assert.Equal(t, port["name"], got["name"])
			assert.Equal(t, port["description"], got["description"])
			assert.Equal(t, codexModel, got["model"])
			assert.Equal(t, codexEffort[name], got["model_reasoning_effort"])

			gotParas := map[string]bool{}
			for _, p := range paragraphs(got["developer_instructions"].(string)) {
				gotParas[p] = true
			}
			for _, p := range paragraphs(port["developer_instructions"].(string)) {
				if !gotParas[p] {
					assert.Regexp(t, claudeTierWording, p, "port paragraph missing from generated body")
				}
			}
			assert.NotRegexp(t, "`model` and `effort`|/effort", got["developer_instructions"])
		})
	}
}

// TestCodexAgent_ScorerPath checks the scorer's default rubric path is the Codex skills dir.
func TestCodexAgent_ScorerPath(t *testing.T) {
	out := string(CodexAgent(loadDef(t, "review-scorer")))
	assert.Contains(t, out, "~/.agents/skills/in-depth-review/SCORING.md")
	assert.NotContains(t, out, "~/.claude")
}

// TestGeminiPersona_Shape checks the persona has no frontmatter, no Claude pins, and the
// Gemini-specific shell advice.
func TestGeminiPersona_Shape(t *testing.T) {
	for _, name := range agentNames {
		t.Run(name, func(t *testing.T) {
			out := string(GeminiPersona(loadDef(t, name)))
			assert.False(t, strings.HasPrefix(out, "---"))
			assert.NotRegexp(t, "`model` and `effort`|/effort|`tools` is|agents:", out)
			assert.True(t, strings.HasSuffix(out, "\n"))
		})
	}
	role := string(GeminiPersona(loadDef(t, "in-depth-review-role")))
	assert.Contains(t, role, "via your `finish` tool")
	assert.Contains(t, role, "git -C <path>")
	assert.NotContains(t, role, "change directory as its own step")
	ghstyle := string(GeminiPersona(loadDef(t, "pr-review-finder-ghstyle")))
	assert.Contains(t, ghstyle, "sub-agent mode")
}

// TestParseAgentDef_Errors checks malformed sources are rejected.
func TestParseAgentDef_Errors(t *testing.T) {
	cases := map[string]string{
		"no frontmatter":   "body only\n",
		"unterminated":     "---\nname: a\n",
		"missing name":     "---\ndescription: d\n---\n\nbody\n",
		"unbalanced block": "---\nname: a\ndescription: d\n---\n\n<!-- agents:only claude -->\nx\n",
		"unknown agent":    "---\nname: a\ndescription: d\n---\n\n<!-- agents:only vim -->\nx\n<!-- agents:end -->\n",
		"stray end":        "---\nname: a\ndescription: d\n---\n\n<!-- agents:end -->\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ParseAgentDef([]byte(src))
			assert.Error(t, err)
		})
	}
}

// TestParseAgentDef_KeyOrder checks Claude keys keep their source order.
func TestParseAgentDef_KeyOrder(t *testing.T) {
	src := "---\nname: a\ndescription: d\nclaude:\n  zeta: 1\n  alpha: two\ncodex:\n  model: m\n---\n\nbody\n"
	d, err := ParseAgentDef([]byte(src))
	require.NoError(t, err)
	assert.Equal(t, "---\nname: a\ndescription: d\nzeta: 1\nalpha: two\n---\n\nbody\n", string(ClaudeAgent(d)))
}

// TestAgentSources_Present checks every source file exists exactly once in the shared dir.
func TestAgentSources_Present(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join(sharedConfig, ".agents", "agents"))
	require.NoError(t, err)
	got := make([]string, 0, len(entries))
	for _, e := range entries {
		got = append(got, strings.TrimSuffix(e.Name(), ".md"))
	}
	sort.Strings(got)
	want := append([]string(nil), agentNames...)
	sort.Strings(want)
	assert.Equal(t, want, got)
}
