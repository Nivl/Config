package sync

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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
// and returns its path.
func newCodexConfigFixture(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "home", ".codex", "config.toml")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return path
}

// codexOpts returns non-dry-run options with a null reporter.
func codexOpts() UpsertOpts {
	return UpsertOpts{Reporter: dryrun.NewNullReporter(), Out: nil, DryRun: false}
}

// configBackups returns the backups beside path.
func configBackups(t *testing.T, path string) []string {
	t.Helper()
	backups, err := filepath.Glob(path + ".*.bkp")
	require.NoError(t, err)
	return backups
}

// wrappedBlock returns the managed block as managedblock writes it.
func wrappedBlock(t *testing.T, managed []byte) string {
	t.Helper()
	block, err := managedblock.ComputeNextNotice("", strings.TrimRight(string(managed), "\n"), nil, "x", managedblock.PositionTop, CodexConfigNotice)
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
	path := newCodexConfigFixture(t, readTestdata(t, "config.toml"))
	managed := codexManaged(t)

	require.NoError(t, CodexConfig(path, managed, codexOpts()))

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, wrappedBlock(t, managed)+"\n"+readTestdata(t, "config.stripped.toml"), string(got))
	assert.True(t, strings.HasPrefix(string(got), managedblock.BeginMarker+"\n"+
		"# Do not edit this block by hand. It is rewritten by `melvin-config agents sync --agent codex`.\n"))
	assert.NotContains(t, string(got), "melvin-config setup")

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
	path := newCodexConfigFixture(t, before)

	require.NoError(t, CodexConfig(path, codexManaged(t), codexOpts()))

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
	path := newCodexConfigFixture(t, body)
	before := tomlSection(body, "[mcp_servers.example]")
	beforeEnv := tomlSection(body, "[mcp_servers.example.env]")

	require.NoError(t, CodexConfig(path, codexManaged(t), codexOpts()))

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
	path := newCodexConfigFixture(t, readTestdata(t, "config.toml"))
	managed := codexManaged(t)
	require.NoError(t, CodexConfig(path, managed, codexOpts()))
	first, err := os.ReadFile(path)
	require.NoError(t, err)
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	require.NoError(t, os.Chtimes(path, past, past))

	require.NoError(t, CodexConfig(path, managed, codexOpts()))

	second, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(first), string(second))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.True(t, info.ModTime().Equal(past), "mtime preserved")
	assert.Len(t, configBackups(t, path), 1)
}

// TestCodexConfig_ParsesAsToml checks the result with go-toml, and
// with the codex binary when it is installed. codex runs with HOME and
// CODEX_HOME set to the temp dir, so it never reads the real ~/.codex.
func TestCodexConfig_ParsesAsToml(t *testing.T) {
	path := newCodexConfigFixture(t, readTestdata(t, "config.toml"))
	require.NoError(t, CodexConfig(path, codexManaged(t), codexOpts()))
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
// the whole original beside it, to a 0600 file.
func TestCodexConfig_BackupIsPrivate(t *testing.T) {
	original := readTestdata(t, "config.toml")
	path := newCodexConfigFixture(t, original)

	require.NoError(t, CodexConfig(path, codexManaged(t), codexOpts()))

	backups := configBackups(t, path)
	require.Len(t, backups, 1)
	assert.Equal(t, filepath.Dir(path), filepath.Dir(backups[0]))
	assert.Regexp(t, `/config\.toml\.\d{14}\.bkp$`, backups[0])
	assertFile(t, backups[0], original)
	info, err := os.Stat(backups[0])
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

// TestBackupConfig_NeverReplaces checks that backups in the same
// second take -1, -2 suffixes and leave the earlier ones alone.
func TestBackupConfig_NeverReplaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	for i, body := range []string{"a\n", "b\n", "c\n"} {
		dest, err := backupConfig(path, []byte(body), now)
		require.NoError(t, err)
		want := path + ".20261216100000.bkp"
		if i > 0 {
			want = path + ".20261216100000-" + strconv.Itoa(i) + ".bkp"
		}
		assert.Equal(t, want, dest)
	}
	assertFile(t, path+".20261216100000.bkp", "a\n")
	assertFile(t, path+".20261216100000-2.bkp", "c\n")
}

// TestSyncStateDir_IsGitignored checks that the sync state dirs are
// ignored by the repo's .gitignore, so a later "git add -A" does not
// commit a target's state or its linked-dir backups.
func TestSyncStateDir_IsGitignored(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	require.NoError(t, err)
	cmd := exec.CommandContext(t.Context(), "git", "check-ignore", "-q", "--no-index",
		"shared_config/.sync-state/codex/last-sync-commit")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "shared_config/.sync-state/ must be gitignored: %s", out)
}

