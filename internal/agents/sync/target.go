package sync

import "github.com/Nivl/config/internal/agents/sync/target"

// ItemKind selects how the engine syncs an Item. See target.ItemKind.
type ItemKind = target.ItemKind

// Item is one synced member of a Target. See target.Item.
type Item = target.Item

// Target is one agent's sync. See target.Target.
type Target = target.Target

const (
	// KindSettings is a JSON settings file, 3-way merged key by key.
	KindSettings = target.KindSettings
	// KindFile is a single file, 3-way merged as bytes.
	KindFile = target.KindFile
	// KindLinkedDir is a directory whose top-level entries are each
	// symlinked into the home dir.
	KindLinkedDir = target.KindLinkedDir
	// KindMergedDir is a directory whose files are each 3-way merged.
	KindMergedDir = target.KindMergedDir
	// KindDirLink is a directory linked into the home dir as one
	// symlink, in both modes.
	KindDirLink = target.KindDirLink
)

// ErrProtectedPath is returned when the sync would touch a path on a
// Target's Protected list.
var ErrProtectedPath = target.ErrProtectedPath

// ErrInvalidTarget is returned by Sync for a Target it cannot run. See
// target.ErrInvalidTarget.
var ErrInvalidTarget = target.ErrInvalidTarget

// CodexTarget returns the Codex target, synced into <home>/.codex and
// <home>/.agents/skills. See target.Codex.
func CodexTarget(configDir, home string) Target {
	return target.Codex(configDir, home)
}

// GeminiTarget returns the Gemini target, one link at
// <home>/.gemini/config/plugins/melvin to the repo's plugin dir and
// the shared skills linked per entry into <home>/.agents/skills, with
// every backup in its StateDir. See target.Gemini.
func GeminiTarget(configDir, home string) Target {
	return target.Gemini(configDir, home)
}

// ClaudeTarget returns the Claude target, whose first sync can take
// its merge base from the state an older layout left. See
// target.Claude.
func ClaudeTarget(configDir, home string) Target {
	return target.Claude(configDir, home)
}
