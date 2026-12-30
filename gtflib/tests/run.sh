#!/bin/sh
# Runs the gtflib cases against the engine. usage: gtflib/tests/run.sh [rule or case filter...]
# Expected results are recorded from tf with: (cd conformance && go run . record -root ../gtflib/tests)
set -e
root=$(cd "$(dirname "$0")/../.." && pwd)
export GOWORK=off
bin=${TMPDIR:-/tmp}/gtflib-gtf2-adapter
(cd "$root" && go build -o "$bin" ./cmd/gtf2-adapter)
cd "$root/conformance"
exec go run . run -root ../gtflib/tests -stdlib -lib "$root/gtflib" -name gtflib -engine "$bin" -v "$@"
