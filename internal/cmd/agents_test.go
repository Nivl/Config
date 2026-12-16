package cmd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/dryrun"
	"github.com/Nivl/config/internal/iox"
)

// agentSourceFiles are the repo files agentsGenerate reads, relative to the repo root.
var agentSourceFiles = []string{
	"shared_config/.agents/AGENTS.md",
	"shared_config/.agents/permissions.json",
	"shared_config/.agents/hooks/registry.json",
	"shared_config/claude_new/settings.base.json",
	"shared_config/claude_new/AGENTS.fragment.md",
	"shared_config/.codex/AGENTS.fragment.md",
	"shared_config/.gemini/AGENTS.fragment.md",
}

// setupAgentsTestRepo copies the real generator sources into a temp config
// dir and returns it with a cfg whose stderr is captured.
func setupAgentsTestRepo(t *testing.T) (string, *appConfig, *bytes.Buffer) {
	t.Helper()
	repo, err := filepath.Abs("../..")
	require.NoError(t, err)
	files := append([]string(nil), agentSourceFiles...)
	defs, err := filepath.Glob(filepath.Join(repo, "shared_config", ".agents", "agents", "*.md"))
	require.NoError(t, err)
	require.NotEmpty(t, defs)
	for _, d := range defs {
		rel, err := filepath.Rel(repo, d)
		require.NoError(t, err)
		files = append(files, rel)
	}
	dir := t.TempDir()
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(repo, rel))
		require.NoError(t, err, rel)
		dst := filepath.Join(dir, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(dst), 0o755))
		require.NoError(t, os.WriteFile(dst, data, 0o644))
	}
	stderr := &bytes.Buffer{}
	cfg := &appConfig{
		streams:   iox.Streams{In: strings.NewReader(""), Out: io.Discard, Err: stderr},
		reporter:  dryrun.NewNullReporter(),
		configDir: dir,
	}
	return dir, cfg, stderr
}

// wantGeneratedFiles are generated paths that must exist after a run, relative to the config dir.
var wantGeneratedFiles = []string{
	"shared_config/claude_new/settings.json",
	"shared_config/claude_new/AGENTS.md",
	"shared_config/claude_new/agents/review-scorer.md",
	"shared_config/.codex/AGENTS.md",
	"shared_config/.codex/agents/review-scorer.toml",
	"shared_config/.codex/rules/melvin.rules",
	"shared_config/.codex/config.managed.toml",
	"shared_config/.codex/hooks.managed.json",
	"shared_config/.codex/PERMISSION-GAPS.md",
	"shared_config/.gemini/plugins/melvin/rules/AGENTS.md",
	"shared_config/.gemini/personas/review-scorer.md",
	"shared_config/.gemini/settings.managed.json",
	"shared_config/.gemini/plugins/melvin/hooks.json",
	"shared_config/.gemini/PERMISSION-GAPS.md",
}

func TestAgentsGenerate_WritesAllOutputs(t *testing.T) {
	dir, cfg, _ := setupAgentsTestRepo(t)
	require.NoError(t, agentsGenerate(t.Context(), cfg, agentsGenerateParams{Check: false}))
	for _, rel := range wantGeneratedFiles {
		info, err := os.Stat(filepath.Join(dir, rel))
		require.NoError(t, err, rel)
		assert.Positive(t, info.Size(), rel)
	}
}

func TestAgentsGenerate_CheckCleanIsNil(t *testing.T) {
	_, cfg, stderr := setupAgentsTestRepo(t)
	require.NoError(t, agentsGenerate(t.Context(), cfg, agentsGenerateParams{Check: false}))
	require.NoError(t, agentsGenerate(t.Context(), cfg, agentsGenerateParams{Check: true}))
	assert.Empty(t, stderr.String())
}

