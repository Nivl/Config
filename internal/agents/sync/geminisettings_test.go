package sync

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/dryrun"
)

// geminiSettingsHead is everything before permissions.allow's array in
// the fixture settings.json. The keys and their order follow the real
// file's top-level keys. Every value is a placeholder.
const geminiSettingsHead = `{
  "agentMode": "example-mode",
  "enableTerminalSandbox": true,
  "gcp": {
    "project": "example-project"
  },
  "model": {
    "name": "example-model"
  },
  "permissions": {
    "allow": `

// geminiSettingsTail is everything after permissions.allow's array in
// the fixture.
const geminiSettingsTail = `
  },
  "toolPermission": "example",
  "trustedWorkspaces": [
    "/Users/example/dev/repo-a",
    "/Users/example/dev/repo-b"
  ]
}
`

// geminiSettings returns the fixture with allow written as its array,
// one entry per line at the file's own indent.
func geminiSettings(allow ...string) string {
	var b bytes.Buffer
	if err := writeJSON(&b, anyList(allow), "    "); err != nil {
		panic(err)
	}
	return geminiSettingsHead + b.String() + geminiSettingsTail
}

// TestMergeGeminiPermissions_KeepsUserEntries checks that an entry the
// user added, which no managed list names, survives the merge.
func TestMergeGeminiPermissions_KeepsUserEntries(t *testing.T) {
	existing := geminiSettings("write_file(/Users/melvin/.rush)")

	got, err := MergeGeminiPermissions([]byte(existing), []string{"command(git status)"}, nil)

	require.NoError(t, err)
	assert.Equal(t, geminiSettings("command(git status)", "write_file(/Users/melvin/.rush)"), string(got))
}

// TestMergeGeminiPermissions_DropsRemovedManaged checks that an entry
// the last sync wrote and the generator no longer produces is dropped,
// while the user's entry and the new managed one are kept, sorted.
func TestMergeGeminiPermissions_DropsRemovedManaged(t *testing.T) {
	existing := geminiSettings("command(old)", "write_file(/Users/melvin/.rush)")

	got, err := MergeGeminiPermissions([]byte(existing), []string{"read_url(example.invalid)"}, []string{"command(old)"})

	require.NoError(t, err)
	assert.Equal(t, geminiSettings("read_url(example.invalid)", "write_file(/Users/melvin/.rush)"), string(got))
}

// TestMergeGeminiPermissions_KeepsTrustedWorkspacesAndModel checks
// that every byte outside the allow array is kept, so
// trustedWorkspaces, the model and the other keys keep their values
// and their order.
func TestMergeGeminiPermissions_KeepsTrustedWorkspacesAndModel(t *testing.T) {
	existing := geminiSettings("write_file(/Users/melvin/.rush)")

	got, err := MergeGeminiPermissions([]byte(existing), []string{"command(a)", "command(a)"}, nil)

	require.NoError(t, err)
	s := string(got)
	require.True(t, strings.HasPrefix(s, geminiSettingsHead), s)
	require.True(t, strings.HasSuffix(s, geminiSettingsTail), s)
	assert.Equal(t, "[\n      \"command(a)\",\n      \"write_file(/Users/melvin/.rush)\"\n    ]",
		strings.TrimSuffix(strings.TrimPrefix(s, geminiSettingsHead), geminiSettingsTail))
}

// TestMergeGeminiPermissions_NoChangeKeepsBytes checks that a list
// already right returns the input unchanged, odd spacing included.
func TestMergeGeminiPermissions_NoChangeKeepsBytes(t *testing.T) {
	existing := "{\"model\":\"m\",   \"permissions\": {\"allow\": [\"a\", \"b\"]}}"

	got, err := MergeGeminiPermissions([]byte(existing), []string{"b"}, []string{"b"})

	require.NoError(t, err)
	assert.Equal(t, existing, string(got))
}

