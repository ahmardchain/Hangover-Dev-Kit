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
Set Theme {"name":"Hangover","background":"#1e1e1e","foreground":"#e6e6e6","cursor":"#e6e6e6","cursorAccent":"#1e1e1e","selection":"#3a3a3a","black":"#1e1e1e","brightBlack":"#6a6a6a","red":"#e5534b","brightRed":"#ff7b72","green":"#3fb950","brightGreen":"#56d364","yellow":"#d4d4d4","brightYellow":"#e6e6e6","blue":"#c8c8c8","brightBlue":"#d0d0d0","magenta":"#c8c8c8","brightMagenta":"#d0d0d0","cyan":"#c8c8c8","brightCyan":"#d0d0d0","white":"#e6e6e6","brightWhite":"#ffffff"}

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
Type "hangover doctor -chainid dev -remote http://127.0.0.1:24113 -home /tmp/hangover-gif-node demo"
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
