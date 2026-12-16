package sync

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

// TestSync_RejectsZeroTarget fails a zero-value Target instead of
// returning a clean empty run.
func TestSync_RejectsZeroTarget(t *testing.T) {
	var out bytes.Buffer
	_, err := Sync(context.Background(), Target{}, Options{ //nolint:exhaustruct // the zero value is the case under test
		Out:      &out,
		Prompter: prompttest.NewFakePrompter(),
		NewGit:   nil,
		Reporter: dryrun.NewNullReporter(),
		Mode:     ModeCopy,
		DryRun:   false,
	})
	require.ErrorIs(t, err, ErrInvalidTarget)
	assert.Empty(t, out.String())
}

// TestSync_GatesOnEachItemRepoDir stops the run when one item's repo
// parent dir is missing, even though the items share no parent and
// RepoDir falls back to ConfigDir.
func TestSync_GatesOnEachItemRepoDir(t *testing.T) {
	tmp := t.TempDir()
	config := filepath.Join(tmp, "config")
	tg := ClaudeLegacyTarget(config, filepath.Join(tmp, "home"))
	tg.Items = []Item{
		{HomeRel: "AGENTS.md", RepoRel: "a/AGENTS.md", LegacyRepoRel: "", Kind: KindFile},
		{HomeRel: "CLAUDE.md", RepoRel: "b/CLAUDE.md", LegacyRepoRel: "", Kind: KindFile},
	}
	writeProtected(t, filepath.Join(config, "a", "AGENTS.md"), "a")
	require.Equal(t, config, state.PathsFor(tg).RepoDir)

	var out bytes.Buffer
	summary, err := Sync(context.Background(), tg, Options{
		Out:      &out,
		Prompter: prompttest.NewFakePrompter(),
		NewGit:   nil,
		Reporter: dryrun.NewNullReporter(),
		Mode:     ModeCopy,
		DryRun:   false,
	})
	require.NoError(t, err)
	assert.False(t, summary.HadSkips)
	assert.Equal(t, "claude_setup: "+filepath.Join(config, "b")+" does not exist, skipping\n", out.String())
	_, err = os.Lstat(tg.HomeDir)
	assert.True(t, os.IsNotExist(err), "a gated run creates no home dir")
}

// TestLinkDirEntries_SkipsProtectedEntry checks the linked-dir site. A
// protected name on both sides, only in the repo, or only at home is
// skipped with one line each, the run goes on, and the home files keep
// their bytes and mtime.
func TestLinkDirEntries_SkipsProtectedEntry(t *testing.T) {
	p := state.PathsFor(protectedTarget(t))
	skillsRepo := filepath.Join(p.RepoDir, "skills")
	skillsHome := filepath.Join(p.HomeDir, "skills")
	writeProtected(t, filepath.Join(skillsRepo, "auth.json"), "repo")
	both := filepath.Join(skillsHome, "auth.json")
	writeProtected(t, both, "secret")
	writeProtected(t, filepath.Join(skillsRepo, "MCP_Config.json"), "repo only")
	homeOnly := filepath.Join(skillsHome, ".Credentials.json")
	writeProtected(t, homeOnly, "token")
	writeProtected(t, filepath.Join(skillsRepo, "fine", "SKILL.md"), "fine")

	var out bytes.Buffer
	err := LinkDirEntries(p, "skills", &out, symlinkfs.InstallOpts{
		DryRun:   false,
		Reporter: dryrun.NewNullReporter(),
	})
	require.NoError(t, err)

	assertUntouched(t, both, "secret")
	assertUntouched(t, homeOnly, "token")
	_, err = os.Lstat(filepath.Join(skillsHome, "MCP_Config.json"))
	assert.True(t, os.IsNotExist(err), "a repo-only protected entry is not linked")
	link, err := os.Readlink(filepath.Join(skillsHome, "fine"))
	require.NoError(t, err, "the unprotected entry is still linked")
	assert.Equal(t, filepath.Join(skillsRepo, "fine"), link)

	got := out.String()
	assert.Equal(t, 1, strings.Count(got, "claude: skipped protected skills/auth.json\n"), got)
	assert.Contains(t, got, "claude: skipped protected skills/MCP_Config.json\n")
	assert.Contains(t, got, "claude: skipped protected skills/.Credentials.json\n")
}

