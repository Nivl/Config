package gen

import (
	"strings"
)

// Gap records one permission rule an agent cannot express.
type Gap struct {
	// Rule is the rule in Claude syntax.
	Rule string
	// List is the source list, "allow", "ask" or "deny".
	List string
	// Reason says why the agent has no translation.
	Reason string
}

// Gap reasons shared by the translators.
const (
	reasonMidWildcard   = "wildcard anywhere but the end of the command is not supported"
	reasonNoTranslation = "no translation for this rule type"
)

// ruleKind names the tool a Claude permission rule targets.
type ruleKind string

const (
	kindBash     ruleKind = "Bash"
	kindRead     ruleKind = "Read"
	kindWrite    ruleKind = "Write"
	kindEdit     ruleKind = "Edit"
	kindWebFetch ruleKind = "WebFetch"
	kindSkill    ruleKind = "Skill"
)

// parsedRule is a Claude permission rule split into tool and argument.
type parsedRule struct {
	kind ruleKind
	arg  string
}

// parseRule splits "Tool(arg)". It reports false when the rule has no
// parenthesised argument.
func parseRule(rule string) (parsedRule, bool) {
	open := strings.IndexByte(rule, '(')
	if open <= 0 || !strings.HasSuffix(rule, ")") {
		return parsedRule{kind: "", arg: ""}, false
	}
	return parsedRule{kind: ruleKind(rule[:open]), arg: rule[open+1 : len(rule)-1]}, true
}

// bashTokens turns a Bash rule argument into command tokens. A final "*" token
// is dropped because both targets match by prefix. It reports false when a
// wildcard remains anywhere else, or when no token is left.
func bashTokens(arg string) ([]string, bool) {
	tokens := strings.Fields(arg)
	if n := len(tokens); n > 0 && tokens[n-1] == "*" {
		tokens = tokens[:n-1]
	}
	if len(tokens) == 0 {
		return nil, false
	}
	for _, t := range tokens {
		if strings.Contains(t, "*") {
			return nil, false
		}
	}
	return tokens, true
}

// listRules pairs each list name with its rules, in allow, ask, deny order.
func listRules(allow, ask, deny []string) []struct {
	name  string
	rules []string
} {
	return []struct {
		name  string
		rules []string
	}{{"allow", allow}, {"ask", ask}, {"deny", deny}}
}
