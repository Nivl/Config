package gen

import (
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/agents/permset"
)

// TestCodexRules_Translation checks the exact output for each Bash row.
func TestCodexRules_Translation(t *testing.T) {
	eff := permset.Lists{
		Allow: []string{"Bash(git add *)", "Bash(/opt/homebrew/bin/go test *)"},
		Ask:   []string{"Bash(curl *)", "Bash(pwd)"},
		Deny:  []string{"Bash(rm -rf *)"},
	}
	rules, gaps := CodexRules(eff)
	assert.Equal(t, `prefix_rule(pattern=["git", "add"], decision="allow")
prefix_rule(pattern=["/opt/homebrew/bin/go", "test"], decision="allow")
prefix_rule(pattern=["curl"], decision="prompt")
prefix_rule(pattern=["pwd"], decision="prompt")
prefix_rule(pattern=["rm", "-rf"], decision="forbidden")
`, string(rules))
	assert.Empty(t, gaps)
}

// TestCodexRules_LeadingWildcardIsGap checks a wildcard before the end is a gap.
func TestCodexRules_LeadingWildcardIsGap(t *testing.T) {
	rules, gaps := CodexRules(lists(
		[]string{"Bash(pnpm run test*)", "Bash(* --version)", "Bash(find *-delete*)"},
		[]string{"Bash(* .env *)"},
	))
	assert.Empty(t, rules)
	require.Len(t, gaps, 4)
	assert.Equal(t, Gap{Rule: "Bash(* .env *)", List: "deny", Reason: reasonMidWildcard}, gaps[3])
}

// TestCodexRules_ExactAndMetaAndAlwaysGaps checks exact allows, shell syntax and
// the two never-translated prefixes are gaps.
func TestCodexRules_ExactAndMetaAndAlwaysGaps(t *testing.T) {
	rules, gaps := CodexRules(lists([]string{
		"Bash(pwd)", "Bash(git stash list)", "Bash(echo $HOME *)", "Bash(a | b *)",
		"Bash(gh auth status *)", "Bash(melvin-config *)", "Bash(/opt/homebrew/bin/melvin-config *)",
	}, nil))
	assert.Empty(t, rules)
	assert.Equal(t, []string{
		reasonExact, reasonExact, reasonShellMeta, reasonShellMeta, reasonAlwaysGap, reasonAlwaysGap, reasonAlwaysGap,
	}, gapReasons(gaps))
}

// gapReasons lists the reason of each gap.
func gapReasons(gaps []Gap) []string {
	out := make([]string, len(gaps))
	for i, g := range gaps {
		out[i] = g.Reason
	}
	return out
}

// TestCodexRules_UncoveredNarrowerDowngradesAllowToPrompt checks an untranslatable
// ask narrows allows that share its command basename.
func TestCodexRules_UncoveredNarrowerDowngradesAllowToPrompt(t *testing.T) {
	rules, gaps := CodexRules(permset.Lists{
		Allow: []string{"Bash(/usr/bin/find *)", "Bash(find *)", "Bash(go test *)", "Bash(git add *)"},
		Ask:   []string{"Bash(find *-delete*)", "Bash(go build ../*)"},
		Deny:  nil,
	})
	assert.Equal(t, `prefix_rule(pattern=["/usr/bin/find"], decision="prompt")
prefix_rule(pattern=["find"], decision="prompt")
prefix_rule(pattern=["go", "test"], decision="prompt")
prefix_rule(pattern=["git", "add"], decision="allow")
`, string(rules))
	require.Len(t, gaps, 5) // three downgrades and two untranslatable asks
	assert.Contains(t, gaps[0].Reason, "Bash(find *-delete*)")
}

