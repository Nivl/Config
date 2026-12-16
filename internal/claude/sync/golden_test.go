package sync

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/claude/sync/prompt"
	"github.com/Nivl/config/internal/claude/sync/state"
	"github.com/Nivl/config/internal/dryrun"
)

// updateGolden rewrites the files under testdata/golden instead of
// comparing against them. A change to a golden file is a change in
// what the sync does to a real home dir, so review the diff as one.
var updateGolden = flag.Bool("update-golden", false, "rewrite the sync characterization golden files")

// goldenFixture is one characterization run's world: a config repo
// with two commits and a home dir. sha1 is the merge base a prior sync
// would have recorded and sha2 is HEAD. baseOnly holds the files that
// are in sha1 and deleted in sha2.
type goldenFixture struct {
	baseOnly map[string]string
	root     string
	paths    state.Paths
	sha1     string
	sha2     string
}

// goldenGit runs git in dir with a fixed identity and dates, so the
// fixture commits do not depend on the machine's git config.
func goldenGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{
		"-C", dir,
		"-c", "user.name=golden", "-c", "user.email=golden@example.invalid",
		"-c", "commit.gpgsign=false", "-c", "init.defaultBranch=main",
	}, args...)
	c := exec.CommandContext(context.Background(), "git", full...)
	c.Env = append(os.Environ(),
		"GIT_AUTHOR_DATE=2026-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2026-01-01T00:00:00Z")
	out, err := c.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

// writeTree writes every rel -> content pair under root, creating
// parent dirs.
func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(root, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
	}
}

// newGoldenFixture builds the config repo. The first commit is the
// base and the second is what the repo holds now. baseOnly files are
// written under the repo dir in the first commit and deleted in the
// second. Nothing in the home dir exists yet.
func newGoldenFixture(t *testing.T, baseOnly map[string]string) *goldenFixture {
	t.Helper()
	root := t.TempDir()
	configDir := filepath.Join(root, "config")
	homeDir := filepath.Join(root, "home")
	require.NoError(t, os.MkdirAll(configDir, 0o755))
	require.NoError(t, os.MkdirAll(homeDir, 0o755))
	goldenGit(t, configDir, "init", "-q")
	p := state.NewPaths(configDir, homeDir)

	hook := filepath.Join(configDir, ".githooks", "pre-commit")
	require.NoError(t, os.MkdirAll(filepath.Dir(hook), 0o755))
	require.NoError(t, os.WriteFile(hook, []byte("#!/usr/bin/env bash\nexit 0\n"), 0o755))

	writeTree(t, p.RepoDir, map[string]string{
		"settings.json":         `{"model":"opus","permissions":{"allow":["Bash(a)","Bash(b)"]}}` + "\n",
		"CLAUDE.md":             "base claude\n",
		"AGENTS.md":             "base agents\n",
		"skills/alpha/SKILL.md": "alpha\n",
		"skills/gone/SKILL.md":  "gone\n",
		"workflows/w1.js":       "w1\n",
		"agents/reviewer.md":    "base reviewer\n",
		"commands/c1.md":        "c1\n",
	})
	writeTree(t, p.RepoDir, baseOnly)
	goldenGit(t, configDir, "add", "-A")
	goldenGit(t, configDir, "commit", "-q", "-m", "base")
	sha1 := goldenGit(t, configDir, "rev-parse", "HEAD")

	writeTree(t, p.RepoDir, map[string]string{
		"settings.json":        `{"model":"opus","permissions":{"allow":["Bash(a)","Bash(b)","Bash(c)"]}}` + "\n",
		"CLAUDE.md":            "remote claude\n",
		"skills/beta/SKILL.md": "beta\n",
		"agents/reviewer.md":   "remote reviewer\n",
		"agents/new.md":        "new agent\n",
	})
	require.NoError(t, os.RemoveAll(filepath.Join(p.RepoDir, "skills", "gone")))
	for rel := range baseOnly {
		require.NoError(t, os.Remove(filepath.Join(p.RepoDir, filepath.FromSlash(rel))))
	}
	goldenGit(t, configDir, "add", "-A")
	goldenGit(t, configDir, "commit", "-q", "-m", "remote")
	sha2 := goldenGit(t, configDir, "rev-parse", "HEAD")

	return &goldenFixture{baseOnly: baseOnly, root: root, paths: p, sha1: sha1, sha2: sha2}
}

