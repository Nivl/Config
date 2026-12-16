package sync

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/dryrun"
	"github.com/Nivl/config/internal/managedblock"
)

// The fixtures under testdata/codex are written by hand from the
// table headers of a real ~/.codex/config.toml. Every server name, URL
// and value in them is a placeholder.

// codexManaged returns the committed generated managed config.
func codexManaged(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "shared_config", ".codex", "config.managed.toml"))
	require.NoError(t, err)
	return b
}

// readTestdata returns a file under testdata/codex.
func readTestdata(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "codex", name))
	require.NoError(t, err)
	return string(b)
}

// newCodexConfigFixture writes body as config.toml in a temp ~/.codex
// and returns its path and a state dir.
func newCodexConfigFixture(t *testing.T, body string) (path, stateDir string) {
	t.Helper()
	tmp := t.TempDir()
	path = filepath.Join(tmp, "home", ".codex", "config.toml")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	stateDir = filepath.Join(tmp, "config", "shared_config", ".sync-state", "codex")
	require.NoError(t, os.MkdirAll(stateDir, 0o755))
	return path, stateDir
}

// codexOpts returns non-dry-run options with a null reporter.
func codexOpts(stateDir string) UpsertOpts {
	return UpsertOpts{Reporter: dryrun.NewNullReporter(), StateDir: stateDir, DryRun: false}
}

// wrappedBlock returns the managed block as managedblock writes it.
func wrappedBlock(t *testing.T, managed []byte) string {
	t.Helper()
	block, err := managedblock.ComputeNextAt("", strings.TrimRight(string(managed), "\n"), nil, "x", managedblock.PositionTop)
	require.NoError(t, err)
	return block
}

// tomlSection returns the lines from the header line equal to header
// up to the next header line, or "" when header is absent.
func tomlSection(content, header string) string {
	var b strings.Builder
	in := false
	for _, line := range strings.SplitAfter(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") {
			in = trimmed == header
		}
		if in {
			b.WriteString(line)
		}
	}
	return b.String()
}

// TestCodexConfig_MovesMisplacedKeys checks that the warp table loses
// the three keys, the managed block at the top sets sandbox_mode, and
// the whole result is the hand-written expected file.
func TestCodexConfig_MovesMisplacedKeys(t *testing.T) {
	path, stateDir := newCodexConfigFixture(t, readTestdata(t, "config.toml"))
	managed := codexManaged(t)

	require.NoError(t, CodexConfig(path, managed, codexOpts(stateDir)))

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, wrappedBlock(t, managed)+"\n"+readTestdata(t, "config.stripped.toml"), string(got))
	assert.True(t, strings.HasPrefix(string(got), managedblock.BeginMarker+"\n"))

	var v map[string]any
	require.NoError(t, toml.Unmarshal(got, &v))
	assert.Equal(t, "workspace-write", v["sandbox_mode"])
	assert.Equal(t, "on-request", v["approval_policy"])
	assert.Equal(t, "migration-pilot", v["default_permissions"])
	plugins, ok := v["plugins"].(map[string]any)
	require.True(t, ok)
	warp, ok := plugins["warp@codex-warp"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, map[string]any{"enabled": true, "approvals_reviewer": "user"}, warp)
	assert.NotContains(t, string(got), "[permissions.migration-pilot")
	block, _, _ := strings.Cut(string(got), managedblock.EndMarker)
	assert.Contains(t, block, "\nsandbox_mode = \"workspace-write\"\n")
}

// TestCodexConfig_KeepsTrustMcpMarketplacesHooksState checks that the
// project trust, MCP server, marketplace and hooks.state tables, and
// the other tables the sync does not own, are byte-identical after.
func TestCodexConfig_KeepsTrustMcpMarketplacesHooksState(t *testing.T) {
	before := readTestdata(t, "config.toml")
	path, stateDir := newCodexConfigFixture(t, before)

	require.NoError(t, CodexConfig(path, codexManaged(t), codexOpts(stateDir)))

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	headers := []string{
		`[projects."/Users/example"]`,
		`[projects."/Users/example/Dev/repos/example"]`,
		`[mcp_servers.example]`,
		`[mcp_servers.other]`,
		`[marketplaces.codex-warp]`,
		`[marketplaces.example-skills]`,
		`[hooks.state]`,
		`[hooks.state."warp@codex-warp:hooks/hooks.json:session_start:0:0"]`,
		`[hooks.state."/Users/example/.codex/hooks.json:pre_tool_use:0:0"]`,
		`[agents]`,
		`[plugins."example@example-skills"]`,
		`[notice]`,
		`[tui]`,
	}
	for _, h := range headers {
		want := tomlSection(before, h)
		require.NotEmpty(t, want, h)
		assert.Equal(t, want, tomlSection(string(got), h), h)
	}
	// The last table loses nothing but the blank line before the
	// removed pilot tables.
	assert.Equal(t, "[features]\nhooks = true\n", tomlSection(string(got), "[features]"))
}

