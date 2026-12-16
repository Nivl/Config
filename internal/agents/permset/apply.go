package permset

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/Nivl/config/internal/claude/perms"
)

// Scope names the part of permissions.json a change writes to.
type Scope string

const (
	// ScopeShared writes to the shared lists, which every agent reads.
	ScopeShared Scope = "shared"
	// ScopeClaude writes to per_agent.claude.
	ScopeClaude Scope = "claude"
	// ScopeCodex writes to per_agent.codex.
	ScopeCodex Scope = "codex"
	// ScopeGemini writes to per_agent.gemini.
	ScopeGemini Scope = "gemini"
)

// errUnknownScope is returned by ParseScope for a value outside the four scopes.
var errUnknownScope = errors.New("unknown scope, want shared, claude, codex or gemini")

// ParseScope validates s as a Scope.
func ParseScope(s string) (Scope, error) {
	switch sc := Scope(s); sc {
	case ScopeShared, ScopeClaude, ScopeCodex, ScopeGemini:
		return sc, nil
	default:
		return "", fmt.Errorf("parse scope %q: %w", s, errUnknownScope)
	}
}

// MirrorsToCodex reports whether a change to list in scope is also applied
// to per_agent.codex. The Codex profile and its downgrade check read Claude's
// ask and deny rules from per_agent.codex, so those two lists are kept equal.
func MirrorsToCodex(scope Scope, list perms.ListName) bool {
	return scope == ScopeClaude && (list == perms.ListAsk || list == perms.ListDeny)
}

// Agents returns the agents whose effective lists a change to list in scope
// can alter.
func (s Scope) Agents(list perms.ListName) []Agent {
	switch s {
	case ScopeShared:
		return []Agent{Claude, Codex, Gemini}
	case ScopeClaude:
		if MirrorsToCodex(s, list) {
			return []Agent{Claude, Codex}
		}
		return []Agent{Claude}
	case ScopeCodex:
		return []Agent{Codex}
	case ScopeGemini:
		return []Agent{Gemini}
	default:
		return nil
	}
}

// location is one Lists value inside a File. An empty agent means Shared.
type location struct {
	// agent is the per-agent key, or "" for the shared lists.
	agent Agent
}

// sharedLoc is the location of the shared lists.
var sharedLoc = location{agent: ""} //nolint:gochecknoglobals // immutable sentinel

// writeLocs returns the locations a change to list in scope writes, the
// scope's own location first.
func writeLocs(scope Scope, list perms.ListName) []location {
	if scope == ScopeShared {
		return []location{sharedLoc}
	}
	out := []location{{agent: Agent(scope)}}
	if MirrorsToCodex(scope, list) {
		out = append(out, location{agent: Codex})
	}
	return out
}

// moveLocs returns the locations --force removes a rule from when it sits in
// list. A shared change reaches every agent, so it clears every location.
func moveLocs(scope Scope, list perms.ListName) []location {
	if scope == ScopeShared {
		return []location{sharedLoc, {agent: Claude}, {agent: Codex}, {agent: Gemini}}
	}
	return writeLocs(scope, list)
}

// get returns the named list at loc.
func (f *File) get(loc location, list perms.ListName) []string {
	l := f.Shared
	if loc.agent != "" {
		l = f.PerAgent[loc.agent]
	}
	return pick(l, list)
}

// set replaces the named list at loc.
func (f *File) set(loc location, list perms.ListName, rules []string) {
	if loc.agent == "" {
		f.Shared = with(f.Shared, list, rules)
		return
	}
	if f.PerAgent == nil {
		f.PerAgent = map[Agent]Lists{}
	}
	f.PerAgent[loc.agent] = with(f.PerAgent[loc.agent], list, rules)
}

// pick returns the named list of l.
func pick(l Lists, list perms.ListName) []string {
	switch list {
	case perms.ListAllow:
		return l.Allow
	case perms.ListAsk:
		return l.Ask
	case perms.ListDeny:
		return l.Deny
	default:
		return nil
	}
}

