package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Nivl/config/internal/agents/gen"
	"github.com/Nivl/config/internal/agents/permset"
	"github.com/Nivl/config/internal/claude/sync/state"
	"github.com/Nivl/config/internal/dryrun"
)

// errGeneratedStale is returned by `agents generate --check` when a generated
// file differs from what the sources produce, or is missing.
var errGeneratedStale = errors.New("generated agent files are stale, run `melvin-config agents generate`")

// agentsGenerateParams carries the resolved flags of `agents generate`.
type agentsGenerateParams struct {
	// Check reports stale files and writes nothing.
	Check bool
}

// generatedAgentDirs are the directories, relative to the config dir, whose
// per-agent definition files are fully owned by the generator. A file there
// that no source produces is stale.
var generatedAgentDirs = []struct{ dir, ext string }{
	{"shared_config/claude_new/agents", ".md"},
	{"shared_config/.codex/agents", ".toml"},
	{"shared_config/.gemini/personas", ".md"},
}

// newAgentsCmd builds the `melvin-config agents` parent command.
func newAgentsCmd(cfg *appConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "agents",
		Short: "Manage the shared multi-agent config under shared_config/.agents",
	}
	cmd.AddCommand(newAgentsGenerateCmd(cfg))
	cmd.AddCommand(newAgentsSyncCmd(cfg))
	cmd.AddCommand(newAgentsPermsCmd(cfg))
	return cmd
}

// newAgentsGenerateCmd builds `agents generate [--check]`.
func newAgentsGenerateCmd(cfg *appConfig) *cobra.Command {
	var check bool
	cmd := &cobra.Command{
		Use:   "generate",
		Short: "Regenerate the per-agent config files from shared_config/.agents",
		Long: `Builds the generated Claude, Codex and Gemini config files (rules, custom
agents, settings, permissions, hook registration) from shared_config/.agents
and writes them under shared_config/. With --check nothing is written. The
command prints a diff for each stale file and exits non-zero.`,
		Args: cobra.NoArgs,
		RunE: func(cobraCmd *cobra.Command, _ []string) error {
			return agentsGenerate(cobraCmd.Context(), cfg, agentsGenerateParams{Check: check})
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "report stale generated files and write nothing")
	return cmd
}

// agentsGenerate builds every generated file and either writes the changed
// ones or, with p.Check, reports the stale ones.
func agentsGenerate(_ context.Context, cfg *appConfig, p agentsGenerateParams) error {
	configDir, err := resolveConfigDir(cfg)
	if err != nil {
		return err
	}
	stale, err := generatedStale(configDir)
	if err != nil {
		return err
	}
	if p.Check {
		if len(stale) == 0 {
			return nil
		}
		reporter := dryrun.NewReporter(cfg.streams.Err)
		for _, s := range stale {
			reporter.FileChange(s.path, s.before, s.after, s.summary)
		}
		return fmt.Errorf("check generated files: %d stale: %w", len(stale), errGeneratedStale)
	}
	for _, s := range stale {
		if s.remove {
			if err := os.Remove(s.path); err != nil {
				return fmt.Errorf("remove %s: %w", s.path, err)
			}
			continue
		}
		if err := writeFileAtomic(s.path, s.after); err != nil {
			return err
		}
	}
	return nil
}

// generatedStale builds every generated file from the sources under
// configDir and returns the ones whose bytes on disk differ, sorted by
// path. It writes nothing.
func generatedStale(configDir string) ([]staleFile, error) {
	outputs, err := buildAgentOutputs(filepath.Join(configDir, "shared_config"))
	if err != nil {
		return nil, err
	}
	return staleOutputs(configDir, outputs)
}

// staleFile is one generated file whose on-disk bytes differ from the sources.
type staleFile struct {
	// path is the absolute file path.
	path string
	// summary is the one-line reason shown in the check diff.
	summary string
	// before is the current content, empty when the file is missing.
	before []byte
	// after is the content the sources produce, empty for an orphan.
	after []byte
	// remove marks an orphan file that generate deletes.
	remove bool
	// missing marks a file that does not exist on disk yet.
	missing bool
}

// staleOutputs compares outputs (keyed by path relative to the config dir)
// with the disk and returns the files to write or delete, sorted by path.
func staleOutputs(configDir string, outputs map[string][]byte) ([]staleFile, error) {
	var stale []staleFile
	for rel, want := range outputs {
		path := filepath.Join(configDir, rel)
		have, err := os.ReadFile(path) //nolint:gosec // path is a fixed generated-output path under the config dir
		switch {
		case errors.Is(err, os.ErrNotExist):
			stale = append(stale, staleFile{path: path, summary: "missing generated file", before: nil, after: want, remove: false, missing: true})
		case err != nil:
			return nil, fmt.Errorf("read %s: %w", path, err)
		case !bytes.Equal(have, want):
			stale = append(stale, staleFile{path: path, summary: "generated file is out of date", before: have, after: want, remove: false, missing: false})
		}
	}
	for _, d := range generatedAgentDirs {
		entries, err := os.ReadDir(filepath.Join(configDir, d.dir))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read dir %s: %w", d.dir, err)
		}
		for _, e := range entries {
			rel := filepath.ToSlash(filepath.Join(d.dir, e.Name()))
			if e.IsDir() || filepath.Ext(e.Name()) != d.ext {
				continue
			}
			if _, ok := outputs[rel]; ok {
				continue
			}
			path := filepath.Join(configDir, rel)
			have, err := os.ReadFile(path) //nolint:gosec // path is under a generator-owned directory
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", path, err)
			}
			stale = append(stale, staleFile{path: path, summary: "no source produces this file", before: have, after: nil, remove: true, missing: false})
		}
	}
	sort.Slice(stale, func(i, j int) bool { return stale[i].path < stale[j].path })
	return stale, nil
}

