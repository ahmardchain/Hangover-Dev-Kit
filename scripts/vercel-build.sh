#!/usr/bin/env bash
# vercel-build.sh: Vercel's build step for the playground. Installs Go if the
# build image has none, then runs build-web.sh. Output directory: web/.
set -euo pipefail
cd "$(dirname "$0")/.."
GOV=1.24.7
if ! command -v go >/dev/null || ! go version | grep -q "go1.2[4-9]"; then
  curl -sSfL "https://go.dev/dl/go${GOV}.linux-amd64.tar.gz" | tar -xz -C /tmp
  export PATH=/tmp/go/bin:$PATH
fi
go version
scripts/build-web.sh
