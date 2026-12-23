# Shared by the packaging scripts.
set -euo pipefail
cd "$(dirname "$0")/.."
VERSION="${VERSION:-$(cat VERSION)}"
VERSION="${VERSION#v}"
FLAGS="-s -w -X main.version=$VERSION"
if [ -z "${SKIP_UI:-}" ]; then (cd frontend && npm ci --no-fund --no-audit && npm run build); fi
mkdir -p dist
