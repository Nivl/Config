package sync

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/claude/sync/files"
	"github.com/Nivl/config/internal/claude/sync/prompt/prompttest"
	"github.com/Nivl/config/internal/claude/sync/state"
	"github.com/Nivl/config/internal/claude/sync/state/statetest"
	"github.com/Nivl/config/internal/dryrun"
	"github.com/Nivl/config/internal/symlinkfs"
)

// TestClaudeLegacyTarget_MatchesCuratedItems pins the legacy target to
// the curated set the sync has always used: settings.json, the two
// top-level files, the linked dirs and the merged dirs, each under
// shared_config/.claude.
func TestClaudeLegacyTarget_MatchesCuratedItems(t *testing.T) {
	tg := ClaudeLegacyTarget("/home/u/.melvin/config", "/home/u")
	want := []Item{
		{HomeRel: "settings.json", RepoRel: "shared_config/.claude/settings.json", LegacyRepoRel: "", Kind: KindSettings},
		{HomeRel: "CLAUDE.md", RepoRel: "shared_config/.claude/CLAUDE.md", LegacyRepoRel: "", Kind: KindFile},
		{HomeRel: "AGENTS.md", RepoRel: "shared_config/.claude/AGENTS.md", LegacyRepoRel: "", Kind: KindFile},
		{HomeRel: "skills", RepoRel: "shared_config/.claude/skills", LegacyRepoRel: "", Kind: KindLinkedDir},
		{HomeRel: "workflows", RepoRel: "shared_config/.claude/workflows", LegacyRepoRel: "", Kind: KindLinkedDir},
		{HomeRel: "agents", RepoRel: "shared_config/.claude/agents", LegacyRepoRel: "", Kind: KindMergedDir},
		{HomeRel: "commands", RepoRel: "shared_config/.claude/commands", LegacyRepoRel: "", Kind: KindMergedDir},
	}
	assert.Equal(t, want, tg.Items)
	assert.Equal(t, "claude", tg.Name)
	assert.Equal(t, "/home/u/.melvin/config", tg.ConfigDir)
	assert.Equal(t, "/home/u/.claude", tg.HomeDir)
	assert.Equal(t, "/home/u/.melvin/config/shared_config/.claude/.sync-state", tg.StateDir)

	p := state.PathsFor(tg)
	assert.Equal(t, state.NewPaths("/home/u/.melvin/config", "/home/u"), p)
	assert.Equal(t, "/home/u/.melvin/config/shared_config/.claude", p.RepoDir)
}

// fixedTime is the mtime the protected-path tests stamp on a file, so a
// rewrite in the same second still shows up as a change.
var fixedTime = time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)

// writeProtected writes body at path with a fixed mtime.
func writeProtected(t *testing.T, path, body string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	require.NoError(t, os.Chtimes(path, fixedTime, fixedTime))
}

// assertUntouched checks that path still holds body with the fixed
// mtime, and that no backup sibling was made.
func assertUntouched(t *testing.T, path, body string) {
	t.Helper()
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, body, string(got))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.True(t, info.ModTime().Equal(fixedTime), "mtime changed: %s", info.ModTime())
	backups, err := filepath.Glob(path + ".*.bkp")
	require.NoError(t, err)
	assert.Empty(t, backups)
}

// protectedTarget is a legacy-shaped target rooted in a temp dir, with
// an extra file item.
func protectedTarget(t *testing.T, extra ...Item) Target {
	t.Helper()
	tmp := t.TempDir()
	tg := ClaudeLegacyTarget(filepath.Join(tmp, "config"), filepath.Join(tmp, "home"))
	tg.Items = append(tg.Items, extra...)
	return tg
}