// seedPriorSync makes the home look like a sync ran at sha1. The state
// dir records sha1 and the home holds the base content, which each
// case then edits.
func (f *goldenFixture) seedPriorSync(t *testing.T) {
	t.Helper()
	require.NoError(t, state.EnsureStateDir(f.paths))
	require.NoError(t, state.WriteLastSyncSHA(f.paths, f.sha1))
	writeTree(t, f.paths.HomeDir, map[string]string{
		"settings.json":      `{"model":"opus","permissions":{"allow":["Bash(a)","Bash(b)"]}}` + "\n",
		"CLAUDE.md":          "base claude\n",
		"AGENTS.md":          "base agents\n",
		"agents/reviewer.md": "base reviewer\n",
		"commands/c1.md":     "c1\n",
	})
	writeTree(t, f.paths.HomeDir, f.baseOnly)
	skills := filepath.Join(f.paths.HomeDir, "skills")
	require.NoError(t, os.MkdirAll(skills, 0o755))
	require.NoError(t, os.Symlink(filepath.Join(f.paths.RepoDir, "skills", "alpha"),
		filepath.Join(skills, "alpha")))
}

// goldenCase is one characterization scenario.
type goldenCase struct {
	// baseOnly is passed to newGoldenFixture.
	baseOnly   map[string]string
	name       string
	mode       Mode
	resolution string
	dryRun     bool
	setup      func(t *testing.T, f *goldenFixture)
}

// TestSync_Characterization pins what Sync does to a real home dir,
// with real git, in both modes. The golden files under testdata/golden
// are the contract a refactor of the engine must keep byte for byte.
func TestSync_Characterization(t *testing.T) {
	cases := []goldenCase{
		{
			name: "copy_first_sync", mode: ModeCopy,
			setup: func(*testing.T, *goldenFixture) {},
		},
		{
			name: "copy_three_way_set_merge", mode: ModeCopy,
			setup: func(t *testing.T, f *goldenFixture) {
				f.seedPriorSync(t)
				writeTree(t, f.paths.HomeDir, map[string]string{
					"settings.json": `{"model":"opus","permissions":{"allow":["Bash(a)","Bash(b)","Bash(d)"]}}` + "\n",
					"AGENTS.md":     "local agents\n",
				})
			},
		},
		{
			name: "copy_three_way_set_merge_dry_run", mode: ModeCopy, dryRun: true,
			setup: func(t *testing.T, f *goldenFixture) {
				f.seedPriorSync(t)
				writeTree(t, f.paths.HomeDir, map[string]string{
					"settings.json": `{"model":"opus","permissions":{"allow":["Bash(a)","Bash(b)","Bash(d)"]}}` + "\n",
					"AGENTS.md":     "local agents\n",
				})
			},
		},
		{
			name: "copy_skipped_conflict", mode: ModeCopy, resolution: "skip",
			setup: func(t *testing.T, f *goldenFixture) {
				f.seedPriorSync(t)
				writeTree(t, f.paths.HomeDir, map[string]string{
					"CLAUDE.md":          "local claude\n",
					"agents/reviewer.md": "local reviewer\n",
				})
			},
		},
		{
			name: "copy_foreign_skill_left_alone", mode: ModeCopy,
			setup: func(t *testing.T, f *goldenFixture) {
				f.seedPriorSync(t)
				writeTree(t, f.paths.HomeDir, map[string]string{
					"skills/mine/SKILL.md": "mine\n",
				})
				require.NoError(t, os.Symlink(filepath.Join(f.root, "elsewhere", "ext"),
					filepath.Join(f.paths.HomeDir, "skills", "ext")))
			},
		},
		{
			name: "copy_dangling_link_pruned", mode: ModeCopy,
			setup: func(t *testing.T, f *goldenFixture) {
				f.seedPriorSync(t)
				require.NoError(t, os.Symlink(filepath.Join(f.paths.RepoDir, "skills", "gone"),
					filepath.Join(f.paths.HomeDir, "skills", "gone")))
			},
		},
		{
			// retired.md is unedited at home, so it is removed with a
			// backup. edited.md was changed at home, so its delete is a
			// modify-delete conflict, kept local by the resolution.
			name: "copy_merged_dir_file_deleted", mode: ModeCopy, resolution: "keep-local",
			baseOnly: map[string]string{
				"agents/retired.md": "retired agent\n",
				"agents/edited.md":  "edited agent\n",
			},
			setup: func(t *testing.T, f *goldenFixture) {
				f.seedPriorSync(t)
				writeTree(t, f.paths.HomeDir, map[string]string{
					"agents/edited.md": "local edit\n",
				})
			},
		},
		{
			name: "symlink_first_sync", mode: ModeSymlink,
			setup: func(*testing.T, *goldenFixture) {},
		},
		{
			name: "symlink_over_existing", mode: ModeSymlink,
			setup: func(t *testing.T, f *goldenFixture) {
				f.seedPriorSync(t)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newGoldenFixture(t, tc.baseOnly)
			tc.setup(t, f)

			var out, report bytes.Buffer
			reporter := dryrun.NewNullReporter()
			if tc.dryRun {
				reporter = dryrun.NewReporter(&report)
			}
			summary, err := Sync(context.Background(), f.paths, Options{
				Out:      &out,
				Prompter: prompt.NewPrompter(f.paths, strings.NewReader(""), &out, tc.resolution, tc.dryRun, reporter),
				NewGit:   nil,
				Reporter: reporter,
				Mode:     tc.mode,
				DryRun:   tc.dryRun,
			})
			require.NoError(t, err)

			got := f.snapshot(t, summary, out.String(), report.String())
			path := filepath.Join("testdata", "golden", tc.name+".txt")
			if *updateGolden {
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
				require.NoError(t, os.WriteFile(path, []byte(got), 0o644))
				return
			}
			want, err := os.ReadFile(path)
			require.NoError(t, err, "missing golden file. Run with -update-golden once, on the old engine")
			require.Equal(t, string(want), got)
		})
	}
}

