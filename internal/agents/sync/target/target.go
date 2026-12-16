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
	// KindDirLink is a directory linked into the home dir as one
	// symlink, in both modes. Nothing is merged or copied into it.
	KindDirLink
)

// Item is one synced member of a Target.
type Item struct {
	// HomeRel is the slash-separated path under Target.HomeDir, e.g.
	// "skills". It may climb out of HomeDir with "..", as Codex's
	// "../.agents/skills" does, but Validate refuses one that resolves
	// outside Target.Home.
	HomeRel string
	// RepoRel is the slash-separated path under the config repo, e.g.
	// "shared_config/.agents/skills".
	RepoRel string
	// LegacyRepoRel is optional. It names where the merge base lived
	// before this item moved. It is read only when this target has no
	// last-sync-commit and Target.LegacyStateDir holds one.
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
	// Home is the user's home dir. Every item's home path must resolve
	// strictly inside it.
	Home string
	// HomeDir is the agent's home dir, e.g. $HOME/.claude.
	HomeDir string
	// StateDir holds last-sync-commit and decisions.json for this
	// target.
	StateDir string
	// LegacyStateDir is optional. When StateDir has no
	// last-sync-commit, the one in LegacyStateDir is the merge base of
	// every item that sets LegacyRepoRel.
	LegacyStateDir string
	// Items are synced in this order within each kind.
	Items []Item
	// Protected lists slash-separated home-relative globs the engine
	// refuses to read, write, link or back up. A pattern with no slash
	// matches a path component at any depth. "**" matches zero or more
	// components.
	Protected []string
	// Retired lists slash-separated paths under HomeDir that earlier
	// versions of the target synced and this one does not. Every sync
	// removes one that is a symlink into the config repo and moves
	// anything else there to <StateDir>/backup.
	Retired []string
	// LinkEntries makes symlink mode link each linked dir per entry,
	// as copy mode does, instead of linking the whole dir. A whole-dir
	// link would move aside the entries the repo does not own.
	LinkEntries bool
	// BackupFirstSync moves a linked-dir entry that collides with a
	// repo name into <StateDir>/backup on every sync, instead of
	// deleting it, unless the entry is a symlink into the config repo.
	// Such an entry may be the user's own, not the repo's older
	// content, and last-sync-commit cannot tell, since another target
	// may share the home dir.
	BackupFirstSync bool
	// BackupInStateDir sends every backup of a home path to
	// <StateDir>/backup/<YYYYMMDDHHMMSS>/<path under Home>, never to a
	// "<name>.<stamp>.bkp" sibling. Set it when something scans the
	// home dir's parent and would load a sibling backup as a real
	// entry, as Antigravity does with a .bkp dir under plugins/.
	BackupInStateDir bool
	// Legacy marks the frozen Claude sync that runs from
	// shared_config/.claude. It keeps the "claude_setup:" progress
	// prefix and the original state-dir README, and it is exempt from
	// the check that refuses a home path linked into the config repo.
	Legacy bool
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
		Name:           "claude",
		ConfigDir:      configDir,
		Home:           home,
		HomeDir:        filepath.Join(home, ".claude"),
		StateDir:       filepath.Join(configDir, filepath.FromSlash(claudeRepoSubdir), ".sync-state"),
		LegacyStateDir: "",
		Items:          items,
		Protected:      DefaultProtected(),
		// Both stay off so the legacy sync keeps its behavior: a
		// whole-dir skills link in symlink mode, and a colliding
		// linked-dir entry deleted.
		LinkEntries:      false,
		BackupFirstSync:  false,
		BackupInStateDir: false,
		Retired:          nil,
		Legacy:           true,
	}
}

// stateRoot holds the state dirs of the targets that are not legacy,
// one subdir per target name, relative to the repo root.
const stateRoot = "shared_config/.sync-state"

// newTarget builds a target whose state dir is under stateRoot and
// whose home dir is <home>/<homeSubdir>.
func newTarget(name, configDir, home, homeSubdir string, items []Item) Target {
	return Target{
		Name:             name,
		ConfigDir:        configDir,
		Home:             home,
		HomeDir:          filepath.Join(home, homeSubdir),
		StateDir:         filepath.Join(configDir, filepath.FromSlash(stateRoot), name),
		LegacyStateDir:   "",
		Items:            items,
		Protected:        DefaultProtected(),
		LinkEntries:      true,
		BackupFirstSync:  true,
		BackupInStateDir: false,
		Retired:          nil,
		Legacy:           false,
	}
}

