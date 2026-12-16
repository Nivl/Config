package sync

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/claude/sync/prompt"
	"github.com/Nivl/config/internal/claude/sync/state"
	"github.com/Nivl/config/internal/dryrun"
	"github.com/Nivl/config/internal/symlinkfs"
)

// geminiRepoFiles are the Gemini sources the fixture config repo
// holds. The plugin dir's hooks is a link, added by newGeminiFixture.
var geminiRepoFiles = map[string]string{
	".githooks/pre-commit":                                 "#!/bin/sh\nexit 0\n",
	"shared_config/.gemini/plugins/melvin/plugin.json":     "{\n  \"name\": \"melvin\"\n}\n",
	"shared_config/.gemini/plugins/melvin/hooks.json":      "{\"hooks\": \"repo\"}\n",
	"shared_config/.gemini/plugins/melvin/rules/AGENTS.md": "repo rules\n",
	"shared_config/.agents/skills/fix-pr/SKILL.md":         "fix-pr\n",
	"shared_config/.agents/hooks/registry.json":            "[]\n",
}

// oldPluginFiles is a plugin dir like the one the earlier Gemini port
// left: its own copies of the plugin files, a skill the repo also
// carries, a skill the repo does not carry, and a hooks dir.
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
// with the plugin dir's hooks as a relative link into
// shared_config/.agents, committed once, and the Gemini target over a
// home under /tmp/claude. The home has a real plugins/melvin-dev-kit
// dir from oldPluginFiles and a second plugin beside it.
func newGeminiFixture(t *testing.T) (tg Target, home string) {
	t.Helper()
	require.NoError(t, os.MkdirAll("/tmp/claude", 0o755))
	tmp, err := os.MkdirTemp("/tmp/claude", "gemini-target-") //nolint:usetesting // the fixture HOME must sit under /tmp/claude, which t.TempDir does not use
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(tmp) })
	config := filepath.Join(tmp, "config")
	home = filepath.Join(tmp, "home")
	writeFiles(t, config, geminiRepoFiles)
	plugin := filepath.Join(config, "shared_config", ".gemini", "plugins", "melvin")
	require.NoError(t, os.Symlink("../../../.agents/hooks", filepath.Join(plugin, "hooks")))
	commitAll(t, config)
	tg = GeminiTarget(config, home)
	writeFiles(t, oldPluginDir(home), oldPluginFiles)
	writeFiles(t, filepath.Join(pluginsDir(home), "datadog"), map[string]string{"plugin.json": "{\"name\": \"datadog\"}\n"})
	return tg, home
}

// pluginsDir is the Antigravity plugins dir under home.
func pluginsDir(home string) string {
	return filepath.Join(home, ".gemini", "config", "plugins")
}

// oldPluginDir is the retired melvin-dev-kit plugin dir under home.
func oldPluginDir(home string) string {
	return filepath.Join(pluginsDir(home), "melvin-dev-kit")
}

// repoPluginDir is the plugin dir in tg's config repo.
func repoPluginDir(tg Target) string {
	return filepath.Join(tg.ConfigDir, "shared_config", ".gemini", "plugins", "melvin")
}

// assertNoBkpUnder fails when any entry under dir has ".bkp" in its
// name. The walk does not follow links.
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

// stateBackup returns the one backup of rel, a path under plugins/, in
// the target's state dir.
func stateBackup(t *testing.T, tg Target, rel string) string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(tg.StateDir, "backup", "*", ".gemini", "config", "plugins", filepath.FromSlash(rel)))
	require.NoError(t, err)
	require.Len(t, matches, 1, rel)
	return matches[0]
}

// dirNames returns the entry names of dir, sorted.
func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// assertPluginLinked checks that plugins/melvin is a symlink to the
// repo's plugin dir.
func assertPluginLinked(t *testing.T, tg Target, home string) {
	t.Helper()
	link, err := os.Readlink(filepath.Join(pluginsDir(home), "melvin"))
	require.NoError(t, err)
	assert.Equal(t, repoPluginDir(tg), link)
}

