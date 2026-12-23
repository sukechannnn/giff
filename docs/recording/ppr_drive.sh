#!/usr/bin/env bash
# ppr_drive.ja.sh with the captions, the question and the answer in English.
# Plays the ppr demo in the tmux server giff-demo: captions, keys and pauses.
# Usage: docs/recording/ppr_drive.sh <clone>
set -euo pipefail

clone=$1
t() { tmux -L giff-demo "$@"; }
caption() { t set -g @caption "$1"; t refresh-client -S 2>/dev/null || true; }
# key <label> <what it does> <pause after> <keys...>
key() {
	t set -g @key "$1"; t set -g @desc "$2"; t refresh-client -S 2>/dev/null || true
	local pause=$3; shift 3
	for k in "$@"; do t send-keys "$k"; sleep 0.09; done
	sleep "$pause"
}
type_text() {
	for ((i = 0; i < ${#1}; i++)); do t send-keys -l -- "${1:i:1}"; sleep 0.05; done
}

caption "The PR is pushed, and there are no local changes yet"
sleep 2
key "ppr" "PR + local diff" 2.5 p p r
caption "Here is the whole PR. Let's find something to improve"
key "j" "next file" 0.8 j j j j
key "Enter" "open the diff" 0.8 Enter
key "/" "search" 0.3 /
type_text "what :="
key "Enter" "search" 0.8 Enter
key "Ctrl+E" "scroll" 0
t send-keys -N 10 C-e # at once: each step would weigh on the GIF
sleep 0.8

caption "Ask Claude Code to change it"
key "i" "ask Claude Code" 0.6 i
type_text "Can this use our plural() helper?"
sleep 0.6
key "Enter" "send" 0 Enter
t set -g @key ""
sleep 7
caption "In the PR diff, ┃ marks only the lines not pushed yet"
sleep 6

caption "Commit and push it..."
git -C "$clone" commit -qam "refactor: use plural()"
git -C "$clone" push -q
sleep 4
caption "...and ┃ is gone: the change is in the PR"
sleep 4
