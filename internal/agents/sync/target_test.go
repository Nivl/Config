package sync

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/claude/sync/prompt"
	"github.com/Nivl/config/internal/claude/sync/prompt/prompttest"
	"github.com/Nivl/config/internal/claude/sync/state"
	"github.com/Nivl/config/internal/dryrun"
)

// writeFiles writes every rel -> content pair under root, creating
// parent dirs.
func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
	}
}

// runSync runs a non-dry-run Sync of tg with the production prompter,
// which answers every conflict with resolution. It returns the summary
// and everything written to Out.
func runSync(t *testing.T, tg Target, mode Mode, resolution string) (summary Summary, out string) {
	t.Helper()
	var buf bytes.Buffer
	reporter := dryrun.NewNullReporter()
	summary, err := Sync(context.Background(), tg, Options{
		Out:      &buf,
		Prompter: prompt.NewPrompter(state.PathsFor(tg), strings.NewReader(""), &buf, resolution, false, reporter),
		NewGit:   nil,
		Reporter: reporter,
		Mode:     mode,
		DryRun:   false,
	})
	require.NoError(t, err)
	return summary, buf.String()
}

// newCodexFixture builds a config repo holding the Codex sources and
// one shared skill, committed once, and returns the Codex target over
// an empty temp home.
func newCodexFixture(t *testing.T) (tg Target, home string) {
	t.Helper()
	tmp := t.TempDir()
	config := filepath.Join(tmp, "config")
	home = filepath.Join(tmp, "home")
	writeFiles(t, config, map[string]string{
		".githooks/pre-commit":                         "#!/bin/sh\nexit 0\n",
		"shared_config/.codex/AGENTS.md":               "repo agents\n",
		"shared_config/.codex/agents/reviewer.toml":    "name = \"reviewer\"\n",
		"shared_config/.codex/workflows/run.mjs":       "run\n",
		"shared_config/.codex/rules/melvin.rules":      "prefix_rule()\n",
		"shared_config/.agents/skills/fix-pr/SKILL.md": "fix-pr\n",
	})
	commitAll(t, config)
	return CodexTarget(config, home), home
}

// TestCodexTarget_Items pins the Codex items, its state dir under
// shared_config/.sync-state and the default protected list.
func TestCodexTarget_Items(t *testing.T) {
	tg := CodexTarget("/u/.melvin/config", "/u")
	assert.Equal(t, []Item{
		{HomeRel: "AGENTS.md", RepoRel: "shared_config/.codex/AGENTS.md", LegacyRepoRel: "", Kind: KindFile},
		{HomeRel: "agents", RepoRel: "shared_config/.codex/agents", LegacyRepoRel: "", Kind: KindLinkedDir},
		{HomeRel: "workflows", RepoRel: "shared_config/.codex/workflows", LegacyRepoRel: "", Kind: KindLinkedDir},
		{HomeRel: "rules/melvin.rules", RepoRel: "shared_config/.codex/rules/melvin.rules", LegacyRepoRel: "", Kind: KindFile},
		{HomeRel: "../.agents/skills", RepoRel: "shared_config/.agents/skills", LegacyRepoRel: "", Kind: KindLinkedDir},
	}, tg.Items)
	assert.Equal(t, "codex", tg.Name)
	assert.Equal(t, "/u/.codex", tg.HomeDir)
	assert.Equal(t, "/u/.melvin/config/shared_config/.sync-state/codex", tg.StateDir)
	assert.Empty(t, tg.LegacyStateDir)
	assert.Equal(t, wantProtected(), tg.Protected)
	require.NoError(t, tg.Validate())
}

