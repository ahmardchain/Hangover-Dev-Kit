#!/usr/bin/env bash
# local-e2e.sh: deploy whyfail, casebook and hangoverdemo to a local node,
# trigger a structured whyfail panic on chain and in simulation, add a
# casebook entry for it, and capture everything for corpus/.
set -u
cd "$(dirname "$0")/.."
GNOKEY="${GNOKEY:-gnokey}"
KEYHOME="${KEYHOME:-$HOME/.hangover-gnokey}"
KEY="${KEY:-hangover-test}"
REMOTE="${REMOTE:-http://127.0.0.1:26657}"
CHAIN="${CHAIN:-hangover-local}"
A=g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr
export HANGOVER_GNOKEY_VERSION="${HANGOVER_GNOKEY_VERSION:-v1.8.1-rc.1}"
export HANGOVER_REMOTE_NOTE="local gnoland v1.8.1-rc.1, chain-id $CHAIN (permissionless code policy)"
G="-gas-fee 30000ugnot -gas-wanted 30000000 -max-deposit 50000000ugnot -chainid $CHAIN -remote $REMOTE"
k() { echo "" | "$GNOKEY" "$@" -home "$KEYHOME" -insecure-password-stdin "$KEY"; }
cap() { name="$1"; shift; echo "" | scripts/capture.sh "local-$name" -- "$GNOKEY" "$@" -home "$KEYHOME" -insecure-password-stdin "$KEY"; }

k maketx addpkg -pkgpath gno.land/p/$A/whyfail -pkgdir onchain/p/whyfail $G
k maketx addpkg -pkgpath gno.land/r/$A/casebook -pkgdir onchain/r/casebook $G
k maketx addpkg -pkgpath gno.land/r/$A/hangoverdemo -pkgdir onchain/r/hangoverdemo $G
k maketx call -pkgpath gno.land/r/$A/hangoverdemo -func Claim $G
# a structured panic caught by simulation (bad_amount)
cap whyfail-sim maketx call -pkgpath gno.land/r/$A/hangoverdemo -func Tip -args 0 $G
# the same on chain, so there is a tx hash
cap whyfail-onchain maketx call -pkgpath gno.land/r/$A/hangoverdemo -func Tip -args 500 -simulate skip $G
# a casebook entry for that signature, then a lookup
k maketx call -pkgpath gno.land/r/$A/casebook -func Add -send 100000ugnot \
  -args "whyfail|gno.land/r/$A/hangoverdemo|Tip|bad_amount" \
  -args "Tip takes a count of tips from 1 to 100; larger or smaller counts are refused." \
  -args "Pass -args with a number from 1 to 100, e.g. -args 5." $G
