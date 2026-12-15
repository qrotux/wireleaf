#!/usr/bin/env bash
# One-command gate: gofmt, then vet and tests of all seven modules, which have no
# go.work and are walked from a list. The module loop runs under the toolchain's
# default encoding/json and again under GOEXPERIMENT=nojsonv2.
set -euo pipefail
cd "$(dirname "$0")/.."

MODULES=(. jsonshape reflector reflector/compat apidoc/crosscheck adapters/huma examples)

fmt=$(gofmt -l . | grep -v '^\.superpowers/' || true)
if [ -n "$fmt" ]; then
  echo "gofmt required:" >&2
  echo "$fmt" >&2
  exit 1
fi

for exp in "" nojsonv2; do
  for m in "${MODULES[@]}"; do
    echo "== $m (GOEXPERIMENT=${exp:-default})"
    GOEXPERIMENT="$exp" go vet -C "$m" ./...
    GOEXPERIMENT="$exp" go test -C "$m" -count=1 "$@" ./...
  done
done
echo "OK: fmt + vet + tests, all modules"
