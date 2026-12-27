#!/usr/bin/env bash
# Baut eine neue Version des Add-ons:  ./build.sh 2026.12.2
# Versionsschema: JAHR.MONAT.NUMMER (die Nummer beginnt jeden Monat bei 1).
set -euo pipefail

VERSION="${1:-}"
if ! [[ "$VERSION" =~ ^[0-9]{4}\.[0-9]{1,2}\.[0-9]+$ ]]; then
    echo "Aufruf: $0 JAHR.MONAT.NUMMER   (z. B. $0 2026.12.2)" >&2
    exit 1
fi
ROOT="$(cd "$(dirname "$0")" && pwd)"

(cd "$ROOT/source/web" && npm ci --no-audit --no-fund && npm test && npm run build)
(cd "$ROOT/source" && go vet ./... && go test ./...)

mkdir -p "$ROOT/familycloud/bin"
for pair in amd64:amd64 aarch64:arm64; do
    (cd "$ROOT/source" && CGO_ENABLED=0 GOOS=linux GOARCH="${pair#*:}" go build -trimpath \
        -ldflags="-s -w -X main.version=$VERSION" -o "$ROOT/familycloud/bin/familycloud-${pair%:*}" .)
done
sed -i "s/^version: .*/version: \"$VERSION\"/" "$ROOT/familycloud/config.yaml"
echo "Fertig: Version $VERSION"
