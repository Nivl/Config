package sync

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Nivl/config/internal/managedblock"
)

// ownedHookMarker is the path fragment that marks a hook command as
// this repo's. It matches the generated "$HOME/.melvin/config/..." form
// and the same path with $HOME expanded.
const ownedHookMarker = "/.melvin/config/shared_config/"

// pilotHookMarker is the path fragment of the old Codex pilot's hooks.
// The merge drops them, like the repo's own hooks, and CodexHooks reports
// each one it removed.
const pilotHookMarker = "/.codex/claude-migration/"

// CodexHooksRetrust is printed after hooks.json changes. Codex keys
// hook trust by position in [hooks.state], so a changed list needs a
// new trust.
const CodexHooksRetrust = "Codex hooks changed. Open Codex and re-trust the hooks in /hooks."

// jsonMember is one key/value pair of a JSON object.
type jsonMember struct {
	// Value is a jsonObject, []any or a scalar.
	Value any
	// Key is the member name.
	Key string
}

// jsonObject is a JSON object that keeps its member order, so foreign
// entries are written back as they were.
type jsonObject []jsonMember

// get returns the value of key and whether it is present.
func (o jsonObject) get(key string) (any, bool) {
	for _, m := range o {
		if m.Key == key {
			return m.Value, true
		}
	}
	return nil, false
}

// set replaces the value of key, or appends the member.
func (o jsonObject) set(key string, v any) jsonObject {
	for i := range o {
		if o[i].Key == key {
			o[i].Value = v
			return o
		}
	}
	return append(o, jsonMember{Key: key, Value: v})
}

// MergeHooksJSON keeps every hook entry whose command contains neither "/.melvin/config/shared_config/"
// nor "/.codex/claude-migration/", drops the others, and adds the generated ones, in generated order after foreign entries.
//
// A hook entry is one element of a group's "hooks" array, and a group
// is one element of an event's array under the top-level "hooks"
// object. Every owned or pilot entry is dropped and every generated group
// is appended to its event, so a rerun gives the same bytes. A group left
// empty by the drop goes, and so does an event left empty. Every other
// key, at any level, is kept in its order. Empty existing input counts
// as {}. The output is indented by two spaces and ends in a newline.
func MergeHooksJSON(existing, generated []byte) ([]byte, error) {
	merged, _, err := mergeHooks(existing, generated)
	return merged, err
}

// removedPilotHook is one pilot hook dropped by mergeHooks.
type removedPilotHook struct {
	// Event is the hooks.json event the hook sat under.
	Event string
}

// mergeHooks is MergeHooksJSON plus the pilot hooks it dropped, in file order.
func mergeHooks(existing, generated []byte) ([]byte, []removedPilotHook, error) {
	var pilots []removedPilotHook
	root, err := decodeHooksRoot(existing, "existing hooks.json")
	if err != nil {
		return nil, nil, err
	}
	gen, err := decodeHooksRoot(generated, "generated hooks.json")
	if err != nil {
		return nil, nil, err
	}
	events, err := hooksObject(root, "existing hooks.json")
	if err != nil {
		return nil, nil, err
	}
	genEvents, err := hooksObject(gen, "generated hooks.json")
	if err != nil {
		return nil, nil, err
	}

	kept := jsonObject{}
	for _, ev := range events {
		groups, ok := ev.Value.([]any)
		if !ok {
			kept = append(kept, ev)
			continue
		}
		next, dropped := dropOwnedGroups(groups, ev.Key, &pilots)
		if dropped && len(next) == 0 {
			continue
		}
		kept = append(kept, jsonMember{Key: ev.Key, Value: next})
	}
	for _, ev := range genEvents {
		genGroups, ok := ev.Value.([]any)
		if !ok {
			return nil, nil, fmt.Errorf("generated hooks.json: event %q is not an array", ev.Key)
		}
		cur, present := kept.get(ev.Key)
		if !present {
			kept = append(kept, jsonMember{Key: ev.Key, Value: genGroups})
			continue
		}
		curGroups, ok := cur.([]any)
		if !ok {
			return nil, nil, fmt.Errorf("existing hooks.json: event %q is not an array", ev.Key)
		}
		kept = kept.set(ev.Key, append(curGroups, genGroups...))
	}
	root = root.set("hooks", kept)
	out, err := encodeJSON(root)
	if err != nil {
		return nil, nil, err
	}
	return out, pilots, nil
}

