#!/bin/sh
set -eu

if [ "$#" -gt 1 ]; then echo 'usage: verify.sh [go-anything binary]' >&2; exit 2; fi
example=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
repo=$(CDPATH= cd -- "$example/../.." && pwd)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/go-anything-notes.XXXXXXXX")
trap 'rm -rf "$tmp"' 0
trap 'exit 1' HUP INT TERM
mkdir "$tmp/project" "$tmp/release"
cp -R "$example/checks" "$example/migration-app.json" "$example/legacy.mjs" "$example/main.go" "$example/page.html" "$example/app.js" "$tmp/project/"
if [ "$#" -eq 1 ]; then
  cp "$1" "$tmp/project/go-anything"
else
  (cd "$repo" && CGO_ENABLED=0 go build -o "$tmp/project/go-anything" ./cmd/go-anything)
fi
cd "$tmp/project"

./go-anything app capture --side baseline > "$tmp/baseline.json"
CGO_ENABLED=0 go build -o notes main.go
for unit in notes-api web-ui; do
  ./go-anything capture --side candidate --manifest "checks/$unit.json" > /dev/null
done
status=0
./go-anything app gate > "$tmp/incomplete.json" || status=$?
test "$status" -eq 2
grep -q '"next": "browser-journey"' "$tmp/incomplete.json"

./go-anything app verify > "$tmp/pass.json"
grep -q '"ready": true' "$tmp/pass.json"

# Re-run the exact integration sequence from the application manifest on just the packaged binaries.
node --input-type=module -e 'import fs from "node:fs"; process.stdout.write(JSON.parse(fs.readFileSync("checks/browser-journey.json")).cases[0].stdin)' > "$tmp/journey.json"
./go-anything probe-http -- node legacy.mjs < "$tmp/journey.json" > "$tmp/original.json"
cp go-anything notes "$tmp/release/"
(cd "$tmp/release" && PATH=/nonexistent ./go-anything probe-http -- ./notes) < "$tmp/journey.json" > "$tmp/standalone.json"
cmp "$tmp/original.json" "$tmp/standalone.json"

# The altered build still returns 201 from POST, but loses the note before the next request.
CGO_ENABLED=0 go build -ldflags '-X main.persistence=drop' -o notes main.go
status=0
./go-anything app verify > "$tmp/bad.json" || status=$?
test "$status" -eq 1
grep -q '"next": "browser-journey"' "$tmp/bad.json"
grep -q '"stdout"' "$tmp/bad.json"
printf '%s\n' 'PASS: 6 cases, missing integration blocked, standalone Go verified, cross-request regression detected'
