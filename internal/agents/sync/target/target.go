// Package target describes what one agent's config sync covers: the
// items it copies, merges or links, where they live in the config repo
// and in the home dir, and which home paths the engine must never
// touch. It imports only the standard library, so both the sync state
// package and the sync engine can depend on it.
package target

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// ErrProtectedPath is returned when the sync would read, write, link
// or back up a path that matches a Target's Protected list.
var ErrProtectedPath = errors.New("protected path")

// ErrInvalidTarget is returned for a Target the engine cannot run,
// such as the zero value.
var ErrInvalidTarget = errors.New("invalid sync target")

// ItemKind selects how the engine syncs an Item.
type ItemKind int

const (
	// KindSettings is a JSON settings file, 3-way merged key by key.
	KindSettings ItemKind = iota
	// KindFile is a single file, 3-way merged as bytes.
	KindFile
	// KindLinkedDir is a directory whose top-level entries are each
	// symlinked into the home dir.
	KindLinkedDir
	// KindMergedDir is a directory whose files are each 3-way merged.
	KindMergedDir
)

// Item is one synced member of a Target.
type Item struct {
	// HomeRel is the path under Target.HomeDir, e.g. "skills".
	HomeRel string
	// RepoRel is the slash-separated path under the config repo, e.g.
	// "shared_config/.agents/skills".
	RepoRel string
	// LegacyRepoRel is optional. It names where the merge base lived
	// before this item moved, and is read only when this target has no
	// last-sync-commit.
	LegacyRepoRel string
	// Kind selects the sync strategy.
	Kind ItemKind
}

// Target is one agent's sync: its home dir, its bookkeeping dir and
// its items.
type Target struct {
	// Name is "claude", "codex" or "gemini".
	Name string
	// ConfigDir is the root of the config repo. Item.RepoRel is
	// relative to it, and git runs in it.
	ConfigDir string
	// HomeDir is the agent's home dir, e.g. $HOME/.claude.
	HomeDir string
	// StateDir holds last-sync-commit and decisions.json for this
	// target.
	StateDir string
	// Items are synced in this order within each kind.
	Items []Item
	// Protected lists slash-separated home-relative globs the engine
	// refuses to read, write, link or back up. A pattern with no slash
	// matches a path component at any depth. "**" matches zero or more
	// components.
	Protected []string
}

// DefaultProtected returns the patterns every target protects: agent
// login state and MCP server definitions.
func DefaultProtected() []string {
	return []string{"auth.json", ".credentials*", "**/mcp_oauth_tokens.json*", "**/mcp_config.json"}
}

// claudeRepoSubdir is the curated .claude directory inside the config
// repo, relative to the repo root.
const claudeRepoSubdir = "shared_config/.claude"

// ClaudeLegacy returns the Claude target exactly as the sync has always
// run it: the curated items under shared_config/.claude, synced into
// <home>/.claude, with the state dir inside the repo copy.
func ClaudeLegacy(configDir, home string) Target {
	type entry struct {
		name string
		kind ItemKind
	}
	entries := []entry{
		{"settings.json", KindSettings},
		{"CLAUDE.md", KindFile},
		{"AGENTS.md", KindFile},
		// Linked dirs hold self-contained units the repo owns
		// wholesale. A 3-way merge of a skill's files only ever
		// recreated repo content locally.
		{"skills", KindLinkedDir},
		{"workflows", KindLinkedDir},
		{"agents", KindMergedDir},
		{"commands", KindMergedDir},
	}
	items := make([]Item, 0, len(entries))
	for _, e := range entries {
		items = append(items, Item{
			HomeRel:       e.name,
			RepoRel:       claudeRepoSubdir + "/" + e.name,
			LegacyRepoRel: "",
			Kind:          e.kind,
		})
	}
	return Target{
		Name:      "claude",
		ConfigDir: configDir,
		HomeDir:   filepath.Join(home, ".claude"),
		StateDir:  filepath.Join(configDir, filepath.FromSlash(claudeRepoSubdir), ".sync-state"),
		Items:     items,
		Protected: DefaultProtected(),
	}
}

// Validate returns an error wrapping ErrInvalidTarget when t has no
// items or an empty ConfigDir, HomeDir or StateDir. A zero-value
// Target fails here instead of syncing nothing.
func (t Target) Validate() error {
	var problem string
	switch {
	case t.ConfigDir == "":
		problem = "empty ConfigDir"
	case t.HomeDir == "":
		problem = "empty HomeDir"
	case t.StateDir == "":
		problem = "empty StateDir"
	case len(t.Items) == 0:
		problem = "no items"
	default:
		return nil
	}
	return fmt.Errorf("target %q: %s: %w", t.Name, problem, ErrInvalidTarget)
}

// ItemFor returns the item that owns rel, a slash-separated path under
// HomeDir, and the part of rel below the item ("" when rel is the item
// itself). ok is false when no item owns rel.
func (t Target) ItemFor(rel string) (item Item, rest string, ok bool) {
	rel = filepath.ToSlash(rel)
	for _, it := range t.Items {
		if rel == it.HomeRel {
			return it, "", true
		}
		if r, found := strings.CutPrefix(rel, it.HomeRel+"/"); found {
			return it, r, true
		}
	}
	return Item{HomeRel: "", RepoRel: "", LegacyRepoRel: "", Kind: KindFile}, "", false
}

// IsProtected reports whether rel, a path under HomeDir, or any of its
// parent paths matches one of the target's Protected patterns. The
// parents count so a file inside a dir named .credentials is
// protected too.
func (t Target) IsProtected(rel string) bool {
	parts := strings.Split(path.Clean(filepath.ToSlash(rel)), "/")
	for i := len(parts); i > 0; i-- {
		prefix := strings.Join(parts[:i], "/")
		for _, pattern := range t.Protected {
			if MatchGlob(pattern, prefix) {
				return true
			}
		}
	}
	return false
}

// CheckProtected returns an error wrapping ErrProtectedPath when rel
// is protected, and nil otherwise. Callers run it before any stat,
// read, write, rename or backup of the path.
func (t Target) CheckProtected(rel string) error {
	if t.IsProtected(rel) {
		return fmt.Errorf("%s/%s: %w", t.Name, filepath.ToSlash(rel), ErrProtectedPath)
	}
	return nil
}

// MatchGlob reports whether rel matches pattern. Both are split on
// "/". A pattern with no slash is treated as "**/<pattern>". A "**"
// component matches zero or more path components, and any other
// component is matched with path.Match. A malformed component never
// matches. Both sides are lowercased first, because APFS is
// case-insensitive and Auth.json opens the same file as auth.json.
func MatchGlob(pattern, rel string) bool {
	pattern = strings.ToLower(pattern)
	if !strings.Contains(pattern, "/") {
		pattern = "**/" + pattern
	}
	cleaned := strings.ToLower(path.Clean(filepath.ToSlash(rel)))
	return matchParts(strings.Split(pattern, "/"), strings.Split(cleaned, "/"))
}

// matchParts matches pattern components against path components.
func matchParts(pattern, parts []string) bool {
	if len(pattern) == 0 {
		return len(parts) == 0
	}
	if pattern[0] == "**" {
		for i := 0; i <= len(parts); i++ {
			if matchParts(pattern[1:], parts[i:]) {
				return true
			}
		}
		return false
	}
	if len(parts) == 0 {
		return false
	}
	ok, err := path.Match(pattern[0], parts[0])
	if err != nil || !ok {
		return false
	}
	return matchParts(pattern[1:], parts[1:])
}
