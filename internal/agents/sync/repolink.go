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
	repoRoots := []string{filepath.Clean(t.ConfigDir)}
	if resolved, err := filepath.EvalSymlinks(t.ConfigDir); err == nil && resolved != repoRoots[0] {
		repoRoots = append(repoRoots, resolved)
	}
	for _, p := range guardedHomePaths(t) {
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
		for _, root := range repoRoots {
			if within(root, resolved) {
				return fmt.Errorf("%s: %s -> %s: %w", t.Name, p, resolved, ErrHomeLinksIntoRepo)
			}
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

// resolveLink returns where the symlink p leads. A link whose target
// is missing is resolved by hand from its text, since MkdirAll would
// create that target.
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
	return filepath.Clean(link), nil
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
