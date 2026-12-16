package sync

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// geminiRepoFiles are the Gemini sources the fixture config repo
// holds.
var geminiRepoFiles = map[string]string{
	".githooks/pre-commit":                         "#!/bin/sh\nexit 0\n",
	"shared_config/.gemini/plugin.json":            "{\n  \"name\": \"melvin-dev-kit\"\n}\n",
	"shared_config/.gemini/hooks.json":             "{\"hooks\": \"repo\"}\n",
	"shared_config/.gemini/rules/AGENTS.md":        "repo rules\n",
	"shared_config/.agents/skills/fix-pr/SKILL.md": "fix-pr\n",
}

// oldPluginFiles is a plugin dir like the one the earlier Gemini port
// left: its own copies of every item, a skill dir the repo also
// carries, a skill the repo does not carry, and files that are not
// items.
var oldPluginFiles = map[string]string{
	"plugin.json":            "{\"name\": \"melvin-dev-kit\", \"old\": true}\n",
	"hooks.json":             "{\"hooks\": \"old\"}\n",
	"rules/AGENTS.md":        "old rules\n",
	"skills/fix-pr/SKILL.md": "old fix-pr\n",
	"skills/mine/SKILL.md":   "mine\n",
	"hooks/old-hook.py":      "print('old')\n",
	"README.md":              "old readme\n",
}

// newGeminiFixture builds a config repo holding the Gemini sources,
// committed once, and the Gemini target over a temp home. The home
// has a real plugins/melvin-dev-kit dir from oldPluginFiles and a
// second plugin beside it.
func newGeminiFixture(t *testing.T) (tg Target, home string) {
	t.Helper()
	tmp := t.TempDir()
	config := filepath.Join(tmp, "config")
	home = filepath.Join(tmp, "home")
	writeFiles(t, config, geminiRepoFiles)
	commitAll(t, config)
	tg = GeminiTarget(config, home)
	writeFiles(t, tg.HomeDir, oldPluginFiles)
	writeFiles(t, filepath.Join(home, ".gemini", "config", "plugins", "datadog"), map[string]string{"plugin.json": "{\"name\": \"datadog\"}\n"})
	return tg, home
}

// assertNoBkpUnder fails when any entry under dir has ".bkp" in its
// name.
func assertNoBkpUnder(t *testing.T, dir string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		assert.NotContains(t, d.Name(), ".bkp", path)
		return nil
	})
	require.NoError(t, err)
}

// stateBackup returns the one backup of rel, a path under the plugin
// dir, in the target's state dir.
func stateBackup(t *testing.T, tg Target, rel string) string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(tg.StateDir, "backup", "*", ".gemini", "config", "plugins", "melvin-dev-kit", filepath.FromSlash(rel)))
	require.NoError(t, err)
	require.Len(t, matches, 1, rel)
	return matches[0]
}

