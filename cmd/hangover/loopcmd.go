package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/internal/loop"
	"github.com/ahmardchain/hangover/internal/render"
	"golang.org/x/term"
)

// loopFlags are the flags doctor, deploy, call and watch share.
type loopFlags struct {
	gnokey, home, chainid, remote string
	yes, passwordStdin, noWait    bool
	wait, interval, timeout       time.Duration
}

func (l *loopFlags) register(fs *flag.FlagSet, sub string) {
	fs.StringVar(&l.gnokey, "gnokey", "gnokey", "gnokey binary")
	fs.StringVar(&l.home, "home", "", "gnokey -home (keybase directory)")
	fs.StringVar(&l.chainid, "chainid", "", "chain id to sign for (default "+chain.Onyx.ChainID+")")
	fs.StringVar(&l.remote, "remote", "", "gnokey -remote (default "+chain.Onyx.GnokeyRemote+")")
	if sub == "deploy" || sub == "call" {
		fs.BoolVar(&l.yes, "yes", false, "broadcast without asking")
		fs.BoolVar(&l.passwordStdin, "password-stdin", false, "read the key password from the first line of stdin and pass it to gnokey")
	}
	if sub == "deploy" {
		fs.DurationVar(&l.wait, "wait", 10*time.Minute, "how long to wait for the package to be enabled")
		fs.BoolVar(&l.noWait, "no-wait", false, "do not wait for the package to be enabled")
	}
	if sub == "watch" || sub == "deploy" {
		fs.DurationVar(&l.interval, "interval", 15*time.Second, "how often to poll the package status")
	}
	if sub == "watch" {
		fs.DurationVar(&l.timeout, "timeout", 0, "give up after this long (0: never)")
	}
}

func (l *loopFlags) target(key string, stdin io.Reader) loop.Target {
	t := loop.Target{Gnokey: l.gnokey, Key: key, Home: l.home, ChainID: l.chainid, Remote: l.remote}
	if l.passwordStdin {
		p := loop.ReadPassword(stdin)
		t.Password = &p
	}
	return t
}

// signer is target for commands that run gnokey maketx. gnokey's own prompt
// would be swallowed (hangover reads its output), so on a terminal hangover
// asks once, without echo, and hands the password to gnokey on stdin for the
// simulation and the broadcast. It is never stored or printed.
func (l *loopFlags) signer(key string, stdin io.Reader, stderr io.Writer) (loop.Target, error) {
	t := l.target(key, stdin)
	if t.Password != nil {
		return t, nil
	}
	f, ok := stdin.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return t, nil // gnokey reads stdin itself
	}
	fmt.Fprintf(stderr, "Password for %s (Enter if none): ", key)
	b, err := term.ReadPassword(int(f.Fd()))
	fmt.Fprintln(stderr)
	if err != nil {
		return t, err
	}
	p := string(b)
	t.Password = &p
	return t, nil
}

func (c *common) env() *loop.Env {
	e := &loop.Env{Net: chain.Onyx, RPCOverride: c.rpc, Engine: c.engine(), Headroom: c.headroom}
	e.Defaults()
	return e
}

var loopValueFlags = []string{"gnokey", "home", "chainid", "remote", "wait", "interval", "timeout", "pkgdir", "pkgpath", "send"}

