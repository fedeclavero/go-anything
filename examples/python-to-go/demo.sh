#!/bin/sh
# Usage: ./demo.sh [path-to-go-anything]; requires Go, Python 3 and standard POSIX tools.
set -eu
unset IMPLEMENTATION
example=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
repo=$(CDPATH= cd -- "$example/../.." && pwd)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/go-anything-demo.XXXXXXXX")
trap 'rm -rf "$tmp"' 0
trap 'exit 1' HUP INT TERM
mkdir "$tmp/project" "$tmp/release"
cp "$example/legacy.py" "$example/main.go" "$example/migration.json" "$example/run" "$tmp/project/"
if [ "$#" -gt 1 ]; then echo 'usage: demo.sh [go-anything binary]' >&2; exit 2; fi
if [ "$#" -eq 1 ]; then
  case $1 in /*) ag=$1 ;; *) ag=$(pwd)/$1 ;; esac
else
  (cd "$repo" && CGO_ENABLED=0 go build -o "$tmp/go-anything" ./cmd/go-anything)
  ag=$tmp/go-anything
fi
p=$tmp/project
"$ag" inventory --root "$p"
"$ag" capture --root "$p" --manifest migration.json --side baseline
(cd "$p" && CGO_ENABLED=0 go build -o candidate main.go)
"$ag" capture --root "$p" --manifest migration.json --side candidate
"$ag" compare --root "$p" --manifest migration.json
"$ag" gate --root "$p" --manifest migration.json
printf 'message: ¡Hola, 世界!\n' > "$tmp/expected"
printf '¡Hola, 世界!\n' | "$p/run" > "$tmp/default"
cmp "$tmp/expected" "$tmp/default"
printf '¡Hola, 世界!\n' | IMPLEMENTATION=go "$p/run" > "$tmp/opt-in"
cmp "$tmp/expected" "$tmp/opt-in"
mv "$p/candidate" "$tmp/candidate"
printf '¡Hola, 世界!\n' | "$p/run" > "$tmp/rollback"
mv "$tmp/candidate" "$p/candidate"
cmp "$tmp/expected" "$tmp/rollback"
# The Go opt-in runs without a Python file or a PATH containing Python.
cp "$p/run" "$p/candidate" "$tmp/release/"
printf '¡Hola, 世界!\n' | PATH=/nonexistent IMPLEMENTATION=go "$tmp/release/run" > "$tmp/standalone"
cmp "$tmp/expected" "$tmp/standalone"
# Replace the candidate with an intentionally wrong build and require gate status 1.
(cd "$p" && CGO_ENABLED=0 go build -ldflags '-X main.prefix=WRONG:' -o candidate main.go)
"$ag" capture --root "$p" --manifest migration.json --side candidate
status=0
"$ag" gate --root "$p" --manifest migration.json || status=$?
if [ "$status" -ne 1 ]; then echo "expected gate status 1, got $status" >&2; exit 1; fi
printf '%s\n' 'PASS: baseline, opt-in, rollback, standalone Go, and bad-candidate rejection'
