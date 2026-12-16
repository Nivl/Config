package gen

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Agent names a block marker may target.
const (
	agentClaude = "claude"
	agentCodex  = "codex"
	agentGemini = "gemini"
)

// bodyAgents lists every agent a body block may name.
var bodyAgents = []string{agentClaude, agentCodex, agentGemini}

var (
	// onlyMarker opens a body block kept for the listed agents only.
	onlyMarker = regexp.MustCompile(`^<!-- agents:only ([a-z,]+) -->$`)
	// endMarker closes a body block.
	endMarker = regexp.MustCompile(`^<!-- agents:end -->$`)
	// tomlKey is the key shape accepted in the codex frontmatter block.
	tomlKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// AgentDef is one custom agent as written in shared_config/.agents/agents.
// The body may hold `<!-- agents:only claude,codex -->` ... `<!-- agents:end -->`
// blocks. A block is kept for the agents it names and dropped for the others.
// Marker lines never reach an output.
type AgentDef struct {
	// Name is the agent's identifier.
	Name string
	// Description tells the host when to use the agent.
	Description string
	// Claude holds the Claude frontmatter keys after name and description.
	Claude map[string]any
	// Codex holds the Codex toml keys between description and developer_instructions.
	Codex map[string]any
	// Body is the agent prompt, with block markers still in place.
	Body string

	// claudeKeys and codexKeys hold the source order of the maps above. A map built by
	// hand has none, and its keys are written sorted.
	claudeKeys []string
	codexKeys  []string
}

// ParseAgentDef reads an agent source file. Its frontmatter has name, description,
// and optional claude and codex maps of scalar values.
func ParseAgentDef(src []byte) (AgentDef, error) {
	var d AgentDef
	s := string(src)
	rest, ok := strings.CutPrefix(s, "---\n")
	if !ok {
		return d, errors.New("parse frontmatter: missing opening ---")
	}
	fm, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return d, errors.New("parse frontmatter: missing closing ---")
	}
	body = strings.TrimPrefix(body, "\n")

	var root yaml.Node
	if err := yaml.Unmarshal([]byte(fm), &root); err != nil {
		return d, fmt.Errorf("decode frontmatter yaml: %w", err)
	}
	if len(root.Content) != 1 || root.Content[0].Kind != yaml.MappingNode {
		return d, errors.New("decode frontmatter yaml: want a mapping")
	}
	m := root.Content[0].Content
	for i := 0; i+1 < len(m); i += 2 {
		key, val := m[i].Value, m[i+1]
		switch key {
		case "name":
			d.Name = val.Value
		case "description":
			d.Description = val.Value
		case agentClaude:
			vals, keys, err := scalarMap(val)
			if err != nil {
				return d, fmt.Errorf("read claude block: %w", err)
			}
			d.Claude, d.claudeKeys = vals, keys
		case agentCodex:
			vals, keys, err := scalarMap(val)
			if err != nil {
				return d, fmt.Errorf("read codex block: %w", err)
			}
			for _, k := range keys {
				if !tomlKey.MatchString(k) {
					return d, fmt.Errorf("read codex block: bad key %q", k)
				}
			}
			d.Codex, d.codexKeys = vals, keys
		default:
			return d, fmt.Errorf("read frontmatter: unknown key %q", key)
		}
	}
	if d.Name == "" || d.Description == "" {
		return d, errors.New("read frontmatter: name and description are required")
	}
	d.Body = body
	for _, agent := range bodyAgents {
		if _, err := renderBody(d.Body, agent); err != nil {
			return d, fmt.Errorf("check body blocks: %w", err)
		}
	}
	return d, nil
}

// scalarMap decodes a YAML mapping of scalar values and returns the keys in source order.
func scalarMap(n *yaml.Node) (vals map[string]any, keys []string, err error) {
	if n.Kind != yaml.MappingNode {
		return nil, nil, errors.New("want a mapping")
	}
	vals = map[string]any{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i].Value, n.Content[i+1]
		if v.Kind != yaml.ScalarNode {
			return nil, nil, fmt.Errorf("key %q: want a scalar value", k)
		}
		var val any
		if decErr := v.Decode(&val); decErr != nil {
			return nil, nil, fmt.Errorf("decode key %q: %w", k, decErr)
		}
		vals[k] = val
		keys = append(keys, k)
	}
	return vals, keys, nil
}

