#!/bin/sh
# Compares the rules and paths `yomihon check` reports on the two fixture vaults
# with the lists kept here. Both vaults hold faults on purpose.
set -eu

cd "$(dirname "$0")/.."
tmp=$(mktemp -d "${TMPDIR:-/tmp}/yomihon-check-fixtures.XXXXXX")
trap 'rm -rf "$tmp"' 0 HUP INT TERM
go build -o "$tmp/yomihon" ./cmd/yomihon

compare() {
    "$tmp/yomihon" check --root "$1" --format json >"$tmp/found"
    sed -n 's/.*"rule_id":"\([^"]*\)".*"path":"\([^"]*\)".*/\1\t\2/p' "$tmp/found" | LC_ALL=C sort -u | diff -u "$2" - || {
        echo "check-fixtures: yomihon check --root $1 reports something other than $2" >&2
        exit 1
    }
}
compare .github/e2e/vault tools/check-fixtures.e2e-vault.expected
compare examples/vault tools/check-fixtures.examples-vault.expected
