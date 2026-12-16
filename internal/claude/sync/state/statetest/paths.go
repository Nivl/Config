package statetest

import (
	"github.com/Nivl/config/internal/agents/sync/target"
	"github.com/Nivl/config/internal/claude/sync/state"
)

// FlatRepoRel is the repo dir FlatPaths puts every item under.
const FlatRepoRel = "shared_config/claude_new"

// FlatPaths returns the Paths of the Claude target with every item's
// repo copy moved to FlatRepoRel/<HomeRel>. The items then share one
// parent, so RepoDir is that dir and a test can place a repo file at
// RepoDir/<rel>. The real target keeps its skills under
// shared_config/.agents, which makes RepoDir the repo root.
func FlatPaths(configDir, homeDir string) state.Paths {
	t := target.Claude(configDir, homeDir)
	for i := range t.Items {
		t.Items[i].RepoRel = FlatRepoRel + "/" + t.Items[i].HomeRel
	}
	return state.PathsFor(t)
}