// TestCodexRules_LeadingWildcardDenyNarrowsEveryAllowUnlessCovered checks the
// profile covers a deny only when each path it names is a profile deny.
func TestCodexRules_LeadingWildcardDenyNarrowsEveryAllowUnlessCovered(t *testing.T) {
	covered, _ := CodexRules(lists(
		[]string{"Bash(cat *)"},
		[]string{"Bash(* .env *)", "Bash(* ~/.ssh/*)", "Read(~/.ssh/**)", "Read(~/.netrc)"},
	))
	assert.Equal(t, "prefix_rule(pattern=[\"cat\"], decision=\"allow\")\n", string(covered))

	uncovered, gaps := CodexRules(lists(
		[]string{"Bash(cat *)"},
		[]string{"Bash(* ~/.ssh/*)", "Bash(* ~/.ssh/* /etc/*)"},
	))
	assert.Equal(t, "prefix_rule(pattern=[\"cat\"], decision=\"prompt\")\n", string(uncovered))
	assert.Len(t, gaps, 3)

	bare, _ := CodexRules(lists([]string{"Bash(cat *)"}, []string{"Bash(* *)"}))
	assert.Equal(t, "prefix_rule(pattern=[\"cat\"], decision=\"prompt\")\n", string(bare))
}

// TestCodexRules_OtherRuleTypes checks Skill, WebFetch and Read allow are gaps and Read deny is not.
func TestCodexRules_OtherRuleTypes(t *testing.T) {
	rules, gaps := CodexRules(lists(
		[]string{"Skill(x)", "WebFetch(domain:go.dev)", "Read(/a)"},
		[]string{"Read(~/.ssh/**)"},
	))
	assert.Empty(t, rules)
	assert.Equal(t, []Gap{
		{Rule: "Skill(x)", List: "allow", Reason: reasonNoTranslation},
		{Rule: "WebFetch(domain:go.dev)", List: "allow", Reason: "Codex network is disabled in the profile"},
		{Rule: "Read(/a)", List: "allow", Reason: "the Codex profile only denies reads"},
	}, gaps)
}

// TestCodexProfile_ExactKeys checks the dotted-key output for a small input.
func TestCodexProfile_ExactKeys(t *testing.T) {
	out, gaps := CodexProfile(lists(
		[]string{"Read(/a)"},
		[]string{"Read(~/.ssh/**)", "Read(~/.netrc)"},
	))
	text := string(out)
	assert.True(t, strings.HasPrefix(text, "approval_policy = \"on-request\"\ndefault_permissions = \"migration-pilot\"\nsandbox_mode = \"workspace-write\"\npermissions.migration-pilot.extends = \":workspace\"\n"))
	assert.Contains(t, text, "permissions.migration-pilot.filesystem.\"~/.ssh\" = \"deny\"\n")
	assert.Contains(t, text, "permissions.migration-pilot.filesystem.\"~/.netrc\" = \"deny\"\n")
	assert.Contains(t, text, "permissions.migration-pilot.filesystem.\"~/.melvin/config/shared_config/.emacs.d/elpa\" = \"deny\"\n")
	assert.Contains(t, text, "permissions.migration-pilot.filesystem.\":workspace_roots\".\"**/.env\" = \"deny\"\n")
	assert.Contains(t, text, "permissions.migration-pilot.network.enabled = false\n")
	assert.Equal(t, []Gap{{Rule: "Read(/a)", List: "allow", Reason: "the Codex profile only denies reads"}}, gaps)
}

