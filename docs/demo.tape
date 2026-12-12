# docs/demo.tape: the full terminal recording (docs/img/demo.mp4). The README GIF is cut from it by scripts/cut-demo.sh.
# Run it with scripts/record-demo.sh (it prepares a fresh package dir and
# exports DEMO_DIR, P, D and ONYX, and writes $DEMO_DIR/setup.sh); `vhs docs/demo.tape` alone will not work.
# Everything on screen is a real command against Onyx (onyx-1), recorded in
# real time with a faucet-funded test key named hangover-test.

Output docs/img/demo.mp4

Set Shell bash
Set FontSize 16
Set Width 1170
Set Height 1100
Set Padding 16
Set Framerate 12
Set Theme "Dracula"
Set TypingSpeed 40ms
Set WindowBar ""
Env LANG "C.UTF-8"

Hide
Type "source $DEMO_DIR/setup.sh"
Enter
Sleep 500ms
Show

# 1. Is the setup right?
Type "hangover doctor -remote $ONYX -pkgpath $P hangover-test"
Enter
Wait+Screen@60s /Ready to deploy|failed/
Sleep 2.5s

# 2. A plain deploy with guessed flags.
Ctrl+L
Type "gnokey maketx addpkg -pkgdir tipjar -pkgpath $P -gas-wanted 1000000 -gas-fee 1000ugnot \"
Enter
Type "  -chainid onyx-1 -remote $ONYX hangover-test 2>&1 | tee out"
Enter
Wait+Screen@30s /Enter password/
Enter
Wait+Screen@60s /Msg Traces/
Sleep 2s

# 3. Why?
Type "hangover explain < out"
Enter
Wait+Screen@60s /facts/
Sleep 4s

# 4. Deploy with sized flags, wait for the enable, confirm it is live.
Ctrl+L
Type "hangover deploy -pkgdir tipjar -pkgpath $P -remote $ONYX hangover-test"
Enter
Wait+Screen@30s /Password for/
Enter
Wait+Screen@90s /Broadcast addpkg/
Sleep 1.2s
Type "y"
Enter
Wait+Screen@600s /is live|still inert|failed/
Sleep 2.5s

# 5. A call the realm refuses: the whyfail panic decoded, the casebook consulted.
Ctrl+L
Type "hangover call $D.Tip 500 hangover-test"
Enter
Wait+Screen@30s /Password for/
Enter
Wait+Screen@90s /facts/
Sleep 3s
