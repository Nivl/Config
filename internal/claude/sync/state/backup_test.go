package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Nivl/config/internal/agents/sync/target"
)

// TestBackupFileAt_TimestampByteIdentical verifies the backup
// filename format: <path>.YYYYMMDDHHMMSS.bkp.
func TestBackupFileAt_TimestampByteIdentical(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "settings.json")
	require.NoError(t, os.WriteFile(src, []byte("original"), 0o644))

	now := time.Date(2026, 5, 11, 14, 30, 45, 0, time.Local) //nolint:gosmopolitan // local time is deliberate
	require.NoError(t, BackupFileAt(src, now))

	want := src + ".20260511143045.bkp"
	assert.FileExists(t, want)
	got, _ := os.ReadFile(want)
	assert.Equal(t, "original", string(got))
}

// TestBackupFile_NoopOnMissingFile verifies BackupFile returns nil
// when the source does not exist, without creating an empty backup.
func TestBackupFile_NoopOnMissingFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "missing.json")
	require.NoError(t, BackupFile(src))

	entries, _ := os.ReadDir(dir)
	assert.Empty(t, entries, "no backup should be created for missing source")
}

// TestBackupFileAt_PreservesMode verifies the backup retains the
// source file's mode bits.
func TestBackupFileAt_PreservesMode(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "settings.json")
	require.NoError(t, os.WriteFile(src, []byte("x"), 0o600))

	now := time.Date(2026, 5, 11, 14, 30, 45, 0, time.Local) //nolint:gosmopolitan // local time is deliberate
	require.NoError(t, BackupFileAt(src, now))

	info, err := os.Stat(src + ".20260511143045.bkp")
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

// TestBackupLocal_StateDirOrSibling checks both placements. Without
// BackupInStateDir the copy is a .bkp sibling. With it the copy goes
// under StateDir at the path below Home, a second copy in the same
// second takes a -1 name, and nothing appears beside the file.
func TestBackupLocal_StateDirOrSibling(t *testing.T) {
	tmp := t.TempDir()
	tg := target.Gemini(filepath.Join(tmp, "config"), filepath.Join(tmp, "home"))
	src := filepath.Join(tg.HomeDir, "plugin.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(src), 0o755))
	require.NoError(t, os.WriteFile(src, []byte("original"), 0o640))

	now := time.Date(2026, 5, 11, 14, 30, 45, 0, time.Local) //nolint:gosmopolitan // local time is deliberate
	tg.BackupInStateDir = false
	require.NoError(t, backupLocalAt(PathsFor(tg), src, now))
	assert.FileExists(t, src+".20260511143045.bkp")
	require.NoError(t, os.Remove(src+".20260511143045.bkp"))

	tg.BackupInStateDir = true
	p := PathsFor(tg)
	require.NoError(t, backupLocalAt(p, src, now))
	require.NoError(t, backupLocalAt(p, src, now))
	base := filepath.Join(tg.StateDir, "backup", "20260511143045", ".gemini", "config", "plugins", "melvin-dev-kit", "plugin.json")
	copies := []string{base, base + "-1"}
	for _, c := range copies {
		got, err := os.ReadFile(c)
		require.NoError(t, err)
		assert.Equal(t, "original", string(got))
		info, err := os.Stat(c)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
	}
	siblings, err := filepath.Glob(src + ".*")
	require.NoError(t, err)
	assert.Empty(t, siblings)

	require.NoError(t, BackupLocal(p, filepath.Join(tg.HomeDir, "missing")))
	_, err = p.StateBackupPath("/elsewhere/x", time.Now())
	require.Error(t, err)
}
