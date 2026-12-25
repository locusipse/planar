package store

import (
	"bytes"
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const root = "../.."

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		var database *DatabaseError
		if errors.As(err, &database) {
			t.Fatalf("database: %s", database.Message)
		}
		t.Fatal(err)
	}
}

func value(t testing.TB, l *Ledger, query string, params ...string) string {
	t.Helper()
	got, err := l.scalar(query, params...)
	must(t, err)
	return got
}

// raw edits a database file outside the version checks.
func raw(t testing.TB, file, script string) {
	t.Helper()
	l, err := connect(file)
	must(t, err)
	defer l.Close()
	must(t, l.exec(script))
}

func open(t testing.TB, file string) *Ledger {
	t.Helper()
	l, err := Open(file, false)
	must(t, err)
	t.Cleanup(func() { l.Close() })
	return l
}

// create makes an empty, committed ledger.
func create(t testing.TB) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "sub", "ledger.db")
	l := open(t, file)
	must(t, l.Commit())
	must(t, l.Close())
	return file
}

const schemaQuery = "SELECT json_group_array(json_array(type,name,sql)) FROM (SELECT * FROM sqlite_schema ORDER BY name)"

const historyQuery = "SELECT json_group_array(json_array(version,description,success,hex(checksum))) FROM _sqlx_migrations"

func TestFreshLedger(t *testing.T) {
	l := open(t, create(t))
	for query, want := range map[string]string{
		"PRAGMA user_version":                   "2",
		"PRAGMA application_id":                 "1347178066",
		"PRAGMA foreign_keys":                   "1",
		"PRAGMA journal_mode":                   "delete",
		"PRAGMA synchronous":                    "2",
		"PRAGMA auto_vacuum":                    "0",
		"SELECT count(*) FROM _sqlx_migrations": "5",
	} {
		if got := value(t, l, query); got != want {
			t.Errorf("%s = %q, want %q", query, got, want)
		}
	}
}

func TestOnlyStoreImportsTheDriver(t *testing.T) {
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "vendor", "extern", "zig-out", ".zig-cache":
				return filepath.SkipDir
			}
			if path == filepath.Join(root, "internal", "store") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			name := strings.Trim(spec.Path.Value, `"`)
			if strings.HasPrefix(name, "github.com/ncruces/") || strings.HasPrefix(name, "database/sql") {
				t.Errorf("%s imports %s; only internal/store may", path, name)
			}
		}
		return nil
	})
	must(t, err)
}

// The copies embedded here must not drift from the files the other programs
// read, for as long as those exist.
func TestEmbeddedCopies(t *testing.T) {
	for copied, source := range map[string]string{
		"record_commits.sql": "native/record_commits.sql",
		"sqlx.sql":           "ledger/sqlx.sql",
		"workspace_v1.sql":   "ledger/fixtures/workspace_v1.sql",
	} {
		want, err := os.ReadFile(filepath.Join(root, source))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		must(t, err)
		got, err := os.ReadFile(filepath.Join("sql", copied))
		must(t, err)
		if !bytes.Equal(got, want) {
			t.Errorf("sql/%s differs from %s", copied, source)
		}
	}
}

// The query files are the originals with every JSON subquery wrapped in json():
// the driver's SQLite does not carry the JSON subtype out of a subquery.
func TestQueryCopies(t *testing.T) {
	spaces := func(b []byte) string { return strings.Join(strings.Fields(string(b)), " ") }
	for _, name := range []string{"rows.sql", "orient.sql", "export.sql", "packet.sql", "facts.sql"} {
		want, err := os.ReadFile(filepath.Join(root, "native", name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		must(t, err)
		got, err := os.ReadFile(filepath.Join("sql", name))
		must(t, err)
		if unwrap(spaces(got)) != unwrap(spaces(want)) {
			t.Errorf("sql/%s differs from native/%s", name, name)
		}
	}
}

// unwrap removes each json( ) around a parenthesised subquery.
func unwrap(sql string) string {
	for {
		start := strings.Index(sql, "json((")
		if start < 0 {
			return sql
		}
		depth := 0
		for i := start + len("json"); i < len(sql); i++ {
			switch sql[i] {
			case '(':
				depth++
			case ')':
				depth--
			}
			if depth == 0 {
				sql = sql[:start] + sql[start+len("json("):i] + sql[i+1:]
				break
			}
		}
	}
}

func refused(t *testing.T, file string, down bool, want error) {
	t.Helper()
	before, err := os.ReadFile(file)
	must(t, err)
	l, err := Open(file, down)
	if err == nil {
		l.Close()
	}
	if !errors.Is(err, want) {
		t.Fatalf("Open = %v, want %v", err, want)
	}
	after, err := os.ReadFile(file)
	must(t, err)
	if !bytes.Equal(before, after) {
		t.Errorf("a refused open changed the file")
	}
}

func TestRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		script string
		want   error
	}{
		"newer version":       {"PRAGMA user_version=3", ErrUnsupportedLedger},
		"another application": {"PRAGMA application_id=7", ErrUnsupportedLedger},
		"newer migration": {"INSERT INTO _sqlx_migrations(version,description,success,checksum,execution_time) VALUES(6,'x',1,x'00',0)",
			ErrUnknownMigration},
		"changed migration": {"UPDATE _sqlx_migrations SET checksum=x'00' WHERE version=3", ErrMigrationHistoryMismatch},
		"failed migration":  {"UPDATE _sqlx_migrations SET success=0 WHERE version=5", ErrMigrationHistoryMismatch},
	} {
		t.Run(name, func(t *testing.T) {
			file := create(t)
			raw(t, file, c.script)
			refused(t, file, false, c.want)
		})
	}
	t.Run("foreign database", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "ledger.db")
		raw(t, file, "CREATE TABLE captured_commits(x)")
		refused(t, file, false, ErrUnrecognizedLedger)
		refused(t, file, true, ErrUnrecognizedLedger)
	})
}

