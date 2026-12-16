package sync

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

// renameExcl is renamex_np with RENAME_EXCL.
func renameExcl(from, to string) error {
	err := unix.RenamexNp(from, to, unix.RENAME_EXCL)
	if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EINVAL) {
		return errNoExclRename
	}
	if err != nil {
		return fmt.Errorf("renamex_np %s -> %s: %w", from, to, err)
	}
	return nil
}