// Codex returns the Codex target, synced into <home>/.codex. Skills go
// to <home>/.agents/skills, which is reached from there as
// "../.agents/skills". config.toml and hooks.json are not items,
// because the user's copies hold content the repo does not own.
func Codex(configDir, home string) Target {
	return newTarget("codex", configDir, home, ".codex", []Item{
		{HomeRel: "AGENTS.md", RepoRel: "shared_config/.codex/AGENTS.md", LegacyRepoRel: "", Kind: KindFile},
		{HomeRel: "agents", RepoRel: "shared_config/.codex/agents", LegacyRepoRel: "", Kind: KindLinkedDir},
		{HomeRel: "workflows", RepoRel: "shared_config/.codex/workflows", LegacyRepoRel: "", Kind: KindLinkedDir},
		{HomeRel: "rules/melvin.rules", RepoRel: "shared_config/.codex/rules/melvin.rules", LegacyRepoRel: "", Kind: KindFile},
		{HomeRel: "../.agents/skills", RepoRel: "shared_config/.agents/skills", LegacyRepoRel: "", Kind: KindLinkedDir},
	})
}

// geminiPluginsDir is the Antigravity plugins dir under $HOME.
const geminiPluginsDir = ".gemini/config/plugins"

// Gemini returns the Gemini target. Its first item is one link,
// <home>/.gemini/config/plugins/melvin, to the plugin dir in the repo,
// made in both modes. Its second is <home>/.agents/skills, which
// Antigravity reads on its own. It is linked per entry from the same
// repo dir as Codex's skills item, so the two syncs leave the same
// tree. The plugin carries no skills of its own, or Antigravity would
// list each skill twice. Antigravity loads every dir under plugins/
// as a plugin, a .bkp one included, so every backup goes to StateDir.
// The melvin-dev-kit plugin dir an earlier version synced is retired.
// The settings file is not an item. See GeminiSettings in the sync
// package.
func Gemini(configDir, home string) Target {
	t := newTarget("gemini", configDir, home, filepath.FromSlash(geminiPluginsDir), []Item{
		{HomeRel: "melvin", RepoRel: "shared_config/.gemini/plugins/melvin", LegacyRepoRel: "", Kind: KindDirLink},
		{HomeRel: "../../../.agents/skills", RepoRel: "shared_config/.agents/skills", LegacyRepoRel: "", Kind: KindLinkedDir},
	})
	t.BackupInStateDir = true
	t.Retired = []string{"melvin-dev-kit"}
	return t
}

// Claude returns the Claude target in the new layout: the generated
// files under shared_config/claude_new and the shared skills under
// shared_config/.agents/skills, synced into <home>/.claude. Its state
// dir is new, so every item except the linked dirs names its old path
// under shared_config/.claude, and the legacy state dir supplies the
// base SHA for that path on its first sync. There is no hooks item, because
// settings.json calls each hook by its repo path.
func Claude(configDir, home string) Target {
	const repo = "shared_config/claude_new"
	item := func(name string, kind ItemKind) Item {
		return Item{
			HomeRel:       name,
			RepoRel:       repo + "/" + name,
			LegacyRepoRel: claudeRepoSubdir + "/" + name,
			Kind:          kind,
		}
	}
	t := newTarget("claude", configDir, home, ".claude", []Item{
		item("settings.json", KindSettings),
		item("CLAUDE.md", KindFile),
		item("AGENTS.md", KindFile),
		{HomeRel: "skills", RepoRel: "shared_config/.agents/skills", LegacyRepoRel: "", Kind: KindLinkedDir},
		{HomeRel: "workflows", RepoRel: repo + "/workflows", LegacyRepoRel: "", Kind: KindLinkedDir},
		item("agents", KindMergedDir),
		item("commands", KindMergedDir),
	})
	t.LegacyStateDir = ClaudeLegacy(configDir, home).StateDir
	return t
}

