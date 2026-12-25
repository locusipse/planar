#!/bin/sh
# planar and SQLx apply and revert the same migration catalog, with the same
# SHA-384 checksums. Run from the repository root: sh tests/sqlx.sh <planar>
set -eu
binary=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
source=$(pwd)/migrations
directory=$(mktemp -d)
trap 'rm -rf "$directory"' EXIT
cd "$directory"
db=$directory/ledger.db
touch "$db"
export DATABASE_URL="sqlite://$db"
sqlx migrate run --source "$source"
"$binary" --database "$db" new preserved --next resume
sqlx migrate revert --source "$source"
"$binary" --database "$db" migrate up
"$binary" --database "$db" migrate down
sqlx migrate run --source "$source"
"$binary" --database "$db" list | grep -F preserved
"$binary" --database "$db" migrate down
"$binary" --database "$db" migrate down
"$binary" --database "$db" migrate up
sqlx migrate info --source "$source"