// TestCodexConfig_DryRunOnFixture is the dry run of the fixture: the
// file and state dir are untouched, and the diff removes only the
// expected lines and adds only the managed block.
func TestCodexConfig_DryRunOnFixture(t *testing.T) {
	original := readTestdata(t, "config.toml")
	path := newCodexConfigFixture(t, original)
	managed := codexManaged(t)
	var buf bytes.Buffer
	opts := UpsertOpts{Reporter: dryrun.NewReporter(&buf), Out: nil, DryRun: true}

	require.NoError(t, CodexConfig(path, managed, opts))

	assertFile(t, path, original)
	assert.Empty(t, configBackups(t, path), "no backup in dry-run")

	// Outside the fence the reporter sees key names with masked values.
	removable := map[string]bool{
		`default_permissions = ***`:                true,
		`approval_policy = ***`:                    true,
		`sandbox_mode = ***`:                       true,
		`[permissions.migration-pilot]`:            true,
		`extends = ***`:                            true,
		`[permissions.migration-pilot.filesystem]`: true,
		`glob_scan_max_depth = ***`:                true,
		`"~/.ssh" = ***`:                           true,
		`[permissions.migration-pilot.filesystem.":workspace_roots"]`: true,
		`".env" = ***`:                          true,
		`[permissions.migration-pilot.network]`: true,
		`enabled = ***`:                         true,
		``:                                      true,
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
	path := filepath.Join(t.TempDir(), ".codex", "config.toml")
	managed := codexManaged(t)

	require.NoError(t, CodexConfig(path, managed, codexOpts()))

	assertFile(t, path, wrappedBlock(t, managed))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	assert.Empty(t, configBackups(t, path))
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
			path := newCodexConfigFixture(t, tc.body)
			err := CodexConfig(path, codexManaged(t), codexOpts())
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
	path := newCodexConfigFixture(t, body)
	managed := codexManaged(t)

	require.NoError(t, CodexConfig(path, managed, codexOpts()))

	assertFile(t, path, wrappedBlock(t, managed)+"\n"+body)
}

// TestCodexConfig_PilotSpanStopsAtMcpTable is the review probe: an MCP
// table between two pilot tables. The second pilot table's removal
// must start at its own header and leave the MCP table whole.
func TestCodexConfig_PilotSpanStopsAtMcpTable(t *testing.T) {
	body := "[permissions.migration-pilot]\na = 1\n\n[mcp_servers.s]\ntoken_env = \"EXAMPLE\"\n\n[permissions.migration-pilot.fs]\nb = 2\n"
	path := newCodexConfigFixture(t, body)
	managed := codexManaged(t)

	require.NoError(t, CodexConfig(path, managed, codexOpts()))

	assertFile(t, path, wrappedBlock(t, managed)+"\n[mcp_servers.s]\ntoken_env = \"EXAMPLE\"\n")
}

// TestCodexConfig_McpBetweenPilotAndWarp puts an MCP table between a
// pilot table and the warp table, with a pilot table after both. Only
// the pilot tables and the warp key go.
func TestCodexConfig_McpBetweenPilotAndWarp(t *testing.T) {
	mcp := "[mcp_servers.s]\nurl = \"https://example.invalid/mcp\"\nbearer_token_env_var = \"EXAMPLE\"\n"
	body := "[permissions.migration-pilot]\na = 1\n\n" + mcp +
		"\n[plugins.\"warp@codex-warp\"]\nenabled = true\nsandbox_mode = \"workspace-write\"\n" +
		"\n[permissions.migration-pilot.network]\nenabled = false\n"
	path := newCodexConfigFixture(t, body)
	managed := codexManaged(t)

	require.NoError(t, CodexConfig(path, managed, codexOpts()))

	assertFile(t, path, wrappedBlock(t, managed)+"\n"+mcp+"\n[plugins.\"warp@codex-warp\"]\nenabled = true\n")
}

// TestCheckMcpUnchanged_Refuses checks the last guard before a write.
// A result whose MCP lines differ is refused, with no line text in the
// error, and a blank-line move is not a difference.
func TestCheckMcpUnchanged_Refuses(t *testing.T) {
	before := "mcp_servers.r.url = \"EXAMPLE-ROOT\"\n\n[mcp_servers.s]\ntoken_env = \"EXAMPLE\"\n\n[tui]\n"
	err := checkMcpUnchanged(before, "mcp_servers.r.url = \"EXAMPLE-ROOT\"\n[mcp_servers.s]\ntoken_env = \"OTHER\"\n", "config.toml")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "EXAMPLE")
	assert.NotContains(t, err.Error(), "OTHER")
	require.Error(t, checkMcpUnchanged(before, "[mcp_servers.s]\ntoken_env = \"EXAMPLE\"\n", "config.toml"), "a dropped root mcp key")
	assert.NoError(t, checkMcpUnchanged(before, "mcp_servers.r.url = \"EXAMPLE-ROOT\"\n[mcp_servers.s]\ntoken_env = \"EXAMPLE\"\n[tui]\n", "config.toml"))
}

