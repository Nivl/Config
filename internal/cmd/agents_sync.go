package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	agentsync "github.com/Nivl/config/internal/agents/sync"
	"github.com/Nivl/config/internal/claude/sync"
	"github.com/Nivl/config/internal/claude/sync/prompt"
	"github.com/Nivl/config/internal/claude/sync/state"
	"github.com/Nivl/config/internal/dryrun"
)

// Agent names accepted by MELVIN_AGENTS, --agents and --agent.
const (
	// agentClaude is Claude Code. Until the cutover it means the legacy
	// sync, unless --new-layout asks for the new target.
	agentClaude = "claude"
	// agentCodex is the Codex CLI.
	agentCodex = "codex"
	// agentGemini is Antigravity, through the melvin plugin.
	agentGemini = "gemini"
)

// knownAgents is the closed set of agent names, in sync order.
var knownAgents = []string{agentClaude, agentCodex, agentGemini}

// defaultAgents is the MELVIN_AGENTS fallback when neither the flag
// nor the env var is set.
var defaultAgents = []string{agentClaude, agentGemini, agentCodex}

// errNewLayoutNeedsClaude is returned when --new-layout is given
// without an explicit --agent claude.
var errNewLayoutNeedsClaude = errors.New("--new-layout needs --agent claude")

// parseAgents splits a comma list of agent names, trimming spaces and
// dropping empty and repeated names. An unknown name or an empty
// result is an error.
func parseAgents(list []string) ([]string, error) {
	var out []string
	for _, entry := range list {
		for name := range strings.SplitSeq(entry, ",") {
			name = strings.TrimSpace(name)
			if name == "" || slices.Contains(out, name) {
				continue
			}
			if !slices.Contains(knownAgents, name) {
				return nil, fmt.Errorf("agent %q is not one of %v", name, knownAgents)
			}
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no agent named, expected some of %v", knownAgents)
	}
	return out, nil
}

// agentsSyncParams carries the resolved flags of `agents sync`.
type agentsSyncParams struct {
	// mergeResolution pre-resolves copy-mode merge conflicts. "" means
	// prompt interactively.
	mergeResolution string
	// agents are the agents to sync, in order.
	agents []string
	// personal selects symlink mode.
	personal bool
	// newLayout syncs claude through the new target instead of the
	// legacy one.
	newLayout bool
}

// newAgentsSyncCmd builds `agents sync`.
func newAgentsSyncCmd(cfg *appConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Sync the per-agent config from the repo into each agent's home dir",
		Long: `Syncs each named agent's config from shared_config into its home dir:
claude into ~/.claude, codex into ~/.codex and ~/.agents/skills, gemini into
the melvin plugin link under ~/.gemini. The agents come from --agent, or
else --agents, or else MELVIN_AGENTS, or else "claude,gemini,codex". An agent other than
claude whose home dir is missing is skipped with a note.

claude means the legacy sync from shared_config/.claude. The new layout is
used only with --agent claude --new-layout.`,
		Args: cobra.NoArgs,
	}
	agentFlag := cmd.Flags().StringArray("agent", nil, "an agent to sync: claude|codex|gemini (repeatable, overrides --agents)")
	agentsFlag := cmd.Flags().String("agents", "", "comma list of agents to sync (overrides MELVIN_AGENTS env, default claude,gemini,codex)")
	newLayout := cmd.Flags().Bool("new-layout", false, "sync claude through the new layout (needs --agent claude)")
	personal := cmd.Flags().Bool("personal", false, "Force symlink mode (overrides PERSONAL_COMPUTER env)")
	mergeResolution := cmd.Flags().String("merge-resolution", "", "Pre-resolve merge conflicts: keep-local|take-remote|skip (overrides CLAUDE_MERGE_RESOLUTION env)")
	dryRun := cmd.Flags().Bool("dry-run", false, "preview changes without applying them (also MELVIN_DRY_RUN env)")

	cmd.RunE = func(cobraCmd *cobra.Command, _ []string) error {
		var p agentsSyncParams
		var err error
		if cobraCmd.Flag("agent").Changed {
			if p.agents, err = parseAgents(*agentFlag); err != nil {
				return fmt.Errorf("parse --agent: %w", err)
			}
		} else if p.agents, _, err = resolveAgents(cobraCmd, *agentsFlag); err != nil {
			return err
		}
		p.newLayout = *newLayout
		if p.newLayout && (!cobraCmd.Flag("agent").Changed || !slices.Contains(p.agents, agentClaude)) {
			return errNewLayoutNeedsClaude
		}
		if p.personal, err = resolveBool(cobraCmd, "personal", "PERSONAL_COMPUTER", *personal, nil); err != nil {
			return fmt.Errorf("resolve personal flag: %w", err)
		}
		if p.mergeResolution, err = resolveString(cobraCmd, "merge-resolution", "CLAUDE_MERGE_RESOLUTION", *mergeResolution, nil); err != nil {
			return fmt.Errorf("resolve merge-resolution flag: %w", err)
		}
		if err := validateMergeResolution(p.mergeResolution); err != nil {
			return fmt.Errorf("validate merge resolution: %w", err)
		}
		resolvedDryRun, err := resolveBool(cobraCmd, "dry-run", "MELVIN_DRY_RUN", *dryRun, nil)
		if err != nil {
			return fmt.Errorf("resolve dry-run flag: %w", err)
		}
		cfg.dryRun = resolvedDryRun
		if resolvedDryRun {
			cfg.reporter = dryrun.NewReporter(cfg.streams.Err)
		}
		return agentsSyncCmd(cobraCmd.Context(), cfg, p)
	}
	return cmd
}