// TestSync_RefusesProtectedPath checks the item site: an item whose
// home path is auth.json fails the run in both modes, and the file is
// left as it was.
func TestSync_RefusesProtectedPath(t *testing.T) {
	for _, mode := range []Mode{ModeCopy, ModeSymlink} {
		tg := protectedTarget(t, Item{HomeRel: "auth.json", RepoRel: "shared_config/.claude/auth.json", LegacyRepoRel: "", Kind: KindFile})
		home := filepath.Join(tg.HomeDir, "auth.json")
		writeProtected(t, home, "secret")
		writeProtected(t, filepath.Join(tg.ConfigDir, "shared_config", ".claude", "auth.json"), "repo")

		_, err := Sync(context.Background(), tg, Options{
			Out:      &bytes.Buffer{},
			Prompter: prompttest.NewFakePrompter(),
			NewGit:   func(state.Paths) state.Git { return statetest.NewFakeGit() },
			Reporter: dryrun.NewNullReporter(),
			Mode:     mode,
			DryRun:   false,
		})
		require.ErrorIs(t, err, ErrProtectedPath)
		assertUntouched(t, home, "secret")
	}
}

// TestLinkDirEntries_RefusesProtectedEntry checks the linked-dir site:
// a repo entry named auth.json is refused before the home entry of the
// same name is replaced.
func TestLinkDirEntries_RefusesProtectedEntry(t *testing.T) {
	p := state.PathsFor(protectedTarget(t))
	writeProtected(t, filepath.Join(p.RepoDir, "skills", "auth.json"), "repo")
	home := filepath.Join(p.HomeDir, "skills", "auth.json")
	writeProtected(t, home, "secret")

	err := LinkDirEntries(p, "skills", &bytes.Buffer{}, symlinkfs.InstallOpts{
		DryRun:   false,
		Reporter: dryrun.NewNullReporter(),
	})
	require.ErrorIs(t, err, ErrProtectedPath)
	assertUntouched(t, home, "secret")
}

// TestMergeDir_RefusesProtectedEntry checks the merged-dir site: a home
// file named mcp_config.json inside a merged dir is refused before it
// is read, removed or backed up.
func TestMergeDir_RefusesProtectedEntry(t *testing.T) {
	p := state.PathsFor(protectedTarget(t))
	require.NoError(t, os.MkdirAll(filepath.Join(p.RepoDir, "agents"), 0o755))
	home := filepath.Join(p.HomeDir, "agents", "nested", "mcp_config.json")
	writeProtected(t, home, "secret")

	git := statetest.NewFakeGit()
	git.On("ListTree", mock.Anything, mock.Anything).Return([]string{"nested/mcp_config.json"}, nil)

	_, err := files.MergeDir(context.Background(), p, git, "agents", files.Options{
		Prompter: prompttest.NewFakePrompter(),
		Reporter: dryrun.NewNullReporter(),
		DryRun:   false,
	})
	require.ErrorIs(t, err, ErrProtectedPath)
	assertUntouched(t, home, "secret")
}

// TestLinkDirEntries_PruneSkipsProtectedName checks the prune site: a
// dangling repo-owned link with a protected name is left in place,
// while an unprotected one beside it is pruned.
func TestLinkDirEntries_PruneSkipsProtectedName(t *testing.T) {
	p := state.PathsFor(protectedTarget(t))
	require.NoError(t, os.MkdirAll(filepath.Join(p.RepoDir, "skills"), 0o755))
	skills := filepath.Join(p.HomeDir, "skills")
	require.NoError(t, os.MkdirAll(skills, 0o755))
	protected := filepath.Join(skills, ".credentials.json")
	plain := filepath.Join(skills, "gone")
	require.NoError(t, os.Symlink(filepath.Join(p.RepoDir, "skills", ".credentials.json"), protected))
	require.NoError(t, os.Symlink(filepath.Join(p.RepoDir, "skills", "gone"), plain))
	before, err := os.Lstat(protected)
	require.NoError(t, err)
	linkBefore, err := os.Readlink(protected)
	require.NoError(t, err)

	err = LinkDirEntries(p, "skills", &bytes.Buffer{}, symlinkfs.InstallOpts{
		DryRun:   false,
		Reporter: dryrun.NewNullReporter(),
	})
	require.NoError(t, err)

	after, err := os.Lstat(protected)
	require.NoError(t, err, "a protected link must not be pruned")
	assert.True(t, after.ModTime().Equal(before.ModTime()))
	linkAfter, err := os.Readlink(protected)
	require.NoError(t, err)
	assert.Equal(t, linkBefore, linkAfter)
	_, err = os.Lstat(plain)
	assert.True(t, os.IsNotExist(err), "the unprotected dangling link is still pruned")
}
