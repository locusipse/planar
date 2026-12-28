#!/bin/sh
# notices.sh FILE
#
# Write FILE, the licences of the third-party code built into planar: the Go
# runtime and standard library of the toolchain that builds it, every module
# in vendor/modules.txt, and the texts in licenses/ for code that no vendored
# licence file covers. It fails on a module without a licence.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
say() { printf '%s: %s\n' "${0##*/}" "$*" >&2; }
die() { say "error: $*"; exit 1; }

[ $# -eq 1 ] || die "usage: notices.sh FILE"
# GO names the go program, "go" on PATH by default.
goroot=$(cd "$root" && "${GO:-go}" env GOROOT)
# The Go distribution keeps LICENSE in GOROOT; Homebrew keeps it one above.
golicence="$goroot/LICENSE"
[ -f "$golicence" ] || golicence="$goroot/../LICENSE"
[ -f "$golicence" ] || die "no Go LICENSE in or above $goroot"

# section TITLE FILE...
section() {
	printf '\n%s\n%s\n\n' '--------------------------------------------------------------------------------' "$1"
	shift
	cat "$@"
}

# module PATH VERSION: its licence files, or stop.
module() {
	m_path=$1 m_version=$2
	set --
	for f in "$root/vendor/$m_path"/LICENSE* "$root/vendor/$m_path"/LICENCE* \
		"$root/vendor/$m_path"/COPYING*; do
		if [ -f "$f" ]; then set -- "$@" "$f"; fi
	done
	[ $# -gt 0 ] || die "no licence for $m_path in vendor/"
	for f in "$root/vendor/$m_path"/NOTICE* "$root/vendor/$m_path"/PATENTS*; do
		if [ -f "$f" ]; then set -- "$@" "$f"; fi
	done
	section "$m_path $m_version" "$@"
}

# The SQLite text names the wasm2go version of one go-sqlite3-wasm release.
made=$(grep -o 'github\.com/ncruces/go-sqlite3-wasm/v6 v[0-9.]*[0-9]' "$root/licenses/third-party/sqlite.txt") || made=
grep -qxF "# $made" "$root/vendor/modules.txt" ||
	die "licenses/third-party/sqlite.txt is for another go-sqlite3-wasm than vendor/modules.txt holds"

tmp=$(mktemp "${TMPDIR:-/tmp}/notices.XXXXXX")
trap 'rm -f "$tmp"' EXIT INT TERM
{
	printf 'planar holds code of the following projects, each under its own licence.\n'
	section "The Go runtime and standard library" "$golicence" "$goroot/PATENTS"
	for d in "$goroot"/src/vendor/golang.org/x/*; do
		section "golang.org/x/${d##*/}, as the Go standard library holds it" "$d/LICENSE" "$d/PATENTS"
	done
	while read -r mark path version _; do
		[ "$mark" = "#" ] || continue
		module "$path" "$version"
	done <"$root/vendor/modules.txt"
	section "Unicode data, in the Go standard library and in modules above" "$root/licenses/third-party/unicode.txt"
	section "SQLite" "$root/licenses/third-party/sqlite.txt"
	section "Code copied into modules and the Go runtime" "$root/licenses/third-party/copied.txt"
} >"$tmp"
chmod 644 "$tmp"
mv "$tmp" "$1"
