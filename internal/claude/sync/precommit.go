package sync

import (
	"context"
	"io"

	agentsync "github.com/Nivl/config/internal/agents/sync"
	"github.com/Nivl/config/internal/dryrun"
)

// InstallPrecommitHook installs .git/hooks/pre-commit as a symlink to
// ../../.githooks/pre-commit. See agentsync.InstallPrecommitHook.
func InstallPrecommitHook(ctx context.Context, configDir string, out io.Writer,
	dryRun bool, reporter dryrun.Reporter,
) error {
	return agentsync.InstallPrecommitHook(ctx, configDir, out, dryRun, reporter)
}
