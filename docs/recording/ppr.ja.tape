# Records docs/images/ppr.ja.gif. Run from the repository root:
#   vhs docs/recording/ppr.ja.tape

Output docs/images/ppr.ja.gif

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
Type "export LANG=en_US.UTF-8 LC_ALL=en_US.UTF-8; R=$PWD/docs/recording T=$(mktemp -d) && $R/ppr_setup.sh $T && cd $T/giff && export GIFF_COMMENTS_DIR=$T/comments COLORTERM=truecolor" Enter
Sleep 8s
Type "clear && ($R/claude.sh $T/bin/giff 'はい。件数の表示を plural() にまとめ、if を3つから1つに減らしました。' >$T/claude.log 2>&1 & sleep 2.5; exec $R/ppr_drive.ja.sh $T/giff >$T/drive.log 2>&1) & tmux -L giff-demo -f $R/tmux.conf new-session $T/bin/giff" Enter
Sleep 2.2s
Show

# ppr_drive.ja.sh presses the keys
Sleep 42s
Hide
Type "q"
Sleep 500ms
