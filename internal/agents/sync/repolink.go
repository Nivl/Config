package sync

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// ErrHomeLinksIntoRepo is returned by Sync when a home path it would
// create or write under is a symlink that resolves inside the config
// repo. Writing through it would put the sync's output into the repo.
var ErrHomeLinksIntoRepo = errors.New("home path is a symlink into the config repo")

// checkRepoLinkedHome refuses t when HomeDir, a parent of HomeDir, or
// a parent of an item's home path is a symlink that resolves inside
// t.ConfigDir, the repo root itself included. Only paths strictly
// below t.Home are checked. The item paths themselves are not, since
// symlink mode makes each of them a link into the repo, and
// LinkDirEntries already replaces a linked dir that is a whole-dir
// link. A symlink that resolves outside the repo is allowed. A Legacy
// target is not checked, so it keeps its behavior.
func checkRepoLinkedHome(t Target) error {
	if t.Legacy {
		return nil
	}
	if err := checkLinks(t.ConfigDir, guardedHomePaths(t)); err != nil {
		return fmt.Errorf("%s: %w", t.Name, err)
	}
	return nil
}

// CheckRepoLinkedPaths refuses, with ErrHomeLinksIntoRepo, when any of
// paths, or a parent of one, strictly below home, is a symlink that
// resolves inside configDir, the repo root included. Callers run it on
// every file they write outside a Target's items, before any write.
func CheckRepoLinkedPaths(configDir, home string, paths ...string) error {
	seen := map[string]bool{}
	var guarded []string
	for _, p := range paths {
		for p = filepath.Clean(p); insideHome(home, p); p = filepath.Dir(p) {
			if !seen[p] {
				seen[p] = true
				guarded = append(guarded, p)
			}
		}
	}
	sort.SliceStable(guarded, func(i, j int) bool { return len(guarded[i]) < len(guarded[j]) })
	return checkLinks(configDir, guarded)
}

// checkLinks returns ErrHomeLinksIntoRepo for the first of paths that
// is a symlink resolving inside configDir. The repo is compared in its
// given and its real form, so /tmp and /private/tmp both match.
func checkLinks(configDir string, paths []string) error {
	roots := repoRoots(configDir)
	for _, p := range paths {
		info, err := os.Lstat(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("lstat %s: %w", p, err)
		}
		if info.Mode()&os.ModeSymlink == 0 {
			continue
		}
		resolved, err := resolveLink(p)
		if err != nil {
			return err
		}
		if withinAny(roots, resolved) {
			return fmt.Errorf("%s -> %s: %w", p, resolved, ErrHomeLinksIntoRepo)
		}
	}
	return nil
}

// guardedHomePaths returns HomeDir, its parents and every item's
// parents, each strictly below t.Home, without repeats, shallowest
// first so the error names the top-most link.
func guardedHomePaths(t Target) []string {
	seen := map[string]bool{}
	var out []string
	addParents := func(p string) {
		for ; insideHome(t.Home, p); p = filepath.Dir(p) {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	addParents(filepath.Clean(t.HomeDir))
	for _, it := range t.Items {
		addParents(filepath.Dir(filepath.Join(t.HomeDir, filepath.FromSlash(it.HomeRel))))
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i]) < len(out[j]) })
	return out
}

// resolveLink returns where the symlink p leads, in real form. For a
// link whose target is missing, which MkdirAll would create, the
// deepest existing parent of the target is resolved and the rest is
// appended, so the result compares against the repo's real form.
func resolveLink(p string) (string, error) {
	resolved, err := filepath.EvalSymlinks(p)
	if err == nil {
		return resolved, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("resolve %s: %w", p, err)
	}
	link, err := os.Readlink(p)
	if err != nil {
		return "", fmt.Errorf("readlink %s: %w", p, err)
	}
	if !filepath.IsAbs(link) {
		link = filepath.Join(filepath.Dir(p), link)
	}
	return resolveExistingPrefix(filepath.Clean(link)), nil
}

// resolveExistingPrefix resolves the deepest existing ancestor of p
// through EvalSymlinks and appends the part of p below it. When no
// ancestor resolves, p comes back as it is.
func resolveExistingPrefix(p string) string {
	rest := ""
	for dir := p; ; dir = filepath.Dir(dir) {
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			return filepath.Join(resolved, rest)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return p
		}
		rest = filepath.Join(filepath.Base(dir), rest)
	}
}

// insideHome reports whether p is strictly below home.
func insideHome(home, p string) bool {
	rel, err := filepath.Rel(filepath.Clean(home), p)
	return err == nil && rel != "." && filepath.IsLocal(rel)
}

// within reports whether p is root or below it.
func within(root, p string) bool {
	rel, err := filepath.Rel(root, filepath.Clean(p))
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

// ErrHomeLinksOutsideRepo is returned by Sync when a linked dir's home
// path, or a HomeDir the target owns, is a symlink that resolves
// outside the config repo. Following it would back up and replace
// another tree's files.
var ErrHomeLinksOutsideRepo = errors.New("home path is a symlink outside the config repo")

// checkOutsideLinkedHome refuses t when the home path of a
// KindLinkedDir item, or HomeDir when t.OwnsHomeDir is set, is a
// symlink that resolves outside t.ConfigDir. A symlink into the repo
// passes here. checkRepoLinkedHome and unlinkRepoDirLink handle it. A
// Legacy target is not checked, so it keeps its behavior.
func checkOutsideLinkedHome(t Target) error {
	if t.Legacy {
		return nil
	}
	var paths []string
	if t.OwnsHomeDir {
		paths = append(paths, filepath.Clean(t.HomeDir))
	}
	for _, it := range t.Items {
		if it.Kind == KindLinkedDir {
			paths = append(paths, filepath.Join(t.HomeDir, filepath.FromSlash(it.HomeRel)))
		}
	}
	roots := repoRoots(t.ConfigDir)
	for _, p := range paths {
		info, err := os.Lstat(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("lstat %s: %w", p, err)
		}
		if info.Mode()&os.ModeSymlink == 0 {
			continue
		}
		resolved, err := resolveLink(p)
		if err != nil {
			return err
		}
		if !withinAny(roots, resolved) {
			return fmt.Errorf("%s: %s -> %s: %w", t.Name, p, resolved, ErrHomeLinksOutsideRepo)
		}
	}
	return nil
}

// repoRoots returns configDir in its given and its real form, so /tmp
// and /private/tmp both match.
func repoRoots(configDir string) []string {
	roots := []string{filepath.Clean(configDir)}
	if resolved, err := filepath.EvalSymlinks(configDir); err == nil && resolved != roots[0] {
		roots = append(roots, resolved)
	}
	return roots
}

// withinAny reports whether p is one of roots or below one.
func withinAny(roots []string, p string) bool {
	for _, root := range roots {
		if within(root, p) {
			return true
		}
	}
	return false
}
