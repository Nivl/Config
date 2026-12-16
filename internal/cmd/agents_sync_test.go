package cmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentsync "github.com/Nivl/config/internal/agents/sync"
	"github.com/Nivl/config/internal/brew"
	"github.com/Nivl/config/internal/dryrun"
	"github.com/Nivl/config/internal/iox"
	"github.com/Nivl/config/internal/packages"
)

// todaySections is the setup phase list with only the Claude sync.
var todaySections = []string{"claude sync", "packages", "dotfiles", "configgen", "appsetup"}

// syncRecorder records the targets the sync factory was asked to run.
type syncRecorder struct {
	targets []agentsync.Target
}

// install points cfg's sync factory at r.
func (r *syncRecorder) install(cfg *appConfig) {
	cfg.newAgentSync = func(_ context.Context, t agentsync.Target, _ agentsync.Options) (agentsync.Summary, error) {
		r.targets = append(r.targets, t)
		return agentsync.Summary{}, nil
	}
}

// names returns the name of each target the engine was given.
func (r *syncRecorder) names() []string {
	out := make([]string, 0, len(r.targets))
	for i := range r.targets {
		out = append(out, r.targets[i].Name)
	}
	return out
}

// clearSetupEnv blanks every env var setup and `agents sync` read, so
// the machine running the tests cannot steer them.
func clearSetupEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"MELVIN_AGENTS", "MELVIN_DRY_RUN", "CLAUDE_MERGE_RESOLUTION",
		"INSTALL_FAILURE_RESOLUTION", "PERSONAL_COMPUTER", "HOMEBREW_PREFIX",
		"DEV_ROOT", "GIT_CLONE_USER_NAME", "GIT_HOST",
	} {
		t.Setenv(name, "")
	}
}

// runSetupRunE runs the real `setup` command, flag resolution
// included, over the orchestration fixture. Every prompt is answered
// by a flag.
func runSetupRunE(t *testing.T, f *orchestrationFixture, args ...string) error {
	t.Helper()
	cmd := newSetupCmd(f.cfg)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(append([]string{
		"--personal=false", "--dev-root", "/x", "--git-org", "Acme",
		"--git-host", "git@github.com", "--homebrew-prefix", "/opt/homebrew",
	}, args...))
	return cmd.ExecuteContext(context.Background())
}

// copyRepoFiles copies each repo-relative file from this checkout into
// configDir.
func copyRepoFiles(t *testing.T, configDir string, rels ...string) {
	t.Helper()
	repo, err := filepath.Abs("../..")
	require.NoError(t, err)
	for _, rel := range rels {
		data, err := os.ReadFile(filepath.Join(repo, rel))
		require.NoError(t, err, rel)
		dst := filepath.Join(configDir, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(dst), 0o755))
		require.NoError(t, os.WriteFile(dst, data, 0o644))
	}
}

// codexManagedFiles are the generated Codex files the sync writes into
// ~/.codex outside the engine.
var codexManagedFiles = []string{"shared_config/.codex/config.managed.toml", "shared_config/.codex/hooks.managed.json"}

// mkdirs creates each dir under root.
func mkdirs(t *testing.T, root string, rels ...string) {
	t.Helper()
	for _, rel := range rels {
		require.NoError(t, os.MkdirAll(filepath.Join(root, rel), 0o755))
	}
}

