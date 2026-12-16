package perms

import (
	"fmt"
	"strings"
)

// Op is one user-supplied operand: a (Kind, Value) pair that
// Variants() will expand into one or more rule strings.
type Op struct {
	Value string
	Kind  Kind
}

// Diff records what an add or remove invocation actually changed.
// The cmd layer prints these to stderr so the user sees every rule
// that was added, removed, skipped (already in the right state), or
// moved (re-categorized via --force).
type Diff struct {
	// Added lists rules that were new to the target list.
	Added []string
	// Removed lists rules that were taken out of the target list.
	Removed []string
	// Skipped lists rules that were already in the desired state
	// (already-present for add, already-absent for remove). Reported
	// so users can audit batched invocations.
	Skipped []string
	// Moved lists rules that were re-categorized via --force
	// (removed from one list and added to the target list).
	Moved []MovedRule
}

// MovedRule describes one rule that --force re-categorized between
// lists during an add. From identifies the list the rule was
// evicted from.
type MovedRule struct {
	Rule string
	From ListName
}

// Empty reports whether the Diff records no on-disk changes, so the
// cmd layer can skip the write and the git commit.
func (d Diff) Empty() bool {
	return len(d.Added) == 0 && len(d.Removed) == 0 && len(d.Moved) == 0
}

// ConflictError is returned by an add when one or more expanded rules
// already live in a different list than the target. Each Conflict
// names the rule and the list it currently occupies so the cmd
// layer can render an actionable error message.
type ConflictError struct {
	Conflicts []Conflict
}

// Conflict is one rule that lives in a different list than the
// caller is trying to add it to.
type Conflict struct {
	Rule string
	In   ListName
}

// Error renders all conflicts on a single line for cobra/printer
// consumption; the cmd layer typically formats them line-by-line.
func (e *ConflictError) Error() string {
	parts := make([]string, len(e.Conflicts))
	for i, c := range e.Conflicts {
		parts[i] = fmt.Sprintf("%s in %s", c.Rule, c.In)
	}
	return "cross-list conflicts (re-run with --force to move): " + strings.Join(parts, ", ")
}