// TestMergeGeminiPermissions_SplicesCompactFile checks a file with no
// newlines. Only the array changes.
func TestMergeGeminiPermissions_SplicesCompactFile(t *testing.T) {
	existing := `{"model":"m","permissions":{"deny":["x"],"allow":["user"]},"z":1}`

	got, err := MergeGeminiPermissions([]byte(existing), []string{"managed"}, nil)

	require.NoError(t, err)
	//nolint:testifylint // byte-exact: only the array may change
	assert.Equal(t, `{"model":"m","permissions":{"deny":["x"],"allow":[
  "managed",
  "user"
]},"z":1}`, string(got))
}

// TestMergeGeminiPermissions_AddsMissingKeys checks that a file with
// no permissions key gets one at the end, with every other key kept in
// order, and that an empty result leaves the file alone.
func TestMergeGeminiPermissions_AddsMissingKeys(t *testing.T) {
	existing := "{\n  \"model\": \"m\",\n  \"trustedWorkspaces\": [\"/w\"]\n}\n"

	got, err := MergeGeminiPermissions([]byte(existing), []string{"command(a)"}, nil)
	require.NoError(t, err)
	assert.Equal(t, "{\n  \"model\": \"m\",\n  \"trustedWorkspaces\": [\n    \"/w\"\n  ],\n  \"permissions\": {\n    \"allow\": [\n      \"command(a)\"\n    ]\n  }\n}\n", string(got)) //nolint:testifylint // byte-exact: key order and layout are the point

	got, err = MergeGeminiPermissions([]byte(existing), nil, []string{"gone"})
	require.NoError(t, err)
	assert.Equal(t, existing, string(got))

	got, err = MergeGeminiPermissions(nil, []string{"command(a)"}, nil)
	require.NoError(t, err)
	assert.Equal(t, "{\n  \"permissions\": {\n    \"allow\": [\n      \"command(a)\"\n    ]\n  }\n}\n", string(got)) //nolint:testifylint // byte-exact: key order and layout are the point
}

// TestMergeGeminiPermissions_RejectsBadShapes checks the shapes the
// merge refuses rather than guesses at.
func TestMergeGeminiPermissions_RejectsBadShapes(t *testing.T) {
	for _, body := range []string{
		`[]`,
		`{"permissions": []}`,
		`{"permissions": {"allow": "x"}}`,
		`{"permissions": {"allow": [1]}}`,
		`{"permissions": {}, "permissions": {}}`,
		`{"permissions": {"allow": [], "allow": []}}`,
		`{"permissions": {"allow": []}} x`,
	} {
		_, err := MergeGeminiPermissions([]byte(body), []string{"a"}, nil)
		require.Error(t, err, body)
	}
}

// newGeminiSettingsFixture writes body as a temp settings.json, mode
// 0600 with a fixed mtime, and returns its path and a state dir.
func newGeminiSettingsFixture(t *testing.T, body string) (path, stateDir string) {
	t.Helper()
	tmp := t.TempDir()
	path = filepath.Join(tmp, "home", ".gemini", "antigravity-cli", "settings.json")
	writeProtected(t, path, body)
	return path, filepath.Join(tmp, "config", "shared_config", ".sync-state", "gemini")
}

// managedSettings returns a settings.managed.json body allowing allow.
func managedSettings(allow ...string) []byte {
	var b bytes.Buffer
	if err := writeJSON(&b, anyList(allow), "    "); err != nil {
		panic(err)
	}
	return []byte("{\n  \"permissions\": {\n    \"allow\": " + b.String() + "\n  }\n}\n")
}

