package sync

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Nivl/config/internal/agents/sync/target"
	"github.com/Nivl/config/internal/managedblock"
)

// GeminiManagedPermissionsFile is the file under the Gemini target's
// StateDir that records the permissions.allow entries the last sync
// wrote, so the next one can tell them from the user's own.
const GeminiManagedPermissionsFile = "managed-permissions.json"

// GeminiSettingsPath returns where Antigravity keeps its settings
// under home.
func GeminiSettingsPath(home string) string {
	return filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
}

// MergeGeminiPermissions sets permissions.allow in existing, a Gemini
// settings.json, to (existing minus prevManaged) plus managed, sorted
// and deduplicated.
//
// A user entry equal to a managed entry is adopted. It counts as
// managed from then on, so it is removed when the generator later drops
// it.
//
// Every other key keeps its value and its place. When permissions.allow
// is already there, only the bytes of its array change, so the rest of
// the file comes back byte for byte. When the list is already right,
// existing comes back unchanged. When permissions or allow is missing
// and the new list is empty, existing also comes back unchanged.
// Otherwise the key is added after the last member of its object and
// the file is written again with two-space indent, which keeps every
// value and the key order but not the original spacing. Empty existing
// counts as {}.
//
// It refuses a file whose top level is not an object, whose
// permissions is not an object, whose allow is not an array of
// strings, or that repeats the permissions or allow key.
func MergeGeminiPermissions(existing []byte, managed, prevManaged []string) ([]byte, error) {
	root, err := decodeHooksRoot(existing, "settings.json")
	if err != nil {
		return nil, err
	}
	perms, hasPerms, err := uniqueMember(root, "permissions")
	if err != nil {
		return nil, err
	}
	var permsObj jsonObject
	if hasPerms {
		obj, ok := perms.(jsonObject)
		if !ok {
			return nil, errors.New("settings.json: \"permissions\" is not an object")
		}
		permsObj = obj
	}
	allowVal, hasAllow, err := uniqueMember(permsObj, "allow")
	if err != nil {
		return nil, err
	}
	var current []string
	if hasAllow {
		current, err = stringList(allowVal)
		if err != nil {
			return nil, err
		}
	}

	next := []string{}
	for _, entry := range current {
		if !slices.Contains(prevManaged, entry) {
			next = append(next, entry)
		}
	}
	next = append(next, managed...)
	slices.Sort(next)
	next = slices.Compact(next)

	if !hasAllow {
		if len(next) == 0 {
			return existing, nil
		}
		permsObj = cloneObject(permsObj).set("allow", anyList(next))
		return encodeJSON(cloneObject(root).set("permissions", permsObj))
	}
	if slices.Equal(current, next) {
		return existing, nil
	}
	start, end, indent, err := allowSpan(existing)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.Write(existing[:start])
	if err := writeJSON(&b, anyList(next), indent); err != nil {
		return nil, err
	}
	b.Write(existing[end:])
	return b.Bytes(), nil
}

// uniqueMember returns the value of key in o and whether it is there.
// A key that appears twice is an error, since readers disagree on
// which copy wins.
func uniqueMember(o jsonObject, key string) (value any, found bool, err error) {
	for _, m := range o {
		if m.Key != key {
			continue
		}
		if found {
			return nil, false, fmt.Errorf("settings.json: %q appears twice", key)
		}
		value, found = m.Value, true
	}
	return value, found, nil
}

// stringList returns v as a list of strings, or an error when v is
// not an array of strings.
func stringList(v any) ([]string, error) {
	arr, ok := v.([]any)
	if !ok {
		return nil, errors.New("settings.json: \"permissions.allow\" is not an array")
	}
	out := make([]string, 0, len(arr))
	for _, e := range arr {
		s, ok := e.(string)
		if !ok {
			return nil, errors.New("settings.json: \"permissions.allow\" holds a value that is not a string")
		}
		out = append(out, s)
	}
	return out, nil
}

// anyList returns list as the []any the JSON writer takes.
func anyList(list []string) []any {
	out := make([]any, 0, len(list))
	for _, s := range list {
		out = append(out, s)
	}
	return out
}