// TestGeminiTarget_ExistingPluginDirBackedUpToStateDir runs a first
// sync, in copy mode with take-remote and in symlink mode, over a home
// that already holds a real plugins/melvin-dev-kit dir. Every item the
// repo owns replaces the old copy, every old copy is kept under the
// state dir, nothing named *.bkp appears under plugins/, and the
// entries the repo does not own stay as they were.
func TestGeminiTarget_ExistingPluginDirBackedUpToStateDir(t *testing.T) {
	for _, mode := range []Mode{ModeCopy, ModeSymlink} {
		t.Run(map[Mode]string{ModeCopy: "copy", ModeSymlink: "symlink"}[mode], func(t *testing.T) {
			tg, home := newGeminiFixture(t)
			plugins := filepath.Join(home, ".gemini", "config", "plugins")
			mine := filepath.Join(tg.HomeDir, "skills", "mine", "SKILL.md")
			writeProtected(t, mine, "mine\n")

			runSync(t, tg, mode, "take-remote")

			assertNoBkpUnder(t, plugins)
			entries, err := os.ReadDir(plugins)
			require.NoError(t, err)
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				names = append(names, e.Name())
			}
			assert.Equal(t, []string{"datadog", "melvin-dev-kit"}, names, "no new plugin dir")

			for _, rel := range []string{"plugin.json", "hooks.json", "rules/AGENTS.md"} {
				repo := geminiRepoFiles["shared_config/.gemini/"+rel]
				assertFile(t, filepath.Join(tg.HomeDir, filepath.FromSlash(rel)), repo)
				assertFile(t, stateBackup(t, tg, rel), oldPluginFiles[rel])
				if mode == ModeSymlink {
					link, err := os.Readlink(filepath.Join(tg.HomeDir, filepath.FromSlash(rel)))
					require.NoError(t, err)
					assert.Equal(t, filepath.Join(tg.ConfigDir, "shared_config", ".gemini", filepath.FromSlash(rel)), link)
				}
			}
			assertFile(t, filepath.Join(stateBackup(t, tg, "skills/fix-pr"), "SKILL.md"), "old fix-pr\n")
			link, err := os.Readlink(filepath.Join(tg.HomeDir, "skills", "fix-pr"))
			require.NoError(t, err)
			assert.Equal(t, filepath.Join(tg.ConfigDir, "shared_config", ".agents", "skills", "fix-pr"), link)

			assertUntouched(t, mine, "mine\n")
			assertFile(t, filepath.Join(tg.HomeDir, "hooks", "old-hook.py"), oldPluginFiles["hooks/old-hook.py"])
			assertFile(t, filepath.Join(tg.HomeDir, "README.md"), oldPluginFiles["README.md"])
			assertFile(t, filepath.Join(plugins, "datadog", "plugin.json"), "{\"name\": \"datadog\"}\n")

			// A second run finds everything in place and backs up nothing more.
			before := countFiles(t, filepath.Join(tg.StateDir, "backup"))
			_, out := runSync(t, tg, mode, "take-remote")
			assert.Equal(t, before, countFiles(t, filepath.Join(tg.StateDir, "backup")))
			assert.NotContains(t, out, "backed up")
			assertNoBkpUnder(t, plugins)
		})
	}
}

// countFiles returns how many regular files sit under dir.
func countFiles(t *testing.T, dir string) int {
	t.Helper()
	n := 0
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			n++
		}
		return nil
	})
	require.NoError(t, err)
	return n
}

// TestGeminiSync_LeavesProtectedFilesAlone runs a full Gemini sync,
// target and settings, in both modes over a home holding the
// Antigravity OAuth token files and mcp_config.json. Their bytes and
// mtime do not change, no backup of them appears beside them or in the
// state dir, and the state dir holds no file of those names.
func TestGeminiSync_LeavesProtectedFilesAlone(t *testing.T) {
	for _, mode := range []Mode{ModeCopy, ModeSymlink} {
		tg, home := newGeminiFixture(t)
		protected := []string{
			filepath.Join(home, ".gemini", "antigravity-cli", "mcp_oauth_tokens.json"),
			filepath.Join(home, ".gemini", "antigravity-cli", "mcp_oauth_tokens.json.bak"),
			filepath.Join(home, ".gemini", "config", "mcp_config.json"),
		}
		for _, p := range protected {
			writeProtected(t, p, "not-a-real-secret\n")
		}
		settings := GeminiSettingsPath(home)
		writeProtected(t, settings, geminiSettings("write_file(/Users/melvin/.rush)"))

		runSync(t, tg, mode, "take-remote")
		require.NoError(t, GeminiSettings(settings, managedSettings("command(a)"), tg.StateDir, codexOpts()))

		for _, p := range protected {
			assertUntouched(t, p, "not-a-real-secret\n")
		}
		assertFile(t, settings, geminiSettings("command(a)", "write_file(/Users/melvin/.rush)"))
		err := filepath.WalkDir(tg.StateDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			assert.False(t, strings.HasPrefix(d.Name(), "mcp_"), path)
			return nil
		})
		require.NoError(t, err)
	}
}
