// Package permset models shared_config/.agents/permissions.json, the single
// source the per-agent permission translators read.
package permset

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

// Agent names one agent a permission set can target.
type Agent string

const (
	// Claude is Claude Code.
	Claude Agent = "claude"
	// Codex is the Codex CLI.
	Codex Agent = "codex"
	// Gemini is Gemini (Antigravity).
	Gemini Agent = "gemini"
)

// Lists holds the three permission lists in Claude rule syntax, for example
// Bash(...), Read(...), WebFetch(domain:...) and Skill(...).
type Lists struct {
	// Allow is the auto-approve list.
	Allow []string `json:"allow"`
	// Ask is the prompt-each-time list.
	Ask []string `json:"ask"`
	// Deny is the auto-reject list.
	Deny []string `json:"deny"`
}

// File is the in-memory form of permissions.json.
type File struct {
	// Shared rules apply to every agent.
	Shared Lists `json:"shared"`
	// PerAgent rules apply to one agent, keyed "claude", "codex" or "gemini".
	PerAgent map[Agent]Lists `json:"per_agent"` //nolint:tagliatelle // snake_case key is the documented permissions.json schema
	// AdditionalDirectories are extra workspace roots, spelled as in Claude settings.
	AdditionalDirectories []string `json:"additionalDirectories"`
}

// Load reads and parses the permissions file at path.
func Load(path string) (*File, error) {
	data, err := os.ReadFile(path) //nolint:gosec // caller-supplied path to a project-tracked file
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &f, nil
}

// Save writes the file to path with sorted, deduplicated lists, 2-space
// indentation, sorted map keys and a trailing newline.
func (f *File) Save(path string) error {
	data, err := f.Marshal()
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil { //nolint:gosec // conventional config-file perms
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// Marshal returns the bytes Save writes.
func (f *File) Marshal() ([]byte, error) {
	out := File{
		Shared:                normalize(f.Shared),
		PerAgent:              make(map[Agent]Lists, len(f.PerAgent)),
		AdditionalDirectories: sortedUnique(f.AdditionalDirectories),
	}
	for a, l := range f.PerAgent {
		out.PerAgent[a] = normalize(l)
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal permissions: %w", err)
	}
	return append(bytes.TrimRight(data, "\n"), '\n'), nil
}

// Effective returns the union of Shared and PerAgent[a], per list, sorted and
// deduplicated.
func (f *File) Effective(a Agent) Lists {
	per := f.PerAgent[a]
	return Lists{
		Allow: sortedUnique(append(append([]string(nil), f.Shared.Allow...), per.Allow...)),
		Ask:   sortedUnique(append(append([]string(nil), f.Shared.Ask...), per.Ask...)),
		Deny:  sortedUnique(append(append([]string(nil), f.Shared.Deny...), per.Deny...)),
	}
}

// normalize sorts and dedupes each list of l.
func normalize(l Lists) Lists {
	return Lists{Allow: sortedUnique(l.Allow), Ask: sortedUnique(l.Ask), Deny: sortedUnique(l.Deny)}
}

// sortedUnique returns a sorted, deduplicated copy of in. It is never nil, so
// empty lists marshal as [] rather than null.
func sortedUnique(in []string) []string {
	out := append([]string{}, in...)
	sort.Strings(out)
	w := 0
	for r := range out {
		if r > 0 && out[r] == out[r-1] {
			continue
		}
		out[w] = out[r]
		w++
	}
	return out[:w]
}
