#!/usr/bin/env bash
# drive.sh with the captions, the question and the answer in Japanese.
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

caption "giff で、まだコミットしていない変更をレビューします"
sleep 2
key "j" "次のファイル" 1 j j j j
key "Enter" "差分を開く" 1 Enter

caption "FindUses って何をする関数？ 定義に飛んでみます"
key "/" "検索" 0.3 /
type_text "FindUses"
key "Enter" "検索" 0.8 Enter
key "Ctrl+E" "スクロール" 0
t send-keys -N 10 C-e # at once: each step would weigh on the GIF
sleep 0.6
key "]" "単語を選ぶ" 0.8 ] ] ] ]
key "go" "定義へジャンプ" 2.5 g o
key "Ctrl+O" "元の場所に戻る" 1.2 C-o

caption "気になったら、その行で Claude Code に聞けます"
key "/" "検索" 0.3 /
type_text "what :="
key "Enter" "検索" 0.8 Enter
key "Ctrl+E" "スクロール" 0
t send-keys -N 10 C-e # at once: each step would weigh on the GIF
sleep 0.6
key "i" "Claude Code に聞く" 0.6 i
type_text "既存の plural() を使える？"
sleep 0.6
key "Enter" "送信" 0 Enter

caption "/giff で待っている Claude Code が受け取り、コードを直します"
t set -g @key ""
sleep 6
caption "差分が自動で更新され、答えが行の下に届きます"
sleep 5

caption "左右に並べて見ることもできます"
key "s" "左右に並べる" 0.8 s
key "gg" "先頭へ" 3.5 g g