// TestCodexConfig_KeepsMcpCredentialLines puts a sentinel token
// variable and an Authorization header in an MCP table, next to every
// kind of removal, and checks both lines are byte-identical and in
// place after a run.
func TestCodexConfig_KeepsMcpCredentialLines(t *testing.T) {
	body := "approval_policy = \"never\"\n\n" +
		"[mcp_servers.example]\n" +
		"url = \"https://example.invalid/mcp\"\n" +
		"bearer_token_env_var = \"EXAMPLE\"\n" +
		"headers = { Authorization = \"Bearer ***\" }\n" +
		"approval_policy = \"never\"\n" +
		"sandbox_mode = \"read-only\"\n" +
		"\n" +
		"[permissions.migration-pilot]\n" +
		"extends = \":workspace\"\n" +
		"\n" +
		"[mcp_servers.example.env]\n" +
		"EXAMPLE = \"placeholder\"\n" +
		"\n" +
		"[plugins.\"warp@codex-warp\"]\n" +
		"sandbox_mode = \"workspace-write\"\n"
	path, stateDir := newCodexConfigFixture(t, body)
	before := tomlSection(body, "[mcp_servers.example]")
	beforeEnv := tomlSection(body, "[mcp_servers.example.env]")

	require.NoError(t, CodexConfig(path, codexManaged(t), codexOpts(stateDir)))

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, before, tomlSection(string(got), "[mcp_servers.example]"))
	assert.Equal(t, beforeEnv, tomlSection(string(got), "[mcp_servers.example.env]"))
	assert.Equal(t, 1, strings.Count(string(got), "\nbearer_token_env_var = \"EXAMPLE\"\n"))
	assert.Equal(t, 1, strings.Count(string(got), "\nheaders = { Authorization = \"Bearer ***\" }\n"))
	assert.NotContains(t, string(got), "[permissions.migration-pilot]")
	assert.Equal(t, "[plugins.\"warp@codex-warp\"]\n", tomlSection(string(got), "[plugins.\"warp@codex-warp\"]"))
}

// TestCodexConfig_Idempotent checks that a second run writes nothing,
// keeps the mtime and takes no second backup.
func TestCodexConfig_Idempotent(t *testing.T) {
	path, stateDir := newCodexConfigFixture(t, readTestdata(t, "config.toml"))
	managed := codexManaged(t)
	require.NoError(t, CodexConfig(path, managed, codexOpts(stateDir)))
	first, err := os.ReadFile(path)
	require.NoError(t, err)
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	require.NoError(t, os.Chtimes(path, past, past))

	require.NoError(t, CodexConfig(path, managed, codexOpts(stateDir)))

	second, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(first), string(second))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.True(t, info.ModTime().Equal(past), "mtime preserved")
	backups, err := filepath.Glob(filepath.Join(stateDir, "backup", "config.toml.*.bkp"))
	require.NoError(t, err)
	assert.Len(t, backups, 1)
}

// TestCodexConfig_ParsesAsToml checks the result with go-toml, and
// with the codex binary when it is installed. codex runs with HOME and
// CODEX_HOME set to the temp dir, so it never reads the real ~/.codex.
func TestCodexConfig_ParsesAsToml(t *testing.T) {
	path, stateDir := newCodexConfigFixture(t, readTestdata(t, "config.toml"))
	require.NoError(t, CodexConfig(path, codexManaged(t), codexOpts(stateDir)))
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	var v map[string]any
	require.NoError(t, toml.Unmarshal(got, &v))

	if err := exec.CommandContext(t.Context(), "codex", "--version").Run(); err != nil {
		t.Skip("codex is not installed")
	}
	codexHome := filepath.Dir(path)
	cmd := exec.CommandContext(t.Context(), "codex", "features", "list")
	cmd.Env = append(os.Environ(), "HOME="+filepath.Dir(codexHome), "CODEX_HOME="+codexHome)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "codex rejected the fixture result:\n%s", out)
}

// TestCodexConfig_BackupIsPrivate checks that the first run backs up
// the whole original to a 0600 file in a 0700 dir, and tightens a
// backup dir that already exists with a looser mode.
func TestCodexConfig_BackupIsPrivate(t *testing.T) {
	original := readTestdata(t, "config.toml")
	path, stateDir := newCodexConfigFixture(t, original)
	require.NoError(t, os.Mkdir(filepath.Join(stateDir, "backup"), 0o755))

	require.NoError(t, CodexConfig(path, codexManaged(t), codexOpts(stateDir)))

	backups, err := filepath.Glob(filepath.Join(stateDir, "backup", "config.toml.*.bkp"))
	require.NoError(t, err)
	require.Len(t, backups, 1)
	assert.Regexp(t, `config\.toml\.\d{14}\.bkp$`, backups[0])
	assertFile(t, backups[0], original)
	info, err := os.Stat(backups[0])
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	info, err = os.Stat(filepath.Dir(backups[0]))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
}

