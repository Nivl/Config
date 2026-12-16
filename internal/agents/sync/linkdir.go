package sync

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Nivl/config/internal/claude/sync/state"
	"github.com/Nivl/config/internal/symlinkfs"
)

// LinkDirEntries makes every top-level entry of the item's repo dir a
// symlink at paths.HomePath(dirName)/<entry>, then prunes home links
// whose repo target is gone. dirName is the item's HomeRel (e.g.
// "skills").
//
// An entry on either side whose name is protected is skipped, with one
// "<target>: skipped protected <rel>" line on out, and the run goes on.
// It is not stat'd, read, linked, backed up or pruned.
//
// Per-entry rather than whole-dir because ~/.claude/<dirName> also
// holds entries this repo doesn't own. Those are locally authored
// ones and hand-made links into other repos. They are left exactly as
// they are, matched by name. Only names the repo carries get replaced.
//
// A colliding entry is deleted rather than backed up as a sibling.
// Claude Code reads every subdirectory of skills/ as a skill, so a
// "<name>.<timestamp>.bkp" sibling would come back as a duplicate.
// The bytes being dropped are the repo's own content at an older
// commit, recoverable from git. The exception is a target with
// BackupFirstSync set and no last-sync-commit in its StateDir. There
// the collision may be the user's own, so it is moved to
// <StateDir>/backup/<YYYYMMDDHHMMSS>/<path under $HOME>, unless it is
// a symlink into the config repo, which is the repo's own. When that
// path is taken, the first free "-1", "-2", ... suffix is used.
// On such a target a colliding symlink that points outside the config
// repo is backed up the same way on every sync, not only the first.
// It cannot be the repo's older content, and one target's
// last-sync-commit says nothing about a home dir another target
// shares, such as ~/.agents/skills. The link itself is moved and
// never followed.
//
// On a target with LinkEntries set, a home dir that is itself a
// symlink into the config repo is left over from a whole-dir link. It
// is removed and made a real dir first, so the entry links never land
// inside the repo.
//
// out receives a "Linked <target>" line per entry that actually
// changed, and a line naming each backup; dry-run output is the
// reporter's job.
//
// Every entry installs with Replace set, whatever installOpts carried
// in. Deleting the collision is the point of linking per entry, so it
// is not the caller's choice to make.
func LinkDirEntries(paths state.Paths, dirName string, out io.Writer,
	installOpts symlinkfs.InstallOpts,
) error {
	localDir := paths.HomePath(dirName)
	remoteDir := paths.RepoPath(dirName)

	if paths.Target.LinkEntries {
		if err := unlinkRepoDirLink(paths, localDir, out, installOpts); err != nil {
			return err
		}
	}
	backup := false
	if paths.Target.BackupFirstSync {
		sha, err := state.ReadLastSyncSHA(paths)
		if err != nil {
			return fmt.Errorf("read last-sync sha: %w", err)
		}
		backup = sha == ""
	}

	// MkdirAll is a no-op on an existing dir; report it as one so the
	// dry-run preview doesn't count an already-present dir as a change.
	if installOpts.DryRun {
		if dirExists(localDir) {
			installOpts.Reporter.FileNoOp(localDir, "dir already exists")
		} else {
			installOpts.Reporter.FileChange(localDir, nil, nil, "would mkdir 0o755")
		}
	} else {
		if err := os.MkdirAll(localDir, 0o755); err != nil { //nolint:gosec // 0755 conventional mkdir -p default
			return fmt.Errorf("mkdir local %s: %w", localDir, err)
		}
	}

	entries, err := os.ReadDir(remoteDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read remote %s: %w", remoteDir, err)
	}

	// skipProtected reports whether name is protected, and prints the
	// skip line the first time it sees that name.
	reported := map[string]bool{}
	skipProtected := func(name string) bool {
		rel := dirName + "/" + name
		if !paths.Target.IsProtected(rel) {
			return false
		}
		if !reported[name] {
			reported[name] = true
			_, _ = fmt.Fprintf(out, "%s: skipped protected %s\n", paths.Target.Name, rel)
		}
		return true
	}

	now := time.Now()
	for _, entry := range entries {
		// Dot entries are bookkeeping (.gitkeep) or OS litter
		// (.DS_Store), never a member of the curated set.
		if entry.Name()[0] == '.' {
			continue
		}
		if skipProtected(entry.Name()) {
			continue
		}
		source := filepath.Join(remoteDir, entry.Name())
		target := filepath.Join(localDir, entry.Name())

		linked, err := isLinkTo(target, source)
		if err != nil {
			return fmt.Errorf("inspect target %s: %w", target, err)
		}
		foreign := false
		if paths.Target.BackupFirstSync && !backup && !linked {
			if foreign, err = isLinkOutOfRepo(paths, target); err != nil {
				return err
			}
		}
		if (backup || foreign) && !linked {
			if err := backupCollision(paths, target, now, out, installOpts); err != nil {
				return err
			}
		}
		opts := installOpts
		opts.Replace = true // see the doc comment. Not the caller's choice.
		if err := symlinkfs.Install(source, target, now, opts); err != nil {
			return fmt.Errorf("install symlink %s: %w", entry.Name(), err)
		}
		if !installOpts.DryRun && !linked {
			_, _ = fmt.Fprintf(out, "Linked %s -> %s\n", target, source)
		}
	}

	if err := pruneDanglingLinks(localDir, remoteDir, skipProtected, installOpts); err != nil {
		return fmt.Errorf("prune %s: %w", localDir, err)
	}
	return nil
}