// TestClaudeTarget_Items pins the new-layout Claude items, each merged
// one with its legacy path, and the state dirs.
func TestClaudeTarget_Items(t *testing.T) {
	tg := ClaudeTarget("/u/.melvin/config", "/u")
	const n, l = "shared_config/claude_new/", "shared_config/.claude/"
	assert.Equal(t, []Item{
		{HomeRel: "settings.json", RepoRel: n + "settings.json", LegacyRepoRel: l + "settings.json", Kind: KindSettings},
		{HomeRel: "CLAUDE.md", RepoRel: n + "CLAUDE.md", LegacyRepoRel: l + "CLAUDE.md", Kind: KindFile},
		{HomeRel: "AGENTS.md", RepoRel: n + "AGENTS.md", LegacyRepoRel: l + "AGENTS.md", Kind: KindFile},
		{HomeRel: "skills", RepoRel: "shared_config/.agents/skills", LegacyRepoRel: "", Kind: KindLinkedDir},
		{HomeRel: "workflows", RepoRel: n + "workflows", LegacyRepoRel: "", Kind: KindLinkedDir},
		{HomeRel: "agents", RepoRel: n + "agents", LegacyRepoRel: l + "agents", Kind: KindMergedDir},
		{HomeRel: "commands", RepoRel: n + "commands", LegacyRepoRel: l + "commands", Kind: KindMergedDir},
	}, tg.Items)
	assert.Equal(t, "/u/.claude", tg.HomeDir)
	assert.Equal(t, "/u/.melvin/config/shared_config/.sync-state/claude", tg.StateDir)
	assert.Equal(t, ClaudeLegacyTarget("/u/.melvin/config", "/u").StateDir, tg.LegacyStateDir)
	assert.Equal(t, wantProtected(), tg.Protected)
	require.NoError(t, tg.Validate())
}

// wantProtected is the protected list every target must
// carry.
func wantProtected() []string {
	return []string{"auth.json", ".credentials*", "**/mcp_oauth_tokens.json*", "**/mcp_config.json"}
}

// TestGeminiTarget_RefusedUntilItemsExist runs the stub target and
// expects ErrInvalidTarget rather than a silent empty sync.
func TestGeminiTarget_RefusedUntilItemsExist(t *testing.T) {
	tg := GeminiTarget("/u/.melvin/config", "/u")
	assert.Equal(t, "/u/.gemini", tg.HomeDir)
	assert.Equal(t, "/u/.melvin/config/shared_config/.sync-state/gemini", tg.StateDir)
	assert.Equal(t, wantProtected(), tg.Protected)
	require.ErrorIs(t, tg.Validate(), ErrInvalidTarget)
}

// TestCodexTarget_HomeRelClimbsToHomeAgents resolves the one item that
// climbs out of ~/.codex to $HOME/.agents/skills.
func TestCodexTarget_HomeRelClimbsToHomeAgents(t *testing.T) {
	tg := CodexTarget("/u/.melvin/config", "/u")
	require.NoError(t, tg.Validate())
	p := state.PathsFor(tg)
	assert.Equal(t, "/u/.agents/skills", p.HomePath("../.agents/skills"))
	assert.Equal(t, "/u/.agents/skills/fix-pr", p.HomePath("../.agents/skills/fix-pr"))
	assert.Equal(t, "/u/.melvin/config/shared_config/.agents/skills/fix-pr", p.RepoPath("../.agents/skills/fix-pr"))
}

// TestTarget_RejectsHomeRelOutsideHome refuses every item path that
// does not resolve strictly inside $HOME, and Sync refuses such a
// target before it touches the home dir.
func TestTarget_RejectsHomeRelOutsideHome(t *testing.T) {
	for _, homeRel := range []string{"../../etc", "../..", "..", "../../u2/.agents", "/etc/passwd", ""} {
		tg := CodexTarget("/u/.melvin/config", "/u")
		tg.Items = append(tg.Items, Item{HomeRel: homeRel, RepoRel: "shared_config/x", LegacyRepoRel: "", Kind: KindFile})
		require.ErrorIs(t, tg.Validate(), ErrInvalidTarget, homeRel)
	}
	for _, repoRel := range []string{"../outside", "/abs"} {
		tg := CodexTarget("/u/.melvin/config", "/u")
		tg.Items = append(tg.Items, Item{HomeRel: "x", RepoRel: repoRel, LegacyRepoRel: "", Kind: KindFile})
		require.ErrorIs(t, tg.Validate(), ErrInvalidTarget, repoRel)
	}

	tg, home := newCodexFixture(t)
	tg.Items = append(tg.Items, Item{HomeRel: "../../escape", RepoRel: "shared_config/.codex/AGENTS.md", LegacyRepoRel: "", Kind: KindFile})
	var out bytes.Buffer
	_, err := Sync(context.Background(), tg, Options{
		Out:      &out,
		Prompter: prompttest.NewFakePrompter(),
		NewGit:   nil,
		Reporter: dryrun.NewNullReporter(),
		Mode:     ModeCopy,
		DryRun:   false,
	})
	require.ErrorIs(t, err, ErrInvalidTarget)
	_, err = os.Lstat(home)
	assert.True(t, os.IsNotExist(err), "a refused target creates nothing")
}

