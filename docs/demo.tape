# Live view demo. Regenerate with `make demo`. Uses synthetic data (OL_DEMO),
# so no real process names end up in the recording.
Output docs/demo.gif

Set Shell zsh
Set FontSize 15
Set Width 1000
Set Height 600
Set Padding 16
Set Theme "Catppuccin Mocha"
Set WindowBar Colorful
Set TypingSpeed 70ms

Hide
Type "export OL_DEMO=1 PATH=$PWD/dist:$PATH PS1='❯ ' COLORTERM=truecolor && unset NO_COLOR && stty cols 90 && clear"
Enter
Show

Type "ol"
Sleep 400ms
Enter
Sleep 4s

# focus a metric, then cycle the styles
Type "g"
Sleep 2s
Type "r"
Sleep 2s
Type "a"
Sleep 1s
Type "s"
Sleep 3s
Type "s"
Sleep 3s
Type "q"
Sleep 800ms
