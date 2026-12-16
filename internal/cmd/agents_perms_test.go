package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/agents/permset"
	"github.com/Nivl/config/internal/claude/perms"
	"github.com/Nivl/config/internal/dryrun"
)

// setupAgentsPermsRepo builds a fixture config repo from the real generator
// sources, generates every output, and commits it all. ack resolves to
// /opt/homebrew/bin/ack and every other command is unresolved, so Bash
// variants are the same on any machine.
func setupAgentsPermsRepo(t *testing.T) (string, *appConfig, *bytes.Buffer) {
	t.Helper()
	t.Cleanup(perms.SetLookPath(func(name string) (string, error) {
		if name == "ack" {
			return "/opt/homebrew/bin/ack", nil
		}
		return "", exec.ErrNotFound
	}))
	dir, cfg, stderr := setupAgentsTestRepo(t)
	require.NoError(t, agentsGenerate(t.Context(), cfg, agentsGenerateParams{Check: false}))
	for _, args := range [][]string{
		{"init", "-q", "--initial-branch=main"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "Test"},
		{"config", "commit.gpgsign", "false"},
		{"add", "."},
		{"commit", "-q", "-m", "initial"},
	} {
		out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		require.NoError(t, err, "git %v: %s", args, out)
	}
	t.Setenv("PERSONAL_COMPUTER", "true")
	stderr.Reset()
	return dir, cfg, stderr
}

// readFixture returns the content of rel under dir.
func readFixture(t *testing.T, dir, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, rel))
	require.NoError(t, err, rel)
	return string(data)
}

// headFiles lists the files HEAD's commit touched.
func headFiles(t *testing.T, dir string) []string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", "-C", dir, "show", "--name-only", "--pretty=format:", "HEAD").CombinedOutput()
	require.NoError(t, err, "git show: %s", out)
	return strings.Fields(string(out))
}

// headSHA returns HEAD's commit id.
func headSHA(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", "-C", dir, "rev-parse", "HEAD").CombinedOutput()
	require.NoError(t, err, "git rev-parse: %s", out)
	return strings.TrimSpace(string(out))
}

// assertClean fails when the fixture work tree has uncommitted changes.
func assertClean(t *testing.T, dir string) {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", "-C", dir, "status", "--porcelain").CombinedOutput()
	require.NoError(t, err, "git status: %s", out)
	assert.Empty(t, strings.TrimSpace(string(out)), "work tree must be clean")
}

// bashOp is one --bash value.
func bashOp(v string) []perms.Op { return []perms.Op{{Kind: perms.KindBash, Value: v}} }

func TestAgentsPerms_SharedAddRegeneratesAllThree(t *testing.T) {
	dir, cfg, stderr := setupAgentsPermsRepo(t)
	require.NoError(t, runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAllow, Scope: permset.ScopeShared, Ops: bashOp("ack *"), Remove: false, Force: false,
	}))

	assert.Contains(t, readFixture(t, dir, "shared_config/claude_new/settings.json"), `"Bash(ack *)"`)
	assert.Contains(t, readFixture(t, dir, "shared_config/claude_new/settings.json"), `"Bash(/opt/homebrew/bin/ack *)"`)
	assert.Contains(t, readFixture(t, dir, "shared_config/.codex/rules/melvin.rules"), `pattern=["ack"]`)
	// Gemini grants no Bash allow outside geminiSafeBash, so the rule is
	// recorded as a Gemini gap and the managed settings stay as they were.
	assert.Contains(t, readFixture(t, dir, "shared_config/.gemini/PERMISSION-GAPS.md"), "`Bash(ack *)`")
	assert.NotContains(t, readFixture(t, dir, "shared_config/.gemini/settings.managed.json"), "ack")

	files := headFiles(t, dir)
	assert.Contains(t, files, agentsPermsRelPath)
	assert.Contains(t, files, "shared_config/claude_new/settings.json")
	assert.Contains(t, files, "shared_config/.codex/rules/melvin.rules")
	assert.Contains(t, files, "shared_config/.gemini/PERMISSION-GAPS.md")
	assert.Equal(t, "feat(agents,perms): shared allow add 2 bash rules", gitLogSubject(t, dir))
	assertClean(t, dir)
	assert.NotContains(t, stderr.String(), "cutover")
	require.NoError(t, agentsGenerate(t.Context(), cfg, agentsGenerateParams{Check: true}))
}