// TestCodexFirstSync_ExistingAgentsMdPrompts covers a first sync onto a
// home that already holds a different ~/.codex/AGENTS.md. With no base
// it is an add-add conflict, so the prompter is asked, and skip leaves
// the file as it was and holds last-sync-commit back.
func TestCodexFirstSync_ExistingAgentsMdPrompts(t *testing.T) {
	tg, home := newCodexFixture(t)
	local := filepath.Join(home, ".codex", "AGENTS.md")
	writeProtected(t, local, "my own agents\n")

	summary, out := runSync(t, tg, ModeCopy, "skip")

	assert.True(t, summary.HadSkips)
	assert.Contains(t, out, "Conflict in AGENTS.md (add-add-diff) -> skip (override)\n")
	assertUntouched(t, local, "my own agents\n")
	_, err := os.Stat(state.PathsFor(tg).LastSyncFile)
	assert.True(t, os.IsNotExist(err), "a skipped first sync records no last-sync-commit")
	rules, err := os.ReadFile(filepath.Join(home, ".codex", "rules", "melvin.rules"))
	require.NoError(t, err, "a file with no local copy is still installed")
	assert.Equal(t, "prefix_rule()\n", string(rules))
}

// TestCodexFirstSync_KeepsForeignSkills checks that the linked
// ~/.agents/skills dir replaces only the entries the repo owns by name.
// The mlflow skill the user installed stays, and fix-pr becomes a link
// into the repo.
func TestCodexFirstSync_KeepsForeignSkills(t *testing.T) {
	tg, home := newCodexFixture(t)
	skills := filepath.Join(home, ".agents", "skills")
	mlflow := filepath.Join(skills, "mlflow-onboarding", "SKILL.md")
	writeProtected(t, mlflow, "mlflow\n")
	writeFiles(t, skills, map[string]string{"fix-pr/SKILL.md": "an old local copy\n"})

	summary, out := runSync(t, tg, ModeCopy, "")

	assert.False(t, summary.HadSkips)
	assertUntouched(t, mlflow, "mlflow\n")
	link, err := os.Readlink(filepath.Join(skills, "fix-pr"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(tg.ConfigDir, "shared_config", ".agents", "skills", "fix-pr"), link)
	assert.Contains(t, out, "Linked "+filepath.Join(skills, "fix-pr")+" -> "+link+"\n")
	_, err = os.Lstat(filepath.Join(home, ".codex", "skills"))
	assert.True(t, os.IsNotExist(err), "skills go to ~/.agents, not ~/.codex")
}

// TestCodexSync_LeavesAuthJSONAlone runs a full Codex sync in both
// modes over a home holding ~/.codex/auth.json and the user's own
// rules file. Neither changes bytes or mtime, and no backup appears.
func TestCodexSync_LeavesAuthJSONAlone(t *testing.T) {
	for _, mode := range []Mode{ModeCopy, ModeSymlink} {
		tg, home := newCodexFixture(t)
		auth := filepath.Join(home, ".codex", "auth.json")
		writeProtected(t, auth, `{"token":"not-a-real-token"}`)
		rules := filepath.Join(home, ".codex", "rules", "default.rules")
		writeProtected(t, rules, "prefix_rule(approved)\n")
		writeFiles(t, home, map[string]string{".codex/AGENTS.md": "local\n"})

		runSync(t, tg, mode, "take-remote")

		assertUntouched(t, auth, `{"token":"not-a-real-token"}`)
		assertUntouched(t, rules, "prefix_rule(approved)\n")
	}
}

// newClaudeFixture builds a config repo that holds the same content in
// the legacy layout (shared_config/.claude) and the new one
// (shared_config/claude_new plus shared_config/.agents/skills), in two
// commits. sha1 is the base a prior sync would have recorded.
func newClaudeFixture(t *testing.T) (config, home, sha1 string) {
	t.Helper()
	tmp := t.TempDir()
	config = filepath.Join(tmp, "config")
	home = filepath.Join(tmp, "home")
	writeLayouts := func(files map[string]string, gone ...string) {
		for rel, content := range files {
			writeFiles(t, config, map[string]string{
				"shared_config/.claude/" + rel: content,
				newLayoutPath(rel):             content,
			})
		}
		for _, rel := range gone {
			require.NoError(t, os.Remove(filepath.Join(config, "shared_config", ".claude", filepath.FromSlash(rel))))
			require.NoError(t, os.Remove(filepath.Join(config, filepath.FromSlash(newLayoutPath(rel)))))
		}
	}
	writeFiles(t, config, map[string]string{".githooks/pre-commit": "#!/bin/sh\nexit 0\n"})
	writeLayouts(claudeBase())
	commitAll(t, config)
	sha1 = headSHA(t, config)
	writeLayouts(map[string]string{
		"settings.json":        `{"model":"opus","permissions":{"allow":["Bash(a)","Bash(c)"]}}` + "\n",
		"CLAUDE.md":            "remote claude\n",
		"skills/beta/SKILL.md": "beta\n",
		"agents/reviewer.md":   "remote reviewer\n",
		"agents/new.md":        "new agent\n",
	}, "agents/retired.md")
	commitAll(t, config)
	return config, home, sha1
}

// claudeBase is the content of the fixture's first commit, under each
// layout's item roots.
func claudeBase() map[string]string {
	return map[string]string{
		"settings.json":         `{"model":"opus","permissions":{"allow":["Bash(a)"]}}` + "\n",
		"CLAUDE.md":             "base claude\n",
		"AGENTS.md":             "base agents\n",
		"skills/alpha/SKILL.md": "alpha\n",
		"workflows/w1.js":       "w1\n",
		"agents/reviewer.md":    "base reviewer\n",
		"agents/retired.md":     "retired\n",
		"commands/c1.md":        "c1\n",
	}
}

// newLayoutPath maps a legacy item-relative path to the new layout.
func newLayoutPath(rel string) string {
	if strings.HasPrefix(rel, "skills/") {
		return "shared_config/.agents/" + rel
	}
	return "shared_config/claude_new/" + rel
}

// headSHA returns the fixture repo's HEAD.
func headSHA(t *testing.T, dir string) string {
	t.Helper()
	p := state.PathsFor(ClaudeLegacyTarget(dir, dir))
	sha, err := state.NewGit(p, dir).HeadSHA(context.Background())
	require.NoError(t, err)
	return sha
}

// seedHome makes home/.claude look like a legacy sync ran at sha1: the
// legacy state records sha1 and the home holds the base content, with
// a local edit to AGENTS.md.
func seedHome(t *testing.T, config, home, sha1 string) {
	t.Helper()
	legacy := state.PathsFor(ClaudeLegacyTarget(config, home))
	require.NoError(t, state.EnsureStateDir(legacy))
	require.NoError(t, state.WriteLastSyncSHA(legacy, sha1))
	base := claudeBase()
	delete(base, "skills/alpha/SKILL.md")
	delete(base, "workflows/w1.js")
	base["AGENTS.md"] = "local agents\n"
	writeFiles(t, filepath.Join(home, ".claude"), base)
}

// TestClaudeTarget_LegacyBaseUsed covers the new target's first sync on
// a machine the legacy target already synced. Its own state is empty,
// so the legacy SHA is the base at the legacy paths. Every remote
// change is then a clean take-remote with no prompt, and the local
// AGENTS.md edit is kept.
func TestClaudeTarget_LegacyBaseUsed(t *testing.T) {
	config, home, sha1 := newClaudeFixture(t)
	seedHome(t, config, home, sha1)
	tg := ClaudeTarget(config, home)

	var out bytes.Buffer
	summary, err := Sync(context.Background(), tg, Options{
		Out:      &out,
		Prompter: prompttest.NewFakePrompter(), // no expectations, so any prompt fails the test
		NewGit:   nil,
		Reporter: dryrun.NewNullReporter(),
		Mode:     ModeCopy,
		DryRun:   false,
	})
	require.NoError(t, err)
	assert.False(t, summary.HadSkips)

	claude := filepath.Join(home, ".claude")
	assertFile(t, filepath.Join(claude, "CLAUDE.md"), "remote claude\n")
	assertFile(t, filepath.Join(claude, "AGENTS.md"), "local agents\n")
	assertFile(t, filepath.Join(claude, "agents", "reviewer.md"), "remote reviewer\n")
	assertFile(t, filepath.Join(claude, "agents", "new.md"), "new agent\n")
	_, err = os.Stat(filepath.Join(claude, "agents", "retired.md"))
	assert.True(t, os.IsNotExist(err), "a file deleted upstream since the legacy base is removed")
	settingsBytes, err := os.ReadFile(filepath.Join(claude, "settings.json"))
	require.NoError(t, err)
	assert.Contains(t, string(settingsBytes), `"Bash(c)"`)
	assert.Contains(t, out.String(), "settings.json: .permissions.allow merged: +1 -0 (now 2 items)\n")

	p := state.PathsFor(tg)
	own, err := state.ReadLastSyncSHA(p)
	require.NoError(t, err)
	assert.Equal(t, headSHA(t, config), own)
	legacy, err := state.ReadLegacySHA(p)
	require.NoError(t, err)
	assert.Equal(t, sha1, legacy, "the legacy state is read, never written")
}

// TestClaudeTarget_NoLegacyStatePrompts is the other first-sync rule.
// With no state for either target there is no base, so a home file
// that differs from the repo goes to the prompter.
func TestClaudeTarget_NoLegacyStatePrompts(t *testing.T) {
	config, home, _ := newClaudeFixture(t)
	writeFiles(t, filepath.Join(home, ".claude"), map[string]string{"CLAUDE.md": "mine\n"})

	summary, out := runSync(t, ClaudeTarget(config, home), ModeCopy, "keep-local")

	assert.False(t, summary.HadSkips)
	assert.Contains(t, out, "Conflict in CLAUDE.md (add-add-diff) -> keep-local (override)\n")
	assertFile(t, filepath.Join(home, ".claude", "CLAUDE.md"), "mine\n")
}

// assertFile checks path holds body.
func assertFile(t *testing.T, path, body string) {
	t.Helper()
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, body, string(got))
}

