package gen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Nivl/config/internal/agents/permset"
)

// ReasonPromptDowngrade starts the reason of a Codex gap whose allow rule is
// still written, as a prompt rather than an allow.
const ReasonPromptDowngrade = "written as a prompt, "

// codexDecision maps a Claude list to the Codex prefix_rule decision.
var codexDecision = map[string]string{"allow": "allow", "ask": "prompt", "deny": "forbidden"}

// codexExtraDeny lists read denies the profile carries beyond the Read deny
// rules. They come from the baseline sandbox.filesystem.denyRead, which the
// permission lists do not hold.
var codexExtraDeny = []string{"~/.melvin/config/shared_config/.emacs.d/elpa"}

// codexWorkspaceDeny lists the globs denied under :workspace_roots. The
// existing profile in ~/.codex/config.toml has the same entries.
var codexWorkspaceDeny = []string{
	".env", "**/.env", "*.env", "**/*.env", ".env.*", "**/.env.*",
	"id_rsa", "**/id_rsa", "id_dsa", "**/id_dsa", "id_ecdsa", "**/id_ecdsa",
	"id_ed25519", "**/id_ed25519", ".netrc", "**/.netrc", ".pgpass", "**/.pgpass",
	".git-credentials", "**/.git-credentials", "credentials.json", "**/credentials.json",
	"*service-account*.json", "**/*service-account*.json",
	"*.pem", "**/*.pem", "*.key", "**/*.key", "*.p12", "**/*.p12",
	"*.pfx", "**/*.pfx", "*.p8", "**/*.p8",
}

// CodexRules translates the Bash rules of eff to Codex prefix_rule lines. Every
// other rule is a gap, except Read denies, which CodexProfile carries. An allow
// that a Bash ask or deny narrows, and that Codex does not enforce itself, is
// written as a prompt so the translation fails closed.
func CodexRules(eff permset.Lists) ([]byte, []Gap) {
	var buf bytes.Buffer
	var gaps []Gap
	narrowers := bashNarrowers(eff)
	covered := codexCoveredPaths(eff)
	for _, l := range listRules(eff.Allow, eff.Ask, eff.Deny) {
		for _, rule := range l.rules {
			p, ok := parseRule(rule)
			switch {
			case ok && p.kind == kindBash:
				tokens, reason := bashTokens(p.arg, l.name)
				if reason != "" {
					gaps = append(gaps, Gap{Rule: rule, List: l.name, Reason: reason})
					continue
				}
				decision := codexDecision[l.name]
				if l.name == "allow" {
					if n := firstUncoveredNarrower(tokens, narrowers, covered); n != "" {
						decision = "prompt"
						gaps = append(gaps, Gap{Rule: rule, List: l.name, Reason: ReasonPromptDowngrade + n + " narrows it and Codex does not enforce that rule"})
					}
				}
				fmt.Fprintf(&buf, "prefix_rule(pattern=%s, decision=%q)\n", starlarkList(tokens), decision)
			case ok && p.kind == kindRead && l.name == "deny":
				// Written by CodexProfile.
			default:
				gaps = append(gaps, Gap{Rule: rule, List: l.name, Reason: codexGapReason(p, ok)})
			}
		}
	}
	return buf.Bytes(), gaps
}

// bashNarrowers returns the Bash ask and deny rules of eff, in order.
func bashNarrowers(eff permset.Lists) []narrower {
	var out []narrower
	for _, l := range listRules(nil, eff.Ask, eff.Deny) {
		for _, rule := range l.rules {
			if p, ok := parseRule(rule); ok && p.kind == kindBash {
				out = append(out, narrower{rule: rule, arg: p.arg, list: l.name})
			}
		}
	}
	return out
}

// narrower is one Bash ask or deny rule that may narrow an allow.
type narrower struct {
	rule string
	arg  string
	list string
}

// firstUncoveredNarrower returns the first ask or deny rule that narrows the
// allow prefix and that Codex does not enforce, or "". See narrows for what
// narrows an allow. Codex prefix-matches argv[0] as spelled, so a translated
// rule enforces only an allow whose first token is spelled the same.
func firstUncoveredNarrower(allow []string, ns []narrower, covered map[string]bool) string {
	for _, n := range ns {
		fields := strings.Fields(n.arg)
		if len(fields) == 0 || !narrows(fields[0], allow[0]) {
			continue
		}
		if _, reason := bashTokens(n.arg, n.list); reason == "" && fields[0] == allow[0] {
			continue // Codex writes it as its own prefix_rule for this argv[0].
		}
		if n.list == "deny" && denyCovered(fields, covered) {
			continue
		}
		return n.rule
	}
	return ""
}

