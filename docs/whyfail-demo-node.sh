#!/bin/bash
# Start the local gnodev node the WhyFail demo GIF's `hangover doctor` talks to.
# The tape runs this while the recording is hidden. whyfail --demo starts its
# own node; this one is only for doctor.
set -eu
root="${GNOROOT:-/tmp/gno-src}"
dir=/tmp/hangover-gif-node
port=24113
if [[ -f "$dir/gnodev.pid" ]]; then
  kill "$(cat "$dir/gnodev.pid")" 2>/dev/null || true
  sleep 0.3
fi
if command -v fuser >/dev/null; then
  fuser -k "${port}/tcp" >/dev/null 2>&1 || true
fi
rm -rf "$dir"
mkdir -p "$dir/bench"
printf '\n' | gnokey add whyfail-demo -home "$dir" -insecure-password-stdin >/dev/null
addr=$(gnokey list -home "$dir" | grep -o 'g1[0-9a-z]\{38\}' | head -1)
pkg="gno.land/r/${addr}/bench"
cat >"$dir/bench/bench.gno" <<'EOF'
package bench

func Hi(cur realm) string { return "ok" }
EOF
printf 'module = "%s"\ngno = "0.9"\n' "$pkg" >"$dir/bench/gnomod.toml"
gnodev staging \
  -home "$dir" \
  -deploy-key whyfail-demo \
  -chain-id dev \
  -no-web -no-examples -no-watch \
  -node-rpc-listener "127.0.0.1:${port}" \
  -log-format json \
  -root "$root" \
  "$dir/bench" >"$dir/gnodev.log" 2>&1 &
echo $! >"$dir/gnodev.pid"
for _ in $(seq 1 80); do
  if curl -sf -o /dev/null "http://127.0.0.1:${port}/status"; then
    echo READY
    exit 0
  fi
  sleep 0.25
done
echo FAILED
tail -n 40 "$dir/gnodev.log" >&2
exit 1