// TestCodexConfig_MovesForeignFencedKey checks that a key Codex wrote
// inside the fence, which the payload does not set, lands just below
// the end marker with its bytes kept. The stderr line names the key,
// not its value, and the original is backed up first.
func TestCodexConfig_MovesForeignFencedKey(t *testing.T) {
	managed := codexManaged(t)
	block := wrappedBlock(t, managed)
	foreign := "model = \"value-codex-wrote\"\n"
	withForeign := strings.Replace(block, managedblock.EndMarker, strings.TrimSuffix(foreign, "\n")+"\n"+managedblock.EndMarker, 1)
	body := withForeign + "\n[tui]\nx = 1\n"
	path := newCodexConfigFixture(t, body)
	var out bytes.Buffer
	opts := codexOpts()
	opts.Out = &out

	require.NoError(t, CodexConfig(path, managed, opts))

	assertFile(t, path, block+foreign+"\n[tui]\nx = 1\n")
	assert.Equal(t, "codex: moved model out of the managed block in "+path+", since the generated config does not set it\n", out.String())
	assert.NotContains(t, out.String(), "value-codex-wrote")
	backups := configBackups(t, path)
	require.Len(t, backups, 1)
	assertFile(t, backups[0], body)

	out.Reset()
	require.NoError(t, CodexConfig(path, managed, opts))
	assert.Empty(t, out.String(), "the moved key stays put on a rerun")
}

