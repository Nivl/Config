package sync

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/claude/sync/state"
)

// portedSkills are the 11 skills the repo carries under
// shared_config/.agents/skills.
var portedSkills = []string{
	"fix-pr", "gh-style-review", "in-depth-review", "open-pr", "open-ticket", "pr-review",
	"review-and-fix", "rpe", "take-over", "work-on", "writing-work-docs",
}

// sharedSkillsFixture is a config repo with the Codex and Gemini
// sources and the 11 skills, and a home under /tmp/claude whose
// ~/.agents/skills holds what the Codex port left there.
type sharedSkillsFixture struct {
	root, config, home string
	// migration is the fake ~/.codex/claude-migration/project/.agents/skills
	// dir the 11 home links point into.
	migration string
	// elsewhere is the target of the user's own link.
	elsewhere string
}

// newSharedSkillsFixture builds the fixture. extra adds files to the
// repo before it is committed. ~/.agents/skills holds the user's own
// real skill dir mine-real, the user's link mine-link to a dir outside
// both the repo and the migration tree, and one link per ported skill
// to the fake migration tree.
func newSharedSkillsFixture(t *testing.T, extra map[string]string) sharedSkillsFixture {
	t.Helper()
	require.NoError(t, os.MkdirAll("/tmp/claude", 0o755))
	root, err := os.MkdirTemp("/tmp/claude", "shared-skills-") //nolint:usetesting // the fixture HOME must sit under /tmp/claude, which t.TempDir does not use
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	home := filepath.Join(root, "home")
	f := sharedSkillsFixture{
		root:      root,
		config:    filepath.Join(root, "config"),
		home:      home,
		migration: filepath.Join(home, ".codex", "claude-migration", "project", ".agents", "skills"),
		elsewhere: filepath.Join(root, "elsewhere", "mine-link"),
	}

	repo := map[string]string{
		".githooks/pre-commit":                                 "#!/bin/sh\nexit 0\n",
		"shared_config/.codex/AGENTS.md":                       "repo agents\n",
		"shared_config/.codex/agents/reviewer.toml":            "name = \"reviewer\"\n",
		"shared_config/.codex/workflows/run.mjs":               "run\n",
		"shared_config/.codex/rules/melvin.rules":              "prefix_rule()\n",
		"shared_config/.gemini/plugins/melvin/plugin.json":     "{\n  \"name\": \"melvin\"\n}\n",
		"shared_config/.gemini/plugins/melvin/hooks.json":      "{\"hooks\": \"repo\"}\n",
		"shared_config/.gemini/plugins/melvin/rules/AGENTS.md": "repo rules\n",
		"shared_config/.agents/hooks/registry.json":            "[]\n",
	}
	for _, name := range portedSkills {
		repo["shared_config/.agents/skills/"+name+"/SKILL.md"] = "repo " + name + "\n"
	}
	maps.Copy(repo, extra)
	writeFiles(t, f.config, repo)
	require.NoError(t, os.Symlink("../../../.agents/hooks",
		filepath.Join(f.config, "shared_config", ".gemini", "plugins", "melvin", "hooks")))
	commitAll(t, f.config)

	skills := f.homeSkills()
	writeFiles(t, filepath.Join(skills, "mine-real"), map[string]string{"SKILL.md": "mine\n"})
	writeFiles(t, f.elsewhere, map[string]string{"SKILL.md": "elsewhere\n"})
	require.NoError(t, os.Symlink(f.elsewhere, filepath.Join(skills, "mine-link")))
	for _, name := range portedSkills {
		writeFiles(t, filepath.Join(f.migration, name), map[string]string{"SKILL.md": "migrated " + name + "\n"})
		require.NoError(t, os.Symlink(filepath.Join(f.migration, name), filepath.Join(skills, name)))
	}
	return f
}

// homeSkills is ~/.agents/skills in the fixture home.
func (f sharedSkillsFixture) homeSkills() string {
	return filepath.Join(f.home, ".agents", "skills")
}

// codex and gemini are the two targets over the fixture.
func (f sharedSkillsFixture) codex() Target  { return CodexTarget(f.config, f.home) }
func (f sharedSkillsFixture) gemini() Target { return GeminiTarget(f.config, f.home) }

