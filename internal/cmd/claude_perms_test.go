package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/agents/permset"
	"github.com/Nivl/config/internal/claude/perms"
	"github.com/Nivl/config/internal/dryrun"
	"github.com/Nivl/config/internal/iox"
)

// frozenSettingsRelPath is the frozen Claude settings file that `claude
// perms` must leave alone.
const frozenSettingsRelPath = "shared_config/.claude/settings.json"

// claudeNewSettingsRelPath is the generated Claude settings file.
const claudeNewSettingsRelPath = "shared_config/claude_new/settings.json"

// frozenSettingsSentinel is the content seeded at frozenSettingsRelPath.
const frozenSettingsSentinel = `{"permissions": {"allow": [], "ask": [], "deny": []}}` + "\n"

// setupPermsTestRepo builds the agents perms fixture repo and adds a
// frozen shared_config/.claude/settings.json to it, so tests can check
// that `claude perms` does not write there. Nothing reaches the real
// config dir or home.
func setupPermsTestRepo(t *testing.T) (configDir string, cfg *appConfig, stderr *bytes.Buffer) {
	t.Helper()
	configDir, cfg, stderr = setupAgentsPermsRepo(t)
	frozen := filepath.Join(configDir, frozenSettingsRelPath)
	require.NoError(t, os.MkdirAll(filepath.Dir(frozen), 0o755))
	require.NoError(t, os.WriteFile(frozen, []byte(frozenSettingsSentinel), 0o644))
	runGitFixture(t, configDir, "add", frozenSettingsRelPath)
	runGitFixture(t, configDir, "commit", "-q", "-m", "frozen settings")
	return configDir, cfg, stderr
}

// readPermsList returns the named list of the generated Claude settings
// after checking it equals the effective Claude list in permissions.json.
func readPermsList(t *testing.T, configDir string, name perms.ListName) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(configDir, claudeNewSettingsRelPath))
	require.NoError(t, err)
	var parsed struct {
		Permissions map[perms.ListName][]string `json:"permissions"`
	}
	require.NoError(t, json.Unmarshal(data, &parsed))

	f, err := permset.Load(filepath.Join(configDir, agentsPermsRelPath))
	require.NoError(t, err)
	eff := f.Effective(permset.Claude)
	want := map[perms.ListName][]string{perms.ListAllow: eff.Allow, perms.ListAsk: eff.Ask, perms.ListDeny: eff.Deny}[name]
	require.ElementsMatch(t, want, parsed.Permissions[name],
		"claude_new/settings.json must match the effective Claude %s list", name)
	return parsed.Permissions[name]
}

// assertFrozenUntouched fails when the frozen settings file changed.
func assertFrozenUntouched(t *testing.T, configDir string) {
	t.Helper()
	//nolint:testifylint // byte equality on purpose, since a rewrite with the same JSON is still a write
	assert.Equal(t, frozenSettingsSentinel, readFixture(t, configDir, frozenSettingsRelPath),
		"claude perms must not write the frozen settings.json")
}

// gitLogSubject returns the subject line of HEAD's commit message
// in configDir, so tests can assert on commit-message formatting.
func gitLogSubject(t *testing.T, configDir string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", "-C", configDir, "log", "-1", "--pretty=%s").CombinedOutput()
	require.NoError(t, err, "git log: %s", out)
	return strings.TrimSpace(string(out))
}

// gitLogBody returns the body of HEAD's commit message.
func gitLogBody(t *testing.T, configDir string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", "-C", configDir, "log", "-1", "--pretty=%b").CombinedOutput()
	require.NoError(t, err, "git log: %s", out)
	return strings.TrimSpace(string(out))
}

// claudeAdd is a claude perms add of ops to list.
func claudeAdd(list perms.ListName, force bool, ops ...perms.Op) claudePermsParams {
	return claudePermsParams{List: list, Ops: ops, Remove: false, Force: force}
}

// claudeRemove is a claude perms remove of ops from list.
func claudeRemove(list perms.ListName, ops ...perms.Op) claudePermsParams {
	return claudePermsParams{List: list, Ops: ops, Remove: true, Force: false}
}