func TestAgentsPerms_ClaudeScopeOnlyTouchesClaude(t *testing.T) {
	dir, cfg, _ := setupAgentsPermsRepo(t)
	require.NoError(t, runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAllow, Scope: permset.ScopeClaude, Ops: bashOp("ack *"), Remove: false, Force: false,
	}))

	f, err := permset.Load(filepath.Join(dir, agentsPermsRelPath))
	require.NoError(t, err)
	assert.Contains(t, f.PerAgent[permset.Claude].Allow, "Bash(ack *)")
	assert.NotContains(t, f.Shared.Allow, "Bash(ack *)")
	assert.ElementsMatch(t, []string{agentsPermsRelPath, "shared_config/claude_new/settings.json"}, headFiles(t, dir))
	assert.Equal(t, "feat(agents,perms): claude allow add 2 bash rules", gitLogSubject(t, dir))
	assertClean(t, dir)
}

func TestAgentsPerms_ClaudeAskMirrorsToCodex(t *testing.T) {
	dir, cfg, stderr := setupAgentsPermsRepo(t)
	require.NoError(t, runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAsk, Scope: permset.ScopeClaude, Ops: bashOp("terraform *"), Remove: false, Force: false,
	}))
	f, err := permset.Load(filepath.Join(dir, agentsPermsRelPath))
	require.NoError(t, err)
	assert.Contains(t, f.PerAgent[permset.Claude].Ask, "Bash(terraform *)")
	assert.Contains(t, f.PerAgent[permset.Codex].Ask, "Bash(terraform *)")
	assert.Contains(t, readFixture(t, dir, "shared_config/.codex/rules/melvin.rules"), `pattern=["terraform"], decision="prompt"`)
	assert.Contains(t, stderr.String(), "mirrored to per_agent.codex")

	require.NoError(t, runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAsk, Scope: permset.ScopeClaude, Ops: bashOp("terraform *"), Remove: true, Force: false,
	}))
	f, err = permset.Load(filepath.Join(dir, agentsPermsRelPath))
	require.NoError(t, err)
	assert.NotContains(t, f.PerAgent[permset.Claude].Ask, "Bash(terraform *)")
	assert.NotContains(t, f.PerAgent[permset.Codex].Ask, "Bash(terraform *)")
	assert.Equal(t, f.PerAgent[permset.Claude].Ask, f.PerAgent[permset.Codex].Ask)
	assert.Equal(t, f.PerAgent[permset.Claude].Deny, f.PerAgent[permset.Codex].Deny)
}

func TestAgentsPerms_CrossScopeConflict(t *testing.T) {
	dir, cfg, _ := setupAgentsPermsRepo(t)
	require.NoError(t, runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAllow, Scope: permset.ScopeShared, Ops: bashOp("tofu *"), Remove: false, Force: false,
	}))
	before := headSHA(t, dir)

	err := runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAsk, Scope: permset.ScopeClaude, Ops: bashOp("tofu *"), Remove: false, Force: false,
	})
	require.Error(t, err)
	var conflict *perms.ConflictError
	require.ErrorAs(t, err, &conflict)
	assert.Equal(t, perms.ListAllow, conflict.Conflicts[0].In)
	assert.Contains(t, err.Error(), "--force")

	// --force from the claude scope cannot clear a shared rule.
	err = runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAsk, Scope: permset.ScopeClaude, Ops: bashOp("tofu *"), Remove: false, Force: true,
	})
	require.ErrorAs(t, err, &conflict)
	assert.Contains(t, err.Error(), "--scope shared")
	assert.Equal(t, before, headSHA(t, dir))
	assertClean(t, dir)
}

func TestAgentsPerms_GapPrinted(t *testing.T) {
	dir, cfg, stderr := setupAgentsPermsRepo(t)
	require.NoError(t, runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAllow, Scope: permset.ScopeShared, Ops: bashOp("* --foo"), Remove: false, Force: false,
	}))
	out := stderr.String()
	assert.Contains(t, out, "Not expressible for codex: Bash(* --foo) (")
	assert.Contains(t, out, "Not expressible for gemini: Bash(* --foo) (")
	assert.NotContains(t, out, "Not expressible for claude")
	assert.Contains(t, readFixture(t, dir, "shared_config/claude_new/settings.json"), `"Bash(* --foo)"`)
	assert.Contains(t, readFixture(t, dir, "shared_config/.codex/PERMISSION-GAPS.md"), "`Bash(* --foo)`")
	assert.Contains(t, readFixture(t, dir, "shared_config/.gemini/PERMISSION-GAPS.md"), "`Bash(* --foo)`")
}

func TestAgentsPerms_FetchKeepsCodexNetworkOff(t *testing.T) {
	dir, cfg, stderr := setupAgentsPermsRepo(t)
	require.NoError(t, runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAllow, Scope: permset.ScopeShared, Ops: []perms.Op{{Kind: perms.KindFetch, Value: "example.org"}}, Remove: false, Force: false,
	}))
	assert.Contains(t, readFixture(t, dir, "shared_config/claude_new/settings.json"), `"WebFetch(domain:example.org)"`)
	assert.Contains(t, readFixture(t, dir, "shared_config/.gemini/settings.managed.json"), "read_url(example.org)")
	profile := readFixture(t, dir, "shared_config/.codex/config.managed.toml")
	assert.Contains(t, profile, "network.enabled = false")
	assert.NotContains(t, profile, "example.org")
	assert.NotContains(t, headFiles(t, dir), "shared_config/.codex/config.managed.toml")
	assert.Contains(t, stderr.String(), "Not expressible for codex: WebFetch(domain:example.org) (Codex network is disabled in the profile)")
}

