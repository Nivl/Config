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
	"github.com/Nivl/config/internal/claude/sync"
	"github.com/Nivl/config/internal/claude/sync/state"
	"github.com/Nivl/config/internal/dryrun"
	"github.com/Nivl/config/internal/iox"
)

// makeClaudeTestCfg returns an appConfig over a temp HOME with a
// scriptable newAgentSync, a newClaudeSync that fails the test if
// called, and an stderr buffer wired into cfg.streams.Err so tests
// can inspect the diagnostic output claudeSyncCmd produces. Stdout is
// io.Discard (sync never writes to stdout by design) and stdin is an
// empty reader.
func makeClaudeTestCfg(t *testing.T, syncFn func(context.Context, agentsync.Target, agentsync.Options) (agentsync.Summary, error), stderr io.Writer) *appConfig {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	return &appConfig{
		streams:      iox.Streams{In: strings.NewReader(""), Out: io.Discard, Err: stderr},
		newAgentSync: syncFn,
		newClaudeSync: func(context.Context, state.Paths, sync.Options) (sync.Summary, error) {
			t.Error("the legacy sync must not run without --legacy-layout")
			return sync.Summary{}, nil
		},
		reporter: dryrun.NewNullReporter(),
	}
}

// runClaudeSync runs the real `claude sync` command, flag resolution
// included.
func runClaudeSync(cfg *appConfig, args ...string) error {
	cmd := newClaudeCmd(cfg)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(append([]string{"sync"}, args...))
	return cmd.ExecuteContext(context.Background())
}

// TestClaudeSync_DefaultUsesNewLayout checks that `claude sync` with
// no layout flag runs the new Claude target and not the legacy sync.
func TestClaudeSync_DefaultUsesNewLayout(t *testing.T) {
	cfg, rec, _, home := newAgentsSyncFixture(t)

	require.NoError(t, runClaudeSync(cfg))

	assert.Empty(t, rec.legacyPaths)
	require.Len(t, rec.targets, 1)
	assert.Equal(t, agentsync.ClaudeTarget(cfg.configDir, home), rec.targets[0])
}

// TestClaudeSync_LegacyLayoutFlag checks that --legacy-layout runs the
// legacy sync with the same paths it always had, and not the new
// target.
func TestClaudeSync_LegacyLayoutFlag(t *testing.T) {
	cfg, rec, _, home := newAgentsSyncFixture(t)

	require.NoError(t, runClaudeSync(cfg, "--legacy-layout"))

	require.Len(t, rec.legacyPaths, 1)
	assert.Equal(t, state.NewPaths(cfg.configDir, home), rec.legacyPaths[0])
	assert.Equal(t, []sync.Mode{sync.ModeCopy}, rec.legacyModes)
	assert.Empty(t, rec.targets)
}

// TestClaudeSync_NewLayoutFlagRemoved checks that --new-layout is no
// longer a flag of `claude sync`.
func TestClaudeSync_NewLayoutFlagRemoved(t *testing.T) {
	cfg, rec, _, _ := newAgentsSyncFixture(t)
	err := runClaudeSync(cfg, "--new-layout")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown flag")
	assert.Empty(t, rec.targets)
}

// TestClaudeSync_DryRunFlag checks that --dry-run reaches the engine
// as Options.DryRun.
func TestClaudeSync_DryRunFlag(t *testing.T) {
	cfg, rec, _, _ := newAgentsSyncFixture(t)
	var got agentsync.Options
	cfg.newAgentSync = func(_ context.Context, tgt agentsync.Target, opts agentsync.Options) (agentsync.Summary, error) {
		rec.targets = append(rec.targets, tgt)
		got = opts
		return agentsync.Summary{}, nil
	}

	require.NoError(t, runClaudeSync(cfg, "--dry-run"))

	assert.Equal(t, []string{"claude"}, rec.names())
	assert.True(t, got.DryRun)
}

// TestClaudeSyncCmd_CleanRun — returns nil on a clean Copy-mode sync
// with no diagnostic output on stderr. (Stdout-cleanliness is now
// type-system-enforced: claudeSyncCmd doesn't take a stdout writer at
// all.)
func TestClaudeSyncCmd_CleanRun(t *testing.T) {
	var stderr bytes.Buffer
	cfg := makeClaudeTestCfg(t, func(context.Context, agentsync.Target, agentsync.Options) (agentsync.Summary, error) {
		return agentsync.Summary{}, nil
	}, &stderr)
	err := claudeSyncCmd(context.Background(), cfg, claudeSyncParams{})
	require.NoError(t, err)
	assert.Empty(t, stderr.String(), "stderr should be empty on a clean Copy-mode sync (no conflicts, no skips)")
}

