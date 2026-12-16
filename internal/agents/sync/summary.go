// Package sync is the config sync engine for every agent target. For
// one Target it runs the settings, file and directory merges (copy
// mode) or installs the per-item symlinks (symlink mode), advances
// last-sync-commit when appropriate, and installs the shared pre-commit
// hook.
package sync

// Summary is what Sync returns. HadSkips is true if any sub-merge
// skipped a conflict — the orchestrator MUST NOT advance
// last-sync-commit when this is true.
type Summary struct {
	HadSkips bool
}
