# Real recording of `hangover whyfail --demo --fix` against local gnodev.
# Regenerate from the repo root, with hangover, gnokey and gnodev
# (gno v1.8.1-rc.1) on PATH and GNOROOT set to that gno tree:
#
#   vhs docs/whyfail-demo.tape
#
# vhs passes the parent environment through, so PATH and GNOROOT do not
# need to be repeated here.

Output docs/img/whyfail-demo.gif

Set Shell bash
Set FontFamily "DejaVu Sans Mono"
Set FontSize 18
Set Width 1000
Set Height 560
Set Padding 18
Set Framerate 10
Set Theme "Github"
Set TypingSpeed 100ms
Set WindowBar ""

Env TERM "xterm-256color"
Env LANG "C.UTF-8"

Hide
Type "export PS1='$ '"
Enter
Type "clear"
Enter
Sleep 200ms
Show

Sleep 2s
Type "hangover whyfail --demo --fix"
Sleep 400ms
Enter
Wait+Screen@90s /before: rejected storage_deposit_cap/
Sleep 2s