// listTree describes every entry under dir, without mtimes and with
// the fixture root replaced by "ROOT", so two fixtures compare equal
// when they hold the same tree.
func (f sharedSkillsFixture) listTree(t *testing.T, dir string) []string {
	t.Helper()
	var lines []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		line := rel + " " + d.Type().String()
		switch {
		case d.Type()&os.ModeSymlink != 0:
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			line += " -> " + strings.ReplaceAll(link, f.root, "ROOT")
		case d.Type().IsRegular():
			body, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			line += " " + string(body)
		}
		lines = append(lines, line)
		return nil
	})
	require.NoError(t, err)
	sort.Strings(lines)
	return lines
}

// backupsOf returns every state-dir backup of ~/.agents/skills/name,
// across the Codex and Gemini state dirs.
func (f sharedSkillsFixture) backupsOf(t *testing.T, name string) []string {
	t.Helper()
	var all []string
	for _, stateDir := range []string{f.codex().StateDir, f.gemini().StateDir} {
		m, err := filepath.Glob(filepath.Join(stateDir, "backup", "*", ".agents", "skills", name))
		require.NoError(t, err)
		all = append(all, m...)
	}
	return all
}

// TestSharedSkills_CodexAndGeminiAgree runs the Codex and the Gemini
// sync over a home whose ~/.agents/skills holds the 11 Codex-port
// links into ~/.codex/claude-migration, the user's own real skill dir
// and the user's link to elsewhere. It runs both orders, both modes,
// and with or without a Gemini last-sync-commit, which the user's
// machine has from the Gemini cutover. Each of the 11 becomes a repo
// link, its old link is in a state-dir backup and still points where
// it did, the migration tree and the user's entries are unchanged, the
// plugin has no skills entry, both orders leave the same tree, and a
// second run of either target changes nothing on disk.
func TestSharedSkills_CodexAndGeminiAgree(t *testing.T) {
	orders := map[string][]string{"codex-then-gemini": {"codex", "gemini"}, "gemini-then-codex": {"gemini", "codex"}}
	for _, mode := range []Mode{ModeCopy, ModeSymlink} {
		for _, geminiSynced := range []bool{false, true} {
			trees := map[string][]string{}
			for _, orderName := range []string{"codex-then-gemini", "gemini-then-codex"} {
				name := modeName(mode) + "/" + orderName + map[bool]string{false: "", true: "/gemini-synced"}[geminiSynced]
				t.Run(name, func(t *testing.T) {
					f := newSharedSkillsFixture(t, nil)
					if geminiSynced {
						p := state.PathsFor(f.gemini())
						require.NoError(t, state.EnsureStateDir(p))
						require.NoError(t, state.WriteLastSyncSHA(p, headSHA(t, f.config)))
					}
					migrationBefore := snapshotTree(t, f.migration)
					elsewhereBefore := snapshotTree(t, filepath.Dir(f.elsewhere))
					mineBefore := snapshotTree(t, filepath.Join(f.homeSkills(), "mine-real"))
					targets := map[string]Target{"codex": f.codex(), "gemini": f.gemini()}

					for _, n := range orders[orderName] {
						runSync(t, targets[n], mode, "take-remote")
					}

					repoSkills := filepath.Join(f.config, "shared_config", ".agents", "skills")
					for _, skill := range portedSkills {
						link, err := os.Readlink(filepath.Join(f.homeSkills(), skill))
						require.NoError(t, err, skill)
						assert.Equal(t, filepath.Join(repoSkills, skill), link, skill)
						backups := f.backupsOf(t, skill)
						require.Len(t, backups, 1, skill)
						old, err := os.Readlink(backups[0])
						require.NoError(t, err, "the backup is the link itself, not a copy of its target")
						assert.Equal(t, filepath.Join(f.migration, skill), old)
					}
					assert.Equal(t, migrationBefore, snapshotTree(t, f.migration), "the migration tree must not change")
					assert.Equal(t, elsewhereBefore, snapshotTree(t, filepath.Dir(f.elsewhere)))
					assert.Equal(t, mineBefore, snapshotTree(t, filepath.Join(f.homeSkills(), "mine-real")))
					link, err := os.Readlink(filepath.Join(f.homeSkills(), "mine-link"))
					require.NoError(t, err)
					assert.Equal(t, f.elsewhere, link)
					assert.Empty(t, f.backupsOf(t, "mine-real"))
					assert.Empty(t, f.backupsOf(t, "mine-link"))
					_, err = os.Lstat(filepath.Join(pluginsDir(f.home), "melvin", "skills"))
					require.ErrorIs(t, err, fs.ErrNotExist, "the plugin has no skills entry")
					_, err = os.Lstat(filepath.Join(f.config, "shared_config", ".gemini", "plugins", "melvin", "skills"))
					require.ErrorIs(t, err, fs.ErrNotExist)

					homeBefore := snapshotTree(t, f.home)
					for _, n := range []string{"codex", "gemini", "codex", "gemini"} {
						_, out := runSync(t, targets[n], mode, "take-remote")
						assert.NotContains(t, out, "backed up", n)
						assert.Equal(t, homeBefore, snapshotTree(t, f.home), "a second run of %s changes nothing", n)
					}
					trees[orderName] = f.listTree(t, f.homeSkills())
				})
			}
			assertSameTrees(t, trees, modeName(mode)+map[bool]string{false: "", true: "/gemini-synced"}[geminiSynced])
		}
	}
}

