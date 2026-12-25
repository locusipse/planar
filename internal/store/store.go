// Package store is the only code that opens the ledger database or holds SQL.
// It opens a ledger inside a write transaction, checks its version, applies
// the migrations, and gives each statement the program runs a typed function.
//
// A Ledger is one connection with an open transaction. Nothing it changes is
// kept until Commit; Close without Commit rolls back. It is not safe for
// concurrent use.
package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ncruces/go-sqlite3"
)

// busyTimeout is how long a command waits for another's write lock.
const busyTimeout = 15 * time.Second

// Error is a failure of the ledger's own rules. Its text is the name the
// command line prints.
type Error string

func (e Error) Error() string { return string(e) }

// The failures the store itself decides.
const (
	ErrAmbiguousCommit          = Error("AmbiguousCommit")
	ErrClaimMismatch            = Error("ClaimMismatch")
	ErrEmptyQuery               = Error("EmptyQuery")
	ErrInvalidLegacyReference   = Error("InvalidLegacyReference")
	ErrMigrationHistoryMismatch = Error("MigrationHistoryMismatch")
	ErrNoAppliedMigration       = Error("NoAppliedMigration")
	ErrSyntax                   = Error("SyntaxError")
	ErrUnknownMigration         = Error("UnknownMigration")
	ErrUnknownWorkItem          = Error("UnknownWorkItem")
	ErrUnrecognizedLedger       = Error("UnrecognizedLedger")
	ErrUnsupportedLedger        = Error("UnsupportedLedger")
)

// DatabaseError is a failure SQLite reported. Its text is "Database"; Message
// is SQLite's own, which the command line prints on a line before it.
type DatabaseError struct{ Message string }

func (e *DatabaseError) Error() string { return "Database" }

func databaseError(err error) error {
	if err == nil {
		return nil
	}
	return &DatabaseError{Message: message(err)}
}

// message recovers SQLite's error message from the driver's error text, which
// is "sqlite3: <code string>[: <message>][: <system error>]".
func message(err error) string {
	text := err.Error()
	var full *sqlite3.Error
	code := ""
	if errors.As(err, &full) {
		code = full.ExtendedCode().Error()
		if system := full.Unwrap(); system != nil {
			text = strings.TrimSuffix(text, ": "+system.Error())
		}
	} else {
		var extended sqlite3.ExtendedErrorCode
		if errors.As(err, &extended) {
			code = extended.Error()
		}
	}
	if code != "" {
		if rest, ok := strings.CutPrefix(text, code+": "); ok {
			return rest
		}
	}
	return strings.TrimPrefix(text, "sqlite3: ")
}

// Ledger is an open ledger database.
type Ledger struct {
	conn          *sqlite3.Conn
	addedRegistry bool
}

// AddedRegistry reports that opening applied the migration that makes the
// registry, which the file holds only once that is committed.
func (l *Ledger) AddedRegistry() bool { return l.addedRegistry }

// MkdirAll is os.MkdirAll, except that a part that exists and is no directory,
// such as a link to nothing, is always ENOTDIR, and the root directory is
// refused: no ledger is kept there.
func MkdirAll(path string, perm os.FileMode) error {
	if path == "/" {
		return Error("BadPathName")
	}
	err := os.MkdirAll(path, perm)
	if errors.Is(err, syscall.EEXIST) {
		return &os.PathError{Op: "mkdir", Path: path, Err: syscall.ENOTDIR}
	}
	return err
}

// linkTarget is the file to open for file: where its links lead when they end
// at nothing, which the driver does not follow, else file itself.
func linkTarget(file string) string {
	if _, err := os.Readlink(file); err != nil {
		return file
	}
	if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
		return file
	}
	// As C SQLite resolves a name: part by part, ".." taking back the part
	// before it whether or not that exists, for at most 100 links.
	resolved, rest, links := "", strings.Split(file, "/"), 0
	for len(rest) > 0 {
		part := rest[0]
		rest = rest[1:]
		switch part {
		case "", ".":
		case "..":
			resolved = resolved[:max(strings.LastIndexByte(resolved, '/'), 0)]
		default:
			next, err := os.Readlink(resolved + "/" + part)
			if err != nil {
				resolved += "/" + part
				continue
			}
			if links++; links > 100 {
				return file
			}
			if filepath.IsAbs(next) {
				resolved = ""
			}
			rest = append(strings.Split(next, "/"), rest...)
		}
	}
	return resolved
}

