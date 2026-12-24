package ledger

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Location is how a command line names its ledger: exactly one is set.
type Location struct {
	Directory, Database, Ledger *string
}

// Paths is where one ledger lives.
type Paths struct {
	File    string // the database file, canonical
	Parent  string // the directory holding it
	Dir     string // Parent for a ledger.db, otherwise <file>.receipts
	Pending string // pending commit receipts
	// Standard reports whether the file is named ledger.db.
	Standard bool
}

// abs is path as the operating system would read it from Cwd. It is not
// cleaned: "a/.." may cross a symbolic link.
func (e *Env) abs(path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return strings.TrimSuffix(e.Cwd, "/") + "/" + path
}

// resolve joins the parts lexically; an absolute part starts over.
func resolve(parts ...string) string {
	joined := ""
	for _, part := range parts {
		switch {
		case part == "":
		case filepath.IsAbs(part) || joined == "":
			joined = part
		default:
			joined += "/" + part
		}
	}
	return filepath.Clean(joined)
}

// dirname is the directory of path, and false when path names none.
func dirname(path string) (string, bool) {
	trimmed := strings.TrimRight(path, "/")
	slash := strings.LastIndexByte(trimmed, '/')
	switch {
	case trimmed == "" || slash < 0:
		return "", false
	case slash == 0:
		return "/", true
	}
	if parent := strings.TrimRight(trimmed[:slash], "/"); parent != "" {
		return parent, true
	}
	return "/", true
}

func basename(path string) string {
	trimmed := strings.TrimRight(path, "/")
	return trimmed[strings.LastIndexByte(trimmed, '/')+1:]
}

// evalSymlinks is filepath.EvalSymlinks, whose error for a loop of links is
// given its errno.
func evalSymlinks(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	var errno syscall.Errno
	if err != nil && !errors.As(err, &errno) {
		if _, cause := os.Stat(path); cause != nil {
			return "", cause
		}
	}
	return resolved, err
}

// canonical resolves the symbolic links of path, also when its final parts do
// not exist yet. A relative path none of whose parts exists is an error.
func (e *Env) canonical(path string) (string, error) {
	real, err := realPath(e.abs(path))
	if err == nil {
		return real, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	parent, ok := dirname(path)
	if !ok {
		return "", err
	}
	base, err := e.canonical(parent)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(base, "/") + "/" + basename(path), nil
}

// Paths resolves the ledger a location names against the current directory.
func (e *Env) Paths(at Location) (Paths, error) {
	directory, database := at.Directory, at.Database
	if directory == nil && database == nil {
		if at.Ledger == nil {
			return Paths{}, ErrUsage
		}
		if *at.Ledger == "" {
			return Paths{}, ErrLedgerNotFound
		}
		info, err := os.Stat(e.abs(*at.Ledger))
		switch {
		case errors.Is(err, syscall.ENOENT), errors.Is(err, syscall.ENOTDIR):
			return Paths{}, ErrLedgerNotFound
		case err != nil:
			return Paths{}, err
		case info.IsDir():
			directory = at.Ledger
		case info.Mode().IsRegular():
			database = at.Ledger
		default:
			return Paths{}, ErrLedgerNotFound
		}
	}
	var requested string
	if directory != nil {
		requested = resolve(e.Cwd, *directory, "ledger.db")
	} else {
		requested = resolve(e.Cwd, *database)
	}
	file, err := e.canonical(requested)
	if err != nil {
		return Paths{}, err
	}
	parent, ok := dirname(file)
	if !ok {
		return Paths{}, ErrUsage
	}
	p := Paths{File: file, Parent: parent, Dir: parent, Standard: basename(file) == "ledger.db"}
	if !p.Standard {
		p.Dir = file + ".receipts"
	}
	p.Pending = filepath.Join(p.Dir, "pending")
	return p, nil
}

func (p Paths) isDatabaseFile(path string) bool {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if path == p.File+suffix {
			return true
		}
	}
	return false
}

// packetPath resolves a transfer packet's destination and refuses one inside
// the ledger's directory or on the database and its side files.
func (e *Env) packetPath(p Paths, raw string) (string, error) {
	parent, ok := dirname(raw)
	if !ok {
		parent = "."
		if strings.HasPrefix(raw, "/") {
			parent = "/"
		}
	}
	base, err := e.canonical(parent)
	if err != nil {
		return "", err
	}
	packet := resolve(base, basename(raw))
	dest, err := e.canonical(packet)
	if err != nil {
		return "", err
	}
	if dest == p.Dir || strings.HasPrefix(dest, p.Dir+"/") {
		return "", ErrPacketInsideLedger
	}
	if p.isDatabaseFile(dest) {
		return "", ErrUnsafePacket
	}
	return packet, nil
}

// checkExportPath refuses a destination that is the database or a side file.
func (e *Env) checkExportPath(p Paths, dest string) error {
	resolved, err := e.canonical(resolve(e.Cwd, dest))
	if err != nil {
		return err
	}
	if p.isDatabaseFile(resolved) {
		return ErrUnsafeExport
	}
	return nil
}