func TestAgentsPerms_DryRunWritesNothing(t *testing.T) {
	dir, cfg, _ := setupAgentsPermsRepo(t)
	before := headSHA(t, dir)
	var stderr bytes.Buffer
	cfg.dryRun = true
	cfg.reporter = dryrun.NewReporter(&stderr)
	cfg.streams.Err = &stderr

	require.NoError(t, runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAllow, Scope: permset.ScopeShared, Ops: bashOp("ack *"), Remove: false, Force: false,
	}))
	assert.Equal(t, before, headSHA(t, dir))
	assertClean(t, dir)
	out := stderr.String()
	assert.Contains(t, out, "would add")
	assert.Contains(t, out, filepath.Join(dir, "shared_config", "claude_new", "settings.json"))
	assert.Contains(t, out, "feat(agents,perms): shared allow add 2 bash rules")
	assert.NotContains(t, out, "cutover")
}

func TestAgentsPerms_StaleGeneratedFilesRefused(t *testing.T) {
	dir, cfg, _ := setupAgentsPermsRepo(t)
	path := filepath.Join(dir, "shared_config", ".codex", "rules", "melvin.rules")
	require.NoError(t, os.WriteFile(path, []byte("hand edit\n"), 0o644))
	err := runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAllow, Scope: permset.ScopeShared, Ops: bashOp("ack *"), Remove: false, Force: false,
	})
	require.ErrorIs(t, err, errGeneratedStale)
	assert.NotContains(t, readFixture(t, dir, agentsPermsRelPath), "Bash(ack *)")
}

func TestAgentsPerms_NoOpDoesNotCommit(t *testing.T) {
	dir, cfg, stderr := setupAgentsPermsRepo(t)
	require.NoError(t, runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAllow, Scope: permset.ScopeShared, Ops: bashOp("ack *"), Remove: false, Force: false,
	}))
	before := headSHA(t, dir)
	stderr.Reset()
	require.NoError(t, runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAllow, Scope: permset.ScopeShared, Ops: bashOp("ack *"), Remove: false, Force: false,
	}))
	assert.Equal(t, before, headSHA(t, dir))
	assert.Contains(t, stderr.String(), "skipped (add already in correct state): Bash(ack *)")
}

func TestAgentsPerms_PersonalComputerRequired(t *testing.T) {
	_, cfg, _ := setupAgentsPermsRepo(t)
	t.Setenv("PERSONAL_COMPUTER", "")
	err := runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAllow, Scope: permset.ScopeShared, Ops: bashOp("ack *"), Remove: false, Force: false,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "personal computer")
}

func TestAgentsPerms_CobraWiring(t *testing.T) {
	dir, cfg, _ := setupAgentsPermsRepo(t)
	cmd := newAgentsCmd(cfg)
	cmd.SetArgs([]string{"perms", "deny", "add", "--scope", "gemini", "--read", "secret.txt"})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	require.NoError(t, cmd.ExecuteContext(t.Context()))
	assert.Equal(t, "feat(agents,perms): gemini deny add 1 read rule", gitLogSubject(t, dir))

	cmd = newAgentsCmd(cfg)
	cmd.SetArgs([]string{"perms", "deny", "add", "--scope", "nope", "--read", "x"})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	require.Error(t, cmd.ExecuteContext(t.Context()))
}

// snapshotTree returns every file under dir except .git, keyed by path.
func snapshotTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	require.NoError(t, filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[path] = string(data)
		return nil
	}))
	return out
}

// runGitFixture runs git in the fixture dir and fails the test on error.
func runGitFixture(t *testing.T, dir string, args ...string) {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
}

func TestAgentsPerms_FailedCommitRollsBack(t *testing.T) {
	dir, cfg, stderr := setupAgentsPermsRepo(t)
	hooks := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(hooks, "pre-commit"), []byte("#!/bin/sh\nexit 1\n"), 0o755))
	runGitFixture(t, dir, "config", "core.hooksPath", hooks)
	before := snapshotTree(t, dir)
	head := headSHA(t, dir)

	err := runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAllow, Scope: permset.ScopeShared, Ops: bashOp("ack *"), Remove: false, Force: false,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "git commit")
	assert.Equal(t, before, snapshotTree(t, dir), "every file must be back to its pre-run bytes")
	assert.Equal(t, head, headSHA(t, dir))
	assertClean(t, dir)
	assert.NotContains(t, stderr.String(), "cutover")
}