// Label is the prefix of the engine's progress lines for t. The legacy
// target keeps "claude_setup", which the sync has always printed.
func (t Target) Label() string {
	if t.Legacy {
		return "claude_setup"
	}
	return t.Name
}

// Validate returns an error wrapping ErrInvalidTarget when t cannot be
// run. That is a target with no items, or an empty ConfigDir, Home,
// HomeDir or StateDir, which covers the zero value. It is also a
// StateDir or LegacyStateDir that is not an absolute path strictly
// inside ConfigDir. It is also an item with an empty or absolute
// path, a repo path that leaves ConfigDir, or a home path that does
// not resolve strictly inside Home or that resolves to HomeDir itself.
// It is also a Retired path that is not strictly inside HomeDir, or
// that names an item's home path.
func (t Target) Validate() error {
	var problem string
	switch {
	case t.ConfigDir == "":
		problem = "empty ConfigDir"
	case t.Home == "":
		problem = "empty Home"
	case t.HomeDir == "":
		problem = "empty HomeDir"
	case t.StateDir == "":
		problem = "empty StateDir"
	case len(t.Items) == 0:
		problem = "no items"
	case !insideDir(t.Home, t.HomeDir):
		problem = "HomeDir " + t.HomeDir + " is not inside " + t.Home
	case !filepath.IsAbs(t.StateDir) || !insideDir(t.ConfigDir, t.StateDir):
		problem = "StateDir " + t.StateDir + " is not an absolute path inside " + t.ConfigDir
	case t.LegacyStateDir != "" && (!filepath.IsAbs(t.LegacyStateDir) || !insideDir(t.ConfigDir, t.LegacyStateDir)):
		problem = "LegacyStateDir " + t.LegacyStateDir + " is not an absolute path inside " + t.ConfigDir
	default:
		problem = t.itemProblem()
	}
	if problem == "" {
		return nil
	}
	return fmt.Errorf("target %q: %s: %w", t.Name, problem, ErrInvalidTarget)
}

// itemProblem describes the first item Validate refuses, or returns ""
// when every item is valid.
func (t Target) itemProblem() string {
	for _, it := range t.Items {
		switch {
		case it.HomeRel == "" || path.IsAbs(it.HomeRel) || filepath.IsAbs(it.HomeRel):
			return fmt.Sprintf("item %q: HomeRel must be a relative path", it.HomeRel)
		case !insideDir(t.Home, filepath.Join(t.HomeDir, filepath.FromSlash(it.HomeRel))):
			return fmt.Sprintf("item %q: resolves outside %s", it.HomeRel, t.Home)
		case filepath.Join(t.HomeDir, filepath.FromSlash(it.HomeRel)) == filepath.Clean(t.HomeDir):
			return fmt.Sprintf("item %q: resolves to HomeDir itself", it.HomeRel)
		case !filepath.IsLocal(filepath.FromSlash(it.RepoRel)):
			return fmt.Sprintf("item %q: RepoRel %q must stay inside ConfigDir", it.HomeRel, it.RepoRel)
		case it.LegacyRepoRel != "" && !filepath.IsLocal(filepath.FromSlash(it.LegacyRepoRel)):
			return fmt.Sprintf("item %q: LegacyRepoRel %q must stay inside ConfigDir", it.HomeRel, it.LegacyRepoRel)
		}
	}
	for _, r := range t.Retired {
		if !filepath.IsLocal(filepath.FromSlash(r)) || path.Clean(filepath.ToSlash(r)) == "." {
			return fmt.Sprintf("retired %q: must be a path strictly inside HomeDir", r)
		}
		for _, it := range t.Items {
			if path.Clean(filepath.ToSlash(r)) == path.Clean(it.HomeRel) {
				return fmt.Sprintf("retired %q: is the home path of an item", r)
			}
		}
	}
	return ""
}

// insideDir reports whether p is strictly below dir, comparing the
// cleaned paths. dir itself is not inside. The check is lexical, so a
// symlink under dir that points elsewhere is not detected.
func insideDir(dir, p string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(p))
	return err == nil && rel != "." && filepath.IsLocal(rel)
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
