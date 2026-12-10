#!/usr/bin/env bash
# gno-test.sh: run `gno test` on Hangover's on-chain packages.
#
# The packages import gno.land/p/nt/{avl,uassert,...}/v0. gno resolves those
# from the workspace first, so this copies the gno examples workspace (from
# GNOROOT, a checkout of the release the network runs) to a temp dir, drops
# our packages in at their on-chain paths, and tests them there. Nothing is
# downloaded from a chain.
set -euo pipefail
cd "$(dirname "$0")/.."
GNO="${GNO:-gno}"
GNOROOT="${GNOROOT:?set GNOROOT to a gnolang/gno checkout (v1.8.1-rc.1)}"
ADDR="g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr"
ws="$(mktemp -d)"
trap 'chmod -R u+w "$ws" 2>/dev/null; rm -rf "$ws"' EXIT
cp -r "$GNOROOT/examples/." "$ws/"
chmod -R u+w "$ws" # files from the Go module cache are read-only
mkdir -p "$ws/gno.land/p/$ADDR" "$ws/gno.land/r/$ADDR"
cp -r onchain/p/whyfail "$ws/gno.land/p/$ADDR/whyfail"
cp -r onchain/r/casebook "$ws/gno.land/r/$ADDR/casebook"
cp -r onchain/r/hangoverdemo "$ws/gno.land/r/$ADDR/hangoverdemo" 2>/dev/null || true
cd "$ws"
"$GNO" lint "./gno.land/p/$ADDR/..." "./gno.land/r/$ADDR/..."
"$GNO" test -v "./gno.land/p/$ADDR/..." "./gno.land/r/$ADDR/..." "$@"
