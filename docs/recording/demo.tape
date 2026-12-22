# Records docs/images/demo.gif. Run from the repository root:
#   vhs docs/recording/demo.tape

Output docs/images/demo.gif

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
Type "R=$PWD/docs/recording T=$(mktemp -d) && $R/setup.sh $T && cd $T/giff && export GIFF_COMMENTS_DIR=$T/comments COLORTERM=truecolor" Enter
Sleep 6s
Type "clear && ($R/claude.sh $T/bin/giff >$T/claude.log 2>&1 & sleep 2.5; exec $R/drive.sh) & tmux -L giff-demo -f $R/tmux.conf new-session $T/bin/giff --watch" Enter
Sleep 2.2s
Show

# drive.sh presses the keys
Sleep 33s
Hide
Type "q"
Sleep 500ms
