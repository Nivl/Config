package state

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// BackupFile writes a copy of path to "<path>.<YYYYMMDDHHMMSS>.bkp"
// where the timestamp is the current local time. No-op if path doesn't
// exist.
func BackupFile(path string) error {
	return BackupFileAt(path, time.Now())
}

// BackupFileAt is the testable variant — accepts an explicit
// timestamp. The timestamp is local time (system zone), not UTC.
func BackupFileAt(path string, now time.Time) error {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}
	dst := path + "." + now.Format("20060102150405") + ".bkp"
	return copyFileWithMode(path, dst, info.Mode().Perm())
}

// copyFileWithMode copies src to dst, preserving the given mode bits.
// Ownership and timestamps are not preserved.
func copyFileWithMode(src, dst string, mode os.FileMode) (err error) {
	in, err := os.Open(src) //nolint:gosec // path is a sync-managed local file
	if err != nil {
		return fmt.Errorf("open source: %w", err)
	}
	defer func() {
		if cerr := in.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("close source: %w", cerr)
		}
	}()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode) //nolint:gosec // dst is a sync-managed local file path derived from the source
	if err != nil {
		return fmt.Errorf("create backup: %w", err)
	}
	defer func() {
		if cerr := out.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("close backup: %w", cerr)
		}
	}()
	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("copy bytes: %w", err)
	}
	return nil
}

// maxBackupSuffix bounds the "-N" names BackupLocal tries for one
// backup.
const maxBackupSuffix = 1000

// StateBackupPath returns <StateDir>/backup/<YYYYMMDDHHMMSS>/<abs
// relative to Target.Home>, where a backup of abs goes on a target
// with BackupInStateDir set. It uses the path under Home rather than
// an item's HomeRel, which can hold ".." and would climb out of the
// stamp dir.
func (p Paths) StateBackupPath(abs string, now time.Time) (string, error) {
	underHome, err := filepath.Rel(p.Target.Home, abs)
	if err != nil || !filepath.IsLocal(underHome) {
		return "", fmt.Errorf("place backup of %s: not under %s", abs, p.Target.Home)
	}
	return filepath.Join(p.StateDir, "backup", now.Format("20060102150405"), underHome), nil
}

// BackupLocal copies path, a home file the sync is about to overwrite
// or remove, to its backup. On a target with BackupInStateDir set the
// copy goes to StateBackupPath, with the first free "-1", "-2", ...
// suffix when that name is taken. Otherwise it is BackupFile. A
// missing path is a no-op.
func BackupLocal(paths Paths, path string) error {
	return backupLocalAt(paths, path, time.Now())
}

// backupLocalAt is BackupLocal with an explicit timestamp.
func backupLocalAt(paths Paths, path string, now time.Time) error {
	if !paths.Target.BackupInStateDir {
		return BackupFileAt(path, now)
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}
	base, err := paths.StateBackupPath(path, now)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(base), 0o755); err != nil { //nolint:gosec // 0755 matches the linked-dir backups beside it
		return fmt.Errorf("mkdir backup dir: %w", err)
	}
	for n := range maxBackupSuffix {
		dst := base
		if n > 0 {
			dst = base + "-" + strconv.Itoa(n)
		}
		err := copyFileExclusive(path, dst, info.Mode().Perm())
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		return err
	}
	return fmt.Errorf("back up %s: %d names under %s are taken", path, maxBackupSuffix, base)
}

// copyFileExclusive copies src to dst, which must not exist yet, with
// the given mode bits. It returns an error wrapping fs.ErrExist when
// dst is taken.
func copyFileExclusive(src, dst string, mode os.FileMode) (err error) {
	in, err := os.Open(src) //nolint:gosec // path is a sync-managed local file
	if err != nil {
		return fmt.Errorf("open source: %w", err)
	}
	defer func() {
		if cerr := in.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("close source: %w", cerr)
		}
	}()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode) //nolint:gosec // dst is built from the target's StateDir
	if err != nil {
		return fmt.Errorf("create backup: %w", err)
	}
	defer func() {
		if cerr := out.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("close backup: %w", cerr)
		}
	}()
	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("copy bytes: %w", err)
	}
	return nil
}
