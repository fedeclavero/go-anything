#!/bin/sh
set -eu

if [ "$#" -gt 1 ]; then echo 'usage: verify.sh [go-anything binary]' >&2; exit 2; fi

example=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
repo=$(CDPATH= cd -- "$example/../.." && pwd)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/go-anything-http.XXXXXXXX")
trap 'rm -rf "$tmp"' 0
trap 'exit 1' HUP INT TERM

if [ "$#" -eq 1 ]; then
  case $1 in /*) bin=$1 ;; *) bin=$(pwd)/$1 ;; esac
else
  (cd "$repo" && go build -o "$tmp/go-anything" ./cmd/go-anything)
  bin=$tmp/go-anything
fi
mkdir "$tmp/project"
cp "$example/legacy.mjs" "$example/probe.mjs" "$example/main.go" "$example/migration.json" "$tmp/project/"
cd "$tmp/project"

"$bin" capture --side baseline
CGO_ENABLED=0 go build -o candidate main.go
"$bin" capture --side candidate
"$bin" gate

# Require a mismatch when a client-visible header changes.
CGO_ENABLED=0 go build -ldflags '-X main.allowedMethod=PUT' -o candidate main.go
"$bin" capture --side candidate
status=0
"$bin" gate > "$tmp/diff" || status=$?
test "$status" -eq 1
grep -q '"stdout"' "$tmp/diff"

# A probe that cannot reach its server must fail capture even with stable output.
printf '#!/bin/sh\nexit 0\n' > candidate
chmod +x candidate
status=0
"$bin" capture --side candidate > "$tmp/stdout" 2> "$tmp/stderr" || status=$?
test "$status" -eq 2
grep -q 'candidate exited with 1, expected 0' "$tmp/stderr"
printf '%s\n' 'PASS: HTTP parity, header regression detection, and failed-probe rejection'
