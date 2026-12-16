package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Nivl/config/internal/agents/gen"
	"github.com/Nivl/config/internal/agents/permset"
	"github.com/Nivl/config/internal/claude/perms"
)

// agentsPermsRelPath is the permission source, relative to the config dir.
const agentsPermsRelPath = "shared_config/.agents/permissions.json"

// claudeCutoverNote is printed after a change that reaches Claude.
const claudeCutoverNote = "Note: Claude reads this after the Phase 8 cutover. Until then the live ~/.claude/settings.json is unchanged."

// agentsPermsParams carries the resolved arguments of one `agents perms` run.
type agentsPermsParams struct {
	// List is the target list.
	List perms.ListName
	// Scope is where the rules are written.
	Scope permset.Scope
	// Ops are the rules to add or remove, before variant expansion.
	Ops []perms.Op
	// Remove selects remove over add.
	Remove bool
	// Force lets an add move rules out of the other lists.
	Force bool
}

// verb returns the commit and listing verb for p.
func (p agentsPermsParams) verb() string {
	if p.Remove {
		return "remove"
	}
	return "add"
}

// newAgentsPermsCmd builds `melvin-config agents perms`.
func newAgentsPermsCmd(cfg *appConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "perms",
		Short: "Manage permission rules in shared_config/.agents/permissions.json",
		Long: `Add or remove allow, ask and deny rules in shared_config/.agents/permissions.json,
regenerate every agent's permission files, and commit the change.

--scope picks the lists written: shared (the default, read by every agent),
claude, codex or gemini. A claude ask or deny change is also applied to
per_agent.codex. A rule an agent cannot express is printed and recorded in
that agent's PERMISSION-GAPS.md. The command only runs on a personal
computer (PERSONAL_COMPUTER=true).`,
	}
	cmd.PersistentFlags().Bool("dry-run", false,
		"preview changes without writing files or making a commit (also MELVIN_DRY_RUN env)")
	for _, list := range perms.AllLists() {
		listCmd := &cobra.Command{
			Use:   string(list),
			Short: fmt.Sprintf("Manage the %s lists", list),
		}
		listCmd.AddCommand(newAgentsPermsLeafCmd(cfg, list, false))
		listCmd.AddCommand(newAgentsPermsLeafCmd(cfg, list, true))
		cmd.AddCommand(listCmd)
	}
	return cmd
}

// newAgentsPermsLeafCmd builds `agents perms <list> add` or, with remove,
// `agents perms <list> remove`.
func newAgentsPermsLeafCmd(cfg *appConfig, list perms.ListName, remove bool) *cobra.Command {
	flags := &permsFlags{}
	var scope string
	var force bool
	use, short := "add", "Add rules to the %s list of a scope"
	if remove {
		use, short = "remove", "Remove rules from the %s list of a scope"
	}
	cmd := &cobra.Command{
		Use:   use,
		Short: fmt.Sprintf(short, list),
		Args:  cobra.NoArgs,
	}
	flags.register(cmd)
	cmd.Flags().StringVar(&scope, "scope", string(permset.ScopeShared), "shared, claude, codex or gemini")
	if !remove {
		cmd.Flags().BoolVarP(&force, "force", "f", false,
			"Move rules that currently live in a different list (allow/ask/deny)")
	}
	cmd.RunE = func(cobraCmd *cobra.Command, _ []string) error {
		if err := applyDryRunFromFlags(cobraCmd, cfg); err != nil {
			return err
		}
		sc, err := permset.ParseScope(scope)
		if err != nil {
			return err
		}
		return runAgentsPerms(cobraCmd.Context(), cfg, agentsPermsParams{
			List: list, Scope: sc, Ops: flags.toOps(), Remove: remove, Force: force,
		})
	}
	return cmd
}

// runAgentsPerms applies one add or remove to permissions.json, regenerates
// the agent files and commits both. Under dry-run it reports the file diffs
// and the git commands and writes nothing.
func runAgentsPerms(ctx context.Context, cfg *appConfig, p agentsPermsParams) error {
	if err := requirePersonalComputer(); err != nil {
		return err
	}
	if len(p.Ops) == 0 {
		return errors.New("at least one of --bash, --read, --fetch, or --skill is required")
	}
	configDir, err := resolveConfigDir(cfg)
	if err != nil {
		return err
	}
	// The commit stages every regenerated file, so a file already stale would
	// land in a permissions commit it has nothing to do with.
	stale, err := generatedStale(configDir)
	if err != nil {
		return err
	}
	if len(stale) > 0 {
		return fmt.Errorf("check generated files before the change: %d stale, run `melvin-config agents generate` and commit first: %w",
			len(stale), errGeneratedStale)
	}

	permPath := filepath.Join(configDir, agentsPermsRelPath)
	file, err := permset.Load(permPath)
	if err != nil {
		return fmt.Errorf("load permissions: %w", err)
	}
	var diff perms.Diff
	if p.Remove {
		diff, err = permset.Remove(file, p.Scope, p.List, p.Ops)
	} else {
		diff, err = permset.Add(file, p.Scope, p.List, p.Ops, p.Force)
	}
	if err != nil {
		// A ForceError already names the --scope fix, which formatPermsError
		// would drop.
		var forceErr *permset.ForceError
		if errors.As(err, &forceErr) {
			return err
		}
		return formatPermsError(err)
	}

	stderr := cfg.streams.Err
	printDiff(stderr, diff, p.List, p.verb(), cfg.dryRun)
	if diff.Empty() {
		return nil
	}
	if mirrorsCodex(p, diff) {
		_, _ = fmt.Fprintln(stderr, "mirrored to per_agent.codex (Codex reads the claude ask and deny lists there)")
	}
	if !p.Remove {
		printGaps(stderr, file, p, diff)
	}

	if cfg.dryRun {
		return previewAgentsPerms(cfg, configDir, file, p, diff)
	}
	if err := file.Save(permPath); err != nil {
		return fmt.Errorf("save permissions: %w", err)
	}
	changed, err := generatedStale(configDir)
	if err != nil {
		return err
	}
	if err := agentsGenerate(ctx, cfg, agentsGenerateParams{Check: false}); err != nil {
		return fmt.Errorf("regenerate agent files: %w", err)
	}
	paths, err := commitPaths(configDir, changed)
	if err != nil {
		return err
	}
	if err := runGit(ctx, cfg, configDir, append([]string{"add", "--"}, paths...)...); err != nil {
		return fmt.Errorf("git add: %w", err)
	}
	msg := agentsPermsSubject(p, diff)
	if body := buildCommitBody(diff); body != "" {
		msg += "\n\n" + body
	}
	if err := runGit(ctx, cfg, configDir, append([]string{"commit", "-m", msg, "--"}, paths...)...); err != nil {
		return fmt.Errorf("git commit: %w", err)
	}
	if p.Scope == permset.ScopeShared || p.Scope == permset.ScopeClaude {
		_, _ = fmt.Fprintln(stderr, claudeCutoverNote)
	}
	return nil
}