// TestRunPermsCmd_AddBashGitSingleVariantAndCommits — a single git
// --bash add writes just the raw rule into the Claude allow list (git
// is not special-cased), commits permissions.json with the regenerated
// Claude settings, and leaves the frozen settings.json alone.
func TestRunPermsCmd_AddBashGitSingleVariantAndCommits(t *testing.T) {
	configDir, cfg, stderr := setupPermsTestRepo(t)
	require.NoError(t, runPermsCmd(context.Background(), cfg,
		claudeAdd(perms.ListAllow, false, perms.Op{Kind: perms.KindBash, Value: "git frobnicate *"})))

	allow := readPermsList(t, configDir, perms.ListAllow)
	assert.Contains(t, allow, "Bash(git frobnicate *)")
	assert.NotContains(t, allow, "Bash(git -C /* frobnicate *)",
		"git -C variant must not be generated anymore")

	f, err := permset.Load(filepath.Join(configDir, agentsPermsRelPath))
	require.NoError(t, err)
	assert.Contains(t, f.PerAgent[permset.Claude].Allow, "Bash(git frobnicate *)")
	assert.NotContains(t, f.Shared.Allow, "Bash(git frobnicate *)")

	assert.Equal(t, "feat(agents,perms): claude allow add 1 bash rule", gitLogSubject(t, configDir))
	assert.Contains(t, gitLogBody(t, configDir), "+ Bash(git frobnicate *)")
	assert.ElementsMatch(t, []string{agentsPermsRelPath, claudeNewSettingsRelPath}, headFiles(t, configDir))
	assert.Contains(t, stderr.String(), "added   allow -> Bash(git frobnicate *)")
	assert.Contains(t, stderr.String(), claudeCutoverNote)
	assertFrozenUntouched(t, configDir)
	assertClean(t, configDir)
}

// TestRunPermsCmd_BashGetsPathResolvedTwin — a --bash value whose
// command resolves on PATH gets the raw rule plus the absolute-path twin.
func TestRunPermsCmd_BashGetsPathResolvedTwin(t *testing.T) {
	configDir, cfg, _ := setupPermsTestRepo(t)
	require.NoError(t, runPermsCmd(context.Background(), cfg,
		claudeAdd(perms.ListAllow, false, perms.Op{Kind: perms.KindBash, Value: "ack *"})))

	allow := readPermsList(t, configDir, perms.ListAllow)
	assert.Contains(t, allow, "Bash(ack *)")
	assert.Contains(t, allow, "Bash(/opt/homebrew/bin/ack *)")
	assert.Equal(t, "feat(agents,perms): claude allow add 2 bash rules", gitLogSubject(t, configDir))
}

// TestRunPermsCmd_NoOpAddDoesNotCommit — adding rules that already
// exist exits 0 without producing a new commit. The Skipped listing
// still prints; the file is untouched.
func TestRunPermsCmd_NoOpAddDoesNotCommit(t *testing.T) {
	configDir, cfg, stderr := setupPermsTestRepo(t)
	op := perms.Op{Kind: perms.KindRead, Value: "file.txt"}
	require.NoError(t, runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAllow, false, op)))
	headBefore := headSHA(t, configDir)
	stderr.Reset()

	require.NoError(t, runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAllow, false, op)))

	assert.Equal(t, headBefore, headSHA(t, configDir), "no commit should be produced for a no-op")
	assert.Contains(t, stderr.String(), "skipped (add already in correct state): Read(file.txt)")
}

// TestRunPermsCmd_RemoveExisting — remove drops every variant that
// lives in the target list and commits with the right subject.
func TestRunPermsCmd_RemoveExisting(t *testing.T) {
	configDir, cfg, stderr := setupPermsTestRepo(t)
	op := perms.Op{Kind: perms.KindBash, Value: "ls"}
	require.NoError(t, runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAllow, false, op)))
	require.Contains(t, readPermsList(t, configDir, perms.ListAllow), "Bash(ls)")
	stderr.Reset()

	require.NoError(t, runPermsCmd(context.Background(), cfg, claudeRemove(perms.ListAllow, op)))

	assert.NotContains(t, readPermsList(t, configDir, perms.ListAllow), "Bash(ls)")
	assert.Equal(t, "feat(agents,perms): claude allow remove 1 bash rule", gitLogSubject(t, configDir))
	assert.Contains(t, stderr.String(), "removed allow <- Bash(ls)")
	assertFrozenUntouched(t, configDir)
}