func TestDown(t *testing.T) {
	file := create(t)
	for want := 4; want >= 0; want-- {
		l, err := Open(file, true)
		must(t, err)
		if got := value(t, l, "SELECT count(*) FROM _sqlx_migrations"); got != string(rune('0'+want)) {
			t.Fatalf("applied = %s, want %d", got, want)
		}
		must(t, l.Commit())
		must(t, l.Close())
	}
	refused(t, file, true, ErrNoAppliedMigration)
	l := open(t, file)
	if got := value(t, l, "SELECT count(*) FROM _sqlx_migrations"); got != "5" {
		t.Errorf("applied after up = %s", got)
	}
}

func TestDatabaseErrors(t *testing.T) {
	dir := t.TempDir()
	junk := filepath.Join(dir, "junk.db")
	must(t, os.WriteFile(junk, []byte(strings.Repeat("junk\n", 100)), 0o600))
	check := func(err error, want string) {
		t.Helper()
		var database *DatabaseError
		if !errors.As(err, &database) || database.Message != want || err.Error() != "Database" {
			t.Errorf("error = %#v, want message %q", err, want)
		}
	}
	_, err := Open(junk, false)
	check(err, "file is not a database")
	_, err = Open(dir, false)
	check(err, "unable to open database file")

	l := open(t, create(t))
	must(t, l.SetHome("a"))
	check(l.SetHome("b"), "UNIQUE constraint failed: settings.key")
	check(l.exec("SELECT nope"), "no such column: nope")
	_, err = l.scalar("INSERT INTO events(time,actor,summary,work_item_id) VALUES('t','a','s',9)")
	check(err, "FOREIGN KEY constraint failed")
}

func TestCloseRollsBack(t *testing.T) {
	file := create(t)
	l := open(t, file)
	must(t, l.SetFact("k", "s", "v", false))
	must(t, l.Close())
	got, err := open(t, file).Facts("", false)
	must(t, err)
	if got != "[]" {
		t.Errorf("facts = %s", got)
	}
}

func TestSavepoint(t *testing.T) {
	l := open(t, create(t))
	boom := errors.New("boom")
	err := l.Savepoint(func() error {
		must(t, l.AddRepository("/a"))
		return boom
	})
	if err != boom {
		t.Fatalf("Savepoint = %v", err)
	}
	must(t, l.Savepoint(func() error { return l.AddRepository("/b") }))
	if got := value(t, l, "SELECT group_concat(clone) FROM repositories"); got != "/b" {
		t.Errorf("repositories = %q", got)
	}
}

const legacyRows = `
INSERT INTO work_items VALUES(1,'old "é"','active','["/r"]','[]','go','2020-01-01T00:00:00Z','2020-01-01T00:00:00Z');
INSERT INTO events VALUES(1,'2020-01-01T00:00:00Z','/r','main','abc','claude','did',1);
INSERT INTO events VALUES(2,'2020-01-02T00:00:00Z',NULL,NULL,NULL,'human','note',NULL);
INSERT INTO links VALUES(1,1,'adr','docs/a.md','2020-01-01T00:00:00Z');
PRAGMA user_version=1;`

func legacy(t *testing.T, extra string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "ledger.db")
	schema, err := os.ReadFile(filepath.Join("sql", "workspace_v1.sql"))
	must(t, err)
	raw(t, file, string(schema)+legacyRows+extra)
	return file
}

func TestLegacyUpgrade(t *testing.T) {
	file := legacy(t, "")
	refused(t, file, true, ErrNoAppliedMigration)
	l := open(t, file)
	must(t, l.Commit())
	got, err := l.Export()
	must(t, err)
	for _, want := range []string{`"old \"é\""`, `"abc"`, `"note"`, `"docs/a.md"`} {
		if !strings.Contains(got, want) {
			t.Errorf("export lacks %s: %s", want, got)
		}
	}
	fresh := open(t, create(t))
	if a, b := value(t, l, "PRAGMA user_version"), value(t, fresh, "PRAGMA user_version"); a != b {
		t.Errorf("user_version %s, want %s", a, b)
	}
	if value(t, l, "PRAGMA application_id") != "1347178066" {
		t.Error("application_id not set")
	}
}

func TestLegacyRefusals(t *testing.T) {
	refused(t, legacy(t, "CREATE TRIGGER t AFTER INSERT ON events BEGIN SELECT 1; END;"), false, ErrUnrecognizedLedger)
	refused(t, legacy(t, "PRAGMA foreign_keys=OFF; INSERT INTO links VALUES(2,9,'adr','x','t');"), false, ErrInvalidLegacyReference)
}