// TestSetup_DefaultAgentsRunsClaudeGeminiCodex pins the default list,
// claude, gemini, then codex. With MELVIN_AGENTS unset and no --agents,
// setup runs the Claude target, then the Gemini target, then the
// Codex target, in that order.
func TestSetup_DefaultAgentsRunsClaudeGeminiCodex(t *testing.T) {
	clearSetupEnv(t)
	f := makeOrchestrationFixture(t)
	var rec syncRecorder
	rec.install(f.cfg)
	var modes []agentsync.Mode
	targetSync := f.cfg.newAgentSync
	f.cfg.newAgentSync = func(ctx context.Context, tgt agentsync.Target, opts agentsync.Options) (agentsync.Summary, error) {
		modes = append(modes, opts.Mode)
		return targetSync(ctx, tgt, opts)
	}
	mkdirs(t, f.home, ".codex", ".gemini")
	copyRepoFiles(t, f.configDir, "shared_config/.gemini/settings.managed.json")
	copyRepoFiles(t, f.configDir, codexManagedFiles...)

	require.NoError(t, runSetupRunE(t, f))

	assert.Equal(t, []string{"claude", "gemini", "codex"}, rec.names())
	assert.Equal(t, agentsync.ClaudeTarget(f.configDir, f.home), rec.targets[0])
	assert.Equal(t, []agentsync.Mode{agentsync.ModeCopy, agentsync.ModeCopy, agentsync.ModeCopy}, modes)
	assert.Equal(t, []string{"claude sync", "packages", "agents sync", "dotfiles", "configgen", "appsetup"}, f.reporter.sections)
}

// eventBrewRunner is a noopBrewRunner that appends "brew upgrade" to a
// shared event log, so a test can place the package install among the
// agent syncs.
type eventBrewRunner struct {
	noopBrewRunner

	events *[]string
}

// Upgrade implements brew.Runner and records the call.
func (r eventBrewRunner) Upgrade(context.Context, ...string) error {
	*r.events = append(*r.events, "brew upgrade")
	return nil
}

// TestSetup_ClaudeSyncsBeforePackagesOthersAfter pins where the package
// install sits among the agent syncs. The Claude sync runs before it,
// so a pull that removed the files the home Claude config named is
// repaired before the brew step. Gemini and Codex keep their place
// after it.
func TestSetup_ClaudeSyncsBeforePackagesOthersAfter(t *testing.T) {
	clearSetupEnv(t)
	f := makeOrchestrationFixture(t)
	var events []string
	f.cfg.newBrewRunner = func(iox.Streams) brew.Runner {
		return eventBrewRunner{noopBrewRunner: noopBrewRunner{}, events: &events}
	}
	f.cfg.newAgentSync = func(_ context.Context, tgt agentsync.Target, _ agentsync.Options) (agentsync.Summary, error) {
		events = append(events, "sync "+tgt.Name)
		return agentsync.Summary{}, nil
	}
	mkdirs(t, f.home, ".codex", ".gemini")
	copyRepoFiles(t, f.configDir, "shared_config/.gemini/settings.managed.json")
	copyRepoFiles(t, f.configDir, codexManagedFiles...)

	require.NoError(t, runSetupRunE(t, f))

	assert.Equal(t, []string{"sync claude", "brew upgrade", "sync gemini", "sync codex"}, events)
}

// TestSetup_PackagesAbortKeepsClaudeSync checks that an abort at the
// failed-packages prompt comes after the Claude sync has run, and
// before any other agent syncs.
func TestSetup_PackagesAbortKeepsClaudeSync(t *testing.T) {
	clearSetupEnv(t)
	f := makeOrchestrationFixture(t)
	var rec syncRecorder
	rec.install(f.cfg)
	f.cfg.newBrewRunner = func(iox.Streams) brew.Runner {
		return failingCaskBrewRunner{noopBrewRunner: noopBrewRunner{}}
	}
	f.cfg.streams.In = strings.NewReader("1\n")
	mkdirs(t, f.home, ".codex", ".gemini")

	err := runSetupRunE(t, f)
	require.ErrorIs(t, err, packages.ErrAborted)
	assert.Equal(t, []string{"claude"}, rec.names())
}

// TestSetup_DefaultAgentsMissingGeminiSkips runs the default list on a
// home with ~/.codex but no ~/.gemini. Gemini is skipped with its note
// and Codex still runs.
func TestSetup_DefaultAgentsMissingGeminiSkips(t *testing.T) {
	clearSetupEnv(t)
	f := makeOrchestrationFixture(t)
	var rec syncRecorder
	rec.install(f.cfg)
	var stderr bytes.Buffer
	f.cfg.streams.Err = &stderr
	mkdirs(t, f.home, ".codex")
	copyRepoFiles(t, f.configDir, codexManagedFiles...)

	require.NoError(t, runSetupRunE(t, f))

	assert.Equal(t, []string{"claude", "codex"}, rec.names())
	assert.Contains(t, stderr.String(), "gemini: "+filepath.Join(f.home, ".gemini")+" does not exist, skipping\n")
}

