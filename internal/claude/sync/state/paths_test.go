package state

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Nivl/config/internal/agents/sync/target"
)

// testPaths returns the Paths of the Claude target with every item's
// repo copy under shared_config/claude_new, so RepoDir is that one dir.
// statetest.FlatPaths builds the same Paths for tests outside this
// package, which cannot import statetest here.
func testPaths(configDir, homeDir string) Paths {
	t := target.Claude(configDir, homeDir)
	for i := range t.Items {
		t.Items[i].RepoRel = "shared_config/claude_new/" + t.Items[i].HomeRel
	}
	return PathsFor(t)
}

// TestPathsFor_Claude verifies the paths derived from the Claude
// target, including the old state dir a first sync reads its base
// SHA from.
func TestPathsFor_Claude(t *testing.T) {
	p := PathsFor(target.Claude("/home/u/.melvin/config", "/home/u"))
	assert.Equal(t, "/home/u/.melvin/config", p.ConfigDir)
	assert.Equal(t, "/home/u/.melvin/config", p.RepoDir, "the items share no parent dir")
	assert.Equal(t, "/home/u/.claude", p.HomeDir)
	assert.Equal(t, "/home/u/.melvin/config/shared_config/.sync-state/claude", p.StateDir)
	assert.Equal(t, "/home/u/.melvin/config/shared_config/.sync-state/claude/last-sync-commit", p.LastSyncFile)
	assert.Equal(t, "/home/u/.melvin/config/shared_config/.sync-state/claude/decisions.json", p.DecisionsFile)
	assert.Equal(t, "/home/u/.melvin/config/shared_config/.claude/.sync-state/last-sync-commit", p.LegacyLastSyncFile)
	assert.Equal(t, "shared_config/.agents/skills/x", p.RepoRelPath("skills/x"))
	legacy, ok := p.LegacyRepoRelPath("agents/a.md")
	assert.True(t, ok)
	assert.Equal(t, "shared_config/.claude/agents/a.md", legacy)
}
