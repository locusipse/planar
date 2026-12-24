//go:build !darwin

package ledger

// realPath is the canonical name of an existing file.
func realPath(path string) (string, error) { return evalSymlinks(path) }