// readSource reads one source file under the shared_config dir.
func readSource(sharedDir, rel string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(sharedDir, rel)) //nolint:gosec // fixed source path under the config dir
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", rel, err)
	}
	return data, nil
}

// geminiManaged is the managed slice of the Antigravity settings.json.
type geminiManaged struct {
	// Permissions holds the allow list, under the same key the live settings use.
	Permissions struct {
		// Allow is the list of command(...), read_url(...) and file entries.
		Allow []string `json:"allow"`
	} `json:"permissions"`
}

// buildAgentOutputs renders every generated file from the sources under
// sharedDir. Keys are paths relative to the config dir, with forward slashes.
func buildAgentOutputs(sharedDir string) (map[string][]byte, error) {
	perms, err := permset.Load(filepath.Join(sharedDir, ".agents", "permissions.json"))
	if err != nil {
		return nil, fmt.Errorf("load permissions: %w", err)
	}
	return buildAgentOutputsFrom(sharedDir, perms)
}

// buildAgentOutputsFrom is buildAgentOutputs with perms in place of the
// permissions.json on disk, so a change can be previewed before it is saved.
func buildAgentOutputsFrom(sharedDir string, perms *permset.File) (map[string][]byte, error) {
	out := map[string][]byte{}
	core, err := readSource(sharedDir, ".agents/AGENTS.md")
	if err != nil {
		return nil, err
	}
	for rel, fragment := range map[string]string{
		"shared_config/claude_new/AGENTS.md":                   "claude_new/AGENTS.fragment.md",
		"shared_config/.codex/AGENTS.md":                       ".codex/AGENTS.fragment.md",
		"shared_config/.gemini/plugins/melvin/rules/AGENTS.md": ".gemini/AGENTS.fragment.md",
	} {
		frag, err := readSource(sharedDir, fragment)
		if err != nil {
			return nil, err
		}
		rules, err := gen.Rules(core, frag)
		if err != nil {
			return nil, fmt.Errorf("render rules %s: %w", rel, err)
		}
		out[rel] = rules
	}

	if err := addAgentDefs(sharedDir, out); err != nil {
		return nil, err
	}

	regData, err := readSource(sharedDir, ".agents/hooks/registry.json")
	if err != nil {
		return nil, err
	}
	reg, err := gen.ParseRegistry(regData)
	if err != nil {
		return nil, fmt.Errorf("parse hook registry: %w", err)
	}
	base, err := readSource(sharedDir, "claude_new/settings.base.json")
	if err != nil {
		return nil, err
	}
	settings, err := gen.ClaudeSettings(base, perms.Effective(permset.Claude), perms.AdditionalDirectories, reg)
	if err != nil {
		return nil, fmt.Errorf("render claude settings: %w", err)
	}
	out["shared_config/claude_new/settings.json"] = settings

	codexEff := perms.Effective(permset.Codex)
	rules, ruleGaps := gen.CodexRules(codexEff)
	profile, profileGaps := gen.CodexProfile(codexEff)
	out["shared_config/.codex/rules/melvin.rules"] = rules
	out["shared_config/.codex/config.managed.toml"] = profile
	out["shared_config/.codex/hooks.managed.json"] = gen.CodexHooks(reg)
	out["shared_config/.codex/PERMISSION-GAPS.md"] = gen.GapsMarkdown("Codex", append(append([]gen.Gap(nil), ruleGaps...), profileGaps...))

	allow, geminiGaps := gen.GeminiPermissions(perms.Effective(permset.Gemini))
	var managed geminiManaged
	managed.Permissions.Allow = allow
	if managed.Permissions.Allow == nil {
		managed.Permissions.Allow = []string{}
	}
	managedJSON, err := json.MarshalIndent(managed, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal gemini settings: %w", err)
	}
	out["shared_config/.gemini/settings.managed.json"] = append(managedJSON, '\n')
	out["shared_config/.gemini/plugins/melvin/hooks.json"] = gen.GeminiHooks(reg)
	out["shared_config/.gemini/PERMISSION-GAPS.md"] = gen.GapsMarkdown("Gemini", geminiGaps)
	return out, nil
}

