// Command hangover explains failed gno.land transactions and gnokey runs, and
// prints the gnokey command that works.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/ahmardchain/hangover/internal/casebook"
	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/internal/diag"
	"github.com/ahmardchain/hangover/internal/fix"
	"github.com/ahmardchain/hangover/internal/gnokey"
	"github.com/ahmardchain/hangover/internal/loop"
	"github.com/ahmardchain/hangover/internal/mcp"
	"github.com/ahmardchain/hangover/internal/render"
)

var version = "dev"

// A release build sets version with -ldflags; a `go install …@v0.1.x` build
// gets it from the module version recorded in the binary.
func init() {
	if version != "dev" {
		return
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		version = bi.Main.Version
	}
}

const usage = `hangover: Failed Gno transaction? Know why. Get the fix.

Usage:
  hangover tx <hash>                     explain a failed transaction (Onyx by default)
  gnokey maketx ... 2>&1 | hangover explain [--cmd '<the gnokey command>']
                                         explain gnokey output read from stdin
  hangover fix [--send] -- gnokey maketx ...
                                         simulate, then print the command with right-sized
                                         -gas-wanted, -gas-fee and -max-deposit
  hangover pkg <pkgpath>                 is a package live, parked (inert) or absent, and why

The dev loop (every broadcast asks first unless --yes; signing stays in gnokey):
  hangover doctor [-pkgpath PATH] [KEY]  check gnokey release, chain id, key, funds, namespace,
                                         gas and storage price against the live node
  hangover deploy -pkgdir DIR -pkgpath PATH KEY
                                         sized addpkg → confirm → send → wait for enable → live
  hangover call PKGPATH.Func [ARGS…] KEY sized call → confirm → send; on failure, the diagnosis
  hangover watch PKGPATH                 poll the package until it is live (exit 0) or absent
  loop flags: -home DIR, -chainid ID, -remote URL, -gnokey BIN, --yes, --password-stdin,
              --wait 10m / --no-wait (deploy), --interval 15s, --timeout (watch)

  hangover whyfail --demo [--fix]       on a local gnodev node (no faucet): send a
                                         FillDummies call with too small a -max-deposit,
                                         print the WhyFail class, label and fix, and with
                                         --fix resend the command WhyFail computed
  hangover classes                       list the failure classes
  hangover mcp                           run the MCP server on stdio (explain, fix, doctor, deploy, call)
  hangover version

Common flags:
  --json        machine-readable output; exit code 1 when a failure was diagnosed
  --proof       print the curl command behind every fact
  --offline     do not query the network (explain only)
  --headroom    fraction added on top of measured usage (default 0.20)
  --rpc URL     RPC endpoint to read from (default the network's public RPC)
  --casebook P  casebook realm to consult (default $HANGOVER_CASEBOOK, else Hangover's own casebook path)

Environment: HANGOVER_RPC, HANGOVER_CASEBOOK, HANGOVER_GNO (gno binary for lint checks).
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

type common struct {
	json, proof, offline, noColor bool
	headroom                      float64
	rpc, casebook                 string
}

func (c *common) register(fs *flag.FlagSet) {
	fs.BoolVar(&c.json, "json", false, "JSON output")
	fs.BoolVar(&c.proof, "proof", false, "print the query behind each fact")
	fs.BoolVar(&c.offline, "offline", false, "do not query the network")
	fs.BoolVar(&c.noColor, "no-color", false, "no ANSI colors")
	fs.Float64Var(&c.headroom, "headroom", 0.20, "headroom over measured usage")
	fs.StringVar(&c.rpc, "rpc", os.Getenv("HANGOVER_RPC"), "RPC endpoint override")
	fs.StringVar(&c.casebook, "casebook", envOr("HANGOVER_CASEBOOK", casebook.DefaultPath), "casebook realm path ('' to disable)")
}

func (c *common) engine() *diag.Engine {
	e := &diag.Engine{Headroom: c.headroom, Lint: gnoLint}
	if !c.offline {
		cl := chain.New(chain.Onyx)
		cl.RPCOverride = c.rpc
		e.Chain = cl
		if c.casebook != "" {
			e.Casebook = casebook.Reader(cl, c.casebook)
		}
	}
	return e
}

// oneShotTimeout bounds commands that make a few chain queries and exit.
const oneShotTimeout = 3 * time.Minute

// commandContext returns the context a subcommand runs under. The MCP server
// and the dev-loop commands get no overall deadline: the server runs until its
// client closes stdin, and doctor, deploy, call and watch bound themselves
// (--wait, --timeout, and each chain query's own HTTP timeout). Waiting for a
// package approver can take well over three minutes.
func commandContext(sub string) (context.Context, context.CancelFunc) {
	switch sub {
	case "mcp", "doctor", "deploy", "call", "watch":
		return context.WithCancel(context.Background())
	}
	return context.WithTimeout(context.Background(), oneShotTimeout)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	sub, rest := args[0], args[1:]
	ctx, cancel := commandContext(sub)
	defer cancel()
	var c common
	fs := flag.NewFlagSet(sub, flag.ContinueOnError)
	fs.SetOutput(stderr)
	c.register(fs)
	switch sub {
	case "tx":
		if err := fs.Parse(reorder(rest)); err != nil {
			return 2
		}
		if fs.NArg() != 1 {
			fmt.Fprintln(stderr, "usage: hangover tx <hash>")
			return 2
		}
		if c.offline {
			fmt.Fprintln(stderr, "hangover tx reads the chain; drop --offline")
			return 2
		}
		d, err := c.engine().DiagnoseTx(ctx, fs.Arg(0))
		if err != nil {
			fmt.Fprintln(stderr, "hangover:", err)
			return 2
		}
		return emit(stdout, c, d)
	case "explain":
		var cmdline string
		fs.StringVar(&cmdline, "cmd", "", "the gnokey command that produced the output")
		if err := fs.Parse(reorder(rest)); err != nil {
			return 2
		}
		in, err := io.ReadAll(io.LimitReader(stdin, 16<<20))
		if err != nil {
			fmt.Fprintln(stderr, "hangover:", err)
			return 2
		}
		text := string(in)
		if fs.NArg() > 0 { // text given as arguments
			text = strings.Join(fs.Args(), " ")
		}
		var argv []string
		if cmdline != "" {
			argv = gnokey.SplitShell(cmdline)
		}
		d := c.engine().Diagnose(ctx, diag.FailureFromOutput(text, argv))
		return emit(stdout, c, d)
	case "fix":
		var send bool
		fs.BoolVar(&send, "send", false, "broadcast the corrected command after printing it")
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		argv := fs.Args()
		if len(argv) > 0 && argv[0] == "--" {
			argv = argv[1:]
		}
		if len(argv) == 0 {
			fmt.Fprintln(stderr, "usage: hangover fix [--send] -- gnokey maketx ...")
			return 2
		}
		if !c.json {
			fmt.Fprintln(stderr, "simulating with gnokey -simulate only (nothing is broadcast)…")
		}
		res, err := fix.Run(ctx, argv, fix.Options{Headroom: c.headroom, Engine: c.engine(), Stdin: stdin, Stderr: stderr, Send: send})
		if err != nil {
			fmt.Fprintln(stderr, "hangover:", err)
			return 2
		}
		return emitFix(stdout, c, res, send)
	case "pkg":
		if err := fs.Parse(reorder(rest)); err != nil {
			return 2
		}
		if fs.NArg() != 1 {
			fmt.Fprintln(stderr, "usage: hangover pkg <pkgpath>")
			return 2
		}
		d, err := loop.PkgStatus(ctx, c.engine(), fs.Arg(0))
		if err != nil {
			fmt.Fprintln(stderr, "hangover:", err)
			return 2
		}
		return emit(stdout, c, d)
	case "doctor", "deploy", "call", "watch":
		return runLoop(ctx, sub, rest, &c, fs, stdin, stdout, stderr)
	case "whyfail":
		return runWhyFail(ctx, rest, stdout, stderr, c)
	case "classes":
		render.Classes(stdout, render.Options{Color: colorOn(stdout, c)})
		return 0
	case "mcp":
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		srv := mcp.Server{Engine: c.engine(), Version: version, Headroom: c.headroom}
		if err := srv.Serve(ctx, stdin, stdout); err != nil && err != io.EOF {
			fmt.Fprintln(stderr, "hangover mcp:", err)
			return 1
		}
		return 0
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, "hangover", version)
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	}
	fmt.Fprintf(stderr, "unknown command %q\n\n%s", sub, usage)
	return 2
}

func emit(w io.Writer, c common, d diag.Diagnosis) int {
	if c.json {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(d)
	} else {
		render.Text(w, d, render.Options{Proof: c.proof, Color: colorOn(w, c)})
	}
	if d.Failed() {
		return 1
	}
	return 0
}

func emitFix(w io.Writer, c common, r *fix.Result, send bool) int {
	if c.json {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(r)
		if r.OK {
			return 0
		}
		return 1
	}
	o := render.Options{Proof: c.proof, Color: colorOn(w, c)}
	if r.Diagnosis != nil {
		fmt.Fprintln(w, "The simulation failed for a reason flag sizing cannot fix:")
		fmt.Fprintln(w)
		render.Text(w, *r.Diagnosis, o)
		return 1
	}
	fmt.Fprintf(w, "measured: %d gas", r.GasUsed)
	if r.StorageBytes > 0 {
		fmt.Fprintf(w, ", %d bytes of storage (%dugnot deposit)", r.StorageBytes, r.StorageFee)
	}
	fmt.Fprintf(w, " · gas price %s\n\n", r.GasPrice)
	fmt.Fprintln(w, r.Command)
	fmt.Fprintln(w)
	for _, n := range r.Notes {
		fmt.Fprintln(w, "# "+n)
	}
	if send {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "---- gnokey ----")
		fmt.Fprint(w, r.Sent)
		if r.SentDiagnosis != nil {
			fmt.Fprintln(w)
			render.Text(w, *r.SentDiagnosis, o)
			return 1
		}
	}
	return 0
}

// gnoLint type-checks files with a local `gno` binary, if one is installed.
func gnoLint(ctx context.Context, pkgPath string, files map[string]string) (string, error) {
	bin := os.Getenv("HANGOVER_GNO")
	if bin == "" {
		p, err := exec.LookPath("gno")
		if err != nil {
			return "", err
		}
		bin = p
	}
	dir, err := os.MkdirTemp("", "hangover-lint-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	for name, body := range files {
		if strings.Contains(name, "/") || strings.Contains(name, "..") {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			return "", err
		}
	}
	if _, ok := files["gnomod.toml"]; !ok {
		_ = os.WriteFile(filepath.Join(dir, "gnomod.toml"), []byte(fmt.Sprintf("module = %q\ngno = \"0.9\"\n", pkgPath)), 0o600)
	}
	cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, bin, "lint", ".")
	cmd.Dir = dir
	out, _ := cmd.CombinedOutput()
	return string(out), nil
}

// reorder moves flags ahead of positional args so `hangover tx HASH --json`
// works with the standard flag package.
func reorder(args []string) []string {
	var flags, pos []string
	valueFlags := map[string]bool{"--headroom": true, "-headroom": true, "--rpc": true, "-rpc": true, "--casebook": true, "-casebook": true, "--cmd": true, "-cmd": true}
	for _, f := range loopValueFlags {
		valueFlags["-"+f], valueFlags["--"+f] = true, true
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			flags = append(flags, a)
			if valueFlags[a] && i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}

func envOr(k, def string) string {
	if v, ok := os.LookupEnv(k); ok {
		return v
	}
	return def
}

// colorOn reports whether to draw colours, tables and panels: only on a
// terminal, and never with --no-color or NO_COLOR set (https://no-color.org).
func colorOn(w io.Writer, c common) bool {
	return !c.noColor && os.Getenv("NO_COLOR") == "" && isTerminal(w)
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}