// backupStamp matches the timestamp in a "<name>.<stamp>.bkp" backup.
var backupStamp = regexp.MustCompile(`\.\d{14}\.bkp`)

// normalize swaps the per-run temp root, the two commit SHAs and the
// backup timestamps for fixed tokens.
func (f *goldenFixture) normalize(s string) string {
	if resolved, err := filepath.EvalSymlinks(f.root); err == nil && resolved != f.root {
		s = strings.ReplaceAll(s, resolved, "<TMP>")
	}
	s = strings.ReplaceAll(s, f.root, "<TMP>")
	s = strings.ReplaceAll(s, f.sha1, "<SHA1>")
	s = strings.ReplaceAll(s, f.sha2, "<SHA2>")
	return backupStamp.ReplaceAllString(s, ".<STAMP>.bkp")
}

// snapshot renders the summary, the output streams, the home tree, the
// state dir and the hook link as one normalized text.
func (f *goldenFixture) snapshot(t *testing.T, summary Summary, out, report string) string {
	t.Helper()
	var b strings.Builder
	fmt.Fprintf(&b, "== summary\nHadSkips: %t\n", summary.HadSkips)
	fmt.Fprintf(&b, "== out\n%s", out)
	fmt.Fprintf(&b, "== reporter\n%s", report)
	b.WriteString("== home\n")
	f.dumpTree(t, &b, filepath.Join(f.root, "home"))
	b.WriteString("== state\n")
	f.dumpTree(t, &b, f.paths.StateDir)
	b.WriteString("== hook\n")
	f.dumpTree(t, &b, filepath.Join(f.paths.ConfigDir, ".git", "hooks", "pre-commit"))
	return f.normalize(b.String())
}

// dumpTree writes one line per entry under root, in lexical order: a
// dir, a file with its quoted bytes, or a link with its target. A
// missing root writes a single "absent" line.
func (f *goldenFixture) dumpTree(t *testing.T, b *strings.Builder, root string) {
	t.Helper()
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		b.WriteString("absent\n")
		return
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(b, "l %s -> %s\n", rel, link)
		case d.IsDir():
			fmt.Fprintf(b, "d %s\n", rel)
		default:
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(b, "f %s %s\n", rel, strconv.Quote(string(body)))
		}
		return nil
	})
	require.NoError(t, err)
}