// allowSpan finds the bytes of the permissions.allow value in data. It
// returns the start and end offsets of the value and the indent of the
// line the "allow" key sits on. The caller has already checked that
// both keys are there exactly once and that data is valid JSON.
func allowSpan(data []byte) (start, end int, indent string, err error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if _, err := dec.Token(); err != nil {
		return 0, 0, "", fmt.Errorf("read settings.json: %w", err)
	}
	if err := seekKey(dec, "permissions"); err != nil {
		return 0, 0, "", err
	}
	if _, err := dec.Token(); err != nil {
		return 0, 0, "", fmt.Errorf("read settings.json permissions: %w", err)
	}
	if err := seekKey(dec, "allow"); err != nil {
		return 0, 0, "", err
	}
	keyEnd := int(dec.InputOffset())
	start = keyEnd
	for start < len(data) && (isJSONSpace(data[start]) || data[start] == ':') {
		start++
	}
	if _, err := decodeOrdered(dec); err != nil {
		return 0, 0, "", fmt.Errorf("read settings.json permissions.allow: %w", err)
	}
	end = int(dec.InputOffset())
	lineStart := bytes.LastIndexByte(data[:keyEnd], '\n') + 1
	i := lineStart
	for i < keyEnd && (data[i] == ' ' || data[i] == '\t') {
		i++
	}
	return start, end, string(data[lineStart:i]), nil
}

// seekKey reads members of the object dec is inside until it has read
// the key named key, so the next token is that key's value. Values of
// other keys are skipped.
func seekKey(dec *json.Decoder, key string) error {
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return fmt.Errorf("read settings.json key: %w", err)
		}
		if tok == key {
			return nil
		}
		if _, err := decodeOrdered(dec); err != nil {
			return fmt.Errorf("skip settings.json value: %w", err)
		}
	}
	return fmt.Errorf("settings.json: %q not found", key)
}

// isJSONSpace reports whether c is JSON whitespace.
func isJSONSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// readManagedPermissions reads the list GeminiSettings recorded in
// path. A missing file is an empty list, so a first sync keeps every
// entry already in settings.json.
func readManagedPermissions(path string) ([]string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the target's own state file
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	return list, nil
}

// managedAllow returns permissions.allow from the generated
// settings.managed.json. Any other key is an error, so a key the
// generator adds later is not silently dropped.
func managedAllow(managedSettings []byte) ([]string, error) {
	root, err := decodeHooksRoot(managedSettings, "settings.managed.json")
	if err != nil {
		return nil, err
	}
	for _, m := range root {
		if m.Key != "permissions" {
			return nil, fmt.Errorf("settings.managed.json: key %q is not handled", m.Key)
		}
	}
	perms, _, err := uniqueMember(root, "permissions")
	if err != nil {
		return nil, err
	}
	obj, ok := perms.(jsonObject)
	if !ok {
		return nil, errors.New("settings.managed.json: \"permissions\" is not an object")
	}
	for _, m := range obj {
		if m.Key != "allow" {
			return nil, fmt.Errorf("settings.managed.json: key permissions.%s is not handled", m.Key)
		}
	}
	v, _, err := uniqueMember(obj, "allow")
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, nil
	}
	return stringList(v)
}

