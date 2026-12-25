package store

import (
	"crypto/sha512"
	_ "embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/locusipse/planar/migrations"
)

var (
	// bootstrap creates the migration history table that SQLx reads.
	//
	//go:embed sql/sqlx.sql
	bootstrap string
	// workspaceSchema is the schema of a legacy workspace database.
	//
	//go:embed sql/workspace_v1.sql
	workspaceSchema string
)

// signatureQuery is the stored definition of every user object, so that a
// custom trigger or table is never discarded by the legacy upgrade.
const signatureQuery = "SELECT group_concat(sql, char(10)) FROM " +
	"(SELECT sql FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*' ORDER BY name)"

type migration struct {
	version     int
	description string
	checksum    string
	up, down    string
}

var (
	scripts       = catalog(migrations.Files)
	legacyPrepare = read(migrations.Files, "legacy/workspace_v1.prepare.sql")
	legacyFinish  = read(migrations.Files, "legacy/workspace_v1.finish.sql")
)

func read(files fs.FS, name string) string {
	data, err := fs.ReadFile(files, name)
	if err != nil {
		panic(err)
	}
	return string(data)
}

// catalog reads the numbered pairs. The files are part of the program, so a
// defect in them is a panic.
func catalog(files fs.FS) []migration {
	pattern := regexp.MustCompile(`^(\d{4})_([a-z][a-z0-9_]+)\.(up|down)\.sql$`)
	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		panic(err)
	}
	slices.Sort(names)
	var result []migration
	for _, name := range names {
		match := pattern.FindStringSubmatch(name)
		if match == nil {
			panic("invalid migration filename: " + name)
		}
		version, _ := strconv.Atoi(match[1])
		description := strings.ReplaceAll(match[2], "_", " ")
		if version == len(result)+1 {
			result = append(result, migration{version: version, description: description})
		} else if version != len(result) || version == 0 {
			panic("migrations are not contiguous at " + name)
		} else if result[version-1].description != description {
			panic("two migrations have one number: " + name)
		}
		entry := &result[version-1]
		script := read(files, name)
		if match[3] == "down" {
			entry.down = script
			continue
		}
		sum := sha512.Sum384([]byte(script))
		entry.up, entry.checksum = script, hex.EncodeToString(sum[:])
	}
	for _, entry := range result {
		if entry.up == "" || entry.down == "" {
			panic(fmt.Sprintf("migration %d is not a pair", entry.version))
		}
	}
	if len(result) == 0 {
		panic("missing migrations")
	}
	return result
}

// migrate validates the whole applied prefix before it runs any script, then
// applies the pending ones, or with down reverts the latest.
func (l *Ledger) migrate(down bool) error {
	if err := l.exec(bootstrap); err != nil {
		return err
	}
	applied, err := l.scalar("SELECT count(*) FROM _sqlx_migrations")
	if err != nil {
		return err
	}
	count, err := strconv.Atoi(applied)
	if err != nil {
		return err
	}
	if count > len(scripts) {
		return ErrUnknownMigration
	}
	for _, script := range scripts[:count] {
		saved, err := l.scalar("SELECT lower(hex(checksum)) FROM _sqlx_migrations WHERE version=? AND success=1",
			strconv.Itoa(script.version))
		if err != nil {
			return err
		}
		if saved != script.checksum {
			return ErrMigrationHistoryMismatch
		}
	}
	if down {
		if count == 0 {
			return ErrNoAppliedMigration
		}
		if err := l.exec(scripts[count-1].down); err != nil {
			return err
		}
		return l.run("DELETE FROM _sqlx_migrations WHERE version=?", applied)
	}
	for _, script := range scripts[count:] {
		start := time.Now()
		if err := l.exec(script.up); err != nil {
			return err
		}
		l.addedRegistry = l.addedRegistry || script.description == "registry"
		if err := l.run("INSERT INTO _sqlx_migrations(version,description,success,checksum,execution_time) VALUES (?,?,1,unhex(?),?)",
			strconv.Itoa(script.version), script.description, script.checksum,
			strconv.FormatInt(time.Since(start).Nanoseconds(), 10)); err != nil {
			return err
		}
	}
	return nil
}

func legacySignature() (string, error) {
	reference, err := connect(":memory:")
	if err != nil {
		return "", err
	}
	defer reference.Close()
	if err := reference.exec(workspaceSchema); err != nil {
		return "", err
	}
	return reference.scalar(signatureQuery)
}

func (l *Ledger) prepareLegacy() error {
	want, err := legacySignature()
	if err != nil {
		return err
	}
	got, err := l.scalar(signatureQuery)
	if err != nil {
		return err
	}
	if got != want {
		return ErrUnrecognizedLedger
	}
	broken, err := l.found("SELECT 1 FROM pragma_foreign_key_check LIMIT 1")
	if err != nil {
		return err
	}
	if broken {
		return ErrInvalidLegacyReference
	}
	return l.exec(legacyPrepare)
}

func (l *Ledger) finishLegacy() error { return l.exec(legacyFinish) }