// repoLinkTarget returns the absolute target of p when p is a symlink
// that points inside the config repo. ok is false for anything else,
// a missing p included.
func repoLinkTarget(paths state.Paths, p string) (link string, ok bool, err error) {
	info, err := os.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("lstat %s: %w", p, err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return "", false, nil
	}
	link, err = os.Readlink(p)
	if err != nil {
		return "", false, fmt.Errorf("readlink %s: %w", p, err)
	}
	if !filepath.IsAbs(link) {
		link = filepath.Join(filepath.Dir(p), link)
	}
	rel, err := filepath.Rel(filepath.Clean(paths.ConfigDir), filepath.Clean(link))
	return link, err == nil && filepath.IsLocal(rel), nil
}

// isLinkOutOfRepo reports whether p is a symlink whose target is
// outside the config repo. A missing p is false.
func isLinkOutOfRepo(paths state.Paths, p string) (bool, error) {
	info, err := os.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lstat %s: %w", p, err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return false, nil
	}
	_, repoOwned, err := repoLinkTarget(paths, p)
	return !repoOwned, err
}

// unlinkRepoDirLink removes localDir when it is a symlink into the
// config repo, so the caller's MkdirAll makes a real dir in its place.
// Only the link goes. What it pointed at is the repo's own tree.
func unlinkRepoDirLink(paths state.Paths, localDir string, out io.Writer,
	installOpts symlinkfs.InstallOpts,
) error {
	link, ok, err := repoLinkTarget(paths, localDir)
	if err != nil || !ok {
		return err
	}
	if installOpts.DryRun {
		installOpts.Reporter.FileChange(localDir, nil, nil, "would replace whole-dir link to "+link+" with a dir")
		return nil
	}
	if err := os.Remove(localDir); err != nil {
		return fmt.Errorf("remove whole-dir link %s: %w", localDir, err)
	}
	_, _ = fmt.Fprintf(out, "%s: replaced whole-dir link %s -> %s with a dir\n", paths.Target.Name, localDir, link)
	return nil
}

