//go:build !darwin && !linux

package sync

// renameExcl has no kernel support here, so renameNoReplace falls back
// to its Lstat check.
func renameExcl(_, _ string) error {
	return errNoExclRename
}