// with returns l with the named list replaced by rules.
func with(l Lists, list perms.ListName, rules []string) Lists {
	switch list {
	case perms.ListAllow:
		l.Allow = rules
	case perms.ListAsk:
		l.Ask = rules
	case perms.ListDeny:
		l.Deny = rules
	}
	return l
}

// clone returns a deep copy of f, so a failed Add leaves the caller's File as
// it was.
func (f *File) clone() *File {
	cp := func(l Lists) Lists {
		return Lists{
			Allow: append([]string(nil), l.Allow...),
			Ask:   append([]string(nil), l.Ask...),
			Deny:  append([]string(nil), l.Deny...),
		}
	}
	out := &File{
		Shared:                cp(f.Shared),
		PerAgent:              make(map[Agent]Lists, len(f.PerAgent)),
		AdditionalDirectories: append([]string(nil), f.AdditionalDirectories...),
	}
	for a, l := range f.PerAgent {
		out.PerAgent[a] = cp(l)
	}
	return out
}

// Add expands ops into rules and adds each to list in scope. Conflicts are
// looked up in the effective lists of every agent scope reaches. Without
// force a conflict returns a *perms.ConflictError and f is unchanged. With
// force the rule is removed from the other lists at the locations moveLocs
// names. A conflict force cannot clear, such as a shared rule met from an
// agent scope, still returns an error wrapping *perms.ConflictError.
func Add(f *File, scope Scope, list perms.ListName, ops []perms.Op, force bool) (perms.Diff, error) {
	rules, err := expandOps(ops)
	if err != nil {
		return perms.Diff{}, err
	}
	agents := scope.Agents(list)
	if conflicts := findConflicts(f, agents, list, rules); len(conflicts) > 0 && !force {
		return perms.Diff{}, &perms.ConflictError{Conflicts: conflicts}
	}

	work := f.clone()
	locs := writeLocs(scope, list)
	var diff perms.Diff
	for _, rule := range rules {
		// The mirror and the force-move run even when the scope's own list
		// already holds the rule, so a codex copy that drifted is repaired.
		moved := false
		for _, other := range perms.AllLists() {
			if other == list {
				continue
			}
			removed := false
			for _, loc := range moveLocs(scope, other) {
				before := work.get(loc, other)
				after := without(before, rule)
				if len(after) != len(before) {
					work.set(loc, other, after)
					removed = true
				}
			}
			if removed {
				diff.Moved = append(diff.Moved, perms.MovedRule{Rule: rule, From: other})
				moved = true
			}
		}
		added := false
		for _, loc := range locs {
			if !slices.Contains(work.get(loc, list), rule) {
				work.set(loc, list, append(work.get(loc, list), rule))
				added = true
			}
		}
		switch {
		case moved:
		case added:
			diff.Added = append(diff.Added, rule)
		default:
			diff.Skipped = append(diff.Skipped, rule)
		}
	}

	if left := findConflicts(work, agents, list, rules); len(left) > 0 {
		return perms.Diff{}, &ForceError{
			Conflict: &perms.ConflictError{Conflicts: left},
			Scope:    scope,
			Held:     heldBy(work, agents, left),
		}
	}
	*f = *work
	return diff, nil
}

// HeldRule is one rule --force could not clear, with the place that holds it.
type HeldRule struct {
	// Rule is the rule in Claude syntax.
	Rule string
	// List is the list holding it.
	List perms.ListName
	// Location is the scope whose lists hold it, which is the scope that can
	// clear it.
	Location Scope
}

// ForceError is returned by Add when --force leaves a conflict it cannot
// clear from Scope, such as a shared rule met from an agent scope.
type ForceError struct {
	// Conflict lists the rules still in another list.
	Conflict *perms.ConflictError
	// Scope is the scope the add ran in.
	Scope Scope
	// Held names where each remaining rule sits.
	Held []HeldRule
}

