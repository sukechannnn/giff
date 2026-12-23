#!/usr/bin/env bash
# Plays the ppr demo in the tmux server giff-demo: captions, keys and pauses.
# Usage: docs/recording/ppr_drive.ja.sh <clone>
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

caption "PR は push 済み。ローカルの変更はまだありません"
sleep 2
key "ppr" "PR + ローカルの差分" 2.5 p p r
caption "PR 全体の差分が出ます。気になるところを探して…"
key "j" "次のファイル" 0.8 j j j j
key "Enter" "差分を開く" 0.8 Enter
key "/" "検索" 0.3 /
type_text "what :="
key "Enter" "検索" 0.8 Enter
key "Ctrl+E" "スクロール" 0
t send-keys -N 10 C-e # at once: each step would weigh on the GIF
sleep 0.8

caption "Claude Code に直してもらいます"
key "i" "Claude Code に聞く" 0.6 i
type_text "既存の plural() を使える？"
sleep 0.6
key "Enter" "送信" 0 Enter
t set -g @key ""
sleep 7
caption "PR の差分の中で、直したところにだけ ┃ が付きます（まだ push していない行）"
sleep 6

caption "commit して push すると…"
git -C "$clone" commit -qam "refactor: use plural()"
git -C "$clone" push -q
sleep 4
caption "┃ が消えて、PR に入ったことが分かります"
sleep 4
