package perms

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestDiff_EmptyReflectsNoMutations — Empty is true only when no
// rules were Added, Removed, or Moved (Skipped doesn't count, since
// it represents no-op decisions, not on-disk changes).
func TestDiff_EmptyReflectsNoMutations(t *testing.T) {
	assert.True(t, Diff{}.Empty())
	assert.True(t, Diff{Skipped: []string{"Bash(x)"}}.Empty(),
		"skipped-only diffs are no-op writes")
	assert.False(t, Diff{Added: []string{"Bash(x)"}}.Empty())
	assert.False(t, Diff{Removed: []string{"Bash(x)"}}.Empty())
	assert.False(t, Diff{Moved: []MovedRule{{Rule: "x", From: ListAsk}}}.Empty())
}

// TestConflictError_ErrorString — the public Error() method on
// *ConflictError is what callers see when they Println the wrapped
// error. Lock in the exact shape so the cmd layer's user-facing
// formatting (which re-renders these for line-by-line display) has
// a stable contract to depend on.
func TestConflictError_ErrorString(t *testing.T) {
	t.Run("single conflict", func(t *testing.T) {
		err := &ConflictError{Conflicts: []Conflict{{Rule: "Bash(ls)", In: ListAsk}}}
		assert.Equal(t, "cross-list conflicts (re-run with --force to move): Bash(ls) in ask", err.Error())
	})
	t.Run("multiple conflicts joined by comma-space", func(t *testing.T) {
		err := &ConflictError{Conflicts: []Conflict{
			{Rule: "Bash(ls)", In: ListAsk},
			{Rule: "Read(secrets.txt)", In: ListDeny},
		}}
		assert.Equal(t,
			"cross-list conflicts (re-run with --force to move): Bash(ls) in ask, Read(secrets.txt) in deny",
			err.Error())
	})
	t.Run("zero conflicts still produces the prefix", func(t *testing.T) {
		// Defensive: callers shouldn't construct a ConflictError with
		// no conflicts, but if they do, the message stays grammatical.
		err := &ConflictError{Conflicts: nil}
		assert.Equal(t, "cross-list conflicts (re-run with --force to move): ", err.Error())
	})
}
