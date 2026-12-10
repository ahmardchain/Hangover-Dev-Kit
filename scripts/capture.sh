#!/usr/bin/env bash
# capture.sh NAME -- <command...>
#
# Runs a command (normally a gnokey invocation) and records exactly what it
# printed, its exit code, the gnokey version and the UTC time into
# corpus/captures/NAME.txt. Nothing is edited afterwards: the corpus tests read
# these files as-is.
#
# HANGOVER_REMOTE_NOTE lets you record that -remote pointed at a local relay
# (see docs/VERIFIED.md, "Sandbox relay") instead of the public RPC URL.
set -u
name="$1"; shift
[ "$1" = "--" ] && shift
out="$(dirname "$0")/../corpus/captures/${name}.txt"
mkdir -p "$(dirname "$out")"
tmp="$(mktemp)"
"$@" >"$tmp" 2>&1
code=$?
{
  echo "# captured: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "# gnokey: ${HANGOVER_GNOKEY_VERSION:-unknown}"
  echo "# exit: $code"
  [ -n "${HANGOVER_REMOTE_NOTE:-}" ] && echo "# remote: ${HANGOVER_REMOTE_NOTE}"
  printf '# command:'
  for a in "$@"; do printf ' %q' "$a"; done
  echo
  echo "# ---- output ----"
  cat "$tmp"
} >"$out"
rm -f "$tmp"
echo "wrote $out (exit $code)"
