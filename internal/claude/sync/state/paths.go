// Package state owns a sync target's state dir: paths, the
// last-sync-commit anchor SHA, the decisions cache, backups, and the
// git interactions that resolve "what was in the repo at <rel> at the
// last successful sync." All I/O lives here.
package state

import (
	"path"
	"path/filepath"

	"github.com/Nivl/config/internal/agents/sync/target"
)

// Paths bundles the locations the sync engine reads/writes.
// Constructed once by NewPaths or PathsFor.
type Paths struct {
	// ConfigDir is the root of the config repo (typically ~/.melvin/config).
	// It's the git repo's top-level directory; precommit-hook install
	// and `git -C` calls work off it.
	ConfigDir string
	// RepoDir is the directory holding every item of the target, e.g.
	// <ConfigDir>/shared_config/.claude. It is the source of truth (the
	// "remote" side).
	RepoDir string
	// HomeDir is the target's home dir, e.g. $HOME/.claude. It is what
	// the agent actually reads (the "local" side).
	HomeDir string
	// StateDir is the target's gitignored bookkeeping dir.
	StateDir string
	// LastSyncFile is <StateDir>/last-sync-commit — anchor SHA for 3-way merge base.
	LastSyncFile string
	// DecisionsFile is <StateDir>/decisions.json — remembered choices.
	DecisionsFile string
	// LegacyLastSyncFile is <Target.LegacyStateDir>/last-sync-commit,
	// or "" when the target has no legacy state dir. Git reads it only
	// when LastSyncFile holds no SHA.
	LegacyLastSyncFile string
	// Target is the sync target these paths were derived from. Its
	// items map a home-relative path to its place in the repo.
	Target target.Target
}

// NewPaths builds the Paths of the legacy Claude target from the
// config dir (typically ~/.melvin/config) and the home dir (typically
// $HOME). No directories are created — that's EnsureStateDir's job.
func NewPaths(configDir, homeDir string) Paths {
	return PathsFor(target.ClaudeLegacy(configDir, homeDir))
}

// PathsFor derives the Paths of t. RepoDir is the parent dir its
// items share, or ConfigDir when they do not share one.
func PathsFor(t target.Target) Paths {
	legacy := ""
	if t.LegacyStateDir != "" {
		legacy = filepath.Join(t.LegacyStateDir, "last-sync-commit")
	}
	return Paths{
		Target:             t,
		ConfigDir:          t.ConfigDir,
		RepoDir:            filepath.Join(t.ConfigDir, filepath.FromSlash(commonRepoParent(t.Items))),
		HomeDir:            t.HomeDir,
		StateDir:           t.StateDir,
		LastSyncFile:       filepath.Join(t.StateDir, "last-sync-commit"),
		DecisionsFile:      filepath.Join(t.StateDir, "decisions.json"),
		LegacyLastSyncFile: legacy,
	}
}

// LegacyRepoRelPath maps rel, a slash-separated path under HomeDir, to
// its slash-separated path under ConfigDir before its item moved. ok
// is false when no item owns rel or the item has no LegacyRepoRel.
func (p Paths) LegacyRepoRelPath(rel string) (string, bool) {
	item, rest, ok := p.Target.ItemFor(rel)
	if !ok || item.LegacyRepoRel == "" {
		return "", false
	}
	if rest == "" {
		return item.LegacyRepoRel, true
	}
	return item.LegacyRepoRel + "/" + rest, true
}

// commonRepoParent returns the slash-separated parent dir every item's
// RepoRel shares, or "" when there are no items or they differ.
func commonRepoParent(items []target.Item) string {
	if len(items) == 0 {
		return ""
	}
	parent := path.Dir(items[0].RepoRel)
	for _, it := range items[1:] {
		if path.Dir(it.RepoRel) != parent {
			return ""
		}
	}
	return parent
}

// RepoRelPath maps rel, a slash-separated path under HomeDir, to its
// slash-separated path under ConfigDir, through the item that owns it.
// A rel no item owns is placed under RepoDir.
func (p Paths) RepoRelPath(rel string) string {
	if item, rest, ok := p.Target.ItemFor(rel); ok {
		if rest == "" {
			return item.RepoRel
		}
		return item.RepoRel + "/" + rest
	}
	repoDirRel, err := filepath.Rel(p.ConfigDir, p.RepoDir)
	if err != nil || repoDirRel == "." {
		return rel
	}
	return filepath.ToSlash(repoDirRel) + "/" + rel
}

// HomePath is the absolute path of rel under HomeDir.
func (p Paths) HomePath(rel string) string {
	return filepath.Join(p.HomeDir, filepath.FromSlash(rel))
}

// RepoPath is the absolute path of rel's repo copy.
func (p Paths) RepoPath(rel string) string {
	return filepath.Join(p.ConfigDir, filepath.FromSlash(p.RepoRelPath(rel)))
}
