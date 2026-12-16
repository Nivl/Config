package sync

import (
	"context"

	agentsync "github.com/Nivl/config/internal/agents/sync"
	"github.com/Nivl/config/internal/claude/sync/state"
	"github.com/Nivl/config/internal/dryrun"
)

// AdvanceLastSyncCommit overwrites paths.LastSyncFile with the current
// HEAD SHA. See agentsync.AdvanceLastSyncCommit.
func AdvanceLastSyncCommit(ctx context.Context, paths state.Paths,
	git state.Git, dryRun bool, reporter dryrun.Reporter,
) error {
	return agentsync.AdvanceLastSyncCommit(ctx, paths, git, dryRun, reporter)
}