// agentsSyncCmd syncs every agent in p.agents, in order, and stops at
// the first error.
func agentsSyncCmd(ctx context.Context, cfg *appConfig, p agentsSyncParams) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home: %w", err)
	}
	configDir, err := resolveConfigDir(cfg)
	if err != nil {
		return err
	}
	mode := sync.ModeCopy
	if p.personal {
		mode = sync.ModeSymlink
	}
	for _, name := range p.agents {
		run := agentRun{
			name:            name,
			home:            home,
			configDir:       configDir,
			mergeResolution: p.mergeResolution,
			mode:            mode,
			newLayout:       p.newLayout,
		}
		if err := syncAgent(ctx, cfg, run); err != nil {
			return err
		}
	}
	cfg.reporter.FinalSummary()
	return nil
}

// agentRun is one agent's sync, as setup and `agents sync` request it.
type agentRun struct {
	// name is one of knownAgents.
	name string
	// home is the user's home dir.
	home string
	// configDir is the config repo root.
	configDir string
	// mergeResolution pre-resolves copy-mode merge conflicts.
	mergeResolution string
	// mode is copy or symlink.
	mode sync.Mode
	// newLayout selects the new Claude target for name "claude".
	newLayout bool
}

// agentHomeDirs are the dirs whose presence says an agent is
// installed. An agent other than claude whose dir is missing is
// skipped.
var agentHomeDirs = map[string]string{
	agentCodex:  ".codex",
	agentGemini: ".gemini",
}