// TestClaudeTarget_ParityOnFixtureHome syncs two identical fixture
// homes, one with the legacy target and one with the new target, from
// repos that carry the same content in both layouts. Both runs must
// leave the same home tree, link targets aside. The cases are a first
// sync and a home the legacy target synced at sha1, in both modes.
func TestClaudeTarget_ParityOnFixtureHome(t *testing.T) {
	cases := []struct {
		name   string
		mode   Mode
		seeded bool
	}{
		{"copy_first_sync", ModeCopy, false},
		{"copy_after_legacy_sync", ModeCopy, true},
		{"symlink_first_sync", ModeSymlink, false},
		{"symlink_after_legacy_sync", ModeSymlink, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			trees := make([]string, 0, 2)
			skips := make([]bool, 0, 2)
			for _, build := range []func(config, home string) Target{ClaudeLegacyTarget, ClaudeTarget} {
				config, home, sha1 := newClaudeFixture(t)
				if tc.seeded {
					seedHome(t, config, home, sha1)
				}
				summary, _ := runSync(t, build(config, home), tc.mode, "keep-local")
				trees = append(trees, dumpHome(t, home))
				skips = append(skips, summary.HadSkips)
			}
			assert.Equal(t, trees[0], trees[1])
			assert.Equal(t, skips[0], skips[1])
		})
	}
}

// backupStampRE matches the timestamp in a "<name>.<stamp>.bkp" backup.
var backupStampRE = regexp.MustCompile(`\.\d{14}\.bkp`)

// dumpHome renders every entry under home/.claude, one line each: a
// dir, a file with its quoted bytes, or a link without its target.
// Backup timestamps are normalized.
func dumpHome(t *testing.T, home string) string {
	t.Helper()
	var b strings.Builder
	root := filepath.Join(home, ".claude")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			b.WriteString("l " + rel + "\n")
		case d.IsDir():
			b.WriteString("d " + rel + "\n")
		default:
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			b.WriteString("f " + rel + " " + strconv.Quote(string(body)) + "\n")
		}
		return nil
	})
	require.NoError(t, err)
	return backupStampRE.ReplaceAllString(b.String(), ".<STAMP>.bkp")
}