// assertSameTrees fails unless trees holds a non-empty listing for
// both orders and the two are equal. A subtest that failed before
// recording its tree leaves its order missing, which fails here too.
func assertSameTrees(t *testing.T, trees map[string][]string, label string) {
	t.Helper()
	a, okA := trees["codex-then-gemini"]
	b, okB := trees["gemini-then-codex"]
	if !okA || !okB || len(a) == 0 || len(b) == 0 {
		t.Errorf("%s: missing a tree for one order (codex-then-gemini=%v, gemini-then-codex=%v)", label, okA, okB)
		return
	}
	assert.Equal(t, a, b, "%s: both orders leave the same ~/.agents/skills", label)
}

// replaceWithReal swaps the fixture's link at ~/.agents/skills/name for
// a real dir holding SKILL.md, or for a real file when asFile is set.
// It returns the body written.
func (f sharedSkillsFixture) replaceWithReal(t *testing.T, name string, asFile bool) string {
	t.Helper()
	p := filepath.Join(f.homeSkills(), name)
	require.NoError(t, os.Remove(p))
	body := "user's own " + name + "\n"
	if asFile {
		writeFiles(t, f.homeSkills(), map[string]string{name: body})
	} else {
		writeFiles(t, p, map[string]string{"SKILL.md": body})
	}
	return body
}

// TestSharedSkills_RealCollisionBackedUpEitherOrder makes fix-pr a real
// dir and rpe a real file in ~/.agents/skills, with a Gemini
// last-sync-commit already written as on the user's machine. In both
// orders and both modes each is moved to a state-dir backup with its
// bytes kept and replaced by the repo link, and both orders leave the
// same tree.
func TestSharedSkills_RealCollisionBackedUpEitherOrder(t *testing.T) {
	orders := map[string][]string{"codex-then-gemini": {"codex", "gemini"}, "gemini-then-codex": {"gemini", "codex"}}
	for _, mode := range []Mode{ModeCopy, ModeSymlink} {
		trees := map[string][]string{}
		for _, orderName := range []string{"codex-then-gemini", "gemini-then-codex"} {
			t.Run(modeName(mode)+"/"+orderName, func(t *testing.T) {
				f := newSharedSkillsFixture(t, nil)
				p := state.PathsFor(f.gemini())
				require.NoError(t, state.EnsureStateDir(p))
				require.NoError(t, state.WriteLastSyncSHA(p, headSHA(t, f.config)))
				dirBody := f.replaceWithReal(t, "fix-pr", false)
				fileBody := f.replaceWithReal(t, "rpe", true)
				targets := map[string]Target{"codex": f.codex(), "gemini": f.gemini()}

				for _, n := range orders[orderName] {
					runSync(t, targets[n], mode, "take-remote")
				}

				repoSkills := filepath.Join(f.config, "shared_config", ".agents", "skills")
				for _, skill := range []string{"fix-pr", "rpe"} {
					link, err := os.Readlink(filepath.Join(f.homeSkills(), skill))
					require.NoError(t, err, skill)
					assert.Equal(t, filepath.Join(repoSkills, skill), link)
				}
				backups := f.backupsOf(t, "fix-pr")
				require.Len(t, backups, 1)
				assertFile(t, filepath.Join(backups[0], "SKILL.md"), dirBody)
				backups = f.backupsOf(t, "rpe")
				require.Len(t, backups, 1)
				assertFile(t, backups[0], fileBody)
				trees[orderName] = f.listTree(t, f.homeSkills())
			})
		}
		assertSameTrees(t, trees, modeName(mode))
	}
}

