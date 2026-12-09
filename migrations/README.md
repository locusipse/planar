# Ledger migrations

Add the next numbered pair here. Each version has a SQLx
`NNNN_description.up.sql` and `NNNN_description.down.sql`. The first two
pairs enroll the existing workspace tables and the ledger authority tables.
They retain existing data when applied to a marked v2 ledger. The legacy
directory contains the one-time conversion shared by both CLIs for the earlier workspace
event format. The binary recognizes the original workspace DDL before applying
the conversion and numbered migrations in a single transaction. The
[original workspace launcher](https://github.com/locusipse/workspace/blob/b4fceb5d6f98b6e717b51715f1469e7f9a02a9f5/scripts/ledger.py)
is the source of the v1 schema fixture.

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

Run `make sql-lint native-test ledger-test sqlx-test` from the repository
root. The SQLx test requires the SQLite-enabled `sqlx` CLI. The binary
embeds both scripts of every pair and runs without a migrations directory.