// TestSetup_DefaultAgentsMissingCodexSkips runs the default list on a
// home with ~/.gemini but no ~/.codex. Codex is skipped with its note
// and Gemini still runs.
func TestSetup_DefaultAgentsMissingCodexSkips(t *testing.T) {
	clearSetupEnv(t)
	f := makeOrchestrationFixture(t)
	var rec syncRecorder
	rec.install(f.cfg)
	var stderr bytes.Buffer
	f.cfg.streams.Err = &stderr
	mkdirs(t, f.home, ".gemini")
	copyRepoFiles(t, f.configDir, "shared_config/.gemini/settings.managed.json")

	require.NoError(t, runSetupRunE(t, f))

	assert.Equal(t, []string{"claude", "gemini"}, rec.names())
	assert.Contains(t, stderr.String(), "codex: "+filepath.Join(f.home, ".codex")+" does not exist, skipping\n")
	_, err := os.Stat(filepath.Join(f.home, ".codex"))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

// TestSetup_LayoutFlagsRemoved checks that --new-layout and
// --legacy-layout are not flags of setup, and that setup then runs no
// phase.
func TestSetup_LayoutFlagsRemoved(t *testing.T) {
	for _, flag := range []string{"--new-layout", "--legacy-layout"} {
		t.Run(flag, func(t *testing.T) {
			clearSetupEnv(t)
			f := makeOrchestrationFixture(t)
			var rec syncRecorder
			rec.install(f.cfg)
			err := runSetupRunE(t, f, flag)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "unknown flag")
			assert.Empty(t, rec.targets)
			assert.Empty(t, f.reporter.sections)
		})
	}
}

// TestSetup_AgentsEnvClaudeOnly sets MELVIN_AGENTS=claude. Setup runs
// only the Claude target and prints no note about another agent.
func TestSetup_AgentsEnvClaudeOnly(t *testing.T) {
	clearSetupEnv(t)
	t.Setenv("MELVIN_AGENTS", "claude")
	f := makeOrchestrationFixture(t)
	var rec syncRecorder
	rec.install(f.cfg)
	var stderr bytes.Buffer
	f.cfg.streams.Err = &stderr
	mkdirs(t, f.home, ".codex", ".gemini")

	require.NoError(t, runSetupRunE(t, f))

	assert.Equal(t, []string{"claude"}, rec.names())
	assert.Equal(t, todaySections, f.reporter.sections)
	for _, word := range []string{"codex", "gemini", "warning"} {
		assert.NotContains(t, stderr.String(), word)
	}
}

// TestSetup_AgentsEnvAddsCodex sets MELVIN_AGENTS=claude,codex. Setup
// runs the Claude target, then the Codex target, then writes
// ~/.codex/config.toml and ~/.codex/hooks.json from the generated
// files, with $HOME expanded and the re-trust line printed once.
func TestSetup_AgentsEnvAddsCodex(t *testing.T) {
	clearSetupEnv(t)
	t.Setenv("MELVIN_AGENTS", "claude,codex")
	f := makeOrchestrationFixture(t)
	var rec syncRecorder
	rec.install(f.cfg)
	var stderr bytes.Buffer
	f.cfg.streams.Err = &stderr
	mkdirs(t, f.home, ".codex")
	copyRepoFiles(t, f.configDir, codexManagedFiles...)

	require.NoError(t, runSetupRunE(t, f))

	assert.Equal(t, []string{"claude", "codex"}, rec.names())
	assert.Equal(t, filepath.Join(f.home, ".codex"), rec.targets[1].HomeDir)
	assert.Equal(t, []string{"claude sync", "packages", "agents sync", "dotfiles", "configgen", "appsetup"}, f.reporter.sections)

	config, err := os.ReadFile(filepath.Join(f.home, ".codex", "config.toml"))
	require.NoError(t, err)
	managed, err := os.ReadFile(filepath.Join(f.configDir, "shared_config", ".codex", "config.managed.toml"))
	require.NoError(t, err)
	assert.Contains(t, string(config), strings.TrimRight(string(managed), "\n"))
	hooks, err := os.ReadFile(filepath.Join(f.home, ".codex", "hooks.json"))
	require.NoError(t, err)
	assert.NotContains(t, string(hooks), "$HOME")
	assert.Contains(t, string(hooks), f.home+"/.melvin/config/shared_config/")
	assert.Equal(t, 1, strings.Count(stderr.String(), agentsync.CodexHooksRetrust))
}