// narrows reports whether a rule whose first token is first may narrow an
// allow whose first token is allow0. It does when the token has a wildcard, ends
// in a slash and is a string prefix of allow0, or has allow0's basename.
func narrows(first, allow0 string) bool {
	switch {
	case strings.Contains(first, "*"):
		return true
	case strings.HasSuffix(first, "/"):
		return strings.HasPrefix(allow0, first)
	default:
		return filepath.Base(first) == filepath.Base(allow0)
	}
}

// denyCovered reports whether every path a leading-wildcard deny names is
// denied by the Codex profile. A trailing "/*" means the contents of a denied
// directory. Any other "*" is not covered. The one workspace glob accepted is
// the bare token ".env".
func denyCovered(fields []string, covered map[string]bool) bool {
	if fields[0] != "*" {
		return false
	}
	paths := 0
	for _, f := range fields[1:] {
		if f == "*" {
			continue
		}
		f = strings.TrimSuffix(f, "/*")
		if strings.Contains(f, "*") {
			return false
		}
		paths++
		if f == ".env" && slices.Contains(codexWorkspaceDeny, ".env") {
			continue
		}
		if !covered[f] {
			return false
		}
	}
	return paths > 0
}

// codexCoveredPaths returns the paths the Codex profile denies reading.
func codexCoveredPaths(eff permset.Lists) map[string]bool {
	out := map[string]bool{}
	for _, d := range codexReadDeny(eff) {
		out[d] = true
	}
	return out
}

// codexReadDeny returns the sorted filesystem deny paths: the Read deny rules
// of eff plus codexExtraDeny.
func codexReadDeny(eff permset.Lists) []string {
	deny := append([]string(nil), codexExtraDeny...)
	for _, rule := range eff.Deny {
		if p, ok := parseRule(rule); ok && p.kind == kindRead {
			deny = append(deny, strings.TrimSuffix(p.arg, "/**"))
		}
	}
	sort.Strings(deny)
	return dedupeSorted(deny)
}

// codexGapReason explains why Codex has no translation for a rule.
func codexGapReason(p parsedRule, ok bool) string {
	switch {
	case ok && p.kind == kindWebFetch:
		return "Codex network is disabled in the profile"
	case ok && p.kind == kindRead:
		return "the Codex profile only denies reads"
	default:
		return reasonNoTranslation
	}
}

// starlarkList renders tokens as a Starlark list literal.
func starlarkList(tokens []string) string {
	q := make([]string, len(tokens))
	for i, t := range tokens {
		b, _ := json.Marshal(t) //nolint:errchkjson // a string always marshals
		q[i] = string(b)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

// CodexProfile renders the top-level config.toml keys for the migration-pilot
// permission profile. Every key is a dotted key, so the block is valid at the
// top of config.toml. Read allow and ask rules are gaps.
func CodexProfile(eff permset.Lists) ([]byte, []Gap) {
	var gaps []Gap
	for _, l := range listRules(eff.Allow, eff.Ask, nil) {
		for _, rule := range l.rules {
			if p, ok := parseRule(rule); ok && p.kind == kindRead {
				gaps = append(gaps, Gap{Rule: rule, List: l.name, Reason: codexGapReason(p, ok)})
			}
		}
	}
	deny := codexReadDeny(eff)

	const prefix = "permissions.migration-pilot."
	var buf bytes.Buffer
	buf.WriteString("approval_policy = \"on-request\"\n")
	buf.WriteString("default_permissions = \"migration-pilot\"\n")
	buf.WriteString("sandbox_mode = \"workspace-write\"\n")
	buf.WriteString(prefix + "extends = \":workspace\"\n")
	buf.WriteString(prefix + "filesystem.glob_scan_max_depth = 12\n")
	for _, d := range deny {
		fmt.Fprintf(&buf, "%sfilesystem.%s = \"deny\"\n", prefix, tomlQuote(d))
	}
	for _, g := range codexWorkspaceDeny {
		fmt.Fprintf(&buf, "%sfilesystem.\":workspace_roots\".%s = \"deny\"\n", prefix, tomlQuote(g))
	}
	buf.WriteString(prefix + "filesystem.\":workspace_roots\".\".git\" = \"read\"\n")
	buf.WriteString(prefix + "network.enabled = false\n")
	return buf.Bytes(), gaps
}

// tomlQuote renders s as a quoted TOML key or string.
func tomlQuote(s string) string {
	b, _ := json.Marshal(s) //nolint:errchkjson // a string always marshals
	return string(b)
}

// dedupeSorted drops adjacent duplicates from a sorted slice.
func dedupeSorted(in []string) []string {
	out := in[:0]
	for i, s := range in {
		if i > 0 && s == in[i-1] {
			continue
		}
		out = append(out, s)
	}
	return out
}
