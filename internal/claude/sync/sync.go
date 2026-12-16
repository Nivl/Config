package sync

import (
	"context"
	"os"
	"path/filepath"

	agentsync "github.com/Nivl/config/internal/agents/sync"
	"github.com/Nivl/config/internal/claude/sync/state"
)

// dirExists reports whether path is a directory.
func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// fileExists reports whether path exists as a regular file.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// Mode selects between the copy-merge and symlink sync paths. See
// agentsync.Mode.
type Mode = agentsync.Mode

const (
	// ModeCopy is the 3-way merge path. See agentsync.ModeCopy.
	ModeCopy = agentsync.ModeCopy
	// ModeSymlink is the symlink-each-item path. See
	// agentsync.ModeSymlink.
	ModeSymlink = agentsync.ModeSymlink
)

// Options is the input to Sync. See agentsync.Options.
type Options = agentsync.Options

// Sync runs the sync for paths.Target through agentsync.Sync. A Paths
// whose Target is the zero value gets the legacy Claude target, built
// from ConfigDir and the parent of HomeDir.
func Sync(ctx context.Context, paths state.Paths, opts Options) (Summary, error) {
	t := paths.Target
	if isZeroTarget(t) {
		t = agentsync.ClaudeLegacyTarget(paths.ConfigDir, filepath.Dir(paths.HomeDir))
	}
	return agentsync.Sync(ctx, t, opts)
}

// isZeroTarget reports whether t has no field set.
func isZeroTarget(t agentsync.Target) bool {
	return t.Name == "" && t.ConfigDir == "" && t.Home == "" && t.HomeDir == "" &&
		t.StateDir == "" && t.LegacyStateDir == "" && len(t.Items) == 0 && len(t.Protected) == 0 && !t.LinkEntries && !t.BackupFirstSync
}

// linkedDirs names the legacy target's per-entry linked directories,
// in sync order.
var linkedDirs = legacyItemsOfKind(agentsync.KindLinkedDir) //nolint:gochecknoglobals // ordered constant

// legacyItemsOfKind returns the HomeRel of every legacy Claude item of
// kind k, in sync order.
func legacyItemsOfKind(k agentsync.ItemKind) []string {
	var names []string
	for _, item := range agentsync.ClaudeLegacyTarget("", "").Items {
		if item.Kind == k {
			names = append(names, item.HomeRel)
		}
	}
	return names
}

// curatedItems returns the HomeRel of every legacy Claude item in
// sync order: settings.json, then the top-level files, then the
// curated directories.
func curatedItems() []string {
	items := agentsync.ClaudeLegacyTarget("", "").Items
	names := make([]string, 0, len(items))
	for _, item := range items {
		names = append(names, item.HomeRel)
	}
	return names
}