// TestSetup_FlagWinsOverEnv sets MELVIN_AGENTS=claude,gemini and
// passes --agents codex. Only codex runs: no Claude sync, no
// Gemini, and a note says Claude was skipped.
func TestSetup_FlagWinsOverEnv(t *testing.T) {
	clearSetupEnv(t)
	t.Setenv("MELVIN_AGENTS", "claude,gemini")
	f := makeOrchestrationFixture(t)
	var rec syncRecorder
	rec.install(f.cfg)
	var stderr bytes.Buffer
	f.cfg.streams.Err = &stderr
	mkdirs(t, f.home, ".codex", ".gemini")
	copyRepoFiles(t, f.configDir, codexManagedFiles...)

	require.NoError(t, runSetupRunE(t, f, "--agents", "codex"))

	assert.Equal(t, []string{"codex"}, rec.names())
	assert.Contains(t, stderr.String(), "claude: not in --agents (codex), skipping the Claude sync. Add claude to --agents to run it.\n")
}

// TestSetup_MissingHomeSkipped lists every agent on a home with no
// ~/.codex and no ~/.gemini. Each is skipped with one line, the
// engine never runs for them, and setup finishes.
func TestSetup_MissingHomeSkipped(t *testing.T) {
	f := makeOrchestrationFixture(t)
	var rec syncRecorder
	rec.install(f.cfg)
	var stderr bytes.Buffer
	f.cfg.streams.Err = &stderr
	p := orchestrationParams()
	p.agents = []string{"claude", "codex", "gemini"}

	require.NoError(t, setupCmd(context.Background(), f.cfg, p))

	assert.Equal(t, []string{"claude"}, rec.names())
	assert.Contains(t, stderr.String(), "codex: "+filepath.Join(f.home, ".codex")+" does not exist, skipping\n")
	assert.Contains(t, stderr.String(), "gemini: "+filepath.Join(f.home, ".gemini")+" does not exist, skipping\n")
	assert.Equal(t, []string{"claude sync", "packages", "agents sync", "dotfiles", "configgen", "appsetup"}, f.reporter.sections)
}

// TestSetup_StaleGeneratedWarnsAndContinues checks that a stale
// generated file, or a check that cannot run, prints one warning with
// a pointer to the fix and lets setup finish every phase.
func TestSetup_StaleGeneratedWarnsAndContinues(t *testing.T) {
	cases := map[string]struct {
		check func(string) ([]staleFile, error)
		want  string
	}{
		"stale": {
			check: func(string) ([]staleFile, error) { return make([]staleFile, 2), nil },
			want:  "warning: 2 generated agent files are stale. Run `melvin-config agents generate` to rebuild them.\n",
		},
		"check fails": {
			check: func(string) ([]staleFile, error) { return nil, errors.New("read x: boom") },
			want:  "warning: could not check the generated agent files (read x: boom). Run `melvin-config agents generate --check` for details.\n",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := makeOrchestrationFixture(t)
			var stderr bytes.Buffer
			f.cfg.streams.Err = &stderr
			var gotDir string
			f.cfg.checkGenerated = func(dir string) ([]staleFile, error) {
				gotDir = dir
				return c.check(dir)
			}

			require.NoError(t, setupCmd(context.Background(), f.cfg, orchestrationParams()))

			assert.Equal(t, f.configDir, gotDir)
			assert.Equal(t, 1, strings.Count(stderr.String(), c.want))
			assert.Equal(t, todaySections, f.reporter.sections)
		})
	}
}