// TestSharedSkills_RefusesMovingProtectedCollision puts auth.json
// inside a real fix-pr dir in ~/.agents/skills. Every Gemini run, in
// both modes and as a dry run, fails with ErrProtectedPath naming the
// file, and nothing is moved, linked or backed up.
func TestSharedSkills_RefusesMovingProtectedCollision(t *testing.T) {
	for _, mode := range []Mode{ModeCopy, ModeSymlink} {
		for _, dry := range []bool{false, true} {
			t.Run(modeName(mode)+map[bool]string{false: "", true: "/dry"}[dry], func(t *testing.T) {
				f := newSharedSkillsFixture(t, nil)
				f.replaceWithReal(t, "fix-pr", false)
				secret := filepath.Join(f.homeSkills(), "fix-pr", "auth.json")
				writeProtected(t, secret, "not-a-real-secret\n")
				before := snapshotTree(t, f.home)

				run := syncErr
				if dry {
					run = syncErrDry
				}
				_, err := run(t, f.gemini(), mode)

				require.ErrorIs(t, err, ErrProtectedPath)
				assert.Contains(t, err.Error(), ".agents/skills/fix-pr/auth.json")
				assert.Equal(t, before, snapshotTree(t, f.home), "nothing may move")
				_, statErr := os.Stat(filepath.Join(f.gemini().StateDir, "backup"))
				assert.ErrorIs(t, statErr, fs.ErrNotExist, "nothing was backed up")
			})
		}
	}
}

// TestSharedSkills_GeminiDryRunChangesNothing runs a dry-run Gemini
// sync over the same home, with and without a Gemini last-sync-commit.
// It names a move of each Codex-port link to the state dir, and
// neither the home nor the state dir backup changes.
func TestSharedSkills_GeminiDryRunChangesNothing(t *testing.T) {
	for _, mode := range []Mode{ModeCopy, ModeSymlink} {
		for _, synced := range []bool{false, true} {
			t.Run(modeName(mode)+map[bool]string{false: "", true: "/gemini-synced"}[synced], func(t *testing.T) {
				f := newSharedSkillsFixture(t, nil)
				if synced {
					p := state.PathsFor(f.gemini())
					require.NoError(t, state.EnsureStateDir(p))
					require.NoError(t, state.WriteLastSyncSHA(p, headSHA(t, f.config)))
				}
				dryRunSharedSkills(t, f, mode)
			})
		}
	}
}

// dryRunSharedSkills runs the dry run and its checks for
// TestSharedSkills_GeminiDryRunChangesNothing.
func dryRunSharedSkills(t *testing.T, f sharedSkillsFixture, mode Mode) {
	t.Helper()
	homeBefore := snapshotTree(t, f.home)

	out := dryRunSync(t, f.gemini(), mode)

	for _, skill := range portedSkills {
		assert.Contains(t, out, filepath.Join(f.homeSkills(), skill)+" — would move to "+
			filepath.Join(f.gemini().StateDir, "backup"), skill)
	}
	assert.Equal(t, homeBefore, snapshotTree(t, f.home))
	_, err := os.Stat(filepath.Join(f.gemini().StateDir, "backup"))
	require.ErrorIs(t, err, fs.ErrNotExist)
}

