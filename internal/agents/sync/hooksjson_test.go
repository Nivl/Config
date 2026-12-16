package sync

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/dryrun"
)

// existingHooks is shaped like a real ~/.codex/hooks.json: a foreign
// SessionStart hook in the herdr shape, an older owned SessionStart
// hook in its own group, and a PreToolUse group mixing an owned hook
// with a foreign one. The values are placeholders.
const existingHooks = `{
  "hooks": {
    "SessionStart": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "bash '/Users/example/.codex/herdr-agent-state.sh'",
            "timeout": 5
          }
        ]
      },
      {
        "hooks": [
          {
            "type": "command",
            "command": "python3 /Users/example/.melvin/config/shared_config/.codex/hooks/old-session.py --agent codex",
            "timeout": 10
          }
        ]
      }
    ],
    "PreToolUse": [
      {
        "matcher": "^Bash$",
        "hooks": [
          {
            "type": "command",
            "command": "python3 $HOME/.melvin/config/shared_config/.agents/hooks/retired.py --agent codex",
            "timeout": 10
          },
          {
            "type": "command",
            "command": "python3 /Users/example/other/hook.py && echo <ok>",
            "timeout": 10
          }
        ]
      }
    ],
    "Stop": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "python3 $HOME/.melvin/config/shared_config/.agents/hooks/stopped.py",
            "timeout": 10
          }
        ]
      }
    ]
  }
}
`

// generatedHooks is a small generated hooks.json in the committed
// form, with a literal $HOME.
const generatedHooks = `{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "^Bash$",
        "hooks": [
          {
            "type": "command",
            "command": "python3 $HOME/.melvin/config/shared_config/.agents/hooks/deny-git-init-in-repo.py --agent codex",
            "timeout": 10
          }
        ]
      }
    ],
    "SessionStart": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "python3 $HOME/.melvin/config/shared_config/.codex/hooks/session.py --agent codex",
            "timeout": 10
          }
        ]
      }
    ]
  }
}
`

// hookCommands returns every hook command per event, in file order.
func hookCommands(t *testing.T, data []byte) map[string][]string {
	t.Helper()
	var v struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	require.NoError(t, json.Unmarshal(data, &v))
	out := map[string][]string{}
	for ev, groups := range v.Hooks {
		for _, g := range groups {
			for _, h := range g.Hooks {
				out[ev] = append(out[ev], h.Command)
			}
		}
	}
	return out
}

// TestMergeHooksJSON_KeepsHerdr checks that the foreign SessionStart
// hook and the foreign PreToolUse hook stay, first and as they were,
// with the generated hooks after them.
func TestMergeHooksJSON_KeepsHerdr(t *testing.T) {
	got, err := MergeHooksJSON([]byte(existingHooks), []byte(generatedHooks))
	require.NoError(t, err)

	cmds := hookCommands(t, got)
	assert.Equal(t, []string{
		"bash '/Users/example/.codex/herdr-agent-state.sh'",
		"python3 $HOME/.melvin/config/shared_config/.codex/hooks/session.py --agent codex",
	}, cmds["SessionStart"])
	assert.Equal(t, []string{
		"python3 /Users/example/other/hook.py && echo <ok>",
		"python3 $HOME/.melvin/config/shared_config/.agents/hooks/deny-git-init-in-repo.py --agent codex",
	}, cmds["PreToolUse"])
	assert.Contains(t, string(got), `"command": "python3 /Users/example/other/hook.py && echo <ok>"`, "no HTML escaping")
	assert.Contains(t, string(got), `"matcher": "^Bash$"`)
	assert.Contains(t, string(got), `"timeout": 5`)
}

// TestMergeHooksJSON_DropsStaleOwned checks that owned hooks no longer
// generated go, in both the literal $HOME form and the expanded one,
// and that an event left empty goes with them.
func TestMergeHooksJSON_DropsStaleOwned(t *testing.T) {
	got, err := MergeHooksJSON([]byte(existingHooks), []byte(generatedHooks))
	require.NoError(t, err)

	assert.NotContains(t, string(got), "old-session.py", "expanded owned form")
	assert.NotContains(t, string(got), "retired.py", "literal $HOME owned form")
	assert.NotContains(t, string(got), `"Stop"`, "an event of owned hooks only")
	assert.Equal(t, []string{"SessionStart", "PreToolUse"}, eventOrder(t, got))
}