// TestGeminiSettings_FirstThenSecondSync runs a first sync with no
// state file, which keeps every existing entry and records the managed
// list, then a second with a changed managed list, which drops the
// entry the first one wrote. Each write is backed up beside the
// settings file, mode 0600, and nothing goes to the state dir's backup.
func TestGeminiSettings_FirstThenSecondSync(t *testing.T) {
	original := geminiSettings("command(a)", "write_file(/Users/melvin/.rush)")
	path, stateDir := newGeminiSettingsFixture(t, original)

	require.NoError(t, GeminiSettings(path, managedSettings("command(b)", "command(a)"), stateDir, codexOpts()))

	assertFile(t, path, geminiSettings("command(a)", "command(b)", "write_file(/Users/melvin/.rush)"))
	assertFile(t, filepath.Join(stateDir, GeminiManagedPermissionsFile), "[\n  \"command(a)\",\n  \"command(b)\"\n]\n")
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	backups := configBackups(t, path)
	require.Len(t, backups, 1)
	assertFile(t, backups[0], original)
	info, err = os.Stat(backups[0])
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	_, err = os.Stat(filepath.Join(stateDir, "backup"))
	assert.True(t, os.IsNotExist(err), "no backup in the state dir")

	require.NoError(t, GeminiSettings(path, managedSettings("command(b)"), stateDir, codexOpts()))

	assertFile(t, path, geminiSettings("command(b)", "write_file(/Users/melvin/.rush)"))
	assertFile(t, filepath.Join(stateDir, GeminiManagedPermissionsFile), "[\n  \"command(b)\"\n]\n")
}

// TestGeminiSettings_IdempotentAndDryRun checks that a rerun with
// nothing to change writes nothing and makes no backup, and that a
// dry run reports the change and writes neither file.
func TestGeminiSettings_IdempotentAndDryRun(t *testing.T) {
	original := geminiSettings("command(a)")
	path, stateDir := newGeminiSettingsFixture(t, original)

	var report bytes.Buffer
	dry := UpsertOpts{Reporter: dryrun.NewReporter(&report), Out: nil, DryRun: true}
	require.NoError(t, GeminiSettings(path, managedSettings("command(b)"), stateDir, dry))
	assertUntouched(t, path, original)
	assert.Contains(t, report.String(), "+      \"command(b)\"")
	_, err := os.Stat(stateDir)
	assert.True(t, os.IsNotExist(err), "dry run creates no state dir")

	require.NoError(t, GeminiSettings(path, managedSettings(), stateDir, codexOpts()))
	assertUntouched(t, path, original)
	assertFile(t, filepath.Join(stateDir, GeminiManagedPermissionsFile), "[]\n")
	assert.Empty(t, configBackups(t, path), "nothing written, nothing backed up")

	prev := filepath.Join(stateDir, GeminiManagedPermissionsFile)
	stamp := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	require.NoError(t, os.Chtimes(prev, stamp, stamp))
	require.NoError(t, GeminiSettings(path, managedSettings(), stateDir, codexOpts()))
	info, err := os.Stat(prev)
	require.NoError(t, err)
	assert.True(t, info.ModTime().Equal(stamp), "an unchanged state file is not rewritten")
}

// TestGeminiSettings_MissingFile checks that a missing settings.json
// is created only when there is something to allow, mode 0600.
func TestGeminiSettings_MissingFile(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "home", ".gemini", "antigravity-cli", "settings.json")
	stateDir := filepath.Join(tmp, "state")

	require.NoError(t, GeminiSettings(path, managedSettings(), stateDir, codexOpts()))
	_, err := os.Stat(path)
	assert.True(t, os.IsNotExist(err))

	require.NoError(t, GeminiSettings(path, managedSettings("command(a)"), stateDir, codexOpts()))
	assertFile(t, path, "{\n  \"permissions\": {\n    \"allow\": [\n      \"command(a)\"\n    ]\n  }\n}\n")
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

// TestGeminiSettings_RefusesProtectedAndUnknown checks that a
// protected path is refused before it is read, and that a managed
// file with a key the merge does not handle is refused.
func TestGeminiSettings_RefusesProtectedAndUnknown(t *testing.T) {
	tmp := t.TempDir()
	tokens := filepath.Join(tmp, ".gemini", "antigravity-cli", "mcp_oauth_tokens.json")
	writeProtected(t, tokens, "not-a-real-token")
	err := GeminiSettings(tokens, managedSettings("a"), filepath.Join(tmp, "state"), codexOpts())
	require.ErrorIs(t, err, ErrProtectedPath)
	assertUntouched(t, tokens, "not-a-real-token")

	path, stateDir := newGeminiSettingsFixture(t, geminiSettings())
	for _, body := range []string{`{"model": "x"}`, `{"permissions": {"deny": []}}`, `{"permissions": []}`} {
		require.Error(t, GeminiSettings(path, []byte(body), stateDir, codexOpts()), body)
	}
	assertUntouched(t, path, geminiSettings())
}