// TestCodexConfig_DryRunMasksMcp makes a change right next to MCP
// lines, so they show as diff context, and checks no MCP value, comment
// or root dotted mcp value reaches the reporter's output.
func TestCodexConfig_DryRunMasksMcp(t *testing.T) {
	body := "mcp_servers.r.token = \"SENTINEL-ROOT\"\n" +
		"approval_policy = \"never\"\n" +
		"[mcp_servers.s] # SENTINEL-HDR\n" +
		"url = \"https://SENTINEL-URL.invalid\"\n" +
		"headers = { Authorization = \"Bearer SENTINEL-TOKEN\" }\n" +
		"args = [\n  \"SENTINEL-ARG\",\n]\n" +
		"# SENTINEL-COMMENT\n" +
		"[[mcp_servers.s.tools]] # SENTINEL-AOT\n" +
		"name = \"SENTINEL-TOOL\"\n" +
		"[plugins.\"warp@codex-warp\"]\n" +
		"sandbox_mode = \"workspace-write\"\n"
	path := newCodexConfigFixture(t, body)
	var buf bytes.Buffer
	opts := UpsertOpts{Reporter: dryrun.NewReporter(&buf), Out: nil, DryRun: true}

	require.NoError(t, CodexConfig(path, codexManaged(t), opts))

	diff := buf.String()
	assert.NotContains(t, diff, "SENTINEL")
	assert.Contains(t, diff, " [mcp_servers.s] # ***\n")
	assert.Contains(t, diff, " [[mcp_servers.s.tools]] # ***\n")
	assert.Contains(t, diff, " name = ***\n")
	assert.Contains(t, diff, " headers = ***\n")
	assert.Contains(t, diff, " mcp_servers.r.token = ***\n")
	assert.Contains(t, diff, "-sandbox_mode = ***\n")
	assertFile(t, path, body)
}

// TestCodexConfig_ReporterMasksEveryUnmanagedValue seeds a placeholder
// credential in non-MCP lines outside the fence, in a comment, and in a
// foreign key inside the fence. Each sits next to a line the sync
// changes, so it is in the diff context. The placeholder must not reach
// the reporter, the diff the dry-run reporter prints from it, or Out, in
// a dry run or a real run, while the payload's own keys stay readable.
func TestCodexConfig_ReporterMasksEveryUnmanagedValue(t *testing.T) {
	const secret = "sk-test-PLACEHOLDER"
	managed := codexManaged(t)
	block := wrappedBlock(t, managed)
	fenced := strings.Replace(block, managedblock.EndMarker, "api_key = \""+secret+"\"\n"+managedblock.EndMarker, 1)
	body := fenced + "\n" +
		"# token " + secret + "\n" +
		"sandbox_mode = \"workspace-write\"\n" +
		"[model_providers.x]\n" +
		"http_headers = { Authorization = \"Bearer " + secret + "\" }\n" +
		"[shell_environment_policy.set]\n" +
		"TOKEN = \"\"\"\n" + secret + "\n\"\"\"\n"
	for _, dryRun := range []bool{true, false} {
		t.Run("dry run "+strconv.FormatBool(dryRun), func(t *testing.T) {
			path := newCodexConfigFixture(t, body)
			var printed, out bytes.Buffer
			rec := &fakeReporter{Reporter: dryrun.NewNullReporter(), fileChangeCalls: nil, symlinkCalls: nil}
			opts := UpsertOpts{Reporter: rec, Out: &out, DryRun: dryRun}

			require.NoError(t, CodexConfig(path, managed, opts))

			require.Len(t, rec.fileChangeCalls, 1)
			c := rec.fileChangeCalls[0]
			assert.NotContains(t, string(c.before), secret)
			assert.NotContains(t, string(c.after), secret)
			assert.Contains(t, string(c.before), "http_headers = ***\n")
			assert.Contains(t, string(c.before), "sandbox_mode = ***\n")
			assert.Contains(t, string(c.after), managedblock.BeginMarker+"\n")
			assert.Contains(t, string(c.after), strings.SplitN(string(managed), "\n", 2)[0]+"\n",
				"a key the payload sets stays readable")
			dryrun.NewReporter(&printed).FileChange(c.target, c.before, c.after, c.summary)
			assert.Contains(t, printed.String(), "@@")
			assert.NotContains(t, printed.String(), secret)
			assert.NotContains(t, out.String(), secret)
		})
	}
}

