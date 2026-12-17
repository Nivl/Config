package sync

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/claude/sync/prompt/prompttest"
	"github.com/Nivl/config/internal/claude/sync/state"
	"github.com/Nivl/config/internal/dryrun"
)

// legacyHookSettings is a settings.json whose one hook lives under the
// given hooks dir, in the $HOME form the committed files use.
func legacyHookSettings(hooksDir string) string {
	return `{"hooks":{"PreToolUse":[{"hooks":[{"command":"$HOME/.melvin/config/shared_config/` +
		hooksDir + `/deny-git-init-in-repo.py","type":"command"}],"matcher":"Bash"}]}}` + "\n"
}

// oldRootFiles are the Claude items, keyed by their path under the
// tree that holds them.
func oldRootFiles(hooksDir string) map[string]string {
	return map[string]string{
		"settings.json":         legacyHookSettings(hooksDir),
		"CLAUDE.md":             "claude\n",
		"AGENTS.md":             "agents\n",
		"workflows/w1.js":       "w1\n",
		"agents/reviewer.md":    "reviewer\n",
		"commands/c1.md":        "c1\n",
		"skills/alpha/SKILL.md": "alpha\n",
	}
}

// newRenamedTreeFixture builds a config repo of three commits. sha0
// holds the pre-migration tree at shared_config/.claude. sha1 adds the
// shared layout under shared_config/claude_new while the old tree is
// still there. HEAD removes both and puts the shared layout at
// shared_config/.claude, naming its hooks there. The old tree named its
// hooks under the same dir, so a base read at sha1 from the HEAD path
// gets the old tree's settings, which match HEAD's hook paths.
func newRenamedTreeFixture(t *testing.T) (config, home, sha0, sha1 string) {
	t.Helper()
	tmp := t.TempDir()
	config = filepath.Join(tmp, "config")
	home = filepath.Join(tmp, "home")
	writeFiles(t, config, map[string]string{".githooks/pre-commit": "#!/bin/sh\nexit 0\n"})
	for rel, content := range oldRootFiles(".claude/hooks") {
		writeFiles(t, config, map[string]string{"shared_config/.claude/" + rel: content})
	}
	commitAll(t, config)
	sha0 = headSHA(t, config)
	for rel, content := range oldRootFiles("claude_new/hooks") {
		path := "shared_config/claude_new/" + rel
		if newLayoutPath(rel) != "shared_config/.claude/"+rel {
			path = newLayoutPath(rel)
		}
		writeFiles(t, config, map[string]string{path: content})
	}
	commitAll(t, config)
	sha1 = headSHA(t, config)
	require.NoError(t, os.RemoveAll(filepath.Join(config, "shared_config", ".claude")))
	require.NoError(t, os.RemoveAll(filepath.Join(config, "shared_config", "claude_new")))
	for rel, content := range oldRootFiles(".claude/hooks") {
		writeFiles(t, config, map[string]string{newLayoutPath(rel): content})
	}
	commitAll(t, config)
	return config, home, sha0, sha1
}

// syncRemovedTree runs a real Sync of the Claude target with a
// prompter that fails the test on any prompt.
func syncRemovedTree(t *testing.T, config, home string, mode Mode) {
	t.Helper()
	_, err := Sync(context.Background(), ClaudeTarget(config, home), Options{
		Out:      io.Discard,
		Prompter: prompttest.NewFakePrompter(),
		NewGit:   nil,
		Reporter: dryrun.NewNullReporter(),
		Mode:     mode,
		DryRun:   false,
	})
	require.NoError(t, err)
}

// assertHomeOnNewHooks checks that home's settings.json names the
// hooks at their HEAD path and not under claude_new.
func assertHomeOnNewHooks(t *testing.T, home string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	require.NoError(t, err, "settings.json must resolve after the sync")
	assert.Contains(t, string(got), "shared_config/.claude/hooks/deny-git-init-in-repo.py")
	assert.NotContains(t, string(got), "claude_new")
}

// TestClaudeTarget_SymlinkHomeAfterRename covers a personal machine
// that pulled the rename of shared_config/claude_new before syncing.
// Every curated item in ~/.claude is still a link into claude_new, so
// each one dangles. The sync must point them at the new path.
func TestClaudeTarget_SymlinkHomeAfterRename(t *testing.T) {
	config, home, _, _ := newRenamedTreeFixture(t)
	claude := filepath.Join(home, ".claude")
	require.NoError(t, os.MkdirAll(claude, 0o755))
	oldRoot := filepath.Join(config, "shared_config", "claude_new")
	for _, name := range []string{"settings.json", "CLAUDE.md", "AGENTS.md", "agents", "commands", "workflows"} {
		require.NoError(t, os.Symlink(filepath.Join(oldRoot, name), filepath.Join(claude, name)))
	}
	_, err := os.Stat(filepath.Join(claude, "settings.json"))
	require.ErrorIs(t, err, os.ErrNotExist, "the fixture link must dangle")

	syncRemovedTree(t, config, home, ModeSymlink)

	link, err := os.Readlink(filepath.Join(claude, "settings.json"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(config, "shared_config", ".claude", "settings.json"), link)
	assertHomeOnNewHooks(t, home)
	assertFile(t, filepath.Join(claude, "workflows", "w1.js"), "w1\n")
	assertFile(t, filepath.Join(claude, "CLAUDE.md"), "claude\n")
}

// TestClaudeTarget_CopyHomeAfterRename covers a copy-mode machine whose
// last sync ran from claude_new, at a commit that still held the
// pre-migration tree at the HEAD path. Its base must come from
// claude_new, or the home copy's claude_new hook paths read as a local
// edit and are kept.
func TestClaudeTarget_CopyHomeAfterRename(t *testing.T) {
	config, home, _, sha1 := newRenamedTreeFixture(t)
	own := state.PathsFor(ClaudeTarget(config, home)).LastSyncFile
	writeFiles(t, filepath.Dir(own), map[string]string{filepath.Base(own): sha1 + "\n"})
	writeFiles(t, filepath.Join(home, ".claude"), map[string]string{
		"settings.json":      legacyHookSettings("claude_new/hooks"),
		"CLAUDE.md":          "claude\n",
		"agents/reviewer.md": "reviewer\n",
	})

	syncRemovedTree(t, config, home, ModeCopy)

	assertHomeOnNewHooks(t, home)
	assertFile(t, filepath.Join(home, ".claude", "agents", "reviewer.md"), "reviewer\n")
	assertFile(t, filepath.Join(home, ".claude", "skills", "alpha", "SKILL.md"), "alpha\n")
}

// TestClaudeTarget_CopyHomeFromLegacyState covers a copy-mode machine
// whose only state is the pre-migration last-sync-commit. Its home
// settings.json is the old tree's copy, and the legacy base makes the
// sync a clean one, with no prompt.
func TestClaudeTarget_CopyHomeFromLegacyState(t *testing.T) {
	config, home, sha0, _ := newRenamedTreeFixture(t)
	legacyState := state.PathsFor(ClaudeTarget(config, home)).LegacyLastSyncFile
	writeFiles(t, filepath.Dir(legacyState), map[string]string{filepath.Base(legacyState): sha0 + "\n"})
	writeFiles(t, filepath.Join(home, ".claude"), map[string]string{
		"settings.json": legacyHookSettings(".claude/hooks"),
		"CLAUDE.md":     "claude\n",
	})

	syncRemovedTree(t, config, home, ModeCopy)

	assertHomeOnNewHooks(t, home)
	assertFile(t, filepath.Join(home, ".claude", "skills", "alpha", "SKILL.md"), "alpha\n")
}
