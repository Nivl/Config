package gen

import (
	"encoding/json"
	"fmt"

	"github.com/Nivl/config/internal/agents/permset"
)

// ClaudeSettings builds Claude's settings.json from the base settings, the
// effective permission lists, the additional directories and the hook registry.
// Keys other than permissions and hooks pass through from base unchanged.
func ClaudeSettings(base []byte, eff permset.Lists, addDirs []string, reg []HookEntry) ([]byte, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(base, &top); err != nil {
		return nil, fmt.Errorf("parse base settings: %w", err)
	}
	perms := map[string]json.RawMessage{}
	if raw, ok := top["permissions"]; ok {
		if err := json.Unmarshal(raw, &perms); err != nil {
			return nil, fmt.Errorf("parse base permissions: %w", err)
		}
	}
	for key, list := range map[string][]string{
		"allow": eff.Allow, "ask": eff.Ask, "deny": eff.Deny, "additionalDirectories": addDirs,
	} {
		if list == nil {
			list = []string{}
		}
		raw, err := json.Marshal(list)
		if err != nil {
			return nil, fmt.Errorf("marshal %s: %w", key, err)
		}
		perms[key] = raw
	}
	permsRaw, err := json.Marshal(perms)
	if err != nil {
		return nil, fmt.Errorf("marshal permissions: %w", err)
	}
	top["permissions"] = permsRaw
	hooksRaw, err := json.Marshal(claudeHooks(reg))
	if err != nil {
		return nil, fmt.Errorf("marshal hooks: %w", err)
	}
	top["hooks"] = hooksRaw
	out, err := marshalIndent(top)
	if err != nil {
		return nil, fmt.Errorf("render settings: %w", err)
	}
	return out, nil
}