// backupCollision moves target, an entry about to be replaced by a
// repo link, to paths.StateBackupPath, which is
// <StateDir>/backup/<stamp>/<target relative to Home>.
// A missing target, or a symlink into the config repo, is left for
// the replace.
func backupCollision(paths state.Paths, target string, now time.Time, out io.Writer,
	installOpts symlinkfs.InstallOpts,
) error {
	if _, err := os.Lstat(target); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("lstat %s: %w", target, err)
	}
	if _, repoOwned, err := repoLinkTarget(paths, target); err != nil || repoOwned {
		return err
	}
	base, err := paths.StateBackupPath(target, now)
	if err != nil {
		return fmt.Errorf("place backup: %w", err)
	}
	if installOpts.DryRun {
		dest, err := freeBackupPath(base)
		if err != nil {
			return err
		}
		installOpts.Reporter.FileChange(target, nil, nil, "would move to "+dest)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(base), 0o755); err != nil { //nolint:gosec // 0755 conventional mkdir -p default
		return fmt.Errorf("mkdir backup dir: %w", err)
	}
	for n := range maxBackupSuffix {
		dest := withSuffix(base, n)
		err := renameNoReplace(target, dest)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("move %s to backup: %w", target, err)
		}
		_, _ = fmt.Fprintf(out, "%s: backed up %s to %s\n", paths.Target.Name, target, dest)
		return nil
	}
	return fmt.Errorf("move %s to backup: %d names under %s are taken", target, maxBackupSuffix, base)
}

// maxBackupSuffix bounds the "-N" names tried for one backup.
const maxBackupSuffix = 1000

// withSuffix returns base for n == 0 and base-n otherwise.
func withSuffix(base string, n int) string {
	if n == 0 {
		return base
	}
	return base + "-" + strconv.Itoa(n)
}

// freeBackupPath returns dest, or dest with the first "-N" suffix
// (N from 1) that names nothing yet. Only the dry run uses it, to name
// the path a real run would most likely take. The real run claims its
// name with renameNoReplace, so nothing can take it in between.
func freeBackupPath(dest string) (string, error) {
	for n := range maxBackupSuffix {
		candidate := withSuffix(dest, n)
		_, err := os.Lstat(candidate)
		if errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		}
		if err != nil {
			return "", fmt.Errorf("lstat %s: %w", candidate, err)
		}
	}
	return "", fmt.Errorf("%d names under %s are taken", maxBackupSuffix, dest)
}

// isLinkTo reports whether path is already a symlink pointing at
// source. A missing path, or anything that isn't a symlink, is false.
func isLinkTo(path, source string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lstat %s: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return false, nil
	}
	link, err := os.Readlink(path)
	if err != nil {
		return false, fmt.Errorf("readlink %s: %w", path, err)
	}
	return link == source, nil
}

// pruneDanglingLinks removes top-level symlinks in localDir that point
// inside remoteDir but whose target no longer resolves. That is an
// entry deleted from the repo since the last sync. Pruning is scoped
// to links this function could have created. A broken link the user
// made to somewhere else is theirs to keep. An entry whose name
// protected reports true is skipped before it is read.
func pruneDanglingLinks(localDir, remoteDir string, protected func(name string) bool,
	installOpts symlinkfs.InstallOpts,
) error {
	entries, err := os.ReadDir(localDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read local %s: %w", localDir, err)
	}
	prefix := remoteDir + string(filepath.Separator)
	for _, entry := range entries {
		if protected(entry.Name()) {
			continue
		}
		if entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		target := filepath.Join(localDir, entry.Name())
		link, err := os.Readlink(target)
		if err != nil {
			return fmt.Errorf("readlink %s: %w", target, err)
		}
		if !strings.HasPrefix(link, prefix) {
			continue
		}
		if _, err := os.Stat(link); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("stat link target %s: %w", link, err)
		}
		if installOpts.DryRun {
			installOpts.Reporter.FileChange(target, nil, nil, "would remove dangling symlink")
			continue
		}
		if err := os.Remove(target); err != nil {
			return fmt.Errorf("remove dangling symlink %s: %w", target, err)
		}
	}
	return nil
}
