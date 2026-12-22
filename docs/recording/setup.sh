#!/usr/bin/env bash
# Creates the throwaway clone of giff that demo.tape records: the change that
# made go jump from a definition to its uses, not committed yet.
# Usage: docs/recording/setup.sh <dir>
set -euo pipefail

dir=$1
root=$(cd "$(dirname "$0")/../.." && pwd)
change=910031d

mkdir -p "$dir"
(cd "$root" && go build -o "$dir/bin/giff" .)
git clone -q "$root" "$dir/giff"
cd "$dir/giff"
git checkout -q -B go-to-uses "$change~1"
git checkout -q "$change" -- git/definition.go git/definition_test.go ui/definition_jump.go
git reset -q