// dropOwnedGroups removes owned and pilot entries from each group of
// event, appending each pilot entry to pilots. A group that held only
// dropped entries is removed. dropped reports whether anything went.
func dropOwnedGroups(groups []any, event string, pilots *[]removedPilotHook) (out []any, dropped bool) {
	out = []any{}
	for _, g := range groups {
		obj, ok := g.(jsonObject)
		if !ok {
			out = append(out, g)
			continue
		}
		v, _ := obj.get("hooks")
		entries, ok := v.([]any)
		if !ok {
			out = append(out, g)
			continue
		}
		keptEntries := []any{}
		for _, e := range entries {
			if hookCommandHas(e, ownedHookMarker) {
				dropped = true
				continue
			}
			if hookCommandHas(e, pilotHookMarker) {
				dropped = true
				*pilots = append(*pilots, removedPilotHook{Event: event})
				continue
			}
			keptEntries = append(keptEntries, e)
		}
		if len(keptEntries) == 0 && len(entries) > 0 {
			continue
		}
		out = append(out, cloneObject(obj).set("hooks", keptEntries))
	}
	return out, dropped
}

// cloneObject returns a copy of o, so set does not write into
// the decoded input.
func cloneObject(o jsonObject) jsonObject {
	return append(jsonObject{}, o...)
}

// hookCommand returns a hook entry's command, or "" when it has none.
func hookCommand(e any) string {
	obj, ok := e.(jsonObject)
	if !ok {
		return ""
	}
	v, _ := obj.get("command")
	cmd, _ := v.(string)
	return cmd
}

// hookCommandHas reports whether a hook entry's command contains marker.
func hookCommandHas(e any, marker string) bool {
	return strings.Contains(hookCommand(e), marker)
}

// decodeHooksRoot decodes data as a JSON object, treating empty input
// as an empty object.
func decodeHooksRoot(data []byte, what string) (jsonObject, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return jsonObject{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := decodeOrdered(dec)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", what, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("decode %s: trailing data after the top-level value", what)
	}
	obj, ok := v.(jsonObject)
	if !ok {
		return nil, fmt.Errorf("decode %s: top level is not an object", what)
	}
	return obj, nil
}

// hooksObject returns the "hooks" member of root, or an empty object
// when it is absent.
func hooksObject(root jsonObject, what string) (jsonObject, error) {
	v, ok := root.get("hooks")
	if !ok {
		return jsonObject{}, nil
	}
	obj, ok := v.(jsonObject)
	if !ok {
		return nil, fmt.Errorf("%s: \"hooks\" is not an object", what)
	}
	return obj, nil
}

// decodeOrdered reads one JSON value from dec. Objects come back as
// jsonObject, arrays as []any and scalars as the decoder gives them,
// with numbers as json.Number.
func decodeOrdered(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("read token: %w", err)
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return tok, nil
	}
	switch delim {
	case '{':
		obj := jsonObject{}
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return nil, fmt.Errorf("read key: %w", err)
			}
			key, ok := keyTok.(string)
			if !ok {
				return nil, errors.New("object key is not a string")
			}
			v, err := decodeOrdered(dec)
			if err != nil {
				return nil, err
			}
			obj = append(obj, jsonMember{Key: key, Value: v})
		}
		if _, err := dec.Token(); err != nil {
			return nil, fmt.Errorf("read object end: %w", err)
		}
		return obj, nil
	case '[':
		arr := []any{}
		for dec.More() {
			v, err := decodeOrdered(dec)
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		}
		if _, err := dec.Token(); err != nil {
			return nil, fmt.Errorf("read array end: %w", err)
		}
		return arr, nil
	default:
		return nil, fmt.Errorf("unexpected delimiter %q", delim)
	}
}

// encodeJSON writes v with two-space indent and a trailing newline,
// without the HTML escaping encoding/json applies by default, so a
// command holding "&&" stays readable.
func encodeJSON(v any) ([]byte, error) {
	var b bytes.Buffer
	if err := writeJSON(&b, v, ""); err != nil {
		return nil, err
	}
	b.WriteByte('\n')
	return b.Bytes(), nil
}