// newAgentsSyncFixture returns a cfg for `agents sync` over a temp
// home and config dir, with recording sync factories.
func newAgentsSyncFixture(t *testing.T) (cfg *appConfig, rec *syncRecorder, stderr *bytes.Buffer, home string) {
	t.Helper()
	clearSetupEnv(t)
	home = t.TempDir()
	t.Setenv("HOME", home)
	stderr = &bytes.Buffer{}
	cfg = &appConfig{
		streams:        iox.Streams{In: strings.NewReader(""), Out: io.Discard, Err: stderr},
		reporter:       dryrun.NewNullReporter(),
		configDir:      t.TempDir(),
		checkGenerated: func(string) ([]staleFile, error) { return nil, nil },
	}
	rec = &syncRecorder{targets: nil}
	rec.install(cfg)
	return cfg, rec, stderr, home
}

// runAgentsSync runs `agents sync` with args.
func runAgentsSync(cfg *appConfig, args ...string) error {
	cmd := newAgentsCmd(cfg)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(append([]string{"sync"}, args...))
	return cmd.ExecuteContext(context.Background())
}

// TestAgentsSync_ClaudeRunsClaudeTarget checks that claude means the
// Claude target however the list names it, and that --new-layout and
// --legacy-layout are not flags.
func TestAgentsSync_ClaudeRunsClaudeTarget(t *testing.T) {
	for name, setup := range map[string]struct {
		env  string
		args []string
	}{
		"--agent claude": {env: "", args: []string{"--agent", "claude"}},
		"default list":   {env: "", args: nil},
		"from env":       {env: "claude", args: nil},
		"from --agents":  {env: "", args: []string{"--agents", "claude"}},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, rec, _, home := newAgentsSyncFixture(t)
			t.Setenv("MELVIN_AGENTS", setup.env)
			require.NoError(t, runAgentsSync(cfg, setup.args...))
			require.NotEmpty(t, rec.targets)
			assert.Equal(t, agentsync.ClaudeTarget(cfg.configDir, home), rec.targets[0])
		})
	}
	for _, flag := range []string{"--new-layout", "--legacy-layout"} {
		t.Run(flag+" is not a flag", func(t *testing.T) {
			cfg, rec, _, _ := newAgentsSyncFixture(t)
			err := runAgentsSync(cfg, "--agent", "claude", flag)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "unknown flag")
			assert.Empty(t, rec.targets)
		})
	}
}

// TestAgentsSync_RepeatedAgentFlag syncs codex and gemini from two
// --agent flags, in order. A second run changes nothing in hooks.json,
// so it does not ask for a re-trust again.
func TestAgentsSync_RepeatedAgentFlag(t *testing.T) {
	cfg, rec, stderr, home := newAgentsSyncFixture(t)
	t.Setenv("MELVIN_AGENTS", "claude")
	mkdirs(t, home, ".codex", ".gemini")
	copyRepoFiles(t, cfg.configDir, append(codexManagedFiles, "shared_config/.gemini/settings.managed.json")...)

	require.NoError(t, runAgentsSync(cfg, "--agent", "codex", "--agent", "gemini"))
	assert.Equal(t, []string{"codex", "gemini"}, rec.names())
	assert.Equal(t, 1, strings.Count(stderr.String(), agentsync.CodexHooksRetrust))

	stderr.Reset()
	require.NoError(t, runAgentsSync(cfg, "--agent", "codex"))
	assert.NotContains(t, stderr.String(), agentsync.CodexHooksRetrust)
}