// dryRunSync runs a dry-run Sync of tg with a reporter writing to the
// returned output.
func dryRunSync(t *testing.T, tg Target, mode Mode) string {
	t.Helper()
	var buf bytes.Buffer
	reporter := dryrun.NewReporter(&buf)
	_, err := Sync(context.Background(), tg, Options{
		Out:      &buf,
		Prompter: prompt.NewPrompter(state.PathsFor(tg), strings.NewReader(""), &buf, "take-remote", true, reporter),
		NewGit:   nil,
		Reporter: reporter,
		Mode:     mode,
		DryRun:   true,
	})
	require.NoError(t, err)
	return buf.String()
}

// modeName names a mode for subtests.
func modeName(mode Mode) string {
	return map[Mode]string{ModeCopy: "copy", ModeSymlink: "symlink"}[mode]
}

// TestGeminiTarget_LinksPluginAndRetiresOldDir runs the sync in both
// modes over a home that holds a real plugins/melvin-dev-kit dir with
// skills and hooks. plugins/melvin becomes a link to the repo's plugin
// dir, melvin-dev-kit leaves plugins/ with its bytes kept under the
// state dir, nothing named *.bkp appears under plugins/, the other
// plugin is untouched, and the repo's plugin dir is unchanged. A second
// run changes nothing.
func TestGeminiTarget_LinksPluginAndRetiresOldDir(t *testing.T) {
	for _, mode := range []Mode{ModeCopy, ModeSymlink} {
		t.Run(modeName(mode), func(t *testing.T) {
			tg, home := newGeminiFixture(t)
			plugins := pluginsDir(home)
			repoBefore := snapshotTree(t, repoPluginDir(tg))
			agentsBefore := snapshotTree(t, filepath.Join(tg.ConfigDir, "shared_config", ".agents"))

			_, out := runSync(t, tg, mode, "take-remote")

			assertPluginLinked(t, tg, home)
			assert.Equal(t, []string{"datadog", "melvin"}, dirNames(t, plugins))
			assertNoBkpUnder(t, plugins)
			for rel, body := range oldPluginFiles {
				assertFile(t, filepath.Join(stateBackup(t, tg, "melvin-dev-kit"), filepath.FromSlash(rel)), body)
			}
			assert.Contains(t, out, "gemini: backed up "+oldPluginDir(home)+" to "+stateBackup(t, tg, "melvin-dev-kit"))
			assertFile(t, filepath.Join(plugins, "datadog", "plugin.json"), "{\"name\": \"datadog\"}\n")
			_, err := os.Lstat(filepath.Join(plugins, "melvin", "skills"))
			require.ErrorIs(t, err, fs.ErrNotExist, "the plugin carries no skills")
			link, err := os.Readlink(filepath.Join(home, ".agents", "skills", "fix-pr"))
			require.NoError(t, err)
			assert.Equal(t, filepath.Join(tg.ConfigDir, "shared_config", ".agents", "skills", "fix-pr"), link)
			assert.Equal(t, repoBefore, snapshotTree(t, repoPluginDir(tg)), "the sync must not write inside the plugin dir")
			assert.Equal(t, agentsBefore, snapshotTree(t, filepath.Join(tg.ConfigDir, "shared_config", ".agents")))

			homeBefore := snapshotTree(t, home)
			backupsBefore := countFiles(t, filepath.Join(tg.StateDir, "backup"))
			_, out = runSync(t, tg, mode, "take-remote")
			assert.NotContains(t, out, "backed up")
			assert.NotContains(t, out, "retired")
			assert.Equal(t, homeBefore, snapshotTree(t, home))
			assert.Equal(t, backupsBefore, countFiles(t, filepath.Join(tg.StateDir, "backup")))
		})
	}
}