// eventOrder returns the event names under "hooks" in file order.
func eventOrder(t *testing.T, data []byte) []string {
	t.Helper()
	root, err := decodeHooksRoot(data, "test")
	require.NoError(t, err)
	events, err := hooksObject(root, "test")
	require.NoError(t, err)
	out := make([]string, 0, len(events))
	for _, m := range events {
		out = append(out, m.Key)
	}
	return out
}

// TestMergeHooksJSON_Idempotent checks that merging the result again
// gives the same bytes, and that empty input gives the generated hooks.
func TestMergeHooksJSON_Idempotent(t *testing.T) {
	once, err := MergeHooksJSON([]byte(existingHooks), []byte(generatedHooks))
	require.NoError(t, err)
	twice, err := MergeHooksJSON(once, []byte(generatedHooks))
	require.NoError(t, err)
	assert.Equal(t, string(once), string(twice))

	fresh, err := MergeHooksJSON(nil, []byte(generatedHooks))
	require.NoError(t, err)
	assert.JSONEq(t, generatedHooks, string(fresh))
	assert.True(t, bytes.Equal([]byte(generatedHooks), fresh), "same bytes as the committed form")
}

// TestMergeHooksJSON_RejectsBadShapes checks that a non-object root or
// "hooks" is an error rather than a silent overwrite.
func TestMergeHooksJSON_RejectsBadShapes(t *testing.T) {
	for _, bad := range []string{`[]`, `{"hooks": []}`, `{"hooks": {}} {}`, `{`} {
		_, err := MergeHooksJSON([]byte(bad), []byte(generatedHooks))
		assert.Error(t, err, bad)
	}
}

// TestExpandHomeInHooks checks that $HOME becomes the home dir, JSON
// escaped, and that the expanded form still counts as owned.
func TestExpandHomeInHooks(t *testing.T) {
	got, err := ExpandHomeInHooks([]byte(generatedHooks), `/Users/ex"ample`)
	require.NoError(t, err)
	assert.NotContains(t, string(got), "$HOME")
	cmds := hookCommands(t, got)
	assert.Equal(t, []string{`python3 /Users/ex"ample/.melvin/config/shared_config/.codex/hooks/session.py --agent codex`}, cmds["SessionStart"])

	merged, err := MergeHooksJSON(got, []byte(generatedHooks))
	require.NoError(t, err)
	assert.NotContains(t, string(merged), `ex\"ample`, "expanded owned entries are dropped")

	_, err = ExpandHomeInHooks([]byte(generatedHooks), "relative")
	assert.Error(t, err)
}

