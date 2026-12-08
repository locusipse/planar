# SQLite

`sqlite3.c.gz` contains the SQLite 3.53.3 amalgamation. Its header identifies
Fossil check-in `d4c0e51e4aeb96955b99185ab9cde75c339e`. The uncompressed
file's SHA-256 is
`87497ab605bedd0dbee27a209c1eeff8c89b229b13f921a7efdbb81a13f779fd`.

The Makefile decompresses it and links the object directly into Planar with
loadable extensions disabled. To refresh it, compare the upstream source ID,
record the uncompressed digest, compress with `gzip -n`, rebuild and run
the native and reference ledger tests. See the [upstream check-in](https://sqlite.org/src/info/d4c0e51e4aeb96955b99185ab9cde75c339e)
and [SQLite public domain dedication](https://sqlite.org/copyright.html).
