#!/bin/bash
# Start the local gnodev node the WhyFail demo GIF's `hangover doctor` talks to.
# The tape runs this while the recording is hidden. whyfail --demo starts its
# own node; this one is only for doctor.
set -eu
root="${GNOROOT:-/tmp/gno-src}"
dir=/tmp/hd
port=24113
# Free the port from this home or an older one, then wait until nothing answers.
for pidfile in "$dir/gnodev.pid" /tmp/hangover-gif-node/gnodev.pid; do
  if [[ -f "$pidfile" ]]; then
    kill "$(cat "$pidfile")" 2>/dev/null || true
  fi
done
if command -v fuser >/dev/null; then
  fuser -k "${port}/tcp" >/dev/null 2>&1 || true
fi
for _ in $(seq 1 20); do
  if ! curl -sf -o /dev/null --max-time 1 "http://127.0.0.1:${port}/status"; then
    break
  fi
  sleep 0.3
done
rm -rf "$dir"
mkdir -p "$dir/bench"
# Throwaway key only. The mnemonic stays on gnokey's stdin and is discarded.
printf '\n' | gnokey add demo -home "$dir" -insecure-password-stdin >/dev/null 2>&1
addr=$(gnokey list -home "$dir" | grep -o 'g1[0-9a-z]\{38\}' | head -1)
pkg="gno.land/r/${addr}/bench"
cat >"$dir/bench/bench.gno" <<'EOF'
package bench

func Hi(cur realm) string { return "ok" }
EOF
printf 'module = "%s"\ngno = "0.9"\n' "$pkg" >"$dir/bench/gnomod.toml"
gnodev staging \
  -home "$dir" \
  -deploy-key demo \
  -chain-id dev \
  -no-web -no-watch \
  -node-rpc-listener "127.0.0.1:${port}" \
  -log-format json \
  -root "$root" \
  "$dir/bench" >"$dir/gnodev.log" 2>&1 &
echo $! >"$dir/gnodev.pid"
# /status comes up before balances and r/sys/names. Wait until both answer.
if python3 - "$port" "$addr" <<'PY'
import sys, time, urllib.request, base64, json
port, addr = sys.argv[1], sys.argv[2]
base = f"http://127.0.0.1:{port}"

def query(path, data=""):
    url = f"{base}/abci_query?path=%22{path}%22"
    if data:
        url += "&data=0x" + data.encode().hex()
    raw = urllib.request.urlopen(url, timeout=3).read()
    env = json.loads(raw)
    blob = env["result"]["response"]["ResponseBase"]["Data"]
    if not blob:
        return b""
    return base64.b64decode(blob)

deadline = time.time() + 90
while time.time() < deadline:
    try:
        gas = query("auth/gasprice")
        meta = query("vm/qpkgmeta_json", "gno.land/r/sys/names")
        bal = query(f"bank/balances/{addr}")
        # A funded account is a quoted non-zero ugnot amount, not "" or "0ugnot".
        funded = b"ugnot" in bal and b'"0ugnot"' not in bal and bal not in (b"", b'""')
        if b"ugnot" in gas and b"live" in meta and funded:
            print("READY")
            sys.exit(0)
    except Exception:
        pass
    time.sleep(0.5)
print("FAILED", file=sys.stderr)
sys.exit(1)
PY
then
  exit 0
fi
echo FAILED
tail -n 40 "$dir/gnodev.log" >&2
exit 1
