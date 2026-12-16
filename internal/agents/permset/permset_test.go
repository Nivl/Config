package permset

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// update rewrites shared_config/.agents/permissions.json from the baseline
// Claude settings. It is a test-only helper and never reaches the binary.
var update = flag.Bool("update", false, "seed shared_config/.agents/permissions.json from shared_config/.claude/settings.json")

// repoFile returns the absolute path of a repo-relative file.
func repoFile(t *testing.T, rel string) string {
	t.Helper()
	return filepath.Join("..", "..", "..", filepath.FromSlash(rel))
}

// baselineSettings is the subset of Claude's settings.json the seed copies.
type baselineSettings struct {
	Permissions struct {
		Allow                 []string `json:"allow"`
		Ask                   []string `json:"ask"`
		Deny                  []string `json:"deny"`
		AdditionalDirectories []string `json:"additionalDirectories"`
	} `json:"permissions"`
}

// readBaseline parses the frozen Claude settings.json.
func readBaseline(t *testing.T) baselineSettings {
	t.Helper()
	data, err := os.ReadFile(repoFile(t, "shared_config/.claude/settings.json"))
	require.NoError(t, err)
	var b baselineSettings
	require.NoError(t, json.Unmarshal(data, &b))
	return b
}

// TestEffective_UnionsSharedAndAgent checks Effective merges both layers.
func TestEffective_UnionsSharedAndAgent(t *testing.T) {
	f := &File{
		AdditionalDirectories: nil,
		Shared:                lists([]string{"Bash(ls *)"}, nil, nil),
		PerAgent:              map[Agent]Lists{"claude": lists([]string{"Skill(x)", "Bash(ls *)"}, nil, nil)},
	}
	assert.Equal(t, []string{"Bash(ls *)", "Skill(x)"}, f.Effective("claude").Allow)
	assert.Equal(t, []string{"Bash(ls *)"}, f.Effective("codex").Allow)
	assert.Empty(t, f.Effective("claude").Deny)
}

// TestEffective_NilPerAgentAndMissingAgent checks Effective returns the sorted,
// deduped Shared lists for a nil PerAgent map and for an agent absent from the map.
func TestEffective_NilPerAgentAndMissingAgent(t *testing.T) {
	shared := lists([]string{"b", "a", "b"}, []string{"y"}, []string{"z", "z"})
	want := lists([]string{"a", "b"}, []string{"y"}, []string{"z"})

	nilMap := &File{AdditionalDirectories: nil, Shared: shared, PerAgent: nil}
	assert.Equal(t, want, nilMap.Effective("gemini"))

	missing := &File{
		AdditionalDirectories: nil,
		Shared:                shared,
		PerAgent:              map[Agent]Lists{"claude": lists([]string{"c"}, nil, nil)},
	}
	assert.Equal(t, want, missing.Effective("codex"))
}

// TestSave_RoundTripIsStable checks Save normalizes and a reload+save is byte-identical.
func TestSave_RoundTripIsStable(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "permissions.json")
	f := &File{
		Shared:                lists([]string{"b", "a", "b"}, nil, nil),
		PerAgent:              map[Agent]Lists{"gemini": lists(nil, nil, []string{"z"}), "claude": lists(nil, []string{"y", "x"}, nil)},
		AdditionalDirectories: []string{"/tmp", "/a", "/tmp"},
	}
	require.NoError(t, f.Save(p))
	first, err := os.ReadFile(p)
	require.NoError(t, err)
	assert.Equal(t, byte('\n'), first[len(first)-1])
	assert.NotContains(t, string(first), "null")

	g, err := Load(p)
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, g.Shared.Allow)
	assert.Equal(t, []string{"/a", "/tmp"}, g.AdditionalDirectories)
	require.NoError(t, g.Save(p))
	second, err := os.ReadFile(p)
	require.NoError(t, err)
	assert.Equal(t, string(first), string(second))
}

// TestLoad_MissingFileErrors checks a missing path is an error.
func TestLoad_MissingFileErrors(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "nope.json"))
	require.Error(t, err)
}

// TestSeed_EffectiveClaudeEqualsBaselineSettings checks the committed
// permissions.json reproduces today's Claude permissions exactly.
func TestSeed_EffectiveClaudeEqualsBaselineSettings(t *testing.T) {
	base := readBaseline(t)
	path := repoFile(t, "shared_config/.agents/permissions.json")
	if *update {
		seed := &File{
			Shared: lists(nil, nil, nil),
			PerAgent: map[Agent]Lists{
				"claude": lists(base.Permissions.Allow, base.Permissions.Ask, base.Permissions.Deny),
				"codex":  lists(nil, nil, nil),
				"gemini": lists(nil, nil, nil),
			},
			AdditionalDirectories: base.Permissions.AdditionalDirectories,
		}
		require.NoError(t, seed.Save(path))
	}
	f, err := Load(path)
	require.NoError(t, err)
	eff := f.Effective("claude")
	assert.Equal(t, base.Permissions.Allow, eff.Allow)
	assert.Equal(t, base.Permissions.Ask, eff.Ask)
	assert.Equal(t, base.Permissions.Deny, eff.Deny)
	assert.Equal(t, base.Permissions.AdditionalDirectories, f.AdditionalDirectories)
}

// lists builds a Lists value with every field set.
func lists(allow, ask, deny []string) Lists {
	return Lists{Allow: allow, Ask: ask, Deny: deny}
}
