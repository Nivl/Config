package gen

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// hookRoot is where every registered hook file lives, spelled with a literal
// $HOME so committed output holds no machine path.
const hookRoot = "$HOME/.melvin/config/shared_config/"

// HookReg is how one agent registers a hook.
type HookReg struct {
	// Event is the agent's event name, for example PreToolUse.
	Event string `json:"event"`
	// Matcher selects tools. It is empty for events with no matcher.
	Matcher string `json:"matcher,omitempty"`
	// Timeout is the hook timeout in seconds. Zero leaves it unset.
	Timeout int `json:"timeout,omitempty"`
}

// HookEntry is one row of registry.json. An agent field is nil when that agent
// does not register the hook.
type HookEntry struct {
	// Claude is the Claude registration.
	Claude *HookReg `json:"claude,omitempty"`
	// Codex is the Codex registration.
	Codex *HookReg `json:"codex,omitempty"`
	// Gemini is the Gemini registration.
	Gemini *HookReg `json:"gemini,omitempty"`
	// Hook is the hook name.
	Hook string `json:"hook"`
	// File is the hook script path relative to shared_config.
	File string `json:"file"`
}

// ParseRegistry parses the bytes of registry.json.
func ParseRegistry(data []byte) ([]HookEntry, error) {
	var reg []HookEntry
	if err := json.Unmarshal(data, &reg); err != nil {
		return nil, fmt.Errorf("parse hook registry: %w", err)
	}
	return reg, nil
}

// hookCmd is one command in a hook registration.
type hookCmd struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout,omitempty"`
}

// hookGroup is one matcher block holding commands.
type hookGroup struct {
	Matcher string    `json:"matcher,omitempty"`
	Hooks   []hookCmd `json:"hooks"`
}

// group builds the matcher block for one registration.
func group(reg *HookReg, command string) hookGroup {
	return hookGroup{Matcher: reg.Matcher, Hooks: []hookCmd{{Type: "command", Command: command, Timeout: reg.Timeout}}}
}

// byEvent groups the blocks of one agent by event name, in registry order.
// pick returns the agent's registration and the command to run, or nil.
func byEvent(reg []HookEntry, pick func(HookEntry) (*HookReg, string)) map[string][]hookGroup {
	out := map[string][]hookGroup{}
	for _, e := range reg {
		r, cmd := pick(e)
		if r == nil {
			continue
		}
		out[r.Event] = append(out[r.Event], group(r, cmd))
	}
	return out
}

// claudeHooks groups the Claude registrations by event.
func claudeHooks(reg []HookEntry) map[string][]hookGroup {
	return byEvent(reg, func(e HookEntry) (*HookReg, string) {
		return e.Claude, hookRoot + e.File
	})
}

// codexCommand is the command Codex runs for a hook.
func codexCommand(e HookEntry, agent string) string {
	return "python3 " + hookRoot + e.File + " --agent " + agent
}

// marshalIndent renders v with 2-space indent, no HTML escaping and a trailing newline.
func marshalIndent(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("encode json: %w", err)
	}
	return buf.Bytes(), nil
}

// CodexHooks renders the Codex hooks.json for the hooks that register for Codex.
func CodexHooks(reg []HookEntry) []byte {
	events := byEvent(reg, func(e HookEntry) (*HookReg, string) {
		return e.Codex, codexCommand(e, "codex")
	})
	out, err := marshalIndent(map[string]any{"hooks": events})
	if err != nil {
		return nil // the input holds only strings and ints, which always encode
	}
	return out
}

// GeminiHooks renders the melvin-dev-kit hooks.json, keyed by hook name, for the
// hooks that register for Gemini.
func GeminiHooks(reg []HookEntry) []byte {
	out := map[string]map[string][]hookGroup{}
	for _, e := range reg {
		if e.Gemini == nil {
			continue
		}
		out[e.Hook] = map[string][]hookGroup{e.Gemini.Event: {group(e.Gemini, codexCommand(e, "gemini"))}}
	}
	data, err := marshalIndent(out)
	if err != nil {
		return nil // the input holds only strings and ints, which always encode
	}
	return data
}
