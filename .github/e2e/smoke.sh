#!/usr/bin/env bash
# Asserts that each page answers on a running server, and that the server
# listens on loopback and nowhere else.
#
#   bash .github/e2e/serve.sh ./bin/yomihon 0 -- bash .github/e2e/smoke.sh
set -euo pipefail

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

base="${YOMIHON_BASE:?smoke.sh needs a running server; start it with serve.sh}"
port="${YOMIHON_PORT:?smoke.sh needs a running server; start it with serve.sh}"

# answers fetches a page, which must hold the words given.
answers() {
  local body
  body="$(curl -fsS "${base}$1")" || fail "GET $1 did not succeed"
  grep -qF -- "${2:-<title>}" <<<"$body" || fail "GET $1 has no $2"
}
for path in / /courses /indexes /courses/Maps/study.md /notes/Notes/out-of-contract.md; do answers "$path"; done
answers /notes/Notes/alpha.md 'mentions a tortoise'
answers '/search?q=tortoise' 'href="/notes/Notes/alpha.md'
echo "ok: the pages answer"

# Every address the port is listened on, one a line. On Linux the fourth column
# of ss is the local address; on macOS the ninth of lsof is.
if command -v ss >/dev/null 2>&1; then
  addresses="$(ss -ltnH | awk '{ print $4 }')"
elif command -v lsof >/dev/null 2>&1; then
  addresses="$(lsof -nP -iTCP:"$port" -sTCP:LISTEN | awk 'NR > 1 { print $9 }')"
else
  fail "neither ss nor lsof is available to inspect the listening socket"
fi
listening="$(grep -E ":${port}\$" <<<"$addresses" | sort -u || true)"
[ "$listening" = "127.0.0.1:${port}" ] || fail "the server listens on ${listening:-nothing}, want 127.0.0.1:${port} alone"
echo "ok: listening only on 127.0.0.1:${port}"