// TestSyncStateDir_IsGitignored checks that the backup path is ignored
// by the repo's .gitignore, since the backup can hold MCP credentials
// and a later "git add -A" must not commit it.
func TestSyncStateDir_IsGitignored(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	require.NoError(t, err)
	cmd := exec.CommandContext(t.Context(), "git", "check-ignore", "-q", "--no-index",
		"shared_config/.sync-state/codex/backup/config.toml.20260101000000.bkp")
	cmd.Dir = root
	require.NoError(t, cmd.Run(), "shared_config/.sync-state/ must be gitignored")
}

// TestCodexConfig_DryRunOnFixture is the dry run of the fixture: the
// file and state dir are untouched, and the diff removes only the
// expected lines and adds only the managed block.
func TestCodexConfig_DryRunOnFixture(t *testing.T) {
	original := readTestdata(t, "config.toml")
	path, stateDir := newCodexConfigFixture(t, original)
	managed := codexManaged(t)
	var buf bytes.Buffer
	opts := UpsertOpts{Reporter: dryrun.NewReporter(&buf), StateDir: stateDir, DryRun: true}

	require.NoError(t, CodexConfig(path, managed, opts))

	assertFile(t, path, original)
	_, err := os.Stat(filepath.Join(stateDir, "backup"))
	assert.True(t, os.IsNotExist(err), "no backup in dry-run")

	removable := map[string]bool{
		`default_permissions = "migration-pilot"`:                     true,
		`approval_policy = "on-request"`:                              true,
		`sandbox_mode = "workspace-write"`:                            true,
		`[permissions.migration-pilot]`:                               true,
		`extends = ":workspace"`:                                      true,
		`[permissions.migration-pilot.filesystem]`:                    true,
		`glob_scan_max_depth = 12`:                                    true,
		`"~/.ssh" = "deny"`:                                           true,
		`[permissions.migration-pilot.filesystem.":workspace_roots"]`: true,
		`".env" = "deny"`:                                             true,
		`[permissions.migration-pilot.network]`:                       true,
		`enabled = false`:                                             true,
		``:                                                            true,
	}
	addable := map[string]bool{"": true}
	for line := range strings.SplitSeq(wrappedBlock(t, managed), "\n") {
		addable[line] = true
	}
	diff := buf.String()
	require.Contains(t, diff, "@@")
	var removed, added int
	for line := range strings.SplitSeq(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "---"), strings.HasPrefix(line, "+++"):
		case strings.HasPrefix(line, "-"):
			removed++
			assert.True(t, removable[line[1:]], "unexpected removal %q", line)
		case strings.HasPrefix(line, "+"):
			added++
			assert.True(t, addable[line[1:]], "unexpected addition %q", line)
		}
	}
	assert.Positive(t, removed)
	assert.Positive(t, added)
}

// TestCodexConfig_FreshFile checks that a missing config.toml gets the
// block alone, private, with no backup.
func TestCodexConfig_FreshFile(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, ".codex", "config.toml")
	stateDir := filepath.Join(tmp, "state")
	managed := codexManaged(t)

	require.NoError(t, CodexConfig(path, managed, codexOpts(stateDir)))

	assertFile(t, path, wrappedBlock(t, managed))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	_, err = os.Stat(stateDir)
	assert.True(t, os.IsNotExist(err))
}

// TestCodexConfig_RefusesConflicts checks the cases CodexConfig will
// not repair. Each leaves the file as it was, and no error quotes a
// line of the file.
func TestCodexConfig_RefusesConflicts(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "permissions table",
			body: "[permissions]\nsecret_profile = \"EXAMPLE-VALUE\"\n",
			want: "line 1: a [permissions] table conflicts",
		},
		{
			name: "block below a header",
			body: "[tui]\nx = \"EXAMPLE-VALUE\"\n" + managedblock.BeginMarker + "\na = 1\n" + managedblock.EndMarker + "\n",
			want: "line 3: the managed block sits below a table header",
		},
		{
			name: "unclosed value",
			body: "x = [\n\"EXAMPLE-VALUE\",\n",
			want: "a value is not closed",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path, stateDir := newCodexConfigFixture(t, tc.body)
			err := CodexConfig(path, codexManaged(t), codexOpts(stateDir))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
			assert.NotContains(t, err.Error(), "EXAMPLE-VALUE")
			assertFile(t, path, tc.body)
		})
	}
}

// TestCodexConfig_MultilineValuesAreNotHeaders checks that a line
// starting with "[" inside a multi-line string or array is part of the
// value, not a table header, and survives.
func TestCodexConfig_MultilineValuesAreNotHeaders(t *testing.T) {
	body := "notes = \"\"\"\n[permissions.migration-pilot]\nsandbox_mode = 1\n\"\"\"\n" +
		"matrix = [\n  [1, 2],\n  [3, 4],\n]\n" +
		"lit = '''\n[permissions.migration-pilot.network]\n'''\n" +
		"\n[tui]\nx = 1 # [not a header]\n"
	path, stateDir := newCodexConfigFixture(t, body)
	managed := codexManaged(t)

	require.NoError(t, CodexConfig(path, managed, codexOpts(stateDir)))

	assertFile(t, path, wrappedBlock(t, managed)+"\n"+body)
}
