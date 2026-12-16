package permset_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/agents/permset"
	"github.com/Nivl/config/internal/claude/perms"
)

// noLookPath makes Bash variants deterministic for the test.
func noLookPath(t *testing.T) {
	t.Helper()
	t.Cleanup(perms.SetLookPath(func(string) (string, error) { return "", errors.New("disabled in test") }))
}

// fixture returns a File with Claude's ask and deny mirrored under codex.
func fixture() *permset.File {
	return &permset.File{
		Shared: permset.Lists{Allow: []string{"Bash(ls *)"}, Ask: nil, Deny: nil},
		PerAgent: map[permset.Agent]permset.Lists{
			permset.Claude: {Allow: nil, Ask: []string{"Bash(curl *)"}, Deny: []string{"Read(~/.ssh/**)"}},
			permset.Codex:  {Allow: nil, Ask: []string{"Bash(curl *)"}, Deny: []string{"Read(~/.ssh/**)"}},
		},
		AdditionalDirectories: nil,
	}
}

// bash is one Bash op.
func bash(v string) []perms.Op { return []perms.Op{{Kind: perms.KindBash, Value: v}} }

func TestParseScope(t *testing.T) {
	for _, s := range []string{"shared", "claude", "codex", "gemini"} {
		got, err := permset.ParseScope(s)
		require.NoError(t, err)
		assert.Equal(t, permset.Scope(s), got)
	}
	_, err := permset.ParseScope("all")
	require.Error(t, err)
}

func TestAdd_SharedConflictInAgentList(t *testing.T) {
	noLookPath(t)
	f := fixture()
	_, err := permset.Add(f, permset.ScopeShared, perms.ListAllow, bash("curl *"), false)
	var conflict *perms.ConflictError
	require.ErrorAs(t, err, &conflict)
	assert.Equal(t, []perms.Conflict{{Rule: "Bash(curl *)", In: perms.ListAsk}}, conflict.Conflicts)
	assert.Equal(t, fixture(), f, "a conflict must leave the file unchanged")
}

func TestAdd_SharedForceClearsEveryAgent(t *testing.T) {
	noLookPath(t)
	f := fixture()
	diff, err := permset.Add(f, permset.ScopeShared, perms.ListAllow, bash("curl *"), true)
	require.NoError(t, err)
	assert.Equal(t, []perms.MovedRule{{Rule: "Bash(curl *)", From: perms.ListAsk}}, diff.Moved)
	assert.Contains(t, f.Shared.Allow, "Bash(curl *)")
	assert.Empty(t, f.PerAgent[permset.Claude].Ask)
	assert.Empty(t, f.PerAgent[permset.Codex].Ask)
}

func TestAdd_ClaudeAskMirrorsCodex(t *testing.T) {
	noLookPath(t)
	f := fixture()
	diff, err := permset.Add(f, permset.ScopeClaude, perms.ListDeny, bash("rm -rf *"), false)
	require.NoError(t, err)
	assert.Equal(t, []string{"Bash(rm -rf *)"}, diff.Added)
	assert.Contains(t, f.PerAgent[permset.Claude].Deny, "Bash(rm -rf *)")
	assert.Contains(t, f.PerAgent[permset.Codex].Deny, "Bash(rm -rf *)")
	assert.Empty(t, f.PerAgent[permset.Gemini].Deny)
}

func TestAdd_ClaudeAllowDoesNotMirror(t *testing.T) {
	noLookPath(t)
	f := fixture()
	_, err := permset.Add(f, permset.ScopeClaude, perms.ListAllow, bash("rg *"), false)
	require.NoError(t, err)
	assert.Contains(t, f.PerAgent[permset.Claude].Allow, "Bash(rg *)")
	assert.Empty(t, f.PerAgent[permset.Codex].Allow)
}

func TestAdd_ClaudeForceMoveOutOfAskMirrorsCodex(t *testing.T) {
	noLookPath(t)
	f := fixture()
	diff, err := permset.Add(f, permset.ScopeClaude, perms.ListAllow, bash("curl *"), true)
	require.NoError(t, err)
	assert.Equal(t, []perms.MovedRule{{Rule: "Bash(curl *)", From: perms.ListAsk}}, diff.Moved)
	assert.Contains(t, f.PerAgent[permset.Claude].Allow, "Bash(curl *)")
	assert.Empty(t, f.PerAgent[permset.Claude].Ask)
	assert.Empty(t, f.PerAgent[permset.Codex].Ask)
	assert.Empty(t, f.PerAgent[permset.Codex].Allow)
}