// readOnly reports whether file may be read but not written.
func readOnly(file string) bool {
	writable, err := os.OpenFile(file, os.O_RDWR, 0)
	if err == nil {
		writable.Close()
		return false
	}
	if !errors.Is(err, fs.ErrPermission) && !errors.Is(err, syscall.EROFS) {
		return false
	}
	readable, err := os.Open(file)
	if err != nil {
		return false
	}
	readable.Close()
	return true
}

func connect(file string) (*Ledger, error) {
	file = linkTarget(file)
	conn, err := sqlite3.OpenFlags(file, sqlite3.OPEN_READWRITE|sqlite3.OPEN_CREATE)
	// The driver does not fall back to reading as C SQLite does. Opened to
	// read, the first write reports SQLite's own message.
	if err != nil && readOnly(file) {
		conn, err = sqlite3.OpenFlags(file, sqlite3.OPEN_READONLY)
	}
	if err != nil {
		return nil, databaseError(err)
	}
	l := &Ledger{conn: conn}
	if err := conn.BusyTimeout(busyTimeout); err != nil {
		conn.Close()
		return nil, databaseError(err)
	}
	return l, nil
}

// Open creates the ledger's directory and opens the database file inside
// BEGIN IMMEDIATE, after its version checks and migrations. With down it
// reverts the latest migration instead of applying the pending ones. The
// caller commits.
func Open(file string, down bool) (*Ledger, error) {
	if err := MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return nil, err
	}
	l, err := connect(file)
	if err != nil {
		return nil, err
	}
	if err := l.prepare(down); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

// prepare runs the checks of Open. The driver's SQLite is built with other
// defaults than a ledger file is written with: a new file must not use
// auto-vacuum, and triggers do not recurse.
func (l *Ledger) prepare(down bool) error {
	if err := l.exec("PRAGMA auto_vacuum=NONE; PRAGMA recursive_triggers=OFF; PRAGMA foreign_keys=ON; BEGIN IMMEDIATE"); err != nil {
		return err
	}
	version, err := l.scalar("PRAGMA user_version")
	if err != nil {
		return err
	}
	marker, err := l.scalar("PRAGMA application_id")
	if err != nil {
		return err
	}
	legacy := version == "1" && marker == "0"
	switch {
	case legacy:
		if down {
			return ErrNoAppliedMigration
		}
		if err := l.prepareLegacy(); err != nil {
			return err
		}
	case version == "0" && marker == "0":
		objects, err := l.scalar("SELECT count(*) FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*'")
		if err != nil {
			return err
		}
		if objects != "0" {
			return ErrUnrecognizedLedger
		}
	case version != "2" || marker != "1347178066":
		return ErrUnsupportedLedger
	}
	if err := l.migrate(down); err != nil {
		return err
	}
	if legacy {
		return l.finishLegacy()
	}
	return nil
}

// Close closes the database. An open transaction is rolled back.
func (l *Ledger) Close() error { return databaseError(l.conn.Close()) }

// Commit commits the open transaction.
func (l *Ledger) Commit() error { return l.exec("COMMIT") }

// Begin starts the next transaction after a Commit, immediate for a command
// that will change the ledger.
func (l *Ledger) Begin(immediate bool) error {
	if immediate {
		return l.exec("BEGIN IMMEDIATE")
	}
	return l.exec("BEGIN")
}

// Savepoint runs work and keeps its changes only if it returns nil.
func (l *Ledger) Savepoint(work func() error) error {
	if err := l.exec("SAVEPOINT scan"); err != nil {
		return err
	}
	if err := work(); err != nil {
		if undo := l.exec("ROLLBACK TO scan; RELEASE scan"); undo != nil {
			return undo
		}
		return err
	}
	return l.exec("RELEASE scan")
}

// exec runs every statement of script.
func (l *Ledger) exec(script string) error { return databaseError(l.conn.Exec(script)) }

// scalar runs the first statement of query with text parameters and returns
// the first column of its first row, or "" for NULL or no row.
func (l *Ledger) scalar(query string, params ...string) (string, error) {
	statement, _, err := l.conn.Prepare(query)
	if err != nil {
		return "", databaseError(err)
	}
	if statement == nil {
		return "", ErrEmptyQuery
	}
	defer statement.Close()
	for i, value := range params {
		if err := statement.BindText(i+1, value); err != nil {
			return "", databaseError(err)
		}
	}
	if statement.Step() {
		return statement.ColumnText(0), nil
	}
	return "", databaseError(statement.Err())
}

// run is scalar for a statement whose result is not wanted.
func (l *Ledger) run(query string, params ...string) error {
	_, err := l.scalar(query, params...)
	return err
}

// found reports whether query returns a non-empty value.
func (l *Ledger) found(query string, params ...string) (bool, error) {
	value, err := l.scalar(query, params...)
	return value != "", err
}