// dirExists reports whether path is a directory, following symlinks.
func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// syncAgent runs one agent's sync. claude without newLayout is the
// legacy sync through cfg.newClaudeSync. Every other run goes through
// cfg.newAgentSync, then writes the files that are not sync items:
// Codex's config.toml and hooks.json, and Antigravity's settings.json.
// Those paths are checked with agentsync.CheckRepoLinkedPaths before
// the engine runs, and skipped with a note when the engine stopped at
// an activation gate (Summary.Gated). Progress, prompts and notes go
// to stderr.
func syncAgent(ctx context.Context, cfg *appConfig, r agentRun) error {
	stderr := cfg.streams.Err
	if r.name == agentClaude && !r.newLayout {
		paths := state.NewPaths(r.configDir, r.home)
		_, err := cfg.newClaudeSync(ctx, paths, sync.Options{
			Mode:     r.mode,
			Out:      stderr,
			Prompter: prompt.NewPrompter(paths, cfg.streams.In, stderr, r.mergeResolution, cfg.dryRun, cfg.reporter),
			DryRun:   cfg.dryRun,
			Reporter: cfg.reporter,
		})
		if err != nil {
			return fmt.Errorf("claude sync: %w", err)
		}
		return nil
	}
	if sub, ok := agentHomeDirs[r.name]; ok {
		dir := filepath.Join(r.home, sub)
		if !dirExists(dir) {
			_, _ = fmt.Fprintf(stderr, "%s: %s does not exist, skipping\n", r.name, dir)
			return nil
		}
	}

	var t agentsync.Target
	switch r.name {
	case agentClaude:
		t = agentsync.ClaudeTarget(r.configDir, r.home)
	case agentCodex:
		t = agentsync.CodexTarget(r.configDir, r.home)
	case agentGemini:
		t = agentsync.GeminiTarget(r.configDir, r.home)
	default:
		return fmt.Errorf("sync agent: %q is not one of %v", r.name, knownAgents)
	}
	codexConfig := filepath.Join(r.home, ".codex", "config.toml")
	codexHooks := filepath.Join(r.home, ".codex", "hooks.json")
	geminiSettings := agentsync.GeminiSettingsPath(r.home)
	// The writes after the engine are not items, so the engine's own
	// repo-link check does not see them. Check them before anything
	// is written, the engine run included.
	var extra []string
	switch r.name {
	case agentCodex:
		extra = []string{codexConfig, codexHooks}
	case agentGemini:
		extra = []string{geminiSettings}
	}
	if err := agentsync.CheckRepoLinkedPaths(r.configDir, r.home, extra...); err != nil {
		return fmt.Errorf("%s: check write paths: %w", r.name, err)
	}

	paths := state.PathsFor(t)
	summary, err := cfg.newAgentSync(ctx, t, agentsync.Options{
		Out:      stderr,
		Prompter: prompt.NewPrompter(paths, cfg.streams.In, stderr, r.mergeResolution, cfg.dryRun, cfg.reporter),
		NewGit:   nil,
		Reporter: cfg.reporter,
		Mode:     r.mode,
		DryRun:   cfg.dryRun,
	})
	if err != nil {
		return fmt.Errorf("%s sync: %w", r.name, err)
	}
	if summary.Gated && len(extra) > 0 {
		_, _ = fmt.Fprintf(stderr, "%s: sync stopped at a gate, skipping the writes to %s\n", r.name, strings.Join(extra, ", "))
		return nil
	}

	opts := agentsync.UpsertOpts{Reporter: cfg.reporter, Out: stderr, DryRun: cfg.dryRun}
	sharedDir := filepath.Join(r.configDir, "shared_config")
	switch r.name {
	case agentCodex:
		managed, err := readSource(sharedDir, ".codex/config.managed.toml")
		if err != nil {
			return err
		}
		if err := agentsync.CodexConfig(codexConfig, managed, opts); err != nil {
			return fmt.Errorf("codex config: %w", err)
		}
		hooks, err := readSource(sharedDir, ".codex/hooks.managed.json")
		if err != nil {
			return err
		}
		if err := agentsync.CodexHooks(codexHooks, hooks, r.home, opts, stderr); err != nil {
			return fmt.Errorf("codex hooks: %w", err)
		}
	case agentGemini:
		managed, err := readSource(sharedDir, ".gemini/settings.managed.json")
		if err != nil {
			return err
		}
		if err := agentsync.GeminiSettings(geminiSettings, managed, t.StateDir, opts); err != nil {
			return fmt.Errorf("gemini settings: %w", err)
		}
	}
	return nil
}