// TestGeminiTarget_DryRunChangesNothing runs a dry-run sync in both
// modes over the same home. The output names the plugin link and the
// move of melvin-dev-kit, and neither the home nor the state dir
// changes.
func TestGeminiTarget_DryRunChangesNothing(t *testing.T) {
	for _, mode := range []Mode{ModeCopy, ModeSymlink} {
		t.Run(modeName(mode), func(t *testing.T) {
			tg, home := newGeminiFixture(t)
			homeBefore := snapshotTree(t, home)
			repoBefore := snapshotTree(t, filepath.Join(tg.ConfigDir, "shared_config"))

			out := dryRunSync(t, tg, mode)

			assert.Contains(t, out, oldPluginDir(home))
			assert.Contains(t, out, "would move to "+filepath.Join(tg.StateDir, "backup"))
			assert.Contains(t, out, filepath.Join(pluginsDir(home), "melvin"))
			assert.Equal(t, homeBefore, snapshotTree(t, home))
			assert.Equal(t, repoBefore, snapshotTree(t, filepath.Join(tg.ConfigDir, "shared_config")))
		})
	}
}

// TestGeminiTarget_RetiredLinkIntoRepoRemoved makes melvin-dev-kit a
// link into the repo, as an earlier whole-dir link would leave. The
// sync removes the link with no backup, in both modes, and a dry run
// only reports it.
func TestGeminiTarget_RetiredLinkIntoRepoRemoved(t *testing.T) {
	for _, mode := range []Mode{ModeCopy, ModeSymlink} {
		t.Run(modeName(mode), func(t *testing.T) {
			tg, home := newGeminiFixture(t)
			old := oldPluginDir(home)
			require.NoError(t, os.RemoveAll(old))
			to := filepath.Join(tg.ConfigDir, "shared_config", ".gemini")
			require.NoError(t, os.Symlink(to, old))

			out := dryRunSync(t, tg, mode)
			assert.Contains(t, out, "would remove retired link to "+to)
			_, err := os.Lstat(old)
			require.NoError(t, err, "a dry run keeps the link")

			_, out = runSync(t, tg, mode, "take-remote")

			assert.Contains(t, out, "gemini: removed retired link "+old+" -> "+to)
			assert.Equal(t, []string{"datadog", "melvin"}, dirNames(t, pluginsDir(home)))
			assertPluginLinked(t, tg, home)
			_, err = os.Stat(filepath.Join(tg.StateDir, "backup"))
			assert.ErrorIs(t, err, fs.ErrNotExist, "nothing was backed up")
		})
	}
}

