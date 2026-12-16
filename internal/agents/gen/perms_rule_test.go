package gen

import "github.com/Nivl/config/internal/agents/permset"

// lists builds a permset.Lists with no ask rules.
func lists(allow, deny []string) permset.Lists {
	return permset.Lists{Allow: allow, Ask: nil, Deny: deny}
}