// TestCodexHooks_WritesAndAsksForRetrust checks that CodexHooks writes
// the expanded merge, prints the re-trust line, and on a rerun writes
// nothing and prints nothing.
func TestCodexHooks_WritesAndAsksForRetrust(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	path := filepath.Join(home, ".codex", "hooks.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(existingHooks), 0o644))
	opts := UpsertOpts{Reporter: dryrun.NewNullReporter(), Out: nil, DryRun: false}

	var out bytes.Buffer
	require.NoError(t, CodexHooks(path, []byte(generatedHooks), home, opts, &out))

	assert.Equal(t, CodexHooksRetrust+"\n", out.String())
	assert.Equal(t, "Codex hooks changed. Open Codex and re-trust the hooks in /hooks.", CodexHooksRetrust)
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	cmds := hookCommands(t, got)
	assert.Equal(t, []string{
		"bash '/Users/example/.codex/herdr-agent-state.sh'",
		"python3 " + home + "/.melvin/config/shared_config/.codex/hooks/session.py --agent codex",
	}, cmds["SessionStart"])

	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	require.NoError(t, os.Chtimes(path, past, past))
	out.Reset()
	require.NoError(t, CodexHooks(path, []byte(generatedHooks), home, opts, &out))
	assert.Empty(t, out.String())
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.True(t, info.ModTime().Equal(past), "no rewrite on a rerun")
}

// TestCodexHooks_DryRunWritesNothing checks that a dry run reports the
// change and leaves the file and out alone.
func TestCodexHooks_DryRunWritesNothing(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, ".codex", "hooks.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(existingHooks), 0o644))
	var report, out bytes.Buffer
	opts := UpsertOpts{Reporter: dryrun.NewReporter(&report), Out: nil, DryRun: true}

	require.NoError(t, CodexHooks(path, []byte(generatedHooks), tmp, opts, &out))

	assertFile(t, path, existingHooks)
	assert.Empty(t, out.String())
	assert.Contains(t, report.String(), "codex hooks merge")
}

// TestMergeHooksJSON_CommittedGeneratedFile merges the committed
// hooks.managed.json, expanded, into the fixture and checks every
// generated hook lands once, after the foreign ones, and a rerun is
// byte-identical.
func TestMergeHooksJSON_CommittedGeneratedFile(t *testing.T) {
	generated, err := os.ReadFile(filepath.Join("..", "..", "..", "shared_config", ".codex", "hooks.managed.json"))
	require.NoError(t, err)
	expanded, err := ExpandHomeInHooks(generated, "/Users/example")
	require.NoError(t, err)

	once, err := MergeHooksJSON([]byte(existingHooks), expanded)
	require.NoError(t, err)
	twice, err := MergeHooksJSON(once, expanded)
	require.NoError(t, err)
	assert.Equal(t, string(once), string(twice))

	want := hookCommands(t, expanded)
	got := hookCommands(t, once)
	assert.Equal(t, append([]string{"python3 /Users/example/other/hook.py && echo <ok>"}, want["PreToolUse"]...), got["PreToolUse"])
	assert.Equal(t, append([]string{"bash '/Users/example/.codex/herdr-agent-state.sh'"}, want["SessionStart"]...), got["SessionStart"])
}

// TestCodexHooks_BacksUpBeforeWrite checks that a write over an
// existing hooks.json first copies the original beside it, mode 0600,
// and that a no-change rerun and a dry run add no backup.
func TestCodexHooks_BacksUpBeforeWrite(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, ".codex", "hooks.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(existingHooks), 0o644))

	dry := UpsertOpts{Reporter: dryrun.NewNullReporter(), Out: nil, DryRun: true}
	require.NoError(t, CodexHooks(path, []byte(generatedHooks), tmp, dry, io.Discard))
	assert.Empty(t, configBackups(t, path), "dry run writes no backup")

	require.NoError(t, CodexHooks(path, []byte(generatedHooks), tmp, codexOpts(), io.Discard))
	backups := configBackups(t, path)
	require.Len(t, backups, 1)
	assertFile(t, backups[0], existingHooks)
	info, err := os.Stat(backups[0])
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	require.NoError(t, CodexHooks(path, []byte(generatedHooks), tmp, codexOpts(), io.Discard))
	assert.Len(t, configBackups(t, path), 1, "a no-change run writes no backup")
}

// TestCodexHooks_NoBackupForNewFile checks that creating hooks.json
// writes no backup.
func TestCodexHooks_NoBackupForNewFile(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, ".codex", "hooks.json")
	require.NoError(t, CodexHooks(path, []byte(generatedHooks), tmp, codexOpts(), io.Discard))
	assert.Empty(t, configBackups(t, path))
}

// pilotHooks holds two hooks of the old pilot under ~/.codex/claude-migration
// (one sharing a group with a foreign hook, one alone in its event) and a
// herdr-style foreign SessionStart hook.
const pilotHooks = `{
  "hooks": {
    "SessionStart": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "bash '/Users/example/.codex/herdr-agent-state.sh'",
            "timeout": 5
          }
        ]
      }
    ],
    "PreToolUse": [
      {
        "matcher": "^Bash$",
        "hooks": [
          {
            "type": "command",
            "command": "python3 /Users/example/.codex/claude-migration/hooks/deny.py",
            "timeout": 10
          },
          {
            "type": "command",
            "command": "python3 /Users/example/other/hook.py",
            "timeout": 10
          }
        ]
      }
    ],
    "Stop": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "python3 /Users/example/.codex/claude-migration/hooks/stop.py",
            "timeout": 10
          }
        ]
      }
    ]
  }
}
`

