#!/usr/bin/env bash
# Runs a command against a live yomihon server over a throwaway copy of the
# fixture vault, then stops the server.
#
#   serve.sh <yomihon-binary> <port> -- <command> [args...]
#
# Port 0 lets the system choose a free loopback port. The command runs with
# YOMIHON_BASE and YOMIHON_PORT, and its exit status becomes this script's. The
# server's log is printed only when something fails.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

if [ "$#" -lt 4 ] || [ "$3" != "--" ]; then
  echo "usage: serve.sh <yomihon-binary> <port> -- <command> [args...]" >&2
  exit 2
fi
bin="$1"
port="$2"
shift 3

work="$(mktemp -d "${TMPDIR:-/tmp}/yomihon-serve.XXXXXX")"
vault="$work/vault"
home="$work/home"
log="$work/server.log"
server_pid=""
# shellcheck disable=SC2329 # Invoked indirectly by the EXIT trap below.
cleanup() {
  if [ -n "$server_pid" ]; then
    kill "$server_pid" 2>/dev/null || true
    for _ in $(seq 1 70); do
      kill -0 "$server_pid" 2>/dev/null || break
      sleep 0.1
    done
    kill -KILL "$server_pid" 2>/dev/null || true
    wait "$server_pid" 2>/dev/null || true
  fi
  rm -rf "$work"
}
trap cleanup EXIT

fail() {
  echo "serve.sh: $*" >&2
  echo "--- server log ---" >&2
  cat "$log" >&2
  exit 1
}

# The screenshot target reads the example vault instead of the fixture.
cp -R "${YOMIHON_FIXTURE:-$here/vault}" "$vault"

# What the server keeps outside the vault goes under the configuration
# directory, so it is given a home of its own and never writes in the reader's.
mkdir -p "$home"
: >"$log"
HOME="$home" XDG_CONFIG_HOME="$home/.config" YOMIHON_PORT="$port" "$bin" serve "$vault" >"$log" 2>&1 &
server_pid=$!

# The address is read from the line the server writes once it has bound it, so
# that no other program holding the port is taken for it. Home answers 200 when
# the vault has been read.
bound=""
ready=""
for _ in $(seq 1 60); do
  kill -0 "$server_pid" 2>/dev/null || fail "the server exited before it answered"
  bound="$(sed -n 's/.*msg="yomihon serving" addr=127\.0\.0\.1:\([0-9][0-9]*\) .*/\1/p' "$log" | head -n 1)"
  if [ -n "$bound" ] && curl -s -o /dev/null -w '%{http_code}' --connect-timeout 1 --max-time 2 "http://127.0.0.1:${bound}/" | grep -qx 200; then
    ready=1
    break
  fi
  sleep 0.25
done
[ -n "$ready" ] || fail "Home never answered 200${bound:+ on port ${bound}}"

# Pages are served over a broken rules file too, and most of what the probes
# look for would be missing from them.
grep -qF 'msg="rules file loaded"' "$log" || fail "the vault's rules file did not load"

export YOMIHON_BASE="http://127.0.0.1:${bound}" YOMIHON_PORT="$bound"
# For the probes that change a note on disk, or place an approval that in use
# only a person at a terminal gives.
export YOMIHON_FIXTURE_ROOT="$vault" YOMIHON_FIXTURE_HOME="$home"
status=0
"$@" || status=$?
if [ "$status" -ne 0 ]; then
  echo "--- server log ---" >&2
  cat "$log" >&2
fi
exit "$status"