// orderedKeys returns keys in source order, or sorted when no order was recorded.
func orderedKeys(m map[string]any, order []string) []string {
	if len(order) == len(m) {
		return order
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// renderBody keeps the blocks that name agent, drops the rest, and removes every marker line.
func renderBody(body, agent string) (string, error) {
	var sb strings.Builder
	inBlock, keep := false, true
	for raw := range strings.SplitAfterSeq(body, "\n") {
		line := strings.TrimSuffix(raw, "\n")
		if m := onlyMarker.FindStringSubmatch(line); m != nil {
			if inBlock {
				return "", errors.New("nested agents:only block")
			}
			keep = false
			for name := range strings.SplitSeq(m[1], ",") {
				if !isBodyAgent(name) {
					return "", fmt.Errorf("unknown agent %q in agents:only", name)
				}
				if name == agent {
					keep = true
				}
			}
			inBlock = true
			continue
		}
		if endMarker.MatchString(line) {
			if !inBlock {
				return "", errors.New("agents:end without agents:only")
			}
			inBlock, keep = false, true
			continue
		}
		if keep {
			sb.WriteString(raw)
		}
	}
	if inBlock {
		return "", errors.New("agents:only block never closed")
	}
	return sb.String(), nil
}

// isBodyAgent reports whether name is an agent a block may target.
func isBodyAgent(name string) bool {
	return slices.Contains(bodyAgents, name)
}

// mustBody renders a body already checked by ParseAgentDef. A hand-built AgentDef with
// broken markers renders as its raw body.
func mustBody(d AgentDef, agent string) string {
	out, err := renderBody(d.Body, agent)
	if err != nil {
		return d.Body
	}
	return out
}

// ClaudeAgent renders the Claude .md: frontmatter name, description, then d.Claude keys in source order.
func ClaudeAgent(d AgentDef) []byte {
	var sb strings.Builder
	sb.WriteString("---\nname: " + d.Name + "\ndescription: " + d.Description + "\n")
	for _, k := range orderedKeys(d.Claude, d.claudeKeys) {
		sb.WriteString(k + ": " + fmt.Sprint(d.Claude[k]) + "\n")
	}
	sb.WriteString("---\n\n")
	sb.WriteString(mustBody(d, agentClaude))
	return []byte(sb.String())
}

// CodexAgent renders the .toml in the Codex port's field set. The d.Codex keys sit
// between description and developer_instructions.
func CodexAgent(d AgentDef) []byte {
	var sb strings.Builder
	sb.WriteString("name = " + tomlString(d.Name) + "\n")
	sb.WriteString("description = " + tomlString(d.Description) + "\n")
	for _, k := range orderedKeys(d.Codex, d.codexKeys) {
		sb.WriteString(k + " = " + tomlValue(d.Codex[k]) + "\n")
	}
	sb.WriteString("developer_instructions = " + tomlString(strings.Trim(mustBody(d, agentCodex), "\n")) + "\n")
	return []byte(sb.String())
}

// GeminiPersona renders the Gemini port's references/<name>.md: the body alone, no frontmatter.
func GeminiPersona(d AgentDef) []byte {
	return []byte(strings.Trim(mustBody(d, agentGemini), "\n") + "\n")
}

// tomlValue formats a scalar as a toml value.
func tomlValue(v any) string {
	if s, ok := v.(string); ok {
		return tomlString(s)
	}
	return fmt.Sprint(v)
}

// tomlString formats s as a toml basic string.
func tomlString(s string) string {
	var sb strings.Builder
	sb.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			sb.WriteString(`\"`)
		case r == '\\':
			sb.WriteString(`\\`)
		case r == '\n':
			sb.WriteString(`\n`)
		case r == '\t':
			sb.WriteString(`\t`)
		case r == '\r':
			sb.WriteString(`\r`)
		case r < 0x20 || r == 0x7f:
			sb.WriteString(`\u` + strings.ToUpper(fmt.Sprintf("%04x", r)))
		default:
			sb.WriteRune(r)
		}
	}
	sb.WriteByte('"')
	return sb.String()
}
