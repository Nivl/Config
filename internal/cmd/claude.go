package cmd

import (
	"context"
	"fmt"
	"os"
	"slices"

	"github.com/spf13/cobra"

	"github.com/Nivl/config/internal/claude/sync"
	"github.com/Nivl/config/internal/dryrun"
)

// validMergeResolutions is the closed set of values
// CLAUDE_MERGE_RESOLUTION (and --merge-resolution) may take. Mirrors
// the case statement in parseMergeResolution (internal/claude/sync/
// prompt/envoverride.go).
var validMergeResolutions = []string{"keep-local", "take-remote", "skip"}

// newClaudeCmd builds the `melvin-config claude` parent command. It has
// no body of its own — it only hosts the per-subsystem subcommands.
func newClaudeCmd(cfg *appConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "claude",
		Short: "Claude Code config sync",
	}
	cmd.AddCommand(newClaudeSyncCmd(cfg))
	cmd.AddCommand(newPermsCmd(cfg))
	return cmd
}

// newClaudeSyncCmd builds `melvin-config claude sync`, which syncs
// Claude Code the way `agents sync --agent claude` does. Every flag
// resolves (flag → env → default) in the RunE wrapper and flows down
// to claudeSyncCmd via claudeSyncParams.
func newClaudeSyncCmd(cfg *appConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Sync Claude Code config from the repo to ~/.claude",
		Long: `Syncs shared_config/claude_new and shared_config/.agents/skills into
~/.claude. --legacy-layout syncs from shared_config/.claude instead.`,
		Args: cobra.NoArgs,
	}
	personal := cmd.Flags().Bool("personal", false, "Force symlink mode (overrides PERSONAL_COMPUTER env)")
	mergeResolution := cmd.Flags().String("merge-resolution", "", "Pre-resolve merge conflicts: keep-local|take-remote|skip (overrides CLAUDE_MERGE_RESOLUTION env)")
	legacyLayout := cmd.Flags().Bool("legacy-layout", false, "sync from the legacy shared_config/.claude layout")
	dryRun := cmd.Flags().Bool("dry-run", false, "preview changes without applying them (also MELVIN_DRY_RUN env)")
	cmd.RunE = func(cobraCmd *cobra.Command, _ []string) error {
		resolvedPersonal, err := resolveBool(cobraCmd, "personal", "PERSONAL_COMPUTER", *personal, nil)
		if err != nil {
			return fmt.Errorf("resolve personal flag: %w", err)
		}
		resolvedMergeResolution, err := resolveString(cobraCmd, "merge-resolution", "CLAUDE_MERGE_RESOLUTION", *mergeResolution, nil)
		if err != nil {
			return fmt.Errorf("resolve merge-resolution flag: %w", err)
		}
		if err := validateMergeResolution(resolvedMergeResolution); err != nil {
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
		return claudeSyncCmd(cobraCmd.Context(), cfg, claudeSyncParams{
			personal:        resolvedPersonal,
			mergeResolution: resolvedMergeResolution,
			legacyLayout:    *legacyLayout,
		})
	}
	return cmd
}

// validateMergeResolution rejects values outside the closed set when
// the flag is non-empty. Cobra has no built-in enum validator that
// also tolerates "unset"; this is the smallest custom check that does.
func validateMergeResolution(v string) error {
	if v == "" || slices.Contains(validMergeResolutions, v) {
		return nil
	}
	return fmt.Errorf("--merge-resolution: %q is not one of %v", v, validMergeResolutions)
}

// claudeSyncParams carries the resolved values claudeSyncCmd needs.
// Resolution happens in the RunE wrapper; this struct is the contract
// between the cmd glue and the body, decoupling the body from cobra
// and env.
type claudeSyncParams struct {
	// mergeResolution pre-resolves copy-mode merge conflicts (one of
	// keep-local|take-remote|skip; "" means "prompt interactively").
	// Validated by validateMergeResolution at flag-parse time.
	mergeResolution string
	// personal forces symlink mode when true; otherwise copy mode.
	personal bool
	// legacyLayout selects the legacy sync from shared_config/.claude.
	legacyLayout bool
}

// claudeSyncCmd executes the claude sync through syncAgent. Returns a
// non-nil error only for catastrophic failures (a user-requested Skip
// is not an error).
//
// stdin (read by the conflict + existing-file prompters) and stderr
// (progress lines, prompts, warnings) come from cfg.streams. Stdout
// is deliberately untouched so `melvin-config claude sync > x.json`
// doesn't scoop diagnostic output.
func claudeSyncCmd(ctx context.Context, cfg *appConfig, p claudeSyncParams) error {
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

	if err := syncAgent(ctx, cfg, agentRun{
		name:            agentClaude,
		home:            home,
		configDir:       configDir,
		mergeResolution: p.mergeResolution,
		mode:            mode,
		legacyLayout:    p.legacyLayout,
	}); err != nil {
		return err
	}
	cfg.reporter.FinalSummary()
	return nil
}
