package sync

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// errNoExclRename is what renameExcl returns when the platform or the
// filesystem has no rename that refuses an existing destination.
var errNoExclRename = errors.New("exclusive rename not supported")

// renameNoReplace moves from to to. It fails with an error matching
// fs.ErrExist when to already exists, a file or an empty dir included,
// where os.Rename would replace it. Where the kernel cannot refuse,
// it falls back to an Lstat check, which leaves a short race.
func renameNoReplace(from, to string) error {
	err := renameExcl(from, to)
	if !errors.Is(err, errNoExclRename) {
		return err
	}
	if _, err := os.Lstat(to); err == nil {
		return fmt.Errorf("rename %s -> %s: %w", from, to, fs.ErrExist)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("lstat %s: %w", to, err)
	}
	if err := os.Rename(from, to); err != nil {
		return fmt.Errorf("rename %s -> %s: %w", from, to, err)
	}
	return nil
}