// TestCodexProfile_ParsesAndMatchesPort checks the committed Codex permissions
// render valid TOML at the top of a file and carry the port's deny set.
func TestCodexProfile_ParsesAndMatchesPort(t *testing.T) {
	pf, err := permset.Load(repoPath("shared_config/.agents/permissions.json"))
	require.NoError(t, err)
	out, _ := CodexProfile(pf.Effective(permset.Codex))

	var doc map[string]any
	require.NoError(t, toml.Unmarshal(append(append([]byte{}, out...), []byte("\n[model_stuff]\nx = 1\n")...), &doc))
	assert.Equal(t, "on-request", doc["approval_policy"])
	assert.Equal(t, "migration-pilot", doc["default_permissions"])
	assert.Equal(t, "workspace-write", doc["sandbox_mode"])
	profile := doc["permissions"].(map[string]any)["migration-pilot"].(map[string]any)
	assert.Equal(t, ":workspace", profile["extends"])
	assert.Equal(t, false, profile["network"].(map[string]any)["enabled"])
	fs := profile["filesystem"].(map[string]any)
	for _, p := range []string{
		"~/.aws", "~/.config", "~/.docker", "~/.gnupg", "~/.kube",
		"~/.melvin/config/shared_config/.emacs.d/elpa", "~/.netrc", "~/.ssh",
	} {
		assert.Equal(t, "deny", fs[p], p)
	}
	roots := fs[":workspace_roots"].(map[string]any)
	assert.Equal(t, "read", roots[".git"])
	assert.Len(t, roots, len(codexWorkspaceDeny)+1)
}

// TestCodexRules_NetrcGlobDenyIsNotCovered checks a trailing bare "*" is not a
// profile deny, since the profile denies ~/.netrc only as an exact file.
func TestCodexRules_NetrcGlobDenyIsNotCovered(t *testing.T) {
	rules, gaps := CodexRules(lists(
		[]string{"Bash(cat *)"},
		[]string{"Bash(* ~/.netrc*)", "Read(~/.netrc)"},
	))
	assert.Equal(t, "prefix_rule(pattern=[\"cat\"], decision=\"prompt\")\n", string(rules))
	assert.Len(t, gaps, 2)
}

// TestCodexRules_WorkspaceGlobsOnlyCoverDotEnv checks another workspace glob
// name does not count as a covered path.
func TestCodexRules_WorkspaceGlobsOnlyCoverDotEnv(t *testing.T) {
	rules, _ := CodexRules(lists([]string{"Bash(cat *)"}, []string{"Bash(* id_rsa *)"}))
	assert.Equal(t, "prefix_rule(pattern=[\"cat\"], decision=\"prompt\")\n", string(rules))
}

// TestCodexRules_NarrowerMustMatchArgv0Exactly checks a translated ask on
// "foo" does not enforce an allow on "/usr/bin/foo".
func TestCodexRules_NarrowerMustMatchArgv0Exactly(t *testing.T) {
	rules, _ := CodexRules(permset.Lists{
		Allow: []string{"Bash(/usr/bin/foo *)", "Bash(foo *)"},
		Ask:   []string{"Bash(foo *)"},
		Deny:  nil,
	})
	assert.Equal(t, `prefix_rule(pattern=["/usr/bin/foo"], decision="prompt")
prefix_rule(pattern=["foo"], decision="allow")
prefix_rule(pattern=["foo"], decision="prompt")
`, string(rules))
}

// TestCodexRules_WildcardAndSlashFirstTokensNarrow checks a "*" inside the first
// token narrows every allow, and a trailing slash narrows by string prefix.
func TestCodexRules_WildcardAndSlashFirstTokensNarrow(t *testing.T) {
	mid, _ := CodexRules(permset.Lists{
		Allow: []string{"Bash(cat *)"},
		Ask:   []string{"Bash(c*t foo)"},
		Deny:  nil,
	})
	assert.Equal(t, "prefix_rule(pattern=[\"cat\"], decision=\"prompt\")\n", string(mid))

	slash, _ := CodexRules(permset.Lists{
		Allow: []string{"Bash(/opt/homebrew/bin/gh pr view *)", "Bash(/usr/bin/cat *)"},
		Ask:   []string{"Bash(/opt/homebrew/bin/ *)"},
		Deny:  nil,
	})
	assert.Equal(t, `prefix_rule(pattern=["/opt/homebrew/bin/gh", "pr", "view"], decision="prompt")
prefix_rule(pattern=["/usr/bin/cat"], decision="allow")
prefix_rule(pattern=["/opt/homebrew/bin/"], decision="prompt")
`, string(slash))
}
