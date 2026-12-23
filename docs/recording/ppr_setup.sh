#!/usr/bin/env bash
# Creates the throwaway clone of giff that ppr.tape and ppr.ja.tape record: the change that
# made go jump from a definition to its uses, committed on a branch and pushed
# to a remote that is a directory next to it, so that nothing leaves the machine.
# Usage: docs/recording/ppr_setup.sh <dir>
set -euo pipefail

dir=$1
root=$(cd "$(dirname "$0")/../.." && pwd)
change=910031d

mkdir -p "$dir"
(cd "$root" && go build -o "$dir/bin/giff" .)
git init -q --bare -b main "$dir/remote.git"
git clone -q "$root" "$dir/giff"
cd "$dir/giff"
git config user.name demo
git config user.email demo@example.com
git config commit.gpgsign false
git config core.hooksPath /dev/null
git remote set-url origin "$dir/remote.git"
git checkout -q -B main "$change~1"
git push -q -f -u origin main
git remote set-head origin main
git checkout -q -b go-to-uses
git checkout -q "$change" -- git/definition.go git/definition_test.go ui/definition_jump.go
git commit -q -m "add: jump from a definition to its uses with go"
git push -q -u origin go-to-uses
