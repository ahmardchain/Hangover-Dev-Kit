#!/usr/bin/env bash
# local-fixes.sh: run the command Hangover suggested for each local failure
# and capture the result to corpus/captures/fixed-*.txt as success evidence.
# Needs the state left by local-repro.sh (RUN=2) and local-e2e.sh.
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
cap() { name="$1"; shift; echo "" | scripts/capture.sh "fixed-$name" -- "$GNOKEY" "$@" -home "$KEYHOME" -insecure-password-stdin "$KEY"; }
R="-chainid $CHAIN -remote $REMOTE"

# package_exists -> the /v2 path Hangover suggested
cap addpkg-exists maketx addpkg -pkgpath gno.land/r/$A/run2/counter/v2 -pkgdir testdata/pkgs/counter -gas-fee 10000ugnot -gas-wanted 10000000 $R
# name mismatch -> the path whose last element matches the package name
cap addpkg-name-mismatch maketx addpkg -pkgpath gno.land/r/$A/counter -pkgdir testdata/pkgs/counter -gas-fee 10000ugnot -gas-wanted 10000000 -max-deposit 10000000ugnot $R
# insufficient funds (fee far too high) -> the minimum fee
cap send-funds maketx send -to $A -send 1ugnot -gas-fee 1000ugnot -gas-wanted 1000000 $R
# realm panic (step must be positive) -> a positive step
cap call-panic maketx call -pkgpath gno.land/r/$A/run2/counter -func Inc -args 1 -gas-fee 10000ugnot -gas-wanted 10000000 $R
# whyfail bad_amount (n must be 1..100) -> n in range
cap whyfail maketx call -pkgpath gno.land/r/$A/hangoverdemo -func Tip -args 5 -gas-fee 10000ugnot -gas-wanted 10000000 $R
# insufficient fee -> 10000ugnot for 10M gas (Hangover's minimum)
cap addpkg-fee maketx addpkg -pkgpath gno.land/r/$A/run3/hello -pkgdir testdata/pkgs/hello -gas-fee 10000ugnot -gas-wanted 10000000 $R