func runLoop(ctx context.Context, sub string, rest []string, cp *common, fs *flag.FlagSet, stdin io.Reader, stdout, stderr io.Writer) int {
	var l loopFlags
	l.register(fs, sub)
	c := cp // flags are parsed into *cp below
	switch sub {
	case "doctor":
		var pkgpath string
		fs.StringVar(&pkgpath, "pkgpath", "", "the package path you mean to deploy to (checks it is free and yours)")
		if err := fs.Parse(reorder(rest)); err != nil {
			return 2
		}
		if fs.NArg() > 1 {
			fmt.Fprintln(stderr, "usage: hangover doctor [flags] [KEY]")
			return 2
		}
		r := c.env().Doctor(ctx, loop.DoctorOptions{Target: l.target(fs.Arg(0), stdin), PkgPath: pkgpath})
		if c.json {
			writeJSON(stdout, r)
		} else if isTerminal(stdout) {
			writeDoctorPanel(stdout, r, *c)
		} else {
			loop.WriteReport(stdout, r, c.proof)
		}
		if !r.OK() {
			return 1
		}
		return 0

	case "deploy":
		var pkgdir, pkgpath string
		fs.StringVar(&pkgdir, "pkgdir", "", "directory of the package to deploy")
		fs.StringVar(&pkgpath, "pkgpath", "", "package path to deploy to")
		if err := fs.Parse(reorder(rest)); err != nil {
			return 2
		}
		if fs.NArg() != 1 || pkgdir == "" || pkgpath == "" {
			fmt.Fprintln(stderr, "usage: hangover deploy -pkgdir DIR -pkgpath PATH [--yes] KEY")
			return 2
		}
		t, err := l.signer(fs.Arg(0), stdin, stderr)
		if err != nil {
			fmt.Fprintln(stderr, "hangover:", err)
			return 2
		}
		out, err := c.env().Deploy(ctx, loop.DeployOptions{Target: t, PkgDir: pkgdir, PkgPath: pkgpath}, l.sendOptions(*c, stdin, stderr))
		return emitOutcome(stdout, stderr, *c, out, err)

	case "call":
		var send string
		fs.StringVar(&send, "send", "", "coins to send with the call, e.g. 1000ugnot")
		if err := fs.Parse(reorder(rest)); err != nil {
			return 2
		}
		if fs.NArg() < 2 {
			fmt.Fprintln(stderr, "usage: hangover call [--yes] PKGPATH.Func [ARGS…] KEY   (put -- before arguments that start with -)")
			return 2
		}
		a := fs.Args()
		path, fn, err := loop.SplitTarget(a[0])
		if err != nil {
			fmt.Fprintln(stderr, "hangover:", err)
			return 2
		}
		t, err := l.signer(a[len(a)-1], stdin, stderr)
		if err != nil {
			fmt.Fprintln(stderr, "hangover:", err)
			return 2
		}
		out, err := c.env().Call(ctx, loop.CallOptions{Target: t, PkgPath: path, Func: fn, Args: a[1 : len(a)-1], Send: send}, l.sendOptions(*c, stdin, stderr))
		return emitOutcome(stdout, stderr, *c, out, err)

	case "watch":
		if err := fs.Parse(reorder(rest)); err != nil {
			return 2
		}
		if fs.NArg() != 1 {
			fmt.Fprintln(stderr, "usage: hangover watch [--interval 15s] [--timeout 0] PKGPATH")
			return 2
		}
		var progress io.Writer = stdout
		if c.json {
			progress = nil
		}
		w, err := c.env().Watch(ctx, loop.WatchOptions{Target: l.target("", stdin), PkgPath: fs.Arg(0), Interval: l.interval, Timeout: l.timeout}, progress)
		if err != nil {
			fmt.Fprintln(stderr, "hangover:", err)
			return 2
		}
		if c.json {
			writeJSON(stdout, w)
		} else if c.proof && w.Proof != nil {
			fmt.Fprintf(stdout, "  $ %s\n", w.Proof.Curl)
		}
		switch {
		case w.Final == "live":
			return 0
		case w.TimedOut:
			if !c.json {
				fmt.Fprintf(stdout, "still %s after %s\n", w.Final, l.timeout)
			}
			return 3
		}
		return 1
	}
	return 2
}

func (l *loopFlags) sendOptions(c common, stdin io.Reader, stderr io.Writer) loop.SendOptions {
	so := loop.SendOptions{Yes: l.yes, Wait: l.wait, NoWait: l.noWait, Poll: l.interval}
	so.Confirm = loop.AskLine(stdin, stderr)
	if !c.json {
		so.Progress = os.Stdout
	}
	return so
}

// emitOutcome prints a deploy or call result. Exit codes: 0 done (or live),
// 1 failed (diagnosed), 2 usage or tool error, 3 sent but still parked or not
// confirmed.
func emitOutcome(stdout, stderr io.Writer, c common, out *loop.Outcome, err error) int {
	if err != nil {
		fmt.Fprintln(stderr, "hangover:", err)
		return 2
	}
	if c.json {
		writeJSON(stdout, out)
	} else {
		if out.Command != "" && out.Stage == "declined" {
			fmt.Fprintln(stdout, "\nThe sized command, if you want to send it yourself:\n\n"+out.Command)
		}
		if out.Failure != nil {
			fmt.Fprintln(stdout)
			writeDiag(stdout, c, *out.Failure)
		}
		if out.Live != nil && c.proof {
			fmt.Fprintln(stdout)
			writeDiag(stdout, c, *out.Live)
		}
	}
	switch out.Stage {
	case "live", "sent":
		return 0
	case "failed":
		return 1
	}
	return 3
}

func writeDoctorPanel(w io.Writer, r loop.Report, c common) {
	rows := make([]render.Check, len(r.Checks))
	for i, chk := range r.Checks {
		rows[i] = render.Check{Mark: string(chk.Status), Name: chk.Name, Text: chk.Text, Fix: chk.Fix}
		if c.proof && chk.Proof != nil && chk.Proof.Curl != "" {
			rows[i].Text += "\n$ " + chk.Proof.Curl
		}
	}
	fails, warns := 0, 0
	for _, chk := range r.Checks {
		switch chk.Status {
		case loop.Fail:
			fails++
		case loop.Warn:
			warns++
		}
	}
	var footer string
	switch {
	case fails > 0:
		footer = fmt.Sprintf("%d check(s) failed: fix them before you deploy.", fails)
	case warns > 0:
		footer = fmt.Sprintf("Ready, with %d warning(s).", warns)
	default:
		footer = "Ready to deploy."
	}
	render.Checks(w, fmt.Sprintf("hangover doctor: %s via %s", r.ChainID, r.Remote), footer, rows, render.Options{Color: wantColor(w, c)})
}

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