func TestAgentsPerms_FailedCommitRemovesNewFile(t *testing.T) {
	dir, cfg, _ := setupAgentsPermsRepo(t)
	gone := filepath.Join(dir, "shared_config", ".gemini", "PERMISSION-GAPS.md")
	runGitFixture(t, dir, "rm", "-q", "shared_config/.gemini/PERMISSION-GAPS.md")
	runGitFixture(t, dir, "commit", "-q", "-m", "drop gaps file")
	hooks := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(hooks, "pre-commit"), []byte("#!/bin/sh\nexit 1\n"), 0o755))
	runGitFixture(t, dir, "config", "core.hooksPath", hooks)

	// The missing file makes the generated set stale, which the gate refuses,
	// so call the write step directly.
	f, err := permset.Load(filepath.Join(dir, agentsPermsRelPath))
	require.NoError(t, err)
	p := agentsPermsParams{List: perms.ListAllow, Scope: permset.ScopeShared, Ops: bashOp("ack *"), Remove: false, Force: false}
	diff, err := permset.Add(f, p.Scope, p.List, p.Ops, p.Force)
	require.NoError(t, err)
	require.Error(t, writeAndCommit(t.Context(), cfg, dir, f, p, diff))
	_, statErr := os.Stat(gone)
	require.ErrorIs(t, statErr, os.ErrNotExist, "a file the run created must be removed")
	assertClean(t, dir)
}

func TestAgentsPerms_DirtyFilesRefused(t *testing.T) {
	dir, cfg, _ := setupAgentsPermsRepo(t)
	perm := filepath.Join(dir, agentsPermsRelPath)
	data, err := os.ReadFile(perm)
	require.NoError(t, err)
	reformatted := strings.Replace(string(data), "{\n", "{\n\n", 1)
	require.NoError(t, os.WriteFile(perm, []byte(reformatted), 0o644))
	head := headSHA(t, dir)

	err = runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAllow, Scope: permset.ScopeShared, Ops: bashOp("ack *"), Remove: false, Force: false,
	})
	require.ErrorIs(t, err, errDirtyPermsFiles)
	assert.Contains(t, err.Error(), agentsPermsRelPath)
	assert.Equal(t, reformatted, readFixture(t, dir, agentsPermsRelPath), "a refused run must not touch the file")
	assert.Equal(t, head, headSHA(t, dir))
}

func TestAgentsPerms_StagedGeneratedFileRefused(t *testing.T) {
	dir, cfg, _ := setupAgentsPermsRepo(t)
	rel := "shared_config/.codex/PERMISSION-GAPS.md"
	// A staged mode change leaves the bytes as generated, so only the dirty
	// gate can catch it.
	runGitFixture(t, dir, "update-index", "--chmod=+x", rel)

	err := runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAllow, Scope: permset.ScopeShared, Ops: bashOp("ack *"), Remove: false, Force: false,
	})
	require.ErrorIs(t, err, errDirtyPermsFiles)
	assert.Contains(t, err.Error(), rel)
}

// TestAgentsPerms_NoCutoverNote checks that no scope prints a note
// about the live ~/.claude/settings.json waiting for a cutover, since
// Claude now syncs the regenerated settings.json.
func TestAgentsPerms_NoCutoverNote(t *testing.T) {
	for _, scope := range []permset.Scope{permset.ScopeShared, permset.ScopeClaude, permset.ScopeCodex, permset.ScopeGemini} {
		t.Run(string(scope), func(t *testing.T) {
			_, cfg, stderr := setupAgentsPermsRepo(t)
			require.NoError(t, runAgentsPerms(t.Context(), cfg, agentsPermsParams{
				List: perms.ListDeny, Scope: scope, Ops: []perms.Op{{Kind: perms.KindRead, Value: "secret.txt"}}, Remove: false, Force: false,
			}))
			assert.NotContains(t, stderr.String(), "cutover")
			assert.NotContains(t, stderr.String(), "~/.claude/settings.json")
		})
	}
}

func TestAgentsPerms_CodexDowngradePrinted(t *testing.T) {
	_, cfg, stderr := setupAgentsPermsRepo(t)
	require.NoError(t, runAgentsPerms(t.Context(), cfg, agentsPermsParams{
		List: perms.ListAllow, Scope: permset.ScopeShared, Ops: bashOp("ack *"), Remove: false, Force: false,
	}))
	out := stderr.String()
	assert.Contains(t, out, "Downgraded for codex: Bash(/opt/homebrew/bin/ack *) (written as a prompt, ")
	assert.NotContains(t, out, "Not expressible for codex: Bash(/opt/homebrew/bin/ack *)")
	assert.Contains(t, out, "Not expressible for gemini: Bash(/opt/homebrew/bin/ack *)")
}
