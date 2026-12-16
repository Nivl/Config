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

// newRemovedTreeFixture builds a config repo whose first commit, sha1,
// holds the legacy tree (shared_config/.claude) naming its own hooks, and
// whose second commit removes that tree. The new layout at HEAD names
// the hooks under claude_new.
func newRemovedTreeFixture(t *testing.T) (config, home, sha1 string) {
	t.Helper()
	tmp := t.TempDir()
	config = filepath.Join(tmp, "config")
	home = filepath.Join(tmp, "home")
	legacy := map[string]string{
		"settings.json":         legacyHookSettings(".claude/hooks"),
		"CLAUDE.md":             "claude\n",
		"AGENTS.md":             "agents\n",
		"skills/alpha/SKILL.md": "alpha\n",
		"workflows/w1.js":       "w1\n",
		"agents/reviewer.md":    "reviewer\n",
		"commands/c1.md":        "c1\n",
	}
	writeFiles(t, config, map[string]string{".githooks/pre-commit": "#!/bin/sh\nexit 0\n"})
	for rel, content := range legacy {
		writeFiles(t, config, map[string]string{"shared_config/.claude/" + rel: content})
	}
	commitAll(t, config)
	sha1 = headSHA(t, config)
	require.NoError(t, os.RemoveAll(filepath.Join(config, "shared_config", ".claude")))
	legacy["settings.json"] = legacyHookSettings("claude_new/hooks")
	for rel, content := range legacy {
		writeFiles(t, config, map[string]string{newLayoutPath(rel): content})
	}
	commitAll(t, config)
	return config, home, sha1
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
// claude_new hooks and not the removed legacy ones.
func assertHomeOnNewHooks(t *testing.T, home string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	require.NoError(t, err, "settings.json must resolve after the sync")
	assert.Contains(t, string(got), "shared_config/claude_new/hooks/deny-git-init-in-repo.py")
	assert.NotContains(t, string(got), "shared_config/.claude/hooks")
}

// TestClaudeTarget_SymlinkHomeAfterTreeRemoval covers a personal machine
// that pulled the removal of shared_config/.claude before syncing. Every
// curated item in ~/.claude is still a link into the removed tree, so
// each one dangles. The sync must point them at the new layout.
func TestClaudeTarget_SymlinkHomeAfterTreeRemoval(t *testing.T) {
	config, home, _ := newRemovedTreeFixture(t)
	claude := filepath.Join(home, ".claude")
	require.NoError(t, os.MkdirAll(claude, 0o755))
	oldRoot := filepath.Join(config, "shared_config", ".claude")
	for _, name := range []string{"settings.json", "CLAUDE.md", "AGENTS.md", "agents", "commands", "skills", "workflows"} {
		require.NoError(t, os.Symlink(filepath.Join(oldRoot, name), filepath.Join(claude, name)))
	}
	_, err := os.Stat(filepath.Join(claude, "settings.json"))
	require.ErrorIs(t, err, os.ErrNotExist, "the fixture link must dangle")

	syncRemovedTree(t, config, home, ModeSymlink)

	link, err := os.Readlink(filepath.Join(claude, "settings.json"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(config, "shared_config", "claude_new", "settings.json"), link)
	assertHomeOnNewHooks(t, home)
	assertFile(t, filepath.Join(claude, "skills", "alpha", "SKILL.md"), "alpha\n")
	assertFile(t, filepath.Join(claude, "CLAUDE.md"), "claude\n")
}

// TestClaudeTarget_CopyHomeAfterTreeRemoval covers a copy-mode machine
// that pulled the removal before syncing. Its home settings.json is the
// legacy copy, naming hooks under shared_config/.claude/hooks, and its
// only state is the legacy last-sync-commit. The legacy base makes the
// new hook paths a clean take-remote, with no prompt.
func TestClaudeTarget_CopyHomeAfterTreeRemoval(t *testing.T) {
	config, home, sha1 := newRemovedTreeFixture(t)
	legacyState := state.PathsFor(ClaudeTarget(config, home)).LegacyLastSyncFile
	writeFiles(t, filepath.Dir(legacyState), map[string]string{filepath.Base(legacyState): sha1 + "\n"})
	writeFiles(t, filepath.Join(home, ".claude"), map[string]string{
		"settings.json": legacyHookSettings(".claude/hooks"),
		"CLAUDE.md":     "claude\n",
	})

	syncRemovedTree(t, config, home, ModeCopy)

	assertHomeOnNewHooks(t, home)
	assertFile(t, filepath.Join(home, ".claude", "skills", "alpha", "SKILL.md"), "alpha\n")
}
