# Ledger migrations

Add the next numbered pair here. Each version has a SQLx
`NNNN_description.up.sql` and `NNNN_description.down.sql`. The first two
pairs enroll the existing workspace tables and the ledger authority tables.
The third, `0003_worktree_clones`, maps the path a commit was recorded under
to the clone it belongs to. The fourth, `0004_tracked_repositories`, holds the
repositories the ledger scans and the branch heads their last scan saw; the
fifth, `0005_facts`, holds the facts that sources state and the drift between
them; the sixth, `0006_registry`, holds the registry of projects. None of
these three is part of the workspace export, which stays at format version 1.
They retain existing data when applied to a marked v2 ledger. The legacy
directory contains the one-time conversion of the earlier workspace
event format. The binary recognizes the original workspace DDL before applying
the conversion and numbered migrations in a single transaction. The
original workspace launcher is the source of the v1 schema fixture
([workspace_v1.sql](../internal/store/sql/workspace_v1.sql)).

A normal ledger open validates the applied prefix in `_sqlx_migrations`
and applies pending up scripts in a write transaction. The checksum is
SHA-384 over the original bytes of the up script. The SQLite application
ID and `user_version` identify the ledger format; the migration history
records individual schema changes.

Use `planar --directory DIR migrate up` to apply pending versions explicitly.
`planar --directory DIR migrate down` reverts one recorded version. **The
baseline down scripts drop tables and their data.** Use a disposable database
to exercise them. A subsequent ordinary ledger command applies pending up
scripts again.

Run `make sql-lint test sqlx-test` from the repository root. The SQLx test
requires the SQLite-enabled `sqlx` CLI. The binary
embeds both scripts of every pair and runs without a migrations directory.