func TestAdd_AgentScopeForceCannotClearShared(t *testing.T) {
	noLookPath(t)
	f := fixture()
	_, err := permset.Add(f, permset.ScopeClaude, perms.ListAsk, bash("ls *"), true)
	var forceErr *permset.ForceError
	require.ErrorAs(t, err, &forceErr)
	var conflict *perms.ConflictError
	require.ErrorAs(t, err, &conflict)
	assert.Equal(t, []perms.Conflict{{Rule: "Bash(ls *)", In: perms.ListAllow}}, conflict.Conflicts)
	assert.Equal(t, fixture(), f)
}

func TestAdd_GeminiScopeIgnoresOtherAgents(t *testing.T) {
	noLookPath(t)
	f := fixture()
	_, err := permset.Add(f, permset.ScopeGemini, perms.ListAllow, bash("curl *"), false)
	require.NoError(t, err, "claude's ask is not in gemini's effective view")
	assert.Equal(t, []string{"Bash(curl *)"}, f.PerAgent[permset.Gemini].Allow)
}

func TestAdd_SkipsPresent(t *testing.T) {
	noLookPath(t)
	f := fixture()
	diff, err := permset.Add(f, permset.ScopeShared, perms.ListAllow, bash("ls *"), false)
	require.NoError(t, err)
	assert.True(t, diff.Empty())
	assert.Equal(t, []string{"Bash(ls *)"}, diff.Skipped)
}

func TestRemove_ClaudeDenyMirrorsCodex(t *testing.T) {
	noLookPath(t)
	f := fixture()
	diff, err := permset.Remove(f, permset.ScopeClaude, perms.ListDeny, []perms.Op{{Kind: perms.KindRead, Value: "~/.ssh/**"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"Read(~/.ssh/**)"}, diff.Removed)
	assert.Empty(t, f.PerAgent[permset.Claude].Deny)
	assert.Empty(t, f.PerAgent[permset.Codex].Deny)
}

func TestRemove_OtherScopeIsSkipped(t *testing.T) {
	noLookPath(t)
	f := fixture()
	diff, err := permset.Remove(f, permset.ScopeClaude, perms.ListAllow, bash("ls *"))
	require.NoError(t, err)
	assert.Equal(t, []string{"Bash(ls *)"}, diff.Skipped)
	assert.Equal(t, []string{"Bash(ls *)"}, f.Shared.Allow)
}

func TestAdd_ForceErrorNamesHolder(t *testing.T) {
	noLookPath(t)
	f := fixture()
	f.PerAgent[permset.Codex] = permset.Lists{
		Allow: []string{"Bash(make *)"}, Ask: f.PerAgent[permset.Codex].Ask, Deny: f.PerAgent[permset.Codex].Deny,
	}
	_, err := permset.Add(f, permset.ScopeClaude, perms.ListAsk, bash("make *"), true)
	var forceErr *permset.ForceError
	require.ErrorAs(t, err, &forceErr)
	assert.Equal(t, []permset.HeldRule{{Rule: "Bash(make *)", List: perms.ListAllow, Location: permset.ScopeCodex}}, forceErr.Held)
	assert.Contains(t, err.Error(), "per_agent.codex allow")
	assert.Contains(t, err.Error(), "--scope codex")
	assert.NotContains(t, err.Error(), "--scope shared")
}

func TestAdd_PresentInOwnListStillRepairsMirror(t *testing.T) {
	noLookPath(t)
	f := fixture()
	f.PerAgent[permset.Claude] = permset.Lists{
		Allow: nil, Ask: append(f.PerAgent[permset.Claude].Ask, "Bash(wget *)"), Deny: f.PerAgent[permset.Claude].Deny,
	}
	diff, err := permset.Add(f, permset.ScopeClaude, perms.ListAsk, bash("wget *"), false)
	require.NoError(t, err)
	assert.Equal(t, []string{"Bash(wget *)"}, diff.Added)
	assert.Empty(t, diff.Skipped)
	assert.Contains(t, f.PerAgent[permset.Codex].Ask, "Bash(wget *)")
}

func TestAdd_PresentInOwnListStillForceClears(t *testing.T) {
	noLookPath(t)
	f := fixture()
	f.PerAgent[permset.Claude] = permset.Lists{
		Allow: []string{"Bash(curl *)"}, Ask: f.PerAgent[permset.Claude].Ask, Deny: f.PerAgent[permset.Claude].Deny,
	}
	diff, err := permset.Add(f, permset.ScopeClaude, perms.ListAllow, bash("curl *"), true)
	require.NoError(t, err)
	assert.Equal(t, []perms.MovedRule{{Rule: "Bash(curl *)", From: perms.ListAsk}}, diff.Moved)
	assert.Empty(t, f.PerAgent[permset.Claude].Ask)
	assert.Empty(t, f.PerAgent[permset.Codex].Ask)
}
