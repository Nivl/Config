package sync

import (
	"context"
	"io"

	agentsync "github.com/Nivl/config/internal/agents/sync"
	"github.com/Nivl/config/internal/claude/sync/state"
	"github.com/Nivl/config/internal/symlinkfs"
)

// InstallSymlinks links each item of paths.Target from its home path
// to its repo copy. See agentsync.InstallSymlinks.
func InstallSymlinks(ctx context.Context, paths state.Paths, out io.Writer, installOpts symlinkfs.InstallOpts) error {
	return agentsync.InstallSymlinks(ctx, paths, out, installOpts)
}
