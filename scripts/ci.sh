#!/usr/bin/env bash
# Local and CI checks: EN/DE doc pairs, version in the changelog, tidy, gofmt,
# vet, staticcheck, govulncheck, tests, build. Requires the shared library in ../utilities.
# SKIP_STATICCHECK=1 skips staticcheck (needs Go >= 1.26) and govulncheck.
set -euo pipefail

cd "$(dirname "$0")/.."
STATICCHECK_VERSION="v0.8.2"
GOVULNCHECK_VERSION="v1.10.0"

if [ ! -f ../utilities/go.mod ]; then
  echo "../utilities fehlt (gemeinsame Bibliothek github.com/janmz/churchtools-utilities)." >&2
  exit 1
fi

for doc in README CONTRIBUTING SECURITY; do
  if [ ! -f "$doc.md" ] || [ ! -f "$doc.de.md" ]; then
    echo "$doc.md und $doc.de.md müssen beide vorhanden sein." >&2
    exit 1
  fi
done

version="$(sed -n 's/.*Version   = "\([0-9.]*\)".*/\1/p' version.go)"
# The build number alone needs no entry (releaseBuild increases it on every run).
if [ -z "$version" ] || ! grep -qF "## [${version%.*}." Changelog.md; then
  echo "Changelog.md hat keinen Eintrag für Version ${version%.*} aus version.go." >&2
  exit 1
fi

if ! go mod tidy -diff; then
  echo "go.mod/go.sum nicht aufgeräumt – \"go mod tidy\" ausführen." >&2
  exit 1
fi

unformatted="$(gofmt -l .)"
if [ -n "$unformatted" ]; then
  echo "gofmt: folgende Dateien sind nicht formatiert (gofmt -w ausführen):" >&2
  echo "$unformatted" >&2
  exit 1
fi

go vet ./...
if command -v node >/dev/null; then
  node --check internal/webui/static/app.js
  node --check internal/webui/static/rules.js
  node --check internal/webui/static/debug.js
fi
if [ "${SKIP_STATICCHECK:-}" != "1" ]; then
  go run "honnef.co/go/tools/cmd/staticcheck@${STATICCHECK_VERSION}" ./...
  go run "golang.org/x/vuln/cmd/govulncheck@${GOVULNCHECK_VERSION}" ./...
fi
go test ./...
go build -o /dev/null .

echo "CI checks passed."
