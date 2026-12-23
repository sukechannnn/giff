# Records docs/images/demo.ja.gif, demo.gif in Japanese. Run from the repository root:
#   vhs docs/recording/demo.ja.tape

Output docs/images/demo.ja.gif

Require git
Require go
Require tmux

Set Shell "bash"
Set FontSize 16
Set Width 1200
Set Height 800
Set Padding 12
Set Framerate 12
Set TypingSpeed 0
Set Theme "Catppuccin Mocha"

Hide
Type "export LANG=en_US.UTF-8 LC_ALL=en_US.UTF-8; R=$PWD/docs/recording T=$(mktemp -d) && $R/setup.sh $T && cd $T/giff && export GIFF_COMMENTS_DIR=$T/comments COLORTERM=truecolor" Enter
Sleep 6s
Type "clear && ($R/claude.sh $T/bin/giff 'はい。件数の表示を plural() にまとめ、if を3つから1つに減らしました。' >$T/claude.log 2>&1 & sleep 2.5; exec $R/drive.ja.sh) & tmux -L giff-demo -f $R/tmux.conf new-session $T/bin/giff" Enter
Sleep 2.2s
Show

# drive.ja.sh presses the keys
Sleep 36s
Hide
Type "q"
Sleep 500ms