// TestRunPermsCmd_AskMirrorsToCodex — a claude ask change is applied to
// per_agent.codex too, and says so.
func TestRunPermsCmd_AskMirrorsToCodex(t *testing.T) {
	configDir, cfg, stderr := setupPermsTestRepo(t)
	require.NoError(t, runPermsCmd(context.Background(), cfg,
		claudeAdd(perms.ListAsk, false, perms.Op{Kind: perms.KindRead, Value: "secrets.txt"})))

	f, err := permset.Load(filepath.Join(configDir, agentsPermsRelPath))
	require.NoError(t, err)
	assert.Contains(t, f.PerAgent[permset.Claude].Ask, "Read(secrets.txt)")
	assert.Contains(t, f.PerAgent[permset.Codex].Ask, "Read(secrets.txt)")
	assert.Contains(t, readPermsList(t, configDir, perms.ListAsk), "Read(secrets.txt)")
	assert.Contains(t, stderr.String(), "mirrored to per_agent.codex")
}

// TestRunPermsCmd_CrossListConflictWithoutForceErrors — adding a
// rule that lives in `ask` to `allow` fails without --force and
// leaves the file untouched (no commit).
func TestRunPermsCmd_CrossListConflictWithoutForceErrors(t *testing.T) {
	configDir, cfg, _ := setupPermsTestRepo(t)
	op := perms.Op{Kind: perms.KindRead, Value: "secrets.txt"}
	require.NoError(t, runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAsk, false, op)))
	headBefore := headSHA(t, configDir)

	err := runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAllow, false, op))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cross-list conflict")
	assert.Contains(t, err.Error(), "--force")
	assert.Contains(t, err.Error(), "Read(secrets.txt) currently in ask")

	assert.Equal(t, headBefore, headSHA(t, configDir), "conflict must not produce a commit")
	assertClean(t, configDir)
}

// TestRunPermsCmd_CrossListConflictWithForceMoves — same scenario
// with --force re-categorizes: the rule leaves `ask` and lands in
// `allow`, with a single commit reflecting the move.
func TestRunPermsCmd_CrossListConflictWithForceMoves(t *testing.T) {
	configDir, cfg, stderr := setupPermsTestRepo(t)
	op := perms.Op{Kind: perms.KindRead, Value: "secrets.txt"}
	require.NoError(t, runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAsk, false, op)))
	stderr.Reset()

	require.NoError(t, runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAllow, true, op)))

	assert.Contains(t, readPermsList(t, configDir, perms.ListAllow), "Read(secrets.txt)")
	assert.NotContains(t, readPermsList(t, configDir, perms.ListAsk), "Read(secrets.txt)")
	f, err := permset.Load(filepath.Join(configDir, agentsPermsRelPath))
	require.NoError(t, err)
	assert.NotContains(t, f.PerAgent[permset.Codex].Ask, "Read(secrets.txt)",
		"a --force move out of a mirrored list clears the codex copy")
	assert.Contains(t, stderr.String(), "moved   Read(secrets.txt): ask -> allow")
	assert.Equal(t, "feat(agents,perms): claude allow add 1 read rule", gitLogSubject(t, configDir))
}

// TestRunPermsCmd_PersonalComputerRequired — without
// PERSONAL_COMPUTER=true the command refuses to run, naming claude perms.
func TestRunPermsCmd_PersonalComputerRequired(t *testing.T) {
	_, cfg, _ := setupPermsTestRepo(t)
	t.Setenv("PERSONAL_COMPUTER", "")

	err := runPermsCmd(context.Background(), cfg,
		claudeAdd(perms.ListAllow, false, perms.Op{Kind: perms.KindBash, Value: "ls"}))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "claude perms commands only run on a personal computer")
}

// TestRunPermsCmd_NoFlagsErrors — empty ops list is a usage error
// (cobra can't catch this through "required" because each flag is
// individually optional).
func TestRunPermsCmd_NoFlagsErrors(t *testing.T) {
	_, cfg, _ := setupPermsTestRepo(t)
	err := runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAllow, false))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--bash, --read, --fetch, or --skill")
}

