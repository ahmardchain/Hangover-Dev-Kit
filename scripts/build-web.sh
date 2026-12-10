#!/usr/bin/env bash
# build-web.sh: build the static playground into web/ (serve that folder as-is).
set -euo pipefail
cd "$(dirname "$0")/.."
go run ./scripts/webexamples
go run ./scripts/agentdocs
go run ./scripts/classpage
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o web/hangover.wasm ./cmd/hangover-wasm
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/wasm_exec.js 2>/dev/null || cp "$(go env GOROOT)/misc/wasm/wasm_exec.js" web/wasm_exec.js
ls -la web/
