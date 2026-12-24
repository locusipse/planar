package ledger

import (
	"os"
	"syscall"
)

// atomicFile writes data to a new file beside path, syncs it and then puts it
// at path with place. The new file is readable by its owner only.
func atomicFile(path string, data []byte, place func(old, new string) error) error {
	dir := "."
	if parent, ok := dirname(path); ok {
		dir = parent
	}
	// The name does not end in .json, so a drain never reads a partial receipt.
	file, err := os.CreateTemp(dir, ".planar-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	return place(file.Name(), path)
}

// writeJSON atomically writes document and a line break, replacing path.
func (e *Env) writeJSON(path, document string) error {
	if path == "" {
		return syscall.ENOENT
	}
	// os.Rename reports a directory in the way as if it existed; the system
	// call says what it is.
	return atomicFile(e.abs(path), []byte(document+"\n"), syscall.Rename)
}
