package sync

import (
	"io"

	agentsync "github.com/Nivl/config/internal/agents/sync"
	"github.com/Nivl/config/internal/claude/sync/state"
	"github.com/Nivl/config/internal/symlinkfs"
)

// LinkDirEntries makes every top-level entry of the repo copy of
// dirName a symlink under <HomeDir>/<dirName>, then prunes home links
// whose repo target is gone. See agentsync.LinkDirEntries.
func LinkDirEntries(paths state.Paths, dirName string, out io.Writer,
	installOpts symlinkfs.InstallOpts,
) error {
	return agentsync.LinkDirEntries(paths, dirName, out, installOpts)
}
