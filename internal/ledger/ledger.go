// Package ledger is what each command does: it finds the ledger, runs the
// command in one transaction of package store, and returns the result for the
// caller to print. It does not parse the command line and holds no SQL.
package ledger

import (
	"errors"
	"io"
	"io/fs"
	"os/exec"
	"syscall"

	"github.com/locusipse/planar/internal/jsontext"
	"github.com/locusipse/planar/internal/store"
)

// Env is what a command takes from its process.
type Env struct {
	// Cwd is the current directory, absolute.
	Cwd string
	// Stderr receives what a command reports while it goes on, and the
	// diagnostics of a failed child process.
	Stderr io.Writer
	// Lookup reads the environment, for Planar's home.
	Lookup func(string) (string, bool)
}

// The failures decided here. Their text is the name the command line prints.
const (
	ErrAlreadyHeldOrCompleted  = store.Error("AlreadyHeldOrCompleted")
	ErrAuthorityTransferred    = store.Error("AuthorityTransferred")
	ErrChildFailed             = store.Error("ChildFailed")
	ErrCycle                   = store.Error("Cycle")
	ErrEmptyFactName           = store.Error("EmptyFactName")
	ErrEmptyHolder             = store.Error("EmptyHolder")
	ErrHomeBackup              = store.Error("HomeBackupRequiresRestore")
	ErrImportRequiresEmpty     = store.Error("ImportRequiresEmptyLedger")
	ErrInvalidColumns          = store.Error("InvalidSnapshotColumns")
	ErrInvalidGeneration       = store.Error("InvalidGeneration")
	ErrInvalidHome             = store.Error("InvalidHome")
	ErrInvalidInteger          = store.Error("InvalidSnapshotInteger")
	ErrInvalidLeaseDuration    = store.Error("InvalidLeaseDuration")
	ErrInvalidLedgerUUID       = store.Error("InvalidLedgerUuid")
	ErrInvalidPlanarHome       = store.Error("InvalidPlanarHome")
	ErrInvalidList             = store.Error("InvalidSnapshotList")
	ErrInvalidSnapshot         = store.Error("InvalidSnapshot")
	ErrInvalidString           = store.Error("InvalidSnapshotString")
	ErrInvalidTable            = store.Error("InvalidSnapshotTable")
	ErrInvalidTimestamp        = store.Error("InvalidSnapshotTimestamp")
	ErrInvalidUTF8             = store.Error("InvalidUtf8")
	ErrInvalidValue            = store.Error("InvalidSnapshotValue")
	ErrLedgerNotFound          = store.Error("LedgerNotFound")
	ErrMissingField            = store.Error("MissingField")
	ErrMissingTable            = store.Error("MissingSnapshotTable")
	ErrNoSuchFact              = store.Error("NoSuchFact")
	ErrNonstandardHookDatabase = store.Error("NonstandardHookDatabase")
	ErrNotARepository          = store.Error("NotARepository")
	ErrNotTracked              = store.Error("NotTracked")
	ErrOverflow                = store.Error("Overflow")
	ErrPacketInsideLedger      = store.Error("PacketInsideLedger")
	ErrPreviousItemUnavailable = store.Error("PreviousItemUnavailable")
	ErrReceiptContentChanged   = store.Error("ReceiptContentChanged")
	ErrSameLedger              = store.Error("SameLedger")
	ErrUnexpectedToken         = store.Error("UnexpectedToken")
	ErrUnknownCommit           = store.Error("UnknownCommit")
	ErrUnknownTarget           = store.Error("UnknownTarget")
	ErrUnsafeExport            = store.Error("UnsafeExportDestination")
	ErrUnsafePacket            = store.Error("UnsafePacketDestination")
	ErrUnsupportedSnapshot     = store.Error("UnsupportedSnapshot")
	ErrUsage                   = store.Error("Usage")
	ErrUseComplete             = store.Error("UseComplete")
	ErrWrongDestination        = store.Error("WrongDestination")
)

var errnoNames = map[syscall.Errno]string{
	syscall.ENOENT:       "FileNotFound",
	syscall.EACCES:       "AccessDenied",
	syscall.EPERM:        "PermissionDenied",
	syscall.EISDIR:       "IsDir",
	syscall.ENOTDIR:      "NotDir",
	syscall.EEXIST:       "PathAlreadyExists",
	syscall.ENOSPC:       "NoSpaceLeft",
	syscall.EDQUOT:       "DiskQuota",
	syscall.EROFS:        "ReadOnlyFileSystem",
	syscall.ENAMETOOLONG: "NameTooLong",
	syscall.ELOOP:        "SymLinkLoop",
	syscall.EMFILE:       "ProcessFdQuotaExceeded",
	syscall.EIO:          "InputOutput",
	syscall.EILSEQ:       "BadPathName",
}

// ErrorName is the name the command line prints for err. A *store.DatabaseError
// is "Database"; the caller prints its message on a line before.
func ErrorName(err error) string {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		if name, ok := errnoNames[errno]; ok {
			return name
		}
		return "Unexpected"
	}
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		return "FileNotFound"
	}
	return err.Error()
}

// parseDocument reads a document the ledger built.
func parseDocument(text string) (jsontext.Value, error) { return jsontext.Parse([]byte(text)) }

// quoted is s as a JSON string.
func quoted(s string) string { return string(jsontext.AppendString(nil, s, false)) }
