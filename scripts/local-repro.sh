#!/usr/bin/env bash
# local-repro.sh: reproduce the failure classes that need a funded key on a
# local gnoland node built from the same release Onyx runs (v1.8.1-rc.1).
#
# Start the node first (see docs/VERIFIED.md "Local node"):
#   gnoland start -lazy -skip-failing-genesis-txs -chainid hangover-local \
#     -genesis-balances-file balances.txt   # with your test address appended
#
# Env: GNOKEY (binary), KEYHOME (gnokey -home), KEY (key name), REMOTE.
# Every run is written verbatim to corpus/captures/local-*.txt by capture.sh.
set -u
cd "$(dirname "$0")/.."
GNOKEY="${GNOKEY:-gnokey}"
KEYHOME="${KEYHOME:-$HOME/.hangover-gnokey}"
KEY="${KEY:-hangover-test}"
REMOTE="${REMOTE:-http://127.0.0.1:26657}"
CHAIN="${CHAIN:-hangover-local}"
ADDR="$($GNOKEY list -home "$KEYHOME" | sed -n "s/.*$KEY (local) - addr: \(g1[0-9a-z]*\).*/\1/p" | head -1)"
export HANGOVER_GNOKEY_VERSION="${HANGOVER_GNOKEY_VERSION:-$($GNOKEY version 2>/dev/null || echo v1.8.1-rc.1)}"
export HANGOVER_REMOTE_NOTE="local gnoland v1.8.1-rc.1, chain-id $CHAIN (permissionless code policy)"
RUN="${RUN:-$(date +%s)}" # makes package paths unique per run

cap() { name="$1"; shift; echo "" | scripts/capture.sh "local-$name" -- "$GNOKEY" "$@" -home "$KEYHOME" -insecure-password-stdin "$KEY"; }
P="gno.land/r/$ADDR/run$RUN/counter"

# 1. out of gas, caught by gnokey's default simulation (nothing charged)
cap addpkg-oog-simulated maketx addpkg -pkgpath "$P" -pkgdir testdata/pkgs/counter \
  -gas-fee 1000ugnot -gas-wanted 1000000 -chainid "$CHAIN" -remote "$REMOTE"
# 2. out of gas, on chain (-simulate skip): a real failed tx with a hash
cap addpkg-oog-onchain maketx addpkg -pkgpath "$P" -pkgdir testdata/pkgs/counter \
  -gas-fee 1000ugnot -gas-wanted 1000000 -simulate skip -chainid "$CHAIN" -remote "$REMOTE"
# 3. insufficient fee: 1ugnot for 10M gas
cap addpkg-fee maketx addpkg -pkgpath "$P" -pkgdir testdata/pkgs/counter \
  -gas-fee 1ugnot -gas-wanted 10000000 -chainid "$CHAIN" -remote "$REMOTE"
# 4. storage deposit cap too low
cap addpkg-deposit maketx addpkg -pkgpath "$P" -pkgdir testdata/pkgs/counter \
  -gas-fee 10000ugnot -gas-wanted 10000000 -max-deposit 1000ugnot -chainid "$CHAIN" -remote "$REMOTE"
# 5. wrong chain id: the signature is over the wrong chain
cap addpkg-chainid maketx addpkg -pkgpath "$P" -pkgdir testdata/pkgs/counter \
  -gas-fee 10000ugnot -gas-wanted 10000000 -chainid onyx-1 -remote "$REMOTE"
# 6. a compile error from an old API (banker.NewBanker arity)
cap addpkg-typecheck maketx addpkg -pkgpath "gno.land/r/$ADDR/run$RUN/bankerarity" -pkgdir testdata/migrations/bankerarity \
  -gas-fee 10000ugnot -gas-wanted 10000000 -chainid "$CHAIN" -remote "$REMOTE"
# 7. success (sized by hand here; hangover fix sizes it in corpus/ cases)
cap addpkg-ok maketx addpkg -pkgpath "$P" -pkgdir testdata/pkgs/counter \
  -gas-fee 10000ugnot -gas-wanted 10000000 -max-deposit 10000000ugnot -chainid "$CHAIN" -remote "$REMOTE"
# 8. the same path again
cap addpkg-exists maketx addpkg -pkgpath "$P" -pkgdir testdata/pkgs/counter \
  -gas-fee 10000ugnot -gas-wanted 10000000 -chainid "$CHAIN" -remote "$REMOTE"
# 9. a realm panic, caught in simulation
cap call-panic maketx call -pkgpath "$P" -func Inc -args 0 \
  -gas-fee 10000ugnot -gas-wanted 10000000 -chainid "$CHAIN" -remote "$REMOTE"
# 10. a realm panic on chain
cap call-panic-onchain maketx call -pkgpath "$P" -func Inc -args -5 -simulate skip \
  -gas-fee 10000ugnot -gas-wanted 10000000 -chainid "$CHAIN" -remote "$REMOTE"
# 11. fee larger than the balance
cap send-funds maketx send -to "$ADDR" -send 1ugnot \
  -gas-fee 99999999999999ugnot -gas-wanted 1000000 -chainid "$CHAIN" -remote "$REMOTE"
echo "package path used: $P"
