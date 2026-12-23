#!/usr/bin/env bash
# Plays the demo in the tmux server giff-demo: captions, keys and pauses.
set -euo pipefail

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
	for ((i = 0; i < ${#1}; i++)); do t send-keys -l -- "${1:i:1}"; sleep 0.035; done
}

caption "giff shows your uncommitted changes. Let's review them"
sleep 2
key "j" "next file" 1 j j j j
key "Enter" "open the diff" 1 Enter

caption "What does FindUses do? Jump to its definition"
key "/" "search" 0.3 /
type_text "FindUses"
key "Enter" "search" 0.8 Enter
key "Ctrl+E" "scroll" 0
t send-keys -N 10 C-e # at once: each step would weigh on the GIF
sleep 0.6
key "]" "pick a word" 0.8 ] ] ] ]
key "go" "go to its definition" 2.5 g o
key "Ctrl+O" "back" 1.2 C-o

caption "Something to ask? Leave it to Claude Code, right on the line"
key "/" "search" 0.3 /
type_text "what :="
key "Enter" "search" 0.8 Enter
key "Ctrl+E" "scroll" 0
t send-keys -N 10 C-e # at once: each step would weigh on the GIF
sleep 0.6
key "i" "ask Claude Code" 0.6 i
type_text "Can this use our plural() helper?"
sleep 0.6
key "Enter" "send" 0 Enter

caption "Claude Code, running /giff, picks it up and edits the code"
t set -g @key ""
sleep 6
caption "The diff follows the files, and the answer shows under the line"
sleep 5

caption "Side by side, when you like it better"
key "s" "split view" 0.8 s
key "gg" "top" 3.5 g g