// previewAgentsPerms reports, through cfg.reporter, the permissions.json
// change, every generated file it would rewrite, and the git commands.
func previewAgentsPerms(cfg *appConfig, configDir string, file *permset.File, p agentsPermsParams, diff perms.Diff) error {
	permPath := filepath.Join(configDir, agentsPermsRelPath)
	before, err := os.ReadFile(permPath) //nolint:gosec // fixed path under the config dir
	if err != nil {
		return fmt.Errorf("read %s: %w", permPath, err)
	}
	after, err := file.Marshal()
	if err != nil {
		return fmt.Errorf("marshal permissions: %w", err)
	}
	cfg.reporter.FileChange(permPath, before, after, "permissions change")
	outputs, err := buildAgentOutputsFrom(filepath.Join(configDir, "shared_config"), file)
	if err != nil {
		return err
	}
	changed, err := staleOutputs(configDir, outputs)
	if err != nil {
		return err
	}
	for _, s := range changed {
		cfg.reporter.FileChange(s.path, s.before, s.after, "regenerated from permissions.json")
	}
	paths, err := commitPaths(configDir, changed)
	if err != nil {
		return err
	}
	cfg.reporter.Shellout("git", append([]string{"-C", configDir, "add", "--"}, paths...), "stage permissions change")
	cfg.reporter.Shellout("git", append([]string{"-C", configDir, "commit", "-m", agentsPermsSubject(p, diff), "--"}, paths...),
		"commit permissions change")
	return nil
}

// commitPaths returns permissions.json followed by each changed generated
// file, relative to configDir.
func commitPaths(configDir string, changed []staleFile) ([]string, error) {
	paths := []string{agentsPermsRelPath}
	for _, s := range changed {
		rel, err := filepath.Rel(configDir, s.path)
		if err != nil {
			return nil, fmt.Errorf("relativize %s: %w", s.path, err)
		}
		paths = append(paths, filepath.ToSlash(rel))
	}
	return paths, nil
}

// mirrorsCodex reports whether the change in diff was also applied to
// per_agent.codex, either through the target list or a --force move out of
// a mirrored list.
func mirrorsCodex(p agentsPermsParams, diff perms.Diff) bool {
	if permset.MirrorsToCodex(p.Scope, p.List) {
		return true
	}
	for _, m := range diff.Moved {
		if permset.MirrorsToCodex(p.Scope, m.From) {
			return true
		}
	}
	return false
}

// printGaps writes one line per rule the add wrote that an agent the scope
// reaches cannot express. The same gaps land in that agent's
// PERMISSION-GAPS.md when the files are regenerated.
func printGaps(out io.Writer, file *permset.File, p agentsPermsParams, diff perms.Diff) {
	written := append([]string(nil), diff.Added...)
	for _, m := range diff.Moved {
		written = append(written, m.Rule)
	}
	for _, a := range p.Scope.Agents(p.List) {
		for _, g := range agentGaps(file, a) {
			if g.List == string(p.List) && slices.Contains(written, g.Rule) {
				_, _ = fmt.Fprintf(out, "Not expressible for %s: %s (%s)\n", a, g.Rule, g.Reason)
			}
		}
	}
}

// agentGaps returns the gaps the translators report for agent a. Claude
// reads Claude rule syntax as is, so it has none.
func agentGaps(file *permset.File, a permset.Agent) []gen.Gap {
	eff := file.Effective(a)
	switch a {
	case permset.Codex:
		_, ruleGaps := gen.CodexRules(eff)
		_, profileGaps := gen.CodexProfile(eff)
		return append(ruleGaps, profileGaps...)
	case permset.Gemini:
		_, gaps := gen.GeminiPermissions(eff)
		return gaps
	case permset.Claude:
		return nil
	default:
		return nil
	}
}

// agentsPermsSubject builds the commit subject, for example
// `agents(perms): shared allow add 2 bash rules`. The count matches
// buildCommitSubject and the kinds come from summarizeKinds, lowercased.
func agentsPermsSubject(p agentsPermsParams, diff perms.Diff) string {
	count := len(diff.Added) + len(diff.Moved)
	if p.Remove {
		count = len(diff.Removed)
	}
	subject := fmt.Sprintf("agents(perms): %s %s %s %d", p.Scope, p.List, p.verb(), count)
	if kinds := summarizeKinds(diff); kinds != "" {
		subject += " " + strings.ToLower(kinds)
	}
	subject += " rule"
	if count != 1 {
		subject += "s"
	}
	return subject
}