// TestSync_SkipsProtectedInMergedDir checks the merged-dir site through
// a full copy-mode run with real git. A home-only and a repo-only
// protected file inside agents/ are skipped with a line each, and the
// rest of the dir still merges.
func TestSync_SkipsProtectedInMergedDir(t *testing.T) {
	tg := protectedTarget(t)
	p := state.PathsFor(tg)
	writeProtected(t, filepath.Join(p.RepoDir, "agents", "MCP_Config.json"), "repo only")
	writeProtected(t, filepath.Join(p.RepoDir, "agents", "ok.md"), "ok")
	commitAll(t, tg.ConfigDir)
	homeOnly := filepath.Join(p.HomeDir, "agents", "nested", "mcp_config.json")
	writeProtected(t, homeOnly, "secret")

	var out bytes.Buffer
	summary, err := Sync(context.Background(), tg, Options{
		Out:      &out,
		Prompter: prompttest.NewFakePrompter(),
		NewGit:   nil,
		Reporter: dryrun.NewNullReporter(),
		Mode:     ModeCopy,
		DryRun:   false,
	})
	require.NoError(t, err)
	assert.False(t, summary.HadSkips)

	assertUntouched(t, homeOnly, "secret")
	_, err = os.Lstat(filepath.Join(p.HomeDir, "agents", "MCP_Config.json"))
	assert.True(t, os.IsNotExist(err), "a repo-only protected file is not copied")
	ok, err := os.ReadFile(filepath.Join(p.HomeDir, "agents", "ok.md"))
	require.NoError(t, err)
	assert.Equal(t, "ok", string(ok))
	assert.Contains(t, out.String(), "claude: skipped protected agents/MCP_Config.json\n")
	assert.Contains(t, out.String(), "claude: skipped protected agents/nested/mcp_config.json\n")
}

// TestMergeDir_ReportsProtectedAsSkipped checks that MergeDir hands a
// protected rel back in Skipped and never passes it to MergeFile, even
// when only the base lists it.
func TestMergeDir_ReportsProtectedAsSkipped(t *testing.T) {
	p := state.PathsFor(protectedTarget(t))
	require.NoError(t, os.MkdirAll(filepath.Join(p.RepoDir, "agents"), 0o755))
	home := filepath.Join(p.HomeDir, "agents", "nested", "mcp_config.json")
	writeProtected(t, home, "secret")

	git := statetest.NewFakeGit()
	git.On("ListTree", mock.Anything, mock.Anything).Return([]string{"nested/mcp_config.json", "old/.credentials"}, nil)

	r, err := files.MergeDir(context.Background(), p, git, "agents", files.Options{
		Prompter: prompttest.NewFakePrompter(),
		Reporter: dryrun.NewNullReporter(),
		DryRun:   false,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"agents/nested/mcp_config.json", "agents/old/.credentials"}, r.Skipped)
	assert.Empty(t, r.Files)
	assertUntouched(t, home, "secret")
}

// commitAll makes dir a git repo, if it is not one yet, and commits
// everything in it with a fixed identity.
func commitAll(t *testing.T, dir string) {
	t.Helper()
	run := func(args ...string) {
		t.Helper()
		full := append([]string{
			"-C", dir,
			"-c", "user.name=test", "-c", "user.email=test@example.invalid",
			"-c", "commit.gpgsign=false", "-c", "init.defaultBranch=main",
		}, args...)
		out, err := exec.CommandContext(context.Background(), "git", full...).CombinedOutput()
		require.NoError(t, err, "git %v: %s", args, out)
	}
	require.NoError(t, os.MkdirAll(dir, 0o755))
	run("init", "-q")
	run("add", "-A")
	run("commit", "-q", "--allow-empty", "-m", "fixture")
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
