// Package sync is the config sync engine for every agent target. For
// one Target it runs the settings, file and directory merges (copy
// mode) or installs the per-item symlinks (symlink mode), advances
// last-sync-commit when appropriate, and installs the shared pre-commit
// hook.
package sync

// Summary is what Sync returns.
type Summary struct {
	// HadSkips is true if any sub-merge skipped a conflict. The
	// orchestrator MUST NOT advance last-sync-commit when this is true.
	HadSkips bool
	// Gated is true when an activation gate stopped the run before any
	// write: git is not on PATH, or an item's repo dir is missing.
	// Callers skip the writes that follow a sync when it is set.
	Gated bool
}