// TestSharedSkills_GeminiGuardsTheSkillsItem checks the protected and
// repo-link checks on Gemini's skills item. A repo skill with a
// protected name is skipped with a line and the home entry of that
// name is left alone. ~/.agents as a link into the repo, and
// ~/.agents/skills as a link out of it, each fail the run before
// anything is written.
func TestSharedSkills_GeminiGuardsTheSkillsItem(t *testing.T) {
	for _, mode := range []Mode{ModeCopy, ModeSymlink} {
		t.Run(modeName(mode)+"/protected entry", func(t *testing.T) {
			f := newSharedSkillsFixture(t, map[string]string{"shared_config/.agents/skills/auth.json/SKILL.md": "x\n"})
			secret := filepath.Join(f.homeSkills(), "auth.json")
			writeProtected(t, secret, "not-a-real-secret\n")

			_, out := runSync(t, f.gemini(), mode, "take-remote")

			assert.Contains(t, out, "gemini: skipped protected ../../../.agents/skills/auth.json\n")
			assertUntouched(t, secret, "not-a-real-secret\n")
			assert.Empty(t, f.backupsOf(t, "auth.json"))
		})
		t.Run(modeName(mode)+"/agents dir links into repo", func(t *testing.T) {
			f := newSharedSkillsFixture(t, nil)
			require.NoError(t, os.RemoveAll(filepath.Join(f.home, ".agents")))
			require.NoError(t, os.Symlink(filepath.Join(f.config, "shared_config", ".agents"), filepath.Join(f.home, ".agents")))
			repoBefore := snapshotTree(t, f.config)

			_, err := syncErr(t, f.gemini(), mode)

			require.ErrorIs(t, err, ErrHomeLinksIntoRepo)
			assert.Equal(t, repoBefore, snapshotTree(t, f.config))
		})
		t.Run(modeName(mode)+"/skills dir links outside", func(t *testing.T) {
			f := newSharedSkillsFixture(t, nil)
			require.NoError(t, os.RemoveAll(f.homeSkills()))
			outside := filepath.Join(f.root, "outside-skills")
			writeFiles(t, outside, map[string]string{"fix-pr/SKILL.md": "theirs\n"})
			require.NoError(t, os.Symlink(outside, f.homeSkills()))
			homeBefore := snapshotTree(t, f.home)
			outsideBefore := snapshotTree(t, outside)

			_, err := syncErr(t, f.gemini(), mode)

			require.ErrorIs(t, err, ErrHomeLinksOutsideRepo)
			assert.Equal(t, homeBefore, snapshotTree(t, f.home))
			assert.Equal(t, outsideBefore, snapshotTree(t, outside))
		})
	}
}

// TestCodexSync_BacksUpForeignLinkOnceSynced checks that with a Codex
// last-sync-commit in place a colliding link out of the repo is still
// moved to the state-dir backup as a link, and its target is
// unchanged.
func TestCodexSync_BacksUpForeignLinkOnceSynced(t *testing.T) {
	tg, home := newCodexFixture(t)
	p := state.PathsFor(tg)
	require.NoError(t, state.EnsureStateDir(p))
	require.NoError(t, state.WriteLastSyncSHA(p, headSHA(t, tg.ConfigDir)))
	elsewhere := filepath.Join(filepath.Dir(tg.ConfigDir), "elsewhere", "fix-pr")
	writeFiles(t, elsewhere, map[string]string{"SKILL.md": "elsewhere\n"})
	collision := filepath.Join(home, ".agents", "skills", "fix-pr")
	require.NoError(t, os.MkdirAll(filepath.Dir(collision), 0o755))
	require.NoError(t, os.Symlink(elsewhere, collision))

	_, out := runSync(t, tg, ModeCopy, "")

	backups, err := filepath.Glob(filepath.Join(tg.StateDir, "backup", "*", ".agents", "skills", "fix-pr"))
	require.NoError(t, err)
	require.Len(t, backups, 1)
	link, err := os.Readlink(backups[0])
	require.NoError(t, err)
	assert.Equal(t, elsewhere, link)
	assert.Contains(t, out, "codex: backed up "+collision+" to "+backups[0]+"\n")
	assertFile(t, filepath.Join(elsewhere, "SKILL.md"), "elsewhere\n")
}