// TestAgentsSync_DryRunWritesNothingAndMasks runs codex and gemini in
// dry-run over existing config files. Neither file changes, no
// backup appears, and the trustedWorkspaces and gcp values never reach
// the diff.
func TestAgentsSync_DryRunWritesNothingAndMasks(t *testing.T) {
	cfg, rec, stderr, home := newAgentsSyncFixture(t)
	mkdirs(t, home, ".codex", ".gemini/antigravity-cli")
	copyRepoFiles(t, cfg.configDir, codexManagedFiles...)
	geminiManaged := filepath.Join(cfg.configDir, "shared_config", ".gemini", "settings.managed.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(geminiManaged), 0o755))
	require.NoError(t, os.WriteFile(geminiManaged, []byte(`{"permissions":{"allow":["command(git status)"]}}`+"\n"), 0o644))
	codexConfig := filepath.Join(home, ".codex", "config.toml")
	require.NoError(t, os.WriteFile(codexConfig, []byte("model = \"example\"\n"), 0o600))
	geminiSettings := agentsync.GeminiSettingsPath(home)
	settingsBody := `{"gcp":{"project":"SENTINEL-GCP"},"permissions":{"allow":[]},"trustedWorkspaces":["/Users/SENTINEL-TW"]}` + "\n"
	require.NoError(t, os.WriteFile(geminiSettings, []byte(settingsBody), 0o600))

	require.NoError(t, runAgentsSync(cfg, "--agent", "codex", "--agent", "gemini", "--dry-run"))

	assert.Equal(t, []string{"codex", "gemini"}, rec.names())
	for _, tg := range rec.targets {
		assert.Equal(t, filepath.Join(cfg.configDir, "shared_config", ".sync-state", tg.Name), tg.StateDir)
	}
	got, err := os.ReadFile(codexConfig)
	require.NoError(t, err)
	assert.Equal(t, "model = \"example\"\n", string(got))
	got, err = os.ReadFile(geminiSettings)
	require.NoError(t, err)
	assert.Equal(t, settingsBody, string(got))
	_, err = os.Stat(filepath.Join(home, ".codex", "hooks.json"))
	require.ErrorIs(t, err, os.ErrNotExist)
	backups, err := filepath.Glob(codexConfig + ".*.bkp")
	require.NoError(t, err)
	assert.Empty(t, backups)
	_, err = os.Stat(filepath.Join(cfg.configDir, "shared_config", ".sync-state"))
	require.ErrorIs(t, err, os.ErrNotExist, "dry-run writes no state")

	out := stderr.String()
	assert.Contains(t, out, `"gcp":"***"`)
	assert.Contains(t, out, `"trustedWorkspaces":"***"`)
	assert.NotContains(t, out, "SENTINEL")
	assert.NotContains(t, out, agentsync.CodexHooksRetrust)
}

// TestParseAgents covers the list parser: spaces, repeats and empty
// entries are dropped, and an unknown name or an empty list is refused.
func TestParseAgents(t *testing.T) {
	got, err := parseAgents([]string{" codex, claude,,codex ", "gemini"})
	require.NoError(t, err)
	assert.Equal(t, []string{"codex", "claude", "gemini"}, got)

	_, err = parseAgents([]string{"claude,cursor"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cursor")

	_, err = parseAgents([]string{" , "})
	require.Error(t, err)
}

// TestSetup_SkipNoteNamesEnv checks that the note for a list without
// claude names MELVIN_AGENTS when the list came from there.
func TestSetup_SkipNoteNamesEnv(t *testing.T) {
	clearSetupEnv(t)
	t.Setenv("MELVIN_AGENTS", "gemini")
	f := makeOrchestrationFixture(t)
	var rec syncRecorder
	rec.install(f.cfg)
	var stderr bytes.Buffer
	f.cfg.streams.Err = &stderr

	require.NoError(t, runSetupRunE(t, f))

	assert.Contains(t, stderr.String(), "claude: not in MELVIN_AGENTS (gemini), skipping the Claude sync. Add claude to MELVIN_AGENTS to run it.\n")
}

// repoSnapshot renders every entry under root with its mode, mtime,
// bytes or link target.
func repoSnapshot(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		line := rel + " " + info.Mode().String() + " " + info.ModTime().String()
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			line += " -> " + link
		case info.Mode().IsRegular():
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			line += " " + string(body)
		}
		b.WriteString(line + "\n")
		return nil
	})
	require.NoError(t, err)
	return b.String()
}