// addAgentDefs renders each shared custom agent for the three agents.
func addAgentDefs(sharedDir string, out map[string][]byte) error {
	dir := filepath.Join(sharedDir, ".agents", "agents")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read agent definitions: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		src, err := readSource(sharedDir, ".agents/agents/"+e.Name())
		if err != nil {
			return err
		}
		def, err := gen.ParseAgentDef(src)
		if err != nil {
			return fmt.Errorf("parse agent %s: %w", e.Name(), err)
		}
		name := strings.TrimSuffix(e.Name(), ".md")
		out["shared_config/claude_new/agents/"+name+".md"] = gen.ClaudeAgent(def)
		out["shared_config/.codex/agents/"+name+".toml"] = gen.CodexAgent(def)
		out["shared_config/.gemini/personas/"+name+".md"] = gen.GeminiPersona(def)
	}
	return nil
}

// writeFileAtomic writes data to path through a tempfile in the same
// directory and a rename, creating parent directories as needed.
func writeFileAtomic(path string, data []byte) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // conventional config dir perms
		return fmt.Errorf("create dir %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp.*")
	if err != nil {
		return fmt.Errorf("create tempfile in %s: %w", dir, err)
	}
	defer func() {
		if cerr := state.CleanupTempFile(tmp); cerr != nil && err == nil {
			err = fmt.Errorf("clean up tempfile: %w", cerr)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("write tempfile %s: %w", tmp.Name(), err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		return fmt.Errorf("chmod tempfile %s: %w", tmp.Name(), err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close tempfile %s: %w", tmp.Name(), err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("rename %s -> %s: %w", tmp.Name(), path, err)
	}
	return nil
}
