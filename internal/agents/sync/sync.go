package sync

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Nivl/config/internal/claude/sync/files"
	"github.com/Nivl/config/internal/claude/sync/prompt"
	"github.com/Nivl/config/internal/claude/sync/settings"
	"github.com/Nivl/config/internal/claude/sync/state"
	"github.com/Nivl/config/internal/dryrun"
	"github.com/Nivl/config/internal/symlinkfs"
)

// dirExists reports whether path is a directory. Used by the dry-run
// branches to detect mkdir no-ops without bringing in a helper package.
func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// fileExists reports whether path exists as a regular file. Used by
// the dry-run branches to detect already-seeded files.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// Mode selects between the copy-merge and symlink sync paths.
type Mode int

const (
	// ModeCopy is the 3-way merge path (PERSONAL_COMPUTER != "true").
	// Runs the settings items, the file items, the per-entry symlinks
	// for linked dirs, and the merged-dir tree merges in that order,
	// then advances last-sync-commit on a clean run.
	ModeCopy Mode = iota
	// ModeSymlink is the symlink-each-item path
	// (PERSONAL_COMPUTER == "true"). Installs absolute-target symlinks
	// for every item into the target's home dir.
	ModeSymlink
)

// Options is the input to Sync.
type Options struct {
	Out      io.Writer
	Prompter prompt.Prompter
	// NewGit is injectable for tests. Defaults to state.NewGit when nil.
	NewGit func(state.Paths) state.Git
	// Reporter is invoked at each chokepoint decision. Required;
	// callers that don't care about the reporting should pass
	// dryrun.NewNullReporter().
	Reporter dryrun.Reporter
	Mode     Mode
	// DryRun, when true, propagates through all sub-chokepoints
	// (settings.Merge, files.MergeFile/MergeDir, LinkDirEntries,
	// state.Advance, prompt.Remember, InstallPrecommitHook) to
	// suppress writes.
	DryRun bool
}

