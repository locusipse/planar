package ledger

import (
	"bytes"
	"os"
	"syscall"
	"unsafe"
)

// getPath is the fcntl command that names an open file as the file system
// holds it, with the stored case of each part.
const getPath = 50

// realPath is the canonical name of an existing file.
func realPath(path string) (string, error) {
	resolved, err := evalSymlinks(path)
	if err != nil {
		return "", err
	}
	// Without permission to open, the links resolved are the best there is.
	file, err := os.OpenFile(resolved, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return resolved, nil
	}
	defer file.Close()
	var buffer [1024]byte
	if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, file.Fd(), getPath, uintptr(unsafe.Pointer(&buffer[0]))); errno != 0 {
		return resolved, nil
	}
	if end := bytes.IndexByte(buffer[:], 0); end > 0 {
		return string(buffer[:end]), nil
	}
	return resolved, nil
}
