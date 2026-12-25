# Check or install the post-commit hook without replacing an existing hook.
# setup_hooks.zig embeds this script for sh -c and passes the repository,
# Planar executable, ledger directory and preview flag (yes to check, no to install).
set -eu
repo=$1
binary=$2
directory=$3
preview=$4
git -C "$repo" rev-parse --git-dir >/dev/null
if git -C "$repo" config --get core.hooksPath >/dev/null; then
    echo 'planar: repository already has a hooks path' >&2
    exit 1
fi
hooks=$(git -C "$repo" rev-parse --path-format=absolute --git-path hooks)
hook=$hooks/post-commit
previous=$(git -C "$repo" config --get planar.ledgerDirectory) || [ "$?" = 1 ] || exit 1
if [ -n "$previous" ] && [ "$previous" != "$directory" ]; then
    echo 'planar: repository already records to a different ledger' >&2
    exit 1
fi
for existing in "$hooks"/*; do
    case "$existing" in *.sample|"$hook") continue ;; esac
    if [ -f "$existing" ] && [ -x "$existing" ]; then
        echo 'planar: repository already has active hooks' >&2
        exit 1
    fi
done
quote() { printf "'"; printf '%s' "$1" | sed "s/'/'\\\\''/g"; printf "'"; }
emit() {
    printf '#!/bin/sh\nexec '
    quote "$binary"
    printf ' --directory '
    quote "$directory"
    printf ' capture-head\n'
}
if [ -e "$hook" ] || [ -L "$hook" ]; then
    if ! { [ -f "$hook" ] && [ -x "$hook" ] && emit | cmp -s - "$hook"; }; then
        echo 'planar: existing post-commit hook differs' >&2
        exit 1
    fi
elif [ "$preview" = no ]; then
    mkdir -p "$hooks"
    tmp=$(mktemp "$hooks/.planar.XXXXXXXX")
    trap 'rm -f "$tmp"' EXIT
    emit > "$tmp"
    chmod 755 "$tmp"
    ln "$tmp" "$hook"
fi
printf '%s -> %s\n' "$repo" "$directory"
