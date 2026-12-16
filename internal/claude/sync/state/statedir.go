package state

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Nivl/config/internal/agents/sync/target"
)

// readmeContent is the first-run documentation written to the legacy
// target's StateDir/README.md.
const readmeContent = `This directory is gitignored and managed by melvin-config.

- last-sync-commit : repo SHA at last successful Claude config sync. Used as
  the base for 3-way merges of settings.json and the agents/commands
  directories. skills/ is symlinked per entry, not merged, so it never
  consults this SHA.
- decisions.json   : remembered "always keep local" / "always take remote"
  choices per conflict path. Delete this file to clear all remembered choices.

Wiping this directory forces a re-prompt on every divergent key/file the
next time melvin-config setup runs.
`

// targetReadmeFormat is the first-run README.md of a target that is
// not legacy. The verbs are the target name, its 3-way merged items
// and its linked dirs.
const targetReadmeFormat = `This directory is gitignored and managed by melvin-config.

- last-sync-commit : repo SHA at the last successful %s config sync. Used
  as the base for 3-way merges of %s. %s
- decisions.json   : remembered "always keep local" / "always take remote"
  choices per conflict path. Delete this file to clear all remembered choices.
- backup/          : what the sync moved aside, by timestamp.

Wiping this directory forces a re-prompt on every divergent key/file the
next time melvin-config agents sync runs.
`

// readmeFor returns the README.md text for p's target. The legacy
// target keeps readmeContent byte for byte.
func readmeFor(p Paths) string {
	if p.Target.Legacy || p.Target.Name == "" {
		return readmeContent
	}
	var merged, linked, whole []string
	for _, it := range p.Target.Items {
		switch it.Kind {
		case target.KindLinkedDir:
			linked = append(linked, it.HomeRel+"/")
		case target.KindDirLink:
			whole = append(whole, it.HomeRel+"/")
		case target.KindSettings, target.KindFile, target.KindMergedDir:
			merged = append(merged, it.HomeRel)
		}
	}
	mergedText := "nothing"
	if len(merged) > 0 {
		mergedText = strings.Join(merged, ", ")
	}
	var notes []string
	if len(linked) > 0 {
		notes = append(notes, strings.Join(linked, ", ")+" are symlinked per entry, not merged, so they never consult this SHA.")
	}
	if len(whole) > 0 {
		notes = append(notes, strings.Join(whole, ", ")+" are each one symlink into the repo, not merged, so they never consult this SHA.")
	}
	return fmt.Sprintf(targetReadmeFormat, p.Target.Name, mergedText, strings.Join(notes, " "))
}

// initialDecisions is the first-run content for decisions.json.
const initialDecisions = `{"version":1,"settings":{},"files":{}}` + "\n"

// EnsureStateDir creates StateDir if missing, seeds README.md on first
// run, and initializes decisions.json on first run. Idempotent: an
// existing decisions.json or README.md is left alone.
func EnsureStateDir(p Paths) error {
	if err := os.MkdirAll(p.StateDir, 0o755); err != nil { //nolint:gosec // 0755 conventional mkdir -p default
		return fmt.Errorf("create state dir: %w", err)
	}
	readmePath := filepath.Join(p.StateDir, "README.md")
	if _, err := os.Stat(readmePath); os.IsNotExist(err) {
		if err := os.WriteFile(readmePath, []byte(readmeFor(p)), 0o644); err != nil { //nolint:gosec // 0644 seeded file permissions
			return fmt.Errorf("seed README.md: %w", err)
		}
	}
	if _, err := os.Stat(p.DecisionsFile); os.IsNotExist(err) {
		if err := os.WriteFile(p.DecisionsFile, []byte(initialDecisions), 0o644); err != nil { //nolint:gosec // 0644 seeded file permissions
			return fmt.Errorf("seed decisions.json: %w", err)
		}
	}
	return nil
}
