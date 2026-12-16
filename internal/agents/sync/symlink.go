package sync

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/Nivl/config/internal/claude/sync/state"
	"github.com/Nivl/config/internal/symlinkfs"
)

// InstallSymlinks installs absolute-target symlinks from
// <HomeDir>/<item> to the item's repo copy for each item of
// paths.Target, in Items order (the set shared with copy mode).
//
// Behavior:
//   - Protected item -> ErrProtectedPath before the item is touched.
//   - Linked dir on a target with LinkEntries set -> LinkDirEntries,
//     as in copy mode, so entries the repo does not own stay.
//   - Source missing -> silent skip.
//   - Otherwise delegated to symlinkfs.Install: an already-correct
//     symlink is a no-op, anything else (regular file, directory,
//     wrong/broken symlink) gets renamed to
//     <target>.<YYYYMMDDHHmmSS>.bkp before relinking. On a target with
//     BackupInStateDir set it is moved to paths.StateBackupPath
//     instead, and a link into the config repo is replaced with no
//     backup.
//
// Does NOT advance last-sync-commit, does NOT touch decisions.json --
// the caller doesn't call EnsureStateDir or AdvanceLastSyncCommit in
// symlink mode. out receives a "Linked <target>" progress line for
// each item when not in dry-run mode; dry-run output is handled by
// the symlinkfs.Install reporter.
func InstallSymlinks(_ context.Context, paths state.Paths, out io.Writer, installOpts symlinkfs.InstallOpts) error {
	now := time.Now()
	for _, item := range paths.Target.Items {
		if err := paths.Target.CheckProtected(item.HomeRel); err != nil {
			return fmt.Errorf("check item: %w", err)
		}
		if item.Kind == KindLinkedDir && paths.Target.LinkEntries {
			if err := LinkDirEntries(paths, item.HomeRel, out, installOpts); err != nil {
				return fmt.Errorf("link dir %s: %w", item.HomeRel, err)
			}
			continue
		}
		if err := linkItem(paths, item, now, out, installOpts); err != nil {
			return err
		}
	}
	return nil
}

// linkItem makes the item's home path one symlink to its repo copy.
// InstallSymlinks runs it for every item it links whole, and copy mode
// runs it for KindDirLink items. A missing repo copy is skipped.
func linkItem(paths state.Paths, item Item, now time.Time, out io.Writer, installOpts symlinkfs.InstallOpts) error {
	source := paths.RepoPath(item.HomeRel)
	target := paths.HomePath(item.HomeRel)

	if _, err := os.Lstat(source); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("lstat source %s: %w", item.HomeRel, err)
	}

	// Sync already made HomeDir. An item below a subdir, or outside
	// HomeDir like "../.agents/skills", needs its own parent.
	if parent := filepath.Dir(target); parent != paths.HomeDir {
		if installOpts.DryRun {
			if !dirExists(parent) {
				installOpts.Reporter.FileChange(parent, nil, nil, "would mkdir 0o755")
			}
		} else if err := os.MkdirAll(parent, 0o755); err != nil { //nolint:gosec // 0755 conventional mkdir -p default
			return fmt.Errorf("mkdir parent of %s: %w", item.HomeRel, err)
		}
	}

	opts := installOpts
	if paths.Target.BackupInStateDir {
		// The backup goes to StateDir first, so Install never
		// writes a sibling .bkp. What is left to replace is a link
		// into the config repo, which is the repo's own.
		if err := checkTreeProtected(paths, target); err != nil {
			return err
		}
		if err := backupCollision(paths, target, now, out, installOpts); err != nil {
			return err
		}
		opts.Replace = true
	}
	if err := symlinkfs.Install(source, target, now, opts); err != nil {
		return fmt.Errorf("install symlink %s: %w", item.HomeRel, err)
	}
	if !installOpts.DryRun {
		_, _ = fmt.Fprintf(out, "Linked %s -> %s\n", target, source)
	}
	return nil
}

// checkTreeProtected returns an error wrapping ErrProtectedPath, naming
// the entry relative to Home, when root or any entry below it matches
// the target's Protected list. The walk does not follow links, so a
// symlink root is checked by its own name only. A missing root passes.
// Callers run it before moving root as a whole.
func checkTreeProtected(paths state.Paths, root string) error {
	t := paths.Target
	err := filepath.WalkDir(root, func(p string, _ fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(paths.HomeDir, p)
		if err != nil {
			return fmt.Errorf("place %s under %s: %w", p, paths.HomeDir, err)
		}
		if !t.IsProtected(rel) {
			return nil
		}
		underHome, err := filepath.Rel(t.Home, p)
		if err != nil {
			underHome = p
		}
		return fmt.Errorf("%s: refusing to move %s, which holds %s: %w",
			t.Name, root, filepath.ToSlash(underHome), ErrProtectedPath)
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil && !errors.Is(err, ErrProtectedPath) {
		return fmt.Errorf("walk %s: %w", root, err)
	}
	return err
}

// checkMovedTrees runs checkTreeProtected on every home path the sync
// may move whole: each retired path, each KindDirLink item and, on a
// BackupFirstSync target, each linked-dir home entry the repo carries
// by name. A home entry that is already the right link is walked too,
// which is harmless, since the walk does not follow links. Sync
// runs it before any write, dry run included, so a refusal leaves
// everything in place.
func checkMovedTrees(paths state.Paths) error {
	var roots []string
	for _, rel := range paths.Target.Retired {
		roots = append(roots, paths.HomePath(rel))
	}
	for _, item := range paths.Target.Items {
		if item.Kind == KindDirLink {
			roots = append(roots, paths.HomePath(item.HomeRel))
		}
		if item.Kind == KindLinkedDir && paths.Target.BackupFirstSync {
			entries, err := os.ReadDir(paths.RepoPath(item.HomeRel))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("read repo %s: %w", item.HomeRel, err)
			}
			for _, e := range entries {
				rel := item.HomeRel + "/" + e.Name()
				// LinkDirEntries skips these, so nothing would move.
				if e.Name()[0] == '.' || paths.Target.IsProtected(rel) {
					continue
				}
				roots = append(roots, paths.HomePath(rel))
			}
		}
	}
	for _, root := range roots {
		if err := checkTreeProtected(paths, root); err != nil {
			return err
		}
	}
	return nil
}

// retirePaths clears each of paths.Target.Retired from the home dir. A
// symlink into the config repo is removed. Anything else is moved to
// paths.StateBackupPath with a line naming the backup. Under dry-run
// both are only reported.
func retirePaths(paths state.Paths, now time.Time, out io.Writer, installOpts symlinkfs.InstallOpts) error {
	for _, rel := range paths.Target.Retired {
		p := paths.HomePath(rel)
		link, repoOwned, err := repoLinkTarget(paths, p)
		if err != nil {
			return err
		}
		if !repoOwned {
			if err := checkTreeProtected(paths, p); err != nil {
				return err
			}
			if err := backupCollision(paths, p, now, out, installOpts); err != nil {
				return fmt.Errorf("retire %s: %w", rel, err)
			}
			continue
		}
		if installOpts.DryRun {
			installOpts.Reporter.FileChange(p, nil, nil, "would remove retired link to "+link)
			continue
		}
		if err := os.Remove(p); err != nil {
			return fmt.Errorf("remove retired link %s: %w", p, err)
		}
		_, _ = fmt.Fprintf(out, "%s: removed retired link %s -> %s\n", paths.Target.Name, p, link)
	}
	return nil
}