// TestAgentsSync_ExtraWritePathsLinkedIntoRepo links the parent of an
// extra write path into the config repo: ~/.gemini/antigravity-cli for
// Gemini's settings.json, and ~/.codex for Codex's config.toml and
// hooks.json. The sync errors before the engine runs and before any
// write, and the repo tree is unchanged.
func TestAgentsSync_ExtraWritePathsLinkedIntoRepo(t *testing.T) {
	cases := map[string]struct {
		agent, linkRel, toRel string
	}{
		"gemini settings dir": {agent: "gemini", linkRel: ".gemini/antigravity-cli", toRel: "shared_config/.gemini"},
		"codex home":          {agent: "codex", linkRel: ".codex", toRel: "shared_config/.codex"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cfg, rec, _, home := newAgentsSyncFixture(t)
			mkdirs(t, home, ".gemini")
			copyRepoFiles(t, cfg.configDir, append(codexManagedFiles, "shared_config/.gemini/settings.managed.json")...)
			link := filepath.Join(home, filepath.FromSlash(c.linkRel))
			require.NoError(t, os.Symlink(filepath.Join(cfg.configDir, filepath.FromSlash(c.toRel)), link))
			before := repoSnapshot(t, cfg.configDir)

			err := runAgentsSync(cfg, "--agent", c.agent)

			require.ErrorIs(t, err, agentsync.ErrHomeLinksIntoRepo)
			assert.Contains(t, err.Error(), link)
			assert.Empty(t, rec.targets, "the engine must not run")
			assert.Equal(t, before, repoSnapshot(t, cfg.configDir))
		})
	}
}

// TestAgentsSync_GatedSkipsExtraWrites has the engine report that it
// stopped at an activation gate. Neither Codex file nor the Gemini
// settings are written, and one line per agent says so.
func TestAgentsSync_GatedSkipsExtraWrites(t *testing.T) {
	cfg, rec, stderr, home := newAgentsSyncFixture(t)
	cfg.newAgentSync = func(_ context.Context, tg agentsync.Target, _ agentsync.Options) (agentsync.Summary, error) {
		rec.targets = append(rec.targets, tg)
		return agentsync.Summary{HadSkips: false, Gated: true}, nil
	}
	mkdirs(t, home, ".codex", ".gemini")
	geminiManaged := filepath.Join(cfg.configDir, "shared_config", ".gemini", "settings.managed.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(geminiManaged), 0o755))
	require.NoError(t, os.WriteFile(geminiManaged, []byte(`{"permissions":{"allow":["command(git status)"]}}`+"\n"), 0o644))
	copyRepoFiles(t, cfg.configDir, codexManagedFiles...)

	require.NoError(t, runAgentsSync(cfg, "--agent", "codex", "--agent", "gemini"))

	assert.Equal(t, []string{"codex", "gemini"}, rec.names())
	for _, p := range []string{".codex/config.toml", ".codex/hooks.json", ".gemini/antigravity-cli/settings.json"} {
		_, err := os.Lstat(filepath.Join(home, filepath.FromSlash(p)))
		require.ErrorIs(t, err, os.ErrNotExist, p)
	}
	assert.Equal(t, 1, strings.Count(stderr.String(), "codex: sync stopped at a gate, skipping the writes to "))
	assert.Equal(t, 1, strings.Count(stderr.String(), "gemini: sync stopped at a gate, skipping the writes to "))
	assert.NotContains(t, stderr.String(), agentsync.CodexHooksRetrust)
}

// TestAgentsSync_ClaudeWithCommaAgentList checks that --agent
// claude,codex runs the new Claude target.
func TestAgentsSync_ClaudeWithCommaAgentList(t *testing.T) {
	cfg, rec, _, home := newAgentsSyncFixture(t)

	require.NoError(t, runAgentsSync(cfg, "--agent", "claude,codex"))

	require.Len(t, rec.targets, 1, "codex is skipped, its home dir is missing")
	assert.Equal(t, agentsync.ClaudeTarget(cfg.configDir, home), rec.targets[0])
}
