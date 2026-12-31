# `ol disk` and `ol clean` demo on a throwaway $HOME. Regenerate with `make demo`.
Output docs/disk.gif

Set Shell zsh
Set FontSize 15
Set Width 1000
Set Height 640
Set Padding 16
Set Theme "Catppuccin Mocha"
Set WindowBar Colorful
Set TypingSpeed 60ms

Hide
Type "export PATH=$PWD/dist:$PATH PS1='❯ ' COLORTERM=truecolor && unset NO_COLOR && stty cols 90 && export HOME=$(mktemp -d) && cd $HOME && clear"
Enter
Type "mkdir -p Downloads Movies Projects/app/node_modules Library/Caches/pip .npm/_cacache"
Enter
Type "for f in Downloads/ubuntu-24.04.iso:300 Movies/holiday.mov:220 Projects/app/node_modules/dep.bin:120 Library/Caches/pip/wheels:80 .npm/_cacache/index:40; do dd if=/dev/zero of=${f%%:*} bs=1m count=${f##*:} 2>/dev/null; done; clear"
Enter
Sleep 2s
Show

Type "ol disk"
Sleep 400ms
Enter
Sleep 4s

Type "ol disk Projects"
Sleep 400ms
Enter
Sleep 3s

Type "clear && ol clean"
Sleep 400ms
Enter
Sleep 2s
Type "a"
Sleep 600ms
Enter
Sleep 1s
Type "y"
Sleep 600ms
Enter
Sleep 1s
Type "y"
Sleep 600ms
Enter
Sleep 3s