// TestCodexConfig_RemovesDottedWarpKeys checks the two dotted
// spellings of the misplaced warp keys. They are removed like the
// table form, and the plugin's other keys stay.
func TestCodexConfig_RemovesDottedWarpKeys(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "top level",
			body: "plugins.\"warp@codex-warp\".sandbox_mode = \"workspace-write\"\nplugins.\"warp@codex-warp\".enabled = true\n",
			want: "plugins.\"warp@codex-warp\".enabled = true\n",
		},
		{
			name: "under plugins",
			body: "[plugins]\n\"warp@codex-warp\".approval_policy = \"on-request\"\n\"warp@codex-warp\".enabled = true\n",
			want: "[plugins]\n\"warp@codex-warp\".enabled = true\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := newCodexConfigFixture(t, tc.body)
			managed := codexManaged(t)
			require.NoError(t, CodexConfig(path, managed, codexOpts()))
			assertFile(t, path, wrappedBlock(t, managed)+"\n"+tc.want)
		})
	}
}

// TestDottedName checks that a moved key is named as TOML writes it.
func TestDottedName(t *testing.T) {
	assert.Equal(t, `plugins."warp@codex-warp".enabled`, dottedName([]string{"plugins", "warp@codex-warp", "enabled"}))
	assert.Equal(t, `a."".b-c_1`, dottedName([]string{"a", "", "b-c_1"}))
}

// TestCodexConfig_DropsConflictingFencedKeys checks that a foreign key
// in the fence that a strip rule matches is not moved out. It goes with
// the block rewrite and is reported as removed, by name only, while a
// plain foreign key is still moved.
func TestCodexConfig_DropsConflictingFencedKeys(t *testing.T) {
	managed := codexManaged(t)
	block := wrappedBlock(t, managed)
	extra := "permissions.migration-pilot.zzz = \"value-one\"\nsandbox_mode.x = \"value-two\"\nmodel = \"value-three\"\n"
	body := strings.Replace(block, managedblock.EndMarker, strings.TrimSuffix(extra, "\n")+"\n"+managedblock.EndMarker, 1) + "\n[tui]\nx = 1\n"
	path := newCodexConfigFixture(t, body)
	var out bytes.Buffer
	opts := codexOpts()
	opts.Out = &out

	require.NoError(t, CodexConfig(path, managed, opts))

	assertFile(t, path, block+"model = \"value-three\"\n\n[tui]\nx = 1\n")
	assert.Equal(t,
		"codex: moved model out of the managed block in "+path+", since the generated config does not set it\n"+
			"codex: removed permissions.migration-pilot.zzz from the managed block in "+path+", since it conflicts with the generated config\n"+
			"codex: removed sandbox_mode.x from the managed block in "+path+", since it conflicts with the generated config\n",
		out.String())
	assert.NotContains(t, out.String(), "value-")
}

// TestCodexConfig_QuotedMcpHeaderKeyWithHash checks a quoted table key
// holding a "#". The mask must keep the key and mask only the real
// comment, and CodexConfig must keep the table's lines byte for byte.
func TestCodexConfig_QuotedMcpHeaderKeyWithHash(t *testing.T) {
	table := "[mcp_servers.\"a#b\"] # c\nurl = \"https://example.invalid/mcp\"\n"
	assert.Equal(t, "[mcp_servers.\"a#b\"] # ***\nurl = ***\n", maskConfig(table, nil))

	body := "[permissions.migration-pilot]\na = 1\n\n" + table
	path := newCodexConfigFixture(t, body)
	managed := codexManaged(t)

	require.NoError(t, CodexConfig(path, managed, codexOpts()))

	assertFile(t, path, wrappedBlock(t, managed)+"\n"+table)
}

// TestCodexConfig_ReplacesOldNotice checks that a block written with
// the setup notice gets the Codex notice on the next sync, and that the
// old notice line is not kept or moved out of the fence.
func TestCodexConfig_ReplacesOldNotice(t *testing.T) {
	managed := codexManaged(t)
	old, err := managedblock.ComputeNextAt("", strings.TrimRight(string(managed), "\n"), nil, "x", managedblock.PositionTop)
	require.NoError(t, err)
	path := newCodexConfigFixture(t, old+"\nmodel = \"example-model\"\n")

	require.NoError(t, CodexConfig(path, managed, codexOpts()))

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, wrappedBlock(t, managed)+"\nmodel = \"example-model\"\n", string(got))
	assert.NotContains(t, string(got), "melvin-config setup")
}
