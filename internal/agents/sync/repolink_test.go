package sync

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/claude/sync/prompt"
	"github.com/Nivl/config/internal/claude/sync/state"
	"github.com/Nivl/config/internal/dryrun"
)

// snapshotTree renders every entry under root with its mode, mtime,
// bytes or link target, so any move or change inside it shows up.
func snapshotTree(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		line := rel + " " + info.Mode().String() + " " + strconv.FormatInt(info.ModTime().UnixNano(), 10)
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			line += " -> " + link
		case info.Mode().IsRegular():
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			line += " " + strconv.Quote(string(body))
		}
		b.WriteString(line + "\n")
		return nil
	})
	require.NoError(t, err)
	return b.String()
}

// syncErr runs Sync of tg with the production prompter and returns its
// error and output.
func syncErr(t *testing.T, tg Target, mode Mode) (string, error) {
	t.Helper()
	var buf bytes.Buffer
	reporter := dryrun.NewNullReporter()
	_, err := Sync(context.Background(), tg, Options{
		Out:      &buf,
		Prompter: prompt.NewPrompter(state.PathsFor(tg), strings.NewReader(""), &buf, "skip", false, reporter),
		NewGit:   nil,
		Reporter: reporter,
		Mode:     mode,
		DryRun:   false,
	})
	return buf.String(), err
}

// TestSync_RefusesHomeLinkedIntoRepo puts a symlink into the config
// repo at a target's HomeDir or at a parent the sync creates under,
// for Codex, Gemini and the new Claude target, in both modes. Each run
// must fail with ErrHomeLinksIntoRepo naming the link, before the repo
// tree, the .git dir included, changes at all.
func TestSync_RefusesHomeLinkedIntoRepo(t *testing.T) {
	type linkCase struct {
		name    string
		build   func(t *testing.T) (tg Target, home, config string)
		linkRel string // under home
		toRel   string // under config, "" for the repo root
	}
	codex := func(t *testing.T) (Target, string, string) {
		t.Helper()
		tg, home := newCodexFixture(t)
		return tg, home, tg.ConfigDir
	}
	gemini := func(t *testing.T) (Target, string, string) {
		t.Helper()
		tg, home := newGeminiFixture(t)
		return tg, home, tg.ConfigDir
	}
	claude := func(t *testing.T) (Target, string, string) {
		t.Helper()
		config, home, _ := newClaudeFixture(t)
		return ClaudeTarget(config, home), home, config
	}
	cases := []linkCase{
		{"codex home is the repo root", codex, ".codex", ""},
		{"codex rules dir in the repo", codex, ".codex/rules", "shared_config/.codex/rules"},
		{"codex .agents in the repo", codex, ".agents", "shared_config/.agents"},
		{"gemini plugin dir in the repo", gemini, ".gemini/config/plugins/melvin-dev-kit", "shared_config/.gemini"},
		{"gemini plugins parent in the repo", gemini, ".gemini/config/plugins", "shared_config"},
		{"claude home in the repo", claude, ".claude", "shared_config/claude_new"},
	}
	for _, c := range cases {
		for _, mode := range []Mode{ModeCopy, ModeSymlink} {
			t.Run(c.name+"/mode="+strconv.Itoa(int(mode)), func(t *testing.T) {
				tg, home, config := c.build(t)
				link := filepath.Join(home, filepath.FromSlash(c.linkRel))
				require.NoError(t, os.RemoveAll(link))
				require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o755))
				require.NoError(t, os.Symlink(filepath.Join(config, filepath.FromSlash(c.toRel)), link))
				before := snapshotTree(t, config)

				out, err := syncErr(t, tg, mode)

				require.ErrorIs(t, err, ErrHomeLinksIntoRepo)
				assert.Contains(t, err.Error(), link)
				assert.Empty(t, out)
				assert.Equal(t, before, snapshotTree(t, config), "the repo tree must not change")
			})
		}
	}
}

// TestSync_AllowsHomeLinkOutsideRepo checks that a HomeDir symlink to
// a dir outside the repo is followed as before.
func TestSync_AllowsHomeLinkOutsideRepo(t *testing.T) {
	for _, mode := range []Mode{ModeCopy, ModeSymlink} {
		t.Run("mode="+strconv.Itoa(int(mode)), func(t *testing.T) {
			tg, home := newCodexFixture(t)
			elsewhere := filepath.Join(filepath.Dir(home), "elsewhere")
			require.NoError(t, os.MkdirAll(elsewhere, 0o755))
			require.NoError(t, os.MkdirAll(home, 0o755))
			require.NoError(t, os.Symlink(elsewhere, tg.HomeDir))

			_, err := syncErr(t, tg, mode)

			require.NoError(t, err)
			_, err = os.Lstat(filepath.Join(elsewhere, "AGENTS.md"))
			require.NoError(t, err, "the sync writes through a link that leaves the repo")
		})
	}
}