// Sync runs the configured mode's full pipeline for t:
//   - Both modes: target validation → protected-path check of every
//     item → activation gates → MkdirAll(HomeDir) →
//     InstallPrecommitHook → retirePaths (both before the mode branch).
//   - ModeSymlink: InstallSymlinks. No EnsureStateDir, no advance.
//   - ModeCopy: EnsureStateDir → settings items → file items →
//     linked dirs → merged dirs → dir links → AdvanceLastSyncCommit
//     (gated on HadSkips).
//
// A Target that fails Validate, such as the zero value, returns
// ErrInvalidTarget. An item whose HomeRel is protected fails the whole
// run with ErrProtectedPath. So does a retired path or a KindDirLink
// home path that holds a protected entry at any depth, since the sync
// would move it whole. See checkMovedTrees. Both happen before anything is read or
// written. A protected path inside a linked or merged dir is skipped
// with a line on opts.Out instead. On a target that is not Legacy,
// a home path that is a symlink into the config repo fails the run
// with ErrHomeLinksIntoRepo, also before anything is written. See
// checkRepoLinkedHome. A linked dir's home path that is a symlink out
// of the repo fails it with ErrHomeLinksOutsideRepo. See
// checkOutsideLinkedHome.
//
// Module activation gates:
//   - If `git` is not on PATH, print warning and return empty Summary.
//   - If the parent dir of any item's repo path does not exist as a
//     directory, print warning and return empty Summary.
//   - Both gates result in a clean return; the orchestrator continues
//     with subsequent setup steps.
func Sync(ctx context.Context, t Target, opts Options) (Summary, error) {
	if err := t.Validate(); err != nil {
		return Summary{}, fmt.Errorf("validate target: %w", err)
	}
	for _, item := range t.Items {
		if err := t.CheckProtected(item.HomeRel); err != nil {
			return Summary{}, fmt.Errorf("check item: %w", err)
		}
	}
	for _, rel := range t.Retired {
		if err := t.CheckProtected(rel); err != nil {
			return Summary{}, fmt.Errorf("check retired path: %w", err)
		}
	}
	if err := checkRepoLinkedHome(t); err != nil {
		return Summary{}, err
	}
	if err := checkOutsideLinkedHome(t); err != nil {
		return Summary{}, err
	}
	paths := state.PathsFor(t)
	if err := checkMovedTrees(paths); err != nil {
		return Summary{}, err
	}

	// opts.Out must be non-nil; the cmd layer wires it from
	// cobra. We don't silently fall back to os.Stderr — callers that
	// forget would rather see a nil-writer panic than a stream sneaking
	// through the package boundary.
	out := opts.Out
	reporter := opts.Reporter
	// Gate 1: git binary present.
	if _, err := exec.LookPath("git"); err != nil {
		fmt.Fprintf(out, "%s: git not found, skipping\n", t.Label()) //nolint:errcheck // progress output to io.Writer
		return Summary{Gated: true}, nil                             //nolint:nilerr // missing git is an activation gate, not a propagated error
	}

	// Gate 2: every item's repo parent dir exists. It runs per item
	// because PathsFor falls back to ConfigDir as RepoDir when the
	// items share no parent, and ConfigDir always exists.
	for _, item := range t.Items {
		dir := filepath.Dir(paths.RepoPath(item.HomeRel))
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			fmt.Fprintf(out, "%s: %s does not exist, skipping\n", t.Label(), dir) //nolint:errcheck // progress output to io.Writer
			return Summary{Gated: true}, nil                                      //nolint:nilerr // a missing repo dir is an activation gate, not a propagated error
		}
	}

	// mkdir -p the home dir before any mode-specific work. Under dryRun
	// we report a no-op when the dir already exists (matches the live
	// path's behaviour — os.MkdirAll is a no-op on existing dirs) and
	// a would-change otherwise, so the preview doesn't inflate the
	// "files would change" count with pre-existing dirs.
	if opts.DryRun {
		if info, err := os.Stat(paths.HomeDir); err == nil && info.IsDir() {
			reporter.FileNoOp(paths.HomeDir, "dir already exists")
		} else {
			reporter.FileChange(paths.HomeDir, nil, nil, "would mkdir 0o755")
		}
	} else {
		if err := os.MkdirAll(paths.HomeDir, 0o755); err != nil { //nolint:gosec // 0755 conventional mkdir -p default
			return Summary{}, fmt.Errorf("ensure home dir: %w", err)
		}
	}

	// Install the precommit hook unconditionally before the mode
	// branch — the hook is present in both PERSONAL_COMPUTER=true and
	// =false deployments.
	if err := InstallPrecommitHook(ctx, paths.ConfigDir, out, opts.DryRun, reporter); err != nil {
		return Summary{}, fmt.Errorf("install precommit hook: %w", err)
	}

	installOpts := symlinkfs.InstallOpts{DryRun: opts.DryRun, Reporter: reporter}
	if err := retirePaths(paths, time.Now(), out, installOpts); err != nil {
		return Summary{}, err
	}

	// Symlink mode: install absolute-target symlinks then return.
	// No state dir, no advance, no decisions.json access.
	if opts.Mode == ModeSymlink {
		if err := InstallSymlinks(ctx, paths, out, installOpts); err != nil {
			return Summary{}, fmt.Errorf("install symlinks: %w", err)
		}
		return Summary{}, nil
	}

	// Copy mode: ensure state dir, run the merge pipeline, then
	// advance. EnsureStateDir seeds the state dir with README.md and
	// decisions.json — both are real writes that must be suppressed
	// under dry-run. Mirror EnsureStateDir's per-file idempotency in
	// the preview: if the dir and both seed files already exist, the
	// live path is a no-op, so report accordingly instead of inflating
	// the "would change" tally.
	if opts.DryRun {
		readme := filepath.Join(paths.StateDir, "README.md")
		if dirExists(paths.StateDir) && fileExists(readme) && fileExists(paths.DecisionsFile) {
			reporter.FileNoOp(paths.StateDir, ".sync-state already seeded")
		} else {
			reporter.FileChange(paths.StateDir, nil, nil, "would seed .sync-state dir (README + decisions.json)")
		}
	} else {
		if err := state.EnsureStateDir(paths); err != nil {
			return Summary{}, fmt.Errorf("ensure state dir: %w", err)
		}
	}

	newGit := opts.NewGit
	if newGit == nil {
		newGit = func(p state.Paths) state.Git {
			return state.NewGit(p, p.ConfigDir)
		}
	}
	git := newGit(paths)

	hadSkips, err := copyItems(ctx, paths, git, opts)
	if err != nil {
		return Summary{}, err
	}

	// Advance last-sync-commit. If any step skipped, leave the
	// pointer alone and emit a stderr warning. Otherwise overwrite
	// with the HEAD SHA.
	if hadSkips {
		fmt.Fprintf(out, "%s: leaving last-sync-commit unchanged due to skipped conflicts\n", t.Label()) //nolint:errcheck // progress output to io.Writer
	} else {
		if err := AdvanceLastSyncCommit(ctx, paths, git, opts.DryRun, reporter); err != nil {
			return Summary{}, fmt.Errorf("advance last-sync commit: %w", err)
		}
	}

	return Summary{HadSkips: hadSkips}, nil
}

