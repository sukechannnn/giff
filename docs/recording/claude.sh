#!/usr/bin/env bash
# Stands in for Claude Code running /giff in the recording, so that every take
# is the same: picks up the comment through giff comment, as the skill does,
# changes the code it is on, and answers.
set -euo pipefail

giff=$1
id=$("$giff" comment next --wait 2 | grep -o '"id": *"[^"]*"' | head -1 | cut -d'"' -f4)
sleep 3
perl -0pi -e 's/\t\twhat := fmt\.Sprintf\("%d uses".*?(?=\t\ttitle := )/\t\twhat := plural(len(uses), "use")\n\t\tif len(others) > 0 {\n\t\t\twhat = plural(len(others), "other definition") + " and " + what\n\t\t}\n/s' ui/definition_jump.go
sleep 1
"$giff" comment answer "$id" "${2:-Yes. Both counts go through plural() now, which leaves one if instead of three.}"
