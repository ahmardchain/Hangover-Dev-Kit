# Real recording of the Hangover CLI against local gnodev.
# Regenerate from the repo root, with gnokey and gnodev (gno v1.8.1-rc.1)
# on PATH, GNOROOT set to that gno tree, and the hangover binary you just
# built first on PATH:
#
#   go build -o /tmp/bin/hangover ./cmd/hangover
#   export PATH="/tmp/bin:$PATH" GNOROOT=/tmp/gno-src
#   vhs docs/whyfail-demo.tape
#
# docs/whyfail-demo-node.sh starts the node `hangover doctor` uses.
# `whyfail --demo` starts a second node of its own.

Output docs/img/whyfail-demo.gif

Set Shell bash
Set FontFamily "DejaVu Sans Mono"
Set FontSize 18
Set Width 1100
Set Height 1000
Set Padding 24
Set Framerate 8
Set TypingSpeed 18ms
Set WindowBar ""
Set Theme {"name":"PDK","background":"#171b21","foreground":"#eceff4","cursor":"#eceff4","cursorAccent":"#171b21","selection":"#2a3038","black":"#171b21","brightBlack":"#808489","red":"#964d57","brightRed":"#f97583","green":"#00d700","brightGreen":"#a2fca2","yellow":"#eb6f7c","brightYellow":"#f97583","blue":"#1a4485","brightBlue":"#1f6feb","magenta":"#eb6f7c","brightMagenta":"#f97583","cyan":"#808489","brightCyan":"#a2fca2","white":"#eceff4","brightWhite":"#ffffff"}

Env TERM "xterm-256color"
Env LANG "C.UTF-8"

Hide
Type "unset NO_COLOR FORCE_COLOR"
Enter
Type "set +e"
Enter
Type "export PATH=/tmp/bin:$PATH"
Enter
Type "export PS1=$'\\033[32m$ \\033[0m'"
Enter
Type "sed '1,/^# ---- output ----$/d' corpus/captures/onyx-call-parked.txt > /tmp/onyx-call-parked.txt"
Enter
Type "bash docs/whyfail-demo-node.sh"
Enter
Wait+Screen@90s /READY|FAILED/
Type "clear"
Enter
Sleep 200ms
Show

Sleep 300ms
Type "hangover doctor -chainid dev -remote http://127.0.0.1:24113 -home /tmp/hd demo"
Sleep 200ms
Enter
Wait+Screen@30s /Ready to deploy/
Sleep 1400ms

Type "hangover whyfail --demo"
Sleep 150ms
Enter
Wait+Screen@90s /348000ugnot/
Sleep 1700ms

Type "hangover whyfail --demo --fix"
Sleep 150ms
Enter
Sleep 6500ms

Type "hangover explain --offline < /tmp/onyx-call-parked.txt"
Sleep 150ms
Enter
Sleep 3s

Type "hangover classes"
Sleep 100ms
Enter
Sleep 4500ms