// TestGeminiSettings_CommittedManagedFile runs the committed
// settings.managed.json through managedAllow, so a generator change
// to its shape fails here.
func TestGeminiSettings_CommittedManagedFile(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "shared_config", ".gemini", "settings.managed.json"))
	require.NoError(t, err)
	_, err = managedAllow(b)
	require.NoError(t, err)
}

// TestGeminiSettings_DryRunMasksTrustedWorkspacesAndGcp checks that a
// dry-run diff of settings.json shows *** for the trustedWorkspaces and
// gcp values, on the removed and the added side, while every other key
// and value stays visible. The file is one line, so the whole of it is
// in the changed lines.
func TestGeminiSettings_DryRunMasksTrustedWorkspacesAndGcp(t *testing.T) {
	original := `{"gcp":{"project":"SENTINEL-GCP"},"model":"visible-model","permissions":{"allow":["command(a)"]},"trustedWorkspaces":["/Users/SENTINEL-TW"]}` + "\n"
	path, stateDir := newGeminiSettingsFixture(t, original)

	var report bytes.Buffer
	dry := UpsertOpts{Reporter: dryrun.NewReporter(&report), Out: nil, DryRun: true}
	require.NoError(t, GeminiSettings(path, managedSettings("command(b)"), stateDir, dry))

	assertUntouched(t, path, original)
	got := report.String()
	assert.NotContains(t, got, "SENTINEL")
	assert.Contains(t, got, `-{"gcp":"***","model":"visible-model","permissions":{"allow":["command(a)"]},"trustedWorkspaces":"***"}`)
	assert.Contains(t, got, `"gcp":"***","model":"visible-model","permissions":{"allow":[`)
	assert.Contains(t, got, `"command(b)"`)
	assert.Contains(t, got, `"trustedWorkspaces":"***"}`)
}

// TestMaskGeminiSettings covers the masker's edge cases: an indented
// file keeps every byte outside the masked values, a nested key of the
// same name is left alone, and text that is not a JSON object is
// replaced whole.
func TestMaskGeminiSettings(t *testing.T) {
	in := "{\n  \"gcp\": {\n    \"project\": \"p\"\n  },\n  \"model\": {\"gcp\": \"nested\"},\n  \"trustedWorkspaces\": [\n    \"/a\"\n  ]\n}\n"
	want := "{\n  \"gcp\": \"***\",\n  \"model\": {\"gcp\": \"nested\"},\n  \"trustedWorkspaces\": \"***\"\n}\n"
	assert.Equal(t, want, string(maskGeminiSettings([]byte(in))))
	assert.Equal(t, "***\n", string(maskGeminiSettings([]byte(`["gcp", "x"]`))))
	assert.Equal(t, "***\n", string(maskGeminiSettings([]byte(`{"gcp": "SENTINEL"`))))
	assert.Empty(t, maskGeminiSettings(nil))
}

// TestGeminiSettings_UnsortedUserListLeftAlone checks that a user's
// allow list out of sort order, with nothing managed to add or drop,
// keeps its bytes and gets no backup, in the merge and in the write.
func TestGeminiSettings_UnsortedUserListLeftAlone(t *testing.T) {
	original := geminiSettings("write_file(/b)", "command(a)", "write_file(/b)")
	got, err := MergeGeminiPermissions([]byte(original), nil, nil)
	require.NoError(t, err)
	assert.Equal(t, original, string(got))

	path, stateDir := newGeminiSettingsFixture(t, original)
	require.NoError(t, GeminiSettings(path, managedSettings(), stateDir, codexOpts()))
	assertUntouched(t, path, original)
	assert.Empty(t, configBackups(t, path))

	require.NoError(t, GeminiSettings(path, managedSettings("command(a)"), stateDir, codexOpts()))
	assertUntouched(t, path, original)
	assert.Empty(t, configBackups(t, path), "a managed entry already present changes nothing")
}