// itemsOfKind returns the HomeRel of every item of kind k, in Items
// order.
func itemsOfKind(t Target, k ItemKind) []string {
	var names []string
	for _, item := range t.Items {
		if item.Kind == k {
			names = append(names, item.HomeRel)
		}
	}
	return names
}

// copyItems runs the copy-mode merges over paths.Target's items, one
// kind at a time: settings, files, linked dirs, merged dirs, then dir
// links, which are linked as in symlink mode. Each
// kind keeps Items order, so stderr progress is deterministic. It
// reports whether any merge skipped a conflict.
func copyItems(ctx context.Context, paths state.Paths, git state.Git, opts Options) (bool, error) {
	out := opts.Out
	reporter := opts.Reporter
	hadSkips := false

	for _, rel := range itemsOfKind(paths.Target, KindSettings) {
		settingsResult, err := settings.Merge(ctx, paths, git, rel, settings.Options{
			Prompter: opts.Prompter,
			Out:      out,
			DryRun:   opts.DryRun,
			Reporter: reporter,
		})
		if err != nil {
			return false, fmt.Errorf("merge settings: %w", err)
		}
		hadSkips = hadSkips || settingsResult.HadSkips
	}

	fileOpts := files.Options{
		Prompter: opts.Prompter,
		DryRun:   opts.DryRun,
		Reporter: reporter,
	}
	for _, top := range itemsOfKind(paths.Target, KindFile) {
		r, err := files.MergeFile(ctx, paths, git, top, fileOpts)
		if err != nil {
			return false, fmt.Errorf("merge file %s: %w", top, err)
		}
		hadSkips = hadSkips || r.HadSkip
	}

	// Nothing in a linked dir can conflict, so hadSkips is untouched.
	for _, dirName := range itemsOfKind(paths.Target, KindLinkedDir) {
		if err := LinkDirEntries(paths, dirName, out, symlinkfs.InstallOpts{
			DryRun:   opts.DryRun,
			Reporter: reporter,
		}); err != nil {
			return false, fmt.Errorf("link dir %s: %w", dirName, err)
		}
	}

	for _, dirName := range itemsOfKind(paths.Target, KindMergedDir) {
		r, err := files.MergeDir(ctx, paths, git, dirName, fileOpts)
		if err != nil {
			return false, fmt.Errorf("merge dir %s: %w", dirName, err)
		}
		for _, rel := range r.Skipped {
			_, _ = fmt.Fprintf(out, "%s: skipped protected %s\n", paths.Target.Name, rel)
		}
		hadSkips = hadSkips || r.HadSkips
	}

	now := time.Now()
	for _, item := range paths.Target.Items {
		if item.Kind != KindDirLink {
			continue
		}
		if err := linkItem(paths, item, now, out, symlinkfs.InstallOpts{
			DryRun:   opts.DryRun,
			Reporter: reporter,
		}); err != nil {
			return false, err
		}
	}
	return hadSkips, nil
}