// TestSync_LegacyNotRefusedForRepoLink checks that the legacy target
// keeps its behavior when ~/.claude is a link into the repo. The run
// is a dry run, so nothing is written either way.
func TestSync_LegacyNotRefusedForRepoLink(t *testing.T) {
	config, home, _ := newClaudeFixture(t)
	require.NoError(t, os.MkdirAll(home, 0o755))
	require.NoError(t, os.Symlink(filepath.Join(config, "shared_config", ".claude"), filepath.Join(home, ".claude")))
	tg := ClaudeLegacyTarget(config, home)
	// Only shared_config is compared. InstallPrecommitHook sets the
	// hook source's x bit even in a dry run, which is legacy behavior.
	shared := filepath.Join(config, "shared_config")
	before := snapshotTree(t, shared)

	var buf bytes.Buffer
	reporter := dryrun.NewNullReporter()
	_, err := Sync(context.Background(), tg, Options{
		Out:      &buf,
		Prompter: prompt.NewPrompter(state.PathsFor(tg), strings.NewReader(""), &buf, "skip", true, reporter),
		NewGit:   nil,
		Reporter: reporter,
		Mode:     ModeCopy,
		DryRun:   true,
	})

	require.NoError(t, err)
	assert.Equal(t, before, snapshotTree(t, shared))
}

// TestSync_ProgressLinesNameTarget checks that a target that is not
// legacy prints its own name where the legacy one prints claude_setup,
// and that its state-dir README names it and its items.
func TestSync_ProgressLinesNameTarget(t *testing.T) {
	tg, home := newCodexFixture(t)
	writeFiles(t, filepath.Join(home, ".codex"), map[string]string{"AGENTS.md": "local agents\n"})

	_, out := runSync(t, tg, ModeCopy, "skip")

	assert.Contains(t, out, "codex: leaving last-sync-commit unchanged due to skipped conflicts")
	assert.NotContains(t, out, "claude_setup")
	readme, err := os.ReadFile(filepath.Join(tg.StateDir, "README.md"))
	require.NoError(t, err)
	assert.Contains(t, string(readme), "last successful codex config sync")
	assert.Contains(t, string(readme), "3-way merges of AGENTS.md, rules/melvin.rules.")
	assert.Contains(t, string(readme), "agents/, workflows/, ../.agents/skills/ are symlinked per entry")
	assert.NotContains(t, string(readme), "Claude")
}

// TestTargets_DoNotInstallPermissionGaps checks that no target installs
// a PERMISSION-GAPS.md, which documents the generator and is not
// config.
func TestTargets_DoNotInstallPermissionGaps(t *testing.T) {
	for _, build := range []func(string, string) Target{ClaudeLegacyTarget, ClaudeTarget, CodexTarget, GeminiTarget} {
		tg := build("/c", "/u")
		for _, it := range tg.Items {
			assert.NotContains(t, it.RepoRel, "PERMISSION-GAPS", tg.Name)
		}
	}
}

// TestSync_GateSetsGated checks that a missing item repo dir stops the
// run with Gated set and nothing written to the home dir.
func TestSync_GateSetsGated(t *testing.T) {
	tg, home := newCodexFixture(t)
	require.NoError(t, os.RemoveAll(filepath.Join(tg.ConfigDir, "shared_config", ".agents")))

	var buf bytes.Buffer
	reporter := dryrun.NewNullReporter()
	summary, err := Sync(context.Background(), tg, Options{
		Out:      &buf,
		Prompter: prompt.NewPrompter(state.PathsFor(tg), strings.NewReader(""), &buf, "skip", false, reporter),
		NewGit:   nil,
		Reporter: reporter,
		Mode:     ModeCopy,
		DryRun:   false,
	})

	require.NoError(t, err)
	assert.True(t, summary.Gated)
	assert.Contains(t, buf.String(), "codex: ")
	_, err = os.Lstat(home)
	require.ErrorIs(t, err, os.ErrNotExist)
}

