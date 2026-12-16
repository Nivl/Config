package sync

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

// renameExcl is renameat2 with RENAME_NOREPLACE.
func renameExcl(from, to string) error {
	err := unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOTSUP) {
		return errNoExclRename
	}
	if err != nil {
		return fmt.Errorf("renameat2 %s -> %s: %w", from, to, err)
	}
	return nil
}