// TestRunPermsCmd_MultipleKindsCommitSubject — a mixed-kind batch
// produces a comma-separated kind summary.
func TestRunPermsCmd_MultipleKindsCommitSubject(t *testing.T) {
	configDir, cfg, _ := setupPermsTestRepo(t)
	require.NoError(t, runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAllow, false,
		perms.Op{Kind: perms.KindBash, Value: "ls"},
		perms.Op{Kind: perms.KindRead, Value: "file.txt"},
	)))
	assert.Equal(t, "feat(agents,perms): claude allow add 2 bash, read rules", gitLogSubject(t, configDir))
}

// TestRunPermsCmd_SkillKindEndToEnd — a Skill op produces exactly
// one Skill(<value>) rule in the target list and shows up in the
// commit subject's kind summary.
func TestRunPermsCmd_SkillKindEndToEnd(t *testing.T) {
	configDir, cfg, _ := setupPermsTestRepo(t)
	require.NoError(t, runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAllow, false,
		perms.Op{Kind: perms.KindSkill, Value: "fixture-plugin:fixture-skill"})))

	assert.Contains(t, readPermsList(t, configDir, perms.ListAllow),
		"Skill(fixture-plugin:fixture-skill)",
		"the rule should land in the Claude allow list verbatim")
	assert.Equal(t, "feat(agents,perms): claude allow add 1 skill rule", gitLogSubject(t, configDir))
}

// TestRunPermsCmd_SkillKindCanonicalOrderInSubject — when Skill is
// batched with other kinds, the kind summary is in alphabetical order.
func TestRunPermsCmd_SkillKindCanonicalOrderInSubject(t *testing.T) {
	configDir, cfg, _ := setupPermsTestRepo(t)
	require.NoError(t, runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAllow, false,
		perms.Op{Kind: perms.KindSkill, Value: "fixture-plugin:fixture-skill"},
		perms.Op{Kind: perms.KindBash, Value: "ls"},
		perms.Op{Kind: perms.KindFetch, Value: "fixture.example"},
	)))
	assert.Equal(t, "feat(agents,perms): claude allow add 3 bash, skill, webfetch rules", gitLogSubject(t, configDir))
}

// withDryRun returns a copy of cfg with dryRun=true and a real
// reporter wired to stderr, mirroring what applyDryRunFromFlags does
// at the cobra layer. Used to exercise runPermsCmd directly under
// dry-run without going through cobra flag parsing.
func withDryRun(cfg *appConfig, stderr *bytes.Buffer) *appConfig {
	cfg.dryRun = true
	cfg.reporter = dryrun.NewReporter(stderr)
	cfg.streams.Err = stderr
	return cfg
}

// TestRunPermsCmd_DryRunAddDoesNotTouchFile — under dryRun no file in
// the fixture changes and no commit is produced.
func TestRunPermsCmd_DryRunAddDoesNotTouchFile(t *testing.T) {
	configDir, cfg, _ := setupPermsTestRepo(t)
	before := snapshotTree(t, configDir)
	headBefore := headSHA(t, configDir)

	var stderr bytes.Buffer
	cfg = withDryRun(cfg, &stderr)
	require.NoError(t, runPermsCmd(context.Background(), cfg,
		claudeAdd(perms.ListAllow, false, perms.Op{Kind: perms.KindBash, Value: "ls"})))

	assert.Equal(t, before, snapshotTree(t, configDir), "dry-run must not modify any file")
	assert.Equal(t, headBefore, headSHA(t, configDir), "dry-run must not produce a commit")
}

// TestRunPermsCmd_DryRunAddPrintsWouldVerbs — the per-rule listing
// shows "would add" instead of "added"; the reporter emits the
// would-be git add and git commit shellouts so the preview is
// self-contained.
func TestRunPermsCmd_DryRunAddPrintsWouldVerbs(t *testing.T) {
	_, cfg, _ := setupPermsTestRepo(t)
	var stderr bytes.Buffer
	cfg = withDryRun(cfg, &stderr)

	require.NoError(t, runPermsCmd(context.Background(), cfg,
		claudeAdd(perms.ListAllow, false, perms.Op{Kind: perms.KindBash, Value: "ls"})))

	out := stderr.String()
	assert.Contains(t, out, "would add   allow -> Bash(ls)", "verbs should flip to would-form under dry-run")
	assert.NotContains(t, out, "\nadded   allow", "non-dry-run verb form must not leak through")
	assert.Contains(t, out, "add -- "+agentsPermsRelPath, "would-be git add shellout missing")
	assert.NotContains(t, out, frozenSettingsRelPath, "the frozen settings must not be staged")
	assert.Contains(t, out, "feat(agents,perms): claude allow add 1 bash rule", "would-be commit subject missing")
}