// TestCodexHooks_RemovesPilotHooks checks that pilot hooks are dropped
// and reported once, that the herdr hook and other foreign hooks stay,
// that the generated hooks are appended, that dry run reports without
// writing, and that a rerun is silent.
func TestCodexHooks_RemovesPilotHooks(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, ".codex", "hooks.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(pilotHooks), 0o644))
	want := "codex hooks: removed pilot hook PreToolUse: ***\n" +
		"codex hooks: removed pilot hook Stop: ***\n"

	var dryOut bytes.Buffer
	dry := UpsertOpts{Reporter: dryrun.NewNullReporter(), Out: &dryOut, DryRun: true}
	require.NoError(t, CodexHooks(path, []byte(generatedHooks), tmp, dry, io.Discard))
	assert.Equal(t, want, dryOut.String())
	assertFile(t, path, pilotHooks)
	assert.Empty(t, configBackups(t, path), "dry run writes no backup")

	var out bytes.Buffer
	opts := UpsertOpts{Reporter: dryrun.NewNullReporter(), Out: &out, DryRun: false}
	require.NoError(t, CodexHooks(path, []byte(generatedHooks), tmp, opts, io.Discard))
	assert.Equal(t, want, out.String())
	backups := configBackups(t, path)
	require.Len(t, backups, 1)
	assertFile(t, backups[0], pilotHooks)

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(got), "claude-migration")
	cmds := hookCommands(t, got)
	assert.Equal(t, []string{"bash '/Users/example/.codex/herdr-agent-state.sh'"}, cmds["SessionStart"][:1])
	assert.Contains(t, cmds["PreToolUse"], "python3 /Users/example/other/hook.py")
	assert.NotContains(t, cmds, "Stop", "an event left empty is dropped")
	want2 := hookCommands(t, mustExpand(t, generatedHooks, tmp))
	assert.Equal(t, want2["PreToolUse"], cmds["PreToolUse"][1:])

	out.Reset()
	require.NoError(t, CodexHooks(path, []byte(generatedHooks), tmp, opts, io.Discard))
	assert.Empty(t, out.String(), "a rerun reports nothing")
	assert.Len(t, configBackups(t, path), 1, "a rerun writes no backup")
}

// TestCodexHooks_ReporterMasksForeignCommands seeds a placeholder
// credential in a foreign hook command and in a pilot hook command. The
// placeholder must not reach the reporter's before or after text, the
// diff the dry-run reporter prints from them, or Out, while the owned
// commands stay readable.
func TestCodexHooks_ReporterMasksForeignCommands(t *testing.T) {
	const secret = "sk-test-PLACEHOLDER"
	existing := `{"hooks":{"PreToolUse":[{"hooks":[` +
		`{"type":"command","command":"curl -H 'Authorization: Bearer ` + secret + `' https://example.invalid"},` +
		`{"type":"command","command":"TOKEN=` + secret + ` python3 /Users/example/.codex/claude-migration/hooks/deny.py"}` +
		`]}]}}` + "\n"
	for _, dryRun := range []bool{true, false} {
		t.Run("dry run "+strconv.FormatBool(dryRun), func(t *testing.T) {
			tmp := t.TempDir()
			path := filepath.Join(tmp, ".codex", "hooks.json")
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
			require.NoError(t, os.WriteFile(path, []byte(existing), 0o600))
			rec := &fakeReporter{Reporter: dryrun.NewNullReporter(), fileChangeCalls: nil, symlinkCalls: nil}
			var out, printed bytes.Buffer
			opts := UpsertOpts{Reporter: rec, Out: &out, DryRun: dryRun}

			require.NoError(t, CodexHooks(path, []byte(generatedHooks), tmp, opts, &out))

			require.Len(t, rec.fileChangeCalls, 1)
			c := rec.fileChangeCalls[0]
			assert.NotContains(t, string(c.before), secret)
			assert.NotContains(t, string(c.after), secret)
			assert.Contains(t, string(c.after), `"command": "***"`)
			assert.Contains(t, string(c.after), tmp+"/.melvin/config/shared_config/.agents/hooks/deny-git-init-in-repo.py",
				"an owned command stays readable")
			dryrun.NewReporter(&printed).FileChange(c.target, c.before, c.after, c.summary)
			assert.Contains(t, printed.String(), "@@")
			assert.NotContains(t, printed.String(), secret)
			assert.Equal(t, 1, strings.Count(out.String(), "codex hooks: removed pilot hook PreToolUse: ***\n"))
			assert.NotContains(t, out.String(), secret)
		})
	}
}

// mustExpand returns generated with $HOME replaced by home.
func mustExpand(t *testing.T, generated, home string) []byte {
	t.Helper()
	b, err := ExpandHomeInHooks([]byte(generated), home)
	require.NoError(t, err)
	return b
}
