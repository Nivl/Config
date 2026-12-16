package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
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

// errAgentsPermsNotPersonal is returned off a personal computer.
var errAgentsPermsNotPersonal = errors.New("agents perms commands only run on a personal computer (PERSONAL_COMPUTER=true)")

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
per_agent.codex. --force moves a rule out of the other lists. Under the
shared scope it clears the rule from shared and from every per-agent list.
Under an agent scope it clears that agent's lists, and codex's for a
mirrored claude change. A rule an agent cannot express is printed and
recorded in that agent's PERMISSION-GAPS.md. A Codex allow written as a
prompt is printed as downgraded. The command refuses to run while
permissions.json or a generated file has uncommitted changes, and puts every
file back when the regeneration or the commit fails. It only runs on a
personal computer (PERSONAL_COMPUTER=true).`,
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
	if requirePersonalComputer() != nil {
		return errAgentsPermsNotPersonal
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
	if err := checkPermsFilesClean(ctx, configDir); err != nil {
		return err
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
	if err := writeAndCommit(ctx, cfg, configDir, file, p, diff); err != nil {
		return err
	}
	if p.Scope == permset.ScopeShared || p.Scope == permset.ScopeClaude {
		_, _ = fmt.Fprintln(stderr, claudeCutoverNote)
	}
	return nil
}

// writeAndCommit saves file, regenerates the agent files and commits them.
// On any failure it puts back the bytes every touched file had before,
// unstages what it staged, and returns the original error.
func writeAndCommit(ctx context.Context, cfg *appConfig, configDir string, file *permset.File, p agentsPermsParams, diff perms.Diff) (err error) {
	permPath := filepath.Join(configDir, agentsPermsRelPath)
	permBefore, err := os.ReadFile(permPath) //nolint:gosec // fixed path under the config dir
	if err != nil {
		return fmt.Errorf("read %s: %w", permPath, err)
	}
	outputs, err := buildAgentOutputsFrom(filepath.Join(configDir, "shared_config"), file)
	if err != nil {
		return err
	}
	changed, err := staleOutputs(configDir, outputs)
	if err != nil {
		return err
	}
	paths, err := commitPaths(configDir, changed)
	if err != nil {
		return err
	}
	staged := false
	defer func() {
		if err == nil {
			return
		}
		if rerr := rollbackAgentsPerms(ctx, cfg, configDir, permBefore, changed, paths, staged); rerr != nil {
			err = errors.Join(err, fmt.Errorf("roll back: %w", rerr))
		}
	}()

	if err := file.Save(permPath); err != nil {
		return fmt.Errorf("save permissions: %w", err)
	}
	if err := agentsGenerate(ctx, cfg, agentsGenerateParams{Check: false}); err != nil {
		return fmt.Errorf("regenerate agent files: %w", err)
	}
	staged = true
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
	return nil
}

// rollbackAgentsPerms restores permissions.json and each changed generated
// file to its bytes before the run, removing a file that did not exist, then
// unstages paths when the run staged them. It keeps going past a failure so
// one bad file does not leave the others changed.
func rollbackAgentsPerms(ctx context.Context, cfg *appConfig, configDir string, permBefore []byte, changed []staleFile, paths []string, staged bool) error {
	var errs []error
	if err := writeFileAtomic(filepath.Join(configDir, agentsPermsRelPath), permBefore); err != nil {
		errs = append(errs, err)
	}
	for _, s := range changed {
		if s.missing {
			if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, fmt.Errorf("remove %s: %w", s.path, err))
			}
			continue
		}
		if err := writeFileAtomic(s.path, s.before); err != nil {
			errs = append(errs, err)
		}
	}
	if staged {
		if err := runGit(ctx, cfg, configDir, append([]string{"reset", "-q", "--"}, paths...)...); err != nil {
			errs = append(errs, fmt.Errorf("unstage: %w", err))
		}
	}
	return errors.Join(errs...)
}

// errDirtyPermsFiles is returned when permissions.json or a generated file
// has uncommitted changes before the run.
var errDirtyPermsFiles = errors.New("permission files have uncommitted changes, commit or restore them first")

// checkPermsFilesClean refuses to start while permissions.json or a
// generated file is modified or staged, since the commit would sweep that
// change in and a rollback would erase it.
func checkPermsFilesClean(ctx context.Context, configDir string) error {
	outputs, err := buildAgentOutputs(filepath.Join(configDir, "shared_config"))
	if err != nil {
		return err
	}
	paths := []string{agentsPermsRelPath}
	for rel := range outputs {
		paths = append(paths, rel)
	}
	for _, d := range generatedAgentDirs {
		paths = append(paths, d.dir)
	}
	slices.Sort(paths)
	out, err := gitOutput(ctx, configDir, append([]string{"status", "--porcelain", "--untracked-files=no", "--"}, paths...)...)
	if err != nil {
		return err
	}
	var dirty []string
	for line := range strings.SplitSeq(strings.TrimRight(out, "\n"), "\n") {
		if len(line) > 3 {
			dirty = append(dirty, line[3:])
		}
	}
	if len(dirty) > 0 {
		return fmt.Errorf("check permission files: %s: %w", strings.Join(dirty, ", "), errDirtyPermsFiles)
	}
	return nil
}

// gitOutput runs `git -C <configDir> <args...>` and returns its stdout.
func gitOutput(ctx context.Context, configDir string, args ...string) (string, error) {
	full := append([]string{"-C", configDir}, args...)
	out, err := exec.CommandContext(ctx, "git", full...).Output() //nolint:gosec // binary is the fixed literal "git" and args flow through argv
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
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
				label := "Not expressible"
				if a == permset.Codex && strings.HasPrefix(g.Reason, gen.ReasonPromptDowngrade) {
					label = "Downgraded"
				}
				_, _ = fmt.Fprintf(out, "%s for %s: %s (%s)\n", label, a, g.Rule, g.Reason)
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
// `feat(agents,perms): shared allow add 2 bash rules`. The count is the
// added plus moved rules for an add, or the removed rules for a remove. The
// kinds come from summarizeKinds, lowercased.
func agentsPermsSubject(p agentsPermsParams, diff perms.Diff) string {
	count := len(diff.Added) + len(diff.Moved)
	if p.Remove {
		count = len(diff.Removed)
	}
	subject := fmt.Sprintf("feat(agents,perms): %s %s %s %d", p.Scope, p.List, p.verb(), count)
	if kinds := summarizeKinds(diff); kinds != "" {
		subject += " " + strings.ToLower(kinds)
	}
	subject += " rule"
	if count != 1 {
		subject += "s"
	}
	return subject
}
