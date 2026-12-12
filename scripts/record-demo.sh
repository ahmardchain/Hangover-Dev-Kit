#!/usr/bin/env bash
# record-demo.sh: records docs/img/demo.gif and docs/img/demo.mp4 from
# docs/demo.tape with charmbracelet/vhs, against Onyx, in real time.
#
#   P=gno.land/r/<your-address>/tipjar/v3 scripts/record-demo.sh
#
# P must be a free path ending in /tipjar or /tipjar/vN under your address
# (each recording deploys there once). Needs: vhs, ttyd, ffmpeg, hangover and
# gnokey on PATH, a key named hangover-test in $GNOHOME (empty password,
# funded from faucet.gno.land). ONYX defaults to the public Onyx RPC; set it
# to a relay if your machine cannot reach it directly.
set -euo pipefail
: "${P:?set P to a fresh package path ending in /tipjar or /tipjar/vN}"
export P
export D=${D:-gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/hangoverdemo}
export ONYX=${ONYX:-https://rpc.onyx.testnets.gno.land:443}
root=$(cd "$(dirname "$0")/.." && pwd)
DEMO_DIR=$(mktemp -d)
export DEMO_DIR
mkdir "$DEMO_DIR/tipjar"
cp "$root/examples/tipjar/tipjar.gno" "$DEMO_DIR/tipjar/"
printf 'module = "%s"\ngno = "0.9"\n' "$P" >"$DEMO_DIR/tipjar/gnomod.toml"
short() { sed -E 's/(g1.{4}).{30}(.{4})/\1…\2/' <<<"$1"; }
cat >"$DEMO_DIR/setup.sh" <<EOF
cd "$DEMO_DIR"
export PS1='\$ '
clear
printf '\e[2m# real run on Onyx (onyx-1) with hangover-test, a faucet-funded test key\n'
printf '# P=%s   D=%s\n' "$(short "$P")" "$(short "$D")"
printf '# ONYX=%s %s\e[0m\n' "$ONYX" "${ONYX_NOTE:-}"
EOF
cd "$root"
vhs "${TAPE:-docs/demo.tape}"
ls -la docs/img/demo.mp4
echo "Full recording written. Check the cut points in scripts/cut-demo.sh against it, then run that script to rebuild docs/img/demo.gif."