// TestCheckRepoLinkedPaths_DanglingLinkAcrossAliases puts a dangling
// link under home whose target is a missing path inside the repo. The
// repo and the link text name the same dir through different paths,
// one through an alias symlink and one in real form, as /tmp and
// /private/tmp do on macOS. Both directions must be refused.
func TestCheckRepoLinkedPaths_DanglingLinkAcrossAliases(t *testing.T) {
	realRoot, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	alias := filepath.Join(t.TempDir(), "alias")
	require.NoError(t, os.Symlink(realRoot, alias))
	require.NoError(t, os.MkdirAll(filepath.Join(realRoot, "config", "shared_config"), 0o755))
	home := filepath.Join(realRoot, "home")
	require.NoError(t, os.MkdirAll(home, 0o755))

	cases := map[string]struct{ configDir, linkText string }{
		"repo real, link via alias": {
			configDir: filepath.Join(realRoot, "config"),
			linkText:  filepath.Join(alias, "config", "shared_config", "missing", "deeper"),
		},
		"repo via alias, link real": {
			configDir: filepath.Join(alias, "config"),
			linkText:  filepath.Join(realRoot, "config", "shared_config", "missing", "deeper"),
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			link := filepath.Join(home, ".codex")
			require.NoError(t, os.RemoveAll(link))
			require.NoError(t, os.Symlink(c.linkText, link))

			err := CheckRepoLinkedPaths(c.configDir, home, filepath.Join(link, "config.toml"))

			require.ErrorIs(t, err, ErrHomeLinksIntoRepo)
			assert.Contains(t, err.Error(), link)
		})
	}

	t.Run("dangling link outside the repo", func(t *testing.T) {
		link := filepath.Join(home, ".codex")
		require.NoError(t, os.RemoveAll(link))
		require.NoError(t, os.Symlink(filepath.Join(alias, "elsewhere", "missing"), link))
		require.NoError(t, CheckRepoLinkedPaths(filepath.Join(realRoot, "config"), home, filepath.Join(link, "config.toml")))
	})
}

// TestSync_RefusesLinkedHomeOutsideRepo makes a linked dir's home path,
// or the Gemini plugin dir, a symlink to a real tree outside the repo
// holding an entry named like a repo entry, for Codex and Gemini in
// both modes. Each run must fail with ErrHomeLinksOutsideRepo naming
// the link and where it leads, and leave the outside tree unchanged.
func TestSync_RefusesLinkedHomeOutsideRepo(t *testing.T) {
	type linkCase struct {
		name    string
		build   func(t *testing.T) (tg Target, home string)
		linkRel string            // under home
		files   map[string]string // the outside tree
	}
	cases := []linkCase{
		{"codex agents", newCodexFixture, ".codex/agents", map[string]string{"reviewer.toml": "theirs\n"}},
		{"codex workflows", newCodexFixture, ".codex/workflows", map[string]string{"run.mjs": "theirs\n"}},
		{"codex shared skills", newCodexFixture, ".agents/skills", map[string]string{"fix-pr/SKILL.md": "theirs\n"}},
		{"gemini skills", newGeminiFixture, ".gemini/config/plugins/melvin-dev-kit/skills", map[string]string{"fix-pr/SKILL.md": "theirs\n"}},
		{"gemini plugin dir", newGeminiFixture, ".gemini/config/plugins/melvin-dev-kit", map[string]string{"plugin.json": "theirs\n", "skills/x/SKILL.md": "theirs\n"}},
	}
	for _, c := range cases {
		for _, mode := range []Mode{ModeCopy, ModeSymlink} {
			t.Run(c.name+"/mode="+strconv.Itoa(int(mode)), func(t *testing.T) {
				tg, home := c.build(t)
				outside := filepath.Join(filepath.Dir(home), "outside")
				writeFiles(t, outside, c.files)
				link := filepath.Join(home, filepath.FromSlash(c.linkRel))
				require.NoError(t, os.RemoveAll(link))
				require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o755))
				require.NoError(t, os.Symlink(outside, link))
				before := snapshotTree(t, outside)

				out, err := syncErr(t, tg, mode)

				require.ErrorIs(t, err, ErrHomeLinksOutsideRepo)
				assert.Contains(t, err.Error(), link)
				assert.Contains(t, err.Error(), outside)
				assert.Empty(t, out)
				assert.Equal(t, before, snapshotTree(t, outside), "the outside tree must not change")
			})
		}
	}
}

// TestSync_LinkedHomeIntoRepoStillReplaced checks that a linked dir's
// home path that is a symlink into the repo, left by a whole-dir link,
// is still replaced by a real dir rather than refused.
func TestSync_LinkedHomeIntoRepoStillReplaced(t *testing.T) {
	for _, mode := range []Mode{ModeCopy, ModeSymlink} {
		t.Run("mode="+strconv.Itoa(int(mode)), func(t *testing.T) {
			tg, home := newCodexFixture(t)
			link := filepath.Join(home, ".codex", "agents")
			require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o755))
			require.NoError(t, os.Symlink(filepath.Join(tg.ConfigDir, "shared_config", ".codex", "agents"), link))

			_, err := syncErr(t, tg, mode)

			require.NoError(t, err)
			info, err := os.Lstat(link)
			require.NoError(t, err)
			assert.True(t, info.IsDir(), "the whole-dir link is now a real dir")
		})
	}
}