// TestRunPermsCmd_DryRunNoOpStaysQuiet — when the add would be a
// no-op (all rules already present), dry-run prints the skipped
// listing AND emits no would-run shellouts (nothing would commit).
func TestRunPermsCmd_DryRunNoOpStaysQuiet(t *testing.T) {
	_, cfg, _ := setupPermsTestRepo(t)
	op := perms.Op{Kind: perms.KindRead, Value: "a.txt"}
	require.NoError(t, runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAllow, false, op)))

	var stderr bytes.Buffer
	cfg = withDryRun(cfg, &stderr)
	require.NoError(t, runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAllow, false, op)))

	out := stderr.String()
	assert.Contains(t, out, "skipped (add already in correct state): Read(a.txt)")
	assert.NotContains(t, out, "would run", "no-op dry-run must not emit a would-commit shellout")
}

// TestRunPermsCmd_DryRunRemove — remove under dry-run prints
// "would remove" and emits the would-be commit shellout; the files
// stay put.
func TestRunPermsCmd_DryRunRemove(t *testing.T) {
	configDir, cfg, _ := setupPermsTestRepo(t)
	op := perms.Op{Kind: perms.KindRead, Value: "a.txt"}
	require.NoError(t, runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAllow, false, op)))
	before := snapshotTree(t, configDir)

	var stderr bytes.Buffer
	cfg = withDryRun(cfg, &stderr)
	require.NoError(t, runPermsCmd(context.Background(), cfg, claudeRemove(perms.ListAllow, op)))

	assert.Equal(t, before, snapshotTree(t, configDir))
	out := stderr.String()
	assert.Contains(t, out, "would remove allow <- Read(a.txt)")
	assert.Contains(t, out, "feat(agents,perms): claude allow remove 1 read rule")
}

// TestRunPermsCmd_DryRunCrossListConflictStillErrors — dry-run does
// not bypass the cross-list conflict check; without --force, the
// preview itself fails so the user can't be misled into thinking
// the operation would succeed.
func TestRunPermsCmd_DryRunCrossListConflictStillErrors(t *testing.T) {
	configDir, cfg, _ := setupPermsTestRepo(t)
	op := perms.Op{Kind: perms.KindRead, Value: "s.txt"}
	require.NoError(t, runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAsk, false, op)))
	before := snapshotTree(t, configDir)

	var stderr bytes.Buffer
	cfg = withDryRun(cfg, &stderr)
	err := runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAllow, false, op))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cross-list conflict")
	assert.Equal(t, before, snapshotTree(t, configDir))
}

// TestRunPermsCmd_CrossListConflictErrorIsStillErrorsAs — the
// formatted error rendered to the user must still wrap the
// underlying *perms.ConflictError so downstream code (and
// future tests) can errors.As it without depending on the message
// string.
func TestRunPermsCmd_CrossListConflictErrorIsStillErrorsAs(t *testing.T) {
	_, cfg, _ := setupPermsTestRepo(t)
	op := perms.Op{Kind: perms.KindRead, Value: "secrets.txt"}
	require.NoError(t, runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAsk, false, op)))

	err := runPermsCmd(context.Background(), cfg, claudeAdd(perms.ListAllow, false, op))
	require.Error(t, err)
	var conflictErr *perms.ConflictError
	require.ErrorAs(t, err, &conflictErr,
		"formatted error must still wrap the *ConflictError")
	require.Len(t, conflictErr.Conflicts, 1)
	assert.Equal(t, perms.ListAsk, conflictErr.Conflicts[0].In)
}