// TestGeminiTarget_PluginPathCollisionMovedAside puts something other
// than the right link at plugins/melvin: a real dir, a file, a link
// into another place in the repo, and a link to a tree outside the
// repo. Each is moved to the state-dir backup and replaced by the
// link, in both modes, except the repo link, which is replaced with no
// backup. The outside tree is not changed.
func TestGeminiTarget_PluginPathCollisionMovedAside(t *testing.T) {
	type collision struct {
		name   string
		make   func(t *testing.T, tg Target, path string) (outside string)
		backup bool
	}
	cases := []collision{
		{"real dir", func(t *testing.T, _ Target, path string) string {
			t.Helper()
			writeFiles(t, path, map[string]string{"plugin.json": "mine\n"})
			return ""
		}, true},
		{"file", func(t *testing.T, _ Target, path string) string {
			t.Helper()
			writeFiles(t, filepath.Dir(path), map[string]string{filepath.Base(path): "mine\n"})
			return ""
		}, true},
		{"link into the repo", func(t *testing.T, tg Target, path string) string {
			t.Helper()
			require.NoError(t, os.Symlink(filepath.Join(tg.ConfigDir, "shared_config", ".gemini"), path))
			return ""
		}, false},
		{"link outside the repo", func(t *testing.T, tg Target, path string) string {
			t.Helper()
			outside := filepath.Join(filepath.Dir(tg.ConfigDir), "outside")
			writeFiles(t, outside, map[string]string{"plugin.json": "theirs\n"})
			require.NoError(t, os.Symlink(outside, path))
			return outside
		}, true},
	}
	for _, c := range cases {
		for _, mode := range []Mode{ModeCopy, ModeSymlink} {
			t.Run(c.name+"/"+modeName(mode), func(t *testing.T) {
				tg, home := newGeminiFixture(t)
				path := filepath.Join(pluginsDir(home), "melvin")
				outside := c.make(t, tg, path)
				outsideBefore := ""
				if outside != "" {
					outsideBefore = snapshotTree(t, outside)
				}

				_, out := runSync(t, tg, mode, "take-remote")

				assertPluginLinked(t, tg, home)
				assertNoBkpUnder(t, pluginsDir(home))
				if c.backup {
					assert.Contains(t, out, "gemini: backed up "+path+" to "+stateBackup(t, tg, "melvin"))
				} else {
					assert.NotContains(t, out, "backed up "+path+" to")
				}
				if outside != "" {
					assert.Equal(t, outsideBefore, snapshotTree(t, outside), "the outside tree must not change")
				}
			})
		}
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

// syncErrDry is syncErr with DryRun set and a reporter that prints.
func syncErrDry(t *testing.T, tg Target, mode Mode) (string, error) {
	t.Helper()
	var buf bytes.Buffer
	reporter := dryrun.NewReporter(&buf)
	_, err := Sync(context.Background(), tg, Options{
		Out:      &buf,
		Prompter: prompt.NewPrompter(state.PathsFor(tg), strings.NewReader(""), &buf, "skip", true, reporter),
		NewGit:   nil,
		Reporter: reporter,
		Mode:     mode,
		DryRun:   true,
	})
	return buf.String(), err
}

// TestGeminiTarget_RefusesMovingProtectedEntries puts a protected file
// deep inside a dir the sync would move whole, the retired
// melvin-dev-kit or a real dir at plugins/melvin. Every run, in both
// modes and as a dry run, fails with ErrProtectedPath naming the file
// under $HOME, and nothing is moved, linked or backed up.
func TestGeminiTarget_RefusesMovingProtectedEntries(t *testing.T) {
	type moveCase struct {
		name string
		rel  string // the protected file, under plugins/
	}
	cases := []moveCase{
		{"retired dir, mcp_config.json", "melvin-dev-kit/skills/x/mcp_config.json"},
		{"retired dir, auth.json", "melvin-dev-kit/auth.json"},
		{"retired dir, credentials", "melvin-dev-kit/hooks/deep/.credentials.json"},
		{"collision dir, oauth tokens", "melvin/a/b/mcp_oauth_tokens.json.bak"},
	}
	for _, c := range cases {
		for _, mode := range []Mode{ModeCopy, ModeSymlink} {
			for _, dry := range []bool{false, true} {
				t.Run(c.name+"/"+modeName(mode)+map[bool]string{false: "", true: "/dry"}[dry], func(t *testing.T) {
					tg, home := newGeminiFixture(t)
					writeProtected(t, filepath.Join(pluginsDir(home), filepath.FromSlash(c.rel)), "not-a-real-secret\n")
					before := snapshotTree(t, home)

					run := syncErr
					if dry {
						run = syncErrDry
					}
					_, err := run(t, tg, mode)

					require.ErrorIs(t, err, ErrProtectedPath)
					assert.Contains(t, err.Error(), ".gemini/config/plugins/"+c.rel)
					assert.Equal(t, before, snapshotTree(t, home), "nothing may move")
					_, statErr := os.Stat(filepath.Join(tg.StateDir, "backup"))
					assert.ErrorIs(t, statErr, fs.ErrNotExist, "nothing was backed up")
				})
			}
		}
	}
}

// TestCheckTreeProtected_CollisionPathDirect runs linkItem itself, the
// way InstallSymlinks reaches it without Sync's preflight, over a real
// plugins/melvin dir holding a protected file. It refuses, and the dir
// stays.
func TestCheckTreeProtected_CollisionPathDirect(t *testing.T) {
	tg, home := newGeminiFixture(t)
	secret := filepath.Join(pluginsDir(home), "melvin", "x", "auth.json")
	writeProtected(t, secret, "not-a-real-secret\n")
	var buf bytes.Buffer
	err := InstallSymlinks(context.Background(), state.PathsFor(tg), &buf, symlinkfs.InstallOpts{
		DryRun:   false,
		Reporter: dryrun.NewNullReporter(),
		Replace:  false,
	})
	require.ErrorIs(t, err, ErrProtectedPath)
	assertUntouched(t, secret, "not-a-real-secret\n")
}