func TestAgentsGenerate_CheckMissingFileIsStale(t *testing.T) {
	dir, cfg, stderr := setupAgentsTestRepo(t)
	err := agentsGenerate(t.Context(), cfg, agentsGenerateParams{Check: true})
	require.ErrorIs(t, err, errGeneratedStale)
	assert.Contains(t, stderr.String(), filepath.Join(dir, "shared_config", "claude_new", "settings.json"))
	_, statErr := os.Stat(filepath.Join(dir, "shared_config", "claude_new", "settings.json"))
	assert.ErrorIs(t, statErr, os.ErrNotExist, "check must not write")
}

func TestAgentsGenerate_CheckDetectsHandEdit(t *testing.T) {
	dir, cfg, stderr := setupAgentsTestRepo(t)
	require.NoError(t, agentsGenerate(t.Context(), cfg, agentsGenerateParams{Check: false}))
	path := filepath.Join(dir, "shared_config", "claude_new", "settings.json")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	require.NoError(t, err)
	_, err = f.WriteString(" ")
	require.NoError(t, err)
	require.NoError(t, f.Close())

	err = agentsGenerate(t.Context(), cfg, agentsGenerateParams{Check: true})
	require.ErrorIs(t, err, errGeneratedStale)
	assert.Contains(t, stderr.String(), path)
	after, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.True(t, strings.HasSuffix(string(after), " "), "check must not rewrite the file")
}

// TestAgentsGenerate_LeavesPluginLinksAlone commits the Gemini plugin's
// hooks and skills links into the fixture, as the repo does, then runs
// generate and check. The links stay links and nothing under
// shared_config/.agents changes.
func TestAgentsGenerate_LeavesPluginLinksAlone(t *testing.T) {
	dir, cfg, _ := setupAgentsTestRepo(t)
	agents := filepath.Join(dir, "shared_config", ".agents")
	require.NoError(t, os.MkdirAll(filepath.Join(agents, "skills", "fix-pr"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(agents, "skills", "fix-pr", "SKILL.md"), []byte("fix-pr\n"), 0o644))
	plugin := filepath.Join(dir, "shared_config", ".gemini", "plugins", "melvin")
	require.NoError(t, os.MkdirAll(plugin, 0o755))
	for _, name := range []string{"hooks", "skills"} {
		require.NoError(t, os.Symlink("../../../.agents/"+name, filepath.Join(plugin, name)))
	}
	before := treeListing(t, agents)

	require.NoError(t, agentsGenerate(t.Context(), cfg, agentsGenerateParams{Check: false}))
	require.NoError(t, agentsGenerate(t.Context(), cfg, agentsGenerateParams{Check: true}))

	for _, name := range []string{"hooks", "skills"} {
		link, err := os.Readlink(filepath.Join(plugin, name))
		require.NoError(t, err, name)
		assert.Equal(t, "../../../.agents/"+name, link)
	}
	assert.Equal(t, before, treeListing(t, agents))
}

// treeListing returns every path under root with its file bytes, so two
// listings differ when a file is added, removed or rewritten.
func treeListing(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		body := ""
		if d.Type().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			body = string(data)
		}
		out[path] = body
		return nil
	})
	require.NoError(t, err)
	return out
}

func TestAgentsGenerate_RemovesOrphanAgentFile(t *testing.T) {
	dir, cfg, _ := setupAgentsTestRepo(t)
	require.NoError(t, agentsGenerate(t.Context(), cfg, agentsGenerateParams{Check: false}))
	orphan := filepath.Join(dir, "shared_config", ".codex", "agents", "gone.toml")
	require.NoError(t, os.WriteFile(orphan, []byte("x"), 0o644))

	require.ErrorIs(t, agentsGenerate(t.Context(), cfg, agentsGenerateParams{Check: true}), errGeneratedStale)
	require.NoError(t, agentsGenerate(t.Context(), cfg, agentsGenerateParams{Check: false}))
	_, err := os.Stat(orphan)
	assert.ErrorIs(t, err, os.ErrNotExist)
}