// writeJSON writes v at the given indent.
func writeJSON(b *bytes.Buffer, v any, indent string) error {
	inner := indent + "  "
	switch val := v.(type) {
	case jsonObject:
		if len(val) == 0 {
			b.WriteString("{}")
			return nil
		}
		b.WriteString("{\n")
		for i, m := range val {
			b.WriteString(inner)
			if err := writeScalar(b, m.Key); err != nil {
				return err
			}
			b.WriteString(": ")
			if err := writeJSON(b, m.Value, inner); err != nil {
				return err
			}
			if i < len(val)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(indent + "}")
	case []any:
		if len(val) == 0 {
			b.WriteString("[]")
			return nil
		}
		b.WriteString("[\n")
		for i, e := range val {
			b.WriteString(inner)
			if err := writeJSON(b, e, inner); err != nil {
				return err
			}
			if i < len(val)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(indent + "]")
	default:
		return writeScalar(b, val)
	}
	return nil
}

// writeScalar writes one JSON scalar with HTML escaping off.
func writeScalar(b *bytes.Buffer, v any) error {
	var tmp bytes.Buffer
	enc := json.NewEncoder(&tmp)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("encode value: %w", err)
	}
	b.Write(bytes.TrimRight(tmp.Bytes(), "\n"))
	return nil
}

// ExpandHomeInHooks replaces each literal $HOME in the generated
// hooks.json with home, JSON-escaped. The committed file keeps $HOME
// so it is the same on every machine. home must be absolute.
func ExpandHomeInHooks(generated []byte, home string) ([]byte, error) {
	if !filepath.IsAbs(home) {
		return nil, fmt.Errorf("expand $HOME in hooks.json: home %q is not absolute", home)
	}
	quoted, err := json.Marshal(home)
	if err != nil {
		return nil, fmt.Errorf("encode home: %w", err)
	}
	escaped := quoted[1 : len(quoted)-1]
	return bytes.ReplaceAll(generated, []byte("$HOME"), escaped), nil
}

// CodexHooks writes the merge of path and generated, with $HOME
// expanded to home, to path, and prints CodexHooksRetrust on out when
// the hooks changed. When the merge equals the existing file once both
// are re-encoded, nothing is written, so a file only formatted
// differently is left alone and no re-trust is asked for.
//
// Before a write over an existing file, the original is copied to
// <path>.<YYYYMMDDHHMMSS>.bkp, mode 0600, as CodexConfig does. Each
// pilot hook the merge removes, meaning a command containing
// pilotHookMarker, gets one line on opts.Out, dry run included. That
// line and the reporter text show a foreign command only as ***.
func CodexHooks(path string, generated []byte, home string, opts UpsertOpts, out io.Writer) error {
	expanded, err := ExpandHomeInHooks(generated, home)
	if err != nil {
		return err
	}
	existing, err := os.ReadFile(path) //nolint:gosec // the caller's ~/.codex/hooks.json, read by design
	missing := errors.Is(err, os.ErrNotExist)
	if err != nil && !missing {
		return fmt.Errorf("read %s: %w", path, err)
	}
	merged, pilots, err := mergeHooks(existing, expanded)
	if err != nil {
		return fmt.Errorf("merge %s: %w", path, err)
	}
	if opts.Out != nil {
		for _, p := range pilots {
			_, _ = fmt.Fprintf(opts.Out, "codex hooks: removed pilot hook %s: %s\n", p.Event, maskedCommand)
		}
	}
	if !missing {
		root, err := decodeHooksRoot(existing, path)
		if err != nil {
			return err
		}
		reencoded, err := encodeJSON(root)
		if err != nil {
			return err
		}
		if bytes.Equal(reencoded, merged) {
			opts.Reporter.FileNoOp(path, "codex hooks in sync")
			return nil
		}
	}
	opts.Reporter.FileChange(path, maskHooks(existing), maskHooks(merged), "codex hooks merge")
	if opts.DryRun {
		return nil
	}
	perm := os.FileMode(0o644)
	if !missing {
		if _, err := writeNewPrivate(path, existing, time.Now()); err != nil {
			return err
		}
		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("stat %s: %w", path, err)
		}
		perm = info.Mode().Perm()
	} else if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("mkdir %s: %w", filepath.Dir(path), err)
	}
	if err := managedblock.WriteFileAtomic(path, string(merged), perm); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	_, _ = fmt.Fprintln(out, CodexHooksRetrust)
	return nil
}

// maskedCommand stands in for a hook command this repo does not own. A
// user's command can inline a token, and the reporter's diff and the
// pilot lines are printed.
const maskedCommand = "***"

// maskHooks returns data for the reporter with the command of every hook
// entry that lacks ownedHookMarker replaced by maskedCommand. The owned
// commands stay readable, since they name scripts in this repo. Input
// that does not decode is shown as maskedCommand alone.
func maskHooks(data []byte) []byte {
	root, err := decodeHooksRoot(data, "hooks.json")
	if err != nil {
		return []byte(maskedCommand + "\n")
	}
	events, err := hooksObject(root, "hooks.json")
	if err != nil {
		return []byte(maskedCommand + "\n")
	}
	for _, ev := range events {
		groups, _ := ev.Value.([]any)
		for _, g := range groups {
			obj, _ := g.(jsonObject)
			v, _ := obj.get("hooks")
			entries, _ := v.([]any)
			for i, e := range entries {
				entry, ok := e.(jsonObject)
				if !ok || hookCommandHas(entry, ownedHookMarker) {
					continue
				}
				if _, has := entry.get("command"); has {
					entries[i] = entry.set("command", maskedCommand)
				}
			}
		}
	}
	out, err := encodeJSON(root)
	if err != nil {
		return []byte(maskedCommand + "\n")
	}
	return out
}
