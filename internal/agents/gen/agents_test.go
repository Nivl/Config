package gen

import (
	"os"
	"path/filepath"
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

// paraRule names one paragraph of a Codex agent body that may differ from the port.
// A paragraph matches when the agent, its first line, its last line and the has substring agree, and equals want when want is set.
type paraRule struct {
	agent string
	row   string
	first string
	last  string
	has   string
	// want, when set, is the whole paragraph the rule accepts.
	want string
}

// matches reports whether the paragraph p of the named agent is the one the rule names.
func (r paraRule) matches(agent, p string) bool {
	lines := strings.Split(p, "\n")
	return r.agent == agent && lines[0] == r.first && lines[len(lines)-1] == r.last && strings.Contains(p, r.has) && (r.want == "" || p == r.want)
}

const (
	pinsFirst = "`model` and `effort` are pinned in this definition because the Agent tool has no `effort`"
	toolsPin  = "`tools` is pinned in this definition to `Bash, Read, Grep, Glob`, which removes `Edit` and"
	rubric1   = "**Read the rubric before scoring anything.** Your caller names its path in your prompt. When it does"
	rubric2   = "calibration rule that are specific to it."
)

// portDropped lists the port paragraphs the generated Codex body leaves out.
// C79b is the Claude model and effort wording, C80 the Claude tools wording, C81 the rubric path.
var portDropped = []paraRule{
	{"in-depth-review-role", "C79b", pinsFirst, "it.", "", ""},
	{"in-depth-review-role-lite", "C79b", pinsFirst, "it.", "", ""},
	{"in-depth-review-role-lite", "C80", "`tools` is limited to the four read tools on purpose. With every tool available, the harness", "commands it names as the fallback.", "", ""},
	{"pr-review-approach-proposer", "C79b", "`model` and `effort` are pinned here. This role runs on Sonnet because measured approach-finding", "The paired judge stays on Opus, because judging is judgment and proposing is recall.", "", ""},
	{"pr-review-approach-proposer", "C80", toolsPin, "needs git reads.", "", ""},
	{"pr-review-finder-ghstyle", "C79b", "`model` and `effort` are pinned in this definition so review cost does not track whatever the", "user last set with `/effort`. Do not reason about your own tier.", "", ""},
	{"pr-review-finder-ghstyle", "C79b", "The tier here is `opus` at `medium`, matching `in-depth-review-role`, and the reason is that this", "prompts.", "", ""},
	{"pr-review-finder-ghstyle", "C79b", "`tools` is deliberately not pinned in this definition, unlike on the two judge agents. This", "the write access it would remove.", "", ""},
	{"pr-review-nuanced-judge", "C79b", "`model` and `effort` are pinned here, and this is the one stage held at the top tier on purpose.", "Everything upstream of you is a recall pass and runs cheaper. Do not lower this tier to save cost.", "", ""},
	{"pr-review-nuanced-judge", "C80", toolsPin, "needs git reads.", "", ""},
	{"review-scorer", "C79b", "## Tier", "## Tier", "", ""},
	{"review-scorer", "C79b", "`model` and `effort` are pinned in this definition so scoring cost does not track whatever the user", "it.", "", ""},
	{"review-scorer", "C79b", "Sonnet rather than Haiku, which is a change from how this stage used to run. It was one agent per", "one consistent reading of the bands is worth more than the saving.", "", ""},
	{"review-scorer", "C81", rubric1, rubric2, "~/.claude/skills/in-depth-review/SCORING.md", ""},
}

// liteAdded is the whole MCP sentence the lite role gets in place of the tools paragraph.
const liteAdded = "This role needs no MCP server. Where your prompt says to prefer a GitHub MCP tool, use the\nread-only `gh` commands it names as the fallback."

// generatedAdded lists the generated paragraphs that are not in the port. The scorer's
// paragraph must equal the port's rubric paragraph with the Claude skills path swapped for the
// Codex one, so it is built from the port's own paragraphs.
func generatedAdded(t *testing.T, portParas []string) []paraRule {
	t.Helper()
	rules := []paraRule{
		{"in-depth-review-role-lite", "C80", "This role needs no MCP server. Where your prompt says to prefer a GitHub MCP tool, use the", "read-only `gh` commands it names as the fallback.", "", liteAdded},
	}
	for _, p := range portParas {
		if strings.HasPrefix(p, rubric1) && strings.Contains(p, "~/.claude/skills/") {
			want := strings.ReplaceAll(p, "~/.claude/", "~/.agents/")
			rules = append(rules, paraRule{"review-scorer", "C81", rubric1, rubric2, "~/.agents/skills/in-depth-review/SCORING.md", want})
		}
	}
	return rules
}

// unexplained returns the paragraphs of src that are not in other and match no rule for agent.
// It also returns the rules that matched nothing, so a stale rule fails the test.
func unexplained(agent string, src, other []string, rules []paraRule) (bad []string, unused []paraRule) {
	otherSet := map[string]bool{}
	for _, p := range other {
		otherSet[p] = true
	}
	used := make([]bool, len(rules))
	for _, p := range src {
		if otherSet[p] {
			continue
		}
		found := false
		for i, r := range rules {
			if !used[i] && r.matches(agent, p) {
				used[i], found = true, true
				break
			}
		}
		if !found {
			bad = append(bad, p)
		}
	}
	for i, r := range rules {
		if r.agent == agent && !used[i] {
			unused = append(unused, r)
		}
	}
	return bad, unused
}

// TestCodexAgent_FieldSet checks the generated toml parses and carries the port's keys.
// Allowed differences from the port are the U1 model and effort, and the adapt rows C79b, C80
// and C81. No `fix` row touches the agent files. The body paragraphs must equal the port's
// except for the paragraphs listed in portDropped and generatedAdded.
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

			portBody, ok := port["developer_instructions"].(string)
			require.True(t, ok, "port developer_instructions is not a string")
			gotBody, ok := got["developer_instructions"].(string)
			require.True(t, ok, "generated developer_instructions is not a string")
			portParas, gotParas := paragraphs(portBody), paragraphs(gotBody)

			bad, unused := unexplained(name, portParas, gotParas, portDropped)
			assert.Empty(t, bad, "port paragraphs missing from the generated body with no rule")
			assert.Empty(t, unused, "portDropped rules that matched nothing")
			bad, unused = unexplained(name, gotParas, portParas, generatedAdded(t, portParas))
			assert.Empty(t, bad, "generated paragraphs not in the port with no rule")
			assert.Empty(t, unused, "generatedAdded rules that matched nothing")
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