// TestClaudeSyncCmd_WithSkipsExitsZero — HadSkips is not an error.
func TestClaudeSyncCmd_WithSkipsExitsZero(t *testing.T) {
	var stderr bytes.Buffer
	cfg := makeClaudeTestCfg(t, func(context.Context, agentsync.Target, agentsync.Options) (agentsync.Summary, error) {
		return agentsync.Summary{HadSkips: true}, nil
	}, &stderr)
	err := claudeSyncCmd(context.Background(), cfg, claudeSyncParams{})
	require.NoError(t, err)
}

// TestClaudeSyncCmd_CatastrophicErrorPropagates — any non-nil error from
// Sync surfaces as the returned error.
func TestClaudeSyncCmd_CatastrophicErrorPropagates(t *testing.T) {
	var stderr bytes.Buffer
	cfg := makeClaudeTestCfg(t, func(context.Context, agentsync.Target, agentsync.Options) (agentsync.Summary, error) {
		return agentsync.Summary{}, errors.New("git missing")
	}, &stderr)
	err := claudeSyncCmd(context.Background(), cfg, claudeSyncParams{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "claude sync: git missing")
}

// TestClaudeSyncCmd_PersonalParamSetsSymlinkMode — claudeSyncParams.personal
// switches the mode to Symlink. The flag/env resolution happens in RunE
// (tested elsewhere); claudeSyncCmd itself only sees the resolved bool.
func TestClaudeSyncCmd_PersonalParamSetsSymlinkMode(t *testing.T) {
	var stderr bytes.Buffer
	var capturedMode sync.Mode
	cfg := makeClaudeTestCfg(t, func(_ context.Context, _ agentsync.Target, opts agentsync.Options) (agentsync.Summary, error) {
		capturedMode = opts.Mode
		return agentsync.Summary{}, nil
	}, &stderr)
	require.NoError(t, claudeSyncCmd(context.Background(), cfg, claudeSyncParams{personal: true}))
	assert.Equal(t, sync.ModeSymlink, capturedMode)
}

// TestClaudeSyncCmd_ConfigDirResolvedFromHome — uses $HOME/.melvin/config
// when cfg.configDir is empty.
func TestClaudeSyncCmd_ConfigDirResolvedFromHome(t *testing.T) {
	var stderr bytes.Buffer
	var captured agentsync.Target
	cfg := makeClaudeTestCfg(t, func(_ context.Context, tgt agentsync.Target, _ agentsync.Options) (agentsync.Summary, error) {
		captured = tgt
		return agentsync.Summary{}, nil
	}, &stderr)
	home := filepath.Clean(mustHome(t))
	require.NoError(t, claudeSyncCmd(context.Background(), cfg, claudeSyncParams{}))
	assert.Equal(t, agentsync.ClaudeTarget(filepath.Join(home, ".melvin", "config"), home), captured)
}

// mustHome returns $HOME as the test set it.
func mustHome(t *testing.T) string {
	t.Helper()
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	return home
}

// TestValidateMergeResolution_AcceptsClosedSet — only the three documented
// values pass; everything else (including the empty string fallback case
// handled separately) is gated above.
func TestValidateMergeResolution_AcceptsClosedSet(t *testing.T) {
	for _, v := range validMergeResolutions {
		require.NoError(t, validateMergeResolution(v), "should accept %q", v)
	}
}

// TestValidateMergeResolution_EmptyMeansUnset — empty is the cobra
// default; treat as "no flag" so env fallback applies.
func TestValidateMergeResolution_EmptyMeansUnset(t *testing.T) {
	require.NoError(t, validateMergeResolution(""))
}

// TestValidateMergeResolution_RejectsUnknown — bogus values fail fast
// at flag-parse time so the user sees a clear error before any sync work.
func TestValidateMergeResolution_RejectsUnknown(t *testing.T) {
	err := validateMergeResolution("yolo")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "yolo")
}
