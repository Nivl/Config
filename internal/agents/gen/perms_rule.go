package gen

import (
	"path/filepath"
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
	reasonShellMeta     = "quotes, backticks, backslashes, $, =, |, &, ;, < and > cannot be matched by a command prefix"
	reasonExact         = "exact-match rule, but the target matches by prefix only"
	reasonAlwaysGap     = "can print a token or rewrite the agent permissions"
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

// bashMetaChars are characters whose meaning a prefix match cannot keep.
const bashMetaChars = "\"'`$=|&;<>\\"

// bashTokens turns a Bash rule argument into command tokens. A final "*" token
// is dropped because both targets match by prefix. A non-empty reason means
// the rule is a gap. An allow rule with no trailing "*" is an exact match in
// Claude, so it is a gap for a prefix-only target. An ask or deny rule of that
// shape stays a prefix rule, which is the stricter reading.
func bashTokens(arg, list string) (tokens []string, reason string) {
	if strings.ContainsAny(arg, bashMetaChars) {
		return nil, reasonShellMeta
	}
	tokens = strings.Fields(arg)
	exact := true
	if n := len(tokens); n > 0 && tokens[n-1] == "*" {
		tokens = tokens[:n-1]
		exact = false
	}
	if len(tokens) == 0 {
		return nil, reasonMidWildcard
	}
	for _, t := range tokens {
		if strings.Contains(t, "*") {
			return nil, reasonMidWildcard
		}
	}
	if list != "allow" {
		return tokens, ""
	}
	if exact {
		return nil, reasonExact
	}
	if isAlwaysGap(tokens) {
		return nil, reasonAlwaysGap
	}
	return tokens, ""
}

// isAlwaysGap reports whether an allow prefix is never translated. `gh auth`
// reaches `gh auth status --show-token`, which prints the token, and
// `melvin-config` can rewrite the agent's own permissions.
func isAlwaysGap(tokens []string) bool {
	first := filepath.Base(tokens[0])
	if first == "melvin-config" {
		return true
	}
	return first == "gh" && len(tokens) > 1 && tokens[1] == "auth"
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