// Error names each rule left, the list holding it and the scope to clear it from.
func (e *ForceError) Error() string {
	parts := make([]string, 0, len(e.Held))
	for _, h := range e.Held {
		where := "shared"
		if h.Location != ScopeShared {
			where = "per_agent." + string(h.Location)
		}
		parts = append(parts, fmt.Sprintf("%s is in %s %s, clear it with --scope %s", h.Rule, where, h.List, h.Location))
	}
	return fmt.Sprintf("--force from scope %s cannot move every rule: %s", e.Scope, strings.Join(parts, "; "))
}

// heldBy returns, for each conflict, the shared or per-agent location among
// agents' sources whose list still holds the rule.
func heldBy(f *File, agents []Agent, conflicts []perms.Conflict) []HeldRule {
	locs := make([]location, 0, 1+len(agents))
	locs = append(locs, sharedLoc)
	for _, a := range agents {
		locs = append(locs, location{agent: a})
	}
	var out []HeldRule
	for _, c := range conflicts {
		for _, loc := range locs {
			if !slices.Contains(f.get(loc, c.In), c.Rule) {
				continue
			}
			where := ScopeShared
			if loc.agent != "" {
				where = Scope(loc.agent)
			}
			out = append(out, HeldRule{Rule: c.Rule, List: c.In, Location: where})
		}
	}
	return out
}

// Unwrap returns the underlying *perms.ConflictError.
func (e *ForceError) Unwrap() error { return e.Conflict }

// Remove expands ops into rules and drops each from list in scope. A rule not
// in the scope's own list is Skipped, even when another scope holds it.
func Remove(f *File, scope Scope, list perms.ListName, ops []perms.Op) (perms.Diff, error) {
	rules, err := expandOps(ops)
	if err != nil {
		return perms.Diff{}, err
	}
	locs := writeLocs(scope, list)
	var diff perms.Diff
	for _, rule := range rules {
		if !slices.Contains(f.get(locs[0], list), rule) {
			diff.Skipped = append(diff.Skipped, rule)
			continue
		}
		for _, loc := range locs {
			f.set(loc, list, without(f.get(loc, list), rule))
		}
		diff.Removed = append(diff.Removed, rule)
	}
	return diff, nil
}

// expandOps fans every op out into its perms.Variants, in order, with
// duplicates dropped.
func expandOps(ops []perms.Op) ([]string, error) {
	seen := map[string]struct{}{}
	var out []string
	for _, op := range ops {
		variants, err := perms.Variants(op.Kind, op.Value)
		if err != nil {
			return nil, fmt.Errorf("expand op %q: %w", op.Value, err)
		}
		for _, v := range variants {
			if _, ok := seen[v]; ok {
				continue
			}
			seen[v] = struct{}{}
			out = append(out, v)
		}
	}
	return out, nil
}

// findConflicts returns each rule that sits in a list other than target in
// the effective lists of any of agents, one entry per rule and list, sorted.
func findConflicts(f *File, agents []Agent, target perms.ListName, rules []string) []perms.Conflict {
	type key struct {
		rule string
		list perms.ListName
	}
	seen := map[key]struct{}{}
	var out []perms.Conflict
	for _, a := range agents {
		eff := f.Effective(a)
		for _, other := range perms.AllLists() {
			if other == target {
				continue
			}
			for _, rule := range rules {
				k := key{rule: rule, list: other}
				if _, dup := seen[k]; dup || !slices.Contains(pick(eff, other), rule) {
					continue
				}
				seen[k] = struct{}{}
				out = append(out, perms.Conflict{Rule: rule, In: other})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Rule != out[j].Rule {
			return out[i].Rule < out[j].Rule
		}
		return out[i].In < out[j].In
	})
	return out
}

// without returns a copy of list with every copy of rule removed.
func without(list []string, rule string) []string {
	out := make([]string, 0, len(list))
	for _, r := range list {
		if r != rule {
			out = append(out, r)
		}
	}
	return out
}
