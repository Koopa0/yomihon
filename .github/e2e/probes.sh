#!/usr/bin/env bash
# Runs every browser probe against a server that is already running (see
# serve.sh). One by hand: `node --import ./support/browser-language.mjs <probe>`
# inside serve.sh; the import pins the language the browser asks in.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
: "${YOMIHON_BASE:?probes.sh needs a running server; start it with serve.sh}"

failed=""
for probe in "$here"/*.mjs; do
  node --import "${here}/support/browser-language.mjs" "$probe" || failed+=" ${probe##*/}"
done
[ -z "$failed" ] || { echo "FAIL probes.sh: these failed:${failed}" >&2; exit 1; }
echo "probes.sh: all passed"
