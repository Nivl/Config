package gen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sharedConfig is the repo's shared_config directory, relative to this package.
const sharedConfig = "../../../shared_config"

// maxRulesBytes is the size limit for every generated rules file.
const maxRulesBytes = 24000

// readFile reads a path and fails the test on error.
func readFile(t *testing.T, parts ...string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(parts...))
	require.NoError(t, err)
	return b
}

// TestRules_ClaudeParity checks the Claude output equals the frozen baseline byte for byte.
func TestRules_ClaudeParity(t *testing.T) {
	core := readFile(t, sharedConfig, ".agents", "AGENTS.md")
	frag := readFile(t, sharedConfig, "claude_new", "AGENTS.fragment.md")
	want := readFile(t, sharedConfig, ".claude", "AGENTS.md")
	got, err := Rules(core, frag)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
}

// TestRules_UnknownSectionErrors checks a fragment naming a missing section is an error.
func TestRules_UnknownSectionErrors(t *testing.T) {
	core := []byte("## A\n\nbody a\n")
	frag := []byte("<!-- agents:section \"Nope\" -->\n")
	_, err := Rules(core, frag)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Nope")
}

// TestRules_UnreferencedAppended checks core sections the fragment skips follow in core order.
func TestRules_UnreferencedAppended(t *testing.T) {
	core := []byte("## A\n\nbody a\n\n## B\n\nbody b\n\n## C\n\nbody c\n")
	frag := []byte("intro\n\n<!-- agents:section \"B\" -->\n")
	got, err := Rules(core, frag)
	require.NoError(t, err)
	assert.Equal(t, "intro\n\n## B\n\nbody b\n\n## A\n\nbody a\n\n## C\n\nbody c\n", string(got))
}

// TestRules_FenceHeadingIgnored checks a heading-looking line inside a code fence is body text.
func TestRules_FenceHeadingIgnored(t *testing.T) {
	core := []byte("## A\n\n```\n## not a heading\n```\n\n## B\n\nx\n")
	got, err := Rules(core, []byte("<!-- agents:section \"A\" -->\n"))
	require.NoError(t, err)
	assert.Equal(t, "## A\n\n```\n## not a heading\n```\n\n## B\n\nx\n", string(got))
}

// TestRules_DuplicateReferenceErrors checks a section cannot be placed twice.
func TestRules_DuplicateReferenceErrors(t *testing.T) {
	core := []byte("## A\n\nbody\n")
	frag := []byte("<!-- agents:section \"A\" -->\n<!-- agents:section \"A\" -->\n")
	_, err := Rules(core, frag)
	require.Error(t, err)
}

// TestRules_PortedAgents checks the Codex and Gemini outputs build, stay within the size limit,
// and carry their adapted sections instead of the Claude-only ones.
func TestRules_PortedAgents(t *testing.T) {
	core := readFile(t, sharedConfig, ".agents", "AGENTS.md")
	cases := []struct {
		dir     string
		must    []string
		mustNot []string
	}{
		{".codex", []string{"## No `git init`", "disposable directory"}, []string{"/tmp/claude", "No redundant `cd`", "Redirects go at the end", "## Review skills never run inside a Workflow", "Claude Code"}},
		{".gemini", []string{"## Shell working directory does not persist", "/tmp/agy", "`run_workflow`", "## Reading large files"}, []string{"/tmp/claude", "No redundant `cd`", "Redirects go at the end", "## Review skills never run inside a Workflow"}},
	}
	for _, tc := range cases {
		t.Run(tc.dir, func(t *testing.T) {
			frag := readFile(t, sharedConfig, tc.dir, "AGENTS.fragment.md")
			got, err := Rules(core, frag)
			require.NoError(t, err)
			t.Logf("%s AGENTS.md bytes: %d", tc.dir, len(got))
			assert.LessOrEqual(t, len(got), maxRulesBytes)
			for _, s := range tc.must {
				assert.Contains(t, string(got), s)
			}
			for _, s := range tc.mustNot {
				assert.NotContains(t, string(got), s)
			}
			assert.NotContains(t, string(got), "agents:section", "unresolved marker")
		})
	}
}

// TestRules_ClaudeSize checks the Claude output, equal to the baseline, is within the limit.
// If the baseline ever grows past it, report that instead of editing the baseline.
func TestRules_ClaudeSize(t *testing.T) {
	core := readFile(t, sharedConfig, ".agents", "AGENTS.md")
	frag := readFile(t, sharedConfig, "claude_new", "AGENTS.fragment.md")
	got, err := Rules(core, frag)
	require.NoError(t, err)
	t.Logf("claude AGENTS.md bytes: %d (limit %d)", len(got), maxRulesBytes)
	assert.LessOrEqual(t, len(got), maxRulesBytes)
}

// TestRules_MalformedMarkerErrors checks a near-miss marker is an error and not copied through.
func TestRules_MalformedMarkerErrors(t *testing.T) {
	core := []byte("## A\n\nbody\n")
	cases := map[string]string{
		"trailing space": "<!-- agents:section \"A\" --> \n",
		"crlf":           "<!-- agents:section \"A\" -->\r\n",
		"leading space":  " <!-- agents:section \"A\" -->\n",
		"no close":       "<!-- agents:section \"A\"\n",
	}
	for name, frag := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Rules(core, []byte(frag))
			require.Error(t, err)
			assert.Contains(t, err.Error(), "malformed")
		})
	}
}