// TestClaudePerms_CobraWiring — `claude perms <list> add|remove` parses
// every flag and lands in the Claude scope.
func TestClaudePerms_CobraWiring(t *testing.T) {
	configDir, cfg, _ := setupPermsTestRepo(t)
	run := func(args ...string) error {
		cmd := newClaudeCmd(cfg)
		cmd.SetArgs(append([]string{"perms"}, args...))
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})
		return cmd.ExecuteContext(t.Context())
	}

	require.NoError(t, run("deny", "add", "--read", "secret.txt", "--fetch", "fixture.example"))
	assert.Equal(t, "feat(agents,perms): claude deny add 2 read, webfetch rules", gitLogSubject(t, configDir))
	assert.Contains(t, readPermsList(t, configDir, perms.ListDeny), "Read(secret.txt)")

	require.NoError(t, run("allow", "add", "--force", "--read", "secret.txt"))
	assert.Contains(t, readPermsList(t, configDir, perms.ListAllow), "Read(secret.txt)")
	assert.NotContains(t, readPermsList(t, configDir, perms.ListDeny), "Read(secret.txt)")

	require.NoError(t, run("allow", "remove", "--read", "secret.txt"))
	assert.NotContains(t, readPermsList(t, configDir, perms.ListAllow), "Read(secret.txt)")

	require.Error(t, run("allow", "remove", "--force", "--read", "secret.txt"),
		"remove has no --force flag")
	assertFrozenUntouched(t, configDir)
}

// TestPermsFlags_ToOpsTrimsAndDropsEmpties — `--bash ,,foo, bar ` is
// equivalent to two distinct Op values "foo" and "bar", no empty
// entries leaking through.
func TestPermsFlags_ToOpsTrimsAndDropsEmpties(t *testing.T) {
	f := &permsFlags{bash: []string{"", "  ", "foo", "  bar  "}}
	ops := f.toOps()
	require.Len(t, ops, 2)
	assert.Equal(t, "foo", ops[0].Value)
	assert.Equal(t, "bar", ops[1].Value)
}

// makeApplyDryRunFixture returns a cmd with --dry-run declared
// directly (not as a persistent flag inherited from a parent), plus
// an appConfig that starts in non-dry-run state. The persistent-flag
// inheritance path is covered end-to-end by the TestRunPermsCmd_*
// integration tests; this fixture isolates the resolve+swap logic.
func makeApplyDryRunFixture(t *testing.T) (*cobra.Command, *appConfig) {
	t.Helper()
	cmd := &cobra.Command{Use: "test"}
	cmd.Flags().Bool("dry-run", false, "test")
	cfg := &appConfig{
		streams:  iox.Streams{In: strings.NewReader(""), Out: io.Discard, Err: &bytes.Buffer{}},
		reporter: dryrun.NewNullReporter(),
	}
	return cmd, cfg
}

// TestApplyDryRunFromFlags_FlagWinsOverEnv — explicit `--dry-run=true`
// flips cfg.dryRun + swaps in a real reporter. Flag-set wins even
// when the env var is unset.
func TestApplyDryRunFromFlags_FlagWinsOverEnv(t *testing.T) {
	t.Setenv("MELVIN_DRY_RUN", "")
	cmd, cfg := makeApplyDryRunFixture(t)
	require.NoError(t, cmd.Flags().Set("dry-run", "true"))

	require.NoError(t, applyDryRunFromFlags(cmd, cfg))
	assert.True(t, cfg.dryRun)
	assert.NotEqual(t, dryrun.NewNullReporter(), cfg.reporter,
		"reporter should be swapped to the real impl, not stay as null")
}

// TestApplyDryRunFromFlags_EnvWinsWhenFlagUnchanged — flag stays at
// its default (false, .Changed=false), env=true → resolved true.
// The whole point of resolveBool's flag→env→fallback chain.
func TestApplyDryRunFromFlags_EnvWinsWhenFlagUnchanged(t *testing.T) {
	t.Setenv("MELVIN_DRY_RUN", "true")
	cmd, cfg := makeApplyDryRunFixture(t)

	require.NoError(t, applyDryRunFromFlags(cmd, cfg))
	assert.True(t, cfg.dryRun)
}

// TestApplyDryRunFromFlags_NeitherFlagNorEnv — both unset → resolved
// false, cfg.reporter stays at the null impl (no real reporter
// swap-in).
func TestApplyDryRunFromFlags_NeitherFlagNorEnv(t *testing.T) {
	t.Setenv("MELVIN_DRY_RUN", "")
	cmd, cfg := makeApplyDryRunFixture(t)
	initialReporter := cfg.reporter

	require.NoError(t, applyDryRunFromFlags(cmd, cfg))
	assert.False(t, cfg.dryRun)
	assert.Equal(t, initialReporter, cfg.reporter,
		"reporter must not be re-swapped when dry-run is false")
}