// GeminiSettings merges the generated managedSettings, the bytes of
// settings.managed.json, into the settings file at path through
// MergeGeminiPermissions. The previous managed list is read from
// <stateDir>/managed-permissions.json and replaced by the new one
// after the settings write.
//
// Nothing is written when the result equals the file. Before a write
// over an existing file, the original is copied to
// <stateDir>/backup/settings.json.<YYYYMMDDHHMMSS>.bkp, mode 0600 in a
// 0700 dir, with a -N suffix when that name is taken. Both files are
// written as a tempfile plus rename. A path that matches a
// target.DefaultProtected pattern is refused before it is read. In
// dry-run the reporter gets the change and nothing is written. The
// text the reporter gets has the trustedWorkspaces and gcp values
// replaced by "***" (maskGeminiSettings).
func GeminiSettings(path string, managedSettings []byte, stateDir string, opts UpsertOpts) error {
	for _, pattern := range target.DefaultProtected() {
		if target.MatchGlob(pattern, path) {
			return fmt.Errorf("gemini settings %s: %w", path, target.ErrProtectedPath)
		}
	}
	managed, err := managedAllow(managedSettings)
	if err != nil {
		return err
	}
	prevPath := filepath.Join(stateDir, GeminiManagedPermissionsFile)
	prev, err := readManagedPermissions(prevPath)
	if err != nil {
		return err
	}
	existing, err := os.ReadFile(path) //nolint:gosec // the caller's Antigravity settings.json, read by design
	missing := errors.Is(err, os.ErrNotExist)
	if err != nil && !missing {
		return fmt.Errorf("read %s: %w", path, err)
	}
	merged, err := MergeGeminiPermissions(existing, managed, prev)
	if err != nil {
		return fmt.Errorf("merge %s: %w", path, err)
	}
	sortedManaged := slices.Clone(managed)
	slices.Sort(sortedManaged)
	sortedManaged = slices.Compact(sortedManaged)
	prevBytes, err := json.MarshalIndent(nonNil(sortedManaged), "", "  ")
	if err != nil {
		return fmt.Errorf("encode managed permissions: %w", err)
	}
	prevBytes = append(prevBytes, '\n')

	settingsChanged := !bytes.Equal(merged, existing)
	if settingsChanged {
		opts.Reporter.FileChange(path, maskGeminiSettings(existing), maskGeminiSettings(merged), "gemini permissions merge")
	} else {
		opts.Reporter.FileNoOp(path, "gemini permissions in sync")
	}
	if opts.DryRun {
		return nil
	}
	if settingsChanged {
		if err := writeGeminiSettings(path, existing, merged, missing, stateDir); err != nil {
			return err
		}
	}
	current, err := os.ReadFile(prevPath) //nolint:gosec // the target's own state file
	if err == nil && bytes.Equal(current, prevBytes) {
		return nil
	}
	if err := os.MkdirAll(stateDir, 0o755); err != nil { //nolint:gosec // 0755 matches the rest of the state dir
		return fmt.Errorf("mkdir %s: %w", stateDir, err)
	}
	if err := managedblock.WriteFileAtomic(prevPath, string(prevBytes), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", prevPath, err)
	}
	return nil
}

// geminiMaskedKeys are the top-level settings.json keys whose values
// the dry-run diff hides. They hold workspace paths and cloud project
// details, which the diff has no need to show.
var geminiMaskedKeys = []string{"trustedWorkspaces", "gcp"}

// maskGeminiSettings returns data with the value of each top-level
// geminiMaskedKeys member replaced by "***", every other byte kept.
// Text that does not parse as a JSON object is replaced whole, so a
// broken file never reaches the diff unmasked. Empty data stays empty.
func maskGeminiSettings(data []byte) []byte {
	if len(bytes.TrimSpace(data)) == 0 {
		return data
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return []byte("***\n")
	}
	type span struct{ start, end int }
	var spans []span
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return []byte("***\n")
		}
		start := int(dec.InputOffset())
		for start < len(data) && (isJSONSpace(data[start]) || data[start] == ':') {
			start++
		}
		if _, err := decodeOrdered(dec); err != nil {
			return []byte("***\n")
		}
		if key, ok := tok.(string); ok && slices.Contains(geminiMaskedKeys, key) {
			spans = append(spans, span{start, int(dec.InputOffset())})
		}
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		return []byte("***\n")
	}
	out := make([]byte, 0, len(data))
	last := 0
	for _, s := range spans {
		out = append(out, data[last:s.start]...)
		out = append(out, `"***"`...)
		last = s.end
	}
	return append(out, data[last:]...)
}

// writeGeminiSettings backs up the existing settings file into
// stateDir, then writes merged over it with its mode kept. A missing
// file is created at mode 0600 in a 0700 dir.
func writeGeminiSettings(path string, existing, merged []byte, missing bool, stateDir string) error {
	perm := os.FileMode(0o600)
	if missing {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return fmt.Errorf("mkdir %s: %w", filepath.Dir(path), err)
		}
	} else {
		backupDir := filepath.Join(stateDir, "backup")
		if err := os.MkdirAll(backupDir, 0o700); err != nil {
			return fmt.Errorf("mkdir %s: %w", backupDir, err)
		}
		if err := os.Chmod(backupDir, 0o700); err != nil { //nolint:gosec // a dir needs the x bit, and 0700 keeps it private
			return fmt.Errorf("chmod %s: %w", backupDir, err)
		}
		stem := filepath.Join(backupDir, filepath.Base(path))
		if _, err := writeNewPrivate(stem, existing, time.Now()); err != nil {
			return err
		}
		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("stat %s: %w", path, err)
		}
		perm = info.Mode().Perm()
	}
	if err := managedblock.WriteFileAtomic(path, string(merged), perm); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// nonNil returns list, or an empty list for nil, so it encodes as [].
func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}
